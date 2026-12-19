package server

import (
	"context"
	"testing"
	"time"
)

// A document issued by hand starts on the payment day the matching
// issue_document rule would use (ADR-0104), while that day's document is
// still in force; otherwise it starts today.
func TestManualIssueStartsOnPaymentDay(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, _, _, inProgress, _ := e.docSetup()
	templateID := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", testTemplate(t, poaBody)).Body["id"].(string)
	for _, f := range []struct{ key, typ string }{{"contract", "text"}, {"paid", "boolean"}} {
		e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": f.key, "name": f.key, "type": f.typ})
		e.must(200, "alice", "PUT", bindPath("task", f.key), map[string]any{"required": false})
	}
	e.must(201, "alice", "POST", projectsPath, map[string]any{"key": "PAY", "name": "Payments"})
	payItems := "/api/v1/workspaces/acme/projects/PAY/items"
	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri Bir", "fields": map[string]any{"full_name": "Bir", "contract": "C-1"}})
	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri İki", "fields": map[string]any{"full_name": "İki", "contract": "C-2"}})
	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri Üç", "fields": map[string]any{"full_name": "Üç", "contract": "C-3"}})
	// Events are append-only: a payment ticked days ago is an extra
	// item.updated event dated back, on an item created without it.
	paidAgo := func(contract string, days int) {
		t.Helper()
		id := e.must(201, "carol", "POST", payItems, map[string]any{"title": contract, "fields": map[string]any{"contract": contract}}).Body["id"].(string)
		if _, err := e.pool.Exec(context.Background(), `INSERT INTO events (workspace_id, actor_id, entity_type, entity_id, action, payload, occurred_at)
			SELECT workspace_id, NULL, 'item', id, 'item.updated', '{"changes": {"fields.paid": {"from": null, "to": true}}}', now() - make_interval(days => $2)
			FROM items WHERE id = $1`, id, days); err != nil {
			t.Fatal(err)
		}
	}
	paidAgo("C-1", 5)
	paidAgo("C-3", 60) // its document would have ended a month ago
	today := e.wsToday("acme")
	paidDay := today.AddDate(0, 0, -5).Format(time.DateOnly)

	issue := func(n string) map[string]any {
		t.Helper()
		return e.must(201, "carol", "POST", items+"/"+n+"/documents", map[string]any{"template_id": templateID}).Body["item"].(map[string]any)["fields"].(map[string]any)
	}
	// No rule yet: today.
	if f := issue("1"); f["issue_date"] != today.Format(time.DateOnly) {
		t.Fatalf("without a rule: %v", f)
	}
	rule := e.must(201, "alice", "POST", "/api/v1/workspaces/acme/automations", map[string]any{"name": "Ödəniş → etibarnamə", "trigger": "item.updated",
		"conditions": []any{map[string]any{"field": "project", "op": "eq", "value": "PAY"}, map[string]any{"field": "status", "op": "eq", "value": inProgress}},
		"actions":    []any{map[string]any{"type": "issue_document", "template_id": templateID, "match": "contract", "holders": "all", "start_on": "paid"}}}).Body
	if f := issue("1"); f["issue_date"] != today.Format(time.DateOnly) || f["valid_until"] != monthLater(today.AddDate(0, 0, -5)).Format(time.DateOnly) {
		t.Fatalf("paid five days ago: %v (want %s)", f, paidDay)
	}
	// Another customer's payment does not count.
	if f := issue("2"); f["issue_date"] != today.Format(time.DateOnly) {
		t.Fatalf("other customer: %v", f)
	}
	// A disabled rule does not count.
	e.must(200, "alice", "PATCH", "/api/v1/workspaces/acme/automations/"+rule["id"].(string), map[string]any{"enabled": false})
	if f := issue("1"); f["issue_date"] != today.Format(time.DateOnly) {
		t.Fatalf("disabled rule: %v", f)
	}
	e.must(200, "alice", "PATCH", "/api/v1/workspaces/acme/automations/"+rule["id"].(string), map[string]any{"enabled": true})
	// A payment whose document would already have ended: today.
	if f := issue("3"); f["issue_date"] != today.Format(time.DateOnly) {
		t.Fatalf("old payment: %v", f)
	}
}
