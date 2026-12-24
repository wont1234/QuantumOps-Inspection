package server

import (
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	"github.com/ydcloud-dy/opshub/plugins/monitor/model"
	v1 "k8s.io/api/core/v1"
	"strings"
	"testing"
	"time"
)

func TestReadyDualAddress(t *testing.T) {
	ds := &model.DataSource{}
	c := models.Cluster{ID: 8, Name: "gdc-base-p-1"}
	ds.RegisteredClusterID = &c.ID
	node := v1.Node{}
	node.Name = "cacn-gdc-base-p-1-node0013.192.168.64.221"
	node.UID = "old"
	node.Status.Conditions = []v1.NodeCondition{{Type: v1.NodeReady, Status: v1.ConditionTrue}}
	list := &v1.NodeList{Items: []v1.Node{node}}
	l := nodeLinks{mappings: map[string]models.ClusterNodeIPMapping{c.Name + "/" + node.Name: {InternalIP: "192.168.64.221", ExternalIP: "10.68.64.69"}}}
	m := nodeMetrics{}
	m[readyMetric] = []promExtractSeriesItem{{map[string]string{"node": node.Name}, 1}}
	for _, k := range []int{cpuMetric, memoryMetric} {
		m[k] = []promExtractSeriesItem{{map[string]string{"instance": "10.68.64.69:9100"}, 34}}
	}
	run := func() nodeBatch { return reconcileNodes(ds, c, true, l, list, m) }
	b := run()
	if len(b.nodes) != 1 || b.issue != "" || !b.nodes[0].ResourceOK || b.nodes[0].Status != 1 {
		t.Fatal(b)
	}
	key := b.nodes[0].Key
	m[readyMetric][0].value = 0
	b = run()
	if b.nodes[0].Status != 1 || b.issue == "" || nodeAlerts(ds, b)[1].Level != 0 {
		t.Fatal(b)
	}
	m[readyMetric] = nil
	m[targetMetric] = []promExtractSeriesItem{{map[string]string{"instance": "10.68.64.69:9100"}, 0}}
	b = run()
	if b.nodes[0].Issue != "采集目标异常" || b.outage || nodeAlerts(ds, b)[1].Level != 0 {
		t.Fatal(b)
	}
	m = nodeMetrics{}
	b = run()
	if !b.outage || nodeAlerts(ds, b)[0].Level != 2 || nodeAlerts(ds, b)[1].Level != 0 {
		t.Fatal(b)
	}
	for _, state := range []v1.ConditionStatus{v1.ConditionUnknown, v1.ConditionFalse} {
		list.Items[0].Status.Conditions[0] = v1.NodeCondition{Type: v1.NodeReady, Status: state, Reason: "KubeletNotReady"}
		b = run()
		if a := nodeAlerts(ds, b)[1]; a.Level != 3 || !strings.Contains(a.Detail, "KubeletNotReady") || a.Identity != key {
			t.Fatal(a)
		}
	}
	list.Items[0].UID = "new"
	if run().nodes[0].Key == key {
		t.Fatal("UID reuse")
	}
	list.Items = nil
	if b = run(); !b.complete || len(b.nodes) != 0 {
		t.Fatal(b)
	}
	list = nil
	if b = run(); b.complete || !b.outage || len(nodeAlerts(ds, b)) != 1 {
		t.Fatal(b)
	}
	m[readyMetric] = []promExtractSeriesItem{{map[string]string{"node": node.Name}, 0}}
	if b = run(); b.nodes[0].Status != 2 || !nodeAlerts(ds, b)[1].Hold || b.outage {
		t.Fatal(b)
	}
}
func TestNodeTransitionWindow(t *testing.T) {
	var n nodeTransition
	t0 := time.Unix(100, 0)
	if n.confirm(0, t0) || n.confirm(0, t0.Add(30*time.Second)) || !n.confirm(0, t0.Add(time.Minute)) {
		t.Fatal("offline")
	}
	if n.confirm(1, t0.Add(90*time.Second)) || !n.confirm(1, t0.Add(120*time.Second)) {
		t.Fatal("recovery")
	}
	if n.confirm(0, t0.Add(150*time.Second)) || n.confirm(0, t0.Add(280*time.Second)) {
		t.Fatal("gap")
	}
}
func TestNodeScopeAndTarget(t *testing.T) {
	ds := &model.DataSource{}
	ds.ID = 4
	l := nodeLinks{clusters: map[uint]models.Cluster{1: {ID: 1, MonitorDatasourceID: &ds.ID}, 2: {ID: 2, MonitorDatasourceID: &ds.ID}}}
	if c, bound := l.cluster(ds); !bound || c.ID != 0 {
		t.Fatal("ambiguous association")
	}
	var m nodeMetrics
	m[targetMetric] = []promExtractSeriesItem{{map[string]string{"instance": "10.0.0.1:9100"}, 0}}
	b := reconcileNodes(ds, models.Cluster{}, false, l, nil, m)
	if len(b.nodes) != 1 || b.nodes[0].Status != 2 || !nodeAlerts(ds, b)[1].Hold {
		t.Fatal(b)
	}
}
