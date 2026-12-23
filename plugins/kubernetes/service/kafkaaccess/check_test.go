package kafkaaccess

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	patch "gopkg.in/evanphx/json-patch.v4"
	u "k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/rest"
)

const metrics = "kafka_brokers 3\nkafka_topic_partition_replicas{partition=\"0\",topic=\"t\"} 2\nkafka_topic_partition_leader{partition=\"0\",topic=\"t\"} 0\nkafka_topic_partition_under_replicated_partition{partition=\"0\",topic=\"t\"} 0\n"

func TestChecks(t *testing.T) {
	for _, s := range []string{"10.0.0.1:1,10.0.0.1:1,10.0.0.1:2", "10.0.0.1:1,10.0.0.2:2,10.0.0.1:3", "10.0.0.1:1", "a,b,c"} {
		if validAddress(s) {
			t.Error(s)
		}
	}
	if !healthy(strings.NewReader(metrics)) {
		t.Fatal("valid")
	}
	for _, s := range []string{"", strings.Replace(metrics, "} 2", "} 1", 1), strings.Replace(metrics, "} 0", "} -1", 1), strings.ReplaceAll(metrics, "} 0", "} 1"), strings.Replace(metrics, "replicas", "other", 1)} {
		if healthy(strings.NewReader(s)) {
			t.Fatal("unsafe samples")
		}
	}
}

type obj = map[string]any

func TestRoundTrip(t *testing.T) {
	// 两个 init 容器且 EnableExternal 不在固定下标。禁止泄露其他配置。
	env := []any{obj{"name": "EnableSASL", "value": "true"}, obj{"name": "Mechanisms", "value": "SCRAM-SHA-256"}, obj{"name": "BrokerPwd", "value": "private-example"}, obj{"name": "EnableExternal", "value": "false"}}
	init := []any{obj{"name": "other"}, obj{"name": "init", "image": "example/middleware/kafka-init:45c18d", "env": env}}
	tmpl := obj{"initContainers": init, "containers": []any{obj{"name": "broker", "env": []any{obj{"name": "externalIpAddress", "value": "10.0.0.1:33001,10.0.0.1:33002,10.0.0.1:33003"}}}}}
	cr := obj{"apiVersion": "kafka.middleware.hc.cn/v1alpha1", "kind": "KafkaCluster", "metadata": obj{"name": "demo", "namespace": "ns", "uid": "kc", "generation": 1, "resourceVersion": "100", "annotations": obj{"keep": "yes"}}, "spec": obj{"externalEnable": true, "externalIPAddress": "10.0.0.1:33001,10.0.0.1:33002,10.0.0.1:33003", "statefulsetComponent": obj{"broker": obj{"spec": obj{"template": obj{"spec": tmpl}}}}}}
	raw, _ := json.Marshal(cr)
	orig := string(raw)
	writes, drys := 0, 0
	missing := false
	sample := metrics
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		path := r.URL.Path
		parts := strings.Split(path, "/")
		last := parts[len(parts)-1]
		i := 0
		if strings.Contains(last, "-1") {
			i = 1
		} else if strings.Contains(last, "-2") {
			i = 2
		}
		svc := fmt.Sprintf("demo-kafka-external-svc-%d", i)
		pod := fmt.Sprintf("demo-broker-%d", i)
		port := obj{"protocol": "TCP", "port": 9094}
		owner := func(uid string) []any { return []any{obj{"uid": uid, "controller": true}} }
		reply := func(o obj) { json.NewEncoder(w).Encode(o) }
		switch {
		case last == "kafkaclusters":
			fmt.Fprintf(w, `{"apiVersion":"kafka.middleware.hc.cn/v1alpha1","kind":"KafkaClusterList","items":[%s]}`, raw)
		case last == "demo":
			if r.Method == "GET" {
				w.Write(raw)
				return
			}
			if r.Method != "PATCH" {
				t.Error(r.Method)
				http.Error(w, "method", 405)
				return
			}
			b, _ := io.ReadAll(r.Body)
			if strings.Contains(string(b), "private-example") {
				t.Error("secret in patch")
			}
			j, e := patch.DecodePatch(b)
			if e != nil {
				t.Error(e)
				w.WriteHeader(400)
				return
			}
			next, e := j.Apply(raw)
			if e != nil {
				t.Error(e)
				w.WriteHeader(409)
				return
			}
			if r.URL.Query().Get("dryRun") == "All" {
				drys++
			} else {
				raw = next
				writes++
			}
			w.Write(next)
		case last == "demo-broker":
			reply(obj{"kind": "StatefulSet", "apiVersion": "apps/v1", "metadata": obj{"uid": "sts", "ownerReferences": owner("kc")}, "spec": obj{"replicas": 3, "podManagementPolicy": "OrderedReady", "updateStrategy": obj{"type": "RollingUpdate"}, "template": obj{"spec": tmpl}}, "status": obj{"readyReplicas": 3, "updatedReplicas": 3, "currentRevision": "r", "updateRevision": "r"}})
		case strings.Contains(path, "/pods/"):
			reply(obj{"kind": "Pod", "apiVersion": "v1", "metadata": obj{"name": pod, "ownerReferences": owner("sts"), "labels": obj{"controller-revision-hash": "r"}}, "spec": tmpl, "status": obj{"podIP": "10.1.2.3", "conditions": []any{obj{"type": "Ready", "status": "True"}}}})
		case strings.Contains(path, "/ingressroutetcps/"):
			if missing {
				w.WriteHeader(404)
				return
			}
			reply(obj{"apiVersion": "traefik.containo.us/v1alpha1", "kind": "IngressRouteTCP", "spec": obj{"entryPoints": []string{fmt.Sprintf("traefik-ingress-controller-p%d", 33001+i)}, "routes": []any{obj{"match": "HostSNI (`*`)", "services": []any{obj{"name": svc, "port": 9094}}}}}})
		case strings.Contains(path, "/endpoints/"):
			reply(obj{"apiVersion": "v1", "kind": "Endpoints", "subsets": []any{obj{"ports": []any{port}, "addresses": []any{obj{"ip": "10.1.2.3", "targetRef": obj{"name": pod}}}}}})
		case last == "metrics":
			w.Header().Set("Content-Type", "text/plain")
			io.WriteString(w, sample)
		case strings.Contains(path, "/services/"):
			if last == "demo-exporter-svc" {
				port["port"] = 9308
				port["name"] = "metrics"
			}
			reply(obj{"apiVersion": "v1", "kind": "Service", "spec": obj{"ports": []any{port}}})
		default:
			t.Errorf("unexpected %s", path)
			w.WriteHeader(404)
		}
	})
	srv := httptest.NewServer(handler)
	defer srv.Close()
	cli, err := New(&rest.Config{Host: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	list, e := cli.Scan(ctx)
	if e != nil || len(list) != 1 || list[0].Action != "repair" || len(list[0].Routes) != 3 {
		t.Fatalf("%v %+v", e, list)
	}
	b, _ := json.Marshal(list)
	if strings.Contains(string(b), "private-example") {
		t.Fatal("secret")
	}
	req := Request{Cluster: 1, Namespace: "ns", Name: "demo", UID: "kc", Action: "repair"}
	missing = true
	if _, e := cli.Change(ctx, req, ""); e == nil {
		t.Fatal("missing route allowed")
	}
	missing = false
	sample = ""
	if _, e := cli.Change(ctx, req, ""); e == nil {
		t.Fatal("no exporter")
	}
	sample = metrics
	p, e := cli.Change(ctx, req, "")
	if e != nil || drys != 1 || writes != 0 {
		t.Fatalf("preview %v %d %d", e, drys, writes)
	}
	if _, e = cli.Change(ctx, req, "stale"); e == nil {
		t.Fatal("stale preview")
	}
	if _, e = cli.Change(ctx, req, p.Stamp); e != nil || writes != 1 {
		t.Fatalf("commit %v", e)
	}
	if _, e = cli.Change(ctx, req, p.Stamp); e == nil {
		t.Fatal("duplicate repair")
	}
	req.Action = "rollback"
	// 允许故障时回退，即使 Pod 未就绪或 exporter 无法采集。
	missing = true
	sample = ""
	p, e = cli.Change(ctx, req, "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = cli.Change(ctx, req, p.Stamp); e != nil || writes != 2 {
		t.Fatalf("rollback %v", e)
	}
	if !patch.Equal([]byte(orig), raw) {
		t.Fatal("not restored")
	}
}
func TestNoRollbackForExistingInstallation(t *testing.T) {
	o := &u.Unstructured{Object: obj{"spec": obj{"externalEnable": true, "externalIPAddress": "10.0.0.1:1,10.0.0.1:2,10.0.0.1:3"}}}
	env := []any{}
	for i, v := range []string{"true", "false", "10.0.0.1:1,10.0.0.1:2,10.0.0.1:3"} {
		env = append(env, obj{"name": keys[i], "value": v})
	}
	u.SetNestedSlice(o.Object, []any{obj{"name": "init", "image": "x/" + initImage, "env": env}}, "spec", "statefulsetComponent", "broker", "spec", "template", "spec", "initContainers")
	if p := inspect(o); p.Action != "" || p.State != "配置一致" {
		t.Fatal(p)
	}
}
