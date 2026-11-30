package store

import (
	"testing"
	"time"
)

func TestPeriodAfter(t *testing.T) {
	d := func(s string) time.Time {
		v, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		start, end, want string
		hasStart         bool
	}{
		{"2025-12-04", "2026-12-04", "2027-12-04", true}, // a year
		{"2026-05-12", "2028-05-12", "2030-05-12", true}, // two years
		{"2026-01-31", "2026-07-31", "2027-01-31", true}, // six months
		{"2026-01-01", "2026-01-11", "2026-01-21", true}, // ten days
		{"", "2026-12-04", "2027-12-04", false},          // no start: a year
		{"2027-01-01", "2026-12-04", "2027-12-04", true}, // start after end: a year
	} {
		var start time.Time
		if c.hasStart {
			start = d(c.start)
		}
		if got := periodAfter(start, d(c.end), c.hasStart).Format(time.DateOnly); got != c.want {
			t.Errorf("%s–%s: got %s, want %s", c.start, c.end, got, c.want)
		}
	}
}
