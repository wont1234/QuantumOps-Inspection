package service

import (
	"context"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// 仅保留驱动和双向绑定标识，不缓存卷属性、凭据引用或挂载参数。
type capacityBinding struct {
	namespace, claim, uid, driver string
}

func capacityBindings(ctx context.Context, client kubernetes.Interface) (map[string]capacityBinding, error) {
	sub, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out := map[string]capacityBinding{}
	opts := metav1.ListOptions{Limit: 500}
	for {
		list, err := client.CoreV1().PersistentVolumes().List(sub, opts)
		if err != nil {
			return nil, err
		}
		for i := range list.Items {
			pv := &list.Items[i]
			ref := pv.Spec.ClaimRef
			if ref == nil || ref.UID == "" {
				continue
			}
			b := capacityBinding{namespace: ref.Namespace, claim: ref.Name, uid: string(ref.UID)}
			switch {
			case pv.Spec.CSI != nil:
				b.driver = pv.Spec.CSI.Driver
			case pv.Spec.NFS != nil:
				b.driver = "kubernetes.io/nfs"
			}
			out[pv.Name] = b
		}
		if list.Continue == "" {
			return out, nil
		}
		opts.Continue = list.Continue
	}
}

func (r *CapacityRow) classifyStorage(b capacityBinding) {
	if b.uid != "" && b.uid == r.uid && b.namespace == r.Namespace && b.claim == r.Claim {
		r.Driver = b.driver
	}
	switch r.Driver {
	case "object.csi.aliyun.com", "ru.yandex.s3.csi":
		r.StorageKind = "对象存储"
	case "localplugin.csi.alibabacloud.com":
		r.StorageKind = "本地 LVM"
	case "udisk.csi.ucloud.cn":
		r.StorageKind = "云硬盘"
	case "rbd.csi.ceph.com":
		r.StorageKind = "Ceph RBD"
	case "kubernetes.io/nfs", "nfs.csi.k8s.io":
		r.StorageKind = "NFS 共享存储"
	}
	if r.State == "block" {
		r.StorageKind = "原始块设备"
	}
	if !r.specialStorage() {
		return
	}
	// 对象挂载的文件系统统计无法证明桶配额，原始块设备没有文件系统水位。
	r.targets = nil
	r.fallback = false
	r.UsedPct, r.InodePct, r.Hours = -1, -1, -1
	r.Size, r.Free, r.Window, r.Level = 0, 0, 0, 0
	r.Source = ""
}

func (r CapacityRow) specialStorage() bool {
	return r.StorageKind == "对象存储" || r.State == "block"
}
