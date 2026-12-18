package biz

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/data/repository"
)

func TestImportSelectedContext(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/version" || r.Header.Get("Authorization") != "Bearer test-admin" {
			t.Error("未使用当前上下文凭据")
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"gitVersion":"v1.27.0"}`)
	}))
	defer server.Close()
	config := fmt.Sprintf(`apiVersion: v1
kind: Config
clusters:
- name: test
  cluster: {server: "%s", insecure-skip-tls-verify: true}
contexts:
- name: node
  context: {cluster: test, user: "system:node:test"}
- name: admin
  context: {cluster: test, user: kubernetes-admin}
current-context: admin
users:
- name: system:node:test
  user:
    client-certificate: /missing-test/kubelet-client-current.pem
    client-key: /missing-test/kubelet-client-current.pem
- name: kubernetes-admin
  user: {token: test-admin}
`, server.URL)
	repo := repository.NewClusterRepository(nil)
	for _, encrypted := range []bool{false, true} {
		for _, node := range []bool{false, true} {
			raw := config
			if node {
				raw = strings.Replace(raw, "current-context: admin", "current-context: node", 1)
			}
			if encrypted {
				var err error
				raw, err = encryptKubeConfig(raw)
				if err != nil {
					t.Fatal(err)
				}
			}
			_, version, err := repo.TestConnection(&models.Cluster{KubeConfig: raw})
			if node {
				if err == nil || !strings.Contains(err.Error(), "system:node:test") || !strings.Contains(err.Error(), "上下文 \"node\"") || strings.Contains(err.Error(), "test-admin") {
					t.Fatalf("节点诊断错误: %v", err)
				}
				t.Logf("encrypted=%t node: %v", encrypted, err)
			} else if err != nil || version != "v1.27.0" {
				t.Fatalf("admin encrypted=%t: %v", encrypted, err)
			}
		}
	}
}
