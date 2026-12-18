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

package service

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	k8smodels "github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
)

// AutoBindDatasourceItem 单个集群的数据源自动关联结果。
type AutoBindDatasourceItem struct {
	ClusterID      uint   `json:"clusterId"`
	ClusterName    string `json:"clusterName"`
	Status         string `json:"status"`
	DatasourceID   uint   `json:"datasourceId,omitempty"`
	DatasourceName string `json:"datasourceName,omitempty"`
	MatchedNodes   int    `json:"matchedNodes"`
	TotalNodes     int    `json:"totalNodes"`
	Detail         string `json:"detail,omitempty"`
}

// AutoBindDatasourceResult 批量自动关联汇总。
type AutoBindDatasourceResult struct {
	TotalClusters    int                      `json:"totalClusters"`
	Bound            int                      `json:"bound"`
	Unmatched        int                      `json:"unmatched"`
	Ambiguous        int                      `json:"ambiguous"`
	Failed           int                      `json:"failed"`
	Skipped          int                      `json:"skipped"`
	DatasourceErrors []string                 `json:"datasourceErrors,omitempty"`
	Items            []AutoBindDatasourceItem `json:"items"`
}

type datasourceNodeSnapshot struct {
	datasource monitorDataSource
	nodeIPs    map[string]struct{}
	err        error
}

// AutoBindDatasources 按节点 InternalIP 自动关联未绑定集群的 Prometheus 数据源。
// 每个数据源只查询一次 node_uname_info；唯一最高命中的数据源才会写回，避免误配。
func (s *InspectionService) AutoBindDatasources(ctx context.Context) (*AutoBindDatasourceResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()

	result := &AutoBindDatasourceResult{DatasourceErrors: []string{}}
	var clusters []k8smodels.Cluster
	if err := s.db.WithContext(ctx).Select("id", "name").Where("monitor_datasource_id IS NULL").Order("id").Find(&clusters).Error; err != nil {
		return nil, fmt.Errorf("读取未关联集群失败: %w", err)
	}
	result.TotalClusters = len(clusters)
	result.Items = make([]AutoBindDatasourceItem, len(clusters))
	for i, cluster := range clusters {
		result.Items[i] = AutoBindDatasourceItem{ClusterID: cluster.ID, ClusterName: cluster.Name}
	}
	if len(clusters) == 0 {
		return result, nil
	}

	var datasources []monitorDataSource
	if err := s.db.WithContext(ctx).Where("enabled = ?", true).Order("id").Find(&datasources).Error; err != nil {
		return nil, fmt.Errorf("读取监控数据源失败: %w", err)
	}
	if len(datasources) == 0 {
		for i := range result.Items {
			result.Items[i].Status = "unmatched"
			result.Items[i].Detail = "没有已启用的监控数据源"
		}
		result.Unmatched = len(clusters)
		return result, nil
	}

	snapshots := s.snapshotDatasourceNodes(ctx, datasources)
	for _, snapshot := range snapshots {
		if snapshot.err != nil {
			result.DatasourceErrors = append(result.DatasourceErrors, fmt.Sprintf("%s: %v", snapshot.datasource.Name, snapshot.err))
		}
	}

	workerCount := 5
	if len(clusters) < workerCount {
		workerCount = len(clusters)
	}
	jobs := make(chan int, len(clusters))
	for i := range clusters {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	for worker := 0; worker < workerCount; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				s.autoBindClusterDatasource(ctx, clusters[index], snapshots, &result.Items[index])
			}
		}()
	}
	wg.Wait()

	for _, item := range result.Items {
		switch item.Status {
		case "bound":
			result.Bound++
		case "ambiguous":
			result.Ambiguous++
		case "failed":
			result.Failed++
		case "skipped":
			result.Skipped++
		default:
			result.Unmatched++
		}
	}
	return result, nil
}

func (s *InspectionService) snapshotDatasourceNodes(ctx context.Context, datasources []monitorDataSource) []datasourceNodeSnapshot {
	snapshots := make([]datasourceNodeSnapshot, len(datasources))
	workerCount := 5
	if len(datasources) < workerCount {
		workerCount = len(datasources)
	}
	jobs := make(chan int, len(datasources))
	for i := range datasources {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	for worker := 0; worker < workerCount; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				ds := datasources[index]
				snapshot := datasourceNodeSnapshot{datasource: ds, nodeIPs: map[string]struct{}{}}
				queryCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
				samples, err := s.queryPromQL(queryCtx, ds.ID, `count by (instance, node, nodename, hostname, kubernetes_node) (node_uname_info)`)
				cancel()
				if err != nil {
					snapshot.err = err
					snapshots[index] = snapshot
					continue
				}
				for _, sample := range samples {
					for _, label := range nodeMetricIdentityLabels {
						if ip := normalizeNodeMetricIP(sample.Metric[label]); ip != "" {
							snapshot.nodeIPs[ip] = struct{}{}
						}
					}
				}
				snapshots[index] = snapshot
			}
		}()
	}
	wg.Wait()
	return snapshots
}

func (s *InspectionService) autoBindClusterDatasource(ctx context.Context, cluster k8smodels.Cluster, snapshots []datasourceNodeSnapshot, item *AutoBindDatasourceItem) {
	listCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	clientset, err := s.clusterService.GetCachedClientset(listCtx, cluster.ID)
	if err == nil {
		var nodes *corev1.NodeList
		nodes, err = clientset.CoreV1().Nodes().List(listCtx, metav1.ListOptions{})
		if err == nil {
			nodeIPs := make(map[string]struct{})
			for _, node := range nodes.Items {
				for _, address := range node.Status.Addresses {
					if address.Type == corev1.NodeInternalIP {
						if ip := normalizeInstanceIP(address.Address); ip != "" {
							nodeIPs[ip] = struct{}{}
						}
					}
				}
			}
			item.TotalNodes = len(nodeIPs)
			cancel()
			s.bindBestDatasource(ctx, cluster, nodeIPs, snapshots, item)
			return
		}
	}
	cancel()
	item.Status = "failed"
	item.Detail = "读取集群节点失败: " + err.Error()
}

func (s *InspectionService) bindBestDatasource(ctx context.Context, cluster k8smodels.Cluster, nodeIPs map[string]struct{}, snapshots []datasourceNodeSnapshot, item *AutoBindDatasourceItem) {
	if len(nodeIPs) == 0 {
		item.Status = "unmatched"
		item.Detail = "集群节点没有可用的 InternalIP"
		return
	}

	bestIndex := -1
	bestHits := 0
	tiedNames := []string{}
	for index, snapshot := range snapshots {
		if id := snapshot.datasource.RegisteredClusterID; id != nil && *id != cluster.ID {
			continue
		}
		if snapshot.err != nil {
			continue
		}
		hits := 0
		for ip := range nodeIPs {
			if _, ok := snapshot.nodeIPs[ip]; ok {
				hits++
			}
		}
		if hits > bestHits {
			bestIndex = index
			bestHits = hits
			tiedNames = []string{snapshot.datasource.Name}
		} else if hits > 0 && hits == bestHits {
			tiedNames = append(tiedNames, snapshot.datasource.Name)
		}
	}

	if bestHits == 0 {
		item.Status = "unmatched"
		item.Detail = "所有可用数据源均未命中该集群节点 InternalIP"
		return
	}
	item.MatchedNodes = bestHits
	if len(tiedNames) > 1 {
		item.Status = "ambiguous"
		item.Detail = fmt.Sprintf("多个数据源同时命中 %d 个节点（%s），未自动修改", bestHits, strings.Join(tiedNames, "、"))
		return
	}

	selected := snapshots[bestIndex].datasource
	update := s.db.WithContext(ctx).Model(&k8smodels.Cluster{}).
		Where("id = ? AND monitor_datasource_id IS NULL", cluster.ID).
		Update("monitor_datasource_id", selected.ID)
	if update.Error != nil {
		item.Status = "failed"
		item.Detail = "保存关联失败: " + update.Error.Error()
		return
	}
	if update.RowsAffected == 0 {
		item.Status = "skipped"
		item.Detail = "该集群已被其他操作关联，未覆盖现有配置"
		return
	}
	item.Status = "bound"
	item.DatasourceID = selected.ID
	item.DatasourceName = selected.Name
	item.Detail = fmt.Sprintf("唯一最高命中 %d/%d 个节点", bestHits, len(nodeIPs))
}

func normalizeInstanceIP(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(value); err == nil {
		value = host
	}
	value = strings.Trim(value, "[]")
	ip := net.ParseIP(value)
	if ip == nil {
		return ""
	}
	return ip.String()
}
