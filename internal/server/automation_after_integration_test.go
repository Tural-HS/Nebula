package server

import "testing"

// Rules after automation (ADR-0093): a rule that opts in runs on changes made
// by another rule, one level deep. Example: REY copies poa to MAH; MAH's
// "all three ticked → done" rule must see that copy.
func TestRulesAfterAutomation(t *testing.T) {
	e := newP1Env(t)
	e.setup()
	ws := "/api/v1/workspaces/acme"
	base := ws + "/automations"
	e.must(201, "alice", "POST", ws+"/projects", map[string]any{"key": "MAH", "name": "Monthly"})
	for _, f := range []map[string]any{
		{"key": "nv_number", "name": "NV", "type": "text"},
		{"key": "paid", "name": "Paid", "type": "boolean"},
		{"key": "poa", "name": "POA", "type": "boolean"},
		{"key": "note", "name": "Note", "type": "text"},
	} {
		e.must(201, "alice", "POST", fieldsPath, f)
		e.must(200, "alice", "PUT", bindPath("task", f["key"].(string)), map[string]any{})
	}
	var done string
	for _, it := range e.must(200, "alice", "GET", ws+"/item-types", nil).Body["item_types"].([]any) {
		if it.(map[string]any)["key"] != "task" {
			continue
		}
		for _, s := range it.(map[string]any)["statuses"].([]any) {
			if s.(map[string]any)["category"] == "done" && done == "" {
				done = s.(map[string]any)["id"].(string)
			}
		}
	}

	e.must(201, "alice", "POST", base, map[string]any{"name": "REY → MAH poa", "trigger": "item.updated",
		"conditions": []any{map[string]any{"field": "project", "op": "eq", "value": "ACME"}},
		"actions":    []any{map[string]any{"type": "copy_fields", "project": "MAH", "match": "nv_number", "fields": []string{"poa"}}}})
	closeRule := e.must(201, "alice", "POST", base, map[string]any{"name": "MAH all ticked → done", "trigger": "item.updated",
		"conditions": []any{
			map[string]any{"field": "project", "op": "eq", "value": "MAH"},
			map[string]any{"field": "fields.paid", "op": "eq", "value": true},
			map[string]any{"field": "fields.poa", "op": "eq", "value": true},
			map[string]any{"field": "status_category", "op": "in", "value": []string{"todo", "in_progress"}},
		},
		"actions": []any{map[string]any{"type": "set_status", "status_id": done}}}).Body
	if closeRule["after_automation"] != false {
		t.Fatalf("default after_automation: %v", closeRule["after_automation"])
	}
	// Opted in, but reacts only to the close rule's own change: depth 2, so it must never run.
	e.must(201, "alice", "POST", base, map[string]any{"name": "MAH done → note", "trigger": "item.updated", "after_automation": true,
		"conditions": []any{
			map[string]any{"field": "project", "op": "eq", "value": "MAH"},
			map[string]any{"field": "status_category", "op": "eq", "value": "done"},
		},
		"actions": []any{map[string]any{"type": "set_field", "key": "note", "value": "chained"}}})

	e.must(201, "alice", "POST", mahItems, map[string]any{"title": "Customer 1", "fields": map[string]any{"nv_number": "NV-1"}})
	e.must(200, "carol", "PATCH", mahItems+"/1", map[string]any{"version": 1, "fields": map[string]any{"paid": true}})
	e.must(201, "alice", "POST", items, map[string]any{"title": "Lease 1", "fields": map[string]any{"nv_number": "NV-1"}})
	e.drain()
	get := func(path string) map[string]any { return e.must(200, "alice", "GET", path, nil).Body }
	setPoa := func(v bool) {
		cur := get(items + "/1")
		e.must(200, "carol", "PATCH", items+"/1", map[string]any{"version": cur["version"], "fields": map[string]any{"poa": v}})
		e.drain()
	}

	t.Run("without opt-in the copy does not close", func(t *testing.T) {
		setPoa(true)
		m := get(mahItems + "/1")
		if m["fields"].(map[string]any)["poa"] != true || m["status"].(map[string]any)["category"] == "done" {
			t.Fatalf("MAH-1: %v", m)
		}
	})

	t.Run("opted in, the copy closes it", func(t *testing.T) {
		r := e.must(200, "alice", "PATCH", base+"/"+closeRule["id"].(string), map[string]any{"after_automation": true}).Body
		if r["after_automation"] != true {
			t.Fatalf("patch: %v", r)
		}
		setPoa(false)
		setPoa(true)
		m := get(mahItems + "/1")
		if m["status"].(map[string]any)["category"] != "done" {
			t.Fatalf("MAH-1 not closed: %v", m["status"])
		}
		if n := e.count(`SELECT count(*) FROM events WHERE automation_rule_id = $1::uuid AND payload->>'automation_depth' = '2'`, closeRule["id"]); n != 1 {
			t.Fatalf("close rule events at depth 2: %d", n)
		}
	})

	t.Run("chains stop after one level", func(t *testing.T) {
		if f := get(mahItems + "/1")["fields"].(map[string]any); f["note"] != nil {
			t.Fatalf("a rule ran on a depth-2 event: %v", f)
		}
	})

	t.Run("a person's change still reaches every rule", func(t *testing.T) {
		cur := get(mahItems + "/1")
		e.must(200, "carol", "PATCH", mahItems+"/1", map[string]any{"version": cur["version"], "title": "Customer 1 renamed"})
		e.drain()
		if f := get(mahItems + "/1")["fields"].(map[string]any); f["note"] != "chained" {
			t.Fatalf("opted-in rule skipped a person's change: %v", f)
		}
	})

	t.Run("null is refused", func(t *testing.T) {
		if r := e.call("alice", "PATCH", base+"/"+closeRule["id"].(string), map[string]any{"after_automation": nil}); r.Status != 422 {
			t.Fatalf("null: %d %s", r.Status, r.Raw)
		}
	})
}
