package service

import (
	"github.com/ydcloud-dy/opshub/pkg/alertrelay"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"math"
	"testing"
	"time"
)

func TestCapacityRisk(t *testing.T) {
	at := time.Now()
	claim := &v1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "data-0", Labels: map[string]string{"apps.kubeblocks.io/component-name": "kingbase"}}}
	stat := func(n, free float64) *volumeStats {
		return &volumeStats{values: map[string]float64{"capacity_bytes": n * (1 << 30), "available_bytes": free * (1 << 30)}}
	}
	for _, tt := range []struct {
		name          string
		now, one, six *volumeStats
		level         int
		eta           float64
	}{
		{"unknown", nil, nil, nil, 0, -1},
		{"bad", stat(0, 0), nil, nil, 0, -1},
		{"full", stat(100, 0), nil, nil, 3, 0},
		{"warn", stat(100, 20), nil, nil, 1, -1},
		{"critical", stat(100, 15), nil, nil, 2, -1},
		{"urgent", stat(100, 5), nil, nil, 3, -1},
		{"burst", stat(100, 50), stat(100, 60), stat(100, 80), 3, 5},
		{"sustained", stat(100, 40), stat(100, 39), stat(100, 60), 3, 12},
		{"resized", stat(200, 50), stat(100, 99), nil, 0, -1},
		{"inode", &volumeStats{values: map[string]float64{"inodes": 100, "inodes_free": 4}}, nil, nil, 3, -1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			row := capacityRow(claim, tt.now, map[int]*volumeStats{1: tt.one, 6: tt.six}, at)
			row.applyPolicy(alertrelay.DefaultVolumePolicy())
			if row.Level != tt.level || row.Hours != tt.eta || row.Engine != "Kingbase" {
				t.Fatalf("%+v", row)
			}
		})
	}
	claim.CreationTimestamp = metav1.NewTime(at.Add(-30 * time.Minute))
	if r := capacityRow(claim, stat(100, 40), map[int]*volumeStats{1: stat(100, 80)}, at); r.Hours != -1 {
		t.Fatal("复用旧 PVC 的历史")
	}
}
func TestCapacityIndex(t *testing.T) {
	sample := func(ns string, v float64) promSample {
		return promSample{Metric: map[string]string{"__name__": "kubelet_volume_stats_available_bytes", "namespace": ns, "persistentvolumeclaim": "data"}, Value: v}
	}
	idx := indexVolumes([]promSample{sample("a", 9), sample("b", 100), sample("a", 5), sample("a", 8), sample("c", math.NaN()), sample("d", math.Inf(1))})
	if len(idx) != 2 || idx["a/data"].values["available_bytes"] != 5 || idx["b/data"].values["available_bytes"] != 100 {
		t.Fatal(idx)
	}
}
func TestCapacityVisibility(t *testing.T) {
	s := &InspectionService{}
	ds := uint(1)
	targets := []models.Cluster{{ID: 1, Name: "dbs", MonitorDatasourceID: &ds}, {ID: 2, Name: "middleware", MonitorDatasourceID: &ds}, {ID: 3, Alias: "中间件"}}
	off := `{"capacityMode":"off"}`
	on := `{"capacityMode":"on"}`
	if !capacityEnabled(targets[0]) || !capacityEnabled(targets[1]) || !capacityEnabled(targets[2]) || capacityEnabled(models.Cluster{Name: "dbs", InspectionConfig: &off}) || !capacityEnabled(models.Cluster{Name: "custom", InspectionConfig: &on}) {
		t.Fatal("集群范围错误")
	}
	snap := capacitySnapshot{at: time.Now(), source: ds, rows: []CapacityRow{{Level: 1, Claim: "mysql-0"}, {Level: 3, Claim: "mysql-1"}, {UsedPct: -1, Claim: "pg-2"}}}
	s.capacity.Store(uint(1), snap)
	s.capacity.Store(uint(2), snap)
	view := func(count int) CapacityPage {
		return s.capacityPage(targets, map[uint]int{ds: count}, false, map[uint]bool{1: true}, 0, "", "risk", 1)
	}
	v := view(1)
	if len(v.Clusters) != 1 || v.Total != 3 || v.Risk != 2 || v.Missing != 1 || len(v.Rows) != 2 || v.Rows[0].Level != 3 {
		t.Fatal(v)
	}
	if v = view(2); v.Total != 0 || v.Clusters[0].Issue == "" {
		t.Fatal(v)
	}
	snap.at = time.Now().Add(-time.Hour)
	s.capacity.Store(uint(1), snap)
	if v = view(1); v.Total != 0 || v.Clusters[0].Issue == "" {
		t.Fatal(v)
	}
}
