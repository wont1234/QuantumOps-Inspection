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
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
)

const highRestartThreshold = 100 // 与原 hc-baseCheck 一致：容器重启 >100 次视为异常
const terminatingPodWarningThreshold = 10 * time.Minute

// checkKeyNamespaces 关键命名空间组件检查：替代原 harbor/minio/es/prometheus 等重复脚本。
// 检查副本健康、StatefulSet 反亲和、异常 Pod；并只读 velero Backup CRD 评估控制面资源备份状态。
// 不会创建任何 Pod/Job/备份任务。
func (s *InspectionService) checkKeyNamespaces(ctx context.Context, clusterID uint, clientset *kubernetes.Clientset, cfg model.ClusterInspectionConfig) *model.KeyNamespacesResult {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	result := &model.KeyNamespacesResult{
		Items:     []model.CheckItem{},
		Workloads: []model.WorkloadHealth{},
		Backups:   []model.BackupStatus{},
	}

	for _, ns := range cfg.KeyNamespaces {
		if _, err := clientset.CoreV1().Namespaces().Get(ctx, ns, metav1.GetOptions{}); err != nil {
			continue // 命名空间不存在则跳过（各集群组件不同）
		}
		s.collectNamespaceWorkloads(ctx, clientset, ns, result)
	}

	// 生成工作负载检查项
	for _, w := range result.Workloads {
		if w.ReadyReplicas < w.DesiredReplicas {
			result.Items = append(result.Items, model.CheckItem{
				Category:   "关键组件",
				Name:       fmt.Sprintf("%s/%s(%s)", w.Namespace, w.Name, w.Kind),
				Status:     model.CheckStatusError,
				Value:      fmt.Sprintf("%d/%d Ready", w.ReadyReplicas, w.DesiredReplicas),
				Expected:   "全部 Ready",
				Suggestion: "检查该工作负载 Pod 事件与日志",
				Targets:    []model.CheckTarget{{Kind: w.Kind, Namespace: w.Namespace, Name: w.Name}},
			})
		}
		if w.Kind == "StatefulSet" && w.DesiredReplicas > 1 && !w.HasAntiAffinity {
			result.Items = append(result.Items, model.CheckItem{
				Category:   "关键组件",
				Name:       fmt.Sprintf("%s/%s 反亲和", w.Namespace, w.Name),
				Status:     model.CheckStatusWarning,
				Detail:     "多副本 StatefulSet 未配置 podAntiAffinity",
				Suggestion: "建议配置 podAntiAffinity，避免副本落在同一节点形成单点",
				Targets:    []model.CheckTarget{{Kind: w.Kind, Namespace: w.Namespace, Name: w.Name}},
			})
		}
		for _, p := range w.AbnormalPods {
			result.Items = append(result.Items, model.CheckItem{
				Category: "关键组件",
				Name:     fmt.Sprintf("%s/%s", w.Namespace, p.Name),
				Status:   model.CheckStatusWarning,
				Value:    fmt.Sprintf("%s 重启%d次", p.Phase, p.Restarts),
				Detail:   p.Reason,
				Targets:  []model.CheckTarget{{Kind: "Pod", Namespace: w.Namespace, Name: p.Name, Node: p.NodeName, Container: p.ContainerName}},
			})
		}
	}

	if len(result.Workloads) > 0 && len(result.Items) == 0 {
		result.Items = append(result.Items, model.CheckItem{
			Category: "关键组件",
			Name:     "关键命名空间组件",
			Status:   model.CheckStatusSuccess,
			Value:    fmt.Sprintf("%d个工作负载正常", len(result.Workloads)),
		})
	}

	// 控制面资源备份状态（只读 velero Backup CRD）
	s.collectBackupStatus(ctx, clusterID, cfg, result)
	return result
}

func (s *InspectionService) collectNamespaceWorkloads(ctx context.Context, clientset *kubernetes.Clientset, ns string, result *model.KeyNamespacesResult) {
	// StatefulSet
	if stsList, err := clientset.AppsV1().StatefulSets(ns).List(ctx, metav1.ListOptions{}); err == nil {
		for _, sts := range stsList.Items {
			result.Workloads = append(result.Workloads, model.WorkloadHealth{
				Namespace:       ns,
				Kind:            "StatefulSet",
				Name:            sts.Name,
				ReadyReplicas:   sts.Status.ReadyReplicas,
				DesiredReplicas: replicasOf(sts.Spec.Replicas),
				HasAntiAffinity: hasAntiAffinity(sts.Spec.Template.Spec),
			})
		}
	}
	// Deployment
	if depList, err := clientset.AppsV1().Deployments(ns).List(ctx, metav1.ListOptions{}); err == nil {
		for _, dep := range depList.Items {
			result.Workloads = append(result.Workloads, model.WorkloadHealth{
				Namespace:       ns,
				Kind:            "Deployment",
				Name:            dep.Name,
				ReadyReplicas:   dep.Status.ReadyReplicas,
				DesiredReplicas: replicasOf(dep.Spec.Replicas),
			})
		}
	}
	// DaemonSet
	if dsList, err := clientset.AppsV1().DaemonSets(ns).List(ctx, metav1.ListOptions{}); err == nil {
		for _, ds := range dsList.Items {
			result.Workloads = append(result.Workloads, model.WorkloadHealth{
				Namespace:       ns,
				Kind:            "DaemonSet",
				Name:            ds.Name,
				ReadyReplicas:   ds.Status.NumberReady,
				DesiredReplicas: ds.Status.DesiredNumberScheduled,
			})
		}
	}
	// 异常 Pod（非 Running/Succeeded，或重启超阈值）
	if pods, err := clientset.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{}); err == nil {
		for _, pod := range pods.Items {
			brief, abnormal := abnormalPodBrief(pod)
			if !abnormal {
				continue
			}
			result.Workloads = append(result.Workloads, model.WorkloadHealth{
				Namespace:    ns,
				Kind:         "Pod",
				Name:         pod.Name,
				AbnormalPods: []model.PodBrief{brief},
			})
		}
	}
}

// collectBackupStatus 只读 velero Backup CRD，评估控制面资源备份状态。
// 注意：velero 资源备份不等同 etcd snapshot；本项不代表恢复演练验证。
func (s *InspectionService) collectBackupStatus(ctx context.Context, clusterID uint, cfg model.ClusterInspectionConfig, result *model.KeyNamespacesResult) {
	restCfg, err := s.clusterService.GetAdminRESTConfig(clusterID)
	if err != nil {
		return
	}
	dyn, err := dynamic.NewForConfig(restCfg)
	if err != nil {
		return
	}

	gvr := schema.GroupVersionResource{Group: "velero.io", Version: "v1", Resource: "backups"}
	list, err := dyn.Resource(gvr).Namespace("").List(ctx, metav1.ListOptions{})
	if err != nil {
		// 未安装 velero / 无权限：记录提示而非错误
		result.Items = append(result.Items, model.CheckItem{
			Category:   "控制面资源备份",
			Name:       "velero Backup",
			Status:     model.CheckStatusWarning,
			Detail:     "未检测到可用的 velero Backup 资源（可能未安装 velero 或无读取权限）",
			Suggestion: "若集群依赖 velero 做资源级备份，请确认其部署与凭据权限；本项不代表 etcd snapshot 检查",
		})
		return
	}

	var latestCompletion time.Time
	latestPhase := ""
	latestTargets := []model.CheckTarget{}
	for _, item := range list.Items {
		phase, _, _ := unstructured.NestedString(item.Object, "status", "phase")
		completion, _, _ := unstructured.NestedString(item.Object, "status", "completionTimestamp")
		expiration, _, _ := unstructured.NestedString(item.Object, "status", "expiration")

		bs := model.BackupStatus{
			Name:       item.GetName(),
			Namespace:  item.GetNamespace(),
			Phase:      phase,
			Completion: completion,
			Expiration: expiration,
		}
		if ct, err := time.Parse(time.RFC3339, completion); err == nil {
			bs.AgeHours = int(time.Since(ct).Hours())
			if ct.After(latestCompletion) {
				latestCompletion = ct
				latestPhase = phase
				latestTargets = []model.CheckTarget{{Kind: "Backup", Namespace: item.GetNamespace(), Name: item.GetName()}}
			}
		}
		result.Backups = append(result.Backups, bs)
	}

	if len(result.Backups) == 0 {
		result.Items = append(result.Items, model.CheckItem{
			Category:   "控制面资源备份",
			Name:       "velero Backup",
			Status:     model.CheckStatusWarning,
			Detail:     "velero 已安装但不存在任何 Backup 记录",
			Suggestion: "配置定时备份策略（velero schedule），确保控制面资源有备份",
		})
		return
	}

	backupItem := model.CheckItem{
		Category: "控制面资源备份",
		Name:     "最近备份时效",
		Detail:   "velero Kubernetes 资源备份；不代表 etcd snapshot 或恢复演练验证",
	}
	switch {
	case latestCompletion.IsZero():
		backupItem.Status = model.CheckStatusWarning
		backupItem.Detail = "存在 Backup 记录，但无成功完成时间"
	case latestPhase != "Completed":
		backupItem.Status = model.CheckStatusError
		backupItem.Value = latestPhase
		backupItem.Suggestion = "最近一次备份未成功，检查 velero 日志与对象存储连通性"
	case time.Since(latestCompletion) > time.Duration(cfg.BackupMaxAgeHours)*time.Hour:
		backupItem.Status = model.CheckStatusWarning
		backupItem.Value = fmt.Sprintf("最近成功备份于 %s", latestCompletion.Format("2006-01-02 15:04"))
		backupItem.Expected = fmt.Sprintf("<%d小时", cfg.BackupMaxAgeHours)
		backupItem.Suggestion = "备份超期，检查 velero schedule 是否正常触发"
	default:
		backupItem.Status = model.CheckStatusSuccess
		backupItem.Value = fmt.Sprintf("最近成功备份于 %s", latestCompletion.Format("2006-01-02 15:04"))
	}
	backupItem.Targets = latestTargets
	backupItem.TargetTotal = len(latestTargets)
	result.Items = append(result.Items, backupItem)
}

func replicasOf(p *int32) int32 {
	if p == nil {
		return 0
	}
	return *p
}

func hasAntiAffinity(spec corev1.PodSpec) bool {
	if spec.Affinity == nil || spec.Affinity.PodAntiAffinity == nil {
		return false
	}
	return len(spec.Affinity.PodAntiAffinity.RequiredDuringSchedulingIgnoredDuringExecution) > 0 ||
		len(spec.Affinity.PodAntiAffinity.PreferredDuringSchedulingIgnoredDuringExecution) > 0
}

// abnormalPodBrief 容器级状态判断（CrashLoopBackOff/OOMKilled/ImagePull 等），优于原脚本的文本 grep
func abnormalPodBrief(pod corev1.Pod) (model.PodBrief, bool) {
	brief := model.PodBrief{Name: pod.Name, Phase: string(pod.Status.Phase), NodeName: pod.Spec.NodeName}

	abnormalPhase := pod.Status.Phase != corev1.PodRunning && pod.Status.Phase != corev1.PodSucceeded
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.RestartCount > brief.Restarts {
			brief.Restarts = cs.RestartCount
		}
		if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
			brief.Reason = cs.State.Waiting.Reason
			brief.ContainerName = cs.Name
		}
		if cs.State.Terminated != nil && cs.State.Terminated.Reason == "OOMKilled" {
			brief.Reason = "OOMKilled"
			brief.ContainerName = cs.Name
		}
	}
	if pod.DeletionTimestamp != nil && time.Since(pod.DeletionTimestamp.Time) > terminatingPodWarningThreshold {
		brief.Phase = "Terminating"
		brief.Reason = "Terminating 超过 10 分钟"
		return brief, true
	}
	if brief.Restarts > highRestartThreshold {
		return brief, true
	}
	if abnormalPhase || brief.Reason != "" {
		return brief, true
	}
	return brief, false
}
