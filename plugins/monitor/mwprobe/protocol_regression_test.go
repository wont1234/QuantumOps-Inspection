package mwprobe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kfake"
)

func TestKafkaProbeProductionAndFetch(t *testing.T) {
	const topic = "opshub-probe-test"
	cluster, err := kfake.NewCluster(kfake.NumBrokers(2), kfake.SeedTopics(2, topic))
	if err != nil {
		t.Fatal(err)
	}
	defer cluster.Close()
	report := Run(context.Background(), Target{Type: "kafka", Addrs: cluster.ListenAddrs(),
		Timeout: 5 * time.Second, Params: map[string]string{"topic": topic}, AllowWrite: true})
	if !report.Success {
		t.Fatalf("Kafka 探测失败: %+v", report)
	}
	var writeOK, fetchOK bool
	for _, stage := range report.Stages {
		writeOK = writeOK || stage.Key == StageKeyWrite && stage.Status == StatusOK
		fetchOK = fetchOK || stage.Name == "消费回读" && stage.Status == StatusOK
	}
	if !writeOK || !fetchOK {
		t.Fatalf("缺少生产或回读阶段: %+v", report)
	}
}

func TestZooKeeperDigestRFC2831(t *testing.T) {
	const nonce = "OA6MG9tEQGm2hh"
	const cnonce = "OA6MHXh6VqTrRk"
	const uri = "imap/elwood.innosoft.com"
	for _, tc := range []struct {
		client   bool
		expected string
	}{
		{true, "d388dad90d4bbd760a152321f2143af7"},
		{false, "ea40f60335c427b5527b84dbabcdfffd"},
	} {
		if got := digestResponse("chris", "elwood.innosoft.com", "secret", nonce, cnonce, uri, tc.client); got != tc.expected {
			t.Fatalf("摘要计算错误: got %s want %s", got, tc.expected)
		}
	}
	fields, err := digestDirectives(`realm="zookeeper",nonce="n,\"x",qop="auth,auth-int",algorithm=md5-sess`)
	if err != nil || fields["nonce"] != `n,"x` || !containsDigestQOP(fields["qop"]) {
		t.Fatalf("challenge 解析错误: %v, %v", fields, err)
	}
}

func TestRocketMQFastJSONBrokerIDs(t *testing.T) {
	var route rocketRoute
	err := parseRocketRoute([]byte(`{"brokerDatas":[{"brokerName":"master","brokerAddrs":{0:"10.0.0.3:10911",1:"10.0.0.4:10911"}}]}`), &route)
	if err != nil || len(route.Brokers) != 1 || route.Brokers[0].Addrs["0"] != "10.0.0.3:10911" {
		t.Fatalf("路由解析错误: %+v, %v", route, err)
	}
	_, masters, names := rocketEndpoints(route)
	if len(masters) != 1 || names[masters[0]] != "master · ID 0" || names["10.0.0.4:10911"] != "master · ID 1" {
		t.Fatalf("Broker 名称或编号错误: %v", names)
	}
	route = rocketRoute{Cluster: map[string]rocketBroker{"broker-b": {Addrs: map[string]string{"0": "10.0.0.8:10911"}}}}
	_, _, names = rocketEndpoints(route)
	if names["10.0.0.8:10911"] != "broker-b · ID 0" {
		t.Fatalf("未使用集群路由名称: %v", names)
	}
}

func TestElasticsearchProbeUsesReachableEndpoint(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_cluster/health" {
			_, _ = w.Write([]byte(`{"status":"green","cluster_name":"test"}`))
			return
		}
		_, _ = w.Write([]byte(`{"version":{"number":"8.0"},"cluster_name":"test"}`))
	}))
	defer server.Close()
	addr := strings.TrimPrefix(server.URL, "https://")
	report := Run(t.Context(), Target{Type: "elasticsearch", Addrs: []string{"127.0.0.1:1", addr},
		TLS: true, TLSInsecure: true, Timeout: 3 * time.Second})
	if !report.Success || report.Stages[0].Status != StatusWarn {
		t.Fatalf("应在首地址不可达时探测第二个地址: %+v", report)
	}
}

func TestElasticsearchRejectsGenericJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer server.Close()
	report := Run(t.Context(), Target{Type: "elasticsearch", Addrs: []string{strings.TrimPrefix(server.URL, "http://")}})
	if report.Success || report.RootCode != RootHandshakeFailed {
		t.Fatalf("普通 JSON 不应被判为 ES 握手成功: %+v", report)
	}
}

func TestTCPSeparatesPortReachabilityFromTLSFailure(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer server.Close()
	target := Target{Type: "tcp", TLS: true, Addrs: []string{strings.TrimPrefix(server.URL, "https://")}, Timeout: 3 * time.Second}
	report := Run(t.Context(), target)
	if report.Success || report.RootCode != RootHandshakeFailed || report.Stages[0].Status != StatusOK {
		t.Fatalf("TLS 证书错误不应被判为 TCP 不通: %+v", report)
	}
}

func TestPostgresProbeIgnoresProcessCredentials(t *testing.T) {
	t.Setenv("PGUSER", "platform-user")
	t.Setenv("PGPASSWORD", "platform-password")
	t.Setenv("PGSSLMODE", "prefer")
	cfg, err := postgresProbeConfig(Target{Type: "postgresql", TLS: true}, "192.0.2.1:5432", "postgres")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.User != "postgres" || cfg.Password != "" || cfg.TLSConfig == nil ||
		cfg.TLSConfig.InsecureSkipVerify || cfg.TLSConfig.ServerName != "192.0.2.1" || len(cfg.Fallbacks) != 0 {
		t.Fatal("探测配置继承了进程凭证或 TLS 降级选项")
	}
}
