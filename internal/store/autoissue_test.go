package store

import (
	"testing"
	"time"
)

func TestHandStart(t *testing.T) {
	d := func(s string) time.Time {
		v, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		name, anchor string
		months       int
		today, end   string
	}{
		{"day before the payment day", "2031-07-23", 1, "2031-12-22", "2031-12-23"},
		{"payment day: the next period", "2031-07-23", 1, "2031-12-23", "2032-01-23"},
		{"day after", "2031-07-23", 1, "2031-12-24", "2032-01-23"},
		{"already paid for today", "2031-12-23", 1, "2031-12-23", "2032-01-23"},
		{"three months, still running", "2031-11-23", 3, "2031-12-23", "2032-02-23"},
		{"three months, ending today", "2031-09-23", 3, "2031-12-23", "2032-03-23"},
		{"short month", "2031-01-31", 1, "2031-02-28", "2031-03-28"},
	} {
		today := d(c.today)
		start := handStart(scheduleStart(d(c.anchor), c.months, today), c.months, today)
		if got := addMonths(start, c.months).Format(time.DateOnly); got != c.end {
			t.Errorf("%s: ends %s, want %s", c.name, got, c.end)
		}
	}
}
