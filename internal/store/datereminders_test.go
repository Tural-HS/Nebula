package store

import (
	"testing"
	"time"

	"github.com/Tural-HS/Nebula/internal/recur"
)

func day(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// sundayOff is a calendar with only Sunday off and the 31 December and
// 1 January holidays.
func sundayOff(t *testing.T) *recur.Calendar {
	t.Helper()
	cal, err := recur.NewCalendar([]time.Weekday{time.Sunday},
		[]time.Time{day(t, "2026-12-31"), day(t, "2027-01-01")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return cal
}

// The horizon of a working-day rule (ADR-0124) with Sunday off.
func TestReminderHorizonWorkdays(t *testing.T) {
	cal := sundayOff(t)
	for _, tc := range []struct {
		today    string
		days     int
		workdays bool
		want     string
	}{
		// Friday: Saturday is a working day, Sunday is skipped, so a Monday
		// due date is announced on Friday, a Tuesday one is not yet.
		{"2026-12-11", 2, true, "2026-12-14"},
		// Saturday announces Tuesday: its calendar reminder day (two days
		// before) would be the Sunday; it moves to Saturday.
		{"2026-12-12", 2, true, "2026-12-15"},
		// Sunday (a day off still runs the scheduler): nothing new beyond
		// what Saturday announced and Monday will.
		{"2026-12-13", 2, true, "2026-12-15"},
		// Month and year end: the 31st and the 1st are holidays, the
		// Saturday counts, the Sunday does not.
		{"2026-12-30", 2, true, "2027-01-04"},
		{"2026-12-30", 1, true, "2027-01-02"},
		// Calendar days are unchanged.
		{"2026-12-12", 2, false, "2026-12-14"},
		{"2026-12-30", 7, false, "2027-01-06"},
	} {
		got, ok := reminderHorizon(cal, day(t, tc.today), tc.days, tc.workdays)
		if !ok || got.Format(time.DateOnly) != tc.want {
			t.Errorf("reminderHorizon(%s, %d, %v) = %s %v, want %s", tc.today, tc.days, tc.workdays, got.Format(time.DateOnly), ok, tc.want)
		}
	}
}

// reminderDay is the days-th working day before due, by brute force.
func reminderDay(cal *recur.Calendar, due time.Time, days int) time.Time {
	d := due
	for days > 0 {
		d = d.AddDate(0, 0, -1)
		if cal.IsWorkday(d) {
			days--
		}
	}
	return d
}

// A date is within the horizon exactly when its reminder day has come:
// the property EmitDateDueReminders relies on, for every day of two months
// (a month end, holidays and weekends included) and lead times 1 to 5.
func TestReminderHorizonMatchesReminderDay(t *testing.T) {
	cal := sundayOff(t)
	start := day(t, "2026-12-01")
	for i := range 62 {
		today := start.AddDate(0, 0, i)
		for days := 1; days <= 5; days++ {
			h, ok := reminderHorizon(cal, today, days, true)
			if !ok {
				t.Fatalf("no horizon for %s", today.Format(time.DateOnly))
			}
			for j := range 15 {
				due := today.AddDate(0, 0, j)
				in := !due.After(h)
				if came := !reminderDay(cal, due, days).After(today); in != came {
					t.Fatalf("today %s, %d working days, due %s: in horizon %v, reminder day %s",
						today.Format(time.DateOnly), days, due.Format(time.DateOnly), in, reminderDay(cal, due, days).Format(time.DateOnly))
				}
			}
		}
	}
}
