// Copyright (c) 2026 DYCloud J.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy of
// this software and associated documentation files (the "Software"), to deal in
// the Software without restriction, including without limitation the rights to
// use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of
// the Software, and to permit persons to whom the Software is furnished to do so,
// subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS
// FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR
// COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER
// IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN
// CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.

package service

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// monitorDataSource 轻量映射 monitor 插件的 monitor_datasources 表。
// 通过 DB 只读关联，避免 kubernetes -> monitor 的 import 依赖。
type monitorDataSource struct {
	RegisteredClusterID *uint  `gorm:"column:registered_cluster_id"`
	ID                  uint   `gorm:"primarykey"`
	Name                string `gorm:"column:name"`
	URL                 string `gorm:"column:url"`
	AuthType            string `gorm:"column:auth_type"`
	Username            string `gorm:"column:username"`
	Password            string `gorm:"column:password"`
	Token               string `gorm:"column:token"`
	Headers             string `gorm:"column:headers"`
	Timeout             int    `gorm:"column:timeout"`
	SkipTLSVerify       bool   `gorm:"column:skip_tls_verify"`
	Enabled             bool   `gorm:"column:enabled"`
	Kubeconfig          string `gorm:"column:kubeconfig"`
	KubeNamespace       string `gorm:"column:kube_namespace"`
	UseKubeProxy        bool   `gorm:"column:use_kube_proxy"`
}

func (monitorDataSource) TableName() string { return "monitor_datasources" }

// promSample 即时查询的单个样本
type promSample struct {
	Metric map[string]string
	Value  float64
}

// buildPromQueryTarget 与 monitor 数据源一致，支持直连、完整 K8s Proxy URL 和 Service 名称。
func buildPromQueryTarget(ds *monitorDataSource, kubeHost string) (string, error) {
	const queryPath = "/api/v1/query"
	base := strings.TrimRight(ds.URL, "/")
	if strings.Contains(base, "/api/v1/namespaces/") && strings.Contains(base, "/proxy") {
		return base + queryPath, nil
	}
	if !ds.UseKubeProxy || strings.TrimSpace(ds.Kubeconfig) == "" {
		return base + queryPath, nil
	}
	u, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("解析数据源 URL 失败: %w", err)
	}
	host := u.Host
	port := ""
	if parsedHost, parsedPort, splitErr := net.SplitHostPort(u.Host); splitErr == nil {
		host, port = parsedHost, parsedPort
	}
	if net.ParseIP(host) != nil {
		return "", fmt.Errorf("K8s API 代理模式需要 Prometheus Service 名称或完整代理 URL，不能直接使用 ClusterIP")
	}
	parts := strings.Split(host, ".")
	serviceName := parts[0]
	if serviceName == "" {
		return "", fmt.Errorf("数据源 URL 缺少 Prometheus Service 名称")
	}
	namespace := strings.TrimSpace(ds.KubeNamespace)
	if namespace == "" {
		namespace = "monitoring"
	}
	if len(parts) > 1 && parts[1] != "svc" && parts[1] != "cluster" {
		namespace = parts[1]
	}
	serviceTarget := serviceName
	if port != "" {
		serviceTarget += ":" + port
	}
	proxyPath := fmt.Sprintf("/api/v1/namespaces/%s/services/http:%s/proxy%s", namespace, serviceTarget, queryPath)
	return strings.TrimRight(kubeHost, "/") + proxyPath, nil
}

// parsePromSamples 与 monitor 一致：显式 error 才失败，兼容代理省略 status/resultType 的响应。
func parsePromSamples(reader io.Reader) ([]promSample, error) {
	var body struct {
		Status string `json:"status"`
		Error  string `json:"error"`
		Data   struct {
			ResultType string `json:"resultType"`
			Result     []struct {
				Metric map[string]string `json:"metric"`
				Value  []interface{}     `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.NewDecoder(reader).Decode(&body); err != nil {
		return nil, fmt.Errorf("解析响应失败: %w", err)
	}
	status := strings.ToLower(strings.TrimSpace(body.Status))
	if status == "error" || (status == "" && strings.TrimSpace(body.Error) != "") {
		return nil, fmt.Errorf("PromQL 查询失败: %s", body.Error)
	}
	if status != "" && status != "success" {
		return nil, fmt.Errorf("PromQL 响应状态异常: %s", body.Status)
	}
	samples := make([]promSample, 0, len(body.Data.Result))
	for _, r := range body.Data.Result {
		if len(r.Value) < 2 {
			continue
		}
		valStr, ok := r.Value[1].(string)
		if !ok {
			continue
		}
		v, err := strconv.ParseFloat(valStr, 64)
		if err != nil {
			continue
		}
		samples = append(samples, promSample{Metric: r.Metric, Value: v})
	}
	return samples, nil
}

// promQueryURLCandidates 与 monitor 的 K8s Proxy 404 兼容路径保持一致。
func promQueryURLCandidates(target string) []string {
	candidates := make([]string, 0, 4)
	seen := map[string]struct{}{}
	add := func(candidate string) {
		if candidate == "" || candidate == target {
			return
		}
		if _, ok := seen[candidate]; ok {
			return
		}
		seen[candidate] = struct{}{}
		candidates = append(candidates, candidate)
	}
	if strings.Contains(target, "/services/http:") {
		add(strings.Replace(target, "/services/http:", "/services/", 1))
	}
	if strings.Contains(target, ":9090/proxy") {
		add(strings.Replace(target, ":9090/proxy", "/proxy", 1))
		if strings.Contains(target, "/services/http:") {
			add(strings.Replace(strings.Replace(target, "/services/http:", "/services/", 1), ":9090/proxy", "/proxy", 1))
		}
	}
	if strings.HasSuffix(strings.TrimRight(target, "/"), "/api/v1/query") {
		add(strings.Replace(target, "/api/v1/query", "/prometheus/api/v1/query", 1))
	}
	return candidates
}

// discoverPromQueryCandidates 在已配置的数据源命名空间中只读发现非 Headless Prometheus Service。
func discoverPromQueryCandidates(ctx context.Context, config *rest.Config, namespace, rawQuery string) []string {
	if config == nil {
		return nil
	}
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil
	}
	if strings.TrimSpace(namespace) == "" {
		namespace = "monitoring"
	}
	listCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	services, err := clientset.CoreV1().Services(namespace).List(listCtx, metav1.ListOptions{})
	if err != nil {
		return nil
	}
	candidates := make([]string, 0)
	seen := map[string]struct{}{}
	for _, svc := range services.Items {
		name := strings.ToLower(svc.Name)
		clusterIP := strings.TrimSpace(svc.Spec.ClusterIP)
		if clusterIP == "" || clusterIP == "None" ||
			strings.Contains(name, "alertmanager") || strings.Contains(name, "operator") ||
			strings.Contains(name, "node-exporter") || strings.Contains(name, "node_exporter") ||
			strings.Contains(name, "grafana") || strings.Contains(name, "x509") {
			continue
		}
		isPrometheus := strings.Contains(name, "prometheus")
		if !isPrometheus {
			for _, port := range svc.Spec.Ports {
				if port.Port == 9090 {
					isPrometheus = true
					break
				}
			}
		}
		if !isPrometheus {
			continue
		}
		for _, port := range svc.Spec.Ports {
			if port.Port != 9090 && port.Port != 80 && port.Port != 443 {
				continue
			}
			candidate := fmt.Sprintf("%s/api/v1/namespaces/%s/services/http:%s:%d/proxy/api/v1/query", strings.TrimRight(config.Host, "/"), namespace, svc.Name, port.Port)
			if _, ok := seen[candidate]; ok {
				continue
			}
			seen[candidate] = struct{}{}
			if rawQuery != "" {
				candidate += "?" + rawQuery
			}
			candidates = append(candidates, candidate)
		}
	}
	return candidates
}

// retryPromQueryOn404 对齐 monitor 的代理兼容性；所有重试共享原查询上下文与超时。
func retryPromQueryOn404(ctx context.Context, client *http.Client, req *http.Request, proxyConfig *rest.Config, namespace string) ([]promSample, bool) {
	candidates := discoverPromQueryCandidates(ctx, proxyConfig, namespace, req.URL.RawQuery)
	baseURL := *req.URL
	rawQuery := baseURL.RawQuery
	baseURL.RawQuery = ""
	pathCandidates := promQueryURLCandidates(baseURL.String())
	for i := range pathCandidates {
		if rawQuery != "" {
			pathCandidates[i] += "?" + rawQuery
		}
	}
	candidates = append(candidates, pathCandidates...)
	seen := map[string]struct{}{}
	for _, candidate := range candidates {
		if _, ok := seen[candidate]; ok {
			continue
		}
		seen[candidate] = struct{}{}
		altReq, err := http.NewRequestWithContext(ctx, req.Method, candidate, nil)
		if err != nil {
			continue
		}
		altReq.Header = req.Header.Clone()
		resp, err := client.Do(altReq)
		if err != nil {
			continue
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			samples, parseErr := parsePromSamples(resp.Body)
			_ = resp.Body.Close()
			if parseErr == nil {
				return samples, true
			}
			continue
		}
		_ = resp.Body.Close()
	}
	return nil, false
}

// queryPromQL 对指定 monitor 数据源执行 PromQL 即时查询，返回 vector 样本。
// 每次调用带独立 HTTP 超时，单查询失败不影响其他检查项。
func (s *InspectionService) queryPromQL(ctx context.Context, dsID uint, query string) ([]promSample, error) {
	var ds monitorDataSource
	if err := s.db.WithContext(ctx).First(&ds, dsID).Error; err != nil {
		return nil, fmt.Errorf("数据源不存在: %w", err)
	}
	if !ds.Enabled {
		return nil, fmt.Errorf("数据源已禁用")
	}

	timeout := time.Duration(ds.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	if ds.RegisteredClusterID != nil {
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		data, _, err := RegisteredPromRequest(ctx, s.db, *ds.RegisteredClusterID, ds.URL, "/api/v1/query", map[string]string{"query": query})
		if err != nil {
			return nil, err
		}
		return parsePromSamples(bytes.NewReader(data))
	}
	useKubeProxy := ds.UseKubeProxy && strings.TrimSpace(ds.Kubeconfig) != ""
	kubeHost := ""
	var client *http.Client
	var proxyConfig *rest.Config
	if useKubeProxy {
		config, err := clientcmd.RESTConfigFromKubeConfig([]byte(ds.Kubeconfig))
		if err != nil {
			return nil, fmt.Errorf("解析数据源 Kubeconfig 失败: %w", err)
		}
		// 与 monitor 的代理模式保持一致，认证由 client-go transport 处理。
		config.Insecure = true
		config.CAData = nil
		config.CAFile = ""
		config.TLSClientConfig.Insecure = true
		config.TLSClientConfig.CAData = nil
		config.TLSClientConfig.CAFile = ""
		config.Timeout = timeout
		client, err = rest.HTTPClientFor(config)
		if err != nil {
			return nil, fmt.Errorf("创建 K8s 代理客户端失败: %w", err)
		}
		proxyConfig = config
		kubeHost = config.Host
	} else {
		client = &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: ds.SkipTLSVerify}, //nolint:gosec // 与 monitor 插件数据源行为一致
			},
		}
	}
	client.Timeout = timeout

	target, err := buildPromQueryTarget(&ds, kubeHost)
	if err != nil {
		return nil, err
	}
	reqURL, err := url.Parse(target)
	if err != nil {
		return nil, fmt.Errorf("解析 PromQL 查询地址失败: %w", err)
	}
	params := reqURL.Query()
	params.Set("query", query)
	reqURL.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL.String(), nil)
	if err != nil {
		return nil, err
	}
	if !useKubeProxy {
		switch strings.ToLower(ds.AuthType) {
		case "basic":
			req.SetBasicAuth(ds.Username, ds.Password)
		case "bearer", "token":
			req.Header.Set("Authorization", "Bearer "+ds.Token)
		}
		if ds.Headers != "" {
			var hdrs map[string]string
			if err := json.Unmarshal([]byte(ds.Headers), &hdrs); err == nil {
				for k, v := range hdrs {
					req.Header.Set(k, v)
				}
			}
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		if samples, ok := retryPromQueryOn404(ctx, client, req, proxyConfig, ds.KubeNamespace); ok {
			return samples, nil
		}
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Prometheus 返回 HTTP %d", resp.StatusCode)
	}

	return parsePromSamples(resp.Body)
}
