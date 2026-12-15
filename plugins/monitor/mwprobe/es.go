package mwprobe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ElasticsearchProber 探测 Elasticsearch / OpenSearch（HTTP REST）。
type ElasticsearchProber struct{}

func init() { Register(&ElasticsearchProber{}) }

// Type 实现 Prober。
func (p *ElasticsearchProber) Type() string { return "elasticsearch" }

// Probe 通过 REST 接口读取集群信息与健康状态，只读。
func (p *ElasticsearchProber) Probe(ctx context.Context, t Target, emit func(Stage)) Report {
	c := newCollector(emit)
	addrs := normalizeAddrs(t, "9200")

	results := probeProtocolPorts(ctx, t, addrs)
	if ok, _ := summarizeTCP(c, StageKeyTCP, "TCP 端口探测", results); ok == 0 {
		return Report{}
	}

	scheme := "http"
	if t.TLS {
		scheme = "https"
	}
	base := scheme + "://" + firstReachable(results)
	if prefix := strings.Trim(t.Param("pathPrefix"), "/"); prefix != "" {
		base += "/" + prefix
	}
	client := newHTTPClient(t)
	defer client.CloseIdleConnections()

	// 根接口：版本与集群名
	rootFields, rootDetail, status, err := p.getJSON(ctx, client, t, base+"/")
	if err != nil {
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			c.fail(StageKeyAuth, "认证", "Elasticsearch 认证失败", err, "请核对用户名与密码", map[string]any{"status": status})
			return Report{}
		}
		c.fail(StageKeyHandshake, "协议握手", "Elasticsearch REST 接口不可用", err,
			"请确认端口是否为 ES HTTP 端口、是否启用了 TLS", map[string]any{"status": status})
		return Report{}
	}
	c.ok(StageKeyHandshake, "协议握手与认证", rootDetail, rootFields)

	// 集群健康
	healthFields, healthDetail, status, err := p.getJSON(ctx, client, t, base+"/_cluster/health")
	if err != nil {
		c.warn(StageKeyRead, "集群健康", "获取 _cluster/health 失败", err,
			"请确认账号是否具备 cluster monitor 权限", map[string]any{"status": status})
	} else {
		c.ok(StageKeyRead, "集群健康", healthDetail, healthFields)
	}

	c.skip(StageKeyWrite, "写入验证", "ES 探测仅执行只读 REST 查询", "如需验证写入请在业务侧验证")
	return Report{CleanupStatus: CleanupSkipped}
}

// getJSON 请求并解析 JSON，返回字段、摘要、HTTP 状态码与错误。
func (p *ElasticsearchProber) getJSON(ctx context.Context, client *http.Client, t Target, endpoint string) (map[string]any, string, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, "", 0, err
	}
	if t.Username != "" || t.Password != "" {
		req.SetBasicAuth(t.Username, t.Password)
	}
	if token := strings.TrimSpace(t.Secret); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if readErr != nil {
		return nil, "", resp.StatusCode, readErr
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, "", resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	raw := map[string]any{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, "", resp.StatusCode, fmt.Errorf("响应不是合法 JSON: %w", err)
	}

	fields := map[string]any{}
	detail := "接口响应正常"
	for _, key := range []string{"name", "cluster_name", "version", "cluster_uuid", "status", "number_of_nodes", "active_shards"} {
		if v, ok := raw[key]; ok {
			fields[key] = v
		}
	}
	if version, ok := raw["version"].(map[string]any); ok {
		if number, ok := version["number"].(string); ok {
			detail = "服务端版本 " + number
			fields["version"] = number
		}
	}
	if status, ok := raw["status"].(string); ok {
		detail = fmt.Sprintf("集群状态 %s", status)
	}
	return fields, detail, resp.StatusCode, nil
}

func newHTTPClient(t Target) *http.Client {
	transport := &http.Transport{
		TLSClientConfig: tlsConfig(t),
	}
	return &http.Client{Timeout: t.Timeout, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}
