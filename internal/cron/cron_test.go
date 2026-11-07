package cron_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ydcloud-dy/opshub/internal/cron"
)

func TestParseAndValidate(t *testing.T) {
	valid := []string{
		"*/15 8-18/2 1,15 * 1-5",
		"0 0 * * 7",
		"@daily",
		"@weekly",
		"@every 15m",
	}
	for _, expr := range valid {
		t.Run("valid_"+expr, func(t *testing.T) {
			schedule, err := cron.Parse(expr)
			if err != nil {
				t.Fatalf("Parse(%q) error: %v", expr, err)
			}
			if schedule == nil {
				t.Fatalf("Parse(%q) returned a nil schedule", expr)
			}
			if err := cron.Validate(expr); err != nil {
				t.Fatalf("Validate(%q) error: %v", expr, err)
			}
		})
	}

	invalid := []string{
		"",
		"* * * *",
		"60 * * * *",
		"*/0 * * * *",
		"1-5-7/2 * * * *",
		"0 0 * * 8",
		"@every 1s",
		"@every invalid",
	}
	for _, expr := range invalid {
		t.Run("invalid_"+expr, func(t *testing.T) {
			if _, err := cron.Parse(expr); err == nil {
				t.Fatalf("Parse(%q) unexpectedly succeeded", expr)
			}
			if err := cron.Validate(expr); err == nil {
				t.Fatalf("Validate(%q) unexpectedly succeeded", expr)
			}
		})
	}
}

func TestScheduleNextDailyWeeklyAndFields(t *testing.T) {
	tests := []struct {
		name string
		expr string
		from time.Time
		want time.Time
	}{
		{
			name: "daily_is_strictly_after",
			expr: "30 6 * * *",
			from: time.Date(2026, 1, 10, 6, 30, 0, 0, time.UTC),
			want: time.Date(2026, 1, 11, 6, 30, 0, 0, time.UTC),
		},
		{
			name: "weekly_sunday_seven",
			expr: "0 0 * * 7",
			from: time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC),
			want: time.Date(2026, 1, 11, 0, 0, 0, 0, time.UTC),
		},
		{
			name: "weekly_sunday_in_range",
			expr: "0 0 * * 1-7",
			from: time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC),
			want: time.Date(2026, 1, 11, 0, 0, 0, 0, time.UTC),
		},
		{
			name: "weekly_sunday_step",
			expr: "0 0 * * 7/2",
			from: time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC),
			want: time.Date(2026, 1, 11, 0, 0, 0, 0, time.UTC),
		},
		{
			name: "range_and_step",
			expr: "*/15 9-17 * * 1-5",
			from: time.Date(2026, 1, 9, 16, 50, 0, 0, time.UTC),
			want: time.Date(2026, 1, 9, 17, 0, 0, 0, time.UTC),
		},
		{
			name: "weekday_range_skips_weekend",
			expr: "*/15 9-17 * * 1-5",
			from: time.Date(2026, 1, 9, 17, 45, 0, 0, time.UTC),
			want: time.Date(2026, 1, 12, 9, 0, 0, 0, time.UTC),
		},
		{
			name: "list_and_range_step",
			expr: "5,20-30/5 8-10 * * 1,3,5",
			from: time.Date(2026, 1, 7, 9, 25, 0, 0, time.UTC),
			want: time.Date(2026, 1, 7, 9, 30, 0, 0, time.UTC),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			schedule, err := cron.Parse(tt.expr)
			if err != nil {
				t.Fatal(err)
			}
			got, err := schedule.Next(tt.from)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Equal(tt.want) {
				t.Fatalf("Next(%q, %s) = %s, want %s", tt.expr, tt.from, got, tt.want)
			}
			if !got.After(tt.from) {
				t.Fatalf("next time %s is not strictly after %s", got, tt.from)
			}
		})
	}
}

func TestScheduleNextEvery(t *testing.T) {
	from := time.Date(2026, 1, 10, 6, 30, 15, 123, time.UTC)
	schedule, err := cron.Parse("@every 15m")
	if err != nil {
		t.Fatal(err)
	}
	got, err := schedule.Next(from)
	if err != nil {
		t.Fatal(err)
	}
	if want := from.Add(15 * time.Minute); !got.Equal(want) {
		t.Fatalf("Next(@every) = %s, want %s", got, want)
	}
}

func TestNextUsesIANATimezoneAndIsStrict(t *testing.T) {
	from := time.Date(2026, 1, 15, 13, 59, 59, 0, time.UTC)
	got, err := cron.Next("0 9 * * *", from, "America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 1, 15, 14, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("next = %s, want %s", got, want)
	}
	if got.Location().String() != "America/New_York" {
		t.Fatalf("next location = %q, want America/New_York", got.Location())
	}

	next, err := cron.Next("0 9 * * *", got, "America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	if want := want.Add(24 * time.Hour); !next.Equal(want) {
		t.Fatalf("next from scheduled minute = %s, want %s", next, want)
	}
}

func TestNextRejectsInvalidTimezone(t *testing.T) {
	from := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	got, err := cron.Next("0 9 * * *", from, "Mars/Olympus")
	if err == nil {
		t.Fatal("expected an invalid timezone error")
	}
	if !got.IsZero() {
		t.Fatalf("next = %s, want zero time on error", got)
	}
	if !strings.Contains(err.Error(), "Mars/Olympus") {
		t.Fatalf("timezone error %q does not identify the invalid zone", err)
	}
}

func TestNextDSTSpringForward(t *testing.T) {
	from := time.Date(2026, 3, 7, 12, 0, 0, 0, time.UTC)
	got, err := cron.Next("30 2 * * *", from, "America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	location, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 3, 9, 2, 30, 0, 0, location)
	if !got.Equal(want) {
		t.Fatalf("next across spring DST = %s, want %s (skip nonexistent March 8 02:30)", got, want)
	}
}

func TestNextDSTFallBack(t *testing.T) {
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	first, err := cron.Next("30 1 * * *", from, "America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC); !first.Equal(want) {
		t.Fatalf("first repeated 01:30 = %s, want %s", first, want)
	}

	second, err := cron.Next("30 1 * * *", first, "America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 11, 1, 6, 30, 0, 0, time.UTC); !second.Equal(want) {
		t.Fatalf("second repeated 01:30 = %s, want %s", second, want)
	}
	if !second.After(first) {
		t.Fatalf("second occurrence %s is not strictly after first %s", second, first)
	}
}
