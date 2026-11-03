package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/ydcloud-dy/opshub/plugins/kubernetes/model"
)

func harmonyTestObject(namespace, name string, status map[string]interface{}) unstructured.Unstructured {
	return unstructured.Unstructured{Object: map[string]interface{}{
		"metadata": map[string]interface{}{"name": name, "namespace": namespace},
		"status":   status,
	}}
}

func TestSkipHarmonyResource(t *testing.T) {
	tests := []struct {
		kind, namespace, name string
		want                  bool
	}{
		{kind: "CloudComponent", namespace: "mystra-system", name: "agent", want: true},
		{kind: "CloudComponent", namespace: "platform", name: "service-acl", want: true},
		{kind: "ClusterAddon", namespace: "stellaris-system", name: "acl", want: true},
		{kind: "CloudComponent", namespace: "platform", name: "caas-core", want: false},
		{kind: "ClusterAddon", namespace: "stellaris-system", name: "etcd", want: false},
	}
	for _, tt := range tests {
		if got := skipHarmonyResource(tt.kind, tt.namespace, tt.name); got != tt.want {
			t.Errorf("skipHarmonyResource(%s,%s,%s)=%v, want %v", tt.kind, tt.namespace, tt.name, got, tt.want)
		}
	}
}

func TestStellarisNegativeConditions(t *testing.T) {
	now := time.Now()
	obj := harmonyTestObject("", "cluster-a", map[string]interface{}{
		"status": "online", "healthy": true,
		"lastReceiveHeartBeatTimestamp": now.Format(time.RFC3339),
		"conditions":                    []interface{}{map[string]interface{}{"type": "ETCDUnhealthy", "status": "False"}},
	})
	if got := evalStellarisCluster(obj, now); got.Status != model.CheckStatusSuccess {
		t.Fatalf("负向 condition=False 应为健康，实际=%s, issues=%s", got.Status, got.Detail)
	}
	obj.Object["status"].(map[string]interface{})["conditions"] = []interface{}{map[string]interface{}{"type": "ETCDUnhealthy", "status": "True"}}
	if got := evalStellarisCluster(obj, now); got.Status != model.CheckStatusError {
		t.Fatalf("负向 condition=True 应为异常，实际=%s", got.Status)
	}
}

func TestClusterAddonDoesNotUseSyncedAsHealth(t *testing.T) {
	now := time.Now()
	obj := harmonyTestObject("stellaris-system", "addon-a", map[string]interface{}{
		"status": "synced",
		"healthCheck": map[string]interface{}{
			"checkTime":  now.Format(time.RFC3339),
			"conditions": []interface{}{map[string]interface{}{"type": "ControllerUnHealthy", "status": "False"}},
			"endpoints":  []interface{}{map[string]interface{}{"name": "pod-a", "status": "notReady"}},
		},
	})
	got := evalStellarisAddon(obj, now)
	if got.Status != model.CheckStatusError || !strings.Contains(got.Detail, "pod-a") {
		t.Fatalf("synced 不能掩盖 Endpoint 异常: %+v", got)
	}
}

func TestCloudComponentMissingFieldsAreNotFalse(t *testing.T) {
	got := evalHarmonyCloudResource("CloudComponent", "platform", "component-a", map[string]interface{}{"phase": "Running"})
	if got.Status != model.CheckStatusSuccess {
		t.Fatalf("missing fields should not fail: %+v", got)
	}
}

func TestRedisOperatorFailureWithHealthyTopologyIsWarning(t *testing.T) {
	status := map[string]interface{}{
		"phase": "Failed", "redisPhase": "Running", "sentinelPhase": "Running",
		"reason": "sync failed, err: 401", "desiredReplicas": int64(2), "replicas": int64(2),
		"conditions": []interface{}{
			map[string]interface{}{"type": "master", "name": "redis-0", "status": "true"},
			map[string]interface{}{"type": "slave", "name": "redis-1", "status": "true"},
		},
		"LinkConditions": []interface{}{
			map[string]interface{}{"name": "redis-0", "masterLinkStatus": "nil"},
			map[string]interface{}{"name": "redis-1", "masterLinkStatus": "up"},
		},
	}
	inst := model.MiddlewareInstance{Type: "redis", Status: model.CheckStatusSuccess}
	got := evalHarmonyRedis(inst, status)
	if got.Status != model.CheckStatusWarning {
		t.Fatalf("拓扑健康但 Operator 同步失败应为 warning，实际=%s, issues=%v", got.Status, got.Issues)
	}
	if strings.Contains(strings.Join(got.Issues, " "), "401") {
		t.Fatalf("不应输出原始 reason: %v", got.Issues)
	}
	status["LinkConditions"] = []interface{}{map[string]interface{}{"name": "redis-1", "masterLinkStatus": "down"}}
	if got := evalHarmonyRedis(inst, status); got.Status != model.CheckStatusError {
		t.Fatalf("复制链路 down 应为 error，实际=%s", got.Status)
	}
}

func TestKafkaUppercaseConditionsRequireLeader(t *testing.T) {
	status := map[string]interface{}{
		"phase": "Running",
		"Conditions": []interface{}{
			map[string]interface{}{"type": "leader", "name": "broker-0", "status": "True"},
			map[string]interface{}{"type": "follower", "name": "broker-1", "status": "True"},
		},
	}
	inst := model.MiddlewareInstance{Type: "kafka", Status: model.CheckStatusSuccess}
	if got := evalHarmonyKafka(inst, status); got.Status != model.CheckStatusSuccess {
		t.Fatalf("大写 Conditions 健康拓扑应为 success，实际=%s, issues=%v", got.Status, got.Issues)
	}
	status["Conditions"] = []interface{}{map[string]interface{}{"type": "follower", "name": "broker-1", "status": "True"}}
	if got := evalHarmonyKafka(inst, status); got.Status != model.CheckStatusError {
		t.Fatalf("缺少 Leader 应为 error，实际=%s", got.Status)
	}
}

func TestElasticsearchSensitiveFieldsDoNotLeak(t *testing.T) {
	const secret = "test-only-sensitive-value"
	status := map[string]interface{}{
		"clusterStatus": "green", "readyReplicas": int64(3), "targetReplicas": int64(3),
		"elasticPassword": secret,
	}
	inst := model.MiddlewareInstance{Type: "elasticsearch", Status: model.CheckStatusSuccess}
	got := evalHarmonyElasticsearch(inst, status)
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), secret) || strings.Contains(string(data), "elasticPassword") {
		t.Fatalf("ES 敏感字段泄漏: %s", data)
	}
	if got.Status != model.CheckStatusSuccess {
		t.Fatalf("green 且副本就绪应为 success，实际=%s", got.Status)
	}
}

func TestMySQLReplicationStatus(t *testing.T) {
	status := map[string]interface{}{
		"phaseMysql": "Running",
		"conditions": []interface{}{map[string]interface{}{
			"type": "SyncSlave", "name": "mysql-1", "status": true,
			"slaveStatus": map[string]interface{}{"Slave_IO_Running": "Yes", "Slave_SQL_Running": "Yes", "Seconds_Behind_Master": "3"},
		}},
	}
	inst := model.MiddlewareInstance{Type: "mysql", Status: model.CheckStatusSuccess}
	if got := evalHarmonyMySQL(inst, status); got.Status != model.CheckStatusSuccess {
		t.Fatalf("健康复制状态应为 success，实际=%s, issues=%v", got.Status, got.Issues)
	}
}

func TestNodePoolOnlyUsesWhitelistedPodIdentity(t *testing.T) {
	obj := harmonyTestObject("", "default", map[string]interface{}{"conditions": []interface{}{map[string]interface{}{
		"reason": "PodScheduleUnexpected", "namespace": "harbor-system", "podName": "harbor-redis-2", "message": "sensitive-message-not-for-report",
	}}})
	got := evalNodePool(obj, time.Now())
	if got.Status != model.CheckStatusError || !strings.Contains(got.Detail, "harbor-system/harbor-redis-2") {
		t.Fatalf("NodePool 调度异常未识别: %+v", got)
	}
	if strings.Contains(got.Detail, "sensitive-message") {
		t.Fatalf("NodePool 原始 message 不应进入报告: %s", got.Detail)
	}
}
