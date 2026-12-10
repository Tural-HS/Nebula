package server

import "testing"

// A template config that leaves out its optional lists (signed statuses,
// copied and holder fields) is stored with empty lists, not a 500.
func TestDocumentTemplateOptionalListsOmitted(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	e.setup()
	wf := e.must(200, "alice", "GET", "/api/v1/workspaces/acme/item-types", nil).Body["item_types"].([]any)[0].(map[string]any)["workflow_id"]
	for _, f := range [][2]string{{"phone", "text"}, {"valid_from", "date"}, {"valid_until", "date"}} {
		e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": f[0], "name": f[0], "type": f[1]})
	}
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/item-types", map[string]any{"key": "poa", "name": "Etibarnamə", "workflow_id": wf})
	for _, k := range []string{"phone", "valid_from", "valid_until"} {
		e.must(200, "alice", "PUT", bindPath("poa", k), map[string]any{"required": false})
	}
	e.must(201, "alice", "POST", projectsPath, map[string]any{"key": "ETB", "name": "Etibarnamələr"})
	body := `<w:p><w:r><w:t>{{title | upper}} / {{field.phone}} / {{field.valid_from}} – {{field.valid_until}}</w:t></w:r></w:p>`
	cfg := map[string]any{"name": "Etibarnamə", "project": "ETB", "type_key": "poa",
		"start_field": "valid_from", "end_field": "valid_until", "valid_months": 1}
	r := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", testTemplate(t, body))
	if r.Status != 201 {
		t.Fatalf("create without lists: %d %s", r.Status, r.Raw)
	}
	for _, k := range []string{"signed_status_ids", "copy_fields", "holder_fields"} {
		if v, ok := r.Body[k].([]any); !ok || len(v) != 0 {
			t.Errorf("%s: %v", k, r.Body[k])
		}
	}
}
