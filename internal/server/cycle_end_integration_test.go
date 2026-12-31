package server

import (
	"context"
	"strconv"
	"testing"
	"time"
)

// Payments that end with the lease (ADR-0157): a closed lease's customer gets
// no new month, stays for the month they paid in, and is made passive once
// that month is closed. An unpaid month due before the lease closed stays.
func TestCycleEndsWithLease(t *testing.T) {
	e := newP1Env(t)
	e.setup()
	e.dueCycleFields()
	ctx := context.Background()
	today := e.today()
	thisMonth := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	lastDue := ymd(thisMonth.AddDate(0, -1, 9)) // the 10th of last month

	reg := e.must(201, "alice", "POST", "/api/v1/workspaces/acme/projects", map[string]any{"key": "LEASE", "name": "Müqavilələr"}).Body
	leases := "/api/v1/workspaces/acme/projects/LEASE/items"
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "car", "name": "NV nömrəsi", "type": "text"})
	e.must(200, "alice", "PUT", bindPath("task", "car"), map[string]any{})
	var done string
	for _, it := range e.must(200, "carol", "GET", "/api/v1/workspaces/acme/item-types", nil).Body["item_types"].([]any) {
		for _, s := range it.(map[string]any)["statuses"].([]any) {
			if st := s.(map[string]any); it.(map[string]any)["key"] == "task" && st["category"] == "done" {
				done = st["id"].(string)
			}
		}
	}

	pay := func(title, car, due string, paid bool) {
		e.must(201, "alice", "POST", items, map[string]any{"title": title, "due_date": due,
			"fields": map[string]any{"loan_date": "2025-04-10", "car": car, "paid": paid, "monthly": 100, "balance": 100}})
	}
	lease := func(title, car string, closed bool) {
		it := e.must(201, "alice", "POST", leases, map[string]any{"title": title, "fields": map[string]any{"car": car}}).Body
		if closed {
			e.must(200, "alice", "PATCH", leases+"/"+strconv.Itoa(int(it["number"].(float64))), map[string]any{"version": it["version"], "status_id": done})
		}
	}
	future := ymd(today.AddDate(0, 0, 20))
	pay("Bitən", "10-AA-001", lastDue, true)          // 1: paid last month, lease closed
	pay("Davam edən", "10-AA-002", lastDue, true)     // 2: lease open
	pay("Yeni sahib", "10-AA-001", lastDue, true)     // 3: the same car, another customer: open
	pay("Borclu", "10-AA-004", lastDue, false)        // 4: closed, still owes an earlier month
	pay("Vaxtı çatmayan", "10-AA-005", future, false) // 5: closed before the payment day
	pay("Qayıdan", "10-AA-006", lastDue, true)        // 6: one lease closed, a new one open
	lease("bitən ", "10-AA-001", true)
	lease("Davam edən", "10-AA-002", false)
	lease("Yeni sahib", "10-AA-001", false)
	lease("Borclu", "10-AA-004", true)
	lease("Vaxtı çatmayan", "10-AA-005", true)
	lease("Qayıdan", "10-AA-006", true)
	lease("Qayıdan", "10-AA-006", false)

	cfg := func(over map[string]any) map[string]any {
		c := dueCycle(nil)
		c["end_project_id"], c["end_match"] = reg["id"], "car"
		for k, v := range over {
			c[k] = v
		}
		return c
	}
	for i, bad := range []map[string]any{
		cfg(map[string]any{"end_match": nil}),
		cfg(map[string]any{"end_match": "nope"}),
		cfg(map[string]any{"end_match": "loan_date"}),
		cfg(map[string]any{"end_project_id": "00000000-0000-0000-0000-000000000001"}),
		cfg(map[string]any{"due_day_field": nil, "paid_field": nil}),
	} {
		if r := e.call("alice", "PUT", cyclePath, bad); r.Status != 422 {
			t.Errorf("case %d: %d %s", i, r.Status, r.Raw)
		}
	}
	c := e.must(200, "alice", "PUT", cyclePath, cfg(nil)).Body
	ended := c["ended"].([]any)
	if c["end_match"] != "car" || len(ended) != 3 {
		t.Fatalf("cycle: %v", c)
	}
	for i, n := range []float64{1, 4, 5} {
		if x := ended[i].(map[string]any); x["number"] != n || x["on"] != ymd(today) {
			t.Fatalf("ended: %v (today %s)", ended, ymd(today))
		}
	}

	get := func(n int) map[string]any {
		return e.must(200, "alice", "GET", items+"/"+strconv.Itoa(n), nil).Body
	}
	step := func(want int) {
		t.Helper()
		if n, err := e.st.EmitCycleDueDates(ctx, time.Now()); err != nil || n != want {
			t.Fatalf("daily step: n=%d (want %d) err=%v", n, want, err)
		}
	}
	// Last month is not closed yet: item 1's payment is still to be saved.
	// Item 5 owes nothing: its payment day is after the lease closed.
	step(1)
	if get(5)["passive"] != true || get(1)["passive"] != false {
		t.Fatalf("before the close: %v / %v", get(1), get(5))
	}
	step(0)

	cl := e.must(201, "alice", "POST", cyclePath+"/close", map[string]any{}).Body
	if cl["item_count"] != 5.0 || cl["changed"] != 3.0 {
		t.Fatalf("close: %v", cl)
	}
	if it := get(1); it["due_date"] != lastDue || it["fields"].(map[string]any)["paid"] != true {
		t.Fatalf("a closed lease got a new month: %v", it)
	}
	step(1)
	step(0)
	for n, passive := range map[int]bool{1: true, 2: false, 3: false, 4: false, 5: true, 6: false} {
		if it := get(n); it["passive"] != passive {
			t.Errorf("item %d passive = %v, want %v", n, it["passive"], passive)
		}
	}
	if it := get(2); it["due_date"] != ymd(thisMonth.AddDate(0, 0, 9)) {
		t.Fatalf("open lease was not moved: %v", it)
	}
	if n := e.countEvents(`action = 'item.deactivated' AND source = 'system' AND payload->'cycle' ? 'ended_on'`); n != 2 {
		t.Fatalf("deactivated events: %d", n)
	}
	// The debt is paid at last: the next step retires it, without a new month.
	it := get(4)
	e.must(200, "alice", "PATCH", items+"/4", map[string]any{"version": it["version"], "fields": map[string]any{"paid": true}})
	step(1)
	if it := get(4); it["passive"] != true || it["due_date"] != lastDue {
		t.Fatalf("paid debt: %v", it)
	}
}
