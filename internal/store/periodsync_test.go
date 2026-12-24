package store

import "testing"

func TestStartsNextPeriod(t *testing.T) {
	for _, c := range []struct {
		name, oldEnd, newEnd, start string
		want                        bool
	}{
		{"a week later corrects", "2031-12-31", "2032-01-08", "", false},
		{"a day under three months corrects", "2031-12-31", "2032-03-30", "", false},
		{"three months later", "2031-12-31", "2032-03-31", "", true},
		{"half a year later", "2031-12-31", "2032-06-30", "", true},
		{"a year later", "2031-12-31", "2032-12-31", "", true},
		{"start in the current period corrects", "2031-12-31", "2032-01-08", "2030-12-31", false},
		{"start at the old end", "2031-12-31", "2032-01-31", "2031-12-31", true},
		{"earlier", "2031-12-31", "2031-12-27", "", false},
		{"unchanged", "2031-12-31", "2031-12-31", "2031-12-31", false},
		{"first end date", "", "2031-12-31", "", false},
		{"end removed", "2031-12-31", "", "", false},
	} {
		if got := startsNextPeriod(c.oldEnd, c.newEnd, c.start); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
