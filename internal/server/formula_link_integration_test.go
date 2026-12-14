package server

import (
	"context"
	"testing"
	"time"
)

// Linked formulas (ADR-0089): a contract register reads how late the payment
// card with the same contract number is in another project. Synthetic data.
func TestFormulaLink(t *testing.T) {
	e := newEnv(t)
	e.formulaSetup()
	ctx := context.Background()
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "nv", "name": "Contract", "type": "text"})
	e.must(200, "alice", "PUT", bindPath("task", "nv"), map[string]any{})
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/projects", map[string]any{"key": "PAY", "name": "Payments"})
	// No grace: this test pins the day-by-day rule; ADR-0120's grace has its own test.
	e.must(200, "alice", "PUT", "/api/v1/workspaces/acme/projects/PAY/rules", map[string]any{"grace_days": 0})
	const pay = "/api/v1/workspaces/acme/projects/PAY/items"

	var today time.Time
	if err := e.pool.QueryRow(ctx, `SELECT (now() AT TIME ZONE timezone)::date FROM workspaces WHERE slug = 'acme'`).Scan(&today); err != nil {
		t.Fatal(err)
	}
	ago := func(days int) string { return today.AddDate(0, 0, -days).Format(time.DateOnly) }

	risk := func(link, bands any) map[string]any {
		f := map[string]any{"expression": "@link_overdue", "scale": 0}
		if link != nil {
			f["link"] = link
		}
		if bands != nil {
			f["bands"] = bands
		}
		return map[string]any{"key": "risk", "name": "Risk", "type": "formula", "options": map[string]any{"formula": f}}
	}
	link := map[string]any{"project": "PAY", "match": "nv"}

	// --- Validation ------------------------------------------------------------
	for name, body := range map[string]map[string]any{
		"no link":         risk(nil, nil),
		"unknown project": risk(map[string]any{"project": "NOPE", "match": "nv"}, nil),
		"date match":      risk(map[string]any{"project": "PAY", "match": "due"}, nil),
		"unknown match":   risk(map[string]any{"project": "PAY", "match": "nope"}, nil),
		"one band":        risk(link, []any{3}),
		"bands reversed":  risk(link, []any{15, 3}),
		"negative band":   risk(link, []any{-1, 3}),
		"link unused":     {"key": "risk", "name": "Risk", "type": "formula", "options": map[string]any{"formula": map[string]any{"expression": "amount", "link": link}}},
		"bands on a date": {"key": "risk", "name": "Risk", "type": "formula", "options": map[string]any{"formula": map[string]any{"expression": "due", "bands": []any{3, 15}}}},
	} {
		if r := e.call("alice", "POST", fieldsPath, body); r.Status != 422 {
			t.Errorf("%s: %d %s", name, r.Status, r.Raw)
		}
	}
	def := e.must(201, "alice", "POST", fieldsPath, risk(link, []any{3, 15})).Body["options"].(map[string]any)["formula"].(map[string]any)
	l := def["link"].(map[string]any)
	if l["project"] != "PAY" || l["match"] != "nv" || l["project_id"] == "" || def["volatile"] != true || len(def["bands"].([]any)) != 2 {
		t.Fatalf("stored formula: %v", def)
	}
	e.must(200, "alice", "PUT", bindPath("task", "risk"), map[string]any{})
	e.recompute()

	riskOf := func(path string) any {
		t.Helper()
		return itemFields(t, e.must(200, "carol", "GET", path, nil))["risk"]
	}
	// A contract whose payment card does not exist yet: empty.
	e.must(201, "carol", "POST", items, map[string]any{"title": "Contract 1", "fields": map[string]any{"nv": "C-1"}})
	if v := riskOf(items + "/1"); v != nil {
		t.Fatalf("no linked item: %v", v)
	}

	// --- Source changes restart the pass; values follow -------------------------
	e.must(201, "carol", "POST", pay, map[string]any{"title": "Payment C-1", "due_date": ago(10), "fields": map[string]any{"nv": "C-1"}})
	if n := e.count(`SELECT count(*) FROM formula_recompute WHERE pending`); n != 1 {
		t.Fatalf("creating a linked item must restart the pass: %d", n)
	}
	e.recompute()
	if v := riskOf(items + "/1"); v != float64(10) {
		t.Fatalf("10 days late: %v", v)
	}
	if n := e.count(`SELECT count(*) FROM formula_recompute WHERE pending`); n != 0 {
		t.Fatalf("the pass's own writes restarted it: %d pending", n)
	}
	e.must(200, "carol", "PATCH", pay+"/1", map[string]any{"version": 1, "due_date": ago(2)})
	e.recompute()
	if v := riskOf(items + "/1"); v != float64(2) {
		t.Fatalf("2 days late: %v", v)
	}
	// The worst of several linked items counts.
	e.must(201, "carol", "POST", pay, map[string]any{"title": "Payment C-1 (old)", "due_date": ago(20), "fields": map[string]any{"nv": "C-1"}})
	e.recompute()
	if v := riskOf(items + "/1"); v != float64(20) {
		t.Fatalf("worst of two: %v", v)
	}
	// Done is not late; a deleted item no longer counts.
	var doneID string
	for _, it := range e.must(200, "carol", "GET", "/api/v1/workspaces/acme/item-types", nil).Body["item_types"].([]any) {
		for _, s := range it.(map[string]any)["statuses"].([]any) {
			if s.(map[string]any)["name"] == "Done" && it.(map[string]any)["key"] == "task" {
				doneID = s.(map[string]any)["id"].(string)
			}
		}
	}
	e.must(200, "carol", "PATCH", pay+"/2", map[string]any{"version": 1, "status_id": doneID})
	e.recompute()
	if v := riskOf(items + "/1"); v != float64(2) {
		t.Fatalf("after the old one is done: %v", v)
	}
	e.must(204, "carol", "DELETE", pay+"/1", nil)
	e.recompute()
	if v := riskOf(items + "/1"); v != float64(0) {
		t.Fatalf("only a done item left: %v", v)
	}
	// Not due yet: 0.
	e.must(201, "carol", "POST", pay, map[string]any{"title": "Payment C-1 (next)", "due_date": today.AddDate(0, 0, 5).Format(time.DateOnly), "fields": map[string]any{"nv": "C-1"}})
	e.recompute()
	if v := riskOf(items + "/1"); v != float64(0) {
		t.Fatalf("not yet due: %v", v)
	}

	// --- Preview: the editor validates a linked draft before saving --------------
	const preview = fieldsPath + "/formula-preview"
	pv := e.must(200, "alice", "POST", preview, map[string]any{"expression": "@link_overdue", "scale": 0,
		"link": link, "bands": []any{3, 15}, "item": "ACME-1"})
	if pv.Body["valid"] != true || pv.Body["value"] != float64(0) || pv.Body["volatile"] != true {
		t.Fatalf("linked preview: %s", pv.Raw)
	}
	pv = e.must(200, "alice", "POST", preview, map[string]any{"expression": "@link_overdue", "link": map[string]any{"project": "NOPE", "match": "nv"}})
	if pv.Body["valid"] != false {
		t.Fatalf("preview with an unknown project: %s", pv.Raw)
	}
	pv = e.must(200, "alice", "POST", preview, map[string]any{"expression": "@link_overdue"})
	if pv.Body["valid"] != false {
		t.Fatalf("preview without a link: %s", pv.Raw)
	}

	// --- The item's own match value: computed on write ----------------------------
	it := e.must(200, "carol", "PATCH", items+"/1", map[string]any{"version": 1, "fields": map[string]any{"nv": nil}})
	if v, ok := itemFields(t, it)["risk"]; ok {
		t.Fatalf("no match value: %v", v)
	}
	// Writes to items of an unlinked project do not restart the pass.
	if n := e.count(`SELECT count(*) FROM formula_recompute WHERE pending`); n != 0 {
		t.Fatalf("an unlinked write restarted the pass: %d", n)
	}

	// --- Read-only, and the match field is in use --------------------------------
	if r := e.call("carol", "PATCH", items+"/1", map[string]any{"version": 2, "fields": map[string]any{"risk": 1}}); r.Status != 422 {
		t.Fatalf("writing a linked value: %d %s", r.Status, r.Raw)
	}
	if r := e.call("alice", "PATCH", fieldsPath+"/nv", map[string]any{"archived": true}); r.Status != 409 || errCode(r) != "field_in_use" {
		t.Fatalf("archiving the match field: %d %s", r.Status, r.Raw)
	}
	// Changing the expression keeps the link; bands can change on their own.
	f := e.must(200, "alice", "PATCH", fieldsPath+"/risk", map[string]any{"options": map[string]any{"formula": map[string]any{
		"expression": "@link_overdue", "scale": 0, "link": link, "bands": []any{5, 30}}}}).Body["options"].(map[string]any)["formula"].(map[string]any)
	if f["link"] == nil || f["bands"].([]any)[0] != float64(5) {
		t.Fatalf("updated formula: %v", f)
	}
}
