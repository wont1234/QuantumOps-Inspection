package service

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
)

type harmonyResourceSpec struct {
	Group      string
	Resource   string
	Kind       string
	Namespaced bool
}

var (
	harmonyCloudComponents = harmonyResourceSpec{Group: "unified-platform.harmonycloud.cn", Resource: "cloudcomponents", Kind: "CloudComponent", Namespaced: true}
	harmonyCloudServices   = harmonyResourceSpec{Group: "unified-platform.harmonycloud.cn", Resource: "cloudservices", Kind: "CloudService"}
	harmonyStellaris       = harmonyResourceSpec{Group: "stellaris.harmonycloud.cn", Resource: "clusters", Kind: "StellarisCluster"}
	harmonyClusterAddons   = harmonyResourceSpec{Group: "stellaris.harmonycloud.cn", Resource: "clusteraddons", Kind: "ClusterAddon", Namespaced: true}
	harmonyNodePools       = harmonyResourceSpec{Group: "harmonycloud.cn", Resource: "nodepools", Kind: "NodePool"}
	harmonyCertificates    = harmonyResourceSpec{Group: "cert-manager.io", Resource: "certificates", Kind: "Certificate", Namespaced: true}
	harmonyAPIServices     = harmonyResourceSpec{Group: "apiregistration.k8s.io", Resource: "apiservices", Kind: "APIService"}
)

type harmonyDimension struct {
	name     string
	total    int
	abnormal int
	status   string
	issues   []string
	targets  []model.CheckTarget
}

func newHarmonyDimension(name string) *harmonyDimension {
	return &harmonyDimension{name: name, status: model.CheckStatusSuccess}
}

func (d *harmonyDimension) add(resource model.HarmonyCloudResource) {
	d.total++
	d.status = worstCheckStatus(d.status, resource.Status)
	if resource.Status == model.CheckStatusSuccess {
		return
	}
	d.abnormal++
	target := model.CheckTarget{Kind: resource.Kind, Namespace: resource.Namespace, Name: resource.Name}
	if resource.Kind == "NodeVersion" {
		target.Kind = "Node"
		target.Node = resource.Name
	}
	d.targets = append(d.targets, target)
	if len(d.issues) < 8 {
		identity := resource.Name
		if resource.Namespace != "" {
			identity = resource.Namespace + "/" + identity
		}
		detail := resource.Detail
		if detail == "" {
			detail = resource.Phase
		}
		d.issues = append(d.issues, identity+": "+detail)
	}
}

func (d *harmonyDimension) queryError(err error) {
	d.status = worstCheckStatus(d.status, model.CheckStatusWarning)
	if len(d.issues) < 8 {
		d.issues = append(d.issues, fmt.Sprintf("资源查询失败: %v", err))
	}
}

func (d *harmonyDimension) item() model.CheckItem {
	detail := "未发现异常"
	if len(d.issues) > 0 {
		detail = strings.Join(d.issues, "；")
		if d.abnormal > len(d.issues) {
			detail += fmt.Sprintf("；其余 %d 个异常见资源明细", d.abnormal-len(d.issues))
		}
	}
	return model.CheckItem{
		Category:   "管控平台",
		Name:       d.name,
		Status:     d.status,
		Value:      fmt.Sprintf("共%d个，异常%d个", d.total, d.abnormal),
		Expected:   "全部健康",
		Detail:     detail,
		Suggestion: "请按资源明细检查对应控制器、工作负载、Endpoint 或证书",
		Targets:    d.targets, TargetTotal: len(d.targets),
	}
}

// checkHarmonyCloud 通过只读 dynamic/discovery API 检查 HarmonyCloud 管控资源。
func (s *InspectionService) checkHarmonyCloud(ctx context.Context, clusterID uint, clientset *kubernetes.Clientset, cfg model.ClusterInspectionConfig) *model.HarmonyCloudResult {
	result := &model.HarmonyCloudResult{Items: []model.CheckItem{}, Resources: []model.HarmonyCloudResource{}}
	restCfg, err := s.clusterService.GetAdminRESTConfig(clusterID)
	if err != nil {
		result.Items = append(result.Items, harmonyQueryWarning("获取集群管理配置失败", err))
		return result
	}
	dyn, err := dynamic.NewForConfig(restCfg)
	if err != nil {
		result.Items = append(result.Items, harmonyQueryWarning("构建动态客户端失败", err))
		return result
	}

	_, resourceLists, discoveryErr := clientset.Discovery().ServerGroupsAndResources()
	gvrs := servedHarmonyGVRs(resourceLists)
	if len(gvrs) == 0 {
		if discoveryErr != nil {
			result.Items = append(result.Items, harmonyQueryWarning("HarmonyCloud 资源发现失败", discoveryErr))
		}
		return result
	}

	now := time.Now()
	cloudDimension := newHarmonyDimension("统一平台组件")
	cloudFound := false
	for _, spec := range []harmonyResourceSpec{harmonyCloudComponents, harmonyCloudServices} {
		items, found, err := listHarmonyResource(ctx, dyn, gvrs, spec)
		if !found {
			continue
		}
		cloudFound = true
		if err != nil {
			cloudDimension.queryError(err)
			continue
		}
		for i := range items {
			obj := &items[i]
			if skipHarmonyResource(spec.Kind, obj.GetNamespace(), obj.GetName()) {
				continue
			}
			resource := evalHarmonyCloudResource(spec.Kind, obj.GetNamespace(), obj.GetName(), harmonyStatus(obj.Object))
			if spec.Kind == "CloudService" {
				resource = mergeCloudServiceComponents(resource, harmonyStatus(obj.Object))
			}
			appendHarmonyResource(result, cloudDimension, resource)
		}
	}
	if cloudFound {
		result.Items = append(result.Items, cloudDimension.item())
	}

	s.inspectHarmonyDimension(ctx, dyn, gvrs, harmonyStellaris, "Stellaris 集群", result, now, evalStellarisCluster)
	s.inspectHarmonyDimension(ctx, dyn, gvrs, harmonyClusterAddons, "Stellaris 插件", result, now, evalStellarisAddon)
	s.inspectHarmonyDimension(ctx, dyn, gvrs, harmonyNodePools, "NodePool 调度", result, now, evalNodePool)
	s.inspectHarmonyDimension(ctx, dyn, gvrs, harmonyCertificates, "cert-manager 证书", result, now, func(obj unstructured.Unstructured, now time.Time) model.HarmonyCloudResource {
		return evalHarmonyCertificate(obj, now, cfg)
	})
	s.inspectHarmonyDimension(ctx, dyn, gvrs, harmonyAPIServices, "APIService 可用性", result, now, evalAPIService)
	s.checkHarmonyVersionSkew(ctx, clientset, result)
	return result
}

func harmonyQueryWarning(detail string, err error) model.CheckItem {
	return model.CheckItem{Category: "管控平台", Name: "HarmonyCloud 资源巡检", Status: model.CheckStatusWarning, Detail: fmt.Sprintf("%s: %v", detail, err), Suggestion: "检查集群凭证权限及 API Server 可用性"}
}

func servedHarmonyGVRs(resourceLists []*metav1.APIResourceList) map[string]schema.GroupVersionResource {
	result := make(map[string]schema.GroupVersionResource)
	for _, list := range resourceLists {
		if list == nil {
			continue
		}
		gv, err := schema.ParseGroupVersion(list.GroupVersion)
		if err != nil {
			continue
		}
		for _, resource := range list.APIResources {
			if strings.Contains(resource.Name, "/") {
				continue
			}
			key := gv.Group + "/" + resource.Name
			if _, exists := result[key]; !exists {
				result[key] = schema.GroupVersionResource{Group: gv.Group, Version: gv.Version, Resource: resource.Name}
			}
		}
	}
	return result
}

func listHarmonyResource(ctx context.Context, dyn dynamic.Interface, gvrs map[string]schema.GroupVersionResource, spec harmonyResourceSpec) ([]unstructured.Unstructured, bool, error) {
	gvr, ok := gvrs[spec.Group+"/"+spec.Resource]
	if !ok {
		return nil, false, nil
	}
	var list *unstructured.UnstructuredList
	var err error
	if spec.Namespaced {
		list, err = dyn.Resource(gvr).Namespace(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	} else {
		list, err = dyn.Resource(gvr).List(ctx, metav1.ListOptions{})
	}
	if apierrors.IsNotFound(err) || meta.IsNoMatchError(err) || apierrors.IsMethodNotSupported(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	return list.Items, true, nil
}

func (s *InspectionService) inspectHarmonyDimension(
	ctx context.Context,
	dyn dynamic.Interface,
	gvrs map[string]schema.GroupVersionResource,
	spec harmonyResourceSpec,
	dimensionName string,
	result *model.HarmonyCloudResult,
	now time.Time,
	eval func(unstructured.Unstructured, time.Time) model.HarmonyCloudResource,
) {
	items, found, err := listHarmonyResource(ctx, dyn, gvrs, spec)
	if !found {
		return
	}
	dimension := newHarmonyDimension(dimensionName)
	if err != nil {
		dimension.queryError(err)
		result.Items = append(result.Items, dimension.item())
		return
	}
	for i := range items {
		obj := items[i]
		if skipHarmonyResource(spec.Kind, obj.GetNamespace(), obj.GetName()) {
			continue
		}
		appendHarmonyResource(result, dimension, eval(obj, now))
	}
	result.Items = append(result.Items, dimension.item())
}

func appendHarmonyResource(result *model.HarmonyCloudResult, dimension *harmonyDimension, resource model.HarmonyCloudResource) {
	result.Resources = append(result.Resources, resource)
	dimension.add(resource)
}

func skipHarmonyResource(kind, namespace, name string) bool {
	if namespace == "mystra-system" {
		return true
	}
	if kind == "CloudComponent" && strings.HasSuffix(name, "-acl") {
		return true
	}
	return kind == "ClusterAddon" && name == "acl"
}

func harmonyStatus(obj map[string]interface{}) map[string]interface{} {
	status, _ := obj["status"].(map[string]interface{})
	return status
}

func evalHarmonyCloudResource(kind, namespace, name string, status map[string]interface{}) model.HarmonyCloudResource {
	resource := model.HarmonyCloudResource{Kind: kind, Namespace: namespace, Name: name, Status: model.CheckStatusSuccess}
	phase, _ := status["phase"].(string)
	resource.Phase = phase
	issues := []string{}
	if phase != "" {
		switch strings.ToLower(phase) {
		case "running", "ready", "available", "healthy", "completed":
		case "pending", "creating", "updating", "reconciling", "degraded":
			resource.Status = worstCheckStatus(resource.Status, model.CheckStatusWarning)
			issues = append(issues, "phase="+phase)
		default:
			resource.Status = model.CheckStatusError
			issues = append(issues, "phase="+phase)
		}
	}
	pods, hasPods := harmonyInt(status["pods"])
	readyPods, hasReadyPods := harmonyInt(status["readyPods"])
	if hasPods && hasReadyPods {
		resource.Ready = fmt.Sprintf("%d/%d", readyPods, pods)
		if readyPods < pods {
			resource.Status = model.CheckStatusError
			issues = append(issues, fmt.Sprintf("副本就绪 %d/%d", readyPods, pods))
		}
	}
	for _, condition := range harmonyConditions(status["conditions"]) {
		conditionType, _ := condition["type"].(string)
		conditionStatus, _ := condition["status"].(string)
		if conditionType != "ResourceFound" && conditionType != "ResourceRunning" {
			continue
		}
		if strings.EqualFold(conditionStatus, "false") {
			resource.Status = model.CheckStatusError
			issues = append(issues, conditionType+"=False")
		} else if strings.EqualFold(conditionStatus, "unknown") {
			resource.Status = worstCheckStatus(resource.Status, model.CheckStatusWarning)
			issues = append(issues, conditionType+"=Unknown")
		}
	}
	resource.Detail = strings.Join(issues, "；")
	return resource
}

func mergeCloudServiceComponents(resource model.HarmonyCloudResource, status map[string]interface{}) model.HarmonyCloudResource {
	components, _ := status["componentConditions"].(map[string]interface{})
	names := make([]string, 0, len(components))
	for name := range components {
		names = append(names, name)
	}
	sort.Strings(names)
	details := []string{}
	if resource.Detail != "" {
		details = append(details, resource.Detail)
	}
	for _, name := range names {
		component, _ := components[name].(map[string]interface{})
		componentName, _ := component["component"].(string)
		if name == "acl" || componentName == "acl" {
			continue
		}
		componentResource := evalHarmonyCloudResource("CloudServiceComponent", resource.Namespace, name, component)
		if componentResource.Status != model.CheckStatusSuccess {
			resource.Status = worstCheckStatus(resource.Status, componentResource.Status)
			details = append(details, "分量 "+name+": "+componentResource.Detail)
		}
	}
	resource.Detail = strings.Join(details, "；")
	return resource
}

func evalStellarisCluster(obj unstructured.Unstructured, now time.Time) model.HarmonyCloudResource {
	status := harmonyStatus(obj.Object)
	phase, _ := status["status"].(string)
	resource := model.HarmonyCloudResource{Kind: "StellarisCluster", Name: obj.GetName(), Phase: phase, Status: model.CheckStatusSuccess}
	issues := []string{}
	if !strings.EqualFold(phase, "online") {
		resource.Status = model.CheckStatusError
		issues = append(issues, "集群状态="+phase)
	}
	if healthy, ok := status["healthy"].(bool); ok && !healthy {
		resource.Status = model.CheckStatusError
		issues = append(issues, "healthy=False")
	}
	for _, condition := range harmonyConditions(status["conditions"]) {
		conditionType, _ := condition["type"].(string)
		conditionStatus, _ := condition["status"].(string)
		if strings.Contains(strings.ToLower(conditionType), "unhealthy") && strings.EqualFold(conditionStatus, "true") {
			resource.Status = model.CheckStatusError
			issues = append(issues, conditionType+"=True")
		}
	}
	heartbeat, _ := status["lastReceiveHeartBeatTimestamp"].(string)
	resource.Ready = heartbeat
	issues = append(issues, harmonyFreshnessIssue("heartbeat", heartbeat, now, &resource.Status)...)
	resource.Detail = strings.Join(issues, "；")
	return resource
}

func evalStellarisAddon(obj unstructured.Unstructured, now time.Time) model.HarmonyCloudResource {
	status := harmonyStatus(obj.Object)
	phase, _ := status["status"].(string)
	resource := model.HarmonyCloudResource{Kind: "ClusterAddon", Namespace: obj.GetNamespace(), Name: obj.GetName(), Phase: phase, Status: model.CheckStatusSuccess}
	issues := []string{}
	if phase != "" && !strings.EqualFold(phase, "synced") {
		resource.Status = model.CheckStatusWarning
		issues = append(issues, "同步状态="+phase)
	}
	healthCheck, _ := status["healthCheck"].(map[string]interface{})
	if healthCheck == nil {
		resource.Status = model.CheckStatusWarning
		issues = append(issues, "缺少 healthCheck")
		resource.Detail = strings.Join(issues, "；")
		return resource
	}
	for _, condition := range harmonyConditions(healthCheck["conditions"]) {
		conditionType, _ := condition["type"].(string)
		conditionStatus, _ := condition["status"].(string)
		if strings.Contains(strings.ToLower(conditionType), "unhealthy") && strings.EqualFold(conditionStatus, "true") {
			resource.Status = model.CheckStatusError
			issues = append(issues, conditionType+"=True")
		}
	}
	endpoints, _ := healthCheck["endpoints"].([]interface{})
	ready := 0
	for _, endpoint := range endpoints {
		endpointMap, _ := endpoint.(map[string]interface{})
		endpointStatus, _ := endpointMap["status"].(string)
		if strings.EqualFold(endpointStatus, "ready") {
			ready++
			continue
		}
		resource.Status = model.CheckStatusError
		endpointName, _ := endpointMap["name"].(string)
		issues = append(issues, "Endpoint "+endpointName+" 未就绪")
	}
	resource.Ready = fmt.Sprintf("%d/%d", ready, len(endpoints))
	checkTime, _ := healthCheck["checkTime"].(string)
	issues = append(issues, harmonyFreshnessIssue("checkTime", checkTime, now, &resource.Status)...)
	resource.Detail = strings.Join(issues, "；")
	return resource
}

func harmonyFreshnessIssue(field, value string, now time.Time, status *string) []string {
	if value == "" {
		*status = worstCheckStatus(*status, model.CheckStatusWarning)
		return []string{"缺少 " + field}
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		*status = worstCheckStatus(*status, model.CheckStatusWarning)
		return []string{field + " 格式无效"}
	}
	age := now.Sub(t)
	if age > 30*time.Minute {
		*status = model.CheckStatusError
		return []string{fmt.Sprintf("%s 已 %.0f 分钟未更新", field, age.Minutes())}
	}
	if age > 10*time.Minute {
		*status = worstCheckStatus(*status, model.CheckStatusWarning)
		return []string{fmt.Sprintf("%s 已 %.0f 分钟未更新", field, age.Minutes())}
	}
	return nil
}

func evalNodePool(obj unstructured.Unstructured, _ time.Time) model.HarmonyCloudResource {
	status := harmonyStatus(obj.Object)
	resource := model.HarmonyCloudResource{Kind: "NodePool", Name: obj.GetName(), Phase: "Ready", Status: model.CheckStatusSuccess}
	issues := []string{}
	for _, condition := range harmonyConditions(status["conditions"]) {
		reason, _ := condition["reason"].(string)
		if reason != "PodScheduleUnexpected" {
			continue
		}
		resource.Status = model.CheckStatusError
		resource.Phase = reason
		podName, _ := condition["podName"].(string)
		namespace, _ := condition["namespace"].(string)
		if podName != "" && len(issues) < 20 {
			issues = append(issues, namespace+"/"+podName+" 调度异常")
		}
	}
	resource.Detail = strings.Join(issues, "；")
	return resource
}

func evalHarmonyCertificate(obj unstructured.Unstructured, now time.Time, cfg model.ClusterInspectionConfig) model.HarmonyCloudResource {
	status := harmonyStatus(obj.Object)
	resource := model.HarmonyCloudResource{Kind: "Certificate", Namespace: obj.GetNamespace(), Name: obj.GetName(), Status: model.CheckStatusSuccess}
	readyFound := false
	for _, condition := range harmonyConditions(status["conditions"]) {
		conditionType, _ := condition["type"].(string)
		if conditionType != "Ready" {
			continue
		}
		readyFound = true
		conditionStatus, _ := condition["status"].(string)
		resource.Phase = "Ready=" + conditionStatus
		if !strings.EqualFold(conditionStatus, "true") {
			resource.Status = model.CheckStatusError
		}
	}
	if !readyFound {
		resource.Status = model.CheckStatusWarning
		resource.Phase = "Ready 条件缺失"
	}
	notAfter, _ := status["notAfter"].(string)
	resource.Ready = notAfter
	details := []string{}
	if resource.Status != model.CheckStatusSuccess {
		details = append(details, resource.Phase)
	}
	if notAfter == "" {
		resource.Status = worstCheckStatus(resource.Status, model.CheckStatusWarning)
		details = append(details, "缺少 notAfter")
	} else if expiry, err := time.Parse(time.RFC3339, notAfter); err != nil {
		resource.Status = worstCheckStatus(resource.Status, model.CheckStatusWarning)
		details = append(details, "notAfter 格式无效")
	} else {
		daysLeft := int(expiry.Sub(now).Hours() / 24)
		details = append(details, fmt.Sprintf("剩余%d天", daysLeft))
		if daysLeft <= cfg.CertExpiryErrorDays {
			resource.Status = model.CheckStatusError
		} else if daysLeft <= cfg.CertExpiryWarnDays {
			resource.Status = worstCheckStatus(resource.Status, model.CheckStatusWarning)
		}
	}
	resource.Detail = strings.Join(details, "；")
	return resource
}

func evalAPIService(obj unstructured.Unstructured, _ time.Time) model.HarmonyCloudResource {
	status := harmonyStatus(obj.Object)
	resource := model.HarmonyCloudResource{Kind: "APIService", Name: obj.GetName(), Status: model.CheckStatusSuccess}
	availableFound := false
	for _, condition := range harmonyConditions(status["conditions"]) {
		conditionType, _ := condition["type"].(string)
		if conditionType != "Available" {
			continue
		}
		availableFound = true
		conditionStatus, _ := condition["status"].(string)
		resource.Phase = "Available=" + conditionStatus
		if !strings.EqualFold(conditionStatus, "true") {
			resource.Status = model.CheckStatusError
			resource.Detail = resource.Phase
		}
	}
	if !availableFound {
		resource.Status = model.CheckStatusWarning
		resource.Phase = "Available 条件缺失"
		resource.Detail = resource.Phase
	}
	return resource
}

func (s *InspectionService) checkHarmonyVersionSkew(ctx context.Context, clientset *kubernetes.Clientset, result *model.HarmonyCloudResult) {
	serverVersion, err := clientset.Discovery().ServerVersion()
	if err != nil {
		result.Items = append(result.Items, harmonyQueryWarning("获取 API Server 版本失败", err))
		return
	}
	nodes, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		result.Items = append(result.Items, harmonyQueryWarning("获取节点版本失败", err))
		return
	}
	serverMajor, serverMinor, ok := parseKubeVersion(serverVersion.GitVersion)
	dimension := newHarmonyDimension("Kubernetes 版本倾斜")
	if !ok {
		dimension.status = model.CheckStatusWarning
		dimension.issues = append(dimension.issues, "API Server 版本格式无法解析")
	}
	resources := []model.HarmonyCloudResource{{Kind: "APIServerVersion", Name: "kube-apiserver", Phase: serverVersion.GitVersion, Status: model.CheckStatusSuccess}}
	controlPlaneVersions := make(map[string][]string)
	controlPlaneIndexes := []int{}
	for _, node := range nodes.Items {
		resource := model.HarmonyCloudResource{Kind: "NodeVersion", Name: node.Name, Phase: node.Status.NodeInfo.KubeletVersion, Status: model.CheckStatusSuccess}
		_, controlPlane := node.Labels["node-role.kubernetes.io/control-plane"]
		_, master := node.Labels["node-role.kubernetes.io/master"]
		if controlPlane || master {
			resource.Ready = "control-plane"
			controlPlaneVersions[node.Status.NodeInfo.KubeletVersion] = append(controlPlaneVersions[node.Status.NodeInfo.KubeletVersion], node.Name)
			controlPlaneIndexes = append(controlPlaneIndexes, len(resources))
		}
		major, minor, valid := parseKubeVersion(node.Status.NodeInfo.KubeletVersion)
		if ok && valid && (major > serverMajor || (major == serverMajor && minor > serverMinor)) {
			resource.Status = model.CheckStatusError
			resource.Detail = "kubelet 版本高于 API Server"
		}
		resources = append(resources, resource)
	}
	if len(controlPlaneVersions) > 1 {
		versions := make([]string, 0, len(controlPlaneVersions))
		for version := range controlPlaneVersions {
			versions = append(versions, version)
		}
		sort.Strings(versions)
		for _, index := range controlPlaneIndexes {
			if resources[index].Status == model.CheckStatusSuccess {
				resources[index].Status = model.CheckStatusWarning
				resources[index].Detail = "控制面 kubelet 版本不一致: " + strings.Join(versions, ",")
			}
		}
	}
	for _, resource := range resources {
		appendHarmonyResource(result, dimension, resource)
	}
	result.Items = append(result.Items, dimension.item())
}

func parseKubeVersion(version string) (int, int, bool) {
	parts := strings.Split(strings.TrimPrefix(version, "v"), ".")
	if len(parts) < 2 {
		return 0, 0, false
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, false
	}
	minorText := parts[1]
	for i, r := range minorText {
		if r < '0' || r > '9' {
			minorText = minorText[:i]
			break
		}
	}
	minor, err := strconv.Atoi(minorText)
	return major, minor, err == nil
}

func harmonyConditions(value interface{}) []map[string]interface{} {
	items, _ := value.([]interface{})
	result := make([]map[string]interface{}, 0, len(items))
	for _, item := range items {
		if condition, ok := item.(map[string]interface{}); ok {
			result = append(result, condition)
		}
	}
	return result
}

func harmonyInt(value interface{}) (int64, bool) {
	switch v := value.(type) {
	case int64:
		return v, true
	case int32:
		return int64(v), true
	case int:
		return int64(v), true
	case float64:
		return int64(v), true
	default:
		return 0, false
	}
}

func worstCheckStatus(current, next string) string {
	if current == model.CheckStatusError || next == model.CheckStatusError {
		return model.CheckStatusError
	}
	if current == model.CheckStatusWarning || next == model.CheckStatusWarning {
		return model.CheckStatusWarning
	}
	return model.CheckStatusSuccess
}
