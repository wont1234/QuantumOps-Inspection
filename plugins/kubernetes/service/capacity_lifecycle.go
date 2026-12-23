package service

import (
	"context"
	"time"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// 只保留卷引用，不缓存 Pod 对象、环境变量或其他容器配置。
type volumeReference struct {
	identity                      volumeIdentity
	pod, uid, node, state, reason string
	rank                          int
}

func podVolumeRef(p *v1.Pod, volume string) volumeReference {
	r := volumeReference{identity: volumeLabels(p.Labels), pod: p.Name, uid: string(p.UID), node: p.Spec.NodeName}
	switch {
	case p.DeletionTimestamp != nil:
		r.state, r.reason, r.rank = "terminating", "Pod 正在终止", 2
	case p.Status.Phase == v1.PodFailed || p.Status.Phase == v1.PodSucceeded:
		r.state, r.reason, r.rank = "finished", "Pod 已结束，仍有卷引用", 1
	case p.Spec.NodeName == "":
		r.state, r.reason, r.rank = "unscheduled", "Pod 尚未调度", 3
	default:
		r.state, r.reason, r.rank = "waiting", "未确认运行中的容器使用此卷", 4
		for _, group := range []struct {
			containers []v1.Container
			statuses   []v1.ContainerStatus
		}{{p.Spec.Containers, p.Status.ContainerStatuses}, {p.Spec.InitContainers, p.Status.InitContainerStatuses}} {
			for _, c := range group.containers {
				for _, m := range c.VolumeMounts {
					if m.Name != volume {
						continue
					}
					for _, s := range group.statuses {
						if s.Name != c.Name {
							continue
						}
						switch {
						case s.State.Running != nil:
							r.state, r.reason, r.rank = "active", "", 6
							return r
						case s.State.Waiting != nil:
							r.state, r.reason, r.rank = "waiting", "容器等待启动 "+s.State.Waiting.Reason, 5
						case s.State.Terminated != nil:
							r.state, r.reason, r.rank = "waiting", "容器已退出 "+s.State.Terminated.Reason, 5
						}
					}
				}
			}
		}
	}
	return r
}

func podVolumeIndex(ctx context.Context, client kubernetes.Interface) (map[string][]volumeReference, error) {
	out := map[string][]volumeReference{}
	opts := metav1.ListOptions{Limit: 250}
	for {
		list, err := client.CoreV1().Pods("").List(ctx, opts)
		if err != nil {
			return nil, err // 不使用残缺清单推断闲置。
		}
		for i := range list.Items {
			p := &list.Items[i]
			for _, v := range p.Spec.Volumes {
				claim := ""
				if v.PersistentVolumeClaim != nil {
					claim = v.PersistentVolumeClaim.ClaimName
				} else if v.Ephemeral != nil {
					claim = p.Name + "-" + v.Name
				}
				if claim != "" {
					k := p.Namespace + "/" + claim
					out[k] = append(out[k], podVolumeRef(p, v.Name))
				}
			}
		}
		if list.Continue == "" {
			return out, nil
		}
		opts.Continue = list.Continue
	}
}

func (r *CapacityRow) bindVolume(p *v1.PersistentVolumeClaim, refs []volumeReference, complete bool) {
	r.PV = p.Spec.VolumeName
	r.uid = string(p.UID)
	r.Requested = p.Spec.Resources.Requests.Storage().Value()
	var best volumeReference
	for _, ref := range refs {
		if ref.rank > best.rank || ref.rank == best.rank && ref.pod < best.pod {
			best = ref
		}
	}
	if len(refs) > 0 {
		r.Pod = best.pod
		r.Node = best.node
	}
	r.identify(p, best, refs)
	switch {
	case p.DeletionTimestamp != nil:
		r.State, r.Reason = "terminating", "PVC 正在删除"
	case p.Spec.VolumeMode != nil && *p.Spec.VolumeMode == v1.PersistentVolumeBlock:
		r.State, r.Reason = "block", "原始块设备，无文件系统水位"
	case !complete:
		r.fallback = true
		r.State, r.Reason = "unknown", "Pod 清单读取失败，引用待核实"
	case len(refs) == 0 && (r.Pod != "" || r.UsedPct >= 0 || r.InodePct >= 0):
		r.State, r.Reason = "unknown", "指标与 Pod 清单不一致，待核实"
	case len(refs) == 0:
		r.State, r.Reason = "idle", "当前无 Pod 引用，需人工核实"
	case best.state == "active":
		r.State = "active"
		if r.UsedPct < 0 {
			r.targets = map[string]string{}
			for _, ref := range refs {
				if ref.state == "active" {
					r.targets[ref.node+"/"+ref.pod] = ref.uid
				}
			}
		}
	default:
		r.State, r.Reason = best.state, best.reason
	}
}

// 只沿用同一集群、同一 PVC UID 的连续快照。中断后不推测闲置时间。
func trackCapacity(now time.Time, rows []CapacityRow, prior capacitySnapshot) {
	byID := map[string]CapacityRow{}
	if now.Sub(prior.at) <= 12*time.Minute {
		for _, r := range prior.rows {
			if r.uid != "" {
				byID[r.uid] = r
			}
		}
	}
	for i := range rows {
		r := &rows[i]
		prev := byID[r.uid]
		recordVolume(now, r, prev)
		r.LastActive = prev.LastActive
		if r.State == "active" {
			r.LastActive = now.Unix()
		}
		if r.State == "idle" {
			r.IdleSince = prev.IdleSince
			if r.IdleSince == 0 {
				r.IdleSince = now.Unix()
			}
		}
		r.targets = nil
	}
}

type capacityCounts struct {
	Special    int   `json:"special"`
	Active     int   `json:"active"`
	Gaps       int   `json:"gaps"`
	Idle       int   `json:"idle"`
	IdleBytes  int64 `json:"idleBytes"`
	Abnormal   int   `json:"abnormal"`
	Unverified int   `json:"unverified"`
}

func (c *capacityCounts) count(r CapacityRow) string {
	if r.specialStorage() {
		c.Special++
	}
	switch r.State {
	case "idle":
		c.Idle++
		c.IdleBytes += r.Requested
		return "idle"
	case "active":
		if r.specialStorage() {
			return "special"
		}
		c.Active++
		if r.UsedPct < 0 {
			c.Gaps++
			return "missing"
		}
		return "healthy"
	case "block":
		return "special"
	case "unknown", "":
		c.Unverified++
		return "unknown"
	default:
		c.Abnormal++
		return "abnormal"
	}
}
