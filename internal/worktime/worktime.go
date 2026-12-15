// Package worktime measures and adds working time (ADR-0126): the working
// hours of each working day of a workspace calendar (ADR-0027, ADR-0068),
// in the workspace's time zone. A request sent on Friday at 17:00 with four
// working hours left is due on Monday at 12:00 when Saturday is a working
// day off and Sunday is the weekend.
package worktime

import (
	"errors"
	"time"

	"github.com/Tural-HS/Nebula/internal/recur"
)

// Hours is the working day as minutes after local midnight: [Start, End).
type Hours struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// DefaultHours is 09:00–18:00.
var DefaultHours = Hours{Start: 9 * 60, End: 18 * 60}

// minDay bounds a working day from below: an hour, so that the day loops
// below always make progress through a deadline.
const minDay = 60

// maxDays bounds every day loop: a working-time sum or deadline never looks
// further than ten years (requests are due within one, see the store).
const maxDays = 3660

// Validate reports whether h is a usable working day.
func (h Hours) Validate() error {
	if h.Start < 0 || h.End > 24*60 || h.Start >= h.End {
		return errors.New("the working day must start before it ends, within one day")
	}
	if h.End-h.Start < minDay {
		return errors.New("the working day must be at least one hour long")
	}
	return nil
}

// Length is one full working day.
func (h Hours) Length() time.Duration { return time.Duration(h.End-h.Start) * time.Minute }

// Clock is a workspace's working time: its calendar (nil: Saturday and
// Sunday off), time zone and working hours.
type Clock struct {
	Cal   *recur.Calendar
	Loc   *time.Location
	Hours Hours
}

func (c Clock) loc() *time.Location {
	if c.Loc == nil {
		return time.UTC
	}
	return c.Loc
}

// window is the working interval of the local day that starts at day
// (local midnight); ok is false on a non-working day.
func (c Clock) window(day time.Time) (from, to time.Time, ok bool) {
	if !c.Cal.IsWorkday(recur.Date(day)) {
		return time.Time{}, time.Time{}, false
	}
	y, m, d := day.Date()
	from = time.Date(y, m, d, 0, c.Hours.Start, 0, 0, c.loc())
	to = time.Date(y, m, d, 0, c.Hours.End, 0, 0, c.loc())
	return from, to, true
}

func (c Clock) midnight(t time.Time) time.Time {
	y, m, d := t.In(c.loc()).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, c.loc())
}

func nextDay(day time.Time) time.Time {
	y, m, d := day.Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, day.Location())
}

// Between is the working time in [a, b); zero when b is not after a.
func (c Clock) Between(a, b time.Time) time.Duration {
	if !b.After(a) {
		return 0
	}
	var sum time.Duration
	day := c.midnight(a)
	for range maxDays {
		if !day.Before(b) {
			break
		}
		if from, to, ok := c.window(day); ok {
			lo, hi := later(from, a), earlier(to, b)
			if hi.After(lo) {
				sum += hi.Sub(lo)
			}
		}
		day = nextDay(day)
	}
	return sum
}

// Add is the instant d of working time after t. Zero d returns t itself; a
// positive d lands inside (or at the end of) a working window, so four
// working hours from 15:00 are 10:00 the next working day. ok is false when
// the search runs past maxDays, which a valid calendar never does for the
// deadlines the store allows.
func (c Clock) Add(t time.Time, d time.Duration) (time.Time, bool) {
	if d <= 0 {
		return t, true
	}
	day := c.midnight(t)
	for range maxDays {
		if from, to, ok := c.window(day); ok {
			start := later(from, t)
			if to.After(start) {
				avail := to.Sub(start)
				if d <= avail {
					return start.Add(d), true
				}
				d -= avail
			}
		}
		day = nextDay(day)
	}
	return time.Time{}, false
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
