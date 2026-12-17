package server

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/ydcloud-dy/opshub/plugins/monitor/mwprobe"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	k8sjson "k8s.io/apimachinery/pkg/util/json"
)

func discoveryObject(t *testing.T, raw string) unstructured.Unstructured {
	t.Helper()
	obj := unstructured.Unstructured{}
	if err := k8sjson.Unmarshal([]byte(raw), &obj.Object); err != nil {
		t.Fatal(err)
	}
	return obj
}

func TestDiscoverSentinelRoutes(t *testing.T) {
	obj := discoveryObject(t, `{"metadata":{"name":"cache","namespace":"apps","labels":{"middleware.cn/component":"Redis"}},
		"spec":{"baseline":"redis-sentinel","parameters":{"masterName":"mymaster"}}}`)
	instance, ok := middlewareInstance(obj)
	if !ok || instance.Params["mode"] != "sentinel" || instance.Params["masterName"] != "mymaster" {
		t.Fatalf("未识别 Sentinel 参数: %+v", instance)
	}
	instances := []discoveredMiddleware{instance}
	routes := []unstructured.Unstructured{
		discoveryObject(t, `{"metadata":{"namespace":"apps"},"spec":{"entryPoints":["traefik-p33005-tcp"],
			"routes":[{"services":[{"name":"cache-sentinel-0","port":26379}]}]}}`),
		discoveryObject(t, `{"metadata":{"namespace":"apps"},"spec":{"entryPoints":["traefik-p33006-tcp","traefik-p35001-tcp"],
			"routes":[{"services":[{"name":"cache-0-pod","port":"redis"}]}]}}`),
	}
	svc := discoveryObject(t, `{"metadata":{"name":"cache-0-pod","namespace":"apps"},
		"spec":{"clusterIP":"10.43.0.26","ports":[{"name":"redis","port":6379}]}}`)
	endpoints := discoveryObject(t, `{"metadata":{"namespace":"apps","labels":{"kubernetes.io/service-name":"cache-0-pod"}},
		"ports":[{"name":"redis","port":6379}],"endpoints":[{"addresses":["10.42.0.9"]}]}`)
	applyMiddlewareRoutes(instances, routes, []unstructured.Unstructured{svc}, []unstructured.Unstructured{endpoints}, "192.0.2.1", 33000, 34998)
	if !slices.Equal(instances[0].Addrs, []string{"192.0.2.1:33005"}) {
		t.Fatalf("Sentinel 引导端口不正确: %v", instances[0].Addrs)
	}
	got := mwprobe.NewRemapper(instances[0].AddrMap)
	for _, internal := range []string{"10.42.0.9:6379", "10.43.0.26:6379", "cache-0-pod.apps.svc:6379"} {
		if addr, hit := got.Rewrite(internal); !hit || addr != "192.0.2.1:33006" {
			t.Fatalf("%s 映射错误: %s (%v)", internal, addr, hit)
		}
	}
}

func TestSavedSentinelPasswordIsMasked(t *testing.T) {
	payload := &mwTargetPayload{Name: "cache", Type: "redis", Addrs: []string{"192.0.2.1:26379"},
		Params: map[string]string{"mode": "sentinel", "masterName": "mymaster", "sentinelPassword": "legacy"}}
	saved, err := buildMiddlewareTargetModel(payload)
	if err != nil {
		t.Fatal(err)
	}
	var params map[string]string
	if err := json.Unmarshal([]byte(saved.Params), &params); err != nil || params["sentinelPassword"] != "" || payload.Secret != "legacy" {
		t.Fatalf("保存时未移出口令: %+v, %v", params, err)
	}
	saved.Params = `{"mode":"sentinel","sentinelPassword":"legacy"}`
	maskMiddlewareTarget(saved)
	if saved.Secret != mwprobe.MaskedSecret || saved.Params != `{"mode":"sentinel"}` {
		t.Fatal("旧版目标列表可泄露明文")
	}
}

func TestDiscoveryOmitsPodMappingsForSharedService(t *testing.T) {
	slice := discoveryObject(t, `{
		"ports":[{"name":"kafka","port":9092}],
		"endpoints":[{"addresses":["10.42.0.7"]},{"addresses":["10.42.0.8"]},
			{"addresses":["10.42.0.9"],"conditions":{"ready":false}}]
	}`)
	addrs, ambiguous := middlewareInternalAddresses("apps", "bus", "9092", "kafka", unstructured.Unstructured{}, []unstructured.Unstructured{slice})
	if !ambiguous || slices.Contains(addrs, "10.42.0.7:9092") || !slices.Contains(addrs, "bus.apps.svc:9092") {
		t.Fatalf("共享 Service 应保留 Service 映射，省略逐 Pod 映射: %v", addrs)
	}
}

func TestTraefikGatewayFallback(t *testing.T) {
	svc := discoveryObject(t, `{"metadata":{"name":"traefik","namespace":"system"},"spec":{"ports":[{"name":"db-tcp","port":34001,"targetPort":33001}]},"status":{"loadBalancer":{"ingress":[{"ip":"192.0.2.1"}]}}}`)
	route := discoveryObject(t, `{"metadata":{"namespace":"app"},"spec":{"entryPoints":["traefik-p33001-tcp"],"routes":[{"services":[{"name":"db","port":3306}]}]}}`)
	check := func(gateways []unstructured.Unstructured, vip, want string) {
		t.Helper()
		instances := []discoveredMiddleware{{Name: "db", Type: "mysql", Namespace: "app"}}
		unresolved := applyGatewayRoutes(instances, []unstructured.Unstructured{route}, nil, nil, gateways, vip, 0, 0)
		if want == "" {
			if !unresolved || len(instances[0].Addrs) != 0 {
				t.Fatal("ambiguous route", instances)
			}
		} else if unresolved || !slices.Equal(instances[0].Addrs, []string{want}) {
			t.Fatal(instances)
		}
	}
	check([]unstructured.Unstructured{svc}, "", "192.0.2.1:34001")
	other := discoveryObject(t, `{"metadata":{"name":"traefik-alt"},"spec":{"externalIPs":["192.0.2.2"],"ports":[{"port":33001}]}}`)
	check([]unstructured.Unstructured{svc, other}, "", "")
	check(nil, "192.0.2.7", "192.0.2.7:33001")
}
