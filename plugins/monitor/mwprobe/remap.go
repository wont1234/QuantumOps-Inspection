package mwprobe

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// checkTopologyTCP 核实服务端通告地址经过映射后是否能从平台建立 TCP 连接。
func checkTopologyTCP(ctx context.Context, t Target, c *collector, r *Remapper, name string, advertised []string) bool {
	started := time.Now()
	addrs := make([]string, 0, len(advertised))
	originals := make(map[string][]string)
	mapped := make(map[string]bool)
	for _, addr := range advertised {
		actual, hit := r.Rewrite(addr)
		if _, exists := originals[actual]; !exists {
			addrs = append(addrs, actual)
		}
		if !slices.Contains(originals[actual], addr) {
			originals[actual] = append(originals[actual], addr)
			mapped[addr] = hit
		}
	}
	if len(addrs) == 0 {
		c.fail(StageKeyDiscovery, name, "服务端未通告可测试的端点", nil, "", nil)
		return false
	}
	if len(addrs) > 128 {
		c.warn(StageKeyDiscovery, name, "最多测试前 128 个通告端点", nil, "", map[string]any{"total": len(addrs)})
		addrs = addrs[:128]
	}
	results := probeProtocolPorts(ctx, t, addrs)
	missing := make([]string, 0)
	for _, result := range results {
		if !result.Success {
			for _, addr := range originals[result.Addr] {
				if !mapped[addr] {
					missing = append(missing, addr)
				}
			}
		}
	}
	if len(missing) > 0 {
		c.add(Stage{Key: StageKeyDiscovery, Name: "地址映射检查", Status: StatusWarn,
			DurationMS: elapsedMS(started), Detail: "部分不可达端点未配置映射",
			Fields: map[string]any{"remapMiss": true, "unmappedUnreachable": missing}})
	}
	ok, _ := summarizeTCP(c, StageKeyTCP+":advertised", name, results)
	if hits := r.Hits(); len(hits) > 0 {
		c.ok(StageKeyDiscovery, "地址映射", "已使用外部地址进行探测", map[string]any{"mappings": hits})
	}
	return ok > 0
}

// Remapper 负责把服务端通告的内部地址改写成外部可访问地址。
//
// Traefik 四层暴露（IngressRouteTCP）场景下，Redis Cluster / Kafka / RocketMQ
// 会把 Pod IP:Port 或内部 Service 地址回传给客户端，客户端二次连接必然失败。
// 匹配顺序：精确 ip:port → 仅 host → 未命中则原样返回并标记 miss。
type Remapper struct {
	exact map[string]string
	host  map[string]string
	mu    sync.Mutex
	miss  []string
	hit   map[string]string
}

// NewRemapper 按映射表构造 Remapper。
func NewRemapper(maps []AddrMap) *Remapper {
	r := &Remapper{
		exact: map[string]string{},
		host:  map[string]string{},
		hit:   map[string]string{},
	}
	for _, m := range maps {
		internal := strings.TrimSpace(m.Internal)
		external := strings.TrimSpace(m.External)
		if internal == "" || external == "" {
			continue
		}
		if _, _, err := net.SplitHostPort(internal); err == nil {
			r.exact[normalizeAddr(internal)] = external
			continue
		}
		r.host[normalizeHost(internal)] = external
	}
	return r
}

// Rewrite 返回改写后的地址。第二个返回值表示是否命中映射。
func (r *Remapper) Rewrite(addr string) (string, bool) {
	addr = strings.TrimSpace(addr)
	if addr == "" || r == nil {
		return addr, false
	}
	normalized := normalizeAddr(addr)
	if external, ok := r.exact[normalized]; ok {
		r.record(normalized, external)
		return external, true
	}

	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		host, port = addr, ""
	}
	external, ok := r.host[normalizeHost(host)]
	if !ok {
		r.recordMiss(normalized)
		return addr, false
	}
	// 仅 host 映射：替换主机，保留原端口
	rewritten := external
	if extHost, extPort, err := net.SplitHostPort(external); err == nil {
		if port == "" {
			rewritten = extHost
		} else if extPort == port {
			rewritten = net.JoinHostPort(extHost, port)
		} else {
			rewritten = net.JoinHostPort(extHost, extPort)
		}
	}
	r.record(normalized, rewritten)
	return rewritten, true
}

func (r *Remapper) record(internal, external string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hit[internal] = external
}

func (r *Remapper) recordMiss(addr string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.miss {
		if existing == addr {
			return
		}
	}
	r.miss = append(r.miss, addr)
}

// Misses 返回未命中映射的内部地址列表。
func (r *Remapper) Misses() []string {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.miss))
	copy(out, r.miss)
	return out
}

// Hits 返回已命中的映射记录（内部地址 → 外部地址）。
func (r *Remapper) Hits() map[string]string {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]string, len(r.hit))
	for k, v := range r.hit {
		out[k] = v
	}
	return out
}

// HasMiss 是否存在未命中的内部地址。
func (r *Remapper) HasMiss() bool {
	return len(r.Misses()) > 0
}

func normalizeAddr(addr string) string {
	addr = strings.TrimSpace(addr)
	if host, port, err := net.SplitHostPort(addr); err == nil {
		if number, err := strconv.ParseUint(port, 10, 16); err == nil {
			port = strconv.FormatUint(number, 10)
		}
		return net.JoinHostPort(normalizeHost(host), port)
	}
	return normalizeHost(addr)
}

func normalizeHost(host string) string {
	host = strings.TrimSpace(host)
	if ip, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")); err == nil {
		return ip.String()
	}
	return strings.TrimSuffix(strings.ToLower(host), ".")
}
