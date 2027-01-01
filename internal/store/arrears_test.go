package store

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

// Synthetic data only.
func TestDebtByMonth(t *testing.T) {
	f := debtFields{plan: "monthly", rest: "balance"}
	day, paid := "pay_day", "paid"
	c := CycleInput{DueDayField: &day, PaidField: &paid, Refill: []CycleRefill{{Target: "balance", Source: "monthly"}}}
	item := func(due string, kv ...string) cycleItem {
		it := cycleItem{number: 1, open: true, due: &due, fields: map[string]json.RawMessage{
			"pay_day": json.RawMessage(`"2031-01-05"`), "monthly": json.RawMessage(`600`)}}
		for i := 0; i < len(kv); i += 2 {
			it.fields[kv[i]] = json.RawMessage(kv[i+1])
		}
		return it
	}
	months := func(a ...Arrear) []Arrear { return a }
	for name, tc := range map[string]struct {
		it     cycleItem
		closed []Arrear
		today  string
		ended  string
		total  float64
		want   []Arrear
	}{
		"one month": {it: item("2031-10-05", "balance", "600"), today: "2031-11-04", total: 600, want: months(Arrear{Day: "2031-10-05", Amount: 600})},
		"two months, the first partly paid": {it: item("2031-10-05", "balance", "250"), today: "2031-11-10", total: 850,
			want: months(Arrear{Day: "2031-10-05", Amount: 250, Partly: true}, Arrear{Day: "2031-11-05", Amount: 600})},
		"empty balance: the whole month": {it: item("2031-10-05"), today: "2031-10-10", total: 600, want: months(Arrear{Day: "2031-10-05", Amount: 600})},
		"cents and the last day": {it: item("2031-01-31", "pay_day", `"2031-01-31"`, "monthly", "0.1", "balance", "0.2"), today: "2031-02-28", total: 0.3,
			want: months(Arrear{Day: "2031-01-31", Amount: 0.2}, Arrear{Day: "2031-02-28", Amount: 0.1})},
		"closed months, this one not due": {it: item("2031-10-05", "balance", "600"), today: "2031-12-04", total: 650,
			closed: months(Arrear{Day: "2031-10-05", Amount: 50}, Arrear{Day: "2031-11-05", Amount: 600}),
			want:   months(Arrear{Day: "2031-10-05", Amount: 50, Partly: true, Closed: true}, Arrear{Day: "2031-11-05", Amount: 600, Closed: true})},
		"closed months and this one": {it: item("2031-10-05", "balance", "400"), today: "2031-12-05", total: 450,
			closed: months(Arrear{Day: "2031-10-05", Amount: 50}, Arrear{Day: "2031-11-05", Amount: 0}),
			want:   months(Arrear{Day: "2031-10-05", Amount: 50, Partly: true, Closed: true}, Arrear{Day: "2031-12-05", Amount: 400, Partly: true})},
		"the lease ended": {it: item("2031-10-05", "balance", "600"), today: "2032-02-10", ended: "2031-11-20", total: 1200,
			want: months(Arrear{Day: "2031-10-05", Amount: 600}, Arrear{Day: "2031-11-05", Amount: 600})},
		"paid": {it: item("2031-10-05", "balance", "600", "paid", "true"), today: "2031-11-10"},
	} {
		today, err := time.Parse(time.DateOnly, tc.today)
		if err != nil {
			t.Fatal(err)
		}
		d := f.debt(c, tc.it, tc.closed, today, tc.ended)
		if tc.want == nil {
			if d != nil {
				t.Errorf("%s: %+v", name, d)
			}
			continue
		}
		if d == nil || d.Total != tc.total || !reflect.DeepEqual(d.Months, tc.want) {
			t.Errorf("%s: %+v", name, d)
		}
	}
}
