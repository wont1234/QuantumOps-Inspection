package service

import (
	v1 "k8s.io/api/core/v1"
	"strings"
)

// 只读取明确表示实例或集群的标签。通用 instance 在 KubeBlocks 下是内部资源名。
type volumeIdentity struct {
	name, source, resource, workload, component string
}

const platformLabel = "cloud.kubeblocks.io/cluster"

func volumeLabels(labels map[string]string) volumeIdentity {
	x := volumeIdentity{resource: labels["app.kubernetes.io/instance"], workload: labels["workloads.kubeblocks.io/instance"]}
	x.component = strings.Join([]string{labels["apps.kubeblocks.io/component-name"], labels["app.kubernetes.io/name"], labels["app.kubernetes.io/component"]}, " ")
	for _, key := range []string{platformLabel, "cnpg.io/cluster", "elasticsearch.k8s.elastic.co/cluster-name", "strimzi.io/cluster", "operator.prometheus.io/name"} {
		if value := labels[key]; value != "" {
			x.name, x.source = value, key
			break
		}
	}
	return x
}

func (r *CapacityRow) identify(p *v1.PersistentVolumeClaim, best volumeReference, refs []volumeReference) {
	pvc := volumeLabels(p.Labels)
	r.ResourceName, r.Workload = best.identity.resource, best.identity.workload
	if r.ResourceName == "" {
		r.ResourceName = pvc.resource
	}
	if r.Workload == "" {
		r.Workload = pvc.workload
	}
	// 同优先级的活跃引用有冲突时，不把共享卷误归到任意一个实例。
	conflict := false
	merge := func(x volumeIdentity, origin string) {
		if x.name == "" {
			return
		}
		platform := x.source == platformLabel
		current := strings.HasSuffix(r.InstanceSource, platformLabel)
		if current && !platform {
			return
		}
		if platform && !current {
			conflict = false
			r.Instance = ""
		}
		if r.Instance != "" && x.name != r.Instance {
			conflict = true
			return
		}
		if r.Instance == "" {
			r.Instance = x.name
			r.InstanceSource = origin + " · " + x.source
		}
	}
	for _, ref := range refs {
		if ref.rank == best.rank && ref.state != "finished" && ref.state != "terminating" {
			merge(ref.identity, "Pod")
		}
	}
	merge(pvc, "PVC")
	if conflict {
		r.Instance = ""
		r.InstanceSource = "conflict"
	}
	r.Engine = detectVolumeEngine(best.identity.component, pvc.component, r.Pod, r.Instance, r.ResourceName, p.Name)
}

func (r CapacityRow) alertIdentity() string {
	name := "实例 " + r.Instance
	if r.InstanceSource == "conflict" {
		name = "实例标签冲突"
	} else if r.Instance == "" {
		name = "实例未识别"
		if r.ResourceName != "" {
			name += " · 资源 " + r.ResourceName
		}
	}
	return name + " · " + r.Engine + "\n命名空间 " + r.Namespace + "\nPVC " + r.Claim
}
