package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
)

const (
	// ReportTargetDisplayLimit 限制单个检查项展示的定位目标数。
	ReportTargetDisplayLimit = 100
	// MaxReportInspectionIDs 限制单次报告导出的巡检记录数。
	MaxReportInspectionIDs = 200
)

// ErrInspectionReportAccessDenied 不区分记录不存在和无权限，避免泄露集群信息。
var ErrInspectionReportAccessDenied = errors.New("记录不存在或无权限")

var reportSectionNames = []string{
	"概览", "集群信息", "节点健康", "工作负载", "网络", "存储", "安全",
	"容量", "事件", "证书", "关键组件", "管控平台", "中间件", "节点OS",
}

// ReportDocument 是 HTML、Excel 和前端共用的巡检报告安全视图。
type ReportDocument struct {
	GeneratedAt   time.Time         `json:"generatedAt"`
	Total         int               `json:"total"`
	SuccessCount  int               `json:"successCount"`
	FailureCount  int               `json:"failureCount"`
	Entries       []ReportEntry     `json:"entries"`
	Clusters      []ClusterReport   `json:"clusters"`
	Items         []ReportCheckItem `json:"items"`
	SeverityStats SeverityStats     `json:"severityStats"`
	Issues        []ReportIssue     `json:"issues"`
}

// ReportEntry 记录批次中每个去重后巡检 ID 的导出状态。
type ReportEntry struct {
	InspectionID uint64     `json:"inspectionId"`
	ClusterID    uint64     `json:"clusterId"`
	ClusterName  string     `json:"clusterName"`
	Status       string     `json:"status"`
	Exported     bool       `json:"exported"`
	Reason       string     `json:"reason,omitempty"`
	Score        int        `json:"score"`
	Duration     int        `json:"duration"`
	StartTime    *time.Time `json:"startTime,omitempty"`
	EndTime      *time.Time `json:"endTime,omitempty"`
}

// ClusterReport 是一个成功巡检结果的完整展示文档。
type ClusterReport struct {
	InspectionID  uint64                  `json:"inspectionId"`
	ClusterID     uint64                  `json:"clusterId"`
	ClusterName   string                  `json:"clusterName"`
	Score         int                     `json:"score"`
	StartTime     *time.Time              `json:"startTime,omitempty"`
	EndTime       *time.Time              `json:"endTime,omitempty"`
	Duration      int                     `json:"duration"`
	Summary       model.InspectionSummary `json:"summary"`
	SeverityStats SeverityStats           `json:"severityStats"`
	Sections      []ReportSection         `json:"sections"`
	Items         []ReportCheckItem       `json:"items"`
	Issues        []ReportIssue           `json:"issues"`
}

// ReportSection 固定包含检查项和通用表格。
type ReportSection struct {
	Name   string            `json:"name"`
	Items  []ReportCheckItem `json:"items"`
	Tables []ReportTable     `json:"tables"`
}

// ReportTable 使用纯字符串单元格，便于通用渲染。
type ReportTable struct {
	Name      string     `json:"name"`
	Headers   []string   `json:"headers"`
	Rows      [][]string `json:"rows"`
	EmptyText string     `json:"emptyText,omitempty"`
}

// ReportCheckItem 是检查项的安全展示视图。
type ReportCheckItem struct {
	InspectionID uint64              `json:"inspectionId,omitempty"`
	ClusterID    uint64              `json:"clusterId,omitempty"`
	ClusterName  string              `json:"clusterName,omitempty"`
	Section      string              `json:"section,omitempty"`
	Category     string              `json:"category"`
	Name         string              `json:"name"`
	Severity     string              `json:"severity"`
	Status       string              `json:"status"`
	Value        string              `json:"value"`
	Expected     string              `json:"expected"`
	Detail       string              `json:"detail"`
	Suggestion   string              `json:"suggestion"`
	Targets      []model.CheckTarget `json:"targets,omitempty"`
	TargetTotal  int                 `json:"targetTotal,omitempty"`
	TargetText   string              `json:"targetText"`
}

// ReportIssue 是跨集群异常清单项。
type ReportIssue struct {
	InspectionID uint64              `json:"inspectionId"`
	ClusterID    uint64              `json:"clusterId"`
	ClusterName  string              `json:"clusterName"`
	Section      string              `json:"section"`
	Category     string              `json:"category"`
	Name         string              `json:"name"`
	Severity     string              `json:"severity"`
	Status       string              `json:"status"`
	Value        string              `json:"value"`
	Expected     string              `json:"expected"`
	Detail       string              `json:"detail"`
	Suggestion   string              `json:"suggestion"`
	Targets      []model.CheckTarget `json:"targets,omitempty"`
	TargetTotal  int                 `json:"targetTotal,omitempty"`
	TargetText   string              `json:"targetText"`
}

// SeverityStats 仅统计 warning/error 异常项，不影响既有评分。
type SeverityStats struct {
	Total    int `json:"total"`
	Critical int `json:"critical"`
	Major    int `json:"major"`
	Minor    int `json:"minor"`
}

func (s *SeverityStats) add(severity string) {
	s.Total++
	switch severity {
	case model.CheckSeverityCritical:
		s.Critical++
	case model.CheckSeverityMinor:
		s.Minor++
	default:
		s.Major++
	}
}

// NormalizeInspectionResult 为全部 15 组检查项按 Category/Name 补充重要级别。
// 级别只描述检查内容的重要性，绝不根据 Status 反推，也不参与评分。
func NormalizeInspectionResult(result *model.InspectionResult) {
	if result == nil {
		return
	}
	normalizeReportItems(result.ClusterInfo.Items)
	normalizeReportItems(result.NodeHealth.Items)
	normalizeReportItems(result.Components.Items)
	normalizeReportItems(result.Workloads.Items)
	normalizeReportItems(result.Network.Items)
	normalizeReportItems(result.Storage.Items)
	normalizeReportItems(result.Security.Items)
	normalizeReportItems(result.Config.Items)
	normalizeReportItems(result.Capacity.Items)
	normalizeReportItems(result.Events.Items)
	if result.Certs != nil {
		normalizeReportItems(result.Certs.Items)
	}
	if result.KeyNamespaces != nil {
		normalizeReportItems(result.KeyNamespaces.Items)
	}
	if result.NodeOS != nil {
		normalizeReportItems(result.NodeOS.Items)
	}
	if result.Middleware != nil {
		normalizeReportItems(result.Middleware.Items)
	}
	if result.HarmonyCloud != nil {
		normalizeReportItems(result.HarmonyCloud.Items)
	}
}

func normalizeReportItems(items []model.CheckItem) {
	for i := range items {
		items[i].Severity = severityForCheckItem(items[i])
	}
}

func severityForCheckItem(item model.CheckItem) string {
	category := strings.ToLower(strings.TrimSpace(item.Category))
	name := strings.ToLower(strings.TrimSpace(item.Name))
	if reportContainsAny(name,
		"复制", "脑裂", "欠复制", "underreplicated", "underminisr", "主从断链",
		"同步缺失", "无 leader", "无leader", "controller脑裂") {
		return model.CheckSeverityCritical
	}
	if category == "控制平面" || strings.Contains(category, "控制面") ||
		strings.Contains(name, "api server连接") {
		return model.CheckSeverityCritical
	}
	if category == "证书" || strings.Contains(name, "证书") {
		return model.CheckSeverityCritical
	}
	if category == "安全" && reportContainsAny(name, "cluster-admin", "特权", "root") {
		return model.CheckSeverityCritical
	}
	if category == "版本信息" || strings.Contains(name, "统计") ||
		reportContainsAny(name, "资源限制检查", "反亲和", "默认storageclass", "高频事件", "最近1小时事件") {
		return model.CheckSeverityMinor
	}
	if category == "middleware" && reportContainsAny(name,
		"消费组最大lag", "消费堆积", "内存使用率", "内存水位", "jvm heap", "db 大小", "磁盘水位") {
		return model.CheckSeverityMinor
	}
	return model.CheckSeverityMajor
}

func reportContainsAny(value string, parts ...string) bool {
	for _, part := range parts {
		if strings.Contains(value, part) {
			return true
		}
	}
	return false
}

// BuildReportDocument 在构建报告前完成数据库级访问校验，不创建 clientset 或连接集群。
func (s *InspectionService) BuildReportDocument(ctx context.Context, inspectionIDs []uint64, userID uint64) (*ReportDocument, error) {
	ids, err := normalizeReportInspectionIDs(inspectionIDs)
	if err != nil {
		return nil, err
	}
	var inspections []model.ClusterInspection
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&inspections).Error; err != nil {
		return nil, fmt.Errorf("查询巡检记录失败: %w", err)
	}
	accessible := make([]model.ClusterInspection, 0, len(inspections))
	for _, inspection := range inspections {
		allowed := userID != 0 && inspection.UserID == userID
		if !allowed {
			allowed, err = s.clusterAccessAllowed(ctx, inspection.ClusterID, userID)
			if err != nil {
				return nil, fmt.Errorf("校验巡检记录权限失败: %w", err)
			}
		}
		if allowed {
			accessible = append(accessible, inspection)
		}
	}
	if len(accessible) == 0 {
		return nil, ErrInspectionReportAccessDenied
	}
	return buildReportDocument(ids, accessible, time.Now())
}

func normalizeReportInspectionIDs(inspectionIDs []uint64) ([]uint64, error) {
	for _, id := range inspectionIDs {
		if id == 0 {
			return nil, fmt.Errorf("巡检ID不能为0")
		}
	}
	ids := uniqueClusterIDs(inspectionIDs)
	if len(ids) == 0 {
		return nil, fmt.Errorf("巡检ID不能为空")
	}
	if len(ids) > MaxReportInspectionIDs {
		return nil, fmt.Errorf("单次最多导出%d条巡检记录", MaxReportInspectionIDs)
	}
	return ids, nil
}

// buildReportDocument 是纯批次构建函数，便于验证顺序、去重和部分失败行为。
func buildReportDocument(inspectionIDs []uint64, inspections []model.ClusterInspection, generatedAt time.Time) (*ReportDocument, error) {
	ids, err := normalizeReportInspectionIDs(inspectionIDs)
	if err != nil {
		return nil, err
	}
	byID := make(map[uint64]model.ClusterInspection, len(inspections))
	for _, inspection := range inspections {
		byID[inspection.ID] = inspection
	}
	document := &ReportDocument{
		GeneratedAt: generatedAt,
		Total:       len(ids),
		Entries:     make([]ReportEntry, 0, len(ids)),
		Clusters:    make([]ClusterReport, 0, len(ids)),
		Issues:      make([]ReportIssue, 0),
	}
	for _, id := range ids {
		inspection, ok := byID[id]
		if !ok {
			document.Entries = append(document.Entries, ReportEntry{
				InspectionID: id, Status: "missing", Reason: "巡检记录不存在或无权限",
			})
			continue
		}
		entry := ReportEntry{
			InspectionID: inspection.ID,
			ClusterID:    inspection.ClusterID,
			ClusterName:  inspection.ClusterName,
			Status:       inspection.Status,
			Score:        inspection.Score,
			Duration:     inspection.Duration,
			StartTime:    inspection.StartTime,
			EndTime:      inspection.EndTime,
		}
		if inspection.Status != model.InspectionStatusCompleted {
			entry.Reason = incompleteReportReason(inspection.Status)
			document.Entries = append(document.Entries, entry)
			continue
		}
		result, reason := parseReportResult(inspection.ReportData)
		if reason == "" {
			reason = prepareReportResult(inspection, result)
		}
		if reason != "" {
			entry.Reason = reason
			document.Entries = append(document.Entries, entry)
			continue
		}
		NormalizeInspectionResult(result)
		cluster := BuildClusterReport(inspection, result)
		entry.Exported = true
		entry.Score = result.Score
		document.SuccessCount++
		document.Entries = append(document.Entries, entry)
		document.Clusters = append(document.Clusters, *cluster)
		document.Items = append(document.Items, cluster.Items...)
		document.SeverityStats.Total += cluster.SeverityStats.Total
		document.SeverityStats.Critical += cluster.SeverityStats.Critical
		document.SeverityStats.Major += cluster.SeverityStats.Major
		document.SeverityStats.Minor += cluster.SeverityStats.Minor
		document.Issues = append(document.Issues, cluster.Issues...)
	}
	document.FailureCount = document.Total - document.SuccessCount
	sortReportIssues(document.Issues)
	return document, nil
}

func prepareReportResult(inspection model.ClusterInspection, result *model.InspectionResult) string {
	if result == nil {
		return "巡检报告为空"
	}
	if result.Score < 0 || result.Score > 100 {
		return "巡检报告评分超出0-100范围"
	}
	if result.ClusterID == 0 {
		result.ClusterID = inspection.ClusterID
	} else if result.ClusterID != inspection.ClusterID {
		return "巡检报告集群ID与记录不一致"
	}
	if strings.TrimSpace(result.ClusterName) == "" {
		result.ClusterName = inspection.ClusterName
	} else if result.ClusterName != inspection.ClusterName {
		return "巡检报告集群名称与记录不一致"
	}
	summary := result.Summary
	if summary.TotalChecks < 0 || summary.PassedChecks < 0 || summary.WarningChecks < 0 || summary.FailedChecks < 0 || summary.Duration < 0 {
		return "巡检报告汇总包含负数"
	}
	if summary.TotalChecks != summary.PassedChecks+summary.WarningChecks+summary.FailedChecks {
		return "巡检报告汇总总数与状态计数不一致"
	}
	actual := summarizeReportResult(result)
	if summary.TotalChecks == 0 && summary.PassedChecks == 0 && summary.WarningChecks == 0 && summary.FailedChecks == 0 {
		duration := summary.Duration
		result.Summary = actual
		result.Summary.Duration = duration
		return ""
	}
	if summary.TotalChecks != actual.TotalChecks || summary.PassedChecks != actual.PassedChecks ||
		summary.WarningChecks != actual.WarningChecks || summary.FailedChecks != actual.FailedChecks {
		return "巡检报告汇总与检查项不一致"
	}
	return ""
}

func summarizeReportResult(result *model.InspectionResult) model.InspectionSummary {
	groups := [][]model.CheckItem{
		result.ClusterInfo.Items, result.NodeHealth.Items, result.Components.Items,
		result.Workloads.Items, result.Network.Items, result.Storage.Items,
		result.Security.Items, result.Config.Items, result.Capacity.Items, result.Events.Items,
	}
	if result.Certs != nil {
		groups = append(groups, result.Certs.Items)
	}
	if result.KeyNamespaces != nil {
		groups = append(groups, result.KeyNamespaces.Items)
	}
	if result.NodeOS != nil {
		groups = append(groups, result.NodeOS.Items)
	}
	if result.Middleware != nil {
		groups = append(groups, result.Middleware.Items)
	}
	if result.HarmonyCloud != nil {
		groups = append(groups, result.HarmonyCloud.Items)
	}
	var summary model.InspectionSummary
	for _, items := range groups {
		for _, item := range items {
			summary.TotalChecks++
			switch item.Status {
			case model.CheckStatusSuccess:
				summary.PassedChecks++
			case model.CheckStatusWarning:
				summary.WarningChecks++
			case model.CheckStatusError:
				summary.FailedChecks++
			}
		}
	}
	return summary
}

func incompleteReportReason(status string) string {
	switch status {
	case model.InspectionStatusPending:
		return "巡检尚未开始（pending）"
	case model.InspectionStatusRunning:
		return "巡检仍在执行（running）"
	case model.InspectionStatusFailed:
		return "巡检执行失败（failed）"
	default:
		return fmt.Sprintf("巡检状态为 %s，无法导出", reportText(status, 50))
	}
}

func parseReportResult(reportData string) (*model.InspectionResult, string) {
	if strings.TrimSpace(reportData) == "" {
		return nil, "巡检报告为空"
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(reportData), &fields); err != nil {
		return nil, "巡检报告JSON格式无效"
	}
	if len(fields) == 0 {
		return nil, "巡检报告为空"
	}
	if _, isErrorRecord := fields["error"]; isErrorRecord {
		return nil, "巡检报告为错误记录，不能作为成功结果导出"
	}
	var result model.InspectionResult
	if err := json.Unmarshal([]byte(reportData), &result); err != nil {
		return nil, "巡检报告JSON格式无效"
	}
	return &result, ""
}

// BuildClusterReport 与批次构建共用同一单集群转换逻辑。
func BuildClusterReport(inspection model.ClusterInspection, result *model.InspectionResult) *ClusterReport {
	if result == nil {
		return nil
	}
	NormalizeInspectionResult(result)
	// 数据库巡检记录是报告身份和汇总的权威来源，JSON仅提供检查明细。
	clusterName := inspection.ClusterName
	clusterID := inspection.ClusterID
	summary := model.InspectionSummary{
		TotalChecks: inspection.CheckCount, PassedChecks: inspection.PassCount,
		WarningChecks: inspection.WarningCount, FailedChecks: inspection.FailCount,
		Duration: inspection.Duration,
	}
	// 概览表与其他分区也从数据库元数据构建，不能继续读取JSON中的旧值。
	result.ClusterID = clusterID
	result.ClusterName = clusterName
	result.Score = inspection.Score
	result.Summary = summary
	cluster := &ClusterReport{
		InspectionID: inspection.ID,
		ClusterID:    clusterID,
		ClusterName:  clusterName,
		Score:        inspection.Score,
		StartTime:    inspection.StartTime,
		EndTime:      inspection.EndTime,
		Duration:     inspection.Duration,
		Summary:      summary,
		Sections:     buildReportSections(result),
		Items:        make([]ReportCheckItem, 0),
		Issues:       make([]ReportIssue, 0),
	}
	for _, section := range cluster.Sections {
		for _, item := range section.Items {
			item.InspectionID = inspection.ID
			item.ClusterID = clusterID
			item.ClusterName = clusterName
			item.Section = section.Name
			cluster.Items = append(cluster.Items, item)
			if item.Status != model.CheckStatusWarning && item.Status != model.CheckStatusError {
				continue
			}
			cluster.SeverityStats.add(item.Severity)
			cluster.Issues = append(cluster.Issues, ReportIssue{
				InspectionID: inspection.ID,
				ClusterID:    clusterID,
				ClusterName:  clusterName,
				Section:      section.Name,
				Category:     item.Category,
				Name:         item.Name,
				Severity:     item.Severity,
				Status:       item.Status,
				Value:        item.Value,
				Expected:     item.Expected,
				Detail:       item.Detail,
				Suggestion:   item.Suggestion,
				Targets:      item.Targets,
				TargetTotal:  item.TargetTotal,
				TargetText:   item.TargetText,
			})
		}
	}
	sortReportIssues(cluster.Issues)
	return cluster
}

func sortReportIssues(issues []ReportIssue) {
	severityRank := map[string]int{model.CheckSeverityCritical: 0, model.CheckSeverityMajor: 1, model.CheckSeverityMinor: 2}
	statusRank := map[string]int{model.CheckStatusError: 0, model.CheckStatusWarning: 1}
	sort.SliceStable(issues, func(i, j int) bool {
		left, right := issues[i], issues[j]
		if severityRank[left.Severity] != severityRank[right.Severity] {
			return severityRank[left.Severity] < severityRank[right.Severity]
		}
		if statusRank[left.Status] != statusRank[right.Status] {
			return statusRank[left.Status] < statusRank[right.Status]
		}
		if left.ClusterName != right.ClusterName {
			return left.ClusterName < right.ClusterName
		}
		if left.Section != right.Section {
			return left.Section < right.Section
		}
		if left.Name != right.Name {
			return left.Name < right.Name
		}
		return left.InspectionID < right.InspectionID
	})
}

func buildReportSections(result *model.InspectionResult) []ReportSection {
	sections := make([]ReportSection, len(reportSectionNames))
	for i, name := range reportSectionNames {
		sections[i] = ReportSection{Name: name, Items: make([]ReportCheckItem, 0), Tables: make([]ReportTable, 0)}
	}
	overviewItems := make([]model.CheckItem, 0, len(result.Components.Items)+len(result.Config.Items))
	overviewItems = append(overviewItems, result.Components.Items...)
	overviewItems = append(overviewItems, result.Config.Items...)
	sections[0].Items = makeReportCheckItems(overviewItems)
	sections[0].Tables = append(sections[0].Tables,
		reportKVTable("巡检摘要", [][2]string{
			{"评分", strconv.Itoa(result.Score)},
			{"检查项总数", strconv.Itoa(result.Summary.TotalChecks)},
			{"通过", strconv.Itoa(result.Summary.PassedChecks)},
			{"警告", strconv.Itoa(result.Summary.WarningChecks)},
			{"失败", strconv.Itoa(result.Summary.FailedChecks)},
			{"耗时（秒）", strconv.Itoa(result.Summary.Duration)},
		}),
		componentReportTable("控制平面组件", result.Components.ControlPlane),
		componentReportTable("插件组件", result.Components.Addons),
		reportKVTable("配置统计", [][2]string{
			{"ConfigMap 总数", strconv.Itoa(result.Config.TotalConfigMaps)},
			{"Secret 总数（仅数量）", strconv.Itoa(result.Config.TotalSecrets)},
			{"命名空间数", strconv.Itoa(result.Config.NamespaceCount)},
			{"ResourceQuota 数", strconv.Itoa(result.Config.ResourceQuotaCount)},
			{"LimitRange 数", strconv.Itoa(result.Config.LimitRangeCount)},
			{"未设置资源限制的 Pod 数", strconv.Itoa(result.Config.NoRequestLimitPods)},
		}),
	)
	sections[1].Items = makeReportCheckItems(result.ClusterInfo.Items)
	sections[1].Tables = append(sections[1].Tables, reportKVTable("集群版本与连接", [][2]string{
		{"Kubernetes 版本", reportCell(result.ClusterInfo.Version)},
		{"平台", reportCell(result.ClusterInfo.Platform)},
		{"Git 版本", reportCell(result.ClusterInfo.GitVersion)},
		{"Go 版本", reportCell(result.ClusterInfo.GoVersion)},
		{"构建时间", reportCell(result.ClusterInfo.BuildDate)},
		{"连接状态", reportCell(result.ClusterInfo.ConnectionState)},
		{"连接延迟（毫秒）", strconv.FormatInt(result.ClusterInfo.ConnectionDelay, 10)},
	}))
	sections[2].Items = makeReportCheckItems(result.NodeHealth.Items)
	sections[2].Tables = append(sections[2].Tables,
		reportKVTable("节点健康统计", [][2]string{
			{"节点总数", strconv.Itoa(result.NodeHealth.TotalNodes)},
			{"Ready", strconv.Itoa(result.NodeHealth.ReadyNodes)},
			{"NotReady", strconv.Itoa(result.NodeHealth.NotReadyNodes)},
			{"资源压力节点", strconv.Itoa(result.NodeHealth.PressureNodes)},
			{"污点节点", strconv.Itoa(result.NodeHealth.TaintedNodes)},
		}),
		nodeResourceReportTable(result.NodeHealth.NodeUtilization, result.NodeOS == nil),
	)
	if result.NodeOS == nil {
		sections[2].Tables = append(sections[2].Tables, reportKVTable("节点指标来源", [][2]string{{"说明", "实测指标来源：节点健康分区（PromQL）。"}}))
	} else {
		sections[2].Tables = append(sections[2].Tables, reportKVTable("节点指标来源", [][2]string{{"说明", "实测指标统一在节点OS分区展示；本分区保留Kubernetes状态、容量和Pod信息。"}}))
	}
	sections[3].Items = makeReportCheckItems(result.Workloads.Items)
	sections[3].Tables = append(sections[3].Tables,
		reportKVTable("工作负载统计", [][2]string{
			{"Deployment 总数/健康", fmt.Sprintf("%d/%d", result.Workloads.TotalDeployments, result.Workloads.HealthyDeployments)},
			{"DaemonSet 总数/健康", fmt.Sprintf("%d/%d", result.Workloads.TotalDaemonSets, result.Workloads.HealthyDaemonSets)},
			{"StatefulSet 总数/健康", fmt.Sprintf("%d/%d", result.Workloads.TotalStatefulSets, result.Workloads.HealthyStatefulSets)},
			{"Pod 总数", strconv.Itoa(result.Workloads.TotalPods)},
			{"Running Pod", strconv.Itoa(result.Workloads.RunningPods)},
			{"Pending Pod", strconv.Itoa(result.Workloads.PendingPods)},
			{"Failed Pod", strconv.Itoa(result.Workloads.FailedPods)},
			{"高重启 Pod", strconv.Itoa(result.Workloads.HighRestartPods)},
			{"镜像拉取错误", strconv.Itoa(result.Workloads.ImagePullErrors)},
		}),
		podPhaseReportTable(result.Workloads.PodsByPhase),
		unhealthyWorkloadReportTable(result.Workloads.UnhealthyWorkloads),
	)
	sections[4].Items = makeReportCheckItems(result.Network.Items)
	sections[4].Tables = append(sections[4].Tables, reportKVTable("网络统计", [][2]string{
		{"Service 总数", strconv.Itoa(result.Network.TotalServices)},
		{"ClusterIP Service", strconv.Itoa(result.Network.ClusterIPServices)},
		{"NodePort Service", strconv.Itoa(result.Network.NodePortServices)},
		{"LoadBalancer Service", strconv.Itoa(result.Network.LoadBalancerServices)},
		{"无 Endpoint Service", strconv.Itoa(result.Network.NoEndpointServices)},
		{"Ingress 总数", strconv.Itoa(result.Network.TotalIngresses)},
		{"NetworkPolicy 总数", strconv.Itoa(result.Network.NetworkPolicies)},
	}))
	sections[5].Items = makeReportCheckItems(result.Storage.Items)
	sections[5].Tables = append(sections[5].Tables, reportKVTable("存储统计", [][2]string{
		{"PV 总数", strconv.Itoa(result.Storage.TotalPVs)},
		{"Available PV", strconv.Itoa(result.Storage.AvailablePVs)},
		{"Bound PV", strconv.Itoa(result.Storage.BoundPVs)},
		{"Released PV", strconv.Itoa(result.Storage.ReleasedPVs)},
		{"Failed PV", strconv.Itoa(result.Storage.FailedPVs)},
		{"PVC 总数", strconv.Itoa(result.Storage.TotalPVCs)},
		{"Bound PVC", strconv.Itoa(result.Storage.BoundPVCs)},
		{"Pending PVC", strconv.Itoa(result.Storage.PendingPVCs)},
		{"StorageClass 总数", strconv.Itoa(result.Storage.StorageClasses)},
		{"默认 StorageClass", reportCell(result.Storage.DefaultSC)},
	}))
	sections[6].Items = makeReportCheckItems(result.Security.Items)
	sections[6].Tables = append(sections[6].Tables, reportKVTable("安全统计", [][2]string{
		{"ServiceAccount 总数", strconv.Itoa(result.Security.ServiceAccounts)},
		{"Role 总数", strconv.Itoa(result.Security.Roles)},
		{"ClusterRole 总数", strconv.Itoa(result.Security.ClusterRoles)},
		{"RoleBinding 总数", strconv.Itoa(result.Security.RoleBindings)},
		{"ClusterRoleBinding 总数", strconv.Itoa(result.Security.ClusterRoleBindings)},
		{"特权 Pod 数", strconv.Itoa(result.Security.PrivilegedPods)},
		{"特权容器数", strconv.Itoa(result.Security.PrivilegedContainers)},
		{"hostNetwork Pod 数", strconv.Itoa(result.Security.HostNetworkPods)},
		{"root 用户容器数", strconv.Itoa(result.Security.RootUserContainers)},
		{"cluster-admin 绑定数", strconv.Itoa(result.Security.ClusterAdminBindings)},
	}))
	sections[7].Items = makeReportCheckItems(result.Capacity.Items)
	sections[7].Tables = append(sections[7].Tables, reportKVTable("容量统计", [][2]string{
		{"CPU 总量", reportCell(result.Capacity.TotalCPU)},
		{"CPU 已分配", reportCell(result.Capacity.AllocatedCPU)},
		{"CPU 分配比例", fmt.Sprintf("%.2f%%", result.Capacity.CPUAllocatePercent)},
		{"内存总量", reportCell(result.Capacity.TotalMemory)},
		{"内存已分配", reportCell(result.Capacity.AllocatedMemory)},
		{"内存分配比例", fmt.Sprintf("%.2f%%", result.Capacity.MemoryAllocatePercent)},
		{"Pod 总容量", strconv.Itoa(result.Capacity.TotalPodCapacity)},
		{"当前 Pod 数", strconv.Itoa(result.Capacity.CurrentPodCount)},
		{"Pod 密度", fmt.Sprintf("%.2f%%", result.Capacity.PodDensityPercent)},
	}))
	sections[8].Items = makeReportCheckItems(result.Events.Items)
	sections[8].Tables = append(sections[8].Tables,
		reportKVTable("事件统计", [][2]string{
			{"Warning 事件", strconv.Itoa(result.Events.WarningEvents)},
			{"Error 事件", strconv.Itoa(result.Events.ErrorEvents)},
		}),
		eventReportTable("最近事件", result.Events.RecentEvents),
		eventReportTable("高频事件", result.Events.HighFreqEvents),
	)
	if result.Certs != nil {
		sections[9].Items = makeReportCheckItems(result.Certs.Items)
		sections[9].Tables = append(sections[9].Tables, certReportTable(result.Certs.Certs))
	} else {
		sections[9].Tables = append(sections[9].Tables, certReportTable(nil))
	}
	if result.KeyNamespaces != nil {
		sections[10].Items = makeReportCheckItems(result.KeyNamespaces.Items)
		sections[10].Tables = append(sections[10].Tables, keyNamespaceReportTables(result.KeyNamespaces)...)
	} else {
		sections[10].Tables = append(sections[10].Tables, keyNamespaceReportTables(nil)...)
	}
	if result.HarmonyCloud != nil {
		sections[11].Items = makeReportCheckItems(result.HarmonyCloud.Items)
		sections[11].Tables = append(sections[11].Tables, harmonyCloudReportTable(result.HarmonyCloud.Resources))
	} else {
		sections[11].Tables = append(sections[11].Tables, harmonyCloudReportTable(nil))
	}
	if result.Middleware != nil {
		sections[12].Items = makeReportCheckItems(result.Middleware.Items)
		sections[12].Tables = append(sections[12].Tables,
			middlewareInstanceReportTable(result.Middleware.Instances),
			middlewareMetricReportTable(result.Middleware.Items),
		)
	} else {
		sections[12].Tables = append(sections[12].Tables, middlewareInstanceReportTable(nil), middlewareMetricReportTable(nil))
	}
	if result.NodeOS != nil {
		sections[13].Items = makeReportCheckItems(result.NodeOS.Items)
		sections[13].Tables = append(sections[13].Tables,
			nodeOSReportTable(result.NodeOS.Nodes),
			reportKVTable("节点指标来源", [][2]string{{"说明", "实测指标来源：节点OS分区（PromQL），包含Load、Swap和时间偏移。"}}),
		)
		if strings.TrimSpace(result.NodeOS.Note) != "" {
			sections[13].Tables = append(sections[13].Tables, reportKVTable("采集说明", [][2]string{{"说明", reportText(result.NodeOS.Note, 500)}}))
		}
	} else {
		sections[13].Tables = append(sections[13].Tables, nodeOSReportTable(nil))
	}
	finalizeReportSections(sections)
	return sections
}

func finalizeReportSections(sections []ReportSection) {
	for i := range sections {
		executed := len(sections[i].Items) > 0
		for _, table := range sections[i].Tables {
			if len(table.Rows) > 0 {
				executed = true
				break
			}
		}
		for j := range sections[i].Tables {
			if len(sections[i].Tables[j].Rows) > 0 || sections[i].Tables[j].EmptyText != "" {
				continue
			}
			if !executed {
				sections[i].Tables[j].EmptyText = "分区未执行或未启用。"
			} else {
				// 分区中的其他表或检查项失败，不代表本表采集失败。
				sections[i].Tables[j].EmptyText = "执行后无该表资源或未采集明细。"
			}
		}
	}
}

func makeReportCheckItems(items []model.CheckItem) []ReportCheckItem {
	result := make([]ReportCheckItem, 0, len(items))
	for _, item := range items {
		targets, targetText, targetTotal := makeReportTargets(item)
		result = append(result, ReportCheckItem{
			Category:    reportText(item.Category, 200),
			Name:        reportText(item.Name, 500),
			Severity:    item.Severity,
			Status:      reportText(item.Status, 50),
			Value:       reportText(item.Value, 500),
			Expected:    reportText(item.Expected, 500),
			Detail:      safeReportDetail(item.Detail),
			Suggestion:  reportText(item.Suggestion, 500),
			Targets:     targets,
			TargetTotal: targetTotal,
			TargetText:  targetText,
		})
	}
	return result
}

func makeReportTargets(item model.CheckItem) ([]model.CheckTarget, string, int) {
	total := item.TargetTotal
	if total < len(item.Targets) {
		total = len(item.Targets)
	}
	limit := len(item.Targets)
	if limit > ReportTargetDisplayLimit {
		limit = ReportTargetDisplayLimit
	}
	targets := append([]model.CheckTarget(nil), item.Targets[:limit]...)
	text := model.FormatCheckTargets(targets)
	if total > limit {
		note := fmt.Sprintf("共%d个，仅展示前%d个", total, limit)
		if text == "-" {
			text = note
		} else {
			text += "；" + note
		}
	}
	return targets, text, total
}

func reportText(value string, maxRunes int) string {
	value = strings.Join(strings.Fields(value), " ")
	if maxRunes <= 0 || utf8.RuneCountInString(value) <= maxRunes {
		return value
	}
	runes := []rune(value)
	return string(runes[:maxRunes]) + "…"
}

func reportCell(value string) string {
	value = reportText(value, 500)
	if value == "" {
		return "-"
	}
	return value
}

func safeReportDetail(value string) string {
	if strings.HasPrefix(strings.TrimSpace(value), "节点NotReady:") {
		return "节点NotReady（完整 condition message 已省略）"
	}
	return reportText(value, 0)
}

func newReportTable(name string, headers ...string) ReportTable {
	return ReportTable{Name: name, Headers: headers, Rows: make([][]string, 0)}
}

func reportKVTable(name string, values [][2]string) ReportTable {
	table := newReportTable(name, "指标", "值")
	for _, value := range values {
		table.Rows = append(table.Rows, []string{value[0], value[1]})
	}
	return table
}

func componentReportTable(name string, components []model.ComponentStatus) ReportTable {
	table := newReportTable(name, "组件", "Pod", "节点", "命名空间", "状态", "Ready", "重启次数", "运行时间")
	for _, component := range components {
		table.Rows = append(table.Rows, []string{
			reportCell(component.Name), reportCell(component.PodName), reportCell(component.NodeName),
			reportCell(component.Namespace), reportCell(component.Status), reportCell(component.Ready),
			strconv.Itoa(component.Restarts), reportCell(component.Age),
		})
	}
	return table
}

func nodeResourceReportTable(nodes []model.NodeResource, includeRuntime bool) ReportTable {
	headers := []string{"节点", "状态", "CPU容量", "内存容量", "Pod数", "Pod容量"}
	if includeRuntime {
		headers = []string{"节点", "状态", "CPU容量", "CPU已用", "CPU使用率", "内存容量", "内存已用", "内存使用率", "磁盘最大使用率", "最大使用挂载点", "Pod数", "Pod容量"}
	}
	table := newReportTable("节点实测与容量", headers...)
	for _, node := range nodes {
		row := []string{reportCell(node.Name), reportCell(node.Status), reportCell(node.CPUCapacity)}
		if includeRuntime {
			row = append(row,
				formatCollectedText(node.CPUUsed, node.CPUUsageCollected),
				formatCollectedPercent(node.CPUUsagePercent, node.CPUUsageCollected),
			)
		}
		row = append(row, reportCell(node.MemoryCapacity))
		if includeRuntime {
			row = append(row,
				formatCollectedText(node.MemoryUsed, node.MemoryUsageCollected),
				formatCollectedPercent(node.MemoryPercent, node.MemoryUsageCollected),
				formatCollectedPercent(node.DiskMaxPercent, node.DiskUsageCollected),
				formatCollectedText(node.DiskMaxMount, node.DiskUsageCollected),
			)
		}
		row = append(row, strconv.Itoa(node.PodCount), strconv.Itoa(node.PodCapacity))
		table.Rows = append(table.Rows, row)
	}
	return table
}

func podPhaseReportTable(phases map[string]int) ReportTable {
	table := newReportTable("Pod阶段统计", "阶段", "数量")
	names := make([]string, 0, len(phases))
	for phase := range phases {
		names = append(names, phase)
	}
	sort.Strings(names)
	for _, phase := range names {
		table.Rows = append(table.Rows, []string{reportCell(phase), strconv.Itoa(phases[phase])})
	}
	return table
}

func unhealthyWorkloadReportTable(workloads []model.WorkloadInfo) ReportTable {
	table := newReportTable("异常工作负载", "类型", "命名空间", "名称", "Ready", "状态", "原因")
	for _, workload := range workloads {
		table.Rows = append(table.Rows, []string{
			reportCell(workload.Kind), reportCell(workload.Namespace), reportCell(workload.Name),
			reportCell(workload.Ready), reportCell(workload.Status), reportCell(workload.Reason),
		})
	}
	return table
}

func eventReportTable(name string, events []model.EventInfo) ReportTable {
	table := newReportTable(name, "类型", "原因", "对象", "命名空间", "次数", "最后发生时间", "消息（截断）")
	for _, event := range events {
		table.Rows = append(table.Rows, []string{
			reportCell(event.Type), reportCell(event.Reason), reportCell(event.Object), reportCell(event.Namespace),
			strconv.Itoa(event.Count), reportCell(event.LastSeen), reportText(event.Message, 300),
		})
	}
	return table
}

func certReportTable(certs []model.CertInfo) ReportTable {
	table := newReportTable("证书有效期", "名称", "来源", "Subject", "Issuer", "到期时间", "剩余天数", "Endpoint")
	for _, cert := range certs {
		notAfter := "-"
		if !cert.NotAfter.IsZero() {
			notAfter = cert.NotAfter.Format("2006-01-02 15:04:05")
		}
		table.Rows = append(table.Rows, []string{
			reportCell(cert.Name), reportCell(cert.Source), reportText(cert.Subject, 300), reportText(cert.Issuer, 300),
			notAfter, strconv.Itoa(cert.DaysLeft), reportCell(cert.Endpoint),
		})
	}
	return table
}

func keyNamespaceReportTables(result *model.KeyNamespacesResult) []ReportTable {
	workloadTable := newReportTable("关键命名空间工作负载", "命名空间", "类型", "名称", "Ready副本", "期望副本", "已配置反亲和")
	podTable := newReportTable("异常Pod", "命名空间", "所属工作负载", "Pod", "阶段", "原因", "重启次数")
	backupTable := newReportTable("控制面备份", "命名空间", "名称", "阶段", "完成时间", "过期时间", "完成至今（小时）")
	if result == nil {
		return []ReportTable{workloadTable, podTable, backupTable}
	}
	for _, workload := range result.Workloads {
		workloadTable.Rows = append(workloadTable.Rows, []string{
			reportCell(workload.Namespace), reportCell(workload.Kind), reportCell(workload.Name),
			strconv.FormatInt(int64(workload.ReadyReplicas), 10), strconv.FormatInt(int64(workload.DesiredReplicas), 10),
			strconv.FormatBool(workload.HasAntiAffinity),
		})
		for _, pod := range workload.AbnormalPods {
			podTable.Rows = append(podTable.Rows, []string{
				reportCell(workload.Namespace), reportCell(workload.Name), reportCell(pod.Name), reportCell(pod.Phase),
				reportCell(pod.Reason), strconv.FormatInt(int64(pod.Restarts), 10),
			})
		}
	}
	for _, backup := range result.Backups {
		backupTable.Rows = append(backupTable.Rows, []string{
			reportCell(backup.Namespace), reportCell(backup.Name), reportCell(backup.Phase), reportCell(backup.Completion),
			reportCell(backup.Expiration), strconv.Itoa(backup.AgeHours),
		})
	}
	return []ReportTable{workloadTable, podTable, backupTable}
}

func harmonyCloudReportTable(resources []model.HarmonyCloudResource) ReportTable {
	table := newReportTable("HarmonyCloud资源", "类型", "命名空间", "名称", "阶段", "Ready/时间", "状态", "摘要")
	for _, resource := range resources {
		table.Rows = append(table.Rows, []string{
			reportCell(resource.Kind), reportCell(resource.Namespace), reportCell(resource.Name), reportCell(resource.Phase),
			reportCell(resource.Ready), reportCell(resource.Status), reportText(resource.Detail, 500),
		})
	}
	return table
}

func middlewareInstanceReportTable(instances []model.MiddlewareInstance) ReportTable {
	table := newReportTable("中间件实例", "类型", "Kind", "命名空间", "名称", "阶段", "Condition摘要", "状态", "问题摘要")
	for _, instance := range instances {
		table.Rows = append(table.Rows, []string{
			reportCell(instance.Type), reportCell(instance.Kind), reportCell(instance.Namespace), reportCell(instance.Name),
			reportCell(instance.Phase), reportText(instance.Conditions, 500), reportCell(instance.Status),
			reportText(strings.Join(instance.Issues, "；"), 500),
		})
	}
	return table
}

func middlewareMetricReportTable(items []model.CheckItem) ReportTable {
	table := newReportTable("中间件指标", "检查项", "等级", "状态", "当前值", "说明")
	metricNames := make(map[string]struct{}, len(mwMetricRules))
	for _, rule := range mwMetricRules {
		metricNames[rule.Name] = struct{}{}
	}
	for _, item := range items {
		if _, ok := metricNames[item.Name]; !ok {
			continue
		}
		table.Rows = append(table.Rows, []string{
			reportCell(item.Name), item.Severity, reportCell(item.Status), reportCell(item.Value), safeReportDetail(item.Detail),
		})
	}
	return table
}

func nodeOSReportTable(nodes []model.NodeOSMetric) ReportTable {
	table := newReportTable("节点OS实测指标", "节点", "数据状态", "磁盘最大使用率", "挂载点", "Load5", "CPU核数", "CPU已用核数", "CPU使用率", "负载比", "Swap(MB)", "时间偏移(秒)", "内存使用量", "内存总量", "内存使用率")
	for _, node := range nodes {
		state := "已采集"
		if node.Missing {
			state = "未采集"
		}
		table.Rows = append(table.Rows, []string{
			reportCell(node.NodeName), state,
			formatCollectedPercent(node.DiskMaxPercent, node.DiskUsageCollected && !node.Missing),
			formatCollectedText(node.DiskMaxMount, node.DiskUsageCollected && !node.Missing),
			formatOptionalFloat(node.Load5, !node.Missing),
			formatOptionalInt(node.CPUCores, node.CPUCores > 0 && !node.Missing),
			formatOptionalFloat(node.CPUUsedCores, node.CPUUsedCollected && !node.Missing),
			formatCollectedPercent(node.CPUUsagePercent, node.CPUUsageCollected && !node.Missing),
			formatOptionalFloat(node.LoadRatio, node.CPUCores > 0 && !node.Missing),
			formatOptionalFloat(node.SwapTotalMB, !node.Missing),
			formatOptionalFloat(node.TimeOffsetSec, !node.Missing),
			formatCollectedText(node.MemoryUsed, node.MemoryUsageCollected && !node.Missing),
			formatCollectedText(node.MemoryTotal, node.MemoryUsageCollected && !node.Missing),
			formatCollectedPercent(node.MemUsedPercent, node.MemoryUsageCollected && !node.Missing),
		})
	}
	return table
}

func formatCollectedPercent(value float64, collected bool) string {
	if !collected {
		return "未采集"
	}
	return fmt.Sprintf("%.2f%%", value)
}

func formatCollectedText(value string, collected bool) string {
	if !collected {
		return "未采集"
	}
	return reportCell(value)
}

func formatOptionalFloat(value float64, collected bool) string {
	if !collected {
		return "未采集"
	}
	return fmt.Sprintf("%.2f", value)
}

func formatOptionalInt(value int, collected bool) string {
	if !collected {
		return "未采集"
	}
	return strconv.Itoa(value)
}
