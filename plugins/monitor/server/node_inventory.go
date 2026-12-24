package server

import (
	"context"
	"fmt"
	"k8s.io/client-go/rest"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	"github.com/ydcloud-dy/opshub/plugins/monitor/model"
	v1 "k8s.io/api/core/v1"
)

type nodeAsset struct {
	IP              string
	EIP             string `gorm:"column:eip"`
	CloudInstanceID string
}
type nodeLinks struct {
	clusters map[uint]models.Cluster
	mappings map[string]models.ClusterNodeIPMapping
	assets   map[string]nodeAsset
}

// 与节点管理共用已导入的双 IP 和主机资产。每轮批量加载，歧义地址不做关联。
func (w *NodeWatcher) links(ctx context.Context) (nodeLinks, error) {
	db := w.db.WithContext(ctx)
	l := nodeLinks{map[uint]models.Cluster{}, map[string]models.ClusterNodeIPMapping{}, map[string]nodeAsset{}}
	var clusters []models.Cluster
	if err := db.Select("id", "name", "alias", "monitor_datasource_id").Find(&clusters).Error; err != nil {
		return l, err
	}
	for _, c := range clusters {
		l.clusters[c.ID] = c
	}
	var rows []models.ClusterNodeIPMapping
	if err := db.Order("id asc").Find(&rows).Error; err == nil {
		for _, r := range rows {
			if r.ClusterName != "" {
				l.mappings[r.ClusterName+"/"+r.NodeName] = r
			}
		}
	}
	var hosts []nodeAsset
	if err := db.Table("hosts").Select("ip,eip,cloud_instance_id").Find(&hosts).Error; err == nil {
		for _, h := range hosts {
			for _, k := range []string{h.IP, h.EIP, h.CloudInstanceID} {
				if k == "" || k == "-" {
					continue
				}
				if old, ok := l.assets[k]; ok && old != h {
					l.assets[k] = nodeAsset{}
				} else {
					l.assets[k] = h
				}
			}
		}
	}
	return l, nil
}

func (l nodeLinks) cluster(ds *model.DataSource) (models.Cluster, bool) {
	if ds.RegisteredClusterID != nil {
		return l.clusters[*ds.RegisteredClusterID], true
	}
	var found models.Cluster
	for _, c := range l.clusters {
		if c.MonitorDatasourceID != nil && *c.MonitorDatasourceID == ds.ID {
			if found.ID != 0 {
				return models.Cluster{}, true
			}
			found = c
		}
	}
	return found, found.ID != 0
}

func (l nodeLinks) addresses(c models.Cluster, n *v1.Node) []string {
	var ips []string
	add := func(ip string) {
		if net.ParseIP(ip) == nil {
			return
		}
		for _, v := range ips {
			if v == ip {
				return
			}
		}
		ips = append(ips, ip)
	}
	for _, kind := range []v1.NodeAddressType{v1.NodeInternalIP, v1.NodeExternalIP} {
		for _, a := range n.Status.Addresses {
			if a.Type == kind {
				add(a.Address)
			}
		}
	}
	add(extractBareIP(n.Name))
	r, ok := l.mappings[c.Name+"/"+n.Name]
	if !ok && c.Alias != "" {
		r, ok = l.mappings[c.Alias+"/"+n.Name]
	}
	if h := l.assets[n.Labels["UhostID"]]; h.IP != "" && h.EIP != "" {
		add(h.IP)
		add(h.EIP)
	} else if ok {
		add(r.InternalIP)
		add(r.ExternalIP)
	} else {
		for _, ip := range ips {
			h := l.assets[ip]
			if h.IP != "" && h.EIP != "" {
				add(h.IP)
				add(h.EIP)
				break
			}
		}
	}
	return ips
}

type nodeBatch struct {
	clusterID        uint
	detail           string
	coverage         ResourceCoverage
	reused           bool
	nodes            []detectedNodeInfo
	issue            string
	complete, outage bool
}

const (
	readyMetric = iota
	targetMetric
	cpuMetric
	memoryMetric
	diskMetric
)

type nodeMetrics [5][]promExtractSeriesItem

func (w *NodeWatcher) pollNodes(ctx context.Context, ds *model.DataSource, l nodeLinks) nodeBatch {
	c, bound := l.cluster(ds)
	var inventory *v1.NodeList
	var api rest.Interface
	now := time.Now()
	raw, _ := w.resourceCache.Load(ds.ID)
	cache, _ := raw.(nodeResourceCache)
	if cache.cluster != c.ID {
		cache = nodeResourceCache{cluster: c.ID}
	}
	diskDue := now.Sub(cache.lastDisk) >= 295*time.Second
	refresh := c.ID == 0 || now.Sub(cache.at) >= 55*time.Second
	sub, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	if c.ID != 0 {
		wg.Add(1)
		go func() { defer wg.Done(); inventory, api = w.listNodes(sub, c.ID) }()
	}
	var m nodeMetrics
	for i, q := range []string{
		`kube_node_status_condition{condition="Ready",status="true"}`,
		`up{job=~".*node[-_]exporter.*|.*kubelet.*"}`,
		`(1-avg by(instance,node)(rate(node_cpu_seconds_total{mode="idle"}[2m])))*100`,
		`(1-node_memory_MemAvailable_bytes/node_memory_MemTotal_bytes)*100`,
		`max by(instance,node) ((1-node_filesystem_avail_bytes{mountpoint="/",fstype!~"tmpfs|overlay"}/node_filesystem_size_bytes{mountpoint="/",fstype!~"tmpfs|overlay"})*100)`,
	} {
		if i == diskMetric && (!diskDue || c.ID == 0) || c.ID != 0 && (!refresh || now.Before(cache.retryProm)) {
			continue
		}
		wg.Add(1)
		go func(i int, q string) {
			defer wg.Done()
			resp, _, err := w.dsHandler.doDataSourceRequest(sub, ds, "GET", "/api/v1/query", map[string]string{"query": q}, nil)
			if err == nil {
				m[i] = extractPromSeriesFromResponse(resp)
			}
		}(i, q)
	}
	wg.Wait()
	// API 失败时即使正在使用补采也必须复核 Prometheus，不能把未执行的查询当作失联。
	if bound && inventory == nil && (!refresh || now.Before(cache.retryProm)) {
		retry, stop := context.WithTimeout(ctx, 3*time.Second)
		defer stop()
		resp, _, err := w.dsHandler.doDataSourceRequest(retry, ds, "GET", "/api/v1/query", map[string]string{"query": `kube_node_status_condition{condition="Ready",status="true"} or node_memory_MemTotal_bytes or up{job=~".*node[-_]exporter.*|.*kubelet.*"}`}, nil)
		if err == nil {
			for _, v := range extractPromSeriesFromResponse(resp) {
				if v.metric["__name__"] == "kube_node_status_condition" {
					m[readyMetric] = append(m[readyMetric], v)
				} else if v.value > 0 {
					m[targetMetric] = append(m[targetMetric], v)
				}
			}
		}
	}
	result := reconcileNodes(ds, c, bound, l, inventory, m)
	result.clusterID = c.ID
	if inventory != nil && len(inventory.Items) > 0 {
		result.reused = !refresh
		supplementNodes(ctx, c.ID, api, inventory, &result, &cache, now, refresh)
		if refresh {
			if len(m[cpuMetric])+len(m[memoryMetric]) > 0 || result.outage {
				cache.retryProm = time.Time{}
			} else if !now.Before(cache.retryProm) && result.coverage.Covered > 0 {
				cache.retryProm = now.Add(15 * time.Minute)
			}
			if diskDue {
				cache.lastDisk = now
			}
			cache.at = now
			w.resourceCache.Store(ds.ID, cache)
		}
	} else if c.ID != 0 {
		w.resourceCache.Delete(ds.ID)
	}
	return result
}

func metricNode(s promExtractSeriesItem, kind int) string {
	for _, k := range []string{"node", "kubernetes_node", "instance"} {
		if k == "instance" && kind == readyMetric {
			break
		} // KSM 实例本身不是节点
		if v := s.metric[k]; v != "" {
			if h, _, e := net.SplitHostPort(v); e == nil {
				return h
			}
			return v
		}
	}
	return ""
}

func reconcileNodes(ds *model.DataSource, c models.Cluster, bound bool, l nodeLinks, inventory *v1.NodeList, m nodeMetrics) nodeBatch {
	b := nodeBatch{complete: inventory != nil}
	cluster := getDSClusterDisplayName(ds)
	idx := map[string]int{}
	add := func(n detectedNodeInfo, aliases ...string) {
		n.Cluster, n.DataSourceID = cluster, ds.ID
		for _, v := range aliases {
			if v == "" {
				continue
			}
			if prior, ok := idx[v]; ok && prior != len(b.nodes) {
				idx[v] = -1
			} else {
				idx[v] = len(b.nodes)
			}
		}
		b.nodes = append(b.nodes, n)
	}
	if inventory != nil {
		for j := range inventory.Items {
			node := &inventory.Items[j]
			ips := l.addresses(c, node)
			ip := node.Name
			if len(ips) > 0 {
				ip = ips[0]
			}
			n := detectedNodeInfo{Key: fmt.Sprintf("%d/%d/%s", ds.ID, c.ID, node.UID), NodeIP: ip, Aliases: strings.Join(ips, " · "), Instance: node.Name, Job: "Kubernetes", Status: 2, Issue: "缺 Ready 条件"}
			for _, cond := range node.Status.Conditions {
				if cond.Type != v1.NodeReady {
					continue
				}
				switch cond.Status {
				case v1.ConditionTrue:
					n.Status, n.Reason, n.Issue = 1, "Ready", ""
				case v1.ConditionFalse, v1.ConditionUnknown:
					n.Status, n.Reason, n.ReasonDetail, n.Issue = 0, "NodeNotReady", readyError(node), ""
				}
			}
			add(n, append(ips, node.Name)...)
		}
	} else {
		// 无 API 时只展示实际存在的指标，绑定过的集群等待 API 复核。
		for k, series := range m {
			if k > cpuMetric {
				break
			}
			for _, s := range series {
				v := metricNode(s, k)
				if v == "" {
					continue
				}
				if _, ok := idx[v]; ok {
					continue
				}
				ip := extractBareIP(v)
				add(detectedNodeInfo{Key: fmt.Sprintf("%d/prom/%s", ds.ID, v), NodeIP: ip, Instance: v, Job: s.metric["job"], Status: 2, Issue: "Ready 未确认"}, v, ip)
			}
			if len(b.nodes) > 0 {
				break
			}
		}
	}
	type sample struct {
		values   [5]float64
		seen     [5]bool
		conflict bool
	}
	samples := make([]sample, len(b.nodes))
	for k, series := range m {
		for _, s := range series {
			v := metricNode(s, k)
			i, ok := idx[v]
			if !ok || i < 0 || !(s.value >= 0) {
				continue
			}
			a := &samples[i]
			if k == readyMetric && a.seen[k] && a.values[k] != s.value {
				a.conflict = true
			}
			if !a.seen[k] || s.value > a.values[k] {
				a.values[k] = s.value
			}
			a.seen[k] = true
		}
	}
	issues, available := 0, 0
	for j, a := range samples {
		n := &b.nodes[j]
		if !bound && a.seen[readyMetric] && !a.conflict {
			switch a.values[readyMetric] {
			case 1:
				n.Status, n.Reason, n.Issue = 1, "Ready", ""
			case 0:
				n.Status, n.Reason, n.ReasonDetail, n.Issue = 0, "NodeNotReady", "Prometheus Ready=True 指标为 0，未关联 API", ""
			}
		}
		if a.seen[readyMetric] || a.seen[cpuMetric] || a.seen[memoryMetric] || a.values[targetMetric] > 0 {
			available++
		}
		if n.Status == 1 {
			switch {
			case a.seen[targetMetric] && a.values[targetMetric] == 0:
				n.Issue = "采集目标异常"
			case !a.seen[readyMetric]:
				n.Issue = "缺 Ready 指标"
			case a.conflict || a.values[readyMetric] != 1:
				n.Issue = "Ready 指标不一致"
			case !a.seen[cpuMetric] || !a.seen[memoryMetric]:
				n.Issue = "资源指标不全"
			}
		}
		if n.Issue != "" {
			issues++
		}
		if a.seen[diskMetric] && a.values[diskMetric] <= 100 {
			v := a.values[diskMetric]
			n.Usage.Disk = &v
		}
		n.hasCPU, n.hasMemory = a.seen[cpuMetric], a.seen[memoryMetric]
		n.CPUPercent, n.MemoryPercent = a.values[cpuMetric], a.values[memoryMetric]
		n.ResourceOK = a.seen[cpuMetric] && a.seen[memoryMetric]
		n.AlertLevel = "normal"
		if n.CPUPercent >= 85 || n.MemoryPercent >= 85 {
			n.AlertLevel = "critical"
		} else if n.CPUPercent >= 75 || n.MemoryPercent >= 75 {
			n.AlertLevel = "warning"
		}
	}
	switch {
	case bound && inventory == nil:
		b.issue = "API 不可用，Ready 待确认"
		b.outage = available == 0
		if b.outage {
			b.issue = "API 与节点指标均不可用"
		}
	case inventory != nil && len(b.nodes) == 0:
		b.issue = "API 节点清单为空"
	case available == 0:
		b.issue = "节点指标不可用"
		b.outage = bound // 未绑定的通用 Prometheus 可能本来就没有节点指标
	case issues > 0:
		b.issue = fmt.Sprintf("%d 个节点采集异常", issues)
	}
	sort.Slice(b.nodes, func(i, j int) bool { return b.nodes[i].Instance < b.nodes[j].Instance })
	return b
}
