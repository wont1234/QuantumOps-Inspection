package service

import (
	"context"
	"fmt"
	"strconv"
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
		{Group: "mysql.middleware.harmonycloud.cn", Version: "v1alpha1", Resource: "mysqlclusters"},
	}},
	{Type: "redis", GVRs: []schema.GroupVersionResource{
		{Group: "redis.redis.opstreelabs.in", Version: "v1beta2", Resource: "redisclusters"},
		{Group: "redis.redis.opstreelabs.in", Version: "v1beta2", Resource: "redis"},
		{Group: "databases.spotahome.com", Version: "v1", Resource: "redisfailovers"},
		{Group: "redis.middleware.hc.cn", Version: "v1alpha1", Resource: "redisclusters"},
	}},
	{Type: "postgresql", GVRs: []schema.GroupVersionResource{
		{Group: "postgresql.cnpg.io", Version: "v1", Resource: "clusters"},
		{Group: "acid.zalan.do", Version: "v1", Resource: "postgresqls"},
	}},
	{Type: "elasticsearch", GVRs: []schema.GroupVersionResource{
		{Group: "elasticsearch.k8s.elastic.co", Version: "v1", Resource: "elasticsearches"},
		{Group: "es.middleware.hc.cn", Version: "v1alpha1", Resource: "esclusters"},
	}},
	{Type: "rocketmq", GVRs: []schema.GroupVersionResource{
		{Group: "rocketmq.apache.org", Version: "v1alpha1", Resource: "nameservices"},
		{Group: "rocketmq.apache.org", Version: "v1alpha1", Resource: "brokers"},
		{Group: "rocketmq.middleware.hc.cn", Version: "v1alpha1", Resource: "brokerclusters"},
	}},
	{Type: "zookeeper", GVRs: []schema.GroupVersionResource{
		{Group: "zookeeper.pravega.io", Version: "v1beta1", Resource: "zookeeperclusters"},
	}},
	{Type: "kafka", GVRs: []schema.GroupVersionResource{
		{Group: "kafka.strimzi.io", Version: "v1beta2", Resource: "kafkas"},
		{Group: "kafka.middleware.hc.cn", Version: "v1alpha1", Resource: "kafkaclusters"},
	}},
	{Type: "nacos", GVRs: []schema.GroupVersionResource{
		{Group: "nacos.io", Version: "v1alpha1", Resource: "nacos"},
	}},
	{Type: "rabbitmq", GVRs: []schema.GroupVersionResource{
		{Group: "rabbitmq.com", Version: "v1beta1", Resource: "rabbitmqclusters"},
		{Group: "rabbitmq.middleware.hc.cn", Version: "v1alpha1", Resource: "rabbitmqclusters"},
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
				Targets: []model.CheckTarget{{Kind: inst.Kind, Namespace: inst.Namespace, Name: inst.Name}},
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

	// HarmonyCloud Operator 使用专属字段，且部分状态语义与通用 CRD 不同。
	switch gvr.Group {
	case "mysql.middleware.harmonycloud.cn":
		return evalHarmonyMySQL(inst, status)
	case "redis.middleware.hc.cn":
		return evalHarmonyRedis(inst, status)
	case "es.middleware.hc.cn":
		return evalHarmonyElasticsearch(inst, status)
	case "kafka.middleware.hc.cn":
		return evalHarmonyKafka(inst, status)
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

// evalHarmonyMySQL 检查 MySQL 主备节点、IO/SQL 复制线程和复制延迟。
func evalHarmonyMySQL(inst model.MiddlewareInstance, status map[string]interface{}) model.MiddlewareInstance {
	phase, _ := status["phaseMysql"].(string)
	if phase == "" {
		phase, _ = status["phase"].(string)
	}
	inst.Phase = phase
	applyMiddlewarePhase(&inst, phase)
	conditions := []string{}
	for _, condition := range harmonyConditions(status["conditions"]) {
		conditionType, _ := condition["type"].(string)
		conditionName, _ := condition["name"].(string)
		conditionStatus, ok := middlewareConditionStatus(condition["status"])
		if conditionType != "" && ok {
			conditions = append(conditions, conditionType+"="+conditionStatus)
			if conditionStatus == "False" {
				inst.Status = model.CheckStatusError
				inst.Issues = append(inst.Issues, fmt.Sprintf("节点 %s(%s) 状态异常", conditionName, conditionType))
			}
		}
		slaveStatus, _ := condition["slaveStatus"].(map[string]interface{})
		if slaveStatus == nil {
			continue
		}
		for _, key := range []string{"Slave_IO_Running", "Slave_SQL_Running"} {
			value, _ := slaveStatus[key].(string)
			if value == "" {
				continue
			}
			conditions = append(conditions, key+"="+value)
			switch strings.ToLower(value) {
			case "yes":
			case "connecting":
				inst.Status = worstCheckStatus(inst.Status, model.CheckStatusWarning)
				inst.Issues = append(inst.Issues, conditionName+" "+key+"=Connecting")
			default:
				inst.Status = model.CheckStatusError
				inst.Issues = append(inst.Issues, conditionName+" "+key+"="+value)
			}
		}
		if lag, err := strconv.ParseFloat(fmt.Sprint(slaveStatus["Seconds_Behind_Master"]), 64); err == nil {
			conditions = append(conditions, fmt.Sprintf("延迟=%.0fs", lag))
			if lag > 300 {
				inst.Status = model.CheckStatusError
				inst.Issues = append(inst.Issues, fmt.Sprintf("%s 复制延迟 %.0f 秒", conditionName, lag))
			} else if lag > 60 {
				inst.Status = worstCheckStatus(inst.Status, model.CheckStatusWarning)
				inst.Issues = append(inst.Issues, fmt.Sprintf("%s 复制延迟 %.0f 秒", conditionName, lag))
			}
		}
	}
	inst.Conditions = strings.Join(conditions, ",")
	if inst.Phase == "" {
		inst.Phase = "-"
	}
	return inst
}

// evalHarmonyRedis 以实际主从拓扑为主；拓扑健康时 Operator 同步失败只记 warning。
func evalHarmonyRedis(inst model.MiddlewareInstance, status map[string]interface{}) model.MiddlewareInstance {
	redisPhase, _ := status["redisPhase"].(string)
	sentinelPhase, _ := status["sentinelPhase"].(string)
	phase := redisPhase
	if sentinelPhase != "" {
		phase += "/" + sentinelPhase
	}
	if phase == "" {
		phase, _ = status["phase"].(string)
	}
	inst.Phase = phase

	topologyHealthy := true
	masterSeen := false
	conditions := []string{}
	roles := make(map[string]string)
	for _, key := range []string{"conditions", "sentinelConditions", "proxyConditions"} {
		for _, condition := range harmonyConditions(status[key]) {
			conditionType, _ := condition["type"].(string)
			conditionName, _ := condition["name"].(string)
			conditionStatus, ok := middlewareConditionStatus(condition["status"])
			if key == "conditions" && conditionName != "" {
				roles[conditionName] = strings.ToLower(conditionType)
			}
			if key == "conditions" && strings.EqualFold(conditionType, "master") && conditionStatus == "True" {
				masterSeen = true
			}
			if conditionType != "" && ok {
				conditions = append(conditions, conditionType+"="+conditionStatus)
			}
			if ok && conditionStatus != "True" {
				topologyHealthy = false
				inst.Status = model.CheckStatusError
				inst.Issues = append(inst.Issues, fmt.Sprintf("实例 %s(%s) 状态=%s", conditionName, conditionType, conditionStatus))
			}
		}
	}
	for _, link := range harmonyConditions(status["LinkConditions"]) {
		name, _ := link["name"].(string)
		linkStatus, _ := link["masterLinkStatus"].(string)
		// master 本身没有上游，Operator 上报 nil 是正常语义。
		if roles[name] == "master" && (linkStatus == "" || strings.EqualFold(linkStatus, "nil")) {
			conditions = append(conditions, name+" link=nil(master)")
			continue
		}
		conditions = append(conditions, name+" link="+linkStatus)
		switch {
		case strings.EqualFold(linkStatus, "up"):
		case linkStatus == "":
			topologyHealthy = false
			inst.Status = worstCheckStatus(inst.Status, model.CheckStatusWarning)
			inst.Issues = append(inst.Issues, name+" 缺少 masterLinkStatus")
		default:
			topologyHealthy = false
			inst.Status = model.CheckStatusError
			inst.Issues = append(inst.Issues, name+" masterLinkStatus="+linkStatus)
		}
	}
	topologyHealthy = topologyHealthy && masterSeen
	if !masterSeen {
		inst.Status = model.CheckStatusError
		inst.Issues = append(inst.Issues, "未发现可用 master 节点")
	}

	for _, value := range []string{redisPhase, sentinelPhase} {
		phaseStatus, issue := middlewarePhaseStatus(value)
		if issue == "" {
			continue
		}
		if topologyHealthy && phaseStatus == model.CheckStatusError {
			phaseStatus = model.CheckStatusWarning
			issue += "（拓扑健康，按 Operator 状态失真降级）"
		}
		inst.Status = worstCheckStatus(inst.Status, phaseStatus)
		inst.Issues = append(inst.Issues, issue)
	}
	if reason, _ := status["reason"].(string); reason != "" && topologyHealthy {
		lowerReason := strings.ToLower(reason)
		if strings.Contains(lowerReason, "failed") || strings.Contains(lowerReason, "err") || strings.Contains(lowerReason, "not find master") {
			inst.Status = worstCheckStatus(inst.Status, model.CheckStatusWarning)
			inst.Issues = append(inst.Issues, "Operator 同步失败，但主从拓扑与复制链路健康")
		}
	}
	if desired, ok := harmonyInt(status["desiredReplicas"]); ok {
		if replicas, ok := harmonyInt(status["replicas"]); ok && replicas < desired {
			inst.Status = model.CheckStatusError
			inst.Issues = append(inst.Issues, fmt.Sprintf("副本数 %d/%d", replicas, desired))
		}
	}
	inst.Conditions = strings.Join(conditions, ",")
	if inst.Phase == "" {
		inst.Phase = "-"
	}
	return inst
}

// evalHarmonyElasticsearch 只读取健康色和副本字段，绝不访问 elasticPassword 等敏感字段。
func evalHarmonyElasticsearch(inst model.MiddlewareInstance, status map[string]interface{}) model.MiddlewareInstance {
	clusterStatus, _ := status["clusterStatus"].(string)
	inst.Phase = clusterStatus
	switch strings.ToLower(clusterStatus) {
	case "green":
	case "yellow":
		inst.Status = model.CheckStatusWarning
		inst.Issues = append(inst.Issues, "ES 集群为 yellow，存在副本分片未分配")
	case "red":
		inst.Status = model.CheckStatusError
		inst.Issues = append(inst.Issues, "ES 集群为 red，存在主分片未分配")
	default:
		inst.Status = model.CheckStatusError
		inst.Issues = append(inst.Issues, "ES clusterStatus 缺失或未知")
	}
	ready, hasReady := harmonyInt(status["readyReplicas"])
	target, hasTarget := harmonyInt(status["targetReplicas"])
	if hasReady && hasTarget {
		inst.Conditions = fmt.Sprintf("ready=%d/%d", ready, target)
		if ready < target {
			inst.Status = model.CheckStatusError
			inst.Issues = append(inst.Issues, fmt.Sprintf("就绪副本 %d/%d", ready, target))
		}
	}
	if inst.Phase == "" {
		inst.Phase = "-"
	}
	return inst
}

// evalHarmonyKafka 兼容大写 Conditions，并要求至少一个健康 Leader Broker。
func evalHarmonyKafka(inst model.MiddlewareInstance, status map[string]interface{}) model.MiddlewareInstance {
	phase, _ := status["phase"].(string)
	inst.Phase = phase
	applyMiddlewarePhase(&inst, phase)
	leaderSeen := false
	conditions := []string{}
	for _, condition := range harmonyConditions(status["Conditions"]) {
		conditionType, _ := condition["type"].(string)
		conditionStatus, ok := middlewareConditionStatus(condition["status"])
		lowerType := strings.ToLower(conditionType)
		if lowerType != "leader" && lowerType != "follower" && lowerType != "broker" {
			continue
		}
		conditions = append(conditions, conditionType+"="+conditionStatus)
		if lowerType == "leader" && ok && conditionStatus == "True" {
			leaderSeen = true
		}
		if ok && conditionStatus != "True" {
			inst.Status = model.CheckStatusError
			name, _ := condition["name"].(string)
			inst.Issues = append(inst.Issues, fmt.Sprintf("Broker %s(%s) 状态=%s", name, conditionType, conditionStatus))
		}
	}
	if !leaderSeen {
		inst.Status = model.CheckStatusError
		inst.Issues = append(inst.Issues, "未发现健康 Leader Broker")
	}
	inst.Conditions = strings.Join(conditions, ",")
	if inst.Phase == "" {
		inst.Phase = "-"
	}
	return inst
}

func middlewareConditionStatus(value interface{}) (string, bool) {
	switch v := value.(type) {
	case bool:
		if v {
			return "True", true
		}
		return "False", true
	case string:
		if strings.EqualFold(v, "true") {
			return "True", true
		}
		if strings.EqualFold(v, "false") {
			return "False", true
		}
		if v != "" {
			return v, true
		}
	}
	return "", false
}

func middlewarePhaseStatus(phase string) (string, string) {
	if phase == "" {
		return model.CheckStatusSuccess, ""
	}
	lowerPhase := strings.ToLower(phase)
	if mwHealthyPhases[lowerPhase] {
		return model.CheckStatusSuccess, ""
	}
	if mwDegradedPhases[lowerPhase] {
		return model.CheckStatusWarning, "状态=" + phase
	}
	return model.CheckStatusError, "状态=" + phase + " 异常"
}

func applyMiddlewarePhase(inst *model.MiddlewareInstance, phase string) {
	status, issue := middlewarePhaseStatus(phase)
	inst.Status = worstCheckStatus(inst.Status, status)
	if issue != "" {
		inst.Issues = append(inst.Issues, issue)
	}
}
