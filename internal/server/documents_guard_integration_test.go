package server

import (
	"context"
	"testing"
	"time"
)

// Guards of issued documents (ADR-0136): no document by hand while an
// installment is overdue and unpaid (the payment rule issues it once paid),
// and an issued document's period is corrected only by an admin on the day
// of issue.
func TestDocumentGuards(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, _, _, _, _ := e.docSetup()
	templateID := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", testTemplate(t, poaBody)).Body["id"].(string)
	for _, f := range []struct{ key, typ string }{{"contract", "text"}, {"paid", "boolean"}} {
		e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": f.key, "name": f.key, "type": f.typ})
		e.must(200, "alice", "PUT", bindPath("task", f.key), map[string]any{"required": false})
	}
	e.must(201, "alice", "POST", projectsPath, map[string]any{"key": "PAY", "name": "Payments"})
	payItems := "/api/v1/workspaces/acme/projects/PAY/items"
	today := e.wsToday("acme")
	day := func(d time.Time) string { return d.Format(time.DateOnly) }
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/automations", map[string]any{"name": "Ödəniş", "trigger": "item.updated",
		"conditions": []any{
			map[string]any{"field": "project", "op": "eq", "value": "PAY"},
			map[string]any{"field": "changed", "op": "includes", "value": "fields.paid"},
			map[string]any{"field": "fields.paid", "op": "eq", "value": true},
		},
		"actions": []any{map[string]any{"type": "issue_document", "template_id": templateID, "match": "contract", "start_from": "due_date", "start_on": "paid"}}})

	n := formatNumber(e.must(201, "carol", "POST", items, map[string]any{"title": "Borclu", "fields": map[string]any{"full_name": "Borclu", "contract": "C-1"}}).Body["number"])
	docs := items + "/" + n + "/documents"
	unpaidOf := func() any {
		return e.must(200, "carol", "GET", docs, nil).Body["templates"].([]any)[0].(map[string]any)["unpaid"]
	}

	// A new contract with no installment due yet may get one by hand.
	e.must(201, "carol", "POST", payItems, map[string]any{"title": "Borclu", "due_date": day(today.AddDate(0, 0, 10)), "fields": map[string]any{"contract": "C-1"}})
	e.drain()
	if u := unpaidOf(); u != nil {
		t.Fatalf("nothing due yet, unpaid = %v", u)
	}
	// Due today is not yet late.
	e.must(201, "carol", "POST", payItems, map[string]any{"title": "Borclu", "due_date": day(today), "fields": map[string]any{"contract": "C-1"}})
	// Overdue and unpaid: held back, for the customer and the renewal alike.
	late := e.must(201, "carol", "POST", payItems, map[string]any{"title": "Borclu", "due_date": day(today.AddDate(0, 0, -3)), "fields": map[string]any{"contract": "C-1"}}).Body
	// An installment of another customer does not count.
	e.must(201, "carol", "POST", payItems, map[string]any{"title": "Başqa", "due_date": day(today.AddDate(0, 0, -9)), "fields": map[string]any{"contract": "C-2"}})
	e.drain()
	u, ok := unpaidOf().(map[string]any)
	if !ok || u["key"] != "PAY-"+formatNumber(late["number"]) || u["due"] != day(today.AddDate(0, 0, -3)) {
		t.Fatalf("unpaid = %v", unpaidOf())
	}
	if r := e.call("carol", "POST", docs, map[string]any{"template_id": templateID}); r.Status != 409 || errCode(r) != "document_unpaid" {
		t.Fatalf("issue while unpaid: %d %s", r.Status, r.Raw)
	}

	// Paying it issues the document automatically and lifts the hold.
	e.must(200, "carol", "PATCH", payItems+"/"+formatNumber(late["number"]), map[string]any{"version": late["version"], "fields": map[string]any{"paid": true}})
	e.drain()
	if u := unpaidOf(); u != nil {
		t.Fatalf("after payment, unpaid = %v", u)
	}
	var doc map[string]any
	for _, it := range e.must(200, "alice", "GET", docItems, nil).Body["items"].([]any) {
		if d := it.(map[string]any); d["fields"].(map[string]any)["full_name"] == "Borclu" {
			doc = d
		}
	}
	if doc == nil {
		t.Fatal("payment issued no document")
	}
	docPath := docItems + "/" + formatNumber(doc["number"])
	start := doc["fields"].(map[string]any)["issue_date"].(string)

	// The period: not a member, an admin; the end after the start.
	newEnd := day(today.AddDate(0, 2, 0))
	if r := e.call("carol", "PATCH", docPath, map[string]any{"version": doc["version"], "fields": map[string]any{"valid_until": newEnd}}); r.Status != 409 || errCode(r) != "document_period_admin" {
		t.Fatalf("member edit: %d %s", r.Status, r.Raw)
	}
	if r := e.call("alice", "PATCH", docPath, map[string]any{"version": doc["version"], "fields": map[string]any{"valid_until": start}}); r.Status != 422 {
		t.Fatalf("end on start: %d %s", r.Status, r.Raw)
	}
	doc = e.must(200, "alice", "PATCH", docPath, map[string]any{"version": doc["version"], "fields": map[string]any{"valid_until": newEnd}}).Body
	// Other fields stay editable as before.
	doc = e.must(200, "carol", "PATCH", docPath, map[string]any{"version": doc["version"], "title": "Borclu (düzəliş)"}).Body

	// The next day the period is fixed, for an admin too.
	if _, err := e.pool.Exec(context.Background(), `UPDATE document_issues SET created_at = created_at - interval '1 day'`); err != nil {
		t.Fatal(err)
	}
	if r := e.call("alice", "PATCH", docPath, map[string]any{"version": doc["version"], "fields": map[string]any{"issue_date": day(today.AddDate(0, 0, -1))}}); r.Status != 409 || errCode(r) != "document_period_locked" {
		t.Fatalf("admin edit next day: %d %s", r.Status, r.Raw)
	}
}
