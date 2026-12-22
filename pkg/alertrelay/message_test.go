package alertrelay

import (
	"strings"
	"testing"
)

func TestStratosMessage(t *testing.T) {
	i := RelayIncident{Kind: "Node"}
	s := Sample{Kind: "Node", Cluster: "dbs", Level: 3, Detail: "节点 node-1\n状态 NodeNotReady · Ready=False · KubeletNotReady · network not ready"}
	i.observe(s, 1000)
	got := message([]RelayIncident{i}, 1060)
	for _, want := range []string{"Stratos", "节点状态", "NodeNotReady", "KubeletNotReady", "network not ready", "持续 1 分钟", "北京时间"} {
		if !strings.Contains(got, want) {
			t.Fatal(got)
		}
	}
	s.Level = 0
	s.Detail = "节点 node-1"
	i.observe(s, 1120)
	i.observe(s, 1150)
	got = message([]RelayIncident{i}, 1200)
	if !strings.Contains(got, "已恢复") || !strings.Contains(got, "持续 2 分钟") || strings.Contains(got, "建议") {
		t.Fatal(got)
	}
	if message([]RelayIncident{{Kind: "test"}}, 1) != "test" {
		t.Fatal("unexpected test message")
	}
	a := RelayIncident{Kind: "PVC", Level: 3, Detail: "PVC logging/data · Elasticsearch\n空间 87.2%\n预计 2.3 小时耗尽"}
	if !strings.Contains(message([]RelayIncident{a}, 100), "索引保留策略") {
		t.Fatal("missing hint")
	}
	if !strings.Contains(message([]RelayIncident{a, a}, 100), "2 项") {
		t.Fatal("missing group count")
	}
}
