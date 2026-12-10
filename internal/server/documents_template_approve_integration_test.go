package server

import "testing"

// A template with auto_approve approves every document as it is issued,
// by hand or renewed, on behalf of the admin who turned it on (ADR-0100).
func TestDocumentTemplateAutoApprove(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, _, todo, _, done := e.docSetup()
	tpl := testTemplate(t, poaBody)
	with := func(k string, v any) map[string]any {
		out := map[string]any{}
		for kk, vv := range cfg {
			out[kk] = vv
		}
		out[k] = v
		return out
	}

	// Automatic approval stands in for the approval behind the signature.
	bad := with("auto_approve", true)
	bad["signed_status_ids"] = []string{}
	if r := e.sendTemplate("alice", "POST", docTemplates, bad, "poa.docx", tpl); r.Status != 422 {
		t.Fatalf("auto_approve without a signed status: %d %s", r.Status, r.Raw)
	}
	// The client cannot name who answers for the approvals.
	named := with("auto_approve", true)
	named["auto_approved_by"] = e.userID("carol")
	if r := e.sendTemplate("alice", "POST", docTemplates, named, "poa.docx", tpl); r.Status != 400 {
		t.Fatalf("client names the approver: %d %s", r.Status, r.Raw)
	}
	on := with("auto_approve", true)
	created := e.sendTemplate("alice", "POST", docTemplates, on, "poa.docx", tpl)
	if created.Status != 201 || created.Body["auto_approve"] != true || created.Body["auto_approved_by"] != e.userID("alice") {
		t.Fatalf("create: %d %s", created.Status, created.Raw)
	}
	templateID := created.Body["id"].(string)

	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri Bir", "fields": map[string]any{
		"full_name": "Əliyev Vəli", "phone": "0501234567", "dl_number": "XX000001", "plate": "00-ZZ-000"}})
	issued := func() map[string]any {
		t.Helper()
		return e.must(201, "carol", "POST", items+"/1/documents", map[string]any{"template_id": templateID}).Body["item"].(map[string]any)
	}
	statusOf := func(it map[string]any) any { return it["status"].(map[string]any)["id"] }

	// Issued by hand: approved at once, the signed render opens.
	doc := issued()
	if statusOf(doc) != done {
		t.Fatalf("issued document status: %v", statusOf(doc))
	}
	e.must(201, "carol", "POST", docItems+"/1/documents/render", map[string]any{"signed": true})
	if n := e.count(`SELECT count(*) FROM approval_requests WHERE state = 'approved' AND closed_by = $1`, e.userID("alice")); n != 1 {
		t.Fatalf("approved requests: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM events WHERE action = 'approval.applied' AND payload -> 'auto' ->> 'template_id' = $1`, templateID); n != 1 {
		t.Fatalf("audited automatic approvals: %d", n)
	}

	// Renewed: approved too.
	next := e.must(201, "carol", "POST", docItems+"/1/documents/renew", map[string]any{}).Body["item"].(map[string]any)
	if statusOf(next) != done {
		t.Fatalf("renewed document status: %v", statusOf(next))
	}

	// Another edit keeps the approving admin; turning it off clears it and
	// documents wait for a person again.
	path := docTemplates + "/" + templateID
	if got := e.must(200, "alice", "PATCH", path, with("auto_approve", true)).Body["auto_approved_by"]; got != e.userID("alice") {
		t.Fatalf("approver after an edit: %v", got)
	}
	off := e.must(200, "alice", "PATCH", path, cfg).Body
	if off["auto_approve"] != false || off["auto_approved_by"] != nil {
		t.Fatalf("turned off: %v / %v", off["auto_approve"], off["auto_approved_by"])
	}
	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri İki", "fields": map[string]any{
		"full_name": "Vəliyev Əli", "phone": "0507654321", "dl_number": "XX000002", "plate": "00-ZZ-001"}})
	manual := e.must(201, "carol", "POST", items+"/2/documents", map[string]any{"template_id": templateID}).Body["item"].(map[string]any)
	if statusOf(manual) != todo {
		t.Fatalf("document without automatic approval: %v", statusOf(manual))
	}
}
