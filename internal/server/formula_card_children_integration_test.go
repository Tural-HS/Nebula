package server

import (
	"context"
	"testing"
)

// @card_children (ADR-0118): a formula counts the live, not cancelled
// card-only subtasks of an item (a lease's drivers), so the lease's
// "drivers" column follows drivers being added, removed, restored and
// deleted without anyone typing it. Synthetic data.
func TestFormulaCardChildren(t *testing.T) {
	e := newEnv(t)
	e.formulaSetup()
	ctx := context.Background()

	lease := e.must(201, "carol", "POST", items, map[string]any{"title": "Lease 1"}).Body
	wfID := ""
	if err := e.pool.QueryRow(ctx, `SELECT workflow_id::text FROM statuses WHERE id = $1`,
		lease["status"].(map[string]any)["id"]).Scan(&wfID); err != nil {
		t.Fatal(err)
	}
	var canceledID string
	if err := e.pool.QueryRow(ctx, `SELECT id::text FROM statuses WHERE workflow_id = $1 AND category = 'canceled' LIMIT 1`, wfID).Scan(&canceledID); err != nil {
		canceledID = e.must(201, "alice", "POST", "/api/v1/workspaces/acme/workflows/"+wfID+"/statuses",
			map[string]any{"name": "Removed", "category": "canceled"}).Body["id"].(string)
	}
	todoID := lease["status"].(map[string]any)["id"].(string)
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/item-types", map[string]any{"key": "driver", "name": "Driver", "workflow_id": wfID})
	e.must(200, "alice", "PATCH", "/api/v1/workspaces/acme/item-types/driver", map[string]any{"card_only": true})

	// The built-in needs no link; the customer counts too ("+ 1").
	if pv := e.must(200, "alice", "POST", fieldsPath+"/formula-preview", map[string]any{"expression": "@card_children + 1", "item": "ACME-1"}); pv.Body["valid"] != true || pv.Body["value"] != float64(1) {
		t.Fatalf("preview: %s", pv.Raw)
	}
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "drivers", "name": "Drivers", "type": "formula",
		"options": map[string]any{"formula": map[string]any{"expression": "@card_children + 1", "scale": 0}}})
	e.must(200, "alice", "PUT", bindPath("task", "drivers"), map[string]any{})
	e.recompute()

	// No recompute pass from here on unless said: the writes refresh the
	// parent in their own transaction.
	drivers := func(n string) any {
		t.Helper()
		return itemFields(t, e.must(200, "carol", "GET", items+"/"+n, nil))["drivers"]
	}
	check := func(step string, want any) {
		t.Helper()
		if got := drivers("1"); got != want {
			t.Fatalf("%s: drivers %v, want %v", step, got, want)
		}
	}
	patch := func(n string, body map[string]any) {
		t.Helper()
		body["version"] = e.must(200, "carol", "GET", items+"/"+n, nil).Body["version"]
		e.must(200, "carol", "PATCH", items+"/"+n, body)
	}
	check("no drivers", float64(1))

	e.must(201, "carol", "POST", items, map[string]any{"title": "Driver A", "type": "driver", "parent": "ACME-1"}) // ACME-2
	check("one driver", float64(2))
	if got := drivers("2"); got != nil {
		t.Fatalf("a driver has no count of its own: %v", got)
	}
	e.must(201, "carol", "POST", items, map[string]any{"title": "Driver B", "type": "driver", "parent": "ACME-1"}) // ACME-3
	// An ordinary subtask is not a driver.
	e.must(201, "carol", "POST", items, map[string]any{"title": "Call the customer", "parent": "ACME-1"}) // ACME-4
	check("two drivers and a task", float64(3))

	// "Remove" in the card cancels the driver; restoring counts it again.
	patch("2", map[string]any{"status_id": canceledID})
	check("driver removed", float64(2))
	patch("2", map[string]any{"status_id": todoID})
	check("driver restored", float64(3))

	// Moving a driver to another lease changes both counts.
	e.must(201, "carol", "POST", items, map[string]any{"title": "Lease 2"}) // ACME-5
	e.recompute()
	patch("3", map[string]any{"parent": "ACME-5"})
	check("driver moved away", float64(2))
	if got := drivers("5"); got != float64(2) {
		t.Fatalf("lease 2 after the move: %v", got)
	}
	e.must(204, "carol", "DELETE", items+"/2", nil)
	check("driver deleted", float64(1))

	// Sortable and filterable like any number field.
	if list := e.must(200, "carol", "GET", items+"?field.drivers=2", nil).Body["items"].([]any); len(list) != 1 || list[0].(map[string]any)["key"] != "ACME-5" {
		t.Fatalf("filter drivers=2: %v", list)
	}
	if list := e.must(200, "carol", "GET", items+"?sort=-field.drivers&limit=1", nil).Body["items"].([]any); list[0].(map[string]any)["key"] != "ACME-5" {
		t.Fatalf("sort by drivers: %v", list)
	}

	// Any other write path (here: SQL) is caught by the trigger and the
	// background pass.
	if _, err := e.pool.Exec(ctx, `UPDATE items SET status_id = $1 WHERE number = 3 AND project_id = (SELECT id FROM projects WHERE key = 'ACME')`, canceledID); err != nil {
		t.Fatal(err)
	}
	var pending bool
	if err := e.pool.QueryRow(ctx, `SELECT pending FROM formula_recompute f JOIN workspaces w ON w.id = f.workspace_id WHERE w.slug = 'acme'`).Scan(&pending); err != nil || !pending {
		t.Fatalf("trigger did not request a recompute: %v %v", pending, err)
	}
	e.recompute()
	if got := drivers("5"); got != float64(1) {
		t.Fatalf("lease 2 after a cancel outside the API: %v", got)
	}

	// The flag decides what counts: a type that is no longer card-only is an
	// ordinary subtask again.
	e.must(201, "carol", "POST", items, map[string]any{"title": "Driver C", "type": "driver", "parent": "ACME-1"})
	check("driver C", float64(2))
	e.must(200, "alice", "PATCH", "/api/v1/workspaces/acme/item-types/driver", map[string]any{"card_only": false})
	e.recompute()
	check("not card-only", float64(1))
}
