package worktime

import (
	"testing"
	"time"

	"github.com/Tural-HS/Nebula/internal/recur"
)

// fintez is shaped like FinTez's calendar (ADR-0068): Sunday off only, and a
// holiday on Wednesday 2026-12-31.
func fintez(t *testing.T) Clock {
	t.Helper()
	baku, err := time.LoadLocation("Asia/Baku")
	if err != nil {
		t.Fatal(err)
	}
	cal, err := recur.NewCalendar([]time.Weekday{time.Sunday},
		[]time.Time{time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return Clock{Cal: cal, Loc: baku, Hours: DefaultHours}
}

func at(c Clock, s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, c.Loc)
	if err != nil {
		panic(err)
	}
	return t
}

func TestAdd(t *testing.T) {
	c := fintez(t)
	h := time.Hour
	cases := []struct {
		from string
		d    time.Duration
		want string
	}{
		{"2026-12-14 10:00", 4 * h, "2026-12-14 14:00"},                     // Monday, same day
		{"2026-12-14 15:00", 4 * h, "2026-12-15 10:00"},                     // spills into Tuesday
		{"2026-12-14 14:00", 4 * h, "2026-12-14 18:00"},                     // ends exactly at closing
		{"2026-12-14 07:30", 4 * h, "2026-12-14 13:00"},                     // before opening: counts from 09:00
		{"2026-12-14 20:00", 4 * h, "2026-12-15 13:00"},                     // after closing
		{"2026-12-19 16:00", 4 * h, "2026-12-21 11:00"},                     // Saturday works, Sunday off
		{"2026-12-20 12:00", 4 * h, "2026-12-21 13:00"},                     // sent on Sunday
		{"2026-12-30 16:00", 4 * h, "2027-01-01 11:00"},                     // the 31st is a holiday
		{"2026-12-14 10:00", 2 * DefaultHours.Length(), "2026-12-16 10:00"}, // two working days
		{"2026-12-14 10:00", 0, "2026-12-14 10:00"},
	}
	for _, tc := range cases {
		got, ok := c.Add(at(c, tc.from), tc.d)
		if !ok || !got.Equal(at(c, tc.want)) {
			t.Errorf("Add(%s, %s) = %s, %v; want %s", tc.from, tc.d, got.In(c.Loc).Format("2006-01-02 15:04"), ok, tc.want)
		}
	}
}

func TestBetween(t *testing.T) {
	c := fintez(t)
	cases := []struct {
		a, b string
		want time.Duration
	}{
		{"2026-12-14 10:00", "2026-12-14 14:00", 4 * time.Hour},
		{"2026-12-14 15:00", "2026-12-15 10:00", 4 * time.Hour},
		{"2026-12-19 16:00", "2026-12-21 11:00", 4 * time.Hour},     // over Sunday
		{"2026-12-14 20:00", "2026-12-15 08:00", 0},                 // the night
		{"2026-12-14 10:00", "2026-12-14 10:00", 0},                 // empty
		{"2026-12-15 10:00", "2026-12-14 10:00", 0},                 // reversed
		{"2026-12-14 09:00", "2026-12-21 09:00", 6 * 9 * time.Hour}, // a week: six working days
		{"2026-12-30 09:00", "2027-01-01 09:00", 9 * time.Hour},     // holiday on the 31st
	}
	for _, tc := range cases {
		if got := c.Between(at(c, tc.a), at(c, tc.b)); got != tc.want {
			t.Errorf("Between(%s, %s) = %s; want %s", tc.a, tc.b, got, tc.want)
		}
	}
}

// Add and Between are inverses for a start inside working hours.
func TestAddBetweenInverse(t *testing.T) {
	c := fintez(t)
	start := at(c, "2026-12-14 09:00")
	for m := 0; m < 30*9*60; m += 37 {
		from := start.Add(time.Duration(m) * time.Minute)
		for _, d := range []time.Duration{time.Minute, 4 * time.Hour, 18 * time.Hour, 200 * time.Hour} {
			end, ok := c.Add(from, d)
			if !ok {
				t.Fatalf("Add(%s, %s) failed", from, d)
			}
			if got := c.Between(from, end); got != d {
				t.Fatalf("Between(%s, Add(..., %s)=%s) = %s", from, d, end, got)
			}
		}
	}
}

func TestHoursValidate(t *testing.T) {
	for _, h := range []Hours{{9 * 60, 9 * 60}, {18 * 60, 9 * 60}, {-1, 600}, {600, 24*60 + 1}, {600, 630}} {
		if h.Validate() == nil {
			t.Errorf("%v accepted", h)
		}
	}
	for _, h := range []Hours{DefaultHours, {0, 24 * 60}, {8 * 60, 9 * 60}} {
		if err := h.Validate(); err != nil {
			t.Errorf("%v: %v", h, err)
		}
	}
}

// A nil calendar is Saturday and Sunday off; a nil location is UTC.
func TestZeroClock(t *testing.T) {
	c := Clock{Hours: DefaultHours}
	fri := time.Date(2026, 12, 18, 17, 0, 0, 0, time.UTC)
	got, ok := c.Add(fri, 2*time.Hour)
	if want := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC); !ok || !got.Equal(want) {
		t.Fatalf("got %s", got)
	}
}
