package mwprobe

import (
	"context"
	"strconv"
)

// TCPProber 通用 TCP 端口连通性探测。
type TCPProber struct{}

func init() { Register(&TCPProber{}) }

// Type 实现 Prober。
func (p *TCPProber) Type() string { return "tcp" }

// Probe 逐个端点做 TCP 建连，失败端点按 params.retries 重试（默认 1，上限 5）。
func (p *TCPProber) Probe(ctx context.Context, t Target, emit func(Stage)) Report {
	c := newCollector(emit)

	defaultPort := t.Param("defaultPort")
	if defaultPort == "" {
		defaultPort = "80"
	}
	addrs := make([]string, 0, len(t.Addrs))
	for _, addr := range t.Addrs {
		addrs = append(addrs, ensurePort(addr, defaultPort))
	}

	retries := 1
	if raw := t.Param("retries"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 0 {
			retries = v
		}
	}
	if retries > 5 {
		retries = 5
	}

	results := probeTCPBatch(ctx, addrs, t.Timeout, retries, tlsConfig(t))
	ok, _ := summarizeTCP(c, StageKeyTCP, "TCP 端口探测", results)
	if ok == 0 {
		return Report{}
	}
	c.skip(StageKeyHandshake, "协议握手", "通用 TCP 探测不校验协议", "需要协议级校验请选择对应中间件类型")
	return Report{}
}
