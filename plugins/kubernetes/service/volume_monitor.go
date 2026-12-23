package service

import (
	"context"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"math"
	"time"
)

type VolumeEvent struct {
	At    int64   `json:"at"`
	Level int     `json:"level"`
	Used  float64 `json:"used"`
	Hours float64 `json:"hours"`
	Inode float64 `json:"inode"`
}

// 新快照独立持有趋势点，避免读取旧快照时发生并发写入。
type volumePoint struct {
	at  uint32
	pct int16
}

func recordVolume(now time.Time, r *CapacityRow, prior CapacityRow) {
	if r.uid == "" || r.specialStorage() {
		return
	}
	t := now.Unix()
	// 保留一天的原始采样和更早的整点分桶，每卷最多 464 个点。
	points := make([]volumePoint, 0, min(465, len(prior.trace)+1))
	for _, p := range prior.trace {
		if int64(p.at) < t-7*86400 {
			continue
		}
		if int64(p.at) < t-86400 && len(points) > 0 && points[len(points)-1].at/3600 == p.at/3600 {
			continue
		}
		points = append(points, p)
	}
	if len(points) >= 464 {
		points = points[len(points)-463:]
	}
	val := int16(-1)
	if r.UsedPct >= 0 {
		val = int16(math.Round(r.UsedPct * 100))
	}
	r.trace = append(points, volumePoint{uint32(t), val})
	r.Events = prior.Events
	if r.State != "active" || (r.UsedPct < 0 && r.Level == 0) {
		return
	}
	if len(r.Events) == 0 && r.Level == 0 || len(r.Events) > 0 && r.Events[0].Level == r.Level {
		return
	}
	event := VolumeEvent{t, r.Level, r.UsedPct, r.Hours, r.InodePct}
	r.Events = append([]VolumeEvent{event}, r.Events[:min(len(r.Events), 11)]...)
}

func traceValues(points []volumePoint) [][2]float64 {
	out := make([][2]float64, 0, len(points))
	for _, p := range points {
		out = append(out, [2]float64{float64(p.at), float64(p.pct) / 100})
	}
	return out
}

// 仅说明存储类是否允许扩容，不能证明底层存储池有足够余量。
func markExpansion(ctx context.Context, client kubernetes.Interface, rows []CapacityRow) {
	for _, r := range rows {
		if r.Class == "" {
			continue
		}
		sub, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		classes, err := client.StorageV1().StorageClasses().List(sub, metav1.ListOptions{})
		if err != nil {
			return
		}
		byName := map[string]bool{}
		for _, c := range classes.Items {
			byName[c.Name] = c.AllowVolumeExpansion != nil && *c.AllowVolumeExpansion
		}
		for i := range rows {
			if v, ok := byName[rows[i].Class]; ok {
				rows[i].Expand = &v
			}
		}
		return
	}
}
