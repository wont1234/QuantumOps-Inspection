package server

import (
	"testing"
	"time"
)

func TestParseNextRunTimeUsesSharedCronAndSourceLocation(t *testing.T) {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 1, 10, 6, 30, 0, 0, location)
	got, err := ParseNextRunTime("30 6 * * *", from)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 1, 11, 6, 30, 0, 0, location)
	if !got.Equal(want) {
		t.Fatalf("ParseNextRunTime() = %s, want %s", got, want)
	}
	if got.Location() != location {
		t.Fatalf("ParseNextRunTime() location = %v, want %v", got.Location(), location)
	}
}

func TestParseNextRunTimeKeepsAliases(t *testing.T) {
	from := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	got, err := ParseNextRunTime("@daily", from)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 1, 11, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("ParseNextRunTime(@daily) = %s, want %s", got, want)
	}

	if _, err := ParseNextRunTime("invalid", from); err == nil {
		t.Fatal("expected an invalid expression error")
	}
}

func TestGetNextRunTimesKeepsEveryAndCountBehavior(t *testing.T) {
	from := time.Date(2026, 1, 10, 6, 30, 15, 0, time.UTC)
	got, err := GetNextRunTimes("@every 15m", from, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("GetNextRunTimes() returned %d times, want 3", len(got))
	}
	for i, next := range got {
		want := from.Add(time.Duration(i+1) * 15 * time.Minute)
		if !next.Equal(want) {
			t.Fatalf("time[%d] = %s, want %s", i, next, want)
		}
	}

	defaultCount, err := GetNextRunTimes("@every 15m", from, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(defaultCount) != 5 {
		t.Fatalf("default count = %d, want 5", len(defaultCount))
	}

	capped, err := GetNextRunTimes("@every 15m", from, 21)
	if err != nil {
		t.Fatal(err)
	}
	if len(capped) != 20 {
		t.Fatalf("capped count = %d, want 20", len(capped))
	}
}
