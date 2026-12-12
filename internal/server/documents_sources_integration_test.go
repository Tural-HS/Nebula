package server

import (
	"testing"
)

// A monthly report shows the lease it issues documents for (ADR-0109): the
// project's issue_document rule matches the lease by a field.
func TestDocumentSourcesByMatchRule(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, _, _, _, _ := e.docSetup()
	templateID := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", testTemplate(t, poaBody)).Body["id"].(string)
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "contract", "name": "contract", "type": "text"})
	e.must(200, "alice", "PUT", bindPath("task", "contract"), map[string]any{"required": false})
	e.must(201, "alice", "POST", projectsPath, map[string]any{"key": "PAY", "name": "Payments"})
	payItems := "/api/v1/workspaces/acme/projects/PAY/items"
	rules := "/api/v1/workspaces/acme/automations"

	lease := e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri", "fields": map[string]any{"full_name": "Bir", "contract": "C-1"}}).Body
	e.must(201, "carol", "POST", items, map[string]any{"title": "Başqa", "fields": map[string]any{"full_name": "İki", "contract": "C-2"}})
	report := formatNumber(e.must(201, "carol", "POST", payItems, map[string]any{"title": "Müştəri", "fields": map[string]any{"contract": "C-1"}}).Body["number"])
	sources := func(n string) []any {
		t.Helper()
		return e.must(200, "carol", "GET", payItems+"/"+n+"/documents", nil).Body["sources"].([]any)
	}
	if got := sources(report); len(got) != 0 {
		t.Fatalf("no rule yet: %v", got)
	}

	rule := e.must(201, "alice", "POST", rules, map[string]any{"name": "Ödəniş", "trigger": "item.updated",
		"conditions": []any{map[string]any{"field": "project", "op": "eq", "value": "PAY"}},
		"actions":    []any{map[string]any{"type": "issue_document", "template_id": templateID, "match": "contract"}}}).Body
	got := sources(report)
	if len(got) != 1 || got[0].(map[string]any)["key"] != lease["key"] || got[0].(map[string]any)["project"] != "ACME" {
		t.Fatalf("matched lease: %v", got)
	}

	// Another contract, or none: no source.
	other := formatNumber(e.must(201, "carol", "POST", payItems, map[string]any{"title": "Yox", "fields": map[string]any{"contract": "C-9"}}).Body["number"])
	empty := formatNumber(e.must(201, "carol", "POST", payItems, map[string]any{"title": "Boş"}).Body["number"])
	if len(sources(other)) != 0 || len(sources(empty)) != 0 {
		t.Fatal("unmatched report lists a source")
	}
	// The lease itself lists no sources: the rule is limited to PAY.
	if got := e.must(200, "carol", "GET", items+"/"+formatNumber(lease["number"])+"/documents", nil).Body["sources"].([]any); len(got) != 0 {
		t.Fatalf("lease sources: %v", got)
	}

	// A disabled rule shows nothing.
	ruleID := rule["id"].(string)
	e.must(200, "alice", "PATCH", rules+"/"+ruleID, map[string]any{"enabled": false})
	if got := sources(report); len(got) != 0 {
		t.Fatalf("disabled rule: %v", got)
	}
}
