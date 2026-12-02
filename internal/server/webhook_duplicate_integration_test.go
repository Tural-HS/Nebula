package server

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// Duplicating a webhook (ADR-0082): the same chat address, its own events
// and projects; the address never appears in a response.
func TestDuplicateWebhook(t *testing.T) {
	e := newP1Env(t)
	e.setup()
	rc := newReceiver(t, 200)
	base := "/api/v1/workspaces/acme/webhooks"
	const token = "xoxTOKENduplicate0987654321"
	hookURL := rc.srv.URL + "/hooks/" + token
	src := e.must(201, "alice", "POST", base, map[string]any{"url": hookURL, "format": "slack", "events": []string{"item.status_changed"}}).Body["webhook"].(map[string]any)
	srcID := src["id"].(string)
	acmeID := e.must(200, "alice", "GET", "/api/v1/workspaces/acme/projects/ACME", nil).Body["id"]

	e.must(403, "carol", "POST", base+"/"+srcID+"/duplicate", map[string]any{"events": []string{"item.created"}})
	e.must(404, "alice", "POST", base+"/"+uuid.NewString()+"/duplicate", map[string]any{"events": []string{"item.created"}})
	e.must(422, "alice", "POST", base+"/"+srcID+"/duplicate", map[string]any{"events": []string{"nope"}})

	dup := e.must(201, "alice", "POST", base+"/"+srcID+"/duplicate", map[string]any{
		"events": []string{"item.created", "item.updated"}, "project_ids": []any{acmeID}})
	if strings.Contains(dup.Raw, token) {
		t.Fatalf("response leaks the URL: %s", dup.Raw)
	}
	w := dup.Body["webhook"].(map[string]any)
	if w["id"] == srcID || w["format"] != "slack" || len(w["events"].([]any)) != 2 || len(w["project_ids"].([]any)) != 1 {
		t.Fatalf("duplicate: %v", w)
	}
	target, err := e.st.WebhookTarget(context.Background(), uuid.MustParse(w["id"].(string)))
	if err != nil || target.URL != hookURL {
		t.Fatalf("duplicate address: %v (same: %v)", err, target.URL == hookURL)
	}

	// A new item reaches the channel through the duplicate.
	e.must(201, "alice", "POST", items, map[string]any{"title": "Yeni lizinq"})
	e.drain()
	if got := rc.count(); got != 1 {
		t.Fatalf("deliveries: %d", got)
	}
}
