package alertrelay

import (
	"testing"
)

func TestDelayAndRecovery(t *testing.T) {
	for _, tt := range []struct {
		kind  string
		level int
		delay int64
	}{
		{"PVC", 2, 600}, {"Node", 3, 60}, {"CPU/内存", 2, 300},
	} {
		i := RelayIncident{Kind: tt.kind}
		s := Sample{Kind: tt.kind, Level: tt.level}
		i.observe(s, 1)
		if i.due(tt.delay) {
			t.Fatal("early", tt)
		}
		for n := int64(30); n <= tt.delay; n += 30 {
			i.observe(s, n+1)
		}
		if !i.due(tt.delay + 1) {
			t.Fatal("not due", tt)
		}
		i.Sent, i.SentAt = i.Level, tt.delay+1
		if i.due(tt.delay + 2) {
			t.Fatal("duplicate")
		}
		s.Level = 0
		i.observe(s, tt.delay+31)
		if i.due(tt.delay + 31) {
			t.Fatal("early recovery")
		}
		i.observe(s, tt.delay+61)
		if !i.due(tt.delay + 61) {
			t.Fatal("missing recovery")
		}
	}
	i := RelayIncident{Kind: "PVC"}
	s := Sample{Kind: "PVC", Level: 3}
	i.observe(s, 1)
	if i.due(1) {
		t.Fatal("unconfirmed forecast")
	}
	i.observe(s, 301)
	if !i.due(301) || i.due(2000) {
		t.Fatal("stale forecast")
	}
}
