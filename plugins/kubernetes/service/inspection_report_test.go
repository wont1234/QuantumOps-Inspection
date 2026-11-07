package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
)

func TestNormalizeInspectionResultLegacySeverity(t *testing.T) {
	oldJSON := `{
		"clusterInfo":{"items":[{"category":"版本信息","name":"Kubernetes版本","status":"error"}]},
		"nodeHealth":{"items":[{"category":"节点状态","name":"节点健康检查","status":"success"}]},
		"components":{"items":[{"category":"控制平面","name":"核心组件检查","status":"success"}]},
		"workloads":{"items":[{"category":"工作负载","name":"工作负载健康检查","status":"error"}]},
		"network":{"items":[{"category":"网络","name":"Service统计","status":"error"}]},
		"storage":{"items":[{"category":"存储","name":"PV状态检查","status":"success"}]},
		"security":{"items":[{"category":"安全","name":"特权容器检查","status":"success"}]},
		"config":{"items":[{"category":"配置","name":"配置资源统计","status":"error"}]},
		"capacity":{"items":[{"category":"容量","name":"CPU容量","status":"success"}]},
		"events":{"items":[{"category":"事件","name":"高频事件检查","status":"error"}]},
		"certs":{"items":[{"category":"证书","name":"apiserver-server","status":"success"}]},
		"keyNamespaces":{"items":[{"category":"控制面资源备份","name":"最近备份时效","status":"success"}]},
		"nodeOS":{"items":[{"category":"节点OS","name":"节点 OS 层","status":"success"}]},
		"middleware":{"items":[{"category":"middleware","name":"Kafka 多Controller脑裂","status":"success"}]},
		"harmonyCloud":{"items":[{"category":"管控平台","name":"APIService 可用性","status":"success"}]}
	}`
	var result model.InspectionResult
	if err := json.Unmarshal([]byte(oldJSON), &result); err != nil {
		t.Fatalf("unmarshal old result: %v", err)
	}
	NormalizeInspectionResult(&result)
	groups := []struct {
		name  string
		items []model.CheckItem
		want  string
	}{
		{"clusterInfo", result.ClusterInfo.Items, model.CheckSeverityMinor},
		{"nodeHealth", result.NodeHealth.Items, model.CheckSeverityMajor},
		{"components", result.Components.Items, model.CheckSeverityCritical},
		{"workloads", result.Workloads.Items, model.CheckSeverityMajor},
		{"network", result.Network.Items, model.CheckSeverityMinor},
		{"storage", result.Storage.Items, model.CheckSeverityMajor},
		{"security", result.Security.Items, model.CheckSeverityCritical},
		{"config", result.Config.Items, model.CheckSeverityMinor},
		{"capacity", result.Capacity.Items, model.CheckSeverityMajor},
		{"events", result.Events.Items, model.CheckSeverityMinor},
		{"certs", result.Certs.Items, model.CheckSeverityCritical},
		{"keyNamespaces", result.KeyNamespaces.Items, model.CheckSeverityCritical},
		{"nodeOS", result.NodeOS.Items, model.CheckSeverityMajor},
		{"middleware", result.Middleware.Items, model.CheckSeverityCritical},
		{"harmonyCloud", result.HarmonyCloud.Items, model.CheckSeverityMajor},
	}
	for _, group := range groups {
		if len(group.items) != 1 {
			t.Fatalf("%s: got %d items, want 1", group.name, len(group.items))
		}
		if got := group.items[0].Severity; got != group.want {
			t.Errorf("%s: severity=%q, want %q (status=%q)", group.name, got, group.want, group.items[0].Status)
		}
	}

	result.ClusterInfo.Items = append(result.ClusterInfo.Items, model.CheckItem{Category: "未分类", Name: "自定义检查", Status: model.CheckStatusSuccess})
	NormalizeInspectionResult(&result)
	if got := result.ClusterInfo.Items[1].Severity; got != model.CheckSeverityMajor {
		t.Errorf("default severity=%q, want major", got)
	}
}

func TestBuildClusterReportSectionsAndSafeTables(t *testing.T) {
	result := reportTestResult()
	start := time.Date(2026, 11, 4, 10, 0, 0, 0, time.Local)
	end := start.Add(18 * time.Second)
	inspection := model.ClusterInspection{
		ID: 42, ClusterID: 7, ClusterName: "cluster-a", StartTime: &start, EndTime: &end, Duration: 18,
		Score: 91, CheckCount: 15, PassCount: 12, WarningCount: 2, FailCount: 1,
	}
	cluster := BuildClusterReport(inspection, result)
	if cluster == nil {
		t.Fatal("BuildClusterReport returned nil")
	}
	if cluster.InspectionID != 42 || cluster.ClusterID != 7 || cluster.ClusterName != "cluster-a" || cluster.Score != 91 {
		t.Errorf("unexpected cluster metadata: %+v", cluster)
	}
	if cluster.StartTime != &start || cluster.EndTime != &end || cluster.Duration != 18 {
		t.Errorf("cluster time metadata not preserved")
	}

	wantSections := []string{"概览", "集群信息", "节点健康", "工作负载", "网络", "存储", "安全", "容量", "事件", "证书", "关键组件", "管控平台", "中间件", "节点OS"}
	if len(cluster.Sections) != len(wantSections) {
		t.Fatalf("got %d sections, want %d", len(cluster.Sections), len(wantSections))
	}
	totalItems := 0
	for i, section := range cluster.Sections {
		if section.Name != wantSections[i] {
			t.Errorf("section[%d]=%q, want %q", i, section.Name, wantSections[i])
		}
		if section.Tables == nil || len(section.Tables) == 0 {
			t.Errorf("section %q has no renderable table", section.Name)
		}
		for _, item := range section.Items {
			if item.Severity == "" {
				t.Errorf("section %q item %q has empty severity", section.Name, item.Name)
			}
		}
		totalItems += len(section.Items)
	}
	if totalItems != 15 {
		t.Errorf("total section items=%d, want 15", totalItems)
	}
	if got := len(cluster.Sections[0].Items); got != 2 {
		t.Errorf("overview items=%d, want Components+Config=2", got)
	}

	versionTable := reportTestTable(t, cluster, "集群信息", "集群版本与连接")
	if got := versionTable.Rows[0][1]; got != "v1.30.1" {
		t.Errorf("cluster version cell=%q", got)
	}
	if got := len(reportTestTable(t, cluster, "概览", "控制平面组件").Rows); got != 1 {
		t.Errorf("controlPlane rows=%d, want 1", got)
	}
	if got := len(reportTestTable(t, cluster, "概览", "插件组件").Rows); got != 1 {
		t.Errorf("addon rows=%d, want 1", got)
	}

	nodeTable := reportTestTable(t, cluster, "节点健康", "节点实测与容量")
	if len(nodeTable.Headers) != 6 {
		t.Fatalf("同时启用节点OS时节点健康仍展示重复实测列: %v", nodeTable.Headers)
	}
	fallbackResult := *result
	fallbackResult.NodeOS = nil
	fallbackCluster := BuildClusterReport(inspection, &fallbackResult)
	fallbackTable := reportTestTable(t, fallbackCluster, "节点健康", "节点实测与容量")
	if len(fallbackTable.Rows) != 2 {
		t.Fatalf("node rows=%d, want 2", len(fallbackTable.Rows))
	}
	for _, index := range []int{3, 4, 6, 7, 8, 9} {
		if got := fallbackTable.Rows[0][index]; got != "未采集" {
			t.Errorf("missing node metric column %d=%q, want 未采集", index, got)
		}
	}
	if got := fallbackTable.Rows[1][4]; got != "0.00%" {
		t.Errorf("collected zero CPU=%q, want 0.00%%", got)
	}
	if got := fallbackTable.Rows[1][8]; got != "0.00%" {
		t.Errorf("collected zero disk=%q, want 0.00%%", got)
	}

	if got := len(reportTestTable(t, cluster, "工作负载", "异常工作负载").Rows); got != 1 {
		t.Errorf("unhealthy workload rows=%d", got)
	}
	if got := len(reportTestTable(t, cluster, "工作负载", "Pod阶段统计").Rows); got != 2 {
		t.Errorf("pod phase rows=%d", got)
	}
	if got := len(reportTestTable(t, cluster, "事件", "最近事件").Rows); got != 1 {
		t.Errorf("recent event rows=%d", got)
	}
	if got := len(reportTestTable(t, cluster, "事件", "高频事件").Rows); got != 1 {
		t.Errorf("high frequency event rows=%d", got)
	}
	if got := len(reportTestTable(t, cluster, "证书", "证书有效期").Rows); got != 1 {
		t.Errorf("cert rows=%d", got)
	}
	if got := len(reportTestTable(t, cluster, "关键组件", "关键命名空间工作负载").Rows); got != 1 {
		t.Errorf("key namespace workload rows=%d", got)
	}
	if got := len(reportTestTable(t, cluster, "关键组件", "异常Pod").Rows); got != 1 {
		t.Errorf("abnormal pod rows=%d", got)
	}
	if got := len(reportTestTable(t, cluster, "关键组件", "控制面备份").Rows); got != 1 {
		t.Errorf("backup rows=%d", got)
	}
	if got := len(reportTestTable(t, cluster, "管控平台", "HarmonyCloud资源").Rows); got != 1 {
		t.Errorf("HarmonyCloud rows=%d", got)
	}
	if got := len(reportTestTable(t, cluster, "中间件", "中间件实例").Rows); got != 1 {
		t.Errorf("middleware instance rows=%d", got)
	}
	if got := len(reportTestTable(t, cluster, "中间件", "中间件指标").Rows); got != 1 {
		t.Errorf("middleware metric rows=%d", got)
	}

	nodeOSTable := reportTestTable(t, cluster, "节点OS", "节点OS实测指标")
	if got := nodeOSTable.Rows[0][2]; got != "未采集" {
		t.Errorf("missing NodeOS disk=%q", got)
	}
	if got := nodeOSTable.Rows[1][7]; got != "0.00%" {
		t.Errorf("collected NodeOS zero CPU=%q", got)
	}

	var nodeIssue *ReportIssue
	for i := range cluster.Issues {
		if cluster.Issues[i].Name == "node-not-ready" {
			nodeIssue = &cluster.Issues[i]
			break
		}
	}
	if nodeIssue == nil {
		t.Fatal("node issue missing from cluster issues")
	}
	if !strings.Contains(nodeIssue.TargetText, "共3个，仅展示前2个") {
		t.Errorf("target truncation note=%q", nodeIssue.TargetText)
	}
	if strings.Contains(nodeIssue.Detail, "confidential condition message") {
		t.Errorf("full condition message leaked: %q", nodeIssue.Detail)
	}
	encoded, err := json.Marshal(cluster)
	if err != nil {
		t.Fatalf("marshal cluster: %v", err)
	}
	if strings.Contains(string(encoded), "confidential condition message") {
		t.Error("serialized report contains full condition message")
	}
}

func TestBuildClusterReportUsesDatabaseMetadata(t *testing.T) {
	result := reportTestResult()
	inspection := model.ClusterInspection{
		ID: 42, ClusterID: 70, ClusterName: "database-cluster", Score: 63, Duration: 33,
		CheckCount: 20, PassCount: 11, WarningCount: 5, FailCount: 4,
	}
	cluster := BuildClusterReport(inspection, result)
	if cluster.ClusterID != 70 || cluster.ClusterName != "database-cluster" || cluster.Score != 63 {
		t.Fatalf("报告身份未使用数据库记录: %+v", cluster)
	}
	if cluster.Summary.TotalChecks != 20 || cluster.Summary.PassedChecks != 11 ||
		cluster.Summary.WarningChecks != 5 || cluster.Summary.FailedChecks != 4 || cluster.Summary.Duration != 33 {
		t.Fatalf("报告汇总未使用数据库记录: %+v", cluster.Summary)
	}
	summaryTable := reportTestTable(t, cluster, "概览", "巡检摘要")
	want := []string{"63", "20", "11", "5", "4", "33"}
	for i, expected := range want {
		if got := summaryTable.Rows[i][1]; got != expected {
			t.Errorf("概览摘要第%d行=%q, want %q", i+1, got, expected)
		}
	}
}

func TestGetInspectionResultUsesDatabaseMetadata(t *testing.T) {
	s := newSchedulerTestService(t)
	if err := s.db.Callback().Query().Before("gorm:query").Register("test:database_result_metadata", func(tx *gorm.DB) {
		if dest, ok := tx.Statement.Dest.(*model.ClusterInspection); ok {
			*dest = model.ClusterInspection{
				ID: 42, ClusterID: 70, ClusterName: "database-cluster", UserID: 11,
				Score: 63, Duration: 33, CheckCount: 20, PassCount: 11, WarningCount: 5, FailCount: 4,
				ReportData: `{"clusterId":7,"clusterName":"json-cluster","score":12,"summary":{"totalChecks":1,"passedChecks":1}}`,
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	inspection, result, err := s.GetInspectionResult(context.Background(), 42, 11)
	if err != nil {
		t.Fatal(err)
	}
	if inspection.ID != 42 || result.ClusterID != 70 || result.ClusterName != "database-cluster" || result.Score != 63 {
		t.Fatalf("页面结果身份未使用数据库记录: inspection=%+v result=%+v", inspection, result)
	}
	if result.Summary.TotalChecks != 20 || result.Summary.PassedChecks != 11 ||
		result.Summary.WarningChecks != 5 || result.Summary.FailedChecks != 4 || result.Summary.Duration != 33 {
		t.Fatalf("页面结果汇总未使用数据库记录: %+v", result.Summary)
	}
}

func TestFinalizeReportSectionsDoesNotMarkEveryEmptyTableFailed(t *testing.T) {
	sections := []ReportSection{
		{Name: "未启用", Tables: []ReportTable{newReportTable("空表", "列")}},
		{Name: "已执行", Items: []ReportCheckItem{{Status: model.CheckStatusError}}, Tables: []ReportTable{newReportTable("空表", "列")}},
	}
	finalizeReportSections(sections)
	if got := sections[0].Tables[0].EmptyText; got != "分区未执行或未启用。" {
		t.Errorf("未执行空态=%q", got)
	}
	if got := sections[1].Tables[0].EmptyText; got != "执行后无该表资源或未采集明细。" {
		t.Errorf("已执行空态=%q", got)
	}
}

func TestReportTargetDisplayLimit(t *testing.T) {
	targets := make([]model.CheckTarget, 105)
	for i := range targets {
		targets[i] = model.CheckTarget{Kind: "Pod", Namespace: "default", Name: fmt.Sprintf("pod-%d", i)}
	}
	limited, text, total := makeReportTargets(model.CheckItem{Targets: targets, TargetTotal: 105})
	if len(limited) != ReportTargetDisplayLimit || total != 105 {
		t.Fatalf("targets len=%d total=%d", len(limited), total)
	}
	if !strings.Contains(text, "共105个，仅展示前100个") {
		t.Errorf("target limit note=%q", text)
	}
}

func TestBuildReportDocumentOrderDedupAndPartialFailure(t *testing.T) {
	success := reportTestJSON(t, &model.InspectionResult{
		ClusterID: 101, ClusterName: "cluster-one", Score: 12,
		Summary: model.InspectionSummary{TotalChecks: 1, WarningChecks: 1, Duration: 9},
		Workloads: model.WorkloadsResult{Items: []model.CheckItem{{
			Category: "工作负载", Name: "工作负载健康检查", Status: model.CheckStatusWarning,
		}}},
	})
	records := []model.ClusterInspection{
		{ID: 5, ClusterID: 105, ClusterName: "bad-json", Status: model.InspectionStatusCompleted, ReportData: "{bad"},
		{ID: 1, ClusterID: 101, ClusterName: "cluster-one", Status: model.InspectionStatusCompleted, ReportData: success, Duration: 9, Score: 88, CheckCount: 1, WarningCount: 1},
		{ID: 7, ClusterID: 107, ClusterName: "running", Status: model.InspectionStatusRunning},
		{ID: 3, ClusterID: 103, ClusterName: "failed", Status: model.InspectionStatusFailed, ReportData: `{"error":"failed"}`},
		{ID: 8, ClusterID: 108, ClusterName: "empty-object", Status: model.InspectionStatusCompleted, ReportData: `{}`},
		{ID: 2, ClusterID: 102, ClusterName: "pending", Status: model.InspectionStatusPending},
		{ID: 6, ClusterID: 106, ClusterName: "error-json", Status: model.InspectionStatusCompleted, ReportData: `{"error":"failed"}`},
		{ID: 4, ClusterID: 104, ClusterName: "empty", Status: model.InspectionStatusCompleted, ReportData: ""},
	}
	generatedAt := time.Date(2026, 11, 4, 12, 0, 0, 0, time.Local)
	document, err := buildReportDocument([]uint64{6, 1, 2, 7, 6, 3, 4, 5, 8, 99}, records, generatedAt)
	if err != nil {
		t.Fatalf("partial batch should succeed: %v", err)
	}
	if !document.GeneratedAt.Equal(generatedAt) {
		t.Errorf("generatedAt=%v", document.GeneratedAt)
	}
	if document.Total != 9 || document.SuccessCount != 1 || document.FailureCount != 8 {
		t.Errorf("batch counts total=%d success=%d failure=%d", document.Total, document.SuccessCount, document.FailureCount)
	}
	wantEntries := []uint64{6, 1, 2, 7, 3, 4, 5, 8, 99}
	if len(document.Entries) != len(wantEntries) {
		t.Fatalf("entries=%d, want %d", len(document.Entries), len(wantEntries))
	}
	for i, id := range wantEntries {
		entry := document.Entries[i]
		if entry.InspectionID != id {
			t.Errorf("entry[%d]=%d, want %d", i, entry.InspectionID, id)
		}
		if id == 1 {
			if !entry.Exported || entry.Reason != "" || entry.Score != 88 {
				t.Errorf("success entry=%+v", entry)
			}
		} else if entry.Exported || entry.Reason == "" {
			t.Errorf("failed entry %d lacks status/reason: %+v", id, entry)
		}
	}
	if len(document.Clusters) != 1 || document.Clusters[0].InspectionID != 1 {
		t.Fatalf("unexpected successful clusters: %+v", document.Clusters)
	}
	if len(document.Issues) != 1 || document.SeverityStats.Major != 1 {
		t.Errorf("cross-cluster issues/stats not built: issues=%d stats=%+v", len(document.Issues), document.SeverityStats)
	}
	issue := document.Issues[0]
	if issue.ClusterName != "cluster-one" || issue.Name != "工作负载健康检查" || issue.Severity != model.CheckSeverityMajor || issue.Status != model.CheckStatusWarning {
		t.Errorf("unexpected issue: %+v", issue)
	}
}

func TestBuildReportDocumentAllFailures(t *testing.T) {
	records := []model.ClusterInspection{
		{ID: 1, Status: model.InspectionStatusPending},
		{ID: 2, Status: model.InspectionStatusCompleted, ReportData: `{"error":"failed"}`},
	}
	document, err := buildReportDocument([]uint64{1, 2, 2, 3}, records, time.Now())
	if err != nil {
		t.Fatalf("all-unexportable batch should still render status and reasons: %v", err)
	}
	if document.Total != 3 || document.SuccessCount != 0 || document.FailureCount != 3 || len(document.Entries) != 3 {
		t.Errorf("unexpected all-failure document: %+v", document)
	}
}

func reportTestTable(t *testing.T, cluster *ClusterReport, sectionName, tableName string) ReportTable {
	t.Helper()
	for _, section := range cluster.Sections {
		if section.Name != sectionName {
			continue
		}
		for _, table := range section.Tables {
			if table.Name == tableName {
				return table
			}
		}
	}
	t.Fatalf("table %q in section %q not found", tableName, sectionName)
	return ReportTable{}
}

func reportTestJSON(t *testing.T, result *model.InspectionResult) string {
	t.Helper()
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal inspection result: %v", err)
	}
	return string(data)
}

func reportTestResult() *model.InspectionResult {
	item := func(category, name, status string) []model.CheckItem {
		return []model.CheckItem{{Category: category, Name: name, Status: status}}
	}
	return &model.InspectionResult{
		ClusterID: 7, ClusterName: "cluster-a", Score: 91,
		Summary:     model.InspectionSummary{TotalChecks: 15, PassedChecks: 12, WarningChecks: 2, FailedChecks: 1, Duration: 18},
		ClusterInfo: model.ClusterInfoResult{Version: "v1.30.1", GitVersion: "v1.30.1", Platform: "linux/amd64", Items: item("版本信息", "Kubernetes版本", model.CheckStatusSuccess)},
		NodeHealth: model.NodeHealthResult{
			Items: []model.CheckItem{{
				Category: "节点状态", Name: "node-not-ready", Status: model.CheckStatusWarning,
				Detail:  "节点NotReady: confidential condition message",
				Targets: []model.CheckTarget{{Kind: "Node", Name: "node-a"}, {Kind: "Node", Name: "node-b"}}, TargetTotal: 3,
			}},
			NodeUtilization: []model.NodeResource{
				{Name: "node-missing", CPUUsed: "99", CPUUsagePercent: 99, MemoryUsed: "99Gi", MemoryPercent: 99, DiskMaxPercent: 99},
				{Name: "node-zero", CPUUsed: "0", CPUUsageCollected: true, MemoryUsed: "0Gi", MemoryUsageCollected: true, DiskUsageCollected: true, DiskMaxMount: "/"},
			},
		},
		Components: model.ComponentsResult{
			ControlPlane: []model.ComponentStatus{{Name: "kube-apiserver", Status: "Healthy"}},
			Addons:       []model.ComponentStatus{{Name: "coredns", Status: "Healthy"}},
			Items:        item("控制平面", "核心组件检查", model.CheckStatusSuccess),
		},
		Workloads: model.WorkloadsResult{
			PodsByPhase:        map[string]int{"Running": 2, "Failed": 1},
			UnhealthyWorkloads: []model.WorkloadInfo{{Kind: "Deployment", Namespace: "default", Name: "web", Ready: "0/1"}},
			Items:              item("工作负载", "工作负载健康检查", model.CheckStatusWarning),
		},
		Network:  model.NetworkResult{TotalServices: 3, Items: item("网络", "Service统计", model.CheckStatusSuccess)},
		Storage:  model.StorageResult{TotalPVs: 2, Items: item("存储", "PV统计", model.CheckStatusSuccess)},
		Security: model.SecurityResult{ServiceAccounts: 4, Items: item("安全", "RBAC统计", model.CheckStatusSuccess)},
		Config:   model.ConfigResult{TotalSecrets: 7, Items: item("配置", "配置资源统计", model.CheckStatusSuccess)},
		Capacity: model.CapacityResult{TotalCPU: "8核", Items: item("容量", "CPU容量", model.CheckStatusSuccess)},
		Events: model.EventsResult{
			RecentEvents:   []model.EventInfo{{Type: "Warning", Reason: "Failed", Message: "event message"}},
			HighFreqEvents: []model.EventInfo{{Type: "Warning", Reason: "BackOff", Count: 20}},
			Items:          item("事件", "高频事件检查", model.CheckStatusWarning),
		},
		Certs: &model.CertsResult{Certs: []model.CertInfo{{Name: "apiserver-server", NotAfter: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), DaysLeft: 58}}, Items: item("证书", "apiserver-server", model.CheckStatusSuccess)},
		KeyNamespaces: &model.KeyNamespacesResult{
			Workloads: []model.WorkloadHealth{{Namespace: "monitoring", Kind: "StatefulSet", Name: "prometheus", ReadyReplicas: 1, DesiredReplicas: 2, AbnormalPods: []model.PodBrief{{Name: "prometheus-1", Phase: "Pending"}}}},
			Backups:   []model.BackupStatus{{Namespace: "velero", Name: "daily", Phase: "Completed"}},
			Items:     item("关键组件", "关键命名空间组件", model.CheckStatusSuccess),
		},
		HarmonyCloud: &model.HarmonyCloudResult{Resources: []model.HarmonyCloudResource{{Kind: "CloudComponent", Name: "platform", Status: model.CheckStatusSuccess}}, Items: item("管控平台", "统一平台组件", model.CheckStatusSuccess)},
		Middleware: &model.MiddlewareResult{
			Instances: []model.MiddlewareInstance{{Type: "kafka", Kind: "kafkas", Namespace: "middleware", Name: "kafka", Status: model.CheckStatusError}},
			Items:     []model.CheckItem{{Category: "middleware", Name: "Kafka 多Controller脑裂", Status: model.CheckStatusError, Value: "2"}},
		},
		NodeOS: &model.NodeOSResult{
			Nodes: []model.NodeOSMetric{
				{NodeName: "node-missing", Missing: true, DiskMaxPercent: 99, CPUUsagePercent: 99},
				{NodeName: "node-zero", DiskUsageCollected: true, CPUUsedCollected: true, CPUUsageCollected: true, MemoryUsageCollected: true},
			},
			Items: item("节点OS", "节点 OS 层", model.CheckStatusSuccess),
		},
	}
}
