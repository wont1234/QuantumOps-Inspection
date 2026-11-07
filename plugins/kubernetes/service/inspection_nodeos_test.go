package service

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/callbacks"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
)

func TestNodeOSActualUsageAndTargets(t *testing.T) {
	runtime := &nodeRuntimeMetrics{ByNode: map[string]*model.NodeOSMetric{
		"node-a": {
			NodeName: "node-a", CPUCores: 8, CPUUsedCores: 7.5, CPUUsedCollected: true,
			CPUUsagePercent: 93.75, CPUUsageCollected: true,
			MemUsedPercent: 80, MemoryUsageCollected: true, MemoryUsed: "12Gi", MemoryTotal: "16Gi",
			DiskMaxPercent: 91, DiskMaxMount: "/var/lib/data", DiskUsageCollected: true,
		},
	}}
	result := sForNodeOSMetrics().checkNodeOS(context.Background(), 0, nil, model.ClusterInspectionConfig{}.WithDefaults(), runtime)
	if len(result.Nodes) != 1 {
		t.Fatalf("节点数=%d, want 1", len(result.Nodes))
	}
	if result.Nodes[0].CPUUsagePercent != 93.75 || result.Nodes[0].MemoryUsed != "12Gi" {
		t.Fatalf("实测指标未保留: %+v", result.Nodes[0])
	}
	var cpu, memory, disk bool
	for _, item := range result.Items {
		switch item.Name {
		case "node-a CPU实际使用率":
			cpu = item.Status == model.CheckStatusError && len(item.Targets) == 1 && item.Targets[0].Node == "node-a"
		case "node-a 内存实际使用率":
			memory = item.Status == model.CheckStatusWarning
		case "node-a 磁盘使用率":
			disk = len(item.Targets) == 1 && item.Targets[0].Path == "/var/lib/data"
		}
	}
	if !cpu || !memory || !disk {
		t.Fatalf("实测异常或定位缺失: cpu=%v memory=%v disk=%v items=%+v", cpu, memory, disk, result.Items)
	}
}

func TestNodeOSMissingUsageIsNotZero(t *testing.T) {
	runtime := &nodeRuntimeMetrics{ByNode: map[string]*model.NodeOSMetric{
		"node-a": {NodeName: "node-a", CPUCores: 8},
	}}
	result := sForNodeOSMetrics().checkNodeOS(context.Background(), 0, nil, model.ClusterInspectionConfig{}.WithDefaults(), runtime)
	if result.Nodes[0].CPUUsageCollected || result.Nodes[0].MemoryUsageCollected || result.Nodes[0].DiskUsageCollected {
		t.Fatal("缺失指标不能标记为已采集")
	}
	missing := false
	for _, item := range result.Items {
		if item.Name == "node-a CPU实际使用率" || item.Name == "node-a 内存实际使用率" || item.Name == "node-a 磁盘使用率" {
			t.Fatalf("缺失指标被当成0产生告警: %+v", item)
		}
		if item.Name == "node-a 实测指标缺失" && item.Status == model.CheckStatusWarning {
			missing = true
		}
		if item.Status == model.CheckStatusSuccess {
			t.Fatalf("实测指标缺失时不应显示健康: %+v", item)
		}
	}
	if !missing {
		t.Fatal("实测指标缺失时应生成明确的 warning 检查项")
	}
}

func TestNormalizeMountPath(t *testing.T) {
	if got := normalizeMountPath("var/lib//kubelet/../data"); got != "/var/lib/data" {
		t.Fatalf("规范化路径=%q, want /var/lib/data", got)
	}
	if got := normalizeMountPath(""); got != "" {
		t.Fatalf("空挂载点=%q, want empty", got)
	}
}

func sForNodeOSMetrics() *InspectionService { return &InspectionService{} }

func TestNodeUsageThresholdDefaults(t *testing.T) {
	cfg := model.ClusterInspectionConfig{}.WithDefaults()
	if cfg.CPUUsageWarnPercent != 75 || cfg.CPUUsageErrorPercent != 85 ||
		cfg.MemoryUsageWarnPercent != 75 || cfg.MemoryUsageErrorPercent != 85 {
		t.Fatalf("资源阈值默认值不符合 monitor 口径: %+v", cfg)
	}
}

func TestResolveNodeMetricName(t *testing.T) {
	nodeName := "cacn-lx-manage-t-1-master0001.192.168.143.47"
	shortName := "cacn-lx-manage-t-1-master0001"
	ipToNode := map[string]string{"192.168.143.47": nodeName}
	aliases := map[string]string{strings.ToLower(nodeName): nodeName, shortName: nodeName}
	nodeSet := map[string]struct{}{nodeName: {}}
	tests := []struct {
		name   string
		metric map[string]string
		want   string
	}{
		{name: "node 短主机名", metric: map[string]string{"node": shortName}, want: nodeName},
		{name: "nodename 完整节点名", metric: map[string]string{"nodename": nodeName}, want: nodeName},
		{name: "hostname 完整节点名", metric: map[string]string{"hostname": nodeName}, want: nodeName},
		{name: "instance IP 端口", metric: map[string]string{"instance": "192.168.143.47:9100"}, want: nodeName},
		{name: "node 标签优先", metric: map[string]string{"node": shortName, "instance": "unmatched:9100"}, want: nodeName},
		{name: "带域名尾部 IP", metric: map[string]string{"hostname": "node.example.192.168.143.47"}, want: nodeName},
		{name: "节点集合非空时忽略未知 instance", metric: map[string]string{"instance": "unknown:9100"}, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveNodeMetricName(tt.metric, ipToNode, aliases, nodeSet); got != tt.want {
				t.Fatalf("resolveNodeMetricName()=%q, want %q", got, tt.want)
			}
		})
	}
	t.Run("节点列表不可用时保留 instance", func(t *testing.T) {
		metric := map[string]string{"instance": "unknown:9100"}
		if got := resolveNodeMetricName(metric, ipToNode, aliases, map[string]struct{}{}); got != "unknown" {
			t.Fatalf("resolveNodeMetricName()=%q, want unknown", got)
		}
	})
}

type nodeOSTestConnector struct {
	promURL string
}

func (c *nodeOSTestConnector) Connect(context.Context) (driver.Conn, error) {
	return &nodeOSTestConn{promURL: c.promURL}, nil
}

func (c *nodeOSTestConnector) Driver() driver.Driver {
	return &nodeOSTestDriver{promURL: c.promURL}
}

type nodeOSTestDriver struct {
	promURL string
}

func (d *nodeOSTestDriver) Open(string) (driver.Conn, error) {
	return &nodeOSTestConn{promURL: d.promURL}, nil
}

type nodeOSTestConn struct {
	promURL string
}

func (c *nodeOSTestConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("node OS test: prepare not supported")
}

func (c *nodeOSTestConn) Close() error { return nil }

func (c *nodeOSTestConn) Begin() (driver.Tx, error) {
	return nil, errors.New("node OS test: transaction not supported")
}

func (c *nodeOSTestConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	switch {
	case strings.Contains(query, "k8s_clusters"):
		return &nodeOSTestRows{
			columns: []string{"monitor_datasource_id"}, values: []driver.Value{int64(1)},
		}, nil
	case strings.Contains(query, "monitor_datasources"):
		return &nodeOSTestRows{
			columns: []string{"id", "url", "enabled", "timeout"},
			values:  []driver.Value{int64(1), c.promURL, int64(1), int64(5)},
		}, nil
	default:
		return nil, fmt.Errorf("node OS test: unexpected query: %s", query)
	}
}

type nodeOSTestRows struct {
	columns []string
	values  []driver.Value
	done    bool
}

func (r *nodeOSTestRows) Columns() []string { return r.columns }
func (r *nodeOSTestRows) Close() error      { return nil }
func (r *nodeOSTestRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	copy(dest, r.values)
	r.done = true
	return nil
}

type nodeOSTestDialector struct {
	schedulerTestDialector
	connPool gorm.ConnPool
}

func (d nodeOSTestDialector) Initialize(db *gorm.DB) error {
	db.ConnPool = d.connPool
	callbacks.RegisterDefaultCallbacks(db, &callbacks.Config{})
	return nil
}

func newNodeOSTestDB(t *testing.T, promURL string) *gorm.DB {
	t.Helper()
	sqlDB := sql.OpenDB(&nodeOSTestConnector{promURL: promURL})
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(nodeOSTestDialector{connPool: sqlDB}, &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestNodeOSIgnoresExternalSamples(t *testing.T) {
	const clusterNodeCount = 7
	nodeNames := make([]string, 0, clusterNodeCount)
	nodes := make([]corev1.Node, 0, clusterNodeCount)
	for i := 0; i < clusterNodeCount; i++ {
		name := fmt.Sprintf("cluster-node-%02d", i)
		nodeNames = append(nodeNames, name)
		nodes = append(nodes, corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}})
	}
	kubeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/nodes" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(corev1.NodeList{
			TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "NodeList"}, Items: nodes,
		})
	}))
	defer kubeServer.Close()
	clientset, err := kubernetes.NewForConfig(&rest.Config{Host: kubeServer.URL})
	if err != nil {
		t.Fatal(err)
	}

	loadResults := make([]map[string]interface{}, 0, 66)
	addResult := func(name string, index int) {
		loadResults = append(loadResults, map[string]interface{}{
			"metric": map[string]string{
				"nodename": name, "instance": fmt.Sprintf("192.0.2.%d:9100", index+1),
			},
			"value": []interface{}{1, "0"},
		})
	}
	for i := 0; i < 59; i++ {
		kind := "p"
		if i%2 == 1 {
			kind = "t"
		}
		addResult(fmt.Sprintf("external-%s-%02d", kind, i), i)
	}
	for i, name := range nodeNames {
		addResult(name, 59+i)
	}
	promServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		results := make([]map[string]interface{}, 0)
		if r.URL.Query().Get("query") == promNodeLoad5 {
			results = loadResults
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"data": map[string]interface{}{"result": results},
		})
	}))
	defer promServer.Close()

	s := NewInspectionService(newNodeOSTestDB(t, promServer.URL), nil)
	runtime := s.collectNodeRuntimeMetrics(context.Background(), 1, clientset)
	result := s.checkNodeOS(context.Background(), 1, clientset, model.ClusterInspectionConfig{}.WithDefaults(), runtime)
	if len(runtime.ByNode) != clusterNodeCount || len(result.Nodes) != clusterNodeCount {
		t.Fatalf("真实节点数: runtime=%d result=%d, want %d; note=%s", len(runtime.ByNode), len(result.Nodes), clusterNodeCount, result.Note)
	}
	expected := make(map[string]struct{}, clusterNodeCount)
	for _, name := range nodeNames {
		expected[name] = struct{}{}
	}
	for _, node := range result.Nodes {
		if _, ok := expected[node.NodeName]; !ok {
			t.Fatalf("外部节点进入明细: %+v", node)
		}
	}
	for _, item := range result.Items {
		if strings.Contains(item.Name, "external-") {
			t.Fatalf("外部节点进入检查项: %+v", item)
		}
		for _, target := range item.Targets {
			if _, ok := expected[target.Node]; target.Node != "" && !ok {
				t.Fatalf("外部节点进入检查项定位: %+v", item)
			}
		}
	}
	for _, fragment := range []string{"部分错配", "已忽略59个外部样本", "本集群已匹配7个节点"} {
		if !strings.Contains(result.Note, fragment) {
			t.Fatalf("部分错配 Note 缺少 %q: %s", fragment, result.Note)
		}
	}
}

func TestNodeCPUQueriesRetainNodeIdentityLabels(t *testing.T) {
	for _, query := range []string{promNodeCPUCores, promNodeCPUUsage, promNodeCPUUsedCores} {
		if !strings.Contains(query, "by (instance, node, nodename, hostname, kubernetes_node)") {
			t.Fatalf("CPU 查询未保留节点身份标签: %s", query)
		}
	}
}

func TestPromQueryFailureReasonDoesNotExposeURL(t *testing.T) {
	err := errors.New(`Get "https://user:secret@prometheus.example/api/v1/query": dial tcp 192.0.2.1:443: connectex: No connection could be made because the target machine actively refused it.`)
	got := promQueryFailureReason(err)
	if got != "数据源连接或响应异常" {
		t.Fatalf("错误分类=%q", got)
	}
	if strings.Contains(got, "secret") || strings.Contains(got, "prometheus.example") {
		t.Fatalf("错误提示泄露了数据源地址或凭据: %s", got)
	}
	if got := promQueryFailureReason(errors.New("dial tcp: connection refused")); got != "数据源连接被拒绝" {
		t.Fatalf("连接拒绝分类=%q", got)
	}
}

func TestBuildPromQueryTarget(t *testing.T) {
	tests := []struct {
		name     string
		ds       monitorDataSource
		kubeHost string
		want     string
	}{
		{
			name: "普通直连",
			ds:   monitorDataSource{URL: "http://prometheus.example:9090/"},
			want: "http://prometheus.example:9090/api/v1/query",
		},
		{
			name: "完整 K8s Proxy URL",
			ds: monitorDataSource{
				URL: "https://k8s.example/api/v1/namespaces/monitoring/services/http:prometheus-svc:9090/proxy", UseKubeProxy: true, Kubeconfig: "configured",
			},
			kubeHost: "https://ignored.example",
			want:     "https://k8s.example/api/v1/namespaces/monitoring/services/http:prometheus-svc:9090/proxy/api/v1/query",
		},
		{
			name: "Service 名称自动构造代理地址",
			ds: monitorDataSource{
				URL: "http://prometheus-svc:9090", UseKubeProxy: true, Kubeconfig: "configured",
			},
			kubeHost: "https://k8s.example/",
			want:     "https://k8s.example/api/v1/namespaces/monitoring/services/http:prometheus-svc:9090/proxy/api/v1/query",
		},
		{
			name: "Service DNS 携带命名空间",
			ds: monitorDataSource{
				URL: "http://prometheus-svc.observability.svc:9090", UseKubeProxy: true, Kubeconfig: "configured", KubeNamespace: "ignored",
			},
			kubeHost: "https://k8s.example",
			want:     "https://k8s.example/api/v1/namespaces/observability/services/http:prometheus-svc:9090/proxy/api/v1/query",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := buildPromQueryTarget(&tt.ds, tt.kubeHost)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("buildPromQueryTarget()=%q, want %q", got, tt.want)
			}
		})
	}
}

func TestBuildPromQueryTargetRejectsClusterIP(t *testing.T) {
	ds := monitorDataSource{URL: "http://10.96.0.10:9090", UseKubeProxy: true, Kubeconfig: "configured"}
	if _, err := buildPromQueryTarget(&ds, "https://k8s.example"); err == nil {
		t.Fatal("K8s 代理模式不应直接拼接 ClusterIP")
	}
}

func TestParsePromSamplesWithoutStatusAndResultType(t *testing.T) {
	raw := `{"data":{"result":[{"metric":{"instance":"10.68.6.96:9199","nodename":"cacn-gdc-middleware-p-1-master0001.10.68.6.96"},"value":[1793771090.938,"12.5"]}]}}`
	samples, err := parsePromSamples(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 1 || samples[0].Value != 12.5 {
		t.Fatalf("解析样本=%+v", samples)
	}
	if samples[0].Metric["nodename"] != "cacn-gdc-middleware-p-1-master0001.10.68.6.96" {
		t.Fatalf("nodename 未保留: %+v", samples[0].Metric)
	}
}

func TestParsePromSamplesRejectsExplicitError(t *testing.T) {
	_, err := parsePromSamples(strings.NewReader(`{"status":"error","error":"bad query"}`))
	if err == nil || !strings.Contains(err.Error(), "bad query") {
		t.Fatalf("显式 Prometheus 错误应返回失败, err=%v", err)
	}
}

func TestRetryPromQueryOn404UsesMonitorCompatiblePath(t *testing.T) {
	const originalPath = "/api/v1/namespaces/monitoring/services/http:prometheus-operated:9090/proxy/api/v1/query"
	const fallbackPath = "/api/v1/namespaces/monitoring/services/prometheus-operated:9090/proxy/api/v1/query"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("query") != "up" {
			t.Errorf("重试丢失 PromQL 参数: %s", r.URL.RawQuery)
		}
		switch r.URL.Path {
		case originalPath:
			http.NotFound(w, r)
		case fallbackPath:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"result":[{"metric":{"instance":"10.68.6.96:9199"},"value":[1793771090.938,"12.5"]}]}}`))
		default:
			t.Errorf("未预期的重试路径: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	req, err := http.NewRequest(http.MethodGet, server.URL+originalPath+"?query=up", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	samples, ok := retryPromQueryOn404(context.Background(), server.Client(), req, nil, "monitoring")
	if !ok || len(samples) != 1 || samples[0].Value != 12.5 {
		t.Fatalf("404 兼容重试未返回样本: ok=%v samples=%+v", ok, samples)
	}
}
