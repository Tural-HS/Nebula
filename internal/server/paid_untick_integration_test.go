package server

import (
	"context"
	"fmt"
	"net/url"
	"testing"
)

// ADR-0147: a rule condition "past_due" (due date before today, whatever
// the status) lets a project move a completed card back when its payment
// tick is taken off: to the late status if it is past due, else to todo.
func TestPaidUntickReopens(t *testing.T) {
	e := newP1Env(t)
	e.setup()
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "paid", "name": "Paid", "type": "boolean"})
	e.must(200, "alice", "PUT", bindPath("task", "paid"), map[string]any{})
	first := e.must(201, "carol", "POST", items, map[string]any{"title": "Due later", "due_date": e.wsToday("acme").AddDate(0, 0, 5).Format("2006-01-02")}).Body
	statuses := map[string]string{}
	rows, err := e.pool.Query(context.Background(), `SELECT category, id::text FROM statuses WHERE workflow_id =
		(SELECT workflow_id FROM statuses WHERE id = $1::uuid)`, first["status"].(map[string]any)["id"])
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var c, id string
		if err := rows.Scan(&c, &id); err != nil {
			t.Fatal(err)
		}
		statuses[c] = id
	}
	if statuses["todo"] == "" || statuses["in_progress"] == "" || statuses["done"] == "" {
		t.Fatalf("workflow statuses: %v", statuses)
	}
	base := "/api/v1/workspaces/acme/automations"
	paidChanged := map[string]any{"field": "changed", "op": "includes", "value": "fields.paid"}
	isDone := map[string]any{"field": "status_category", "op": "eq", "value": "done"}
	notPaid := map[string]any{"field": "fields.paid", "op": "neq", "value": true}
	e.must(201, "alice", "POST", base, map[string]any{"name": "paid → done", "trigger": "item.updated", "enabled": true,
		"conditions": []any{paidChanged, map[string]any{"field": "fields.paid", "op": "eq", "value": true}},
		"actions":    []any{map[string]any{"type": "set_status", "status_id": statuses["done"]}}})
	for _, late := range []bool{false, true} {
		to := statuses["todo"]
		if late {
			to = statuses["in_progress"]
		}
		e.must(201, "alice", "POST", base, map[string]any{"name": fmt.Sprintf("unpaid, past due %v", late), "trigger": "item.updated", "enabled": true,
			"after_automation": true,
			"conditions":       []any{paidChanged, notPaid, isDone, map[string]any{"field": "past_due", "op": "eq", "value": late}},
			"actions":          []any{map[string]any{"type": "set_status", "status_id": to}}})
	}
	second := e.must(201, "carol", "POST", items, map[string]any{"title": "Past due", "due_date": e.wsToday("acme").AddDate(0, 0, -2).Format("2006-01-02")}).Body

	for _, c := range []struct {
		it   map[string]any
		want string
	}{{first, statuses["todo"]}, {second, statuses["in_progress"]}} {
		path := items + "/" + fmt.Sprint(c.it["number"])
		tick := func(v bool) map[string]any {
			t.Helper()
			cur := e.must(200, "carol", "GET", path, nil).Body
			e.must(200, "carol", "PATCH", path, map[string]any{"version": cur["version"], "fields": map[string]any{"paid": v}})
			e.drain()
			return e.must(200, "carol", "GET", path, nil).Body
		}
		if got := tick(true); got["status"].(map[string]any)["id"] != statuses["done"] {
			t.Fatalf("%v: not done after the tick: %v", c.it["title"], got["status"])
		}
		if got := tick(false); got["status"].(map[string]any)["id"] != c.want {
			t.Fatalf("%v: after the untick %v, want %s", c.it["title"], got["status"], c.want)
		}
	}

	// The admins' history of changes (ADR-0147).
	changes := "/api/v1/workspaces/acme/changes"
	if r := e.call("carol", "GET", changes, nil); r.Status != 403 {
		t.Fatalf("member reads the changes: %d", r.Status)
	}
	key := func(it map[string]any) string { return it["key"].(string) }
	got := e.must(200, "alice", "GET", changes+"?field=fields.paid&item="+key(first), nil).Body["changes"].([]any)
	if len(got) != 2 {
		t.Fatalf("paid changes of %s: %d, want 2 (tick, untick)", key(first), len(got))
	}
	top := got[0].(map[string]any)
	if top["actor"] == nil || top["rule"] != nil {
		t.Fatalf("the untick's actor: %v", top)
	}
	sys := e.must(200, "alice", "GET", changes+"?actor=system&field=status_id&item="+key(second), nil).Body["changes"].([]any)
	if len(sys) != 2 {
		t.Fatalf("rule status changes of %s: %d, want 2", key(second), len(sys))
	}
	last := sys[0].(map[string]any)
	ch := last["changes"].([]any)[0].(map[string]any)
	if last["rule"] != "unpaid, past due true" || last["actor"] != nil || ch["key"] != "status_id" || ch["to"] == statuses["in_progress"] {
		t.Fatalf("status change by the rule: %v", last)
	}
	// Found by part of the title, with Azerbaijani letters folded.
	it := e.must(201, "alice", "POST", items, map[string]any{"title": "İslam ŞƏHANƏ"}).Body
	for _, q := range []string{"islam", "sehane", "Şəhanə"} {
		if got := e.must(200, "alice", "GET", changes+"?"+url.Values{"item": {q}}.Encode(), nil).Body["changes"].([]any); len(got) != 1 ||
			got[0].(map[string]any)["item_key"] != it["key"] {
			t.Fatalf("changes of %q: %v", q, got)
		}
	}
	for _, bad := range []string{"?from=2026-13-01", "?field=nope", "?actor=x", "?project=lower"} {
		if r := e.call("alice", "GET", changes+bad, nil); r.Status != 422 && r.Status != 400 {
			t.Fatalf("%s: %d", bad, r.Status)
		}
	}
}
