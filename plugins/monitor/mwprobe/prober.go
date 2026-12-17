// Package mwprobe 提供中间件连通性测试能力。
//
// 每个中间件类型实现一个 Prober，探测过程拆成若干 Stage（TCP 建连、认证、协议握手、
// 读写、拓扑、清理），逐阶段通过 emit 回调吐出，调用方据此展示"实际连接情况"。
// 本包不依赖 monitor/server，避免循环引用。
package mwprobe

import (
	"context"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Stage 状态取值
const (
	StatusOK   = "ok"
	StatusWarn = "warn"
	StatusFail = "fail"
	StatusSkip = "skip"
)

// Stage Key 约定
const (
	StageKeyTCP       = "tcp"
	StageKeyAuth      = "auth"
	StageKeyHandshake = "handshake"
	StageKeyDiscovery = "discovery"
	StageKeyRead      = "read"
	StageKeyWrite     = "write"
	StageKeyTopology  = "topology"
	StageKeyCleanup   = "cleanup"
)

// 根因代码
const (
	RootTCPUnreachable        = "TCP_UNREACHABLE"
	RootSentinelOKDataBlocked = "SENTINEL_OK_DATA_PORT_BLOCKED"
	RootRemapMiss             = "REMAP_MISS"
	RootAuthFailed            = "AUTH_FAILED"
	RootHandshakeFailed       = "HANDSHAKE_FAILED"
	RootReadFailed            = "READ_FAILED"
	RootDiscoveryFailed       = "DISCOVERY_FAILED"
	RootWriteDenied           = "WRITE_DENIED"
	RootWriteFailed           = "WRITE_FAILED"
	RootCleanupFailed         = "CLEANUP_FAILED"
	RootPartialEndpoint       = "PARTIAL_ENDPOINT_UNREACHABLE"
	RootInternalError         = "INTERNAL_ERROR"
	RootInvalidTarget         = "INVALID_TARGET"
	RootOK                    = "OK"
)

// CleanupStatus 取值
const (
	CleanupSkipped  = "skipped"
	CleanupOK       = "ok"
	CleanupFailed   = "failed"
	CleanupRetained = "retained"
)

// Stage 表示一次探测中的一个可观测步骤。
type Stage struct {
	Key        string         `json:"key"`
	Name       string         `json:"name"`
	Status     string         `json:"status"`
	DurationMS int64          `json:"durationMs"`
	Detail     string         `json:"detail,omitempty"`
	Fields     map[string]any `json:"fields,omitempty"`
	Err        string         `json:"err,omitempty"`
	Hint       string         `json:"hint,omitempty"`
}

// AddrMap 描述"服务端通告的内部地址 → 外部可访问地址"的映射，
// 用于 Traefik 四层暴露场景下客户端二次连接失败的问题。
type AddrMap struct {
	Internal string `json:"internal"`
	External string `json:"external"`
	Remark   string `json:"remark,omitempty"`
}

// Target 描述一次探测的目标与参数。
type Target struct {
	Type        string            `json:"type"`
	Addrs       []string          `json:"addrs"`
	Username    string            `json:"username,omitempty"`
	Password    string            `json:"password,omitempty"`
	Secret      string            `json:"secret,omitempty"`
	TLS         bool              `json:"tls"`
	TLSInsecure bool              `json:"tlsInsecure"`
	Timeout     time.Duration     `json:"-"`
	Params      map[string]string `json:"params,omitempty"`
	AddrMap     []AddrMap         `json:"addrMap,omitempty"`
	AllowWrite  bool              `json:"allowWrite"`
	TestKey     string            `json:"testKey,omitempty"`
}

// Param 读取参数并去除首尾空白。
func (t Target) Param(key string) string {
	if t.Params == nil {
		return ""
	}
	return strings.TrimSpace(t.Params[key])
}

// Report 是一次探测的完整结果。
type Report struct {
	Type          string  `json:"type"`
	Success       bool    `json:"success"`
	RootCode      string  `json:"rootCode"`
	RootCause     string  `json:"rootCause"`
	FailedStage   string  `json:"failedStage,omitempty"`
	Stages        []Stage `json:"stages"`
	TotalMS       int64   `json:"totalMs"`
	CleanupStatus string  `json:"cleanupStatus"`
	HistorySaved  bool    `json:"historySaved,omitempty"`
}

func (r Report) HasWarnings() bool {
	for _, stage := range r.Stages {
		if stage.Status == StatusWarn || stage.Key == StageKeyCleanup && stage.Status == StatusFail {
			return true
		}
	}
	return false
}

// Prober 是某一类中间件的探测器。
type Prober interface {
	Type() string
	Probe(ctx context.Context, t Target, emit func(Stage)) Report
}

var (
	registryMu sync.RWMutex
	registry   = map[string]Prober{}
)

// Register 注册一个探测器。
func Register(p Prober) {
	if p == nil {
		return
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	registry[normalizeType(p.Type())] = p
}

// Get 按类型取探测器。
func Get(typ string) (Prober, bool) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	p, ok := registry[normalizeType(typ)]
	return p, ok
}

// Types 返回已注册的类型列表（升序）。
func Types() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()
	out := make([]string, 0, len(registry))
	for k := range registry {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func normalizeType(typ string) string {
	return strings.ToLower(strings.TrimSpace(typ))
}

// NormalizeTarget 归一化目标参数，返回首个非法原因（空表示合法）。
func NormalizeTarget(t *Target) string {
	t.Type = normalizeType(t.Type)
	if t.Type == "" {
		return "中间件类型不能为空"
	}
	if _, ok := Get(t.Type); !ok {
		return "不支持的中间件类型: " + t.Type
	}
	cleaned := make([]string, 0, len(t.Addrs))
	for _, addr := range t.Addrs {
		addr = strings.TrimSpace(addr)
		if addr != "" {
			if !validEndpoint(addr, false) {
				return "连接地址必须填写主机名或 IP，可附带数字端口"
			}
			cleaned = append(cleaned, addr)
		}
	}
	t.Addrs = cleaned
	if len(t.Addrs) == 0 {
		return "至少需要一个连接地址"
	}
	if len(t.Addrs) > 64 || len(t.AddrMap) > 256 {
		return "最多支持 64 个连接地址和 256 条地址映射"
	}
	mappings := make(map[string]string, len(t.AddrMap))
	for _, mapping := range t.AddrMap {
		internal, external := strings.TrimSpace(mapping.Internal), strings.TrimSpace(mapping.External)
		if !validEndpoint(internal, false) || !validEndpoint(external, true) {
			return "地址映射须使用主机名或 IP，外部地址必须包含数字端口"
		}
		internal = normalizeAddr(internal)
		if existing, ok := mappings[internal]; ok && existing != normalizeAddr(external) {
			return "同一个内部地址只能映射到一个外部端点"
		}
		mappings[internal] = normalizeAddr(external)
	}
	if t.Timeout <= 0 {
		t.Timeout = 8 * time.Second
	}
	if t.Timeout > 60*time.Second {
		t.Timeout = 60 * time.Second
	}
	if t.Params == nil {
		t.Params = map[string]string{}
	}
	if t.AllowWrite {
		switch t.Type {
		case "redis":
		case "kafka", "rocketmq":
			if t.Param("topic") == "" || t.Type == "rocketmq" && t.Param("topic") == "TBW102" {
				return "写入验证需要指定已存在的专用测试 Topic"
			}
		default:
			return "该中间件类型仅支持只读测试"
		}
	}
	if t.Type == "nacos" {
		return validateNacos(*t)
	}
	if t.Type == "redis" {
		mode := strings.ToLower(t.Param("mode"))
		switch mode {
		case "sentinel":
			if t.Param("masterName") == "" {
				return "Sentinel 模式必须填写主库名"
			}
		case "", "standalone", "cluster":
		default:
			return "Redis 模式必须为 standalone、cluster 或 sentinel"
		}
		if db := t.Param("db"); db != "" {
			index, err := strconv.Atoi(db)
			if err != nil || index < 0 || mode == "cluster" && index != 0 {
				return "Redis DB 必须为非负整数，Cluster 模式仅支持 DB 0"
			}
		}
	}
	return ""
}

func validEndpoint(addr string, requirePort bool) bool {
	if addr == "" || strings.ContainsAny(addr, "/\\?#@, \t\r\n") {
		return false
	}
	host, port, err := net.SplitHostPort(addr)
	if err == nil {
		n, portErr := strconv.ParseUint(port, 10, 16)
		return portErr == nil && n > 0 && validProbeHost(host)
	}
	if requirePort {
		return false
	}
	if strings.HasPrefix(addr, "[") && strings.HasSuffix(addr, "]") {
		ip, err := netip.ParseAddr(addr[1 : len(addr)-1])
		return err == nil && ip.Is6()
	}
	return validProbeHost(addr)
}

func validProbeHost(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return !strings.ContainsAny(ip.Zone(), "[]%")
	}
	host = strings.TrimSuffix(host, ".")
	if len(host) == 0 || len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, char := range label {
			if (char < 'a' || char > 'z') && (char < 'A' || char > 'Z') &&
				(char < '0' || char > '9') && char != '-' && char != '_' {
				return false
			}
		}
	}
	return true
}

// Run 执行一次探测并返回完整报告。
func Run(ctx context.Context, t Target) Report {
	started := time.Now()
	report := Report{Type: normalizeType(t.Type), Stages: []Stage{}, CleanupStatus: CleanupSkipped}

	if reason := NormalizeTarget(&t); reason != "" {
		report.Stages = append(report.Stages, Stage{
			Key:    StageKeyTCP,
			Name:   "参数校验",
			Status: StatusFail,
			Detail: reason,
		})
		report.RootCode = RootInvalidTarget
		report.RootCause = reason
		report.FailedStage = StageKeyTCP
		report.TotalMS = elapsedMS(started)
		return report
	}

	prober, _ := Get(t.Type)
	ctx, cancel := context.WithTimeout(ctx, t.Timeout)
	defer cancel()

	proberReport := prober.Probe(ctx, t, func(stage Stage) {
		report.Stages = append(report.Stages, stage)
	})
	if len(proberReport.Stages) > 0 {
		// 探测器若自行收集了阶段，以探测器的为准
		report.Stages = proberReport.Stages
	}
	report.Type = t.Type
	if proberReport.CleanupStatus != "" {
		report.CleanupStatus = proberReport.CleanupStatus
	}
	report.TotalMS = elapsedMS(started)
	diagnose(&report)
	return report
}

// diagnose 根据阶段结果推断根因。
func diagnose(report *Report) {
	stages := report.Stages
	report.Success = true
	report.RootCode = RootOK
	report.RootCause = ""

	tcpOK := map[string]bool{}
	tcpFail := map[string]bool{}
	tcpReachable := false
	remapMiss := false
	var failedWrite *Stage
	cleanupFailed := false
	failedNonCleanup := false

	for _, s := range stages {
		switch {
		case strings.HasPrefix(s.Key, StageKeyTCP):
			label := strings.TrimPrefix(s.Key, StageKeyTCP+":")
			if s.Status == StatusOK || s.Status == StatusWarn {
				tcpReachable = true
				tcpOK[label] = true
			} else if s.Status == StatusFail {
				tcpFail[label] = true
			}
		case s.Key == StageKeyDiscovery:
			if v, ok := s.Fields["remapMiss"].(bool); ok && v {
				remapMiss = true
			}
		case s.Key == StageKeyWrite:
			if s.Status == StatusFail {
				failedWrite = &s
			}
		case s.Key == StageKeyCleanup:
			if s.Status == StatusFail {
				cleanupFailed = true
			}
		}
		if s.Status == StatusFail {
			if s.Key != StageKeyCleanup {
				failedNonCleanup = true
			}
			if report.FailedStage == "" {
				report.FailedStage = s.Key
			}
		}
	}

	// 清理失败不影响连通性判定，但需要单独提示手工清理
	report.Success = !failedNonCleanup
	if report.Success {
		if cleanupFailed {
			report.RootCode = RootCleanupFailed
			report.RootCause = "连通正常，但测试数据清理失败，请按提示手工清理"
			return
		}
		report.RootCode = RootOK
		report.RootCause = ""
		return
	}

	switch {
	case len(tcpFail) > 0 && !tcpReachable:
		report.RootCode = RootTCPUnreachable
		report.RootCause = "所有端点 TCP 端口均不可达，请检查网络策略、防火墙与 IngressRouteTCP 端口是否开放"
	case tcpOK["sentinel"] && tcpFail["data"]:
		report.RootCode = RootSentinelOKDataBlocked
		report.RootCause = "哨兵端口可达但数据端口不可达，疑似防火墙或 IngressRouteTCP 漏开数据端口"
	case firstFailedStage(stages, StageKeyAuth) != nil:
		report.RootCode = RootAuthFailed
		report.RootCause = "认证失败，请核对用户名、密码与认证机制"
	case remapMiss:
		report.RootCode = RootRemapMiss
		report.RootCause = "部分服务端通告地址无法直连且没有配置映射，请检查对应的外部 VIP 和端口"
	case len(tcpFail) > 0 && tcpReachable:
		report.RootCode = RootPartialEndpoint
		report.RootCause = "部分端点 TCP 不可达，集群可能不完整或端口映射有遗漏"
	case firstFailedStage(stages, StageKeyHandshake) != nil:
		report.RootCode = RootHandshakeFailed
		report.RootCause = "协议握手失败，请核对端口是否为对应中间件协议、是否启用了 TLS"
	case failedWrite != nil && isWriteDenied(failedWrite.Err):
		report.RootCode = RootWriteDenied
		report.RootCause = "服务端拒绝写入，请核对账号权限、ACL 与主从角色"
	case failedWrite != nil:
		report.RootCode = RootWriteFailed
		report.RootCause = "未确认写入成功，请查看写入阶段的服务端响应"
	case firstFailedStage(stages, StageKeyRead) != nil:
		report.RootCode = RootReadFailed
		report.RootCause = "连接建立成功但读取失败，请核对库名、Topic 或权限"
	case firstFailedStage(stages, StageKeyDiscovery) != nil:
		report.RootCode = RootDiscoveryFailed
		report.RootCause = "连接建立成功，但未能发现目标数据端点，请检查发现步骤"
	default:
		report.RootCode = RootInternalError
		report.RootCause = "探测过程中出现异常，详见失败阶段"
	}
}

func isWriteDenied(message string) bool {
	message = strings.ToLower(message)
	return strings.Contains(message, "noperm") || strings.Contains(message, "readonly") ||
		strings.Contains(message, "authorization failed") || strings.Contains(message, "access denied") ||
		strings.Contains(message, "not authorized") || message == "rocketmq 响应码 16"
}

func firstFailedStage(stages []Stage, key string) *Stage {
	for i := range stages {
		if stages[i].Key == key && stages[i].Status == StatusFail {
			return &stages[i]
		}
	}
	return nil
}

func elapsedMS(started time.Time) int64 {
	ms := time.Since(started).Milliseconds()
	if ms < 0 {
		return 0
	}
	return ms
}

// collector 用于探测器内部累积阶段。
type collector struct {
	emit func(Stage)
}

func newCollector(emit func(Stage)) *collector {
	if emit == nil {
		emit = func(Stage) {}
	}
	return &collector{emit: emit}
}

// add 记录一个阶段并回调。
func (c *collector) add(stage Stage) Stage {
	if stage.Status == "" {
		stage.Status = StatusOK
	}
	c.emit(stage)
	return stage
}

// ok 记录一个成功阶段。
func (c *collector) ok(key, name, detail string, fields map[string]any) Stage {
	return c.add(Stage{Key: key, Name: name, Status: StatusOK, Detail: detail, Fields: fields})
}

// fail 记录一个失败阶段。
func (c *collector) fail(key, name, detail string, err error, hint string, fields map[string]any) Stage {
	stage := Stage{Key: key, Name: name, Status: StatusFail, Detail: detail, Fields: fields, Hint: hint}
	if err != nil {
		stage.Err = err.Error()
	}
	return c.add(stage)
}

// warn 记录一个告警阶段（不判定失败）。
func (c *collector) warn(key, name, detail string, err error, hint string, fields map[string]any) Stage {
	stage := Stage{Key: key, Name: name, Status: StatusWarn, Detail: detail, Fields: fields, Hint: hint}
	if err != nil {
		stage.Err = err.Error()
	}
	return c.add(stage)
}

// skip 记录一个跳过阶段。
func (c *collector) skip(key, name, detail, hint string) Stage {
	return c.add(Stage{Key: key, Name: name, Status: StatusSkip, Detail: detail, Hint: hint})
}

func (c *collector) result(started time.Time, key, name, detail string, err error, hint string, fields map[string]any) bool {
	stage := Stage{Key: key, Name: name, Detail: detail, DurationMS: elapsedMS(started), Fields: fields}
	if err != nil {
		stage.Status = StatusFail
		stage.Err = err.Error()
		stage.Hint = hint
	}
	c.add(stage)
	return err == nil
}

// timed 计时执行 fn，返回耗时（毫秒）。
func timed(fn func()) int64 {
	started := time.Now()
	fn()
	return time.Since(started).Milliseconds()
}
