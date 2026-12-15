package mwprobe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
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
	base := url.URL{Scheme: scheme, Host: firstReachable(results)}
	if prefix := strings.Trim(t.Param("pathPrefix"), "/"); prefix != "" {
		base.Path = "/" + prefix
	}
	client := newHTTPClient(t)
	defer client.CloseIdleConnections()

	// 根接口：版本与集群名
	started := time.Now()
	root := base
	root.Path += "/"
	rootFields, status, err := p.getJSON(ctx, client, t, root.String())
	version, _ := rootFields["version"].(string)
	cluster, _ := rootFields["cluster_name"].(string)
	if err == nil && (version == "" || cluster == "") {
		err = fmt.Errorf("根接口缺少 cluster_name 或 version.number")
	}
	if err != nil {
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			c.result(started, StageKeyAuth, "认证", "Elasticsearch 根接口拒绝访问", err, "请核对凭证及访问权限", map[string]any{"status": status})
			return Report{}
		}
		c.result(started, StageKeyHandshake, "协议握手", "Elasticsearch REST 接口不可用", err,
			"请核对 ES HTTP 端口、路径前缀和 TLS 配置", map[string]any{"status": status})
		return Report{}
	}
	c.result(started, StageKeyHandshake, "协议握手与认证", "服务端版本 "+version, nil, "", rootFields)

	// 集群健康
	started = time.Now()
	health := base
	health.Path += "/_cluster/health"
	healthFields, status, err := p.getJSON(ctx, client, t, health.String())
	state, _ := healthFields["status"].(string)
	healthCluster, _ := healthFields["cluster_name"].(string)
	if err == nil && (healthCluster != cluster || (state != "green" && state != "yellow" && state != "red")) {
		err = fmt.Errorf("健康接口返回的集群名或状态无效")
	}
	if err != nil {
		c.add(Stage{Key: StageKeyRead, Name: "集群健康", Status: StatusWarn, DurationMS: elapsedMS(started),
			Detail: "获取 _cluster/health 失败", Err: err.Error(), Hint: "请核对健康接口和 cluster monitor 权限", Fields: map[string]any{"httpStatus": status}})
	} else if state != "green" {
		c.add(Stage{Key: StageKeyRead, Name: "集群健康", Status: StatusWarn, DurationMS: elapsedMS(started),
			Detail: "集群状态 " + state, Fields: healthFields})
	} else {
		c.result(started, StageKeyRead, "集群健康", "集群状态 "+state, nil, "", healthFields)
	}

	c.skip(StageKeyWrite, "写入验证", "ES 探测仅执行只读 REST 查询", "如需验证写入请在业务侧验证")
	return Report{CleanupStatus: CleanupSkipped}
}

func (p *ElasticsearchProber) getJSON(ctx context.Context, client *http.Client, t Target, endpoint string) (map[string]any, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, 0, err
	}
	if t.Username != "" || t.Password != "" {
		req.SetBasicAuth(t.Username, t.Password)
	}
	if token := strings.TrimSpace(t.Secret); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	const maxJSON = 1 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxJSON+1))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if len(body) > maxJSON {
		return nil, resp.StatusCode, fmt.Errorf("响应超过 1 MiB")
	}
	var raw struct {
		Name         string `json:"name"`
		ClusterName  string `json:"cluster_name"`
		ClusterUUID  string `json:"cluster_uuid"`
		Status       string `json:"status"`
		Nodes        *int   `json:"number_of_nodes"`
		ActiveShards *int   `json:"active_shards"`
		Version      struct {
			Number string `json:"number"`
		} `json:"version"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("响应不是预期 JSON: %w", err)
	}
	fields := map[string]any{"cluster_name": raw.ClusterName}
	for key, value := range map[string]string{"name": raw.Name, "cluster_uuid": raw.ClusterUUID, "status": raw.Status, "version": raw.Version.Number} {
		if value != "" {
			fields[key] = value
		}
	}
	if raw.Nodes != nil {
		fields["number_of_nodes"] = *raw.Nodes
	}
	if raw.ActiveShards != nil {
		fields["active_shards"] = *raw.ActiveShards
	}
	return fields, resp.StatusCode, nil
}

func newHTTPClient(t Target) *http.Client {
	transport := &http.Transport{
		TLSClientConfig: tlsConfig(t),
	}
	return &http.Client{Timeout: t.Timeout, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}
