package store

import (
	"strings"
	"testing"
	"time"
)

func TestLabelMonths(t *testing.T) {
	for label, want := range map[string]int{"1 ay": 1, "3 ay": 3, " 12 ay": 12, "6": 6, "120 months": 120} {
		if got, ok := labelMonths(label); !ok || got != want {
			t.Errorf("%q: %d %v, want %d", label, got, ok, want)
		}
	}
	for _, label := range []string{"Üç ay", "0 ay", "121 ay", "", "ay 3", "1000 ay"} {
		if got, ok := labelMonths(label); ok {
			t.Errorf("%q: %d accepted", label, got)
		}
	}
}

func TestSchedulePaidUntil(t *testing.T) {
	d := func(s string) time.Time { x, _ := time.Parse(time.DateOnly, s); return x }
	for _, c := range []struct{ anchor, today, want string }{
		{"2027-01-05", "2027-01-03", "2027-02-05"}, // paid early
		{"2027-01-05", "2027-01-10", "2027-02-05"}, // paid late
		{"2027-01-31", "2027-01-31", "2027-02-28"}, // month end clamps
		{"2026-11-05", "2027-01-10", "2027-02-05"}, // very late: the period covering today
	} {
		if got := (schedule{anchor: d(c.anchor), today: d(c.today)}).paidUntil(); got.Format(time.DateOnly) != c.want {
			t.Errorf("%s on %s: %s, want %s", c.anchor, c.today, got.Format(time.DateOnly), c.want)
		}
	}
}

func TestWarningText(t *testing.T) {
	no := "ETL-105"
	got := warningText("Etibarnamə", "2027-03-05", []ValidDocument{
		{Key: "ETB-7", Title: "Müştəri", DocNumber: &no, Start: "2026-12-05", End: "2027-03-05"},
		{Key: "ETB-8", Title: "Sürücü", End: "2027-03-05"},
	})
	for _, want := range []string{"05.03.2027 tarixinə qədər", "ETL-105 (ETB-7) — Müştəri, 05.12.2026 – 05.03.2027", "ETB-8 — Sürücü, 05.03.2027", "Avtomatik ləğv edilmir"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}
