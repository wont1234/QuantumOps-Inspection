package service

import (
	"context"
	"encoding/json"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCapacityPlatformIdentity(t *testing.T) {
	const resource = "kingb-597998445c"
	const platform = "kingbase-gls-t-2"
	const pod = resource + "-kingbase-1"
	const claim = "data-" + pod
	const ns = "kubeblocks-cloud-ns"
	makePod := func(space, name, instance string) v1.Pod {
		p := v1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: space, Labels: map[string]string{
			platformLabel: instance, "app.kubernetes.io/instance": resource, "workloads.kubeblocks.io/instance": resource + "-kingbase",
		}}}
		p.Spec.NodeName = "worker"
		p.Spec.Volumes = []v1.Volume{{Name: "data", VolumeSource: v1.VolumeSource{PersistentVolumeClaim: &v1.PersistentVolumeClaimVolumeSource{ClaimName: claim}}}}
		p.Spec.Containers = []v1.Container{{Name: "db", VolumeMounts: []v1.VolumeMount{{Name: "data"}}}}
		p.Status.ContainerStatuses = []v1.ContainerStatus{{Name: "db", State: v1.ContainerState{Running: &v1.ContainerStateRunning{}}}}
		return p
	}
	old := makePod(ns, "old", "old-instance")
	old.Status.Phase = v1.PodSucceeded
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v1.PodList{Items: []v1.Pod{old, makePod(ns, pod, platform), makePod("other", pod, "other-instance")}})
	}))
	defer srv.Close()
	client, err := kubernetes.NewForConfig(&rest.Config{Host: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	index, err := podVolumeIndex(context.Background(), client)
	if err != nil {
		t.Fatal(err)
	}
	pvc := &v1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: claim, Namespace: ns}}
	bind := func(refs []volumeReference) CapacityRow {
		r := capacityRow(pvc, nil, nil, time.Now())
		r.bindVolume(pvc, refs, true)
		return r
	}
	refs := index[ns+"/"+claim]
	r := bind(refs)
	if r.Instance != platform || r.ResourceName != resource || r.Workload != resource+"-kingbase" || r.Pod != pod || r.Engine != "Kingbase" || r.State != "active" {
		t.Fatal(r)
	}
	if !strings.Contains(r.alertIdentity(), "实例 "+platform) || !strings.Contains(r.alertIdentity(), "PVC "+claim) {
		t.Fatal(r.alertIdentity())
	}
	s := &InspectionService{}
	s.capacity.Store(uint(1), capacitySnapshot{at: time.Now(), rows: []CapacityRow{r}})
	for _, q := range []string{resource, platform, claim, pod} {
		page := s.capacityPage([]models.Cluster{{ID: 1}}, nil, true, nil, 0, q, "all", 1)
		if page.Matches != 1 {
			t.Fatal(q, page)
		}
	}
	other := makePod(ns, "shared", "other-instance")
	if mixed := bind(append(refs, podVolumeRef(&other, "data"))); mixed.Instance != "" || mixed.InstanceSource != "conflict" {
		t.Fatal(mixed)
	}
	missing := makePod(ns, pod, "")
	if x := bind([]volumeReference{podVolumeRef(&missing, "data")}); x.Instance != "" || x.ResourceName != resource {
		t.Fatal(x)
	}
	pvc.Labels = map[string]string{platformLabel: platform}
	if x := bind(nil); x.Instance != platform {
		t.Fatal(x)
	}
}
func TestDefaultStorageScope(t *testing.T) {
	for _, name := range []string{"gdc-middleware-t", "dbs", "lxgc-DevOps-t", "DEVPos", "中间件"} {
		if !capacityEnabled(models.Cluster{Alias: name}) {
			t.Fatal(name)
		}
	}
	off := `{"capacityMode":"off"}`
	if capacityEnabled(models.Cluster{Name: "service"}) || capacityEnabled(models.Cluster{Name: "devops", InspectionConfig: &off}) {
		t.Fatal("范围错误")
	}
	for _, kind := range []string{"Prometheus", "Redis", "Kingbase", "MySQL", "Postgres", "Elasticsearch", "MongoDB", "RabbitMQ", "Kafka", "RocketMQ", "ZooKeeper", "Nacos"} {
		if detectVolumeEngine(strings.ToLower(kind)+"-data") != kind {
			t.Fatal(kind)
		}
	}
}
