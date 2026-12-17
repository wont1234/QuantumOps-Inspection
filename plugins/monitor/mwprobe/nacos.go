package mwprobe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type NacosProber struct{}

func init()                       { Register(&NacosProber{}) }
func (*NacosProber) Type() string { return "nacos" }

func validateNacos(t Target) string {
	switch t.Param("apiVersion") {
	case "", "v2":
	case "v3":
		if t.Param("serviceName") == "" {
			return "Nacos 3.x 请填写需要查询的服务名"
		}
	default:
		return "请选择 Nacos v2 或 v3 接口"
	}
	if (t.Username == "") != (t.Password == "") {
		return "Nacos 用户名和密码应同时填写或同时留空"
	}
	if raw := t.Param("grpcPort"); raw != "" {
		port, err := strconv.ParseUint(raw, 10, 16)
		if err != nil || port == 0 {
			return "Nacos gRPC 端口范围为 1 至 65535"
		}
	}
	return ""
}

// 只解析需要的字段。URL、响应正文和临时令牌均不得进入阶段详情。
func nacosRequest(ctx context.Context, client *http.Client, u url.URL, form url.Values, token string, v3 bool, dst any) (int, error) {
	method := http.MethodGet
	var body io.Reader
	if form != nil {
		method = http.MethodPost
		body = strings.NewReader(form.Encode())
	}
	if !v3 && token != "" {
		q := u.Query()
		q.Set("accessToken", token)
		u.RawQuery = q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return 0, errors.New("Nacos 请求地址无效")
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if v3 && token != "" {
		req.Header.Set("accessToken", token)
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, errors.New("Nacos 请求失败，请检查 TLS、代理和超时")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	const limit = 2 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(raw) > limit {
		return 200, errors.New("读取失败或响应超过 2 MiB")
	}
	if json.Unmarshal(raw, dst) != nil {
		return 200, errors.New("Nacos 响应格式错误")
	}
	return 200, nil
}

type nacosHost struct {
	Healthy *bool `json:"healthy"`
	Enabled *bool `json:"enabled"`
}

func nacosSummary(raw json.RawMessage, v3, instances bool) (string, bool, error) {
	var data struct {
		Count    *int        `json:"count"`
		Services []string    `json:"services"`
		Hosts    []nacosHost `json:"hosts"`
	}
	invalid := errors.New("缺少有效的 Nacos 服务或实例数据")
	if v3 {
		if json.Unmarshal(raw, &data.Hosts) != nil {
			return "", false, invalid
		}
	} else if json.Unmarshal(raw, &data) != nil {
		return "", false, invalid
	}
	if !instances {
		if data.Count == nil || *data.Count < 0 || data.Services == nil || *data.Count < len(data.Services) {
			return "", false, invalid
		}
		return fmt.Sprintf("分组内共 %d 个服务", *data.Count), *data.Count == 0, nil
	}
	if data.Hosts == nil {
		return "", false, invalid
	}
	healthy := 0
	for _, host := range data.Hosts {
		if host.Healthy == nil {
			return "", false, invalid
		}
		if *host.Healthy && (host.Enabled == nil || *host.Enabled) {
			healthy++
		}
	}
	return fmt.Sprintf("健康且启用 %d / %d 个实例", healthy, len(data.Hosts)), healthy == 0 || healthy < len(data.Hosts), nil
}

func (*NacosProber) Probe(ctx context.Context, t Target, emit func(Stage)) Report {
	c := newCollector(emit)
	results := probeProtocolPorts(ctx, t, normalizeAddrs(t, "8848"))
	if ok, _ := summarizeTCP(c, StageKeyTCP, "Nacos API 端口", results); ok == 0 {
		return Report{}
	}
	base := url.URL{Scheme: "http", Host: firstReachable(results), Path: "/nacos"}
	if t.TLS {
		base.Scheme = "https"
	}
	if prefix := t.Param("pathPrefix"); prefix != "" {
		base.Path = strings.TrimRight("/"+strings.Trim(prefix, "/"), "/")
	}
	client := newHTTPClient(t)
	defer client.CloseIdleConnections()
	v3 := t.Param("apiVersion") == "v3"
	var login struct {
		Token string `json:"accessToken"`
	}
	if t.Username != "" {
		started := time.Now()
		u := base
		if v3 {
			u.Path += "/v3/auth/user/login"
		} else {
			u.Path += "/v1/auth/login"
		}
		status, err := nacosRequest(ctx, client, u, url.Values{"username": {t.Username}, "password": {t.Password}}, "", v3, &login)
		if err == nil && strings.TrimSpace(login.Token) == "" {
			err = errors.New("未返回访问令牌")
		}
		if err != nil {
			key := StageKeyAuth
			if status == 0 || status == 404 || status >= 500 {
				key = StageKeyHandshake
			}
			c.result(started, key, "Nacos 登录", "登录失败", err, "核对版本、路径前缀、认证插件和凭证", nil)
			return Report{}
		}
		c.result(started, StageKeyAuth, "Nacos 登录", "已获得临时令牌", nil, "", nil)
	} else {
		c.skip(StageKeyAuth, "Nacos 登录", "未填写凭证，使用匿名查询", "")
	}
	started := time.Now()
	q := url.Values{}
	for _, key := range []string{"namespaceId", "groupName", "serviceName"} {
		if v := t.Param(key); v != "" {
			q.Set(key, v)
		}
	}
	if q.Get("groupName") == "" {
		q.Set("groupName", "DEFAULT_GROUP")
	}
	instances := q.Get("serviceName") != ""
	u := base
	switch {
	case v3:
		u.Path += "/v3/client/ns/instance/list"
	case instances:
		u.Path += "/v2/ns/instance/list"
	default:
		u.Path += "/v2/ns/service/list"
		q.Set("pageNo", "1")
		q.Set("pageSize", "1")
	}
	u.RawQuery = q.Encode()
	var res struct {
		Code *int            `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	status, err := nacosRequest(ctx, client, u, nil, login.Token, v3, &res)
	if err == nil {
		if res.Code == nil {
			err = errors.New("缺少 Nacos 响应码")
		} else if *res.Code != 0 {
			err = fmt.Errorf("Nacos 返回码 %d", *res.Code)
		}
	}
	var detail string
	var warn bool
	if err == nil {
		detail, warn, err = nacosSummary(res.Data, v3, instances)
	}
	fields := map[string]any{"endpoint": base.Host, "api": u.Path, "httpStatus": status}
	if err != nil {
		key := StageKeyRead
		if status == 401 || status == 403 || res.Code != nil && (*res.Code == 401 || *res.Code == 403) {
			key = StageKeyAuth
		}
		c.result(started, key, "注册中心查询", "查询失败", err, "核对 API 版本、路径、命名空间 ID、服务名及读取权限", fields)
	} else if warn {
		c.add(Stage{Key: StageKeyRead, Name: "注册中心查询", Status: StatusWarn, DurationMS: elapsedMS(started), Detail: detail, Hint: "请核对分组和实例健康状态", Fields: fields})
	} else {
		c.result(started, StageKeyRead, "注册中心查询", detail, nil, "", fields)
	}
	if port := t.Param("grpcPort"); port != "" {
		host, _, _ := net.SplitHostPort(base.Host)
		summarizeTCP(c, StageKeyTCP+":grpc", "客户端 gRPC 端口（仅 TCP）", probeTCPBatch(ctx, []string{net.JoinHostPort(host, port)}, t.Timeout, 0, nil))
	}
	return Report{}
}
