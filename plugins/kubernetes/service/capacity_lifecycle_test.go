package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
)

func TestCapacityLifecycle(t *testing.T) {
	p := &v1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "redis", UID: "old"}}
	check := func(expected string) volumeReference {
		t.Helper()
		ref := podVolumeRef(p, "data")
		if ref.state != expected {
			t.Fatalf("want %s got %+v", expected, ref)
		}
		return ref
	}
	check("unscheduled")
	p.Spec.NodeName = "worker"
	p.Spec.Containers = []v1.Container{{Name: "broker", VolumeMounts: []v1.VolumeMount{{Name: "data"}}}}
	p.Status.ContainerStatuses = []v1.ContainerStatus{{Name: "broker", State: v1.ContainerState{Waiting: &v1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}}}
	check("waiting")
	p.Status.Phase = v1.PodFailed
	check("finished")
	now := metav1.Now()
	p.DeletionTimestamp = &now
	old := check("terminating")
	p.DeletionTimestamp = nil
	p.Name = "live"
	p.UID = "new"
	p.Status.Phase = v1.PodRunning
	p.Status.ContainerStatuses[0].State = v1.ContainerState{Running: &v1.ContainerStateRunning{}}
	live := check("active")
	pvc := &v1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "pgdata-test1-1", UID: "p1"}}
	bind := func(ok bool, refs ...volumeReference) CapacityRow {
		row := CapacityRow{UsedPct: -1, InodePct: -1, Hours: -1}
		row.bindVolume(pvc, refs, ok)
		return row
	}
	row := bind(true, live, old)
	if row.State != "active" || row.Pod != "live" || len(row.targets) != 1 || row.targets["worker/live"] != "new" || row.Engine != "Postgres" {
		t.Fatal(row)
	}
	if bind(false).State != "unknown" || bind(true).State != "idle" {
		t.Fatal("idle classification")
	}
	mode := v1.PersistentVolumeBlock
	pvc.Spec.VolumeMode = &mode
	if bind(true, live).State != "block" {
		t.Fatal("block device")
	}
}

func TestCapacityGroups(t *testing.T) {
	now := time.Now()
	rows := []CapacityRow{{State: "idle", uid: "a", Requested: 500, UsedPct: -1}, {State: "active", uid: "b", UsedPct: -1}, {State: "waiting", UsedPct: -1}, {State: "unknown", UsedPct: -1}, {State: "active", UsedPct: 90, Level: 2}}
	trackCapacity(now, rows, capacitySnapshot{at: now.Add(-5 * time.Minute), rows: []CapacityRow{{uid: "a", IdleSince: 10, LastActive: 8}}})
	if rows[0].IdleSince != 10 || rows[0].LastActive != 8 || rows[1].LastActive != now.Unix() {
		t.Fatal(rows)
	}
	svc := &InspectionService{}
	svc.capacity.Store(uint(1), capacitySnapshot{at: now, rows: rows})
	for _, scope := range []string{"idle", "abnormal", "missing", "unknown", "risk"} {
		page := svc.capacityPage([]models.Cluster{{ID: 1}}, nil, true, nil, 0, "", scope, 1)
		if page.Active != 2 || page.Gaps != 1 || page.IdleBytes != 500 || page.Matches != 1 || page.Missing != 4 || page.Total != 5 {
			t.Fatal(scope, page)
		}
		b, _ := json.Marshal(page)
		if !strings.Contains(string(b), `"idleBytes":500`) {
			t.Fatal(string(b))
		}
	}
	next := []CapacityRow{{State: "idle", uid: "other"}}
	trackCapacity(now, next, capacitySnapshot{at: now, rows: rows})
	if next[0].LastActive != 0 || next[0].IdleSince != now.Unix() {
		t.Fatal("reused history")
	}
}

func TestRegisteredPromProxyStatus(t *testing.T) {
	for _, tc := range []struct {
		code             int
		detail, expected string
	}{
		{503, "no endpoints available for service", "无可用后端"},
		{503, "no service port 9090", "端口不匹配"},
		{503, "backend", "暂不可用"},
		{403, "forbidden", "权限"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.code)
			fmt.Fprintf(w, `{"message":"%s private-details"}`, tc.detail)
		}))
		_, status, err := PromProxyRequest(context.Background(), &rest.Config{Host: srv.URL}, "/api/v1/namespaces/monitoring/services/http:prometheus-svc:http-web/proxy", "/api/v1/query", nil)
		srv.Close()
		if status != tc.code || err == nil || !strings.Contains(err.Error(), tc.expected) || strings.Contains(err.Error(), "private-details") {
			t.Fatal(status, err)
		}
	}
}
