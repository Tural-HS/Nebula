package server

import "testing"

// An exclusive issue_document rule (ADR-0141): only rules issue the source's
// own document (here: when a monthly payment becomes done); nobody, an
// admin included, issues or renews it by hand. Drivers' documents are still
// issued by the button.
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
		"actions": []any{map[string]any{"type": "issue_document", "template_id": templateID, "match": "contract", "exclusive": true}}}
	// exclusive makes no sense for a trigger-holder rule.
	bad := map[string]any{"name": "x", "trigger": "item.created", "conditions": []any{},
		"actions": []any{map[string]any{"type": "issue_document", "template_id": templateID, "holders": "trigger", "exclusive": true}}}
	if r := e.call("alice", "POST", "/api/v1/workspaces/acme/automations", bad); r.Status != 422 {
		t.Fatalf("exclusive trigger-holder rule: %d %s", r.Status, r.Raw)
	}
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/automations", rule)

	n := formatNumber(e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri", "fields": map[string]any{"full_name": "Müştəri", "contract": "C-1"}}).Body["number"])
	driver := e.must(201, "carol", "POST", items, map[string]any{"title": "Sürücü", "type": "driver", "parent": "ACME-" + n,
		"fields": map[string]any{"full_name": "Sürücü", "dl_number": "XX000009"}}).Body
	docs := items + "/" + n + "/documents"
	if tpl := e.must(200, "carol", "GET", docs, nil).Body["templates"].([]any)[0].(map[string]any); tpl["auto_only"] != true {
		t.Fatalf("panel auto_only: %v", tpl["auto_only"])
	}
	for _, user := range []string{"carol", "alice"} {
		if r := e.call(user, "POST", docs, map[string]any{"template_id": templateID}); r.Status != 409 || errCode(r) != "document_auto_only" {
			t.Fatalf("%s issues the customer's document: %d %s", user, r.Status, r.Raw)
		}
	}
	// The driver's still comes from the button.
	e.must(201, "carol", "POST", docs, map[string]any{"template_id": templateID, "holder": driver["number"]})

	// The payment done issues the customer's.
	pay := e.must(201, "carol", "POST", payItems, map[string]any{"title": "Müştəri", "fields": map[string]any{"contract": "C-1"}}).Body
	e.drain()
	if c := e.count(`SELECT count(*) FROM document_issues WHERE holder_item_id IS NULL`); c != 0 {
		t.Fatalf("issued before done: %d", c)
	}
	e.must(200, "alice", "PATCH", payItems+"/"+formatNumber(pay["number"]), map[string]any{"version": pay["version"], "status_id": done})
	e.drain()
	if c := e.count(`SELECT count(*) FROM document_issues WHERE holder_item_id IS NULL`); c != 1 {
		t.Fatalf("customer documents after done: %d, want 1", c)
	}
	// Its renewal is not by hand either.
	var docNo int64
	if err := e.pool.QueryRow(t.Context(), `SELECT i.number FROM document_issues d JOIN items i ON i.id = d.item_id WHERE d.holder_item_id IS NULL`).Scan(&docNo); err != nil {
		t.Fatal(err)
	}
	if r := e.call("alice", "POST", docItems+"/"+formatNumber(float64(docNo))+"/documents/renew", nil); r.Status != 409 || errCode(r) != "document_auto_only" {
		t.Fatalf("renew by hand: %d %s", r.Status, r.Raw)
	}
}
