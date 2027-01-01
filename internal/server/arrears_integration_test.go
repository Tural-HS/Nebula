package server

import (
	"context"
	"testing"
	"time"
)

// A late customer's months (ADR-0159): the balance is always the current
// month's, what is left of the closed ones is kept month by month.
func TestArrearsByMonth(t *testing.T) {
	e := newP1Env(t)
	e.setup()
	e.dueCycleFields()
	ctx := context.Background()
	today := e.today()
	month := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	at := func(back, day int) string { return lastDayOrDay(month.AddDate(0, -back, 0), day) }
	// The payment day is the last of the month: this month's has not passed
	// (but on that very day it counts).
	lastDay := ymd(today) == at(0, 31)

	e.must(200, "alice", "PUT", "/api/v1/workspaces/acme/projects/ACME/rules", map[string]any{
		"complete_fields": []string{}, "late_fields": []string{}, "report": map[string]any{"plan_field": "monthly", "remaining_field": "balance"}})
	e.must(200, "alice", "PUT", cyclePath, dueCycle(nil))
	add := func(title, due string, fields map[string]any) {
		fields["loan_date"] = "2020-01-31"
		e.must(201, "alice", "POST", items, map[string]any{"title": title, "due_date": due, "fields": fields})
	}
	add("Two months", at(2, 31), map[string]any{"monthly": 1315, "balance": 665})
	add("Paid", at(1, 31), map[string]any{"monthly": 500, "balance": 0, "paid": true})
	add("Waiting", at(1, 31), map[string]any{"monthly": 200, "balance": 200})
	get := func(n string) map[string]any { return e.must(200, "alice", "GET", items+"/"+n, nil).Body }
	bal := func(n string) any { return get(n)["fields"].(map[string]any)["balance"] }
	total := func(n string) any {
		d, _ := get(n)["debt"].(map[string]any)
		if d == nil {
			return nil
		}
		return d["total"]
	}
	tick := func() {
		t.Helper()
		if _, err := e.st.EmitCycleDueDates(ctx, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	extra := func(monthly float64) float64 {
		if lastDay {
			return monthly
		}
		return 0
	}

	e.must(201, "alice", "POST", cyclePath+"/close", map[string]any{})
	// On the first day every balance is the plan: the totals agree.
	for n, want := range map[string]float64{"1": 1315, "2": 500, "3": 200} {
		if bal(n) != want {
			t.Errorf("balance of %s: %v, want %v", n, bal(n), want)
		}
	}
	if got := total("1"); got != 665+1315+extra(1315) {
		t.Fatalf("debt: %v", get("1")["debt"])
	}
	if get("1")["due_date"] != at(2, 31) {
		t.Fatalf("moved: %v", get("1")["due_date"])
	}
	list := e.must(200, "alice", "GET", items, nil).Body["items"].([]any)
	found := false
	for _, x := range list {
		if it := x.(map[string]any); it["number"] == 1.0 {
			found = it["debt"] != nil
		}
	}
	if !found {
		t.Fatal("the list has no debt")
	}

	// The current month's balance leaves the closed months alone.
	e.must(200, "alice", "PATCH", items+"/1", map[string]any{"version": get("1")["version"], "fields": map[string]any{"balance": 1000}})
	if got := total("1"); got != 1980.0+extra(1000) {
		t.Fatalf("debt after a part payment of this month: %v", got)
	}

	// A closed month is corrected on its own, and audited.
	arrear := items + "/1/arrears/"
	e.must(200, "alice", "PUT", arrear+at(1, 31), map[string]any{"amount": 1300})
	if got := total("1"); got != 1965.0+extra(1000) {
		t.Fatalf("debt after a correction: %v", got)
	}
	if n := e.countEvents(`action = 'item.updated' AND payload->'changes' ? 'arrears.` + at(1, 31) + `'`); n != 1 {
		t.Fatalf("audit: %d", n)
	}
	for body, want := range map[float64]int{0: 409, -1: 422} {
		if r := e.call("alice", "PUT", arrear+at(2, 31), map[string]any{"amount": body}); r.Status != want {
			t.Errorf("amount %v: %d %s", body, r.Status, r.Raw)
		}
	}
	if r := e.call("alice", "PUT", arrear+at(5, 31), map[string]any{"amount": 1}); r.Status != 404 {
		t.Errorf("unknown month: %d", r.Status)
	}

	// Paying settles the first month; the next unpaid one follows.
	pay := func(n string, fields map[string]any) {
		t.Helper()
		fields["paid"] = true
		e.must(200, "alice", "PATCH", items+"/"+n, map[string]any{"version": get(n)["version"], "fields": fields})
		tick()
	}
	// What is left of this month stays as it was.
	pay("1", map[string]any{})
	if it := get("1"); it["due_date"] != at(1, 31) || it["fields"].(map[string]any)["paid"] != nil || total("1") != 1300.0+extra(1000) {
		t.Fatalf("after the first payment: %v", it)
	}
	// A rule may empty the balance on a payment: it is read from the journal.
	pay("1", map[string]any{"balance": nil})
	if it := get("1"); it["due_date"] != at(0, 31) || it["debt"] != nil || bal("1") != 1000.0 {
		t.Fatalf("after the second payment: %v", it)
	}

	// An item that is late in closed months without rows (moved there by
	// hand, or late before this table) gets them from the daily step, once.
	add("By hand", at(2, 31), map[string]any{"monthly": 100, "balance": 40})
	if got := total("4"); got != 140.0+extra(100) {
		t.Fatalf("before the step: %v", got)
	}
	tick()
	if bal("4") != 100.0 || total("4") != 140.0+extra(100) {
		t.Fatalf("after the step: %v %v", bal("4"), total("4"))
	}
	v := get("4")["version"]
	tick()
	if get("4")["version"] != v {
		t.Fatal("the step is not idempotent")
	}
}
