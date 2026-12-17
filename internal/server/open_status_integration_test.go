package server

import (
	"strings"
	"testing"
)

// A status added from the table (ADR-0138, "open"): placed before the
// closed statuses, and free to move to and from in a workflow that
// enforces transitions.
func TestOpenStatusFromTable(t *testing.T) {
	e := newP1Env(t)
	e.setup()
	wf := e.defaultWorkflow()
	path := wfBase + "/" + wf["id"].(string)
	todo, inProgress, done := statusID(t, wf, "To Do"), statusID(t, wf, "In Progress"), statusID(t, wf, "Done")
	e.must(201, "alice", "POST", path+"/transitions", map[string]any{"name": "Start", "from_status_id": todo, "to_status_id": inProgress})
	e.must(201, "alice", "POST", path+"/transitions", map[string]any{"name": "Finish", "from_status_id": inProgress, "to_status_id": done})
	e.must(200, "alice", "PATCH", path, map[string]any{"enforce_transitions": true})

	// Admins only, as every workflow change.
	if r := e.call("carol", "POST", path+"/statuses", map[string]any{"name": "Dizayn", "category": "in_progress", "open": true}); r.Status != 403 {
		t.Fatalf("member adds a status: %d %s", r.Status, r.Raw)
	}
	wf = e.must(201, "alice", "POST", path+"/statuses", map[string]any{"name": " Dizayn ", "category": "in_progress", "open": true}).Body
	var order []string
	for _, s := range wf["statuses"].([]any) {
		order = append(order, s.(map[string]any)["name"].(string))
	}
	if got := strings.Join(order, ","); !strings.HasPrefix(got, "To Do,In Progress,Dizayn,Done") {
		t.Fatalf("order: %s", got)
	}
	design := statusID(t, wf, "Dizayn")

	// To Do → Dizayn → Done, both outside the old transitions.
	e.must(201, "carol", "POST", items, map[string]any{"title": "Post"})
	e.must(200, "carol", "PATCH", items+"/1", map[string]any{"version": 1, "status_id": design})
	allowed := e.must(200, "carol", "GET", items+"/1/transitions", nil).Body["statuses"].([]any)
	if len(allowed) < 3 {
		t.Fatalf("from Dizayn: %v", allowed)
	}
	e.must(200, "carol", "PATCH", items+"/1", map[string]any{"version": 2, "status_id": done})
	// The old rules still hold between the old statuses.
	e.must(201, "carol", "POST", items, map[string]any{"title": "Other"})
	if r := e.call("carol", "PATCH", items+"/2", map[string]any{"version": 1, "status_id": done}); r.Status != 422 {
		t.Fatalf("To Do → Done: %d %s", r.Status, r.Raw)
	}

	// A plain add (settings page) stays last and adds no transitions.
	before := len(wf["transitions"].([]any))
	wf = e.must(201, "alice", "POST", path+"/statuses", map[string]any{"name": "Arxiv", "category": "todo"}).Body
	sts := wf["statuses"].([]any)
	if sts[len(sts)-1].(map[string]any)["name"] != "Arxiv" || len(wf["transitions"].([]any)) != before {
		t.Fatalf("plain add: %v", wf)
	}
}
