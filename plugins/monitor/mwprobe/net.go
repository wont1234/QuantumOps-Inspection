package mwprobe

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"time"
)

// maxTCPConcurrency 批量端口探测的最大并发数。
const maxTCPConcurrency = 16

// tcpResult 单个端点的 TCP 建连结果。
type tcpResult struct {
	Addr       string
	Success    bool
	DurationMS int64
	LocalAddr  string
	RemoteAddr string
	Err        error
}

type tlsHandshakeError struct {
	error
	local, remote string
}

func (err tlsHandshakeError) Error() string { return "TLS 握手失败: " + err.error.Error() }
func (err tlsHandshakeError) Unwrap() error { return err.error }

// tlsConfig 依据目标构造 TLS 配置。
func tlsConfig(t Target) *tls.Config {
	if !t.TLS {
		return nil
	}
	return &tls.Config{
		InsecureSkipVerify: t.TLSInsecure, //nolint:gosec // 由用户在页面上显式选择
		MinVersion:         tls.VersionTLS12,
		ServerName:         t.Param("tlsServerName"),
	}
}

// dialAddr 建立一条到 addr 的连接（可选 TLS）。
func dialAddr(ctx context.Context, addr string, timeout time.Duration, tlsCfg *tls.Config) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	dialer := &net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	if tlsCfg == nil {
		return conn, nil
	}
	host, _, splitErr := net.SplitHostPort(addr)
	if splitErr == nil {
		cfg := tlsCfg.Clone()
		if cfg.ServerName == "" {
			cfg.ServerName = host
		}
		tlsConn := tls.Client(conn, cfg)
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return nil, tlsHandshakeError{error: err, local: conn.LocalAddr().String(), remote: conn.RemoteAddr().String()}
		}
		return tlsConn, nil
	}
	return conn, nil
}

func firstReachable(results []tcpResult) string {
	for _, result := range results {
		if result.Success {
			return result.Addr
		}
	}
	return ""
}

func probeProtocolPorts(ctx context.Context, t Target, addrs []string) []tcpResult {
	timeout := min(t.Timeout/3, 5*time.Second)
	return probeTCPBatch(ctx, addrs, timeout, 0, nil)
}

// probeTCPBatch 并发探测一组地址的 TCP 可达性，失败的端点按 retries 重试。
func probeTCPBatch(ctx context.Context, addrs []string, timeout time.Duration, retries int, tlsCfg *tls.Config) []tcpResult {
	if retries < 0 {
		retries = 0
	}
	results := make([]tcpResult, len(addrs))
	sem := make(chan struct{}, maxTCPConcurrency)
	var wg sync.WaitGroup

	for i, addr := range addrs {
		wg.Add(1)
		go func(idx int, target string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				results[idx] = tcpResult{Addr: target, Err: ctx.Err()}
				return
			}
			defer func() { <-sem }()

			result := tcpResult{Addr: target}
			started := time.Now()
			var lastErr error
			for attempt := 0; attempt <= retries; attempt++ {
				if err := ctx.Err(); err != nil {
					lastErr = err
					break
				}
				remaining := timeout - time.Since(started)
				if deadline, ok := ctx.Deadline(); ok {
					remaining = min(remaining, time.Until(deadline))
				}
				if remaining <= 0 {
					if lastErr == nil {
						lastErr = context.DeadlineExceeded
					}
					break
				}
				attemptTimeout := remaining / time.Duration(retries+1-attempt)
				conn, err := dialAddr(ctx, target, attemptTimeout, tlsCfg)
				if err == nil {
					result.Success = true
					if local := conn.LocalAddr(); local != nil {
						result.LocalAddr = local.String()
					}
					if remote := conn.RemoteAddr(); remote != nil {
						result.RemoteAddr = remote.String()
					}
					_ = conn.Close()
					lastErr = nil
					break
				}
				lastErr = err
				if _, tlsFailed := err.(tlsHandshakeError); tlsFailed {
					break
				}
			}
			result.DurationMS = time.Since(started).Milliseconds()
			result.Err = lastErr
			results[idx] = result
		}(i, addr)
	}
	wg.Wait()
	return results
}

// summarizeTCP 把批量 TCP 结果汇总成一个阶段。
func summarizeTCP(c *collector, key, name string, results []tcpResult) (ok int, failed []tcpResult) {
	fields := map[string]any{}
	details := make([]string, 0, len(results))
	reachable := make([]string, 0, len(results))
	var longest int64
	for _, r := range results {
		longest = max(longest, r.DurationMS)
		if r.Success {
			ok++
			details = append(details, fmt.Sprintf("%s 可达（%dms，本端 %s）", r.Addr, r.DurationMS, r.LocalAddr))
			reachable = append(reachable, fmt.Sprintf("%s → %s（%dms）", r.Addr, r.RemoteAddr, r.DurationMS))
			continue
		}
		failed = append(failed, r)
	}
	sort.Slice(failed, func(i, j int) bool { return failed[i].Addr < failed[j].Addr })
	fields["total"] = len(results)
	fields["reachable"] = ok
	if ok > 0 {
		fields["connected"] = reachable
	}
	if len(failed) > 0 {
		unreachable := make([]string, 0, len(failed))
		for _, r := range failed {
			unreachable = append(unreachable, fmt.Sprintf("%s（%v）", r.Addr, r.Err))
		}
		fields["unreachable"] = unreachable
	}

	switch {
	case len(results) == 0:
		c.skip(key, name, "没有可探测的地址", "")
	case ok == len(results):
		c.add(Stage{Key: key, Name: name, Status: StatusOK, Detail: strings.Join(details, "；"), DurationMS: longest, Fields: fields})
	case ok == 0:
		c.add(Stage{Key: key, Name: name, Status: StatusFail, DurationMS: longest, Fields: fields,
			Detail: fmt.Sprintf("全部 %d 个端点 TCP 不可达", len(results)),
			Hint:   "请检查网络策略、防火墙与 IngressRouteTCP 端口是否开放"})
	default:
		c.add(Stage{Key: key, Name: name, Status: StatusWarn, DurationMS: longest, Fields: fields,
			Detail: fmt.Sprintf("%d/%d 个端点 TCP 可达", ok, len(results)), Hint: "请检查拓扑或对应的端口映射"})
	}
	return ok, failed
}

// ensurePort 补全缺省端口（IPv6 会自动加方括号）。
func ensurePort(addr, defaultPort string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return addr
	}
	if _, _, err := net.SplitHostPort(addr); err == nil {
		return addr
	}
	return net.JoinHostPort(strings.TrimPrefix(strings.TrimSuffix(addr, "]"), "["), defaultPort)
}

// normalizeAddrs 按缺省端口补全目标里的全部地址。
func normalizeAddrs(t Target, defaultPort string) []string {
	addrs := make([]string, 0, len(t.Addrs))
	for _, addr := range t.Addrs {
		addrs = append(addrs, ensurePort(addr, defaultPort))
	}
	return addrs
}
