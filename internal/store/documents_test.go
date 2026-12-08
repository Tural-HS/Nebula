package store

import (
	"strings"
	"testing"
	"time"

	"github.com/Tural-HS/Nebula/internal/doctemplate"
)

func TestAddMonthsClampsToMonthEnd(t *testing.T) {
	d := func(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 0, 0, 0, 0, time.UTC) }
	for _, tc := range []struct {
		from   time.Time
		months int
		want   time.Time
	}{
		{d(2026, 12, 8), 1, d(2027, 1, 8)},
		{d(2027, 1, 31), 1, d(2027, 2, 28)},
		{d(2028, 1, 31), 1, d(2028, 2, 29)},
		{d(2027, 3, 31), 1, d(2027, 4, 30)},
		{d(2027, 8, 31), 6, d(2028, 2, 29)},
		{d(2027, 5, 15), 12, d(2028, 5, 15)},
	} {
		if got := addMonths(tc.from, tc.months); !got.Equal(tc.want) {
			t.Errorf("addMonths(%s, %d) = %s, want %s", tc.from.Format(time.DateOnly), tc.months, got.Format(time.DateOnly), tc.want.Format(time.DateOnly))
		}
	}
}

func TestUnwatchedContent(t *testing.T) {
	ps := []doctemplate.Placeholder{{Name: "title"}, {Name: "key"}, {Name: "today"}, {Name: "field.vin"}, {Name: "field.vin", Filter: "upper"}, {Name: "field.plate"}}
	for _, tc := range []struct {
		name      string
		reapprove bool
		watched   []string
		want      string
	}{
		{"off", false, nil, "fields.plate,fields.vin,title"},
		{"everything", true, nil, ""},
		{"listed", true, []string{"title", "fields.vin", "fields.plate"}, ""},
		{"partial", true, []string{"fields.vin"}, "fields.plate,title"},
	} {
		if got := strings.Join(unwatchedContent(tc.reapprove, tc.watched, ps), ","); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}
