package alertrelay

import "testing"

func TestCollectionOnceAndRecovery(t *testing.T) {
	i := RelayIncident{Kind: "采集"}
	s := Sample{Kind: i.Kind, Level: 2}
	for now := int64(100); now < 400; now += 30 {
		i.observe(s, now)
		if i.due(now) {
			t.Fatal("early")
		}
	}
	i.observe(s, 400)
	if !i.due(400) {
		t.Fatal("not announced")
	}
	i.Sent, i.SentAt = 2, 400
	i.observe(s, 20000)
	if i.due(20000) {
		t.Fatal("repeated")
	}
	s.Level = 0
	i.observe(s, 20030)
	if i.due(20030) {
		t.Fatal("premature")
	}
	i.observe(s, 20060)
	if !i.due(20060) {
		t.Fatal("recovery lost")
	}
	i.Paused = true
	if i.due(20060) {
		t.Fatal("paused")
	}
	i.observe(s, 20090)
	if i.due(20090) {
		t.Fatal("no reconfirmation")
	}
}
