package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/biz"
	"gorm.io/gorm"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

type PromEndpoint struct {
	Namespace string `json:"namespace"`
	Service   string `json:"service"`
	Port      int32  `json:"port"`
	Key       string `json:"key"`
}

func promEndpoints(items []v1.Service) []PromEndpoint {
	var out []PromEndpoint
	for _, s := range items {
		name := strings.ToLower(s.Name)
		if s.Spec.Type == v1.ServiceTypeExternalName || s.Spec.ClusterIP == "" || s.Spec.ClusterIP == "None" || len(s.Spec.Selector) == 0 {
			continue
		}
		if !strings.Contains(name, "prometheus") && s.Labels["app.kubernetes.io/name"] != "prometheus" && s.Labels["app"] != "prometheus" {
			continue
		}
		if strings.Contains(name, "operator") || strings.Contains(name, "exporter") || strings.Contains(name, "alertmanager") || strings.Contains(name, "adapter") {
			continue
		}
		for _, p := range s.Spec.Ports {
			if p.Protocol != v1.ProtocolTCP && p.Protocol != "" || p.Port != 9090 && p.Port != 80 && p.Port != 443 {
				continue
			}
			scheme := "http"
			if p.Port == 443 || strings.HasPrefix(p.Name, "https") {
				scheme = "https"
			}
			key := fmt.Sprintf("/api/v1/namespaces/%s/services/%s:%s:%s/proxy", s.Namespace, scheme, s.Name, p.Name)
			out = append(out, PromEndpoint{s.Namespace, s.Name, p.Port, key})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func DiscoverPromEndpoints(ctx context.Context, cfg *rest.Config) ([]PromEndpoint, error) {
	client, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	list, err := client.CoreV1().Services("").List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	return promEndpoints(list.Items), nil
}

// 仅保留经发现的 Service 路径，连接主机和凭据始终取自已注册集群。
var promProxyPath = regexp.MustCompile(`/api/v1/namespaces/[a-z0-9-]+/services/https?:[a-z0-9-]+:[a-z0-9-]*/proxy$`)

func RegisteredPromRequest(ctx context.Context, db *gorm.DB, id uint, endpoint, path string, params map[string]string) ([]byte, int, error) {
	cfg, err := biz.NewClusterBiz(db.WithContext(ctx)).GetClusterRESTConfig(ctx, id)
	if err != nil {
		return nil, 0, errors.New("读取已注册集群凭据失败")
	}
	return PromProxyRequest(ctx, cfg, endpoint, path, params)
}

func PromProxyRequest(ctx context.Context, cfg *rest.Config, endpoint, path string, params map[string]string) ([]byte, int, error) {
	proxy := promProxyPath.FindString(endpoint)
	if proxy == "" {
		return nil, 0, errors.New("无效的 Prometheus 服务入口")
	}
	switch path {
	case "/api/v1/query", "/api/v1/query_range", "/api/v1/metadata", "/api/v1/label/__name__/values":
	default:
		return nil, 0, errors.New("不支持此代理查询")
	}
	q := url.Values{}
	for k, v := range params {
		q.Set(k, v)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(cfg.Host, "/")+proxy+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, 0, errors.New("集群地址无效")
	}
	client, err := rest.HTTPClientFor(cfg)
	if err != nil {
		return nil, 0, errors.New("创建集群代理客户端失败")
	}
	safe := *client
	safe.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if safe.Timeout == 0 {
		safe.Timeout = 15 * time.Second
	}
	resp, err := safe.Do(req)
	if err != nil {
		return nil, 0, errors.New("无法访问集群代理，请检查 API 地址、证书或网络")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return nil, resp.StatusCode, fmt.Errorf("集群代理 HTTP %d，请核对集群凭据和 services/proxy 权限", resp.StatusCode)
		case http.StatusServiceUnavailable:
			var status metav1.Status
			_ = json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&status)
			switch {
			case strings.Contains(status.Message, "no endpoints available"):
				return nil, 503, errors.New("集群代理 HTTP 503，Service 无可用后端，请核对 Endpoints、端口及 Pod 就绪状态")
			case strings.Contains(status.Message, "no service port"):
				return nil, 503, errors.New("集群代理 HTTP 503，Service 端口不匹配，请重新发现入口")
			default:
				return nil, 503, errors.New("集群代理 HTTP 503，服务暂不可用，请检查 Prometheus 就绪状态及代理链路")
			}
		}
		return nil, resp.StatusCode, fmt.Errorf("集群代理返回 HTTP %d，请检查服务入口", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (32<<20)+1))
	if err != nil || len(data) > 32<<20 {
		return nil, 200, errors.New("读取指标失败或响应超过 32 MiB")
	}
	var status struct {
		Status string `json:"status"`
	}
	if json.Unmarshal(data, &status) != nil || status.Status != "success" {
		return nil, 200, errors.New("未获得成功的 Prometheus 响应")
	}
	return data, 200, nil
}
