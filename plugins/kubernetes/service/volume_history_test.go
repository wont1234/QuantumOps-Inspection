package service

import (
	"math"
	"testing"
)

func TestLocalForecastWindows(t *testing.T) {
	now := volumeHistory{ClusterID: 12, UID: "claim-a", SampleAt: 100000, Size: 1000, Free: 120, Source: "Kubelet"}
	history := []volumeHistory{}
	for j := 1; j <= 72; j++ {
		p := now
		p.SampleAt -= int64(j * 300)
		p.Free += int64(j)
		history = append(history, p)
	}
	estimate := func(past []volumeHistory) CapacityRow {
		r := CapacityRow{Hours: -1}
		estimateLocal(&r, now, past)
		return r
	}
	if r := estimate(history); math.Abs(r.Hours-10) > 0.001 || r.Window != 1 || r.Forecast != "本地快照" {
		t.Fatal(r)
	}
	if r := estimate(history[:11]); r.Hours != -1 || r.Forecast != "本地积累中" {
		t.Fatal(r)
	}
	if r := estimate(history[3:]); r.Hours != -1 {
		t.Fatal("gap")
	}
	history[71].Free += 72
	if r := estimate(history); r.Window != 6 || r.Hours != 5 {
		t.Fatal(r)
	}
	for _, change := range []func(*volumeHistory){
		func(p *volumeHistory) { p.UID = "other" }, func(p *volumeHistory) { p.ClusterID++ },
		func(p *volumeHistory) { p.Size-- }, func(p *volumeHistory) { p.Source = "Prometheus" },
	} {
		copyOf := append([]volumeHistory(nil), history...)
		change(&copyOf[3])
		if r := estimate(copyOf); r.Hours != -1 {
			t.Fatal(r)
		}
	}
	for i := range history {
		history[i].Free = now.Free
	}
	if r := estimate(history); r.Hours != -1 {
		t.Fatal("no growth")
	}
}
