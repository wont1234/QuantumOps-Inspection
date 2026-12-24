// Copyright (c) 2026 DYCloud J.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy of
// this software and associated documentation files (the "Software"), to deal in
// the Software without restriction, including without limitation the rights to
// use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of
// the Software, and to permit persons to whom the Software is furnished to do so,
// subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS
// FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR
// COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER
// IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN
// CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.

package server

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ydcloud-dy/opshub/pkg/alertrelay"
	"github.com/ydcloud-dy/opshub/plugins/monitor/model"
	"gorm.io/gorm"
)

type NodeWatcher struct {
	resourceCache sync.Map
	db            *gorm.DB
	dsHandler     *DataSourceHandler
	groups        []ClusterNodeGroup
	sampledAt     time.Time
	snapshotMu    sync.RWMutex
	stopChan      chan struct{}
	transitions   map[string]nodeTransition
	resources     map[string]time.Time
}
type nodeTransition struct {
	status      int
	first, last time.Time
	count       int
}

var (
	globalNodeWatcher     *NodeWatcher
	globalNodeWatcherOnce sync.Once
)

// StartNodeWatcher 启动集群节点状态监控与自动离线/恢复记录器
func StartNodeWatcher(db *gorm.DB, dsHandler *DataSourceHandler) *NodeWatcher {
	globalNodeWatcherOnce.Do(func() {
		// 启动前先防御性确保表结构存在
		if err := db.AutoMigrate(&model.NodeOfflineEvent{}); err != nil {
			fmt.Printf("[NodeWatcher] AutoMigrate monitor_node_offline_events failed: %v\n", err)
		} else {
			fmt.Printf("[NodeWatcher] AutoMigrate monitor_node_offline_events success\n")
		}

		globalNodeWatcher = &NodeWatcher{
			db:          db,
			dsHandler:   dsHandler,
			transitions: map[string]nodeTransition{},
			resources:   map[string]time.Time{},
			stopChan:    make(chan struct{}),
		}
		go globalNodeWatcher.run()
	})
	return globalNodeWatcher
}

func (w *NodeWatcher) run() {
	// 初次延迟 2 秒启动，确保数据库与数据源已初始化完毕
	time.Sleep(2 * time.Second)
	fmt.Println("[NodeWatcher] Background node health watcher started (interval: 30s)")

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	// 立即执行第一次探测
	w.checkAllNodes()

	for {
		select {
		case <-w.stopChan:
			fmt.Println("[NodeWatcher] Background node health watcher stopped")
			return
		case <-ticker.C:
			w.checkAllNodes()
		}
	}
}

// Stop 停止监控器
func (w *NodeWatcher) Stop() {
	if w.stopChan != nil {
		close(w.stopChan)
	}
}

type detectedNodeInfo struct {
	hasCPU, hasMemory   bool
	Usage               nodeReading
	Key, Aliases, Issue string
	Cluster             string
	NodeIP              string
	Instance            string
	Job                 string
	Status              int // 1 Ready, 0 NotReady, 2 未确认
	DataSourceID        uint
	Reason              string
	ReasonDetail        string
	ResourceOK          bool
	CPUPercent          float64
	MemoryPercent       float64
	AlertLevel          string // "normal", "warning", "critical"
}

func (w *NodeWatcher) checkAllNodes() {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	var dataSources []model.DataSource
	if err := w.db.WithContext(ctx).Where("enabled = ? AND (LOWER(type) = 'prometheus' OR LOWER(type) = 'victoriametrics' OR LOWER(type) LIKE '%prom%')", true).Find(&dataSources).Error; err != nil {
		fmt.Printf("[NodeWatcher] Failed to fetch Prometheus data sources: %v\n", err)
		return
	}
	sort.Slice(dataSources, func(i, j int) bool { return dataSources[i].ID < dataSources[j].ID })
	l, err := w.links(ctx)
	if err != nil {
		fmt.Println("[NodeWatcher] 集群关联读取失败")
		return
	}
	live := map[uint]bool{}
	for _, ds := range dataSources {
		live[ds.ID] = true
	}
	w.resourceCache.Range(func(k, _ any) bool {
		if !live[k.(uint)] {
			w.resourceCache.Delete(k)
		}
		return true
	})
	batches := make([]nodeBatch, len(dataSources))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i := range dataSources {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				batches[i].issue = "采样超时"
				return
			}
			defer func() { <-sem }()
			sub, stop := context.WithTimeout(ctx, 12*time.Second)
			defer stop()
			batches[i] = w.pollNodes(sub, &dataSources[i], l)
		}(i)
	}
	wg.Wait()
	now := time.Now()
	groups := make([]ClusterNodeGroup, len(batches))
	for i, b := range batches {
		g := ClusterNodeGroup{ClusterID: b.clusterID, Coverage: b.coverage, Cluster: getDSClusterDisplayName(&dataSources[i]), Issue: b.issue, Nodes: []NodeStatusDetail{}}
		for _, n := range b.nodes {
			g.Nodes = append(g.Nodes, NodeStatusDetail{Usage: n.Usage, Key: n.Key, Cluster: n.Cluster, NodeIP: n.NodeIP, Instance: n.Instance, Job: n.Job, Status: n.Status, Issue: n.Issue, Aliases: n.Aliases})
			if n.Status == 1 {
				g.OnlineCount++
			} else if n.Status == 0 {
				g.OfflineCount++
			}
		}
		groups[i] = g
	}
	w.snapshotMu.Lock()
	w.groups, w.sampledAt = groups, now
	w.snapshotMu.Unlock()
	for i, b := range batches {
		ds := &dataSources[i]
		alertrelay.ObserveInventory(w.db, ds.ID, nodeAlerts(ds, b), b.complete)
	}
	w.recordChanges(dataSources, batches, now)
}

func nodeAlerts(ds *model.DataSource, b nodeBatch) []alertrelay.Sample {
	health := alertrelay.Sample{Identity: "collection", Kind: "采集", Cluster: getDSClusterDisplayName(ds), Detail: "节点采集链路已恢复"}
	if b.outage {
		health.Level, health.Detail, health.DelaySeconds = 2, b.issue, 900
		if b.detail != "" {
			health.Detail = b.detail
		}
		if !b.complete {
			health.Level, health.DelaySeconds = 3, 300
		}
	} else if b.issue == "采样超时" || b.issue == "API 节点清单为空" {
		health.Hold = true
	}
	if b.reused && b.complete {
		health.Skip = true
	}
	samples := []alertrelay.Sample{health}
	for _, n := range b.nodes {
		label := n.NodeIP
		if n.Aliases != "" {
			label = n.Aliases
		}
		s := alertrelay.Sample{Identity: n.Key, Cluster: n.Cluster, Kind: "Node", Detail: "节点 " + label, Hold: n.Status == 2}
		if n.Status == 0 {
			s.Level = 3
			if n.Instance != n.NodeIP {
				s.Detail += " · " + n.Instance
			}
			s.Detail += "\n状态 " + n.Reason + " · " + n.ReasonDetail
		}
		samples = append(samples, s)
		s.Kind = "CPU/内存"
		s.Skip = b.reused && n.Status == 1
		s.PolicyVersion = n.Usage.policy()
		s.Level = 0
		s.Hold = (n.Status == 0 || n.Status == 2 && ds.RegisteredClusterID != nil) || !n.ResourceOK && n.AlertLevel != "critical"
		s.Detail = label + " · " + n.Usage.description(n)
		if n.AlertLevel == "critical" {
			s.Level = 2
		}
		samples = append(samples, s)
	}
	return samples
}

func (t *nodeTransition) confirm(status int, now time.Time) bool {
	if t.count == 0 || t.status != status || now.Sub(t.last) > 75*time.Second {
		*t = nodeTransition{status: status, first: now}
	}
	t.last = now
	t.count++
	return t.count >= 2 && (status == 1 || now.Sub(t.first) >= 60*time.Second)
}

// 仅记录确认后的状态变化。重启后复用未结束的事件，删除和旧版 IP 事件只结案。
func (w *NodeWatcher) recordChanges(sources []model.DataSource, batches []nodeBatch, now time.Time) {
	var events []model.NodeOfflineEvent
	if err := w.db.Where("event_type = ? AND ended_at IS NULL", "offline").Find(&events).Error; err != nil {
		return
	}
	open := map[string]model.NodeOfflineEvent{}
	active := map[string]bool{}
	complete := map[uint]bool{}
	for i, b := range batches {
		complete[sources[i].ID] = b.complete
		for _, n := range b.nodes {
			active[n.Key] = true
		}
	}
	for _, e := range events {
		if e.NodeKey == "" || complete[e.DataSourceID] && !active[e.NodeKey] {
			w.closeEvent(e, now)
			continue
		}
		open[e.NodeKey] = e
	}
	next := map[string]nodeTransition{}
	var changes, high int
	for _, b := range batches {
		for _, n := range b.nodes {
			if n.Status == 2 {
				continue
			}
			if n.Status == 1 && n.AlertLevel != "normal" && !b.reused {
				if now.Sub(w.resources[n.Key]) >= 30*time.Minute {
					w.resources[n.Key] = now
					high++
				}
			} else if n.ResourceOK && !b.reused {
				delete(w.resources, n.Key)
			}
			e, wasOffline := open[n.Key]
			if (n.Status == 0) == wasOffline {
				continue
			}
			t := w.transitions[n.Key]
			if !t.confirm(n.Status, now) {
				next[n.Key] = t
				continue
			}
			if wasOffline && !w.closeEvent(e, now) {
				continue
			}
			ev := model.NodeOfflineEvent{NodeKey: n.Key, DataSourceID: n.DataSourceID, Cluster: n.Cluster, NodeIP: n.NodeIP, Instance: n.Instance, Job: n.Job, EventType: "offline", Reason: n.Reason, ReasonDetail: n.ReasonDetail, StartedAt: t.first}
			if wasOffline {
				ev.EventType, ev.Reason, ev.ReasonDetail = "recovered", "NodeReady", "节点已恢复就绪"
				ev.StartedAt = now
				ev.DurationSeconds = int64(now.Sub(e.StartedAt).Seconds())
			}
			if w.db.Create(&ev).Error == nil {
				changes++
			}
		}
	}
	w.transitions = next
	for k, at := range w.resources {
		if now.Sub(at) > 30*time.Minute {
			delete(w.resources, k)
		}
	}
	if changes+high > 0 {
		BroadcastAlertWS(gin.H{"type": "node_batch", "changes": changes, "resources": high})
	}
}

func (w *NodeWatcher) closeEvent(e model.NodeOfflineEvent, now time.Time) bool {
	result := w.db.Model(&e).Where("ended_at IS NULL").Updates(map[string]interface{}{"ended_at": now, "duration_seconds": int64(now.Sub(e.StartedAt).Seconds())})
	return result.Error == nil && result.RowsAffected == 1
}

func formatDurationSeconds(sec int64) string {
	if sec <= 0 {
		return "小于 30 秒"
	}
	if sec < 60 {
		return fmt.Sprintf("%d 秒", sec)
	}
	if sec < 3600 {
		return fmt.Sprintf("%d 分 %d 秒", sec/60, sec%60)
	}
	hours := sec / 3600
	mins := (sec % 3600) / 60
	return fmt.Sprintf("%d 小时 %d 分", hours, mins)
}
