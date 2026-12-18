package server

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ydcloud-dy/opshub/plugins/kubernetes/data/models"
	kube "github.com/ydcloud-dy/opshub/plugins/kubernetes/service"
	"github.com/ydcloud-dy/opshub/plugins/monitor/model"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"k8s.io/client-go/rest"
)

const promServicePath = "/api/v1/namespaces/monitoring/services/http:prometheus-main:web/proxy"
const promVector = `{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[1,"1"]}]}}`

func TestRegisteredPromDiscoveryAndQuery(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer sample" {
			t.Error("未使用集群凭据")
		}
		switch r.URL.Path {
		case "/api/v1/services":
			fmt.Fprint(w, `{"items":[
 {"metadata":{"namespace":"monitoring","name":"prometheus-main"},"spec":{"clusterIP":"10.0.0.1","selector":{"app":"prometheus"},"ports":[{"name":"web","port":9090},{"name":"https","port":443}]}},
 {"metadata":{"namespace":"monitoring","name":"prometheus-operated"},"spec":{"clusterIP":"None","selector":{"app":"prometheus"},"ports":[{"port":9090}]}},
 {"metadata":{"namespace":"monitoring","name":"prometheus-exporter"},"spec":{"clusterIP":"10.0.0.2","selector":{"app":"exporter"},"ports":[{"port":9090}]}}]}`)
		case promServicePath + "/api/v1/query":
			if r.URL.Query().Get("query") != "vector(1)" {
				t.Error("未携带 PromQL")
			}
			fmt.Fprint(w, promVector)
		default:
			t.Errorf("意外请求 %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	cfg := &rest.Config{Host: srv.URL, BearerToken: "sample", TLSClientConfig: rest.TLSClientConfig{CAData: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})}}
	options, err := kube.DiscoverPromEndpoints(context.Background(), cfg)
	if err != nil || len(options) != 2 || options[0].Key != promServicePath {
		t.Fatalf("发现结果 %v %v", options, err)
	}
	if err := verifyRegisteredProm(context.Background(), cfg, "https://old.invalid"+options[0].Key); err != nil {
		t.Fatal(err)
	}
	if _, _, err := kube.PromProxyRequest(context.Background(), cfg, options[0].Key, "/api/v1/nodes", nil); err == nil {
		t.Fatal("代理未限制请求路径")
	}
}

func TestPromRejectInvalidResponses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"status":"success","data":{"resultType":"vector","result":[]}}`)
	}))
	defer srv.Close()
	if err := verifyRegisteredProm(context.Background(), &rest.Config{Host: srv.URL}, promServicePath); err == nil {
		t.Fatal("空样本不能用于验证")
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("readonly_user", true)
	(&DataSourceHandler{}).SyncRegisteredProm(c)
	if w.Code != 403 {
		t.Fatal("只读权限未拦截")
	}
}

func TestPromFirstRequestParams(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("query") != "up" || r.URL.Query().Get("step") != "30" {
			t.Error("缺少查询参数")
		}
		fmt.Fprint(w, promVector)
	}))
	defer srv.Close()
	ds := model.DataSource{URL: srv.URL, Timeout: 5, Type: "prometheus"}
	_, _, err := (&DataSourceHandler{}).doDataSourceRequest(context.Background(), &ds, http.MethodGet, "/api/v1/query_range", map[string]string{"query": "up", "step": "30"}, nil)
	if err != nil {
		t.Fatal(err)
	}
}

// 使用 MySQL 方言和内存连接记录写入顺序，不依赖外部数据库。
type promTestDB struct {
	bound      bool
	race       bool
	committed  bool
	rolledBack bool
	inserts    int
	config     string
}

func (d *promTestDB) Connect(context.Context) (driver.Conn, error) { return d, nil }
func (d *promTestDB) Driver() driver.Driver                        { return d }
func (d *promTestDB) Open(string) (driver.Conn, error)             { return d, nil }
func (d *promTestDB) Begin() (driver.Tx, error)                    { return d, nil }
func (d *promTestDB) Commit() error                                { d.committed = true; return nil }
func (d *promTestDB) Rollback() error                              { d.rolledBack = true; return nil }
func (d *promTestDB) Close() error                                 { return nil }
func (d *promTestDB) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}

type promTestRow struct {
	cols []string
	data []driver.Value
}

func (r *promTestRow) Columns() []string { return r.cols }
func (r *promTestRow) Close() error      { return nil }
func (r *promTestRow) Next(v []driver.Value) error {
	if r.data == nil {
		return io.EOF
	}
	copy(v, r.data)
	r.data = nil
	return nil
}
func (d *promTestDB) QueryContext(_ context.Context, q string, _ []driver.NamedValue) (driver.Rows, error) {
	switch {
	case strings.Contains(q, "k8s_clusters"):
		var bound driver.Value
		if d.bound {
			bound = int64(8)
		}
		return &promTestRow{[]string{"id", "name", "kube_config", "monitor_datasource_id"}, []driver.Value{int64(1), "example", d.config, bound}}, nil
	case strings.Contains(q, "count(*)"):
		return &promTestRow{[]string{"count(*)"}, []driver.Value{int64(0)}}, nil
	case strings.Contains(q, "registered_cluster_id"):
		return &promTestRow{cols: []string{"id"}}, nil
	}
	return nil, fmt.Errorf("unexpected query %s", q)
}

type promInsert struct{}

func (promInsert) RowsAffected() (int64, error) { return 1, nil }

func (promInsert) LastInsertId() (int64, error) { return 8, nil }
func (d *promTestDB) ExecContext(_ context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	if strings.HasPrefix(q, "INSERT INTO") && strings.Contains(q, "monitor_datasources") && strings.Contains(q, "registered_cluster_id") {
		for _, a := range args {
			if a.Value == d.config {
				return nil, errors.New("复制了集群凭据")
			}
		}
		d.inserts++
		return promInsert{}, nil
	}
	if strings.HasPrefix(q, "UPDATE") && strings.Contains(q, "monitor_datasource_id IS NULL") {
		if d.race {
			return driver.RowsAffected(0), nil
		}
		return driver.RowsAffected(1), nil
	}
	return nil, fmt.Errorf("unexpected write %s", q)
}
func promDB(t *testing.T, conn *promTestDB) *gorm.DB {
	pool := sql.OpenDB(conn)
	t.Cleanup(func() { pool.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: pool, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	return db
}
func TestPromBindTransaction(t *testing.T) {
	cluster := models.Cluster{ID: 1, Name: "example", KubeConfig: "secret-example"}
	opt := kube.PromEndpoint{Namespace: "monitoring", Service: "prometheus-main", Port: 9090, Key: promServicePath}
	for _, c := range []*promTestDB{{}, {bound: true}, {race: true}} {
		c.config = cluster.KubeConfig
		err := bindRegisteredProm(promDB(t, c), cluster, "https://old.invalid", opt)
		fail := c.bound || c.race
		if (err != nil) != fail || c.committed == fail || c.rolledBack != fail || c.bound != (c.inserts == 0) {
			t.Fatalf("事务异常 %+v %v", c, err)
		}
	}
}
func TestPromUsesRotatedCredentials(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer rotated" || r.URL.Path != promServicePath+"/api/v1/query" {
			t.Error("未使用当前凭据和入口")
		}
		fmt.Fprint(w, promVector)
	}))
	defer srv.Close()
	raw := fmt.Sprintf(`apiVersion: v1
kind: Config
clusters:
- name: local
  cluster: {server: "%s", insecure-skip-tls-verify: true}
contexts:
- name: local
  context: {cluster: local, user: local}
current-context: local
users:
- name: local
  user: {token: rotated}
`, srv.URL)
	db := promDB(t, &promTestDB{config: raw})
	id := uint(1)
	ds := model.DataSource{RegisteredClusterID: &id, Type: "prometheus", Timeout: 5, URL: "https://old.invalid" + promServicePath}
	if err := NewDataSourceHandler(db).testDataSource(context.Background(), &ds); err != nil {
		t.Fatal(err)
	}
}
