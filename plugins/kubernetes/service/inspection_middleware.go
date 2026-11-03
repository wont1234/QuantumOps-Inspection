package service

import (
	"context"
	"fmt"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
)

// middlewareTypeSpec 一类中间件的 Operator CRD 探测定义。
// 预置常见 Operator 的 GVR；集群未安装对应 CRD 时静默跳过，不产生误报。
type middlewareTypeSpec struct {
	Type string
	GVRs []schema.GroupVersionResource
}

var middlewareCatalog = []middlewareTypeSpec{
	{Type: "mysql", GVRs: []schema.GroupVersionResource{
		{Group: "mysql.oracle.com", Version: "v2", Resource: "innodbclusters"},
		{Group: "moco.cybozu.com", Version: "v1beta2", Resource: "mysqlclusters"},
	}},
	{Type: "redis", GVRs: []schema.GroupVersionResource{
		{Group: "redis.redis.opstreelabs.in", Version: "v1beta2", Resource: "redisclusters"},
		{Group: "redis.redis.opstreelabs.in", Version: "v1beta2", Resource: "redis"},
		{Group: "databases.spotahome.com", Version: "v1", Resource: "redisfailovers"},
	}},
	{Type: "postgresql", GVRs: []schema.GroupVersionResource{
		{Group: "postgresql.cnpg.io", Version: "v1", Resource: "clusters"},
		{Group: "acid.zalan.do", Version: "v1", Resource: "postgresqls"},
	}},
	{Type: "elasticsearch", GVRs: []schema.GroupVersionResource{
		{Group: "elasticsearch.k8s.elastic.co", Version: "v1", Resource: "elasticsearches"},
	}},
	{Type: "rocketmq", GVRs: []schema.GroupVersionResource{
		{Group: "rocketmq.apache.org", Version: "v1alpha1", Resource: "nameservices"},
		{Group: "rocketmq.apache.org", Version: "v1alpha1", Resource: "brokers"},
	}},
	{Type: "zookeeper", GVRs: []schema.GroupVersionResource{
		{Group: "zookeeper.pravega.io", Version: "v1beta1", Resource: "zookeeperclusters"},
	}},
	{Type: "kafka", GVRs: []schema.GroupVersionResource{
		{Group: "kafka.strimzi.io", Version: "v1beta2", Resource: "kafkas"},
	}},
	{Type: "nacos", GVRs: []schema.GroupVersionResource{
		{Group: "nacos.io", Version: "v1alpha1", Resource: "nacos"},
	}},
	{Type: "rabbitmq", GVRs: []schema.GroupVersionResource{
		{Group: "rabbitmq.com", Version: "v1beta1", Resource: "rabbitmqclusters"},
	}},
	{Type: "mongodb", GVRs: []schema.GroupVersionResource{
		{Group: "mongodbcommunity.mongodb.com", Version: "v1", Resource: "mongodbcommunity"},
		{Group: "mongodb.com", Version: "v1", Resource: "mongodb"},
	}},
}

// 健康 phase 取值（小写匹配）
var mwHealthyPhases = map[string]bool{
	"running": true, "ready": true, "healthy": true, "green": true,
	"available": true, "online": true, "succeeded": true, "complete": true,
	"completed": true, "reconciliationcomplete": true, "created": true,
}

// 降级/进行中 phase 取值（warning 而非 error）
var mwDegradedPhases = map[string]bool{
	"yellow": true, "pending": true, "creating": true, "updating": true,
	"reconciling": true, "degraded": true, "initializing": true, "scaling": true,
}

// checkMiddleware 中间件专项巡检：只读 List Operator CR，解析 status.conditions/phase/health。
// 不创建任何资源、不触发 reconcile 之外的写操作；单 CRD 探测失败不影响其他类型。
func (s *InspectionService) checkMiddleware(ctx context.Context, clusterID uint, cfg model.ClusterInspectionConfig) *model.MiddlewareResult {
	result := &model.MiddlewareResult{Instances: []model.MiddlewareInstance{}, Items: []model.CheckItem{}}

	restCfg, err := s.clusterService.GetAdminRESTConfig(clusterID)
	if err != nil {
		result.Items = append(result.Items, model.CheckItem{
			Name: "中间件巡检", Category: "middleware", Status: model.CheckStatusWarning,
			Detail: fmt.Sprintf("获取集群管理配置失败，跳过中间件巡检: %v", err),
		})
		return result
	}
	dyn, err := dynamic.NewForConfig(restCfg)
	if err != nil {
		result.Items = append(result.Items, model.CheckItem{
			Name: "中间件巡检", Category: "middleware", Status: model.CheckStatusWarning,
			Detail: fmt.Sprintf("构建动态客户端失败，跳过中间件巡检: %v", err),
		})
		return result
	}

	typeFilter := map[string]bool{}
	for _, t := range cfg.MiddlewareTypes {
		typeFilter[strings.ToLower(strings.TrimSpace(t))] = true
	}

	for _, spec := range middlewareCatalog {
		if len(typeFilter) > 0 && !typeFilter[spec.Type] {
			continue
		}
		for _, gvr := range spec.GVRs {
			s.inspectMiddlewareGVR(ctx, dyn, spec.Type, gvr, cfg, result)
		}
	}

	// 黄金指标巡检（PromQL，依赖集群关联的 monitor 数据源，未配置自动跳过）
	s.checkMiddlewareMetrics(ctx, clusterID, cfg, result)
	return result
}

func (s *InspectionService) inspectMiddlewareGVR(ctx context.Context, dyn dynamic.Interface, mwType string, gvr schema.GroupVersionResource, cfg model.ClusterInspectionConfig, result *model.MiddlewareResult) {
	namespaces := cfg.MiddlewareNamespaces
	if len(namespaces) == 0 {
		namespaces = []string{metav1.NamespaceAll}
	}
	for _, ns := range namespaces {
		list, err := dyn.Resource(gvr).Namespace(ns).List(ctx, metav1.ListOptions{})
		if err != nil {
			// CRD 未安装/无该资源：正常跳过；RBAC 等其他错误提示但不中断
			if apierrors.IsNotFound(err) || meta.IsNoMatchError(err) || apierrors.IsMethodNotSupported(err) {
				return
			}
			result.Items = append(result.Items, model.CheckItem{
				Name: fmt.Sprintf("%s CRD 探测", mwType), Category: "middleware",
				Status: model.CheckStatusWarning,
				Detail: fmt.Sprintf("%s list 失败: %v", gvr.Resource, err),
			})
			return
		}
		for _, item := range list.Items {
			inst := evalMiddlewareInstance(mwType, gvr, item.Object)
			result.Instances = append(result.Instances, inst)
			ci := model.CheckItem{
				Name:     fmt.Sprintf("%s/%s/%s", inst.Type, inst.Namespace, inst.Name),
				Category: "middleware",
				Status:   inst.Status,
				Value:    inst.Phase, Detail: fmt.Sprintf("kind=%s %s", inst.Kind, inst.Conditions),
			}
			if len(inst.Issues) > 0 {
				ci.Detail = strings.Join(inst.Issues, "; ")
			}
			result.Items = append(result.Items, ci)
		}
	}
}

// evalMiddlewareInstance 解析单个 CR 的 status，判定健康度
func evalMiddlewareInstance(mwType string, gvr schema.GroupVersionResource, obj map[string]interface{}) model.MiddlewareInstance {
	inst := model.MiddlewareInstance{Type: mwType, Status: model.CheckStatusSuccess}
	metaObj, _ := obj["metadata"].(map[string]interface{})
	if metaObj != nil {
		inst.Name, _ = metaObj["name"].(string)
		inst.Namespace, _ = metaObj["namespace"].(string)
	}
	inst.Kind = gvr.Resource

	status, _ := obj["status"].(map[string]interface{})
	if status == nil {
		inst.Status = model.CheckStatusWarning
		inst.Phase = "-"
		inst.Issues = append(inst.Issues, "CR 无 status 信息（可能新建未调和或 Operator 未运行）")
		return inst
	}

	// 1) phase/health/state 单值状态
	for _, key := range []string{"phase", "health", "state"} {
		if v, ok := status[key].(string); ok && v != "" {
			inst.Phase = v
			lv := strings.ToLower(v)
			switch {
			case mwHealthyPhases[lv]:
			case mwDegradedPhases[lv]:
				inst.Status = model.CheckStatusWarning
				inst.Issues = append(inst.Issues, fmt.Sprintf("状态 %s=%s（降级/进行中）", key, v))
			default:
				inst.Status = model.CheckStatusError
				inst.Issues = append(inst.Issues, fmt.Sprintf("状态 %s=%s 异常", key, v))
			}
			break
		}
	}

	// 2) conditions：Ready/Healthy/Available=False 视为异常，其余 False 记 warning
	condParts := []string{}
	hasLeaderTopo := false
	if conds, ok := status["conditions"].([]interface{}); ok {
		for _, c := range conds {
			cm, _ := c.(map[string]interface{})
			if cm == nil {
				continue
			}
			ct, _ := cm["type"].(string)
			cs, _ := cm["status"].(string)
			reason, _ := cm["reason"].(string)
			if ct == "" {
				continue
			}
			if ct == "leader" && strings.EqualFold(cs, "true") {
				hasLeaderTopo = true
			}
			if ct == "Ready" || ct == "Healthy" || ct == "Available" {
				condParts = append(condParts, fmt.Sprintf("%s=%s", ct, cs))
				if cs == "False" {
					inst.Status = model.CheckStatusError
					inst.Issues = append(inst.Issues, fmt.Sprintf("condition %s=False reason=%s", ct, reason))
				}
			} else if cs == "True" && (ct == "Degraded" || ct == "Error" || ct == "Failed") {
				inst.Status = model.CheckStatusError
				inst.Issues = append(inst.Issues, fmt.Sprintf("condition %s=True reason=%s", ct, reason))
			}
		}
	}
	inst.Conditions = strings.Join(condParts, ",")

	// Nacos 特判：Operator 调 Nacos API 鉴权失败(token 过期等)会使 CR phase 停留 Failed，
	// 但服务实际正常。存在有效 leader 拓扑时降级 warning 并注明，避免单信源误报。
	if mwType == "nacos" && hasLeaderTopo && inst.Status == model.CheckStatusError {
		inst.Status = model.CheckStatusWarning
		inst.Issues = append(inst.Issues, "CR 状态异常但 leader/follower 拓扑完整，疑似 Operator 状态上报失真（常见为 Operator 访问 Nacos API 鉴权失败/token 过期），以服务实际指标为准")
	}

	if inst.Phase == "" {
		inst.Phase = "-"
	}
	return inst
}
