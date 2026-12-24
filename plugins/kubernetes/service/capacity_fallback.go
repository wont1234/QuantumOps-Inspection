package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sync/singleflight"
	"io"
	"k8s.io/client-go/rest"
	"strings"
	"sync"
	"time"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// 使用当前集群的 API Server 代理，不保存连接信息，也不在多个候选之间猜测。
type capacityQuery func(context.Context, string) ([]promSample, error)

func capacityPromService(items []v1.Service) (string, error) {
	candidates := promEndpoints(items)
	if len(candidates) == 0 {
		return "", errors.New("未发现集群内 Prometheus，请手动关联")
	}
	if len(candidates) > 1 {
		return "", errors.New("多个 Prometheus 入口，请手动关联")
	}
	return candidates[0].Key + "/api/v1/query", nil
}

func clusterCapacityQuery(ctx context.Context, client kubernetes.Interface) (capacityQuery, error) {
	list, err := client.CoreV1().Services("").List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, errors.New("无法列出 Prometheus 服务")
	}
	path, err := capacityPromService(list.Items)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, q string) ([]promSample, error) {
		stream, err := client.CoreV1().RESTClient().Get().AbsPath(path).Param("query", q).Stream(ctx)
		if err != nil {
			return nil, err
		}
		defer stream.Close()
		return parsePromSamples(io.LimitReader(stream, 32<<20))
	}, nil
}

type NodeUsage struct {
	NodeName string
	CPU      struct {
		Time           time.Time
		UsageNanoCores *uint64
	}
	Memory struct {
		Time            time.Time
		WorkingSetBytes *uint64
	}
	Fs struct {
		Time                          time.Time
		CapacityBytes, AvailableBytes *uint64
	}
}

type nodeVolumeSummary struct {
	Node NodeUsage
	Pods []struct {
		Ref     struct{ Name, Namespace, UID string } `json:"podRef"`
		Volumes []struct {
			PVC                                               *struct{ Name, Namespace string } `json:"pvcRef"`
			Time                                              time.Time
			CapacityBytes, AvailableBytes, Inodes, InodesFree *uint64
		} `json:"volume"`
	} `json:"pods"`
}

// 仅补齐没有空间指标的卷。只采用带 PVC 归属和有效时间的文件系统统计。
func mergeNodeVolumes(rows []CapacityRow, missing map[string]int, summary nodeVolumeSummary, now time.Time, node string) {
	for _, pod := range summary.Pods {
		for _, v := range pod.Volumes {
			if v.PVC == nil || v.PVC.Namespace != pod.Ref.Namespace {
				continue
			}
			i, ok := missing[v.PVC.Namespace+"/"+v.PVC.Name]
			if !ok {
				continue
			}
			row := &rows[i]
			uid, ok := row.targets[node+"/"+pod.Ref.Name]
			if row.State != "unknown" && (!ok || uid != "" && uid != pod.Ref.UID) {
				continue
			}
			if row.Pod == "" {
				row.Pod = pod.Ref.Name
			}
			if v.Time.Before(now.Add(-10*time.Minute)) || v.Time.After(now.Add(time.Minute)) || v.Time.Before(row.created) {
				if row.UsedPct < 0 {
					row.MissingReason = "节点样本过期或时间无效"
				}
				continue
			}
			if v.CapacityBytes == nil || v.AvailableBytes == nil || *v.CapacityBytes == 0 || *v.AvailableBytes > *v.CapacityBytes {
				if row.UsedPct < 0 {
					row.MissingReason = "节点未返回有效空间，请核对存储驱动"
				}
				continue
			}
			pct := 100 * (float64(*v.CapacityBytes-*v.AvailableBytes) / float64(*v.CapacityBytes))
			if pct > row.UsedPct {
				row.Size = float64(*v.CapacityBytes)
				row.Free = float64(*v.AvailableBytes)
				row.UsedPct = pct
				row.Pod = pod.Ref.Name
				row.Source = "Kubelet"
				row.measured = v.Time.Unix()
				row.MissingReason = ""
				if row.Free == 0 {
					row.Hours = 0
				}
			}
			if v.Inodes != nil && v.InodesFree != nil && *v.Inodes > 0 && *v.InodesFree <= *v.Inodes {
				row.InodePct = max(row.InodePct, 100*(float64(*v.Inodes-*v.InodesFree)/float64(*v.Inodes)))
			}
		}
	}
}

// 同一集群、同一节点的 PVC 与资源采样共享短期只读响应。
var summaryCalls singleflight.Group
var summaryCache sync.Map

type cachedSummary struct {
	at   time.Time
	data nodeVolumeSummary
}

func readNodeSummary(ctx context.Context, client rest.Interface, id uint, node string) (nodeVolumeSummary, error) {
	key := fmt.Sprintf("%d/%s", id, node)
	ch := summaryCalls.DoChan(key, func() (any, error) {
		if cached, ok := summaryCache.Load(key); ok && time.Since(cached.(*cachedSummary).at) < 45*time.Second {
			return cached.(*cachedSummary).data, nil
		}
		stream, err := client.Get().Resource("nodes").Name(node).SubResource("proxy").Suffix("stats", "summary").Stream(ctx)
		if err != nil {
			return nil, err
		}
		defer stream.Close()
		var data nodeVolumeSummary
		if err = json.NewDecoder(io.LimitReader(stream, 16<<20)).Decode(&data); err != nil {
			return nil, err
		}
		if data.Node.NodeName != "" && data.Node.NodeName != node {
			return nil, errors.New("节点身份不匹配")
		}
		if id != 0 {
			item := &cachedSummary{time.Now(), data}
			summaryCache.Store(key, item)
			time.AfterFunc(46*time.Second, func() { summaryCache.CompareAndDelete(key, item) })
		}
		return data, nil
	})
	select {
	case <-ctx.Done():
		return nodeVolumeSummary{}, ctx.Err()
	case result := <-ch:
		if result.Err != nil {
			return nodeVolumeSummary{}, result.Err
		}
		return result.Val.(nodeVolumeSummary), nil
	}
}
func ReadNodeUsage(ctx context.Context, client rest.Interface, id uint, node string) (NodeUsage, error) {
	summary, err := readNodeSummary(ctx, client, id, node)
	return summary.Node, err
}

func supplementCapacity(ctx context.Context, client kubernetes.Interface, rows []CapacityRow, id uint) string {
	missing := map[string]int{}
	nodes := map[string]bool{}
	fallback := false
	for i, r := range rows {
		if r.State == "unknown" && r.UsedPct < 0 && r.fallback {
			fallback = true
			missing[r.Namespace+"/"+r.Claim] = i
		}
		if len(r.targets) == 0 {
			continue
		}
		missing[r.Namespace+"/"+r.Claim] = i
		for target := range r.targets {
			node, _, _ := strings.Cut(target, "/")
			nodes[node] = true
		}
	}
	// 无权列 Pod 时保留原有补采路径，不据此判定活跃或闲置。
	if fallback {
		list, err := client.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
		if err != nil {
			return "无法读取节点清单"
		}
		for _, node := range list.Items {
			nodes[node.Name] = true
		}
	}
	if len(nodes) == 0 {
		return ""
	}
	jobs := make(chan string, len(nodes))
	for node := range nodes {
		jobs <- node
	}
	close(jobs)
	var mu sync.Mutex
	var wg sync.WaitGroup
	failed := map[string]bool{}
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for node := range jobs {
				if ctx.Err() != nil {
					mu.Lock()
					failed[node] = true
					mu.Unlock()
					continue
				}
				sub, cancel := context.WithTimeout(ctx, 3*time.Second)
				summary, err := readNodeSummary(sub, client.CoreV1().RESTClient(), id, node)
				cancel()
				mu.Lock()
				if err != nil {
					failed[node] = true
				} else {
					mergeNodeVolumes(rows, missing, summary, time.Now(), node)
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if len(failed) > 0 {
		for i := range rows {
			r := &rows[i]
			if r.UsedPct >= 0 || r.MissingReason != "" {
				continue
			}
			for target := range r.targets {
				node, _, _ := strings.Cut(target, "/")
				if failed[node] {
					r.MissingReason = "关联节点 Kubelet 统计读取失败"
					break
				}
			}
		}
		return fmt.Sprintf("%d 个节点未取得 Kubelet 统计", len(failed))
	}
	return ""
}
