package mwprobe

import (
	"context"
	"errors"
	"strconv"
	"time"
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

	started := time.Now()
	results := probeTCPBatch(ctx, addrs, t.Timeout, retries, tlsConfig(t))
	var tlsFailures []string
	var tlsOK int
	if t.TLS {
		for i := range results {
			var handshakeErr tlsHandshakeError
			switch {
			case results[i].Success:
				tlsOK++
			case errors.As(results[i].Err, &handshakeErr):
				tlsFailures = append(tlsFailures, results[i].Addr+"（"+handshakeErr.Error()+"）")
				results[i].Success = true
				results[i].Err = nil
				results[i].LocalAddr = handshakeErr.local
				results[i].RemoteAddr = handshakeErr.remote
			}
		}
	}
	ok, _ := summarizeTCP(c, StageKeyTCP, "TCP 端口探测", results)
	if ok == 0 {
		return Report{}
	}
	if t.TLS {
		status := StatusOK
		detail := "可达端点的 TLS 握手成功"
		if len(tlsFailures) > 0 {
			status = StatusWarn
			detail = "部分端点的 TLS 握手失败"
			if tlsOK == 0 {
				status = StatusFail
				detail = "TCP 已连接，但 TLS 握手失败"
			}
		}
		c.add(Stage{Key: StageKeyHandshake, Name: "TLS 握手", Status: status, Detail: detail,
			DurationMS: elapsedMS(started), Fields: map[string]any{"verifiedEndpoints": tlsOK, "failedEndpoints": tlsFailures}})
		return Report{}
	}
	c.skip(StageKeyHandshake, "协议握手", "通用 TCP 探测不校验协议", "需要协议级校验请选择对应中间件类型")
	return Report{}
}
