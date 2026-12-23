package alertrelay

import (
	"github.com/ydcloud-dy/opshub/pkg/relaywire"
	"testing"
)

func TestGroupBindingAndRouting(t *testing.T) {
	c := RelayConfig{GroupCode: "123456abcdef", GroupExpires: 100, Enabled: true, PVC: true, Node: true, Resources: true}
	p := relaywire.Poll{Status: "ready", GroupID: "A", GroupCode: c.GroupCode, GroupCapable: true}
	c.acceptGroup(p, 100)
	if c.GroupID != "" {
		t.Fatal("expired")
	}
	c.acceptGroup(p, 99)
	p.GroupID = "B"
	c.acceptGroup(p, 99)
	if c.GroupID != "A" || c.GroupRef == "" || c.GroupCode != "" {
		t.Fatal("replay")
	}
	g := RelayIncident{Scope: groupPrefix + "pvc", Kind: "PVC", Level: 3}
	c.Mode = "both"
	if deliverable(c, g) {
		t.Fatal("untested")
	}
	c.GroupTested = true
	if !deliverable(c, g) {
		t.Fatal("urgent")
	}
	c.GroupCapable = false
	if deliverable(c, g) {
		t.Fatal("legacy client")
	}
	c.GroupCapable = true
	c.GroupPVC = 3
	g.Level = 2
	if deliverable(c, g) {
		t.Fatal("serious")
	}
	g.Level = 0
	if !deliverable(c, g) || g.due(1) {
		t.Fatal("recovery without delivery")
	}
	g.Sent, g.Confirmed = 3, 2
	if !g.due(1) {
		t.Fatal("recovery after downgrade")
	}
	if !routed(c, groupPrefix, "Node") || routed(c, groupPrefix, "CPU/内存") {
		t.Fatal("node defaults")
	}
	c.GroupResources = true
	if !routed(c, groupPrefix, "CPU/内存") {
		t.Fatal("resources")
	}
	c.Mode = "group"
	if routed(c, "nodes", "Node") || !routed(c, "", "test") {
		t.Fatal("group only")
	}
}
