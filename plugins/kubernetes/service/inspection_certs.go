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
	"crypto/x509"
	"fmt"
	"net"
	"net/url"
	"time"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
)

// checkCerts 证书有效期检查：API Server 服务端证书（TLS 握手探测）+ admin.conf 客户端证书。
// 全程只读、零 SSH；单 endpoint 探测失败仅记录一条错误项，不影响其他检查。
func (s *InspectionService) checkCerts(ctx context.Context, clusterID uint, cfg model.ClusterInspectionConfig) *model.CertsResult {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	result := &model.CertsResult{
		Items: []model.CheckItem{},
		Certs: []model.CertInfo{},
	}

	restCfg, err := s.clusterService.GetAdminRESTConfig(clusterID)
	if err != nil {
		result.Items = append(result.Items, model.CheckItem{
			Category: "证书",
			Name:     "证书数据获取",
			Status:   model.CheckStatusError,
			Detail:   fmt.Sprintf("获取集群 REST Config 失败: %v", err),
		})
		return result
	}

	// 1. API Server 服务端证书
	if cert, err := probeServerCert(ctx, restCfg.Host); err != nil {
		result.Items = append(result.Items, model.CheckItem{
			Category:   "证书",
			Name:       "apiserver-server",
			Status:     model.CheckStatusError,
			Detail:     fmt.Sprintf("TLS 探测失败(%s): %v", restCfg.Host, err),
			Suggestion: "确认 API Server 地址可达、端口正确",
		})
	} else if cert != nil {
		result.Certs = append(result.Certs, *cert)
	}

	// 2. admin.conf 客户端证书（平台已持有，直接解析，无需访问节点）
	if len(restCfg.TLSClientConfig.CertData) > 0 {
		if cert, err := parseClientCert(restCfg.TLSClientConfig.CertData); err == nil && cert != nil {
			result.Certs = append(result.Certs, *cert)
		}
	}

	// 3. 阈值判定
	for _, c := range result.Certs {
		item := model.CheckItem{
			Category: "证书",
			Name:     c.Name,
			Value:    fmt.Sprintf("剩余%d天", c.DaysLeft),
			Expected: fmt.Sprintf(">%d天", cfg.CertExpiryWarnDays),
			Detail:   fmt.Sprintf("到期时间: %s", c.NotAfter.Format("2006-01-02")),
			Targets:  []model.CheckTarget{{Kind: "Certificate", Name: c.Name}},
		}
		switch {
		case c.DaysLeft < cfg.CertExpiryErrorDays:
			item.Status = model.CheckStatusError
			item.Suggestion = "证书即将到期，立即轮换（kubeadm certs renew 或重新签发）"
		case c.DaysLeft < cfg.CertExpiryWarnDays:
			item.Status = model.CheckStatusWarning
			item.Suggestion = "建议在最近维护窗口内轮换证书"
		default:
			item.Status = model.CheckStatusSuccess
		}
		result.Items = append(result.Items, item)
	}

	if len(result.Certs) == 0 && len(result.Items) == 0 {
		result.Items = append(result.Items, model.CheckItem{
			Category: "证书",
			Name:     "证书检查",
			Status:   model.CheckStatusWarning,
			Detail:   "未获取到任何证书信息（kubeconfig 可能使用 token 认证）",
		})
	}
	return result
}

// probeServerCert 通过 TLS 握手获取对端证书。
// 此处仅读取证书有效期，InsecureSkipVerify 是有意为之：证书不受信时也需要拿到到期时间。
func probeServerCert(ctx context.Context, host string) (*model.CertInfo, error) {
	u, err := url.Parse(host)
	if err != nil {
		return nil, fmt.Errorf("解析 API Server 地址失败: %w", err)
	}
	addr := u.Host
	if u.Port() == "" {
		addr = net.JoinHostPort(u.Hostname(), "443")
	}

	dialer := &net.Dialer{Timeout: 10 * time.Second}
	conn, err := tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // 仅探测证书有效期
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	// 尊重 ctx 取消/超时
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	peers := conn.ConnectionState().PeerCertificates
	if len(peers) == 0 {
		return nil, fmt.Errorf("对端未提供证书")
	}
	leaf := peers[0]
	return &model.CertInfo{
		Name:     "apiserver-server",
		Source:   "tls-handshake",
		Subject:  leaf.Subject.CommonName,
		Issuer:   leaf.Issuer.CommonName,
		NotAfter: leaf.NotAfter,
		DaysLeft: int(time.Until(leaf.NotAfter).Hours() / 24),
		Endpoint: addr,
	}, nil
}

// parseClientCert 解析 kubeconfig 中的客户端证书
func parseClientCert(certData []byte) (*model.CertInfo, error) {
	cert, err := x509.ParseCertificate(certData)
	if err != nil {
		return nil, err
	}
	return &model.CertInfo{
		Name:     "kubeconfig-client",
		Source:   "kubeconfig",
		Subject:  cert.Subject.CommonName,
		Issuer:   cert.Issuer.CommonName,
		NotAfter: cert.NotAfter,
		DaysLeft: int(time.Until(cert.NotAfter).Hours() / 24),
	}, nil
}
