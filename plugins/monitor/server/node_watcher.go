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
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ydcloud-dy/opshub/pkg/alertrelay"
	"github.com/ydcloud-dy/opshub/plugins/monitor/model"
	"gorm.io/gorm"
)

type nodeAlertRecord struct {
	alertLevel string
	lastSentAt time.Time
}

type NodeWatcher struct {
	db            *gorm.DB
	dsHandler     *DataSourceHandler
	lastSnapshot  map[string]int             // key: cluster|nodeIP -> status (1: online, 0: offline)
	alertHistory  map[string]nodeAlertRecord // key: cluster|nodeIP -> alert record (for deduplication & cooldown)
	missingCount  map[string]int             // key: cluster|nodeIP -> 连续从指标中缺失的轮数（差集离线检测）
	nodeDS        map[string]uint            // key: cluster|nodeIP -> 最近发现该节点的数据源ID（数据源故障时跳过缺失判定）
	snapshotMu    sync.RWMutex
	isInitialized bool
	stopChan      chan struct{}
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
			db:           db,
			dsHandler:    dsHandler,
			lastSnapshot: make(map[string]int),
			alertHistory: make(map[string]nodeAlertRecord),
			missingCount: make(map[string]int),
			nodeDS:       make(map[string]uint),
			stopChan:     make(chan struct{}),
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
	Cluster       string
	NodeIP        string
	Instance      string
	Job           string
	Status        int // 1: online, 0: offline
	DataSourceID  uint
	Reason        string
	ReasonDetail  string
	ResourceOK    bool
	CPUPercent    float64
	MemoryPercent float64
	AlertLevel    string // "normal", "warning", "critical"
}

func (w *NodeWatcher) checkAllNodes() {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	var dataSources []model.DataSource
	if err := w.db.WithContext(ctx).Where("enabled = ? AND (LOWER(type) = 'prometheus' OR LOWER(type) = 'victoriametrics' OR LOWER(type) LIKE '%prom%')", true).Find(&dataSources).Error; err != nil {
		fmt.Printf("[NodeWatcher] Failed to fetch Prometheus data sources: %v\n", err)
		return
	}
	if len(dataSources) == 0 {
		return
	}

	currentNodeMap := make(map[string]detectedNodeInfo)
	enabledDS := make(map[uint]bool)
	for _, ds := range dataSources {
		enabledDS[ds.ID] = true
	}
	failedDS := make(map[uint]bool) // 本轮查询完全失败的数据源（其节点不参与缺失判定，防止 Prometheus 故障引发全员误报）
	var wg sync.WaitGroup
	var mu sync.Mutex
	sem := make(chan struct{}, 8)

	for _, ds := range dataSources {
		wg.Add(1)
		go func(targetDS model.DataSource) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			dsCtx, dsCancel := context.WithTimeout(ctx, 6*time.Second)
			defer dsCancel()

			nodes, queryOK := w.inspectDataSourceNodes(dsCtx, &targetDS)
			mu.Lock()
			if !queryOK {
				failedDS[targetDS.ID] = true
			}
			for _, n := range nodes {
				key := fmt.Sprintf("%s|%s", n.Cluster, n.NodeIP)
				currentNodeMap[key] = n
				w.nodeDS[key] = targetDS.ID
			}
			mu.Unlock()
		}(ds)
	}

	wg.Wait()

	defer w.relayNodes(currentNodeMap)
	w.snapshotMu.Lock()
	defer w.snapshotMu.Unlock()

	now := time.Now()

	// 首次初始化处理：
	if !w.isInitialized {
		fmt.Printf("[NodeWatcher] Baseline initialized with %d nodes\n", len(currentNodeMap))
		for key, current := range currentNodeMap {
			w.lastSnapshot[key] = current.Status
			// 如果首次启动时就已经存在离线节点，检查数据库中是否有活跃离线记录，没有则补建并广播
			if current.Status == 0 {
				var count int64
				_ = w.db.Model(&model.NodeOfflineEvent{}).
					Where("cluster = ? AND node_ip = ? AND event_type = 'offline' AND ended_at IS NULL", current.Cluster, current.NodeIP).
					Count(&count).Error
				if count == 0 {
					fmt.Printf("[NodeWatcher] Detected active offline node during startup: %s (%s), recording event\n", current.NodeIP, current.Cluster)
					w.recordOfflineEvent(current, now)
				}
			}
		}
		w.isInitialized = true
		return
	}

	// 周期比对快照检查状态变更
	for key, current := range currentNodeMap {
		lastStatus, exists := w.lastSnapshot[key]
		if !exists {
			// 新发现的节点
			w.lastSnapshot[key] = current.Status
			if current.Status == 0 {
				fmt.Printf("[NodeWatcher] Newly discovered offline node: %s (%s)\n", current.NodeIP, current.Cluster)
				w.recordOfflineEvent(current, now)
			}
			continue
		}

		if lastStatus == 1 && current.Status == 0 {
			// 1 -> 0 发生离线
			w.lastSnapshot[key] = 0
			fmt.Printf("[NodeWatcher] Node went OFFLINE: %s (%s), reason: %s\n", current.NodeIP, current.Cluster, current.Reason)
			w.recordOfflineEvent(current, now)
		} else if lastStatus == 0 && current.Status == 1 {
			// 0 -> 1 恢复上线
			w.lastSnapshot[key] = 1
			fmt.Printf("[NodeWatcher] Node RECOVERED: %s (%s)\n", current.NodeIP, current.Cluster)
			w.recordRecoveryEvent(current, now)
		}

		// 资源水位梯度告警检测与实时 WebSocket 广播 (≥75% 警告, ≥85% 严重，含 30 分钟防抖与状态机流转控制)
		alertKey := fmt.Sprintf("%s|%s", current.Cluster, current.NodeIP)
		// 注意：外层已持有 snapshotMu，禁止在此重复加锁（sync.Mutex 不可重入，曾导致 watcher 第二轮即死锁、全部告警静默）
		lastRecord, hasLast := w.alertHistory[alertKey]
		shouldBroadcast := false

		if current.AlertLevel == "critical" || current.AlertLevel == "warning" {
			// 仅在首次告警、告警等级发生流转变化（例如 warning -> critical 升级，或降级）、或者静默超 30 分钟仍未恢复时广播
			if !hasLast || lastRecord.alertLevel != current.AlertLevel || time.Since(lastRecord.lastSentAt) >= 30*time.Minute {
				shouldBroadcast = true
				w.alertHistory[alertKey] = nodeAlertRecord{
					alertLevel: current.AlertLevel,
					lastSentAt: now,
				}
			}
		} else {
			// 若节点已恢复 normal，且之前存在高载告警记录，则移除告警记录避免持续抑制
			if hasLast && lastRecord.alertLevel != "normal" {
				delete(w.alertHistory, alertKey)
			}
		}

		if shouldBroadcast {
			BroadcastAlertWS(gin.H{
				"type":          "node_resource_alert",
				"cluster":       current.Cluster,
				"nodeIP":        current.NodeIP,
				"instance":      current.Instance,
				"cpuPercent":    current.CPUPercent,
				"memoryPercent": current.MemoryPercent,
				"alertLevel":    current.AlertLevel,
				"message":       fmt.Sprintf("集群 [%s] 节点 [%s] 资源超限！CPU: %.1f%%, 内存: %.1f%% (告警等级: %s)", current.Cluster, current.NodeIP, current.CPUPercent, current.MemoryPercent, current.AlertLevel),
				"timestamp":     now.Unix(),
			})
		}
	}

	// 差集缺失检测：节点从指标中消失（关机/断网/exporter 挂掉/kube-state-metrics Ready series 消失）
	// 上轮在线但本轮缺失，且连续 2 轮缺失（约 60s，防单轮查询抖动误判）才判定离线；
	// 所属数据源本轮整体失败的节点跳过，避免 Prometheus 故障导致全员误报。
	for key, lastStatus := range w.lastSnapshot {
		if _, present := currentNodeMap[key]; present {
			w.missingCount[key] = 0
			continue
		}
		if dsID, ok := w.nodeDS[key]; ok && (failedDS[dsID] || !enabledDS[dsID]) {
			continue
		}
		w.missingCount[key]++
		if w.missingCount[key] >= 2 {
			if parts := strings.SplitN(key, "|", 2); len(parts) == 2 {
				currentNodeMap[key] = detectedNodeInfo{Cluster: parts[0], NodeIP: parts[1], DataSourceID: w.nodeDS[key], Reason: "MetricsLost", ReasonDetail: "节点指标连续缺失，请检查采集链路与节点心跳"}
			}
		}
		if lastStatus == 1 && w.missingCount[key] >= 2 {
			parts := strings.SplitN(key, "|", 2)
			if len(parts) != 2 {
				continue
			}
			w.lastSnapshot[key] = 0
			fmt.Printf("[NodeWatcher] Node metrics LOST for 2 consecutive rounds, marking OFFLINE: %s (%s)\n", parts[1], parts[0])
			w.recordOfflineEvent(detectedNodeInfo{
				Cluster:      parts[0],
				NodeIP:       parts[1],
				Status:       0,
				DataSourceID: w.nodeDS[key],
				Reason:       "MetricsLost",
				ReasonDetail: "节点指标连续缺失（可能关机、断网、kubelet 或 exporter 异常）",
			}, now)
		}
	}
}

func (w *NodeWatcher) relayNodes(nodes map[string]detectedNodeInfo) {
	samples := make([]alertrelay.Sample, 0, len(nodes)*2)
	for _, n := range nodes {
		key := fmt.Sprintf("%d/%s/%s", n.DataSourceID, n.Cluster, n.NodeIP)
		s := alertrelay.Sample{Identity: key, Cluster: n.Cluster, Kind: "Node", Detail: "节点 " + n.NodeIP}
		if n.Status == 0 {
			s.Level = 3
			if n.Instance != "" && n.Instance != n.NodeIP {
				s.Detail += " · " + n.Instance
			}
			s.Detail += "\n状态 " + n.Reason + " · " + n.ReasonDetail
		}
		samples = append(samples, s)
		if n.Status == 1 && (n.ResourceOK || n.AlertLevel == "critical") {
			s.Kind = "CPU/内存"
			s.Detail = fmt.Sprintf("%s CPU %.1f%% 内存 %.1f%%", n.NodeIP, n.CPUPercent, n.MemoryPercent)
			if n.AlertLevel == "critical" {
				s.Level = 2
			}
			samples = append(samples, s)
		}
	}
	alertrelay.Observe(w.db, "nodes", samples)
}

// inspectDataSourceNodes 查询数据源节点并判断离线原因
func (w *NodeWatcher) inspectDataSourceNodes(ctx context.Context, ds *model.DataSource) ([]detectedNodeInfo, bool) {
	clusterName := getDSClusterDisplayName(ds)

	// 1. 查询 conditions 异常指标 (DiskPressure / MemoryPressure / PIDPressure / NetworkUnavailable)
	conditionReasons := make(map[string]string) // IP -> 异常原因
	condResp, _, err := w.dsHandler.doDataSourceRequest(ctx, ds, http.MethodGet, "/api/v1/query", map[string]string{
		"query": `kube_node_status_condition{status="true",condition=~"DiskPressure|MemoryPressure|PIDPressure|NetworkUnavailable"} == 1`,
	}, nil)
	if err == nil {
		for _, series := range extractPromSeriesFromResponse(condResp) {
			nodeName := series.metric["node"]
			if nodeName == "" {
				nodeName = series.metric["kubernetes_node"]
			}
			if nodeName == "" {
				nodeName = series.metric["instance"]
			}
			ip := extractBareIP(nodeName)
			cond := series.metric["condition"]
			if ip != "" && cond != "" {
				conditionReasons[ip] = mapConditionToReason(cond)
			}
		}
	}

	// 2. 查询各节点当前 CPU 使用率 (若有 Prometheus / NodeExporter 指标)
	cpuUsageMap := make(map[string]float64)
	if cpuResp, _, err := w.dsHandler.doDataSourceRequest(ctx, ds, http.MethodGet, "/api/v1/query", map[string]string{
		"query": `(1 - (avg by (instance, node) (rate(node_cpu_seconds_total{mode="idle"}[2m])))) * 100`,
	}, nil); err == nil {
		for _, s := range extractPromSeriesFromResponse(cpuResp) {
			target := s.metric["node"]
			if target == "" {
				target = s.metric["instance"]
			}
			ip := extractBareIP(target)
			if ip != "" && s.value >= 0 {
				cpuUsageMap[ip] = s.value
			}
		}
	}

	// 3. 查询各节点当前内存使用率 (若有 Prometheus / NodeExporter 指标)
	memUsageMap := make(map[string]float64)
	if memResp, _, err := w.dsHandler.doDataSourceRequest(ctx, ds, http.MethodGet, "/api/v1/query", map[string]string{
		"query": `(1 - (node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes)) * 100`,
	}, nil); err == nil {
		for _, s := range extractPromSeriesFromResponse(memResp) {
			target := s.metric["node"]
			if target == "" {
				target = s.metric["instance"]
			}
			ip := extractBareIP(target)
			if ip != "" && s.value >= 0 {
				memUsageMap[ip] = s.value
			}
		}
	}

	// 4. 查询节点 Ready 状态 (Ready=1为在线, 0为离线)
	var nodes []detectedNodeInfo
	queries := []struct {
		query       string
		isK8sStatus bool
		isBareUp    bool
	}{
		{query: `kube_node_status_condition{condition="Ready",status="true"}`, isK8sStatus: true, isBareUp: false},
		{query: "kube_node_info", isK8sStatus: false, isBareUp: false},
		{query: "node_uname_info", isK8sStatus: false, isBareUp: false},
		{query: `up{job=~".*node.*|.*exporter.*|.*kubelet.*"}`, isK8sStatus: false, isBareUp: false},
		{query: `up`, isK8sStatus: false, isBareUp: true},
	}

	anyQueryOK := false
	for _, qPlan := range queries {
		resp, _, err := w.dsHandler.doDataSourceRequest(ctx, ds, http.MethodGet, "/api/v1/query", map[string]string{"query": qPlan.query}, nil)
		if err != nil {
			continue
		}
		anyQueryOK = true

		seriesList := extractPromSeriesFromResponse(resp)
		if len(seriesList) == 0 {
			continue
		}

		tempMap := make(map[string]detectedNodeInfo)
		for _, series := range seriesList {
			metric := series.metric
			rawVal := series.value
			jobName := strings.ToLower(metric["job"])

			if qPlan.isBareUp && isNonNodeJobName(jobName) {
				continue
			}

			status := 1
			if qPlan.isK8sStatus {
				if rawVal == 0 {
					status = 0
				}
			} else if rawVal == 0 {
				status = 0
			}

			rawInstance := metric["node"]
			if rawInstance == "" {
				rawInstance = metric["kubernetes_node"]
			}
			if rawInstance == "" {
				rawInstance = metric["instance"]
			}
			if rawInstance == "" {
				rawInstance = metric["hostname"]
			}

			nodeIP := extractBareIP(rawInstance)
			if nodeIP == "" || nodeIP == "unknown" {
				continue
			}

			reason := "TargetDown"
			reasonDetail := "Prometheus 目标不可用，请核对采集端点"
			if status == 0 {
				if qPlan.isK8sStatus && (metric["node"] != "" || metric["kubernetes_node"] != "") {
					reason = "NodeNotReady"
					reasonDetail = "Prometheus 显示 Ready 非正常（False 或 Unknown）"
				}
				if condReason, ok := conditionReasons[nodeIP]; ok {
					reasonDetail += " · " + condReason
				}
			} else {
				reason = "Ready"
				reasonDetail = "节点正常就绪运行"
			}

			displayJob := metric["job"]
			if displayJob == "" {
				if qPlan.isK8sStatus {
					displayJob = "kube-state-metrics"
				} else {
					displayJob = "node-exporter"
				}
			}

			cpuVal, cpuOK := cpuUsageMap[nodeIP]
			memVal, memOK := memUsageMap[nodeIP]
			alertLevel := "normal"
			if cpuVal >= 85.0 || memVal >= 85.0 {
				alertLevel = "critical"
			} else if cpuVal >= 75.0 || memVal >= 75.0 {
				alertLevel = "warning"
			}

			key := fmt.Sprintf("%s|%s", clusterName, nodeIP)
			if existing, ok := tempMap[key]; !ok || status == 1 || existing.Status == 0 {
				tempMap[key] = detectedNodeInfo{
					Cluster:      clusterName,
					NodeIP:       nodeIP,
					Instance:     rawInstance,
					Job:          displayJob,
					Status:       status,
					DataSourceID: ds.ID,
					Reason:       reason,
					ReasonDetail: reasonDetail,
					ResourceOK:   cpuOK && memOK, CPUPercent: cpuVal,
					MemoryPercent: memVal,
					AlertLevel:    alertLevel,
				}
			}
		}

		for _, n := range tempMap {
			nodes = append(nodes, n)
		}

		if len(nodes) > 0 {
			break
		}
	}

	if ds.RegisteredClusterID != nil {
		w.enrichNotReady(ctx, *ds.RegisteredClusterID, nodes)
	}
	return nodes, anyQueryOK
}

func mapConditionToReason(cond string) string {
	switch cond {
	case "DiskPressure":
		return "DiskPressure(磁盘空间不足)"
	case "MemoryPressure":
		return "MemoryPressure(内存压力过高)"
	case "PIDPressure":
		return "PIDPressure(进程数超限)"
	case "NetworkUnavailable":
		return "NetworkUnavailable(网络不可达)"
	default:
		return cond
	}
}

// recordOfflineEvent 记录离线事件落库并发送 WS 广播
func (w *NodeWatcher) recordOfflineEvent(node detectedNodeInfo, startedAt time.Time) {
	// 确保表存在
	_ = w.db.AutoMigrate(&model.NodeOfflineEvent{})

	event := model.NodeOfflineEvent{
		DataSourceID: node.DataSourceID,
		Cluster:      node.Cluster,
		NodeIP:       node.NodeIP,
		Instance:     node.Instance,
		Job:          node.Job,
		EventType:    "offline",
		Reason:       node.Reason,
		ReasonDetail: node.ReasonDetail,
		StartedAt:    startedAt,
	}

	if err := w.db.Create(&event).Error; err != nil {
		fmt.Printf("[NodeWatcher] Failed to insert offline event: %v\n", err)
	}

	// 实时 WebSocket 广播
	BroadcastAlertWS(gin.H{
		"type":         "node_status",
		"eventId":      event.ID,
		"cluster":      node.Cluster,
		"nodeIP":       node.NodeIP,
		"instance":     node.Instance,
		"status":       0,
		"eventType":    "offline",
		"reason":       node.Reason,
		"reasonDetail": node.ReasonDetail,
		"startedAt":    startedAt.Format("2006-01-02 15:04:05"),
		"message":      fmt.Sprintf("集群 [%s] 节点 [%s] 发生离线！原因：%s", node.Cluster, node.NodeIP, node.Reason),
	})
}

// recordRecoveryEvent 记录恢复事件落库并发送 WS 广播
func (w *NodeWatcher) recordRecoveryEvent(node detectedNodeInfo, endedAt time.Time) {
	_ = w.db.AutoMigrate(&model.NodeOfflineEvent{})

	// 查找该节点未结束的离线记录并回填
	var lastOffline model.NodeOfflineEvent
	var durationSec int64 = 0
	if err := w.db.Where("cluster = ? AND node_ip = ? AND event_type = 'offline' AND ended_at IS NULL", node.Cluster, node.NodeIP).Order("started_at desc").First(&lastOffline).Error; err == nil {
		durationSec = int64(endedAt.Sub(lastOffline.StartedAt).Seconds())
		if durationSec < 0 {
			durationSec = 0
		}
		_ = w.db.Model(&lastOffline).Updates(map[string]interface{}{
			"ended_at":         endedAt,
			"duration_seconds": durationSec,
		}).Error
	}

	recoveryEvent := model.NodeOfflineEvent{
		DataSourceID:    node.DataSourceID,
		Cluster:         node.Cluster,
		NodeIP:          node.NodeIP,
		Instance:        node.Instance,
		Job:             node.Job,
		EventType:       "recovered",
		Reason:          "NodeReady",
		ReasonDetail:    "节点已恢复正常就绪状态",
		StartedAt:       endedAt,
		DurationSeconds: durationSec,
	}
	if err := w.db.Create(&recoveryEvent).Error; err != nil {
		fmt.Printf("[NodeWatcher] Failed to insert recovery event: %v\n", err)
	}

	durationText := formatDurationSeconds(durationSec)

	// 实时 WebSocket 广播
	BroadcastAlertWS(gin.H{
		"type":            "node_status",
		"eventId":         recoveryEvent.ID,
		"cluster":         node.Cluster,
		"nodeIP":          node.NodeIP,
		"instance":        node.Instance,
		"status":          1,
		"eventType":       "recovered",
		"reason":          "NodeReady(已恢复就绪)",
		"startedAt":       endedAt.Format("2006-01-02 15:04:05"),
		"durationSeconds": durationSec,
		"durationText":    durationText,
		"message":         fmt.Sprintf("集群 [%s] 节点 [%s] 已恢复正常运行（离线持续：%s）", node.Cluster, node.NodeIP, durationText),
	})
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
