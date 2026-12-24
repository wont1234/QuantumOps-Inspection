package server

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sync"
	"time"

	kube "github.com/ydcloud-dy/opshub/plugins/kubernetes/service"
	v1 "k8s.io/api/core/v1"
	"k8s.io/client-go/rest"
	metrics "k8s.io/metrics/pkg/apis/metrics/v1beta1"
)

type ResourceCoverage struct {
	Covered int `json:"covered"`
	Prom    int `json:"prom"`
	Metrics int `json:"metrics"`
	Kubelet int `json:"kubelet"`
	Disk    int `json:"disk"`
}
type nodeReading struct {
	Source string   `json:"source,omitempty"`
	CPU    *float64 `json:"cpu,omitempty"`
	Memory *float64 `json:"memory,omitempty"`
	Disk   *float64 `json:"disk,omitempty"`
	diskAt time.Time
}

func (r nodeReading) policy() uint64 {
	switch r.Source {
	case "Metrics Server":
		return 1
	case "Kubelet":
		return 2
	}
	return 0
}
func (r nodeReading) description(n detectedNodeInfo) string {
	source := r.Source
	if source == "" {
		source = "Prometheus"
	}
	if n.hasCPU {
		source += fmt.Sprintf(" CPU %.1f%%", n.CPUPercent)
	}
	if n.hasMemory {
		source += fmt.Sprintf(" 内存 %.1f%%", n.MemoryPercent)
	}
	return source
}

type nodeResourceCache struct {
	lastDisk      time.Time
	cluster       uint
	at, retryProm time.Time
	readings      map[string]nodeReading
}

func fresh(t, now time.Time) bool {
	return !t.IsZero() && now.Sub(t) <= 2*time.Minute && t.Sub(now) <= 30*time.Second
}
func percent(used, total float64) *float64 {
	if total <= 0 || used < 0 || math.IsNaN(used) || math.IsInf(used, 0) {
		return nil
	}
	v := used * 100 / total
	return &v
}

// 与 kubectl top 一样，以可分配资源为分母。拒绝节点重建前的读数。
func metricReading(node *v1.Node, m *metrics.NodeMetrics, now time.Time) nodeReading {
	if m == nil || !fresh(m.Timestamp.Time, now) || m.Timestamp.Before(&node.CreationTimestamp) {
		return nodeReading{}
	}
	r := nodeReading{Source: "Metrics Server"}
	if cpu, ok := m.Usage[v1.ResourceCPU]; ok {
		r.CPU = percent(cpu.AsApproximateFloat64(), node.Status.Allocatable.Cpu().AsApproximateFloat64())
	}
	if mem, ok := m.Usage[v1.ResourceMemory]; ok {
		r.Memory = percent(mem.AsApproximateFloat64(), node.Status.Allocatable.Memory().AsApproximateFloat64())
	}
	return r
}
func mergeSummary(r *nodeReading, u kube.NodeUsage, node *v1.Node, now time.Time) {
	valid := func(t time.Time) bool { return fresh(t, now) && !t.Before(node.CreationTimestamp.Time) }
	if fs := u.Fs; valid(fs.Time) && fs.CapacityBytes != nil && fs.AvailableBytes != nil && *fs.AvailableBytes <= *fs.CapacityBytes {
		r.Disk = percent(float64(*fs.CapacityBytes-*fs.AvailableBytes), float64(*fs.CapacityBytes))
		r.diskAt = fs.Time
	}
	if r.CPU != nil && r.Memory != nil {
		return
	}
	var cpu, mem *float64
	if valid(u.CPU.Time) && u.CPU.UsageNanoCores != nil {
		cpu = percent(float64(*u.CPU.UsageNanoCores)/1e9, node.Status.Allocatable.Cpu().AsApproximateFloat64())
	}
	if valid(u.Memory.Time) && u.Memory.WorkingSetBytes != nil {
		mem = percent(float64(*u.Memory.WorkingSetBytes), node.Status.Allocatable.Memory().AsApproximateFloat64())
	}
	if cpu != nil && mem != nil || r.CPU == nil && r.Memory == nil && (cpu != nil || mem != nil) {
		r.CPU, r.Memory, r.Source = cpu, mem, "Kubelet"
	}
}

func supplementNodes(ctx context.Context, id uint, api rest.Interface, inventory *v1.NodeList, b *nodeBatch, cache *nodeResourceCache, now time.Time, refresh bool) {
	byName := map[string]*v1.Node{}
	for i := range inventory.Items {
		n := &inventory.Items[i]
		byName[n.Name] = n
	}
	if refresh {
		readings := make([]nodeReading, len(b.nodes))
		need := false
		for i, n := range b.nodes {
			r := &readings[i]
			if n.hasCPU || n.hasMemory {
				r.Source = "Prometheus"
			}
			if n.hasCPU {
				v := n.CPUPercent
				r.CPU = &v
			}
			if n.hasMemory {
				v := n.MemoryPercent
				r.Memory = &v
			}
			if !n.ResourceOK {
				need = true
			}
			if n.Usage.Disk != nil {
				r.Disk = n.Usage.Disk
				r.diskAt = now
			} else if old := cache.readings[n.Key]; now.Sub(old.diskAt) < 295*time.Second {
				r.Disk, r.diskAt = old.Disk, old.diskAt
			}
		}
		if need {
			sub, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
			raw, err := api.Get().AbsPath("/apis/metrics.k8s.io/v1beta1/nodes").DoRaw(sub)
			cancel()
			var list metrics.NodeMetricsList
			if err == nil && json.Unmarshal(raw, &list) == nil {
				idx := map[string]*metrics.NodeMetrics{}
				for i := range list.Items {
					m := &list.Items[i]
					idx[m.Name] = m
				}
				for i, n := range b.nodes {
					if n.ResourceOK {
						continue
					}
					r := metricReading(byName[n.Instance], idx[n.Instance], now)
					if r.CPU != nil && r.Memory != nil || (!n.hasCPU && !n.hasMemory) && (r.CPU != nil || r.Memory != nil) {
						readings[i].CPU, readings[i].Memory, readings[i].Source = r.CPU, r.Memory, r.Source
					}
				}
			}
		}
		// 缺资源的节点先补，再读根文件系统。并发上限按集群计。
		jobs := make(chan int, len(readings))
		for _, priority := range []bool{true, false} {
			for i, r := range readings {
				missing := r.CPU == nil || r.Memory == nil
				if missing == priority && (missing || r.Disk == nil) {
					jobs <- i
				}
			}
		}
		close(jobs)
		var wg sync.WaitGroup
		for j := 0; j < 4; j++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range jobs {
					if ctx.Err() != nil {
						return
					}
					n := byName[b.nodes[i].Instance]
					sub, cancel := context.WithTimeout(ctx, 2200*time.Millisecond)
					u, err := kube.ReadNodeUsage(sub, api, id, n.Name)
					cancel()
					if err == nil {
						mergeSummary(&readings[i], u, n, now)
					}
				}
			}()
		}
		wg.Wait()
		cache.readings = map[string]nodeReading{}
		for i, n := range b.nodes {
			cache.readings[n.Key] = readings[i]
		}
	}
	applyReadings(b, cache.readings)
}

func applyReadings(b *nodeBatch, readings map[string]nodeReading) {
	c := ResourceCoverage{}
	available, ready, unknown := 0, 0, 0
	for i := range b.nodes {
		n := &b.nodes[i]
		r := readings[n.Key]
		n.Usage = r
		n.hasCPU, n.hasMemory = r.CPU != nil, r.Memory != nil
		n.ResourceOK = n.hasCPU && n.hasMemory
		n.CPUPercent, n.MemoryPercent = 0, 0
		if n.hasCPU {
			n.CPUPercent = *r.CPU
		}
		if n.hasMemory {
			n.MemoryPercent = *r.Memory
		}
		if n.hasCPU || n.hasMemory {
			available++
		}
		if r.Disk != nil {
			c.Disk++
		}
		if n.Status == 2 {
			unknown++
		}
		if n.Status == 1 {
			ready++
			n.Issue = ""
			if !n.ResourceOK {
				n.Issue = "资源指标不全"
			}
		}
		if n.ResourceOK {
			c.Covered++
			switch r.Source {
			case "Prometheus":
				c.Prom++
			case "Metrics Server":
				c.Metrics++
			case "Kubelet":
				c.Kubelet++
			}
		}
		n.AlertLevel = "normal"
		if n.CPUPercent >= 85 || n.MemoryPercent >= 85 {
			n.AlertLevel = "critical"
		} else if n.CPUPercent >= 75 || n.MemoryPercent >= 75 {
			n.AlertLevel = "warning"
		}
	}
	b.coverage = c
	b.outage = available == 0 && ready > 0
	b.issue = ""
	if b.outage {
		b.issue = "资源采集中断"
		b.detail = fmt.Sprintf("节点 Ready %d/%d，CPU 与内存覆盖 0/%d，Prometheus、Metrics Server 和 Kubelet 均未取得资源指标", ready, len(b.nodes), len(b.nodes))
	} else if unknown > 0 {
		b.issue = fmt.Sprintf("%d 个节点待确认", unknown)
	} else if c.Covered < len(b.nodes) {
		b.issue = fmt.Sprintf("资源覆盖 %d/%d", c.Covered, len(b.nodes))
	}
}
