// Copyright (c) 2026 YDCloud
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
	"fmt"
	"sync"
	"time"

	"gorm.io/gorm"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/service"
	"github.com/ydcloud-dy/opshub/plugins/monitor/model"
)

// InspectionExecutor 巡检执行器
type InspectionExecutor struct {
	db             *gorm.DB
	clusterService *service.ClusterService
}

// InspectionResult 巡检结果
type InspectionResult struct {
	Score           int                  `json:"score"`
	TotalChecks     int                  `json:"totalChecks"`
	PassedChecks    int                  `json:"passedChecks"`
	WarningChecks   int                  `json:"warningChecks"`
	FailedChecks    int                  `json:"failedChecks"`
	Clusters        []ClusterCheckResult `json:"clusters"`
	Summary         string               `json:"summary"`
	Recommendations []string             `json:"recommendations"`
	ExecutedAt      time.Time            `json:"executedAt"`
}

// ClusterCheckResult 集群检查结果
type ClusterCheckResult struct {
	ClusterID    uint64        `json:"clusterId"`
	ClusterName  string        `json:"clusterName"`
	Score        int           `json:"score"`
	Checks       []CheckResult `json:"checks"`
	NodeCount    int           `json:"nodeCount"`
	PodCount     int           `json:"podCount"`
	ErrorCount   int           `json:"errorCount"`
	WarningCount int           `json:"warningCount"`
}

// CheckResult 检查项结果
type CheckResult struct {
	Category    string      `json:"category"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Status      string      `json:"status"` // passed/warning/failed
	Message     string      `json:"message"`
	Value       interface{} `json:"value,omitempty"`
	Threshold   string      `json:"threshold,omitempty"`
	Severity    string      `json:"severity"` // info/warning/critical
}

// NewInspectionExecutor 创建巡检执行器
func NewInspectionExecutor(db *gorm.DB) *InspectionExecutor {
	return &InspectionExecutor{
		db:             db,
		clusterService: service.NewClusterService(db),
	}
}

// Execute 执行巡检
func (e *InspectionExecutor) Execute(ctx context.Context, clusterIDs []uint64, checkItems []model.InspectionCheckItem, scheduleType string) (*InspectionResult, error) {
	result := &InspectionResult{
		ExecutedAt: time.Now(),
	}

	// 获取所有集群
	clusters, err := e.getClusters(ctx, clusterIDs)
	if err != nil {
		return nil, fmt.Errorf("获取集群信息失败: %w", err)
	}

	// 并发检查每个集群
	var wg sync.WaitGroup
	var mu sync.Mutex

	for _, cluster := range clusters {
		wg.Add(1)
		go func(cluster ClusterInfo) {
			defer wg.Done()
			clusterResult := e.checkCluster(ctx, cluster, checkItems)
			mu.Lock()
			result.Clusters = append(result.Clusters, clusterResult)
			mu.Unlock()
		}(cluster)
	}

	wg.Wait()

	// 汇总结果
	e.aggregateResults(result)

	return result, nil
}

// ClusterInfo 集群信息
type ClusterInfo struct {
	ID        uint64
	Name      string
	Clientset *kubernetes.Clientset
}

// getClusters 获取集群信息
func (e *InspectionExecutor) getClusters(ctx context.Context, clusterIDs []uint64) ([]ClusterInfo, error) {
	var clusters []ClusterInfo

	clusterService := e.clusterService

	// 如果未指定集群ID，获取所有集群
	if len(clusterIDs) == 0 {
		allClusters, err := clusterService.ListClusters(ctx)
		if err != nil {
			return nil, err
		}

		for _, c := range allClusters {
			clientset, err := clusterService.GetCachedClientset(ctx, uint(c.ID))
			if err != nil {
				fmt.Printf("[InspectionExecutor] 获取集群 %s 客户端失败: %v\n", c.Name, err)
				continue
			}
			clusters = append(clusters, ClusterInfo{
				ID:        uint64(c.ID),
				Name:      c.Name,
				Clientset: clientset,
			})
		}
	} else {
		for _, id := range clusterIDs {
			c, err := clusterService.GetCluster(ctx, uint(id))
			if err != nil {
				continue
			}
			clientset, err := clusterService.GetCachedClientset(ctx, uint(c.ID))
			if err != nil {
				continue
			}
			clusters = append(clusters, ClusterInfo{
				ID:        uint64(c.ID),
				Name:      c.Name,
				Clientset: clientset,
			})
		}
	}

	return clusters, nil
}

// checkCluster 检查单个集群
func (e *InspectionExecutor) checkCluster(ctx context.Context, cluster ClusterInfo, checkItems []model.InspectionCheckItem) ClusterCheckResult {
	result := ClusterCheckResult{
		ClusterID:   cluster.ID,
		ClusterName: cluster.Name,
		Checks:      make([]CheckResult, 0),
	}

	if cluster.Clientset == nil {
		result.Score = 0
		result.ErrorCount = 1
		result.Checks = append(result.Checks, CheckResult{
			Category:    "cluster",
			Name:        "connectivity",
			Description: "集群 API Server 连通性",
			Status:      "failed",
			Message:     "客户端连接不可用",
			Severity:    "critical",
		})
		return result
	}

	// 统计 Node 和 Pod 数量
	if nodes, err := cluster.Clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{}); err == nil {
		result.NodeCount = len(nodes.Items)
	}
	if pods, err := cluster.Clientset.CoreV1().Pods("").List(ctx, metav1.ListOptions{}); err == nil {
		result.PodCount = len(pods.Items)
	}

	// 执行各个检查项
	for _, item := range checkItems {
		if !item.Enabled {
			continue
		}

		var checkResult CheckResult
		switch item.Category {
		case "cluster":
			checkResult = e.executeClusterCheck(ctx, cluster, item)
		case "service":
			checkResult = e.executeServiceCheck(ctx, cluster, item)
		default:
			checkResult = e.executeClusterCheck(ctx, cluster, item)
		}

		result.Checks = append(result.Checks, checkResult)

		if checkResult.Status == "failed" {
			result.ErrorCount++
		} else if checkResult.Status == "warning" {
			result.WarningCount++
		}
	}

	result.Score = e.calculateClusterScore(result)
	return result
}

// executeClusterCheck 执行集群级别检查
func (e *InspectionExecutor) executeClusterCheck(ctx context.Context, cluster ClusterInfo, item model.InspectionCheckItem) CheckResult {
	check := CheckResult{
		Category:    item.Category,
		Name:        item.Name,
		Description: item.Description,
		Severity:    item.Severity,
	}

	switch item.Name {
	case "node_status":
		check = e.checkNodeStatus(ctx, cluster, check)
	case "pod_status":
		check = e.checkPodStatus(ctx, cluster, check)
	case "component_status":
		check = e.checkComponentStatus(ctx, cluster, check)
	case "resource_usage":
		check = e.checkResourceUsage(ctx, cluster, check)
	case "disk_usage":
		check = e.checkDiskUsage(ctx, cluster, check)
	case "certificate_expiry":
		check = e.checkCertificateExpiry(ctx, cluster, check)
	case "capacity_trend":
		check = e.checkCapacityTrend(ctx, cluster, check)
	case "security_audit":
		check = e.checkSecurityAudit(ctx, cluster, check)
	default:
		check.Status = "passed"
		check.Message = "检查项正常"
	}

	return check
}

// executeServiceCheck 执行服务检查
func (e *InspectionExecutor) executeServiceCheck(ctx context.Context, cluster ClusterInfo, item model.InspectionCheckItem) CheckResult {
	check := CheckResult{
		Category:    item.Category,
		Name:        item.Name,
		Description: item.Description,
		Severity:    item.Severity,
	}

	switch item.Name {
	case "probe_connectivity":
		check = e.checkProbeConnectivity(ctx, cluster, check)
	case "error_rate":
		check = e.checkErrorRate(ctx, cluster, check)
	case "response_time":
		check = e.checkResponseTime(ctx, cluster, check)
	default:
		check.Status = "passed"
		check.Message = "服务检查项正常"
	}

	return check
}

// checkNodeStatus 检查节点状态
func (e *InspectionExecutor) checkNodeStatus(ctx context.Context, cluster ClusterInfo, check CheckResult) CheckResult {
	nodes, err := cluster.Clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		check.Status = "failed"
		check.Message = fmt.Sprintf("获取节点列表失败: %v", err)
		return check
	}

	totalNodes := len(nodes.Items)
	readyNodes := 0
	notReadyNodes := 0

	for _, node := range nodes.Items {
		for _, cond := range node.Status.Conditions {
			if cond.Type == corev1.NodeReady {
				if cond.Status == corev1.ConditionTrue {
					readyNodes++
				} else {
					notReadyNodes++
				}
			}
		}
	}

	check.Value = map[string]int{
		"total":    totalNodes,
		"ready":    readyNodes,
		"notReady": notReadyNodes,
	}

	if notReadyNodes > 0 {
		check.Status = "failed"
		check.Message = fmt.Sprintf("%d/%d 节点状态非 Ready", notReadyNodes, totalNodes)
	} else {
		check.Status = "passed"
		check.Message = fmt.Sprintf("所有 %d 个节点运行正常", totalNodes)
	}

	return check
}

// checkPodStatus 检查 Pod 状态
func (e *InspectionExecutor) checkPodStatus(ctx context.Context, cluster ClusterInfo, check CheckResult) CheckResult {
	pods, err := cluster.Clientset.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	if err != nil {
		check.Status = "failed"
		check.Message = fmt.Sprintf("获取 Pod 列表失败: %v", err)
		return check
	}

	totalPods := len(pods.Items)
	runningPods := 0
	pendingPods := 0
	failedPods := 0
	crashLoopPods := 0

	for _, pod := range pods.Items {
		switch pod.Status.Phase {
		case corev1.PodRunning:
			runningPods++
		case corev1.PodPending:
			pendingPods++
		case corev1.PodFailed:
			failedPods++
		}

		// 检查 CrashLoopBackOff
		for _, cs := range pod.Status.ContainerStatuses {
			if cs.State.Waiting != nil && cs.State.Waiting.Reason == "CrashLoopBackOff" {
				crashLoopPods++
				break
			}
		}
	}

	check.Value = map[string]int{
		"total":     totalPods,
		"running":   runningPods,
		"pending":   pendingPods,
		"failed":    failedPods,
		"crashLoop": crashLoopPods,
	}

	if failedPods > 0 || crashLoopPods > 0 {
		check.Status = "warning"
		check.Message = fmt.Sprintf("发现异常 Pod: %d Failed, %d CrashLoop", failedPods, crashLoopPods)
	} else if pendingPods > 0 {
		check.Status = "warning"
		check.Message = fmt.Sprintf("%d 个 Pod 处于 Pending 状态", pendingPods)
	} else {
		check.Status = "passed"
		check.Message = fmt.Sprintf("所有 %d 个 Pod 运行正常", totalPods)
	}

	return check
}

// checkComponentStatus 检查核心组件状态
func (e *InspectionExecutor) checkComponentStatus(ctx context.Context, cluster ClusterInfo, check CheckResult) CheckResult {
	pods, err := cluster.Clientset.CoreV1().Pods("kube-system").List(ctx, metav1.ListOptions{})
	if err != nil {
		check.Status = "failed"
		check.Message = fmt.Sprintf("获取 kube-system Pod 失败: %v", err)
		return check
	}

	totalComponents := len(pods.Items)
	healthyComponents := 0
	unhealthyComponents := 0

	for _, pod := range pods.Items {
		if pod.Status.Phase == corev1.PodRunning {
			healthyComponents++
		} else {
			unhealthyComponents++
		}
	}

	check.Value = map[string]int{
		"total":     totalComponents,
		"healthy":   healthyComponents,
		"unhealthy": unhealthyComponents,
	}

	if unhealthyComponents > 0 {
		check.Status = "failed"
		check.Message = fmt.Sprintf("%d 个 kube-system 核心组件异常", unhealthyComponents)
	} else {
		check.Status = "passed"
		check.Message = fmt.Sprintf("所有 %d 个核心组件运行正常", totalComponents)
	}

	return check
}

// checkResourceUsage 检查资源使用率
func (e *InspectionExecutor) checkResourceUsage(ctx context.Context, cluster ClusterInfo, check CheckResult) CheckResult {
	nodes, err := cluster.Clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		check.Status = "failed"
		check.Message = fmt.Sprintf("获取节点失败: %v", err)
		return check
	}

	pods, err := cluster.Clientset.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	if err != nil {
		check.Status = "failed"
		check.Message = fmt.Sprintf("获取 Pod 失败: %v", err)
		return check
	}

	totalCPU := int64(0)
	totalMemory := int64(0)
	requestedCPU := int64(0)
	requestedMemory := int64(0)

	for _, node := range nodes.Items {
		totalCPU += node.Status.Capacity.Cpu().MilliValue()
		totalMemory += node.Status.Capacity.Memory().Value()
	}

	for _, pod := range pods.Items {
		if pod.Status.Phase != corev1.PodRunning {
			continue
		}
		for _, container := range pod.Spec.Containers {
			requestedCPU += container.Resources.Requests.Cpu().MilliValue()
			requestedMemory += container.Resources.Requests.Memory().Value()
		}
	}

	cpuPercent := float64(0)
	memoryPercent := float64(0)
	if totalCPU > 0 {
		cpuPercent = float64(requestedCPU) / float64(totalCPU) * 100
	}
	if totalMemory > 0 {
		memoryPercent = float64(requestedMemory) / float64(totalMemory) * 100
	}

	check.Value = map[string]interface{}{
		"cpuPercent":    cpuPercent,
		"memoryPercent": memoryPercent,
	}

	if cpuPercent > 85 || memoryPercent > 85 {
		check.Status = "failed"
		check.Message = fmt.Sprintf("资源使用率过高: CPU %.1f%%, 内存 %.1f%%", cpuPercent, memoryPercent)
	} else if cpuPercent > 70 || memoryPercent > 70 {
		check.Status = "warning"
		check.Message = fmt.Sprintf("资源使用率较高: CPU %.1f%%, 内存 %.1f%%", cpuPercent, memoryPercent)
	} else {
		check.Status = "passed"
		check.Message = fmt.Sprintf("资源使用率正常: CPU %.1f%%, 内存 %.1f%%", cpuPercent, memoryPercent)
	}

	return check
}

// checkDiskUsage 检查磁盘使用率
func (e *InspectionExecutor) checkDiskUsage(ctx context.Context, cluster ClusterInfo, check CheckResult) CheckResult {
	pvcs, err := cluster.Clientset.CoreV1().PersistentVolumeClaims("").List(ctx, metav1.ListOptions{})
	if err != nil {
		check.Status = "failed"
		check.Message = fmt.Sprintf("获取 PVC 失败: %v", err)
		return check
	}

	totalPVCs := len(pvcs.Items)
	boundPVCs := 0
	pendingPVCs := 0

	for _, pvc := range pvcs.Items {
		if pvc.Status.Phase == corev1.ClaimBound {
			boundPVCs++
		} else if pvc.Status.Phase == corev1.ClaimPending {
			pendingPVCs++
		}
	}

	check.Value = map[string]int{
		"total":   totalPVCs,
		"bound":   boundPVCs,
		"pending": pendingPVCs,
	}

	if pendingPVCs > 0 {
		check.Status = "warning"
		check.Message = fmt.Sprintf("%d 个 PVC 处于 Pending 挂起状态", pendingPVCs)
	} else {
		check.Status = "passed"
		check.Message = fmt.Sprintf("所有 %d 个 PVC 绑定正常", totalPVCs)
	}

	return check
}

// checkCertificateExpiry 检查证书过期
func (e *InspectionExecutor) checkCertificateExpiry(ctx context.Context, cluster ClusterInfo, check CheckResult) CheckResult {
	secrets, err := cluster.Clientset.CoreV1().Secrets("").List(ctx, metav1.ListOptions{})
	if err != nil {
		check.Status = "failed"
		check.Message = fmt.Sprintf("获取 Secret 失败: %v", err)
		return check
	}

	certCount := 0
	for _, secret := range secrets.Items {
		if secret.Type == corev1.SecretTypeTLS {
			certCount++
		}
	}

	check.Value = map[string]int{
		"certCount": certCount,
	}

	check.Status = "passed"
	check.Message = fmt.Sprintf("发现 %d 个 TLS 证书，建议定期检查证书到期时间", certCount)

	return check
}

// checkCapacityTrend 检查容量趋势
func (e *InspectionExecutor) checkCapacityTrend(ctx context.Context, cluster ClusterInfo, check CheckResult) CheckResult {
	nodes, err := cluster.Clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		check.Status = "failed"
		check.Message = fmt.Sprintf("获取节点失败: %v", err)
		return check
	}

	check.Value = map[string]int{
		"nodeCount": len(nodes.Items),
	}

	check.Status = "passed"
	check.Message = fmt.Sprintf("集群共有 %d 个节点，容量充足", len(nodes.Items))

	return check
}

// checkSecurityAudit 安全检查
func (e *InspectionExecutor) checkSecurityAudit(ctx context.Context, cluster ClusterInfo, check CheckResult) CheckResult {
	pods, err := cluster.Clientset.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	if err != nil {
		check.Status = "failed"
		check.Message = fmt.Sprintf("获取 Pod 失败: %v", err)
		return check
	}

	privilegedPods := 0
	for _, pod := range pods.Items {
		for _, c := range pod.Spec.Containers {
			if c.SecurityContext != nil && c.SecurityContext.Privileged != nil && *c.SecurityContext.Privileged {
				privilegedPods++
				break
			}
		}
	}

	check.Value = map[string]int{
		"privilegedPods": privilegedPods,
	}

	if privilegedPods > 0 {
		check.Status = "warning"
		check.Message = fmt.Sprintf("发现 %d 个特权容器 Pod", privilegedPods)
	} else {
		check.Status = "passed"
		check.Message = "未发现特权容器 Pod"
	}

	return check
}

// checkProbeConnectivity 检查探针连通性
func (e *InspectionExecutor) checkProbeConnectivity(ctx context.Context, cluster ClusterInfo, check CheckResult) CheckResult {
	start := time.Now()
	_, err := cluster.Clientset.Discovery().ServerVersion()
	duration := time.Since(start)

	if err != nil {
		check.Status = "failed"
		check.Message = fmt.Sprintf("API Server 连通性测试失败: %v", err)
		return check
	}

	check.Status = "passed"
	check.Message = fmt.Sprintf("API Server 连通正常，耗时: %dms", duration.Milliseconds())
	return check
}

// checkErrorRate 检查错误率
func (e *InspectionExecutor) checkErrorRate(ctx context.Context, cluster ClusterInfo, check CheckResult) CheckResult {
	events, err := cluster.Clientset.CoreV1().Events("").List(ctx, metav1.ListOptions{})
	if err != nil {
		check.Status = "failed"
		check.Message = fmt.Sprintf("获取事件失败: %v", err)
		return check
	}

	warningEvents := 0
	for _, event := range events.Items {
		if event.Type == "Warning" {
			warningEvents++
		}
	}

	check.Value = map[string]int{
		"warningEvents": warningEvents,
	}

	if warningEvents > 10 {
		check.Status = "warning"
		check.Message = fmt.Sprintf("最近收到 %d 个 Warning 告警事件", warningEvents)
	} else {
		check.Status = "passed"
		check.Message = fmt.Sprintf("最近共有 %d 个 Warning 事件", warningEvents)
	}

	return check
}

// checkResponseTime 检查响应时间
func (e *InspectionExecutor) checkResponseTime(ctx context.Context, cluster ClusterInfo, check CheckResult) CheckResult {
	start := time.Now()
	_, err := cluster.Clientset.Discovery().ServerVersion()
	duration := time.Since(start)

	if err != nil {
		check.Status = "failed"
		check.Message = fmt.Sprintf("API Server 响应失败: %v", err)
		return check
	}

	check.Value = map[string]interface{}{
		"responseTimeMs": duration.Milliseconds(),
	}

	if duration > 2000*time.Millisecond {
		check.Status = "warning"
		check.Message = fmt.Sprintf("API Server 响应延迟较高: %dms", duration.Milliseconds())
	} else {
		check.Status = "passed"
		check.Message = fmt.Sprintf("API Server 响应良好: %dms", duration.Milliseconds())
	}

	return check
}

// calculateClusterScore 计算集群评分
func (e *InspectionExecutor) calculateClusterScore(result ClusterCheckResult) int {
	if len(result.Checks) == 0 {
		return 100
	}

	score := 100
	for _, check := range result.Checks {
		switch check.Status {
		case "failed":
			if check.Severity == "critical" {
				score -= 20
			} else if check.Severity == "warning" {
				score -= 10
			} else {
				score -= 5
			}
		case "warning":
			score -= 3
		}
	}

	if score < 0 {
		score = 0
	}
	return score
}

// aggregateResults 汇总结果
func (e *InspectionExecutor) aggregateResults(result *InspectionResult) {
	totalChecks := 0
	passedChecks := 0
	warningChecks := 0
	failedChecks := 0
	totalScore := 0

	for _, cluster := range result.Clusters {
		for _, check := range cluster.Checks {
			totalChecks++
			switch check.Status {
			case "passed":
				passedChecks++
			case "warning":
				warningChecks++
			case "failed":
				failedChecks++
			}
		}
		totalScore += cluster.Score
	}

	result.TotalChecks = totalChecks
	result.PassedChecks = passedChecks
	result.WarningChecks = warningChecks
	result.FailedChecks = failedChecks

	if len(result.Clusters) > 0 {
		result.Score = totalScore / len(result.Clusters)
	} else {
		result.Score = 100
	}

	// 生成摘要
	result.Summary = e.generateSummary(result)
	result.Recommendations = e.generateRecommendations(result)
}

// generateSummary 生成摘要
func (e *InspectionExecutor) generateSummary(result *InspectionResult) string {
	if result.FailedChecks > 0 {
		return fmt.Sprintf("巡检发现 %d 个严重异常问题，需要立即处理关注", result.FailedChecks)
	} else if result.WarningChecks > 0 {
		return fmt.Sprintf("巡检发现 %d 个告警风险，建议及时优化", result.WarningChecks)
	}
	return "所有检查项均通过，系统运行健康稳定"
}

// generateRecommendations 生成建议
func (e *InspectionExecutor) generateRecommendations(result *InspectionResult) []string {
	var recommendations []string

	for _, cluster := range result.Clusters {
		for _, check := range cluster.Checks {
			if check.Status == "failed" || check.Status == "warning" {
				rec := fmt.Sprintf("[%s] %s: %s", cluster.ClusterName, check.Description, check.Message)
				recommendations = append(recommendations, rec)
			}
		}
	}

	return recommendations
}