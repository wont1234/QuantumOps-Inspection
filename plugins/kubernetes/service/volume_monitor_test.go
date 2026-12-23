package service

import (
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	"testing"
	"time"
)

func TestVolumeMonitor(t *testing.T) {
	now := time.Now()
	a := CapacityRow{uid: "a", State: "active", Namespace: "ns", Claim: "db", UsedPct: 96, Level: 3}
	recordVolume(now.Add(-5*time.Minute), &a, CapacityRow{})
	b := CapacityRow{uid: "a", State: "active", Namespace: "ns", Claim: "db", UsedPct: 63}
	next := []CapacityRow{b}
	trackCapacity(now, next, capacitySnapshot{at: now.Add(-5 * time.Minute), rows: []CapacityRow{a}})
	b = next[0]
	if len(b.Events) != 2 || b.Events[0].Level != 0 || len(b.trace) != 2 || len(a.trace) != 1 {
		t.Fatal(b)
	}
	s := &InspectionService{}
	targets := []models.Cluster{{ID: 1, Name: "dbs"}, {ID: 2, Name: "service"}, {ID: 3, Name: "devops"}}
	rows := make([]CapacityRow, 35)
	rows[0] = b
	s.capacity.Store(uint(1), capacitySnapshot{at: now, rows: rows})
	page := s.capacityPage(targets, nil, false, map[uint]bool{1: true, 2: true}, 0, "", "overview", 1)
	if len(page.Rows) != 35 || len(page.Clusters) != 2 || !page.Clusters[1].Disabled || page.Rows[0].ClusterID != 1 {
		t.Fatal(page)
	}
	if len(s.capacityPage(targets, nil, false, nil, 1, "ns/db", "trend", 1).Trend) != 0 {
		t.Fatal("unauthorized history")
	}
	if len(s.capacityPage(targets, nil, true, nil, 1, "ns/db", "trend", 1).Trend) != 2 {
		t.Fatal("no trend")
	}
}

func TestTrendRollupAndRecreation(t *testing.T) {
	now := time.Now()
	var prev CapacityRow
	for n := 2400; n >= 0; n-- {
		row := CapacityRow{uid: "a", State: "active", UsedPct: 81.5}
		recordVolume(now.Add(-time.Duration(n)*5*time.Minute), &row, prev)
		prev = row
	}
	if len(prev.trace) > 464 || len(prev.trace) < 420 || int64(prev.trace[0].at) < now.Unix()-7*86400 {
		t.Fatal(len(prev.trace))
	}
	next := []CapacityRow{{uid: "b", State: "active", UsedPct: 32}}
	trackCapacity(now.Add(5*time.Minute), next, capacitySnapshot{at: now, rows: []CapacityRow{prev}})
	if len(next[0].trace) != 1 {
		t.Fatal("卷重建沿用了旧 UID 的趋势")
	}
}
