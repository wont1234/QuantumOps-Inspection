package service

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/ydcloud-dy/opshub/pkg/alertrelay"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// 每个集群只保留最近一次采集，发布后不再修改。各浏览器共享，不触发实时查询。
type capacityCache struct{ sync.Map }

type capacitySnapshot struct {
	source uint
	origin string
	at     time.Time
	issue  string
	rows   []CapacityRow
}

type CapacityRow struct {
	Category       string        `json:"category"`
	SeverePct      int           `json:"severePct"`
	Trigger        string        `json:"trigger,omitempty"`
	Delay          int           `json:"delay"`
	ClusterID      uint          `json:"clusterId"`
	Node           string        `json:"node,omitempty"`
	Expand         *bool         `json:"expand,omitempty"`
	Events         []VolumeEvent `json:"events,omitempty"`
	trace          []volumePoint
	measured       int64
	needsLocal     bool
	Forecast       string `json:"forecast,omitempty"`
	Instance       string `json:"instance"`
	InstanceSource string `json:"instanceSource"`
	ResourceName   string `json:"resourceName"`
	Workload       string `json:"workload"`
	Driver         string `json:"driver"`
	StorageKind    string `json:"storageKind"`
	fallback       bool
	State          string `json:"state"`
	Reason         string `json:"reason,omitempty"`
	PV             string `json:"pv"`
	Requested      int64  `json:"requested"`
	CreatedAt      int64  `json:"createdAt"`
	LastActive     int64  `json:"lastActive"`
	IdleSince      int64  `json:"idleSince"`
	uid            string
	targets        map[string]string
	MissingReason  string `json:"missingReason,omitempty"`
	created        time.Time
	Source         string  `json:"source"`
	Cluster        string  `json:"cluster"`
	Namespace      string  `json:"namespace"`
	Claim          string  `json:"claim"`
	Class          string  `json:"class"`
	Engine         string  `json:"engine"`
	Pod            string  `json:"pod"`
	Size           float64 `json:"size"`
	Free           float64 `json:"free"`
	UsedPct        float64 `json:"usedPct"`
	InodePct       float64 `json:"inodePct"`
	Hours          float64 `json:"hours"`
	Window         int     `json:"window"`
	Level          int     `json:"level"`
}

type CapacityCluster struct {
	Local        int    `json:"local"`
	Warming      int    `json:"warming"`
	Supplemented int    `json:"supplemented"`
	Disabled     bool   `json:"disabled,omitempty"`
	Alias        string `json:"alias,omitempty"`
	capacityCounts
	Origin  string `json:"origin"`
	ID      uint   `json:"id"`
	Name    string `json:"name"`
	At      int64  `json:"at"`
	Issue   string `json:"issue"`
	Missing int    `json:"missing"`
	Total   int    `json:"total"`
}

type CapacityPage struct {
	Trend [][2]float64 `json:"trend,omitempty"`
	capacityCounts
	Clusters []CapacityCluster `json:"clusters"`
	Rows     []CapacityRow     `json:"rows"`
	Total    int               `json:"total"`
	Risk     int               `json:"risk"`
	Critical int               `json:"critical"`
	Missing  int               `json:"missing"`
	Matches  int               `json:"matches"`
}

var autoCapacity = regexp.MustCompile(`(?i)中间件|middleware|dbs|devops|devpos`)

func capacityEnabled(c models.Cluster) bool {
	var cfg model.ClusterInspectionConfig
	if c.InspectionConfig != nil {
		_ = json.Unmarshal([]byte(*c.InspectionConfig), &cfg)
	}
	switch cfg.CapacityMode {
	case "on":
		return true
	case "off":
		return false
	}
	return autoCapacity.MatchString(c.Name + " " + c.Alias)
}

func (s *InspectionService) capacityClusters(ctx context.Context, includeDisabled bool) ([]models.Cluster, map[uint]int, error) {
	var all []models.Cluster
	err := s.db.WithContext(ctx).Select("id", "name", "alias", "monitor_datasource_id", "inspection_config").Order("name").Find(&all).Error
	counts := map[uint]int{}
	var targets []models.Cluster
	for _, c := range all {
		if c.MonitorDatasourceID != nil {
			counts[*c.MonitorDatasourceID]++
		}
		if includeDisabled || capacityEnabled(c) {
			targets = append(targets, c)
		}
	}
	return targets, counts, err
}

func (s *InspectionService) capacityLoop(ctx context.Context) {
	if err := s.db.WithContext(ctx).AutoMigrate(&volumeHistory{}); err != nil {
		fmt.Println("[capacity] 本地历史表初始化失败", err)
	} else {
		s.historyReady = true
	}
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		s.collectCapacity(ctx)
		if s.historyReady {
			s.db.WithContext(ctx).Where("sample_at < ?", time.Now().Add(-7*24*time.Hour).Unix()).Delete(&volumeHistory{})
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func capacitySource(c models.Cluster, counts map[uint]int) uint {
	if c.MonitorDatasourceID != nil && counts[*c.MonitorDatasourceID] == 1 {
		return *c.MonitorDatasourceID
	}
	return 0
}

func (s *InspectionService) collectCapacity(ctx context.Context) {
	targets, counts, err := s.capacityClusters(ctx, false)
	if err != nil {
		return
	}
	policy, policyErr := alertrelay.LoadVolumePolicy(ctx, s.db)
	if policyErr != nil {
		policy = alertrelay.DefaultVolumePolicy()
	}
	active := map[uint]bool{}
	slots := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for _, c := range targets {
		active[c.ID] = true
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return
		}
		wg.Add(1)
		go func(c models.Cluster) {
			defer wg.Done()
			defer func() { <-slots }()
			scoped, cancel := context.WithTimeout(ctx, 35*time.Second)
			defer cancel()
			source := capacitySource(c, counts)
			snap := s.readCapacity(scoped, c, source, policy)
			snap.source = source
			snap.at = time.Now()
			if ctx.Err() == nil {
				raw, _ := s.capacity.Load(c.ID)
				prior, _ := raw.(capacitySnapshot)
				if prior.source != source {
					prior = capacitySnapshot{}
				}
				if policyErr != nil {
					snap.issue += " 容量策略读取失败，本轮使用默认值展示并暂停新告警"
				}
				trackCapacity(snap.at, snap.rows, prior)
				s.capacity.Store(c.ID, snap)
				if policyErr == nil {
					s.relayCapacity(c.ID, snap.rows, policy)
				}
			}
		}(c)
	}
	wg.Wait()
	s.capacity.Range(func(key, value any) bool {
		if !active[key.(uint)] {
			s.capacity.Delete(key)
		}
		return true
	})
}

// 保留原始指标名，按命名空间和卷名合并重复抓取。历史查询仅取两个时间点。
const currentCapacityQuery = `{__name__=~"kubelet_volume_stats_(available_bytes|capacity_bytes|inodes|inodes_free)|kube_pod_spec_volumes_persistentvolumeclaims_info",persistentvolumeclaim!=""}`
const pastCapacityQuery = `{__name__=~"kubelet_volume_stats_(available_bytes|capacity_bytes)",persistentvolumeclaim!=""} offset `

type volumeStats struct {
	values map[string]float64
	pod    string
}

func indexVolumes(samples []promSample) map[string]*volumeStats {
	out := map[string]*volumeStats{}
	for _, sm := range samples {
		m, v := sm.Metric, sm.Value
		if m["namespace"] == "" || m["persistentvolumeclaim"] == "" || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			continue
		}
		key := m["namespace"] + "/" + m["persistentvolumeclaim"]
		stat := out[key]
		if stat == nil {
			stat = &volumeStats{values: map[string]float64{}}
			out[key] = stat
		}
		if m["__name__"] == "kube_pod_spec_volumes_persistentvolumeclaims_info" {
			if v > 0 && (stat.pod == "" || m["pod"] < stat.pod) {
				stat.pod = m["pod"]
			}
			continue
		}
		k := strings.TrimPrefix(m["__name__"], "kubelet_volume_stats_")
		if old, ok := stat.values[k]; !ok || v < old {
			stat.values[k] = v
		}
	}
	return out
}

func (v *volumeStats) ratio(total, free string) float64 {
	if v == nil {
		return -1
	}
	n := v.values[total]
	f, ok := v.values[free]
	if !ok || n <= 0 || f > n {
		return -1
	}
	return 100 * ((n - f) / n)
}

var pgName = regexp.MustCompile(`(^|[-_. /])pg([-_. /]|$)`)

func capacityEngine(p *v1.PersistentVolumeClaim, pod string) string {
	return detectVolumeEngine(volumeLabels(p.Labels).component, pod, p.Labels["app.kubernetes.io/instance"], p.Name)
}

func detectVolumeEngine(hints ...string) string {
	for _, hint := range hints {
		text := strings.ToLower(hint)
		for _, kind := range []string{"Kingbase", "MySQL", "Postgres", "Redis", "Kafka", "Elasticsearch", "MongoDB", "RabbitMQ", "RocketMQ", "ZooKeeper", "Nacos", "Prometheus", "Grafana", "Harbor", "Jenkins", "GitLab", "Nexus", "MinIO"} {
			if strings.Contains(text, strings.ToLower(kind)) {
				return kind
			}
		}
		if pgName.MatchString(text) || strings.HasPrefix(text, "pgdata-") {
			return "Postgres"
		}
	}
	return "其他"
}

func capacityRow(p *v1.PersistentVolumeClaim, now *volumeStats, history map[int]*volumeStats, at time.Time) CapacityRow {
	r := CapacityRow{created: p.CreationTimestamp.Time, Namespace: p.Namespace, Claim: p.Name, Hours: -1, UsedPct: now.ratio("capacity_bytes", "available_bytes"), InodePct: now.ratio("inodes", "inodes_free")}
	if p.Spec.StorageClassName != nil {
		r.Class = *p.Spec.StorageClassName
	}
	if now != nil {
		r.Pod = now.pod
	}
	r.Engine = capacityEngine(p, r.Pod)
	if r.UsedPct >= 0 {
		r.Source = "Prometheus"
		r.Size = now.values["capacity_bytes"]
		r.Free = now.values["available_bytes"]
		for hours, prev := range history {
			// 排除新建卷、扩容跨窗、历史缺失和空间释放。
			if prev.ratio("capacity_bytes", "available_bytes") < 0 || prev.values["capacity_bytes"] != r.Size || at.Sub(p.CreationTimestamp.Time) < time.Duration(hours)*time.Hour {
				continue
			}
			delta := prev.values["available_bytes"] - r.Free
			if delta <= 0 {
				continue
			}
			eta := r.Free * float64(hours) / delta
			if eta < 1e6 && (r.Hours < 0 || eta < r.Hours || (eta == r.Hours && hours > r.Window)) {
				r.Hours = eta
				r.Window = hours
			}
		}
		if r.Free == 0 {
			r.Window = 0
			r.Hours = 0
		}
	}
	return r
}

func (s *InspectionService) relayCapacity(id uint, rows []CapacityRow, policy alertrelay.VolumePolicy) {
	samples := make([]alertrelay.Sample, 0, len(rows))
	for _, r := range rows {
		if r.State != "active" || r.specialStorage() || r.UsedPct < 0 && r.Level == 0 {
			continue
		}
		samples = append(samples, r.volumeSample(policy))
	}
	alertrelay.Observe(s.db, fmt.Sprintf("pvc-%d", id), samples)
}

func (s *InspectionService) readCapacity(ctx context.Context, c models.Cluster, id uint, policy alertrelay.VolumePolicy) capacitySnapshot {
	client, err := s.clusterService.GetCachedClientset(ctx, c.ID)
	if err != nil {
		return capacitySnapshot{issue: "集群连接失败"}
	}
	var rows []CapacityRow
	origin := "已关联 Prometheus"
	issue := ""
	var query capacityQuery = func(sub context.Context, q string) ([]promSample, error) { return s.queryPromQL(sub, id, q) }
	if id == 0 {
		origin = "集群内 Prometheus"
		sub, cancel := context.WithTimeout(ctx, 4*time.Second)
		query, err = clusterCapacityQuery(sub, client)
		cancel()
		if err != nil {
			issue = err.Error()
			origin = "Kubelet"
		}
	}
	current := map[string]*volumeStats{}
	history := map[int]map[string]*volumeStats{}
	if query != nil {
		sub, cancel := context.WithTimeout(ctx, 7*time.Second)
		samples, e := query(sub, currentCapacityQuery)
		cancel()
		if e != nil {
			issue = "Prometheus 查询失败"
			origin = "Kubelet"
		} else {
			current = indexVolumes(samples)
			if len(current) == 0 {
				issue = "Prometheus 未返回卷样本"
				origin = "Kubelet"
			}
		}
		if len(current) > 0 {
			for h, offset := range map[int]string{1: "1h", 6: "6h"} {
				sub, cancel := context.WithTimeout(ctx, 3*time.Second)
				past, e := query(sub, pastCapacityQuery+offset)
				cancel()
				if e != nil {
					issue = "历史查询不完整"
				} else {
					history[h] = indexVolumes(past)
				}
			}
		}
	}
	sub, cancel := context.WithTimeout(ctx, 10*time.Second)
	refs, podErr := podVolumeIndex(sub, client)
	cancel()
	if podErr != nil {
		if issue != "" {
			issue += "；"
		}
		issue += "Pod 清单不完整，引用待核实"
	}
	bindings, pvErr := capacityBindings(ctx, client)
	if pvErr != nil {
		if issue != "" {
			issue += "；"
		}
		issue += "无法读取 PV，未按驱动排除对象存储"
	}
	opts := metav1.ListOptions{Limit: 500}
	for {
		list, e := client.CoreV1().PersistentVolumeClaims("").List(ctx, opts)
		if e != nil {
			return capacitySnapshot{issue: "PVC 清单读取失败"}
		}
		for i := range list.Items {
			p := &list.Items[i]
			if p.Status.Phase != v1.ClaimBound {
				continue
			}
			key := p.Namespace + "/" + p.Name
			row := capacityRow(p, current[key], map[int]*volumeStats{1: history[1][key], 6: history[6][key]}, time.Now())
			row.Cluster = c.Name
			row.needsLocal = row.UsedPct < 0
			for _, h := range []int{1, 6} {
				prev := history[h][key]
				if prev.ratio("capacity_bytes", "available_bytes") < 0 || prev.values["capacity_bytes"] != row.Size {
					row.needsLocal = true
				}
			}
			if row.Window > 0 {
				row.Forecast = "Prometheus"
			}
			row.CreatedAt = p.CreationTimestamp.Unix()
			row.bindVolume(p, refs[key], podErr == nil)
			row.classifyStorage(bindings[row.PV])
			rows = append(rows, row)
		}
		if list.Continue == "" {
			break
		}
		opts.Continue = list.Continue
	}
	markExpansion(ctx, client, rows)
	msg := supplementCapacity(ctx, client, rows, c.ID)
	if s.historyReady {
		if err := s.localForecast(ctx, c.ID, rows, time.Now()); err != nil {
			issue += " 本地历史读写失败"
		}
	} else if s.db != nil {
		issue += " 本地历史未启用"
	}
	for i := range rows {
		r := &rows[i]
		r.applyPolicy(policy)
		if r.UsedPct >= 0 || r.specialStorage() {
			continue
		}
		switch {
		case r.State != "active":
			r.MissingReason = r.Reason
		case r.MissingReason != "":
		case r.Pod != "":
			r.MissingReason = "Pod 已关联，节点未返回卷容量"
		default:
			r.MissingReason = "未找到挂载记录，请核对 Pod"
		}
	}
	if msg != "" {
		if issue != "" {
			issue += "；"
		}
		issue += msg
	}
	return capacitySnapshot{rows: rows, issue: issue, origin: origin}
}

func (s *InspectionService) Capacity(ctx context.Context, user uint, filter uint, search, scope string, page int) (CapacityPage, error) {
	result := CapacityPage{Clusters: []CapacityCluster{}, Rows: []CapacityRow{}}
	targets, counts, err := s.capacityClusters(ctx, scope == "overview")
	if err != nil {
		return result, err
	}
	admin, err := s.clusterService.isPlatformAdmin(ctx, user)
	if err != nil {
		return result, err
	}
	// 只接受集群级绑定，避免同名命名空间 Role 扩大可见范围。
	allowed := map[uint]bool{}
	if !admin {
		var ids []uint
		err = s.db.WithContext(ctx).Model(&model.K8sUserRoleBinding{}).
			Where("user_id = ? AND role_type = ? AND role_name IN ?", user, "ClusterRole", []string{"cluster-admin", "cluster-owner", "admin"}).
			Distinct("cluster_id").Pluck("cluster_id", &ids).Error
		if err != nil {
			return result, err
		}
		for _, id := range ids {
			allowed[id] = true
		}
	}
	return s.capacityPage(targets, counts, admin, allowed, filter, search, scope, page), nil
}

func (s *InspectionService) capacityPage(targets []models.Cluster, counts map[uint]int, admin bool, allowed map[uint]bool, filter uint, search, scope string, page int) CapacityPage {
	result := CapacityPage{Clusters: []CapacityCluster{}, Rows: []CapacityRow{}}
	var matched []CapacityRow
	search = strings.ToLower(strings.TrimSpace(search))
	for _, c := range targets {
		if !admin && !allowed[c.ID] {
			continue
		}
		summary := CapacityCluster{ID: c.ID, Name: c.Name, Alias: c.Alias}
		if scope == "overview" && !capacityEnabled(c) {
			summary.Disabled = true
			result.Clusters = append(result.Clusters, summary)
			continue
		}
		if scope == "trend" && (!capacityEnabled(c) || c.ID != filter) {
			continue
		}
		raw, ok := s.capacity.Load(c.ID)
		snap, _ := raw.(capacitySnapshot)
		switch {
		case !ok || snap.source != capacitySource(c, counts):
			summary.Issue = "等待首次采集"
		case time.Since(snap.at) > 12*time.Minute:
			summary.Issue = "采集已过期"
		default:
			summary.At = snap.at.Unix()
			summary.Origin = snap.origin
			summary.Issue = snap.issue
			summary.Total = len(snap.rows)
			for _, r := range snap.rows {
				if scope == "trend" {
					if r.Namespace+"/"+r.Claim == search && r.uid != "" {
						result.Trend = traceValues(r.trace)
						return result
					}
					continue
				}
				r.ClusterID = c.ID
				summary.count(r)
				if r.State == "active" && !r.specialStorage() {
					if r.Source == "Kubelet" {
						summary.Supplemented++
					}
					if r.Forecast == "本地快照" {
						summary.Local++
					}
					if r.Forecast == "本地积累中" {
						summary.Warming++
					}
				}
				if r.UsedPct < 0 {
					summary.Missing++
				}
				if filter != 0 && filter != c.ID {
					continue
				}
				if search != "" && !strings.Contains(strings.ToLower(strings.Join([]string{r.Cluster, r.Namespace, r.Instance, r.ResourceName, r.Workload, r.Claim, r.Pod, r.Engine, r.Class, r.PV, r.Reason, r.Driver, r.StorageKind}, " ")), search) {
					continue
				}
				result.Total++
				if r.Level > 0 {
					result.Risk++
				}
				if r.Level >= 2 {
					result.Critical++
				}
				if r.UsedPct < 0 {
					result.Missing++
				}
				group := result.count(r)
				match := scope == "overview" || scope == "all" || scope == group || scope == "special" && r.specialStorage() || scope == "risk" && r.Level > 0
				if !match {
					continue
				}
				matched = append(matched, r)
			}
		}
		result.Clusters = append(result.Clusters, summary)
	}
	result.Matches = len(matched)
	if scope == "overview" {
		if len(matched) > 0 {
			result.Rows = matched
		}
		return result
	}
	sort.Slice(matched, func(i, j int) bool {
		a, b := matched[i], matched[j]
		if a.Level != b.Level {
			return a.Level > b.Level
		}
		if a.Hours != b.Hours {
			return a.Hours >= 0 && (b.Hours < 0 || a.Hours < b.Hours)
		}
		if a.UsedPct != b.UsedPct {
			return a.UsedPct > b.UsedPct
		}
		return a.Cluster+"/"+a.Namespace+"/"+a.Claim < b.Cluster+"/"+b.Namespace+"/"+b.Claim
	})
	if start := (page - 1) * 20; start >= 0 && start < len(matched) {
		result.Rows = matched[start:min(start+20, len(matched))]
	}
	return result
}
