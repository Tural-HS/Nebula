package server

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// An exclusive issue_document rule (ADR-0142): on the customer's payment
// day nobody issues by hand, for the customer or a driver; the rule renews
// both once the payment is done. On other days the button works for both.
func TestExclusiveDocumentRule(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, wf, _, _, done := e.docSetup()
	templateID := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", testTemplate(t, poaBody)).Body["id"].(string)
	e.must(200, "alice", "DELETE", policyPath(wf, done), nil) // the payment moves to done without approval
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "contract", "name": "contract", "type": "text"})
	e.must(200, "alice", "PUT", bindPath("task", "contract"), map[string]any{"required": false})
	e.must(201, "alice", "POST", projectsPath, map[string]any{"key": "PAY", "name": "Payments"})
	payItems := "/api/v1/workspaces/acme/projects/PAY/items"
	rule := map[string]any{"name": "Tamamlandı → etibarnamə", "trigger": "item.updated",
		"conditions": []any{
			map[string]any{"field": "project", "op": "eq", "value": "PAY"},
			map[string]any{"field": "changed", "op": "includes", "value": "status_id"},
			map[string]any{"field": "status_category", "op": "eq", "value": "done"},
		},
		"actions": []any{map[string]any{"type": "issue_document", "template_id": templateID, "match": "contract", "holders": "all", "exclusive": true}}}
	bad := map[string]any{"name": "x", "trigger": "item.created", "conditions": []any{},
		"actions": []any{map[string]any{"type": "issue_document", "template_id": templateID, "holders": "trigger", "exclusive": true}}}
	if r := e.call("alice", "POST", "/api/v1/workspaces/acme/automations", bad); r.Status != 422 {
		t.Fatalf("exclusive trigger-holder rule: %d %s", r.Status, r.Raw)
	}
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/automations", rule)
	today := e.wsToday("acme")

	customer := func(contract string) (string, map[string]any) {
		n := formatNumber(e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri " + contract,
			"fields": map[string]any{"full_name": "Müştəri", "contract": contract}}).Body["number"])
		d := e.must(201, "carol", "POST", items, map[string]any{"title": "Sürücü " + contract, "type": "driver", "parent": "ACME-" + n,
			"fields": map[string]any{"full_name": "Sürücü", "dl_number": "XX0000" + contract}}).Body
		return items + "/" + n + "/documents", d
	}
	// Payment day today: issuing by hand works too (ADR-0147).
	docs, _ := customer("01")
	pay := e.must(201, "carol", "POST", payItems, map[string]any{"title": "Müştəri", "due_date": today.Format("2006-01-02"), "fields": map[string]any{"contract": "01"}}).Body
	if tpl := e.must(200, "carol", "GET", docs, nil).Body["templates"].([]any)[0].(map[string]any); tpl["payment_day"] != "PAY-"+formatNumber(pay["number"]) {
		t.Fatalf("panel payment_day: %v", tpl["payment_day"])
	}
	e.must(201, "carol", "POST", docs, map[string]any{"template_id": templateID})
	// Done: the rule issues the driver's; the customer's, issued by hand
	// today, is not issued twice.
	e.must(200, "alice", "PATCH", payItems+"/"+formatNumber(pay["number"]), map[string]any{"version": pay["version"], "status_id": done})
	e.drain()
	if c := e.count(`SELECT count(*) FROM document_issues`); c != 2 {
		t.Fatalf("documents after done: %d, want 2 (customer by hand, driver by the rule)", c)
	}
	if c := e.count(`SELECT count(*) FROM document_issues WHERE auto_key IS NOT NULL AND holder_item_id IS NOT NULL`); c != 1 {
		t.Fatalf("rule-issued driver documents: %d, want 1", c)
	}
	// The card says who issued each (ADR-0147).
	for _, d := range e.must(200, "carol", "GET", docs, nil).Body["issued"].([]any) {
		by := d.(map[string]any)["issued_by"].(map[string]any)
		if d.(map[string]any)["holder"] == nil {
			if by["auto"] != false || by["user"] == nil || by["rule"] != nil {
				t.Fatalf("customer's document issued_by: %v", by)
			}
		} else if by["auto"] != true || by["rule"] != "Tamamlandı → etibarnamə" || by["user"] != nil {
			t.Fatalf("driver's document issued_by: %v", by)
		}
	}

	// Another customer, payment due in ten days: the button works for both.
	docs2, driver2 := customer("02")
	e.must(201, "carol", "POST", payItems, map[string]any{"title": "Müştəri", "due_date": today.AddDate(0, 0, 10).Format("2006-01-02"), "fields": map[string]any{"contract": "02"}})
	if tpl := e.must(200, "carol", "GET", docs2, nil).Body["templates"].([]any)[0].(map[string]any); tpl["payment_day"] != nil {
		t.Fatalf("payment_day on another day: %v", tpl["payment_day"])
	}
	e.must(201, "carol", "POST", docs2, map[string]any{"template_id": templateID})
	e.must(201, "carol", "POST", docs2, map[string]any{"template_id": templateID, "holder": driver2["number"]})
}

// A document a rule issued and that was then removed (cancelled in a strict
// project) does not count as issued: the rule issues the period's document
// again the next time it runs.
func TestRuleReissuesCancelledDocument(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, wf, todo, _, done := e.docSetup()
	templateID := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", testTemplate(t, poaBody)).Body["id"].(string)
	e.must(200, "alice", "DELETE", policyPath(wf, done), nil)
	e.must(201, "alice", "POST", wfBase+"/"+wf["id"].(string)+"/statuses", map[string]any{"name": "Silindi", "category": "canceled"})
	var canceled string
	if err := e.pool.QueryRow(t.Context(), `SELECT id FROM statuses WHERE workflow_id = $1 AND category = 'canceled'`, wf["id"]).Scan(&canceled); err != nil {
		t.Fatal(err)
	}
	e.must(200, "alice", "PATCH", projectsPath+"/DOC", map[string]any{"strict_cancel": true})
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "contract", "name": "contract", "type": "text"})
	e.must(200, "alice", "PUT", bindPath("task", "contract"), map[string]any{"required": false})
	e.must(201, "alice", "POST", projectsPath, map[string]any{"key": "PAY", "name": "Payments"})
	payItems := "/api/v1/workspaces/acme/projects/PAY/items"
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/automations", map[string]any{"name": "Tamamlandı → etibarnamə", "trigger": "item.updated",
		"conditions": []any{
			map[string]any{"field": "project", "op": "eq", "value": "PAY"},
			map[string]any{"field": "changed", "op": "includes", "value": "status_id"},
			map[string]any{"field": "status_category", "op": "eq", "value": "done"},
		},
		"actions": []any{map[string]any{"type": "issue_document", "template_id": templateID, "match": "contract", "exclusive": true}}})
	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri", "fields": map[string]any{"full_name": "Müştəri", "contract": "C-1"}})
	pay := e.must(201, "carol", "POST", payItems, map[string]any{"title": "Müştəri", "due_date": e.wsToday("acme").Format("2006-01-02"), "fields": map[string]any{"contract": "C-1"}}).Body
	payPath := payItems + "/" + formatNumber(pay["number"])
	move := func(status string) {
		t.Helper()
		cur := e.must(200, "alice", "GET", payPath, nil).Body
		e.must(200, "alice", "PATCH", payPath, map[string]any{"version": cur["version"], "status_id": status})
		e.drain()
	}
	live := func() int {
		return e.count(`SELECT count(*) FROM document_issues d JOIN items i ON i.id = d.item_id JOIN statuses s ON s.id = i.status_id
			WHERE s.category <> 'canceled'`)
	}
	move(done)
	if n := live(); n != 1 {
		t.Fatalf("issued on done: %d", n)
	}
	var docNo int64
	if err := e.pool.QueryRow(t.Context(), `SELECT i.number FROM document_issues d JOIN items i ON i.id = d.item_id`).Scan(&docNo); err != nil {
		t.Fatal(err)
	}
	doc := e.must(200, "alice", "GET", docItems+"/"+formatNumber(float64(docNo)), nil).Body
	e.must(200, "alice", "PATCH", docItems+"/"+formatNumber(float64(docNo)), map[string]any{"version": doc["version"], "status_id": canceled})
	if c := e.count(`SELECT count(*) FROM events WHERE action = 'document.auto_key_released'`); c != 1 {
		t.Fatalf("auto key release events: %d", c)
	}
	// The same period, done again: issued again.
	move(todo)
	move(done)
	if n := live(); n != 1 {
		t.Fatalf("live documents after the period was done again: %d, want 1", n)
	}
	if c := e.count(`SELECT count(*) FROM document_issues`); c != 2 {
		t.Fatalf("documents in all: %d, want 2", c)
	}
}

// A closed contract gets no power of attorney (ADR-0144): the rule skips a
// done source with the same match value (a car's earlier lease) and nobody
// issues it by hand.
func TestClosedSourceGetsNoDocument(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, wf, _, _, done := e.docSetup()
	templateID := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", testTemplate(t, poaBody)).Body["id"].(string)
	e.must(200, "alice", "DELETE", policyPath(wf, done), nil)
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "contract", "name": "contract", "type": "text"})
	e.must(200, "alice", "PUT", bindPath("task", "contract"), map[string]any{"required": false})
	e.must(201, "alice", "POST", projectsPath, map[string]any{"key": "PAY", "name": "Payments"})
	payItems := "/api/v1/workspaces/acme/projects/PAY/items"
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/automations", map[string]any{"name": "Tamamlandı → etibarnamə", "trigger": "item.updated",
		"conditions": []any{
			map[string]any{"field": "project", "op": "eq", "value": "PAY"},
			map[string]any{"field": "changed", "op": "includes", "value": "status_id"},
			map[string]any{"field": "status_category", "op": "eq", "value": "done"},
		},
		"actions": []any{map[string]any{"type": "issue_document", "template_id": templateID, "match": "contract", "exclusive": true}}})
	old := e.must(201, "carol", "POST", items, map[string]any{"title": "Köhnə", "fields": map[string]any{"full_name": "Köhnə", "contract": "C-1"}}).Body
	e.must(201, "carol", "POST", items, map[string]any{"title": "Yeni", "fields": map[string]any{"full_name": "Yeni", "contract": "C-1"}})
	oldPath := items + "/" + formatNumber(old["number"])
	e.must(200, "alice", "PATCH", oldPath, map[string]any{"version": old["version"], "status_id": done})
	pay := e.must(201, "carol", "POST", payItems, map[string]any{"title": "Yeni", "due_date": e.wsToday("acme").AddDate(0, 0, 5).Format("2006-01-02"), "fields": map[string]any{"contract": "C-1"}}).Body
	e.must(200, "alice", "PATCH", payItems+"/"+formatNumber(pay["number"]), map[string]any{"version": pay["version"], "status_id": done})
	e.drain()
	if n := e.count(`SELECT count(*) FROM document_issues`); n != 1 {
		t.Fatalf("documents: %d, want 1 (the open contract only)", n)
	}
	if n := e.count(`SELECT count(*) FROM document_issues d JOIN items i ON i.id = d.source_item_id WHERE i.id = $1::uuid`, old["id"]); n != 0 {
		t.Fatalf("closed contract got a document")
	}
	if r := e.call("alice", "POST", oldPath+"/documents", map[string]any{"template_id": templateID}); r.Status != 409 || errCode(r) != "document_source_closed" {
		t.Fatalf("issue for a closed contract: %d %s", r.Status, r.Raw)
	}
}

// The start date is the day of issue (ADR-0145); AlignDocumentStarts
// repairs documents issued before.
func TestDocumentStartIsIssueDay(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, _, _, _, _ := e.docSetup()
	templateID := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", testTemplate(t, poaBody)).Body["id"].(string)
	n := formatNumber(e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri", "fields": map[string]any{"full_name": "Müştəri"}}).Body["number"])
	doc := e.must(201, "carol", "POST", items+"/"+n+"/documents", map[string]any{"template_id": templateID}).Body["item"].(map[string]any)
	today := e.wsToday("acme").Format(time.DateOnly)
	end := doc["fields"].(map[string]any)["valid_until"]
	if doc["fields"].(map[string]any)["issue_date"] != today {
		t.Fatalf("start: %v, want the day of issue %s", doc["fields"], today)
	}
	if _, err := e.pool.Exec(t.Context(), `UPDATE items SET fields = fields || '{"issue_date": "2020-01-01"}' WHERE id = $1::uuid`, doc["id"]); err != nil {
		t.Fatal(err)
	}
	var ws uuid.UUID
	if err := e.pool.QueryRow(t.Context(), `SELECT id FROM workspaces WHERE slug = 'acme'`).Scan(&ws); err != nil {
		t.Fatal(err)
	}
	got, err := e.st.AlignDocumentStarts(t.Context(), ws, false)
	if err != nil || len(got) != 1 || got[0].From != "2020-01-01" || got[0].To != today {
		t.Fatalf("dry run: %v %v", got, err)
	}
	if _, err := e.st.AlignDocumentStarts(t.Context(), ws, true); err != nil {
		t.Fatal(err)
	}
	f := e.must(200, "carol", "GET", docItems+"/"+formatNumber(doc["number"]), nil).Body["fields"].(map[string]any)
	if f["issue_date"] != today || f["valid_until"] != end {
		t.Fatalf("aligned: %v", f)
	}
	if got, _ := e.st.AlignDocumentStarts(t.Context(), ws, false); len(got) != 0 {
		t.Fatalf("second run: %v", got)
	}
}
