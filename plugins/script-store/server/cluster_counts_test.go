package server

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerticalCounts(t *testing.T) {
	dir := t.TempDir()
	s := inventoryFixture()
	input := "\ufeff集群,MySQL,Redis,PostgreSQL,Elasticsearch,RocketMQ,ZooKeeper,Kafka,Nacos,RabbitMQ,MongoDB,合计\r\n" +
		"GDC测试,28,59,7,6,19,4,3,25,2,3,156\r\n" +
		"龙兴测试,0,0,0,0,0,0,0,0,0,0*,0*\r\n" +
		"已获取小计,28,59,7,6,19,4,3,25,2,3*,156\r\n"
	path := filepath.Join(dir, "middleware_count.csv")
	if err := os.WriteFile(path, []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	console := clusterCounts(&s, dir)
	if !strings.Contains(console, "GDC测试") || strings.Contains(console, "已获取小计") {
		t.Fatal(console)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "middleware_by_cluster.csv"))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(raw), "\ufeff"))).ReadAll()
	if err != nil || len(rows) != 23 || rows[0][0] != "GDC测试" || rows[1][1] != "28" || rows[10][1] != "3" || rows[12][0] != "龙兴测试" || rows[22][1] != "0*" {
		t.Fatal(rows, err)
	}
	original, err := os.ReadFile(path)
	if err != nil || string(original) != input {
		t.Fatal("original changed")
	}
	s.Content = "other"
	if clusterCounts(&s, dir) != "" {
		t.Fatal("unrelated script")
	}
}
