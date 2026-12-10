package server

import (
	"fmt"
	"testing"
)

// A template with direct_sign signs its documents without an approval
// (ADR-0103): issued straight into a signed status that requires none, by
// hand, renewed or by a rule (a new lease and its drivers), and later edits
// do not send them back for approval. Synthetic people and numbers only.
func TestDocumentTemplateDirectSign(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, wf, todo, _, done := e.docSetup()
	tpl := testTemplate(t, poaBody)
	with := func(kv ...any) map[string]any {
		out := map[string]any{}
		for k, v := range cfg {
			out[k] = v
		}
		for i := 0; i+1 < len(kv); i += 2 {
			out[kv[i].(string)] = kv[i+1]
		}
		return out
	}

	// Configuration checks.
	noSigned := with("direct_sign", true)
	noSigned["signed_status_ids"] = []string{}
	if r := e.sendTemplate("alice", "POST", docTemplates, noSigned, "poa.docx", tpl); r.Status != 422 || errField(r) != "direct_sign" {
		t.Fatalf("direct_sign without a signed status: %d %s", r.Status, r.Raw)
	}
	if r := e.sendTemplate("alice", "POST", docTemplates, with("direct_sign", true, "auto_approve", true), "poa.docx", tpl); r.Status != 422 || errField(r) != "direct_sign" {
		t.Fatalf("direct_sign with auto_approve: %d %s", r.Status, r.Raw)
	}
	named := with("direct_sign", true)
	named["direct_sign_by"] = e.userID("carol")
	if r := e.sendTemplate("alice", "POST", docTemplates, named, "poa.docx", tpl); r.Status != 400 {
		t.Fatalf("client names the signer: %d %s", r.Status, r.Raw)
	}

	// Without an approval on the signed status, only direct_sign may sign there.
	e.must(200, "alice", "DELETE", policyPath(wf, done), nil)
	if r := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", tpl); r.Status != 422 || errField(r) != "signed_status_ids" {
		t.Fatalf("unguarded signed status without direct_sign: %d %s", r.Status, r.Raw)
	}
	created := e.sendTemplate("alice", "POST", docTemplates, with("direct_sign", true), "poa.docx", tpl)
	if created.Status != 201 || created.Body["direct_sign"] != true || created.Body["direct_sign_by"] != e.userID("alice") {
		t.Fatalf("create: %d %s", created.Status, created.Raw)
	}
	templateID := created.Body["id"].(string)
	statusOf := func(it map[string]any) any { return it["status"].(map[string]any)["id"] }

	// A new lease and its driver: two rules issue both documents, signed.
	base := "/api/v1/workspaces/acme/automations"
	for name, typ := range map[string][2]string{
		"Yeni müqavilə → etibarnamə": {"task", "source"},
		"Sürücü → etibarnamə":        {"driver", "trigger"},
	} {
		e.must(201, "alice", "POST", base, map[string]any{"name": name, "trigger": "item.created",
			"conditions": []any{
				map[string]any{"field": "project", "op": "eq", "value": "ACME"},
				map[string]any{"field": "type", "op": "eq", "value": typ[0]},
			},
			"actions": []any{map[string]any{"type": "issue_document", "template_id": templateID, "holders": typ[1]}}})
	}
	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri Bir", "fields": map[string]any{
		"full_name": "Əliyev Vəli", "phone": "0501234567", "dl_number": "XX000001", "plate": "00-ZZ-000"}})
	e.must(201, "carol", "POST", items, map[string]any{"title": "Sürücü İki", "type": "driver", "parent": "ACME-1", "fields": map[string]any{
		"full_name": "Quliyev Orxan", "phone": "0701112233", "dl_number": "XX000002"}})
	e.drain()
	docs := e.must(200, "carol", "GET", docItems, nil).Body["items"].([]any)
	if len(docs) != 2 {
		t.Fatalf("documents for the lease and its driver: %d", len(docs))
	}
	for _, d := range docs {
		dm := d.(map[string]any)
		if statusOf(dm) != done {
			t.Fatalf("%v is not signed: %v", dm["key"], statusOf(dm))
		}
		e.must(201, "carol", "POST", fmt.Sprintf("%s/%v/documents/render", docItems, dm["number"]), map[string]any{"signed": true})
	}
	if n := e.count(`SELECT count(*) FROM approval_requests`); n != 0 {
		t.Fatalf("approval requests: %d", n)
	}
	// The move into the signed status is an ordinary, audited status change
	// (the document project's rules run on it), and a ready notice follows.
	if n := e.count(`SELECT count(*) FROM events WHERE action = 'item.updated' AND payload -> 'direct_sign' ->> 'by' = $1
		AND payload -> 'direct_sign' ->> 'rule' IS NOT NULL`, e.userID("alice")); n != 2 {
		t.Fatalf("audited direct signatures: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM events WHERE action = 'document.ready' AND payload ? 'direct_sign'`); n != 2 {
		t.Fatalf("ready notices: %d", n)
	}

	// Edits do not send a signed document back for approval.
	doc := e.must(200, "carol", "GET", docItems+"/1", nil).Body
	edited := e.must(200, "carol", "PATCH", docItems+"/1", map[string]any{"version": doc["version"],
		"fields": map[string]any{"phone": "0509998877"}}).Body
	if statusOf(edited) != done {
		t.Fatalf("edited document status: %v", statusOf(edited))
	}
	e.must(201, "carol", "POST", docItems+"/1/documents/render", map[string]any{"signed": true})

	// By hand and renewed: signed at once, the person as the actor.
	manual := e.must(201, "carol", "POST", items+"/1/documents", map[string]any{"template_id": templateID}).Body["item"].(map[string]any)
	if statusOf(manual) != done {
		t.Fatalf("issued by hand: %v", statusOf(manual))
	}
	renewed := e.must(201, "carol", "POST", fmt.Sprintf("%s/%v/documents/renew", docItems, manual["number"]), map[string]any{}).Body["item"].(map[string]any)
	if statusOf(renewed) != done {
		t.Fatalf("renewed: %v", statusOf(renewed))
	}
	if n := e.count(`SELECT count(*) FROM events WHERE action = 'item.updated' AND actor_id = $1 AND payload ? 'direct_sign'`, e.userID("carol")); n != 2 {
		t.Fatalf("direct signatures by carol: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM approval_requests`); n != 0 {
		t.Fatalf("approval requests after manual issue: %d", n)
	}

	// An approval put back on the signed status decides again: new documents
	// wait for a person.
	e.must(200, "alice", "PUT", policyPath(wf, done), map[string]any{"min_approvals": 1, "approver_user_ids": []string{e.userID("erin")},
		"reapprove_on_change": true})
	waiting := e.must(201, "carol", "POST", items+"/1/documents", map[string]any{"template_id": templateID}).Body["item"].(map[string]any)
	if statusOf(waiting) != todo {
		t.Fatalf("issued under an approval: %v", statusOf(waiting))
	}

	// The admin who turned it on answers for it: once demoted, documents wait.
	e.must(200, "alice", "DELETE", policyPath(wf, done), nil)
	e.must(200, "alice", "PATCH", "/api/v1/workspaces/acme/members/"+e.userID("bob"), map[string]any{"role": "owner"})
	e.must(200, "bob", "PATCH", "/api/v1/workspaces/acme/members/"+e.userID("alice"), map[string]any{"role": "member"})
	demoted := e.must(201, "carol", "POST", items+"/1/documents", map[string]any{"template_id": templateID}).Body["item"].(map[string]any)
	if statusOf(demoted) != todo {
		t.Fatalf("issued after the signer was demoted: %v", statusOf(demoted))
	}
}
