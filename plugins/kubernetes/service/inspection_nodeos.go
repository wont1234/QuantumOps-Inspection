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
	"fmt"
	"math"
	"net"
	"path"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	k8smodels "github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
)

// 节点 OS 层 PromQL（node_exporter 指标）
const (
	promNodeIdentity      = `node_uname_info`
	promNodeDiskUsage     = `100 * (1 - node_filesystem_avail_bytes{fstype!~"tmpfs|overlay|nsfs|squashfs|proc|sysfs|devtmpfs",mountpoint!~"/run.*|/boot.*"} / node_filesystem_size_bytes{fstype!~"tmpfs|overlay|nsfs|squashfs|proc|sysfs|devtmpfs",mountpoint!~"/run.*|/boot.*"})`
	promNodeLoad5         = `node_load5`
	promNodeCPUCores      = `count by (instance, node, nodename, hostname, kubernetes_node) (node_cpu_seconds_total{mode="idle"})`
	promNodeCPUUsage      = `100 * (1 - avg by (instance, node, nodename, hostname, kubernetes_node) (rate(node_cpu_seconds_total{mode="idle"}[5m])))`
	promNodeCPUUsedCores  = `sum by (instance, node, nodename, hostname, kubernetes_node) (rate(node_cpu_seconds_total{mode!="idle"}[5m]))`
	promNodeMemUsage      = `100 * (1 - node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes)`
	promNodeMemUsedBytes  = `node_memory_MemTotal_bytes - node_memory_MemAvailable_bytes`
	promNodeMemTotalBytes = `node_memory_MemTotal_bytes`
	promNodeSwapTotal     = `node_memory_SwapTotal_bytes`
	promNodeTimeOff       = `node_timex_offset_seconds`
)

type nodeRuntimeMetrics struct {
	ByNode    map[string]*model.NodeOSMetric
	NodeNames []string
	Note      string
}

var nodeMetricIdentityLabels = []string{"node", "nodename", "kubernetes_node", "hostname", "instance"}

// resolveNodeMetricName 兼容 Prometheus 的 node 标签、node_exporter 主机名和 instance/IP。
func resolveNodeMetricName(metric map[string]string, ipToNode, aliases map[string]string, nodeSet map[string]struct{}) string {
	resolve := func(value string) string {
		host := normalizeNodeMetricHost(value)
		for _, candidate := range []string{strings.TrimSpace(value), host} {
			if candidate == "" {
				continue
			}
			if _, ok := nodeSet[candidate]; ok {
				return candidate
			}
			if ip := normalizeNodeMetricIP(candidate); ip != "" {
				if name := ipToNode[ip]; name != "" {
					return name
				}
			}
			if name := aliases[strings.ToLower(candidate)]; name != "" {
				return name
			}
		}
		return ""
	}
	for _, label := range nodeMetricIdentityLabels {
		if name := resolve(metric[label]); name != "" {
			return name
		}
	}
	if len(nodeSet) > 0 {
		return ""
	}
	// 节点列表不可用时不掌握集群成员，保留 instance 以维持原有展示行为。
	return normalizeNodeMetricHost(metric["instance"])
}

func normalizeNodeMetricHost(value string) string {
	value = strings.TrimSpace(value)
	if host, _, err := net.SplitHostPort(value); err == nil {
		value = host
	} else if strings.Count(value, ":") == 1 {
		value = strings.SplitN(value, ":", 2)[0]
	}
	return strings.Trim(strings.TrimSpace(value), "[]")
}

// normalizeNodeMetricIP 支持纯 IP、host:port 以及节点名末尾的 IPv4。
func normalizeNodeMetricIP(value string) string {
	if ip := normalizeInstanceIP(value); ip != "" {
		return ip
	}
	host := normalizeNodeMetricHost(value)
	if ip := normalizeInstanceIP(host); ip != "" {
		return ip
	}
	parts := strings.Split(host, ".")
	if len(parts) < 4 {
		return ""
	}
	ip := net.ParseIP(strings.Join(parts[len(parts)-4:], "."))
	if ip == nil || ip.To4() == nil {
		return ""
	}
	return ip.String()
}

func promQueryFailureReason(err error) string {
	if err == nil {
		return ""
	}
	message := strings.ToLower(err.Error())
	switch {
	case strings.Contains(message, "deadline exceeded"), strings.Contains(message, "timeout"):
		return "数据源查询超时"
	case strings.Contains(message, "connection refused"):
		return "数据源连接被拒绝"
	case strings.Contains(message, "no such host"):
		return "数据源域名无法解析"
	case strings.Contains(message, "certificate"), strings.Contains(message, "tls"):
		return "数据源 TLS 证书校验失败"
	case strings.Contains(message, "prometheus 返回 http"),
		strings.Contains(message, "promql 查询失败"),
		strings.Contains(message, "数据源不存在"),
		strings.Contains(message, "数据源已禁用"):
		// 这些错误不包含数据源地址或凭据。
		return err.Error()
	default:
		return "数据源连接或响应异常"
	}
}

// collectNodeRuntimeMetrics 一次采集供节点健康和节点 OS 共同使用，全程仅查询 Prometheus。
func (s *InspectionService) collectNodeRuntimeMetrics(ctx context.Context, clusterID uint, clientset *kubernetes.Clientset) *nodeRuntimeMetrics {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	runtime := &nodeRuntimeMetrics{ByNode: map[string]*model.NodeOSMetric{}}
	addNote := func(note string) {
		if runtime.Note != "" {
			runtime.Note += "；"
		}
		runtime.Note += note
	}
	ipToNode := map[string]string{}
	nodeAliases := map[string]string{}
	nodeSet := map[string]struct{}{}
	addNodeAlias := func(alias, name string) {
		key := strings.ToLower(normalizeNodeMetricHost(alias))
		if key == "" {
			return
		}
		if existing, ok := nodeAliases[key]; ok && existing != name {
			nodeAliases[key] = "" // 短主机名冲突时不做猜测性映射。
			return
		}
		nodeAliases[key] = name
	}
	if nodes, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{}); err == nil {
		for _, n := range nodes.Items {
			nodeSet[n.Name] = struct{}{}
			addNodeAlias(n.Name, n.Name)
			if shortName := strings.SplitN(n.Name, ".", 2)[0]; shortName != n.Name {
				addNodeAlias(shortName, n.Name)
			}
			for _, addr := range n.Status.Addresses {
				if addr.Type == corev1.NodeInternalIP {
					if ip := normalizeInstanceIP(addr.Address); ip != "" {
						ipToNode[ip] = n.Name
					}
				}
			}
		}
	} else {
		addNote("读取节点列表失败")
	}
	for name := range nodeSet {
		runtime.NodeNames = append(runtime.NodeNames, name)
	}
	sort.Strings(runtime.NodeNames)

	var cluster k8smodels.Cluster
	if err := s.db.WithContext(ctx).Select("monitor_datasource_id").First(&cluster, clusterID).Error; err != nil {
		addNote("读取集群配置失败")
		return runtime
	}
	if cluster.MonitorDatasourceID == nil {
		addNote("未关联 monitor 数据源，实际资源使用率未采集")
		return runtime
	}
	dsID := *cluster.MonitorDatasourceID

	ignoredSamples := 0
	ensure := func(metric map[string]string) *model.NodeOSMetric {
		name := resolveNodeMetricName(metric, ipToNode, nodeAliases, nodeSet)
		if name == "" {
			if len(nodeSet) > 0 {
				ignoredSamples++
			}
			return nil
		}
		if len(nodeSet) > 0 {
			if _, ok := nodeSet[name]; !ok {
				ignoredSamples++
				return nil
			}
		}
		if m, ok := runtime.ByNode[name]; ok {
			return m
		}
		m := &model.NodeOSMetric{NodeName: name}
		runtime.ByNode[name] = m
		return m
	}

	failed := make([]string, 0)
	empty := make([]string, 0)
	firstQueryError := ""
	query := func(name, promql string) []promSample {
		samples, err := s.queryPromQL(ctx, dsID, promql)
		if err != nil {
			failed = append(failed, name)
			if firstQueryError == "" {
				firstQueryError = promQueryFailureReason(err)
			}
			return nil
		}
		if len(samples) == 0 {
			empty = append(empty, name)
		}
		return samples
	}

	// node_uname_info 同时携带 nodename 和 instance，可补齐 Node InternalIP
	// 与 exporter 实例 IP 不一致时的映射，供只有 instance 的 CPU/内存样本使用。
	for _, sm := range query("节点标识", promNodeIdentity) {
		name := resolveNodeMetricName(sm.Metric, ipToNode, nodeAliases, nodeSet)
		if _, ok := nodeSet[name]; !ok {
			if len(nodeSet) > 0 {
				ignoredSamples++
			}
			continue
		}
		if ip := normalizeInstanceIP(sm.Metric["instance"]); ip != "" {
			if _, exists := ipToNode[ip]; !exists {
				ipToNode[ip] = name
			}
		}
	}

	for _, sm := range query("磁盘", promNodeDiskUsage) {
		m := ensure(sm.Metric)
		if m == nil {
			continue
		}
		if !m.DiskUsageCollected || sm.Value > m.DiskMaxPercent {
			m.DiskMaxPercent = sm.Value
			m.DiskMaxMount = normalizeMountPath(sm.Metric["mountpoint"])
		}
		m.DiskUsageCollected = true
	}
	for _, sm := range query("负载", promNodeLoad5) {
		if m := ensure(sm.Metric); m != nil {
			m.Load5 = sm.Value
		}
	}
	for _, sm := range query("CPU核数", promNodeCPUCores) {
		if m := ensure(sm.Metric); m != nil {
			m.CPUCores = int(sm.Value)
		}
	}
	for _, sm := range query("CPU使用率", promNodeCPUUsage) {
		if m := ensure(sm.Metric); m != nil {
			m.CPUUsagePercent = sm.Value
			m.CPUUsageCollected = true
		}
	}
	for _, sm := range query("CPU使用核数", promNodeCPUUsedCores) {
		if m := ensure(sm.Metric); m != nil {
			m.CPUUsedCores = sm.Value
			m.CPUUsedCollected = true
		}
	}
	for _, sm := range query("内存使用率", promNodeMemUsage) {
		if m := ensure(sm.Metric); m != nil {
			m.MemUsedPercent = sm.Value
			m.MemoryUsageCollected = true
		}
	}
	for _, sm := range query("内存使用量", promNodeMemUsedBytes) {
		if m := ensure(sm.Metric); m != nil {
			m.MemoryUsed = formatMemory(int64(sm.Value))
		}
	}
	for _, sm := range query("内存总量", promNodeMemTotalBytes) {
		if m := ensure(sm.Metric); m != nil {
			m.MemoryTotal = formatMemory(int64(sm.Value))
		}
	}
	for _, sm := range query("Swap", promNodeSwapTotal) {
		if m := ensure(sm.Metric); m != nil {
			m.SwapTotalMB = sm.Value / 1024 / 1024
		}
	}
	for _, sm := range query("时间偏移", promNodeTimeOff) {
		if m := ensure(sm.Metric); m != nil {
			m.TimeOffsetSec = sm.Value
		}
	}

	if len(nodeSet) > 0 && ignoredSamples > 0 {
		matched := 0
		for name := range runtime.ByNode {
			if _, ok := nodeSet[name]; ok {
				matched++
			}
		}
		if matched == 0 {
			addNote(fmt.Sprintf("数据源指标与当前集群节点全部错配，已忽略%d个外部样本，请核对数据源绑定及 node/instance 标签", ignoredSamples))
		} else {
			addNote(fmt.Sprintf("数据源样本部分错配，已忽略%d个外部样本，本集群已匹配%d个节点", ignoredSamples, matched))
		}
	} else if len(runtime.ByNode) == 0 {
		addNote("数据源中未查询到 node_exporter 指标")
	}
	if len(empty) > 0 {
		addNote("以下指标查询成功但返回空样本: " + strings.Join(empty, "、"))
	}
	if len(failed) > 0 {
		note := "部分指标查询失败: " + strings.Join(failed, "、")
		if firstQueryError != "" {
			note += "；首个错误: " + firstQueryError
		}
		addNote(note)
	}
	return runtime
}

func normalizeMountPath(mount string) string {
	mount = strings.TrimSpace(mount)
	if mount == "" {
		return ""
	}
	if !strings.HasPrefix(mount, "/") {
		mount = "/" + mount
	}
	return path.Clean(mount)
}

// checkNodeOS 节点 OS 层检查：实际 CPU/内存/磁盘、负载、swap、时间偏移。
func (s *InspectionService) checkNodeOS(ctx context.Context, clusterID uint, clientset *kubernetes.Clientset, cfg model.ClusterInspectionConfig, shared ...*nodeRuntimeMetrics) *model.NodeOSResult {
	runtime := (*nodeRuntimeMetrics)(nil)
	if len(shared) > 0 && shared[0] != nil {
		runtime = shared[0]
	} else {
		runtime = s.collectNodeRuntimeMetrics(ctx, clusterID, clientset)
	}
	result := &model.NodeOSResult{Items: []model.CheckItem{}, Nodes: []model.NodeOSMetric{}, Note: runtime.Note}

	names := make([]string, 0, len(runtime.ByNode))
	for name := range runtime.ByNode {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		metric := *runtime.ByNode[name]
		m := &metric
		if m.CPUCores > 0 {
			m.LoadRatio = m.Load5 / float64(m.CPUCores)
		}
		result.Nodes = append(result.Nodes, *m)
		target := []model.CheckTarget{{Kind: "Node", Name: m.NodeName, Node: m.NodeName}}
		missingUsage := make([]string, 0, 3)
		if !m.CPUUsageCollected || !m.CPUUsedCollected {
			missingUsage = append(missingUsage, "CPU实际使用量/使用率")
		}
		if !m.MemoryUsageCollected {
			missingUsage = append(missingUsage, "内存实际使用量/使用率")
		}
		if !m.DiskUsageCollected {
			missingUsage = append(missingUsage, "磁盘实际使用率")
		}
		if len(missingUsage) > 0 {
			result.Items = append(result.Items, model.CheckItem{
				Category: "节点OS", Name: fmt.Sprintf("%s 实测指标缺失", m.NodeName), Status: model.CheckStatusWarning,
				Value: strings.Join(missingUsage, "、"), Expected: "实际使用指标完整",
				Detail:  "节点 Ready 不代表实测指标已采集，请查看节点 OS 采集提示并检查绑定的数据源",
				Targets: target,
			})
		}
		if m.DiskUsageCollected && m.DiskMaxPercent > cfg.DiskUsageWarnPercent {
			result.Items = append(result.Items, model.CheckItem{
				Category: "节点OS", Name: fmt.Sprintf("%s 磁盘使用率", m.NodeName), Status: model.CheckStatusWarning,
				Value: fmt.Sprintf("%.1f%% (%s)", m.DiskMaxPercent, m.DiskMaxMount), Expected: fmt.Sprintf("<%.0f%%", cfg.DiskUsageWarnPercent),
				Suggestion: "清理镜像/日志或扩容磁盘", Targets: []model.CheckTarget{{Kind: "Node", Name: m.NodeName, Node: m.NodeName, Path: m.DiskMaxMount}},
			})
		}
		if m.CPUUsageCollected && m.CPUUsagePercent > cfg.CPUUsageWarnPercent {
			status := model.CheckStatusWarning
			if m.CPUUsagePercent > cfg.CPUUsageErrorPercent {
				status = model.CheckStatusError
			}
			result.Items = append(result.Items, model.CheckItem{
				Category: "节点OS", Name: fmt.Sprintf("%s CPU实际使用率", m.NodeName), Status: status,
				Value: fmt.Sprintf("%.1f%%", m.CPUUsagePercent), Expected: fmt.Sprintf("警告<%.0f%%，异常<%.0f%%", cfg.CPUUsageWarnPercent, cfg.CPUUsageErrorPercent),
				Suggestion: "排查高 CPU 工作负载并评估节点容量", Targets: target,
			})
		}
		if m.MemoryUsageCollected && m.MemUsedPercent > cfg.MemoryUsageWarnPercent {
			status := model.CheckStatusWarning
			if m.MemUsedPercent > cfg.MemoryUsageErrorPercent {
				status = model.CheckStatusError
			}
			result.Items = append(result.Items, model.CheckItem{
				Category: "节点OS", Name: fmt.Sprintf("%s 内存实际使用率", m.NodeName), Status: status,
				Value: fmt.Sprintf("%.1f%%", m.MemUsedPercent), Expected: fmt.Sprintf("警告<%.0f%%，异常<%.0f%%", cfg.MemoryUsageWarnPercent, cfg.MemoryUsageErrorPercent),
				Suggestion: "排查高内存工作负载并评估节点容量", Targets: target,
			})
		}
		if m.CPUCores > 0 && m.LoadRatio > cfg.NodeLoadWarnRatio {
			result.Items = append(result.Items, model.CheckItem{
				Category: "节点OS", Name: fmt.Sprintf("%s 负载", m.NodeName), Status: model.CheckStatusWarning,
				Value: fmt.Sprintf("load5=%.2f, 核数=%d, 比值=%.2f", m.Load5, m.CPUCores, m.LoadRatio), Expected: fmt.Sprintf("<%.1f", cfg.NodeLoadWarnRatio),
				Suggestion: "排查高负载进程，评估节点容量", Targets: target,
			})
		}
		if m.SwapTotalMB > 0 {
			result.Items = append(result.Items, model.CheckItem{
				Category: "节点OS", Name: fmt.Sprintf("%s Swap", m.NodeName), Status: model.CheckStatusWarning,
				Value: fmt.Sprintf("%.0fMB", m.SwapTotalMB), Expected: "0（K8s 要求关闭 swap）",
				Suggestion: "swapoff -a 并移除 fstab 中的 swap 配置", Targets: target,
			})
		}
		if math.Abs(m.TimeOffsetSec) > cfg.NodeTimeOffsetWarnSec {
			result.Items = append(result.Items, model.CheckItem{
				Category: "节点OS", Name: fmt.Sprintf("%s 时间偏移", m.NodeName), Status: model.CheckStatusWarning,
				Value: fmt.Sprintf("%.2fs", m.TimeOffsetSec), Expected: fmt.Sprintf("|offset| < %.0fs", cfg.NodeTimeOffsetWarnSec),
				Suggestion: "检查 chronyd/ntpd 同步状态与时间源", Targets: target,
			})
		}
	}

	for _, nodeName := range runtime.NodeNames {
		if _, ok := runtime.ByNode[nodeName]; !ok {
			result.Nodes = append(result.Nodes, model.NodeOSMetric{NodeName: nodeName, Missing: true})
			result.Items = append(result.Items, model.CheckItem{
				Category: "节点OS", Name: fmt.Sprintf("%s 指标缺失", nodeName), Status: model.CheckStatusWarning,
				Detail: "该节点未在数据源中查询到 node_exporter 指标", Targets: []model.CheckTarget{{Kind: "Node", Name: nodeName, Node: nodeName}},
			})
		}
	}
	if len(result.Items) == 0 {
		result.Items = append(result.Items, model.CheckItem{Category: "节点OS", Name: "节点 OS 层", Status: model.CheckStatusSuccess, Value: fmt.Sprintf("%d个节点指标正常", len(runtime.ByNode))})
	}
	return result
}
