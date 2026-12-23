package alertrelay

import "testing"

func TestVolumeNotificationTiming(t *testing.T) {
	i := RelayIncident{Kind: "PVC"}
	s := Sample{Kind: "PVC", Level: 2, DelaySeconds: 600, RepeatSeconds: 43200}
	i.observe(s, 1000)
	i.observe(s, 1300)
	if i.due(1600) {
		t.Fatal("clock alone cannot confirm")
	}
	i.observe(s, 1600)
	if !i.due(1600) {
		t.Fatal("confirmed severe")
	}
	i.Sent, i.SentAt = 2, 1600
	s.PolicyVersion++
	for n := int64(1900); n <= 2500; n += 300 {
		i.observe(s, n)
	}
	if i.due(2500) {
		t.Fatal("saving should preserve cooldown")
	}
	s.Level, s.Immediate, s.DelaySeconds, s.RepeatSeconds = 3, true, 0, 7200
	i.observe(s, 2800)
	if !i.due(2800) {
		t.Fatal("escalation blocked")
	}
	i.Sent, i.SentAt, i.SentFree = 3, 2800, 100
	s.MeasuredFree = 49
	i.observe(s, 3400)
	if i.due(3400) {
		t.Fatal("early reminder too soon")
	}
	i.observe(s, 3700)
	if !i.due(3700) {
		t.Fatal("free halved")
	}
	i.Accelerated = true
	if i.due(3700) {
		t.Fatal("duplicate reminder")
	}
	s.Level = 0
	i.observe(s, 4000)
	if i.due(4000) {
		t.Fatal("premature recovery")
	}
	i.observe(s, 4300)
	if !i.due(4300) {
		t.Fatal("missing recovery")
	}
}
