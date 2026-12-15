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
}

func TestElasticsearchProbeUsesReachableEndpoint(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
