package service

import (
	"strings"
	"testing"

	"github.com/ydcloud-dy/opshub/pkg/alertrelay"
)

func TestVolumeThresholds(t *testing.T) {
	p := alertrelay.DefaultVolumePolicy()
	for _, tc := range []struct {
		engine           string
		pct, free, hours float64
		level, delay     int
	}{
		{"Kingbase", 89.2, 1.05, 96, 2, 10},
		{"Kingbase", 86.3, 1.32, 168, 2, 10},
		{"Kingbase", 86.7, 6.5, 264, 2, 15},
		{"Kingbase", 84, 7.85, 336, 1, 0},
		{"Postgres", 75, 2, -1, 2, 10},
		{"MySQL", 74.9, 1, -1, 0, 0},
		{"MongoDB", 75, 1, -1, 3, 0},
		{"Kingbase", 90, 6, -1, 3, 0},
		{"Redis", 89, 3, 24, 2, 10},
		{"Kafka", 86, 3, 6, 3, 5},
		{"Prometheus", 86, 3, 6, 3, 20},
	} {
		r := CapacityRow{Engine: tc.engine, UsedPct: tc.pct, Free: tc.free * (1 << 30), Size: tc.free * (1 << 30) / (1 - tc.pct/100), Hours: tc.hours}
		r.applyPolicy(p)
		s := r.volumeSample(p)
		if r.Level != tc.level || r.Delay != tc.delay || s.Immediate != (tc.level == 3 && tc.delay == 0) || s.DelaySeconds != int64(tc.delay*60) {
			t.Errorf("%+v got %+v", tc, s)
		}
		if tc.free == 1.05 && (!strings.Contains(s.Detail, "剩余 ≤ 2 GiB") || !strings.Contains(s.Detail, "空间 ≥ 85%")) {
			t.Error(s.Detail)
		}
	}
	p.Database.Urgent = 94
	r := CapacityRow{Engine: "Kingbase", InodePct: 93, Hours: -1}
	r.applyPolicy(p)
	if r.Level != 2 || r.Trigger != "inode ≥ 85%" {
		t.Error(r)
	}
}
