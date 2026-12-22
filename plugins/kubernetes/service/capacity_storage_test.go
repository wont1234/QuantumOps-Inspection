package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

func TestCapacityStorage(t *testing.T) {
	for _, tc := range []struct {
		driver, uid, kind string
		special           bool
	}{
		{"object.csi.aliyun.com", "current", "对象存储", true},
		{"ru.yandex.s3.csi", "current", "对象存储", true},
		{"object.csi.aliyun.com", "stale", "", false},
		{"unknown", "current", "", false},
		{"udisk.csi.ucloud.cn", "current", "云硬盘", false},
		{"localplugin.csi.alibabacloud.com", "current", "本地 LVM", false},
		{"rbd.csi.ceph.com", "current", "Ceph RBD", false},
		{"nfs.csi.k8s.io", "current", "NFS 共享存储", false},
	} {
		row := CapacityRow{Class: "default", State: "active", uid: "current", Namespace: "logging", Claim: "backup", UsedPct: 99, Level: 3, Hours: 1, InodePct: 95, Source: "Prometheus"}
		row.classifyStorage(capacityBinding{"logging", "backup", tc.uid, tc.driver})
		if row.StorageKind != tc.kind || row.specialStorage() != tc.special {
			t.Fatal(tc, row)
		}
		if tc.special && (row.Level != 0 || row.Hours != -1 || row.InodePct != -1 || row.UsedPct != -1 || row.Source != "") {
			t.Fatal(row)
		}
		if !tc.special && row.Level != 3 {
			t.Fatal("lost risk", row)
		}
	}
}

func TestCapacitySpecialPage(t *testing.T) {
	svc := &InspectionService{}
	rows := []CapacityRow{
		{StorageKind: "对象存储", State: "active", UsedPct: -1},
		{StorageKind: "对象存储", State: "waiting", UsedPct: -1},
		{State: "block", UsedPct: -1},
		{State: "active", UsedPct: -1, Class: "default"},
		{State: "active", UsedPct: 35},
	}
	svc.capacity.Store(uint(1), capacitySnapshot{at: time.Now(), rows: rows})
	for scope, n := range map[string]int{"missing": 1, "special": 3, "abnormal": 1, "all": 5} {
		page := svc.capacityPage([]models.Cluster{{ID: 1}}, nil, true, nil, 0, "", scope, 1)
		if page.Active != 2 || page.Gaps != 1 || page.Special != 3 || page.Matches != n || page.Total != 5 || page.Missing != 4 {
			t.Fatal(scope, page)
		}
	}
}

func TestCapacityPVList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/persistentvolumes" || r.Method != "GET" {
			t.Error(r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("continue") == "" {
			fmt.Fprint(w, `{"metadata":{"continue":"next"},"items":[]}`)
			return
		}
		fmt.Fprint(w, `{"items":[{"metadata":{"name":"fuse-1"},"spec":{"claimRef":{"namespace":"monitoring","name":"grafana","uid":"current"},"csi":{"driver":"object.csi.aliyun.com"}}}]}`)
	}))
	defer srv.Close()
	c, err := kubernetes.NewForConfig(&rest.Config{Host: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	result, err := capacityBindings(context.Background(), c)
	if err != nil || result["fuse-1"].driver != "object.csi.aliyun.com" {
		t.Fatal(err, result)
	}
}
