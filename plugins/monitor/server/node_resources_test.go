package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	"github.com/ydcloud-dy/opshub/plugins/monitor/model"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	core "k8s.io/client-go/kubernetes/typed/core/v1"
	"k8s.io/client-go/rest"
)

func TestFallbackResourceCoverage(t *testing.T) {
	now := time.Now().UTC()
	var queries atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "GET" {
			t.Error(r.Method)
		}
		switch r.URL.Path {
		case "/apis/metrics.k8s.io/v1beta1/nodes":
			queries.Add(1)
			fmt.Fprintf(w, `{"items":[{"metadata":{"name":"b"},"timestamp":%q,"usage":{"cpu":"500m","memory":"850Mi"}},{"metadata":{"name":"c"},"timestamp":%q,"usage":{"cpu":"3","memory":"950Mi"}}]}`, now.Format(time.RFC3339), now.Add(-10*time.Minute).Format(time.RFC3339))
		case "/api/v1/nodes/c/proxy/stats/summary":
			fmt.Fprintf(w, `{"node":{"nodeName":"c","cpu":{"time":%q,"usageNanoCores":1000000000},"memory":{"time":%q,"workingSetBytes":524288000},"fs":{"time":%q,"availableBytes":30,"capacityBytes":100}}}`, now.Format(time.RFC3339), now.Format(time.RFC3339), now.Format(time.RFC3339))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	client, err := core.NewForConfig(&rest.Config{Host: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	list := &v1.NodeList{}
	for _, name := range []string{"a", "b", "c"} {
		n := v1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}}
		n.UID = types.UID(name)
		n.Status.Allocatable = v1.ResourceList{v1.ResourceCPU: resource.MustParse("4"), v1.ResourceMemory: resource.MustParse("1000Mi")}
		n.Status.Conditions = []v1.NodeCondition{{Type: v1.NodeReady, Status: v1.ConditionTrue}}
		list.Items = append(list.Items, n)
	}
	ds := &model.DataSource{}
	m := nodeMetrics{}
	for _, i := range []int{cpuMetric, memoryMetric, diskMetric} {
		m[i] = []promExtractSeriesItem{{map[string]string{"node": "a"}, 40}}
	}
	b := reconcileNodes(ds, models.Cluster{ID: 311}, true, nodeLinks{}, list, m)
	cache := nodeResourceCache{}
	supplementNodes(context.Background(), 311, client.RESTClient(), list, &b, &cache, now, true)
	if b.outage || b.issue != "" || b.coverage != (ResourceCoverage{Covered: 3, Prom: 1, Metrics: 1, Kubelet: 1, Disk: 2}) {
		t.Fatalf("%+v", b)
	}
	if b.nodes[1].CPUPercent != 12.5 || b.nodes[1].MemoryPercent != 85 || b.nodes[2].CPUPercent != 25 || b.nodes[2].MemoryPercent != 50 {
		t.Fatal(b.nodes)
	}
	a := nodeAlerts(ds, b)
	if a[0].Level != 0 || a[4].Level != 2 || a[4].PolicyVersion != 1 {
		t.Fatal(a)
	}
	b.reused = true
	supplementNodes(context.Background(), 311, client.RESTClient(), list, &b, &cache, now.Add(30*time.Second), false)
	if queries.Load() != 1 || !nodeAlerts(ds, b)[4].Skip || nodeAlerts(ds, b)[1].Skip {
		t.Fatal("duplicate samples")
	}
	b.reused = false
	applyReadings(&b, nil)
	if a := nodeAlerts(ds, b)[0]; a.Level != 2 || a.DelaySeconds != 900 {
		t.Fatal(a)
	}
	if a := nodeAlerts(ds, nodeBatch{outage: true})[0]; a.Level != 3 || a.DelaySeconds != 300 {
		t.Fatal(a)
	}
}
