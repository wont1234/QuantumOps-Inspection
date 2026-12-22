package server

import (
	v1 "k8s.io/api/core/v1"
	"strings"
	"testing"
)

func TestNodeReadyError(t *testing.T) {
	n := &v1.Node{}
	n.Status.Conditions = []v1.NodeCondition{{Type: v1.NodeDiskPressure}, {Type: v1.NodeReady, Status: v1.ConditionFalse, Reason: "KubeletNotReady", Message: "container runtime network not ready"}}
	got := readyError(n)
	for _, want := range []string{"Ready=False", "KubeletNotReady", "network not ready"} {
		if !strings.Contains(got, want) {
			t.Fatal(got)
		}
	}
	c := &n.Status.Conditions[1]
	c.Status = v1.ConditionUnknown
	c.Reason = "NodeStatusUnknown"
	c.Message = "heartbeat lost\nAuthorization: Bearer example"
	got = readyError(n)
	if !strings.Contains(got, "Ready=Unknown") || strings.Contains(got, "example") {
		t.Fatal(got)
	}
	c.Status = v1.ConditionTrue
	if !strings.Contains(readyError(n), "不一致") {
		t.Fatal(readyError(n))
	}
}
