package mwprobe

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// redisCommander 收敛 *redis.Client 与 *redis.ClusterClient 的公共命令。
type redisCommander interface {
	Ping(ctx context.Context) *redis.StatusCmd
	Info(ctx context.Context, section ...string) *redis.StringCmd
	Set(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd
	Get(ctx context.Context, key string) *redis.StringCmd
	Del(ctx context.Context, keys ...string) *redis.IntCmd
	Exists(ctx context.Context, keys ...string) *redis.IntCmd
}

// RedisProber 探测 Redis（standalone / cluster / sentinel）。
type RedisProber struct{}

func init() { Register(&RedisProber{}) }

// Type 实现 Prober。
func (p *RedisProber) Type() string { return "redis" }

// Probe 按模式执行探测：sentinel → 哨兵与数据端口分别探测后解析主库；
// cluster → 集群寻址（支持内部地址重映射）；standalone → 单节点直连。
func (p *RedisProber) Probe(ctx context.Context, t Target, emit func(Stage)) Report {
	c := newCollector(emit)
	mode := strings.ToLower(t.Param("mode"))
	if mode == "" {
		mode = "standalone"
	}
	remapper := NewRemapper(t.AddrMap)

	switch mode {
	case "sentinel":
		return p.probeSentinel(ctx, t, c, remapper)
	case "cluster":
		return p.probeCluster(ctx, t, c, remapper)
	default:
		return p.probeStandalone(ctx, t, c)
	}
}

func (p *RedisProber) probeStandalone(ctx context.Context, t Target, c *collector) Report {
	addrs := normalizeAddrs(t, "6379")

	results := probeProtocolPorts(ctx, t, addrs)
	if ok, _ := summarizeTCP(c, StageKeyTCP, "TCP 端口探测", results); ok == 0 {
		return Report{}
	}

	client := redis.NewClient(&redis.Options{
		Addr:                  firstReachable(results),
		ContextTimeoutEnabled: true,
		Username:              t.Username,
		Password:              t.Password,
		DB:                    redisDB(t),
		DialTimeout:           t.Timeout,
		ReadTimeout:           t.Timeout,
		WriteTimeout:          t.Timeout,
		TLSConfig:             tlsConfig(t),
	})
	defer func() { _ = client.Close() }()

	if !p.authAndPing(ctx, t, c, client) {
		return Report{}
	}
	p.readServerInfo(ctx, c, client)
	return p.maybeWrite(ctx, t, c, client, "standalone")
}

func (p *RedisProber) probeCluster(ctx context.Context, t Target, c *collector, remapper *Remapper) Report {
	addrs := normalizeAddrs(t, "6379")

	results := probeProtocolPorts(ctx, t, addrs)
	if ok, _ := summarizeTCP(c, StageKeyTCP, "TCP 端口探测", results); ok == 0 {
		return Report{}
	}

	// 直接在已知入口读取槽位，避免客户端在报告拓扑之前就尝试二跳连接。
	seedAddr, _ := remapper.Rewrite(firstReachable(results))
	seed := redis.NewClient(&redis.Options{
		Addr: seedAddr, Username: t.Username, Password: t.Password,
		TLSConfig: tlsConfig(t), ContextTimeoutEnabled: true, MaxRetries: -1,
	})
	defer seed.Close()
	if !p.authAndPing(ctx, t, c, seed) {
		return Report{}
	}

	// 客户端保留原始拓扑地址，拨号时改写实际连接目标。
	client := redis.NewClusterClient(&redis.ClusterOptions{
		Addrs:                 addrs,
		Username:              t.Username,
		Password:              t.Password,
		DialTimeout:           t.Timeout,
		ReadTimeout:           t.Timeout,
		WriteTimeout:          t.Timeout,
		TLSConfig:             tlsConfig(t),
		MaxRedirects:          3,
		ContextTimeoutEnabled: true,
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			target, _ := remapper.Rewrite(addr)
			return dialAddr(ctx, target, t.Timeout, tlsConfig(t))
		},
	})
	defer func() { _ = client.Close() }()

	var slots []redis.ClusterSlot
	var err error
	duration := timed(func() {
		slots, err = seed.ClusterSlots(ctx).Result()
	})
	if err != nil || len(slots) == 0 {
		c.fail(StageKeyDiscovery, "集群拓扑", "未能获取 CLUSTER SLOTS 信息", err,
			"请确认目标确为 Redis Cluster 模式", nil)
		return Report{}
	} else {
		nodes := make([]string, 0, len(slots))
		addresses := make([]string, 0, len(slots))
		seen := make(map[string]bool)
		for _, slot := range slots {
			for _, node := range slot.Nodes {
				if seen[node.Addr] {
					continue
				}
				seen[node.Addr] = true
				addresses = append(addresses, node.Addr)
				nodes = append(nodes, fmt.Sprintf("%s（%s）", node.Addr, node.ID))
			}
		}
		c.add(Stage{
			Key: StageKeyTopology, Name: "集群拓扑", Status: StatusOK, DurationMS: duration,
			Detail: fmt.Sprintf("共 %d 段槽位、%d 个节点", len(slots), len(nodes)),
			Fields: map[string]any{"slotRanges": len(slots), "nodes": nodes},
		})
		if !checkTopologyTCP(ctx, t, c, remapper, "Redis 槽位节点端口", addresses) {
			return Report{}
		}
	}
	started := time.Now()
	pong, err := client.Ping(ctx).Result()
	if !c.result(started, StageKeyRead, "槽位节点协议验证", "通过 Cluster 客户端执行 PING", err,
		"请核对二跳节点的 TLS、账号以及地址映射", map[string]any{"response": pong}) {
		return Report{}
	}
	p.readServerInfo(ctx, c, client)
	return p.maybeWrite(ctx, t, c, client, "cluster")
}

func (p *RedisProber) probeSentinel(ctx context.Context, t Target, c *collector, remapper *Remapper) Report {
	sentinelAddrs := normalizeAddrs(t, "26379")
	masterName := t.Param("masterName")
	if masterName == "" {
		c.fail(StageKeyDiscovery, "哨兵解析", "哨兵模式必须指定 masterName 参数", nil,
			"在高级参数中填写 masterName（如 mymaster）", nil)
		return Report{}
	}

	// 哨兵端口与数据端口分别探测，用于定位"哨兵通但数据端口被防火墙拦截"
	sentinelResults := probeProtocolPorts(ctx, t, sentinelAddrs)
	if ok, _ := summarizeTCP(c, StageKeyTCP+":sentinel", "哨兵端口探测", sentinelResults); ok == 0 {
		return Report{}
	}

	sentinelClient := redis.NewSentinelClient(&redis.Options{
		Addr:                  firstReachable(sentinelResults),
		Username:              t.Param("sentinelUsername"),
		Password:              t.Secret,
		ContextTimeoutEnabled: true,
		DialTimeout:           t.Timeout,
		ReadTimeout:           t.Timeout,
		WriteTimeout:          t.Timeout,
		TLSConfig:             tlsConfig(t),
	})
	defer func() { _ = sentinelClient.Close() }()

	var masterParts []string
	var err error
	duration := timed(func() {
		masterParts, err = sentinelClient.GetMasterAddrByName(ctx, masterName).Result()
	})
	if err != nil || len(masterParts) < 2 {
		if isRedisAuthError(err) {
			c.fail(StageKeyAuth, "哨兵认证", "哨兵认证失败", err, "请核对哨兵用户名和密码", nil)
			return Report{}
		}
		c.fail(StageKeyDiscovery, "哨兵解析", fmt.Sprintf("获取主库地址失败（masterName=%s）", masterName), err,
			"请核对 masterName 和哨兵凭证",
			map[string]any{"masterName": masterName})
		return Report{}
	}
	masterAddr := net.JoinHostPort(masterParts[0], masterParts[1])
	if !validEndpoint(masterAddr, true) {
		c.fail(StageKeyDiscovery, "哨兵解析", "哨兵返回了无效的主库地址", nil, "请检查 Sentinel 的地址通告配置", nil)
		return Report{}
	}
	c.add(Stage{
		Key: StageKeyDiscovery, Name: "哨兵解析", Status: StatusOK, DurationMS: duration,
		Detail: fmt.Sprintf("主库地址 %s", masterAddr),
		Fields: map[string]any{"masterName": masterName, "masterAddr": masterAddr},
	})

	// 数据端口探测：按映射表把主库地址改写成外部地址
	dataAddr, remapped := remapper.Rewrite(masterAddr)
	dataResults := probeProtocolPorts(ctx, t, []string{dataAddr})
	if ok, _ := summarizeTCP(c, StageKeyTCP+":data", "数据端口探测", dataResults); ok == 0 {
		return Report{}
	}
	if remapped {
		c.ok(StageKeyDiscovery, "地址重映射", fmt.Sprintf("%s → %s", masterAddr, dataAddr),
			map[string]any{"internal": masterAddr, "external": dataAddr})
	}

	client := redis.NewClient(&redis.Options{
		Addr:                  dataAddr,
		ContextTimeoutEnabled: true,
		Username:              t.Username,
		Password:              t.Password,
		DB:                    redisDB(t),
		DialTimeout:           t.Timeout,
		ReadTimeout:           t.Timeout,
		WriteTimeout:          t.Timeout,
		TLSConfig:             tlsConfig(t),
	})
	defer func() { _ = client.Close() }()

	if !p.authAndPing(ctx, t, c, client) {
		return Report{}
	}
	p.readServerInfo(ctx, c, client)
	return p.maybeWrite(ctx, t, c, client, "sentinel")
}

// authAndPing 完成认证与 PING，返回是否成功。
func (p *RedisProber) authAndPing(ctx context.Context, t Target, c *collector, client redisCommander) bool {
	var pong string
	var err error
	duration := timed(func() {
		pong, err = client.Ping(ctx).Result()
	})
	if err != nil {
		if isRedisAuthError(err) {
			c.fail(StageKeyAuth, "认证", "Redis 认证失败", err, "请核对用户名、密码与 DB 序号", nil)
			return false
		}
		c.fail(StageKeyHandshake, "协议握手", "Redis 协议握手失败", err, "请确认端口是否为 Redis 协议、是否启用了 TLS", nil)
		return false
	}
	fields := map[string]any{"response": pong}
	if t.Username != "" || t.Password != "" {
		c.add(Stage{Key: StageKeyAuth, Name: "认证", Status: StatusOK, DurationMS: duration, Detail: "认证通过", Fields: fields})
		return true
	}
	c.add(Stage{Key: StageKeyHandshake, Name: "协议握手", Status: StatusOK, DurationMS: duration, Detail: "PING 响应正常（未启用认证）", Fields: fields})
	return true
}

// readServerInfo 读取 INFO server 关键字段。
func (p *RedisProber) readServerInfo(ctx context.Context, c *collector, client redisCommander) {
	var info string
	var err error
	duration := timed(func() {
		info, err = client.Info(ctx, "server").Result()
	})
	if err != nil {
		c.warn(StageKeyRead, "读取服务端信息", "INFO server 执行失败", err, "请确认账号是否具备 INFO 权限", nil)
		return
	}
	fields := parseRedisInfo(info)
	detail := "INFO server 读取成功"
	if version, ok := fields["redis_version"].(string); ok && version != "" {
		detail = fmt.Sprintf("服务端版本 %s", version)
	}
	c.add(Stage{Key: StageKeyRead, Name: "读取服务端信息", Status: StatusOK, DurationMS: duration, Detail: detail, Fields: fields})
}

// maybeWrite 在允许写入时执行 SET/GET/DEL 闭环，并清理测试键。
func (p *RedisProber) maybeWrite(ctx context.Context, t Target, c *collector, client redisCommander, mode string) Report {
	if !t.AllowWrite {
		c.skip(StageKeyWrite, "写入验证", "未开启写操作，仅执行只读探测", "开启「允许写入」后可验证 SET/GET/DEL 闭环")
		return Report{CleanupStatus: CleanupSkipped}
	}

	key := testKey(t, "opshub:conntest")
	value := randomToken(8)
	report := Report{CleanupStatus: CleanupOK}

	var err error
	duration := timed(func() {
		err = client.Set(ctx, key, value, 5*time.Minute).Err()
	})
	if err != nil {
		c.fail(StageKeyWrite, "写入验证", "SET 失败", err,
			"请确认账号是否具备写权限，或目标是否只读副本", map[string]any{"key": key, "mode": mode})
	} else {
		c.add(Stage{
			Key: StageKeyWrite, Name: "写入验证", Status: StatusOK, DurationMS: duration,
			Detail: fmt.Sprintf("SET %s 成功", key),
			Fields: map[string]any{"key": key, "mode": mode},
		})

		var got string
		readDuration := timed(func() {
			got, err = client.Get(ctx, key).Result()
		})
		if err != nil || got != value {
			c.fail(StageKeyRead, "写入回读", "写入后回读不一致", err,
				"请确认集群读写分离配置与连接的目标节点",
				map[string]any{"key": key})
		} else {
			c.add(Stage{
				Key: StageKeyRead, Name: "写入回读", Status: StatusOK, DurationMS: readDuration,
				Detail: "写入内容回读一致", Fields: map[string]any{"key": key},
			})
		}
	}

	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	cleanupDuration := timed(func() {
		err = client.Del(cleanupCtx, key).Err()
	})
	if err != nil {
		c.fail(StageKeyCleanup, "清理测试数据", "删除测试键失败", err,
			fmt.Sprintf("请手工执行 DEL %s", key), map[string]any{"key": key})
		report.CleanupStatus = CleanupFailed
		return report
	}
	if exists, existsErr := client.Exists(cleanupCtx, key).Result(); existsErr != nil || exists > 0 {
		c.fail(StageKeyCleanup, "清理测试数据", "无法确认测试键已删除", existsErr,
			fmt.Sprintf("请手工执行 DEL %s", key), map[string]any{"key": key})
		report.CleanupStatus = CleanupFailed
		return report
	}
	c.add(Stage{
		Key: StageKeyCleanup, Name: "清理测试数据", Status: StatusOK, DurationMS: cleanupDuration,
		Detail: "测试键已删除", Fields: map[string]any{"key": key},
	})
	return report
}

func redisDB(t Target) int {
	if raw := t.Param("db"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 0 {
			return v
		}
	}
	return 0
}

// parseRedisInfo 解析 INFO 返回的 key:value 文本，只保留常用字段。
func parseRedisInfo(info string) map[string]any {
	keep := map[string]bool{
		"redis_version": true, "redis_mode": true, "os": true,
		"arch_bits": true, "process_id": true, "run_id": true,
		"tcp_port": true, "uptime_in_days": true,
	}
	out := map[string]any{}
	for _, line := range strings.Split(info, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 || !keep[parts[0]] {
			continue
		}
		out[parts[0]] = strings.TrimSpace(parts[1])
	}
	return out
}

func isRedisAuthError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "noauth") ||
		strings.Contains(msg, "wrongpass") ||
		strings.Contains(msg, "invalid username-password") ||
		strings.Contains(msg, "noperm")
}

func testKey(t Target, fallbackPrefix string) string {
	prefix := strings.TrimSpace(t.TestKey)
	if prefix == "" {
		prefix = fallbackPrefix
	}
	return fmt.Sprintf("%s:%d:%s", prefix, time.Now().Unix(), randomToken(12))
}

func randomToken(byteLen int) string {
	buf := make([]byte, byteLen)
	if _, err := rand.Read(buf); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(buf)
}
