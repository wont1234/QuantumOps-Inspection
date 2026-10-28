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
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// monitorDataSource 轻量映射 monitor 插件的 monitor_datasources 表。
// 通过 DB 只读关联，避免 kubernetes -> monitor 的 import 依赖。
type monitorDataSource struct {
	ID            uint   `gorm:"primarykey"`
	Name          string `gorm:"column:name"`
	URL           string `gorm:"column:url"`
	AuthType      string `gorm:"column:auth_type"`
	Username      string `gorm:"column:username"`
	Password      string `gorm:"column:password"`
	Token         string `gorm:"column:token"`
	Headers       string `gorm:"column:headers"`
	Timeout       int    `gorm:"column:timeout"`
	SkipTLSVerify bool   `gorm:"column:skip_tls_verify"`
	Enabled       bool   `gorm:"column:enabled"`
}

func (monitorDataSource) TableName() string { return "monitor_datasources" }

// promSample 即时查询的单个样本
type promSample struct {
	Metric map[string]string
	Value  float64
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
	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: ds.SkipTLSVerify}, //nolint:gosec // 与 monitor 插件数据源行为一致
		},
	}

	base := strings.TrimRight(ds.URL, "/")
	reqURL := fmt.Sprintf("%s/api/v1/query?query=%s", base, url.QueryEscape(query))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}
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

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Prometheus 返回 HTTP %d", resp.StatusCode)
	}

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
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("解析响应失败: %w", err)
	}
	if body.Status != "success" {
		return nil, fmt.Errorf("PromQL 查询失败: %s", body.Error)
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