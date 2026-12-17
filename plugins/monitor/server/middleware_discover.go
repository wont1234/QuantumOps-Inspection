package server

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	rbac "github.com/ydcloud-dy/opshub/internal/service/rbac"
	kubeservice "github.com/ydcloud-dy/opshub/plugins/kubernetes/service"
	"github.com/ydcloud-dy/opshub/plugins/monitor/mwprobe"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/dynamic"
)

var middlewareGVR = schema.GroupVersionResource{Group: "middleware.cn", Version: "v1", Resource: "middlewares"}
var middlewareIngressClass = schema.GroupVersionResource{Group: "expose.helper.harmonycloud.cn", Version: "v1alpha1", Resource: "ingressclasses"}
var middlewareServiceGVR = schema.GroupVersionResource{Version: "v1", Resource: "services"}
var middlewareSliceGVR = schema.GroupVersionResource{Group: "discovery.k8s.io", Version: "v1", Resource: "endpointslices"}
var middlewareEntryPoint = regexp.MustCompile(`^(?:traefik-)?(?:tcp-?|p)?([0-9]{2,5})(?:-tcp)?$`)

type discoveredMiddleware struct {
	Name      string            `json:"name"`
	Namespace string            `json:"namespace"`
	Type      string            `json:"type"`
	Addrs     []string          `json:"addrs"`
	Params    map[string]string `json:"params"`
	AddrMap   []mwprobe.AddrMap `json:"addrMap"`
	TLS       bool              `json:"tls"`
	Note      string            `json:"note,omitempty"`
}

// DiscoverMiddleware 只读取用户有权访问的中间件与暴露资源。
func (h *DataSourceHandler) DiscoverMiddleware(c *gin.Context) {
	respond := func(instances []discoveredMiddleware, warnings []string) {
		if instances == nil {
			instances = []discoveredMiddleware{}
		}
		data := gin.H{"discovered": instances, "degraded": len(warnings) > 0}
		if len(warnings) > 0 {
			data["reason"] = strings.Join(warnings, "；")
			data["hint"] = "可以手动填写目标地址和映射"
		}
		c.JSON(200, gin.H{"code": 0, "data": data})
	}
	id, err := strconv.ParseUint(c.Query("clusterId"), 10, strconv.IntSize)
	namespace := strings.TrimSpace(c.Query("namespace"))
	if err != nil || id == 0 || (namespace != "" && len(validation.IsDNS1123Label(namespace)) != 0) {
		c.JSON(400, gin.H{"code": 400, "message": "请选择有效集群并检查命名空间"})
		return
	}

	config, err := kubeservice.NewClusterService(h.db).GetRESTConfig(uint(id), rbac.GetUserID(c))
	if err != nil {
		respond(nil, []string{"当前账号无法取得该集群的访问配置"})
		return
	}
	config.Timeout = 8 * time.Second
	client, err := dynamic.NewForConfig(config)
	if err != nil {
		respond(nil, []string{"无法建立 Kubernetes 客户端"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	vip := strings.TrimSpace(c.Query("traefikVip"))
	if vip != "" && net.ParseIP(vip) == nil {
		c.JSON(400, gin.H{"code": 400, "message": "Traefik VIP 请填写 IP 地址，不带端口"})
		return
	}
	instances, warnings := discoverMiddleware(ctx, client, namespace, vip)
	respond(instances, warnings)
}

func discoverMiddleware(ctx context.Context, client dynamic.Interface, namespace, vip string) ([]discoveredMiddleware, []string) {
	list, err := listDiscoveryResources(ctx, client, middlewareGVR, namespace)
	if err != nil {
		return nil, []string{discoveryWarning("Middleware", err)}
	}
	instances := make([]discoveredMiddleware, 0, len(list))
	objects := make([]unstructured.Unstructured, 0, len(list))
	for _, item := range list {
		if instance, ok := middlewareInstance(item); ok {
			instances = append(instances, instance)
			objects = append(objects, item)
		}
	}
	if len(instances) == 0 {
		return instances, nil
	}
	var warnings []string
	var minPort, maxPort int64
	if vip == "" {
		class, e := client.Resource(middlewareIngressClass).Get(ctx, "traefik", metav1.GetOptions{})
		if e == nil {
			addrs, _, _ := unstructured.NestedStringSlice(class.Object, "spec", "addresses")
			vip = uniqueTraefikIP(addrs)
			if vip != "" {
				minPort, _, _ = unstructured.NestedInt64(class.Object, "spec", "portRange", "min")
				maxPort, _, _ = unstructured.NestedInt64(class.Object, "spec", "portRange", "max")
			}
		} else if !apierrors.IsNotFound(e) {
			warnings = append(warnings, discoveryWarning("Traefik IngressClass", e))
		}
	}
	var routes, services, endpointSlices []unstructured.Unstructured
	services, err = listDiscoveryResources(ctx, client, middlewareServiceGVR, namespace)
	if err != nil {
		warnings = append(warnings, discoveryWarning("Service", err))
	}
	gateways := services
	if vip == "" && namespace != "" {
		gateways, err = listDiscoveryResources(ctx, client, middlewareServiceGVR, "")
		if err != nil {
			gateways = services
		}
	}
	available := false
	for _, group := range []string{"traefik.io", "traefik.containo.us"} {
		gvr := schema.GroupVersionResource{Group: group, Version: "v1alpha1", Resource: "ingressroutetcps"}
		items, err := listDiscoveryResources(ctx, client, gvr, namespace)
		if err == nil {
			available = true
			routes = append(routes, items...)
		} else if !apierrors.IsNotFound(err) {
			warnings = append(warnings, discoveryWarning(group+" IngressRouteTCP", err))
		}
	}
	if !available {
		warnings = append(warnings, "无法读取 IngressRouteTCP")
	}
	endpointSlices, err = listDiscoveryResources(ctx, client, middlewareSliceGVR, namespace)
	if err != nil && !apierrors.IsNotFound(err) {
		warnings = append(warnings, discoveryWarning("EndpointSlice", err))
	}
	unresolved := applyGatewayRoutes(instances, routes, services, endpointSlices, gateways, vip, minPort, maxPort)
	if unresolved || (vip == "" && len(routes) == 0) {
		warnings = append(warnings, "部分入口缺少唯一的 Traefik 外部地址或端口，请核对路由，或填写 VIP 后重新发现")
	}
	for i := range instances {
		instance := &instances[i]
		if instance.Type == "rocketmq" {
			applyRocketAdvertisedAddresses(instance, objects[i])
		}
		if len(instance.Addrs) == 0 && instance.Note == "" {
			instance.Addrs = advertisedMiddlewareSeeds(*instance, objects[i])
		}
		slices.Sort(instance.Addrs)
		instance.Addrs = slices.Compact(instance.Addrs)
		if len(instance.Addrs) == 0 && instance.Note == "" {
			instance.Note = "未识别到外部入口，请填写可由平台后端访问的地址"
		}
	}
	slices.SortFunc(instances, func(a, b discoveredMiddleware) int {
		return strings.Compare(a.Namespace+"/"+a.Name, b.Namespace+"/"+b.Name)
	})
	return instances, warnings
}

func applyRocketAdvertisedAddresses(instance *discoveredMiddleware, obj unstructured.Unstructured) {
	params, _, _ := unstructured.NestedMap(obj.Object, "spec", "parameters")
	enabled, _, _ := unstructured.NestedBool(params, "externalEnabel")
	if !enabled {
		return
	}
	// RocketMQ 的外部通告字段是 Broker 地址。入口仍来自 NameServer 路由。
	raw, _, _ := unstructured.NestedString(params, "externalIpAddress")
	advertised := strings.FieldsFunc(raw, func(r rune) bool { return r == ';' })
	for _, addr := range advertised {
		addr = strings.TrimSpace(addr)
		known := slices.ContainsFunc(instance.AddrMap, func(mapping mwprobe.AddrMap) bool { return mapping.External == addr })
		if addr != "" && !known {
			instance.Note = "部分 Broker 外部通告地址未匹配到 Traefik 路由，请核对 Broker 入口"
			return
		}
	}
}

func listDiscoveryResources(ctx context.Context, client dynamic.Interface, gvr schema.GroupVersionResource, namespace string) ([]unstructured.Unstructured, error) {
	var items []unstructured.Unstructured
	options := metav1.ListOptions{Limit: 200}
	for {
		list, err := client.Resource(gvr).Namespace(namespace).List(ctx, options)
		if err != nil {
			return nil, err
		}
		items = append(items, list.Items...)
		options.Continue = list.GetContinue()
		if options.Continue == "" {
			return items, nil
		}
	}
}

func discoveryWarning(resource string, err error) string {
	switch {
	case apierrors.IsNotFound(err):
		return resource + " 资源不存在"
	case apierrors.IsForbidden(err), apierrors.IsUnauthorized(err):
		return "当前账号无权读取 " + resource
	default:
		return resource + " 查询失败，请检查集群连通性"
	}
}

func middlewareInstance(obj unstructured.Unstructured) (discoveredMiddleware, bool) {
	labels := obj.GetLabels()
	typ := strings.ToLower(strings.TrimSpace(labels["middleware.cn/component"]))
	baseline, _, _ := unstructured.NestedString(obj.Object, "spec", "baseline")
	baseline = strings.ToLower(baseline)
	if typ == "" {
		typ, _, _ = strings.Cut(baseline, "-")
	}
	switch typ {
	case "pgsql", "postgres":
		typ = "postgresql"
	case "es":
		typ = "elasticsearch"
	case "zk":
		typ = "zookeeper"
	}
	if _, supported := mwprobe.Get(typ); !supported || typ == "tcp" {
		return discoveredMiddleware{}, false
	}
	instance := discoveredMiddleware{Name: obj.GetName(), Namespace: obj.GetNamespace(), Type: typ,
		Params: map[string]string{}, Addrs: []string{}, AddrMap: []mwprobe.AddrMap{}}
	if typ == "redis" {
		switch {
		case strings.Contains(baseline, "sentinel"):
			instance.Params["mode"] = "sentinel"
			if master, _, _ := unstructured.NestedString(obj.Object, "spec", "parameters", "masterName"); master != "" {
				instance.Params["masterName"] = master
			}
		case strings.Contains(baseline, "cluster"):
			instance.Params["mode"] = "cluster"
		}
	}
	return instance, true
}

func advertisedMiddlewareSeeds(instance discoveredMiddleware, obj unstructured.Unstructured) []string {
	params, _, _ := unstructured.NestedMap(obj.Object, "spec", "parameters")
	var values []string
	switch instance.Type {
	case "kafka":
		if enabled, _, _ := unstructured.NestedBool(params, "externalEnable"); enabled {
			raw, _, _ := unstructured.NestedString(params, "externalIPAddress")
			values = strings.Split(raw, ",")
		}
	case "redis":
		pods, _, _ := unstructured.NestedSlice(params, "pod")
		if len(pods) == 0 {
			break
		}
		pod, _ := pods[0].(map[string]any)
		if enabled, _, _ := unstructured.NestedBool(pod, "externalAccess", "enabled"); enabled {
			field := "addresses"
			if instance.Params["mode"] == "sentinel" {
				field = "sentinelAddresses"
			}
			values, _, _ = unstructured.NestedStringSlice(pod, "externalAccess", field)
		}
	}
	valid := []string{}
	for _, value := range values {
		addr := strings.TrimSpace(value)
		if host, port, err := net.SplitHostPort(addr); err == nil && host != "" {
			if n, err := strconv.ParseUint(port, 10, 16); err == nil && n > 0 {
				valid = append(valid, addr)
			}
		}
	}
	return valid
}

func applyMiddlewareRoutes(instances []discoveredMiddleware, routes, services, endpointSlices []unstructured.Unstructured, vip string, minPort, maxPort int64) {
	applyGatewayRoutes(instances, routes, services, endpointSlices, services, vip, minPort, maxPort)
}

func uniqueTraefikIP(addrs []string) string {
	value := ""
	for _, addr := range addrs {
		ip := net.ParseIP(strings.TrimSpace(addr))
		if ip == nil || ip.IsUnspecified() {
			continue
		}
		if value != "" && value != ip.String() {
			return ""
		}
		value = ip.String()
	}
	return value
}

// 只使用由 Traefik Service 声明的 TCP 端口，多入口冲突时不自动填入。
func traefikPorts(services []unstructured.Unstructured) map[string]string {
	ports := map[string]string{}
	for _, svc := range services {
		labels := svc.GetLabels()
		if labels["app.kubernetes.io/name"] != "traefik" && labels["app"] != "traefik" && svc.GetName() != "traefik" && !strings.HasPrefix(svc.GetName(), "traefik-") {
			continue
		}
		ips, _, _ := unstructured.NestedStringSlice(svc.Object, "spec", "externalIPs")
		ing, _, _ := unstructured.NestedSlice(svc.Object, "status", "loadBalancer", "ingress")
		for _, v := range ing {
			m, _ := v.(map[string]any)
			if ip, ok := m["ip"].(string); ok {
				ips = append(ips, ip)
			}
		}
		if len(ips) == 0 {
			continue
		}
		host := uniqueTraefikIP(ips)
		entries, _, _ := unstructured.NestedSlice(svc.Object, "spec", "ports")
		for _, v := range entries {
			m, _ := v.(map[string]any)
			if proto, _ := m["protocol"].(string); proto != "" && proto != "TCP" {
				continue
			}
			n, err := strconv.ParseUint(fmt.Sprint(m["port"]), 10, 16)
			if err != nil || n == 0 {
				continue
			}
			port := strconv.Itoa(int(n))
			endpoint := ""
			if host != "" {
				endpoint = net.JoinHostPort(host, port)
			}
			name, _ := m["name"].(string)
			target := fmt.Sprint(m["targetPort"])
			if m["targetPort"] == nil {
				target = port
			}
			for _, key := range []string{name, target} {
				if key == "" {
					continue
				}
				if old, ok := ports[key]; ok && old != endpoint {
					ports[key] = ""
				} else {
					ports[key] = endpoint
				}
			}
		}
	}
	return ports
}

func applyGatewayRoutes(instances []discoveredMiddleware, routes, services, endpointSlices, gateways []unstructured.Unstructured, vip string, minPort, maxPort int64) bool {
	unresolved := false
	ports := traefikPorts(gateways)
	serviceIndex := make(map[string]unstructured.Unstructured, len(services))
	for _, svc := range services {
		serviceIndex[svc.GetNamespace()+"/"+svc.GetName()] = svc
	}
	sliceIndex := make(map[string][]unstructured.Unstructured)
	for _, slice := range endpointSlices {
		key := slice.GetNamespace() + "/" + slice.GetLabels()["kubernetes.io/service-name"]
		sliceIndex[key] = append(sliceIndex[key], slice)
	}
	type mappingCandidate struct {
		instance int
		mapping  mwprobe.AddrMap
	}
	var mappings []mappingCandidate
	plainRoutes := make(map[int]bool)
	tlsRoutes := make(map[int]bool)
	for _, route := range routes {
		ingressClass := route.GetAnnotations()["kubernetes.io/ingress.class"]
		if ingressClass != "" && ingressClass != "traefik" {
			continue
		}
		_, tlsEnabled, _ := unstructured.NestedMap(route.Object, "spec", "tls")
		entryPoints, _, _ := unstructured.NestedStringSlice(route.Object, "spec", "entryPoints")
		rules, _, _ := unstructured.NestedSlice(route.Object, "spec", "routes")
		for _, element := range rules {
			rule, _ := element.(map[string]any)
			refs, _, _ := unstructured.NestedSlice(rule, "services")
			if len(refs) != 1 {
				continue
			}
			ref, _ := refs[0].(map[string]any)
			service, _, _ := unstructured.NestedString(ref, "name")
			ns, _, _ := unstructured.NestedString(ref, "namespace")
			if ns == "" {
				ns = route.GetNamespace()
			}
			index := findMiddlewareInstance(instances, ns, service)
			if index < 0 {
				continue
			}
			instance := &instances[index]
			key := ns + "/" + service
			svc := serviceIndex[key]
			port, portName := middlewareServicePort(ref, svc)
			seed, mapping := middlewarePortRole(*instance, port)
			if !seed && !mapping {
				continue
			}
			for _, entry := range entryPoints {
				match := middlewareEntryPoint.FindStringSubmatch(entry)
				external, exact := ports[entry]
				if vip != "" {
					if len(match) != 2 {
						unresolved = true
						continue
					}
					n, err := strconv.ParseUint(match[1], 10, 16)
					if err != nil || n == 0 || (minPort > 0 && int64(n) < minPort) || (maxPort > 0 && int64(n) > maxPort) {
						continue
					}
					external = net.JoinHostPort(vip, match[1])
				} else if !exact && len(match) == 2 {
					external = ports[match[1]]
				}
				if external == "" {
					unresolved = true
					continue
				}
				if tlsEnabled {
					tlsRoutes[index] = true
				} else {
					plainRoutes[index] = true
				}
				if seed {
					instance.Addrs = append(instance.Addrs, external)
				}
				if mapping {
					internals, ambiguous := middlewareInternalAddresses(ns, service, port, portName, svc, sliceIndex[key])
					if ambiguous {
						instance.Note = "部分 Service 指向多个后端，已省略无法一一对应的 Pod 地址映射"
					}
					for _, internal := range internals {
						mappings = append(mappings, mappingCandidate{index, mwprobe.AddrMap{Internal: internal, External: external, Remark: service}})
					}
				}
			}
		}
	}
	seen := make(map[string]string)
	for _, candidate := range mappings {
		key := fmt.Sprintf("%d/%s", candidate.instance, candidate.mapping.Internal)
		if other, exists := seen[key]; exists && other != candidate.mapping.External {
			seen[key] = ""
		} else if !exists {
			seen[key] = candidate.mapping.External
		}
	}
	for _, candidate := range mappings {
		key := fmt.Sprintf("%d/%s", candidate.instance, candidate.mapping.Internal)
		if seen[key] == candidate.mapping.External {
			instances[candidate.instance].AddrMap = append(instances[candidate.instance].AddrMap, candidate.mapping)
			delete(seen, key)
		}
	}
	for i := range instances {
		instance := &instances[i]
		if plainRoutes[i] && tlsRoutes[i] {
			instance.Addrs = []string{}
			instance.AddrMap = []mwprobe.AddrMap{}
			instance.Note = "发现同时使用明文和 TLS 的路由，请按实际协议手动选择入口与映射"
			continue
		}
		instance.TLS = tlsRoutes[i]
	}
	return unresolved
}

func findMiddlewareInstance(instances []discoveredMiddleware, namespace, service string) int {
	best := -1
	for i, instance := range instances {
		if namespace != instance.Namespace || (service != instance.Name && !strings.HasPrefix(service, instance.Name+"-") &&
			!(instance.Type == "rocketmq" && strings.HasPrefix(service, instance.Name+"nameserver-"))) {
			continue
		}
		if best < 0 || len(instance.Name) > len(instances[best].Name) {
			best = i
		}
	}
	return best
}

func middlewareServicePort(ref map[string]any, svc unstructured.Unstructured) (string, string) {
	raw := fmt.Sprint(ref["port"])
	ports, _, _ := unstructured.NestedSlice(svc.Object, "spec", "ports")
	for _, item := range ports {
		port, _ := item.(map[string]any)
		name, _ := port["name"].(string)
		number := fmt.Sprint(port["port"])
		if raw == name || raw == number {
			return number, name
		}
	}
	return raw, ""
}

func middlewarePortRole(instance discoveredMiddleware, port string) (seed, mapping bool) {
	switch instance.Type {
	case "redis":
		if instance.Params["mode"] == "sentinel" {
			return port == "26379", port == "6379"
		}
		return port == "6379", port == "6379" && instance.Params["mode"] == "cluster"
	case "kafka":
		client := port == "9092" || port == "9093" || port == "9094"
		return client, client
	case "rocketmq":
		return port == "9876", port == "10911" || port == "10909"
	}
	ports := map[string]string{
		"mysql": "3306", "postgresql": "5432", "kingbase": "54321", "elasticsearch": "9200",
		"zookeeper": "2181", "rabbitmq": "5672 5671", "mongodb": "27017", "nacos": "8848",
	}
	return port != "" && slices.Contains(strings.Fields(ports[instance.Type]), port), false
}

func middlewareInternalAddresses(namespace, service, port, portName string, svc unstructured.Unstructured, endpointSlices []unstructured.Unstructured) ([]string, bool) {
	var addrs []string
	for _, host := range []string{service, service + "." + namespace, service + "." + namespace + ".svc", service + "." + namespace + ".svc.cluster.local"} {
		addrs = append(addrs, net.JoinHostPort(host, port))
	}
	ips, _, _ := unstructured.NestedStringSlice(svc.Object, "spec", "clusterIPs")
	if ip, _, _ := unstructured.NestedString(svc.Object, "spec", "clusterIP"); ip != "" {
		ips = append(ips, ip)
	}
	for _, ip := range ips {
		if net.ParseIP(ip) != nil {
			addrs = append(addrs, net.JoinHostPort(ip, port))
		}
	}
	endpointAddrs := make(map[string]bool)
	backends := make(map[string]bool)
	for _, slice := range endpointSlices {
		ports, _, _ := unstructured.NestedSlice(slice.Object, "ports")
		endpoints, _, _ := unstructured.NestedSlice(slice.Object, "endpoints")
		for _, item := range ports {
			p, _ := item.(map[string]any)
			name, _ := p["name"].(string)
			target, ok := p["port"].(int64)
			if name != portName || !ok || target <= 0 || target > 65535 {
				continue
			}
			for _, item := range endpoints {
				endpoint, _ := item.(map[string]any)
				if ready, found, _ := unstructured.NestedBool(endpoint, "conditions", "ready"); found && !ready {
					continue
				}
				if terminating, _, _ := unstructured.NestedBool(endpoint, "conditions", "terminating"); terminating {
					continue
				}
				backend, _, _ := unstructured.NestedString(endpoint, "targetRef", "uid")
				addresses, _, _ := unstructured.NestedStringSlice(endpoint, "addresses")
				for _, address := range addresses {
					if net.ParseIP(address) != nil {
						endpointAddrs[net.JoinHostPort(address, strconv.FormatInt(target, 10))] = true
						if backend == "" {
							backends[address] = true
						} else {
							backends[backend] = true
						}
					}
				}
			}
		}
	}
	if len(backends) <= 1 {
		for addr := range endpointAddrs {
			addrs = append(addrs, addr)
		}
	}
	slices.Sort(addrs)
	return slices.Compact(addrs), len(backends) > 1
}
