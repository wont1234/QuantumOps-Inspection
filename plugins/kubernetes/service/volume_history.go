package service

import (
	"context"
	"gorm.io/gorm/clause"
	"time"
)

// 不持久化凭据、Pod 名或业务数据。时间采用实际采样时间，防止重复使用同一次 Kubelet 响应。
type volumeHistory struct {
	ClusterID  uint   `gorm:"primaryKey;autoIncrement:false;index:idx_volume_time,priority:1"`
	UID        string `gorm:"primaryKey;size:64"`
	SampleAt   int64  `gorm:"primaryKey;autoIncrement:false;index;index:idx_volume_time,priority:2"`
	Size, Free int64
	Source     string `gorm:"size:16"`
}

func (volumeHistory) TableName() string { return "monitor_volume_history" }

func (s *InspectionService) localForecast(ctx context.Context, id uint, rows []CapacityRow, now time.Time) error {
	var points []volumeHistory
	indices := map[string]int{}
	for i := range rows {
		r := &rows[i]
		if !r.needsLocal || r.State != "active" || r.specialStorage() || r.uid == "" || r.Size <= 0 || r.Free < 0 || r.Free > r.Size || r.UsedPct < 0 {
			continue
		}
		at := r.measured
		if at == 0 {
			at = now.Unix()
		}
		points = append(points, volumeHistory{id, r.uid, at, int64(r.Size), int64(r.Free), r.Source})
		indices[r.uid] = i
	}
	if len(points) == 0 {
		return nil
	}
	db := s.db.WithContext(ctx)
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(points, 200).Error; err != nil {
		return err
	}
	for start := 0; start < len(points); start += 150 {
		batch := points[start:min(start+150, len(points))]
		ids := make([]string, len(batch))
		for j, p := range batch {
			ids[j] = p.UID
		}
		var past []volumeHistory
		if err := db.Where("cluster_id = ? AND uid IN ? AND sample_at >= ?", id, ids, now.Add(-6*time.Hour-20*time.Minute).Unix()).Order("sample_at desc").Find(&past).Error; err != nil {
			return err
		}
		byUID := make(map[string][]volumeHistory, len(ids))
		for _, p := range past {
			byUID[p.UID] = append(byUID[p.UID], p)
		}
		for _, p := range batch {
			estimateLocal(&rows[indices[p.UID]], p, byUID[p.UID])
		}
	}
	return nil
}

// 倒序连续样本，允许漏一轮。扩容、来源切换、重建后从头积累。
func estimateLocal(r *CapacityRow, now volumeHistory, past []volumeHistory) {
	if now.Free <= 0 {
		return
	}
	last := now.SampleAt
	count := 0
	if r.Window == 0 {
		r.Forecast = "本地积累中"
	}
	window := 1
	for _, p := range past {
		if p.SampleAt >= last {
			continue
		}
		if p.ClusterID != now.ClusterID || p.UID != now.UID || p.Size != now.Size || p.Source != now.Source || last-p.SampleAt > 660 {
			break
		}
		last = p.SampleAt
		count++
		elapsed := now.SampleAt - p.SampleAt
		if elapsed < int64(window*3600) {
			continue
		}
		if count >= window*9 && elapsed <= int64(window*3600+660) {
			if r.Window == 0 {
				r.Forecast = "本地快照"
			}
			if growth := p.Free - now.Free; growth > 0 {
				eta := float64(now.Free) * float64(elapsed) / 3600 / float64(growth)
				if eta < 1e6 && (r.Hours < 0 || eta < r.Hours) {
					r.Hours, r.Window, r.Forecast = eta, window, "本地快照"
				}
			}
		}
		if window == 6 {
			break
		}
		window = 6
	}
}
