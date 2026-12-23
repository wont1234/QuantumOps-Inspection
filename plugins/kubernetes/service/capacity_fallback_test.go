package service

import (
	"context"
	"fmt"
	"github.com/ydcloud-dy/opshub/pkg/alertrelay"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

func TestCapacityProxyFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "GET" {
			t.Errorf("unexpected write %s", r.Method)
		}
		switch r.URL.Path {
		case "/api/v1/services":
			fmt.Fprint(w, `{"items":[{"metadata":{"namespace":"monitoring","name":"prometheus-main"},"spec":{"clusterIP":"10.1.1.1","selector":{"app":"prometheus"},"ports":[{"name":"web","port":9090}]}}]}`)
		case "/api/v1/namespaces/monitoring/services/http:prometheus-main:web/proxy/api/v1/query":
			if r.URL.Query().Get("query") == "" {
				t.Error("empty query")
			}
			fmt.Fprint(w, `{"status":"success","data":{"resultType":"vector","result":[{"metric":{"namespace":"dev","persistentvolumeclaim":"a","__name__":"kubelet_volume_stats_capacity_bytes"},"value":[0,"100"]},{"metric":{"namespace":"dev","persistentvolumeclaim":"a","__name__":"kubelet_volume_stats_available_bytes"},"value":[0,"60"]}]}}`)
		case "/api/v1/persistentvolumes":
			fmt.Fprint(w, `{"items":[]}`)
		case "/api/v1/persistentvolumeclaims":
			fmt.Fprint(w, `{"items":[{"metadata":{"namespace":"dev","name":"a"},"status":{"phase":"Bound"}},{"metadata":{"namespace":"dev","name":"b"},"status":{"phase":"Bound"}},{"metadata":{"namespace":"prod","name":"b"},"status":{"phase":"Bound"}}]}`)
		case "/api/v1/pods":
			fmt.Fprint(w, `{"items":[{"metadata":{"namespace":"dev","name":"db-0"},"spec":{"nodeName":"worker","containers":[{"name":"db","volumeMounts":[{"name":"data","mountPath":"/data"}]}],"volumes":[{"name":"data","persistentVolumeClaim":{"claimName":"b"}}]},"status":{"containerStatuses":[{"name":"db","state":{"running":{}}}]}}]}`)
		case "/api/v1/nodes":
			fmt.Fprint(w, `{"items":[{"metadata":{"name":"worker"}}]}`)
		case "/api/v1/nodes/worker/proxy/stats/summary":
			fmt.Fprintf(w, `{"pods":[{"podRef":{"namespace":"dev","name":"db-0"},"volume":[
 {"pvcRef":{"namespace":"dev","name":"a"},"time":%q,"capacityBytes":100,"availableBytes":0},
 {"pvcRef":{"namespace":"dev","name":"b"},"time":%q,"capacityBytes":100,"availableBytes":4},
 {"pvcRef":{"namespace":"dev","name":"b"},"time":"2020-01-01T00:00:00Z","capacityBytes":100,"availableBytes":0}]}]}`, time.Now().Format(time.RFC3339), time.Now().Format(time.RFC3339))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	client, err := kubernetes.NewForConfig(&rest.Config{Host: server.URL, QPS: 100, Burst: 100})
	if err != nil {
		t.Fatal(err)
	}
	svc := &InspectionService{clusterService: &ClusterService{clientsetCache: map[string]*kubernetes.Clientset{"1-admin": client}}}
	snap := svc.readCapacity(context.Background(), models.Cluster{ID: 1, Name: "dbs"}, 0, alertrelay.DefaultVolumePolicy())
	if snap.issue != "" || len(snap.rows) != 3 {
		t.Fatalf("%+v", snap)
	}
	a, b, unknown := snap.rows[0], snap.rows[1], snap.rows[2]
	if a.Source != "Prometheus" || a.Free != 60 || b.Source != "Kubelet" || b.Free != 4 || b.Level != 3 || b.Hours != -1 || unknown.UsedPct != -1 || unknown.MissingReason == "" {
		t.Fatalf("%+v", snap.rows)
	}
}

func TestCapacityProxyAmbiguity(t *testing.T) {
	svc := v1.Service{ObjectMeta: metav1.ObjectMeta{Name: "prometheus", Namespace: "a"}, Spec: v1.ServiceSpec{ClusterIP: "10.0.0.1", Selector: map[string]string{"app": "prometheus"}, Ports: []v1.ServicePort{{Port: 9090, Name: "web"}}}}
	other := svc
	other.Namespace = "b"
	if _, e := capacityPromService([]v1.Service{svc, other}); e == nil {
		t.Fatal("ambiguous services")
	}
	other.Name = "prometheus-operator"
	if endpoint, e := capacityPromService([]v1.Service{svc, other}); e != nil || !strings.Contains(endpoint, "/a/") {
		t.Fatal(endpoint, e)
	}
	ds := uint(5)
	if capacitySource(models.Cluster{MonitorDatasourceID: &ds}, map[uint]int{5: 2}) != 0 {
		t.Fatal("used shared data source")
	}
}
