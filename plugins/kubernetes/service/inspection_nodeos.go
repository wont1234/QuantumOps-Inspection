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
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes"

	k8smodels "github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
)

// 节点 OS 层 PromQL（node_exporter 指标）
const (
	promNodeDiskUsage = `100 * (1 - node_filesystem_avail_bytes{fstype!~"tmpfs|overlay|nsfs|squashfs|proc|sysfs|devtmpfs",mountpoint!~"/run.*|/boot.*"} / node_filesystem_size_bytes{fstype!~"tmpfs|overlay|nsfs|squashfs|proc|sysfs|devtmpfs",mountpoint!~"/run.*|/boot.*"})`
	promNodeLoad5     = `node_load5`
	promNodeCPUCores  = `count by (instance) (node_cpu_seconds_total{mode="idle"})`
	promNodeMemUsage  = `100 * (1 - node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes)`
	promNodeSwapTotal = `node_memory_SwapTotal_bytes`
	promNodeTimeOff   = `node_timex_offset_seconds`
)

// checkNodeOS 节点 OS 层检查：磁盘/负载/内存/swap/时间偏移。
// 数据来自集群关联的 monitor Prometheus 数据源（k8s_clusters.monitor_datasource_id），全程零 SSH。
// 单条 PromQL 失败仅降级对应维度，不阻塞整体巡检。
func (s *InspectionService) checkNodeOS(ctx context.Context, clusterID uint, clientset *kubernetes.Clientset, cfg model.ClusterInspectionConfig) *model.NodeOSResult {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	result := &model.NodeOSResult{
		Items: []model.CheckItem{},
		Nodes: []model.NodeOSMetric{},
	}

	var cluster k8smodels.Cluster
	if err := s.db.WithContext(ctx).Select("monitor_datasource_id").First(&cluster, clusterID).Error; err != nil {
		result.Note = "读取集群配置失败: " + err.Error()
		return result
	}
	if cluster.MonitorDatasourceID == nil {
		result.Note = "未关联 monitor 数据源。请管理员在「巡检配置」中选择 Prometheus 数据源后，即可启用磁盘/负载/内存/swap/时间偏移检查。"
		return result
	}
	dsID := *cluster.MonitorDatasourceID

	// 节点 InternalIP -> 节点名映射（instance 标签通常为 IP:9100）
	ipToNode := map[string]string{}
	if nodes, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{}); err == nil {
		for _, n := range nodes.Items {
			for _, addr := range n.Status.Addresses {
				if addr.Type == corev1.NodeInternalIP {
					ipToNode[addr.Address] = n.Name
				}
			}
		}
	}

	metrics := map[string]*model.NodeOSMetric{}
	ensure := func(instance string) *model.NodeOSMetric {
		ip := strings.Split(instance, ":")[0]
		name := ipToNode[ip]
		if name == "" {
			name = ip
		}
		if m, ok := metrics[name]; ok {
			return m
		}
		m := &model.NodeOSMetric{NodeName: name}
		metrics[name] = m
		return m
	}

	// 磁盘：每节点取最大使用率挂载点
	if samples, err := s.queryPromQL(ctx, dsID, promNodeDiskUsage); err == nil {
		for _, sm := range samples {
			m := ensure(sm.Metric["instance"])
			if sm.Value > m.DiskMaxPercent {
				m.DiskMaxPercent = sm.Value
				m.DiskMaxMount = sm.Metric["mountpoint"]
			}
		}
	}
	// Load5
	if samples, err := s.queryPromQL(ctx, dsID, promNodeLoad5); err == nil {
		for _, sm := range samples {
			ensure(sm.Metric["instance"]).Load5 = sm.Value
		}
	}
	// CPU 核数
	if samples, err := s.queryPromQL(ctx, dsID, promNodeCPUCores); err == nil {
		for _, sm := range samples {
			ensure(sm.Metric["instance"]).CPUCores = int(sm.Value)
		}
	}
	// 内存
	if samples, err := s.queryPromQL(ctx, dsID, promNodeMemUsage); err == nil {
		for _, sm := range samples {
			ensure(sm.Metric["instance"]).MemUsedPercent = sm.Value
		}
	}
	// Swap
	if samples, err := s.queryPromQL(ctx, dsID, promNodeSwapTotal); err == nil {
		for _, sm := range samples {
			ensure(sm.Metric["instance"]).SwapTotalMB = sm.Value / 1024 / 1024
		}
	}
	// 时间偏移
	if samples, err := s.queryPromQL(ctx, dsID, promNodeTimeOff); err == nil {
		for _, sm := range samples {
			ensure(sm.Metric["instance"]).TimeOffsetSec = sm.Value
		}
	}

	if len(metrics) == 0 {
		result.Note = "数据源中未查询到 node_exporter 指标，请确认该 Prometheus 已采集目标集群节点指标。"
		return result
	}

	for _, m := range metrics {
		if m.CPUCores > 0 {
			m.LoadRatio = m.Load5 / float64(m.CPUCores)
		}
		result.Nodes = append(result.Nodes, *m)

		if m.DiskMaxPercent > cfg.DiskUsageWarnPercent {
			result.Items = append(result.Items, model.CheckItem{
				Category:   "节点OS",
				Name:       fmt.Sprintf("%s 磁盘使用率", m.NodeName),
				Status:     model.CheckStatusWarning,
				Value:      fmt.Sprintf("%.1f%% (%s)", m.DiskMaxPercent, m.DiskMaxMount),
				Expected:   fmt.Sprintf("<%.0f%%", cfg.DiskUsageWarnPercent),
				Suggestion: "清理镜像/日志或扩容磁盘",
			})
		}
		if m.LoadRatio > cfg.NodeLoadWarnRatio {
			result.Items = append(result.Items, model.CheckItem{
				Category:   "节点OS",
				Name:       fmt.Sprintf("%s 负载", m.NodeName),
				Status:     model.CheckStatusWarning,
				Value:      fmt.Sprintf("load5=%.2f, 核数=%d, 比值=%.2f", m.Load5, m.CPUCores, m.LoadRatio),
				Expected:   fmt.Sprintf("<%.1f", cfg.NodeLoadWarnRatio),
				Suggestion: "排查高负载进程，评估节点容量",
			})
		}
		if m.SwapTotalMB > 0 {
			result.Items = append(result.Items, model.CheckItem{
				Category:   "节点OS",
				Name:       fmt.Sprintf("%s Swap", m.NodeName),
				Status:     model.CheckStatusWarning,
				Value:      fmt.Sprintf("%.0fMB", m.SwapTotalMB),
				Expected:   "0（K8s 要求关闭 swap）",
				Suggestion: "swapoff -a 并移除 fstab 中的 swap 配置",
			})
		}
		if math.Abs(m.TimeOffsetSec) > cfg.NodeTimeOffsetWarnSec {
			result.Items = append(result.Items, model.CheckItem{
				Category:   "节点OS",
				Name:       fmt.Sprintf("%s 时间偏移", m.NodeName),
				Status:     model.CheckStatusWarning,
				Value:      fmt.Sprintf("%.2fs", m.TimeOffsetSec),
				Expected:   fmt.Sprintf("|offset| < %.0fs", cfg.NodeTimeOffsetWarnSec),
				Suggestion: "检查 chronyd/ntpd 同步状态与时间源",
			})
		}
	}

	// 有 k8s 节点但无指标：提示采集缺失
	for nodeName := range uniqueNodeNames(ipToNode) {
		if _, ok := metrics[nodeName]; !ok {
			result.Nodes = append(result.Nodes, model.NodeOSMetric{NodeName: nodeName, Missing: true})
			result.Items = append(result.Items, model.CheckItem{
				Category: "节点OS",
				Name:     fmt.Sprintf("%s 指标缺失", nodeName),
				Status:   model.CheckStatusWarning,
				Detail:   "该节点未在数据源中查询到 node_exporter 指标",
			})
		}
	}

	if len(result.Items) == 0 {
		result.Items = append(result.Items, model.CheckItem{
			Category: "节点OS",
			Name:     "节点 OS 层",
			Status:   model.CheckStatusSuccess,
			Value:    fmt.Sprintf("%d个节点指标正常", len(metrics)),
		})
	}
	return result
}

func uniqueNodeNames(ipToNode map[string]string) map[string]struct{} {
	set := map[string]struct{}{}
	for _, name := range ipToNode {
		set[name] = struct{}{}
	}
	return set
}