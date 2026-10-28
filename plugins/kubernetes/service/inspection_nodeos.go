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

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
)

// checkNodeOS 节点 OS 层检查（磁盘/负载/swap/内存/时间偏移）。
// P2 阶段将经 k8s_clusters.monitor_datasource_id 关联的 Prometheus 数据源执行 PromQL。
// 当前为占位实现：返回说明，不产生检查项，不影响健康评分。
func (s *InspectionService) checkNodeOS(ctx context.Context, clusterID uint, cfg model.ClusterInspectionConfig) *model.NodeOSResult {
	return &model.NodeOSResult{
		Items: []model.CheckItem{},
		Nodes: []model.NodeOSMetric{},
		Note:  "节点 OS 检查将在接入 monitor Prometheus 数据源后提供（P2）。请在集群配置中设置 monitor_datasource_id。",
	}
}