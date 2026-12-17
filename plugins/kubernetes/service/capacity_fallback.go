package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	var endpoint string
	for _, s := range items {
		name := strings.ToLower(s.Name)
		if s.Spec.Type == v1.ServiceTypeExternalName || s.Spec.ClusterIP == "" || s.Spec.ClusterIP == "None" || len(s.Spec.Selector) == 0 {
			continue
		}
		if !strings.Contains(name, "prometheus") && s.Labels["app.kubernetes.io/name"] != "prometheus" {
			continue
		}
		if strings.Contains(name, "operator") || strings.Contains(name, "exporter") || strings.Contains(name, "alertmanager") || strings.Contains(name, "adapter") {
			continue
		}
		for _, p := range s.Spec.Ports {
			if p.Protocol == v1.ProtocolUDP || p.Protocol == v1.ProtocolSCTP || p.Port != 9090 && p.Port != 80 && p.Port != 443 {
				continue
			}
			protocol := "http"
			if p.Port == 443 || strings.HasPrefix(p.Name, "https") {
				protocol = "https"
			}
			key := fmt.Sprintf("/api/v1/namespaces/%s/services/%s:%s:%s/proxy/api/v1/query", s.Namespace, protocol, s.Name, p.Name)
			if endpoint != "" && key != endpoint {
				return "", errors.New("多个 Prometheus 入口，请手动关联")
			}
			endpoint = key
		}
	}
	if endpoint == "" {
		return "", errors.New("未发现集群内 Prometheus，请手动关联")
	}
	return endpoint, nil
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

type nodeVolumeSummary struct {
	Pods []struct {
		Ref     struct{ Name, Namespace string } `json:"podRef"`
		Volumes []struct {
			PVC                                               *struct{ Name, Namespace string } `json:"pvcRef"`
			Time                                              time.Time
			CapacityBytes, AvailableBytes, Inodes, InodesFree *uint64
		} `json:"volume"`
	} `json:"pods"`
}

// 仅补齐没有空间指标的卷。只采用带 PVC 归属和有效时间的文件系统统计。
func mergeNodeVolumes(rows []CapacityRow, missing map[string]int, summary nodeVolumeSummary, now time.Time) {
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
				row.MissingReason = ""
				if row.Free == 0 {
					row.Hours = 0
				}
			}
			if v.Inodes != nil && v.InodesFree != nil && *v.Inodes > 0 && *v.InodesFree <= *v.Inodes {
				row.InodePct = max(row.InodePct, 100*(float64(*v.Inodes-*v.InodesFree)/float64(*v.Inodes)))
			}
			row.classify()
		}
	}
}

func supplementCapacity(ctx context.Context, client kubernetes.Interface, rows []CapacityRow) string {
	missing := map[string]int{}
	for i, r := range rows {
		if r.UsedPct < 0 {
			missing[r.Namespace+"/"+r.Claim] = i
		}
	}
	if len(missing) == 0 {
		return ""
	}
	nodes, err := client.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil || len(nodes.Items) == 0 {
		return "无法取得节点清单"
	}
	jobs := make(chan string, len(nodes.Items))
	for _, node := range nodes.Items {
		jobs <- node.Name
	}
	close(jobs)
	var mu sync.Mutex
	var wg sync.WaitGroup
	failed := 0
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for node := range jobs {
				if ctx.Err() != nil {
					return
				}
				sub, cancel := context.WithTimeout(ctx, 3*time.Second)
				stream, err := client.CoreV1().RESTClient().Get().Resource("nodes").Name(node).SubResource("proxy").Suffix("stats", "summary").Stream(sub)
				var summary nodeVolumeSummary
				if err == nil {
					err = json.NewDecoder(io.LimitReader(stream, 16<<20)).Decode(&summary)
					stream.Close()
				}
				cancel()
				mu.Lock()
				if err != nil {
					failed++
				} else {
					mergeNodeVolumes(rows, missing, summary, time.Now())
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if failed+len(jobs) > 0 {
		return fmt.Sprintf("%d 个节点未取得 Kubelet 统计", failed+len(jobs))
	}
	return ""
}
