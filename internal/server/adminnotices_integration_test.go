package server

import (
	"context"
	"testing"
)

// Admin notices (ADR-0149): admins hear when a person changes a marked field
// or deletes an item, and nothing else.
func TestAdminNotices(t *testing.T) {
	e := newP1Env(t)
	e.setup() // alice owner, bob guest, carol member
	fields := "/api/v1/workspaces/acme/fields"
	paid := map[string]any{"key": "paid", "name": "Paid", "type": "boolean", "options": map[string]any{"notify_admins": true}}
	f := e.must(201, "alice", "POST", fields, paid).Body
	if f["options"].(map[string]any)["notify_admins"] != true {
		t.Fatalf("notify_admins not stored: %v", f)
	}
	sel := e.must(201, "alice", "POST", fields, map[string]any{"key": "insurer", "name": "Insurer", "type": "select",
		"options": map[string]any{"choices": []map[string]any{{"label": "Alpha"}, {"label": "Beta"}}}}).Body
	e.must(200, "alice", "PATCH", fields+"/insurer", map[string]any{"options": map[string]any{"notify_admins": true}})
	beta := sel["options"].(map[string]any)["choices"].([]any)[1].(map[string]any)["id"]
	e.must(201, "alice", "POST", fields, map[string]any{"key": "plain", "name": "Plain", "type": "text"})
	for _, k := range []string{"paid", "insurer", "plain"} {
		e.must(200, "alice", "PUT", bindPath("task", k), map[string]any{})
	}
	reset := func() {
		t.Helper()
		e.drain()
		if _, err := e.pool.Exec(context.Background(), `DELETE FROM notifications`); err != nil {
			t.Fatal(err)
		}
	}

	e.must(201, "carol", "POST", items, map[string]any{"title": "One"}) // ACME-1
	reset()

	// A marked field: the owner hears what changed; the member who did it does not.
	e.must(200, "carol", "PATCH", items+"/1", map[string]any{"version": 1, "fields": map[string]any{"paid": true, "insurer": beta, "plain": "x"}})
	e.drain()
	got := e.notes("alice", "")
	if !sameList(kinds(got), []string{"field_changed:ACME-1"}) {
		t.Fatalf("alice: %v", kinds(got))
	}
	ch := got[0]["changes"].([]any)
	if len(ch) != 2 || ch[0].(map[string]any)["name"] != "Insurer" || ch[0].(map[string]any)["to"] != "Beta" ||
		ch[1].(map[string]any)["name"] != "Paid" || ch[1].(map[string]any)["from"] != nil || ch[1].(map[string]any)["to"] != true {
		t.Fatalf("changes: %v", ch)
	}
	if n := e.notes("carol", ""); len(n) != 0 {
		t.Fatalf("the member was notified: %v", kinds(n))
	}
	reset()

	// An unmarked field, and the admin's own change: nothing.
	e.must(200, "carol", "PATCH", items+"/1", map[string]any{"version": 2, "fields": map[string]any{"plain": "y"}})
	e.must(200, "alice", "PATCH", items+"/1", map[string]any{"version": 3, "fields": map[string]any{"paid": false}})
	e.drain()
	if n := e.notes("alice", ""); len(n) != 0 {
		t.Fatalf("alice: %v", kinds(n))
	}

	// Changed by a rule or the system: nothing.
	e.must(200, "carol", "PATCH", items+"/1", map[string]any{"version": 4, "fields": map[string]any{"paid": true}})
	var id int64
	if err := e.pool.QueryRow(context.Background(), `SELECT max(id) FROM events WHERE action = 'item.updated'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	ev, err := e.st.GetEvent(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	ev.Source = "automation"
	if n, err := e.st.CreateNotifications(context.Background(), ev); err != nil || n != 0 {
		t.Fatalf("a rule's change was announced: %d (%v)", n, err)
	}

	// Deleted: another admin hears of it, and the entry outlives the item.
	e.must(201, "carol", "POST", items, map[string]any{"title": "Two"}) // ACME-2
	if _, err := e.pool.Exec(context.Background(), `UPDATE workspace_members SET role = 'admin' WHERE user_id = $1`, e.userID("carol")); err != nil {
		t.Fatal(err)
	}
	reset()
	e.must(204, "alice", "DELETE", items+"/2", nil)
	e.drain()
	if n := kinds(e.notes("carol", "")); !sameList(n, []string{"item_deleted:ACME-2"}) {
		t.Fatalf("carol: %v", n)
	}
	if e.unread("carol") != 1 {
		t.Fatal("not counted as unread")
	}

	// In a strict project, moving to a cancelled status is the deletion.
	reset()
	e.must(200, "alice", "PATCH", projectsPath+"/ACME", map[string]any{"strict_cancel": true})
	var canceled string
	if err := e.pool.QueryRow(context.Background(), `SELECT s.id::text FROM items i JOIN statuses c ON c.id = i.status_id
		JOIN statuses s ON s.workflow_id = c.workflow_id AND s.category = 'canceled'
		WHERE i.title = 'One' LIMIT 1`).Scan(&canceled); err != nil {
		t.Fatal(err)
	}
	e.must(200, "alice", "PATCH", items+"/1", map[string]any{"version": 5, "status_id": canceled})
	e.drain()
	if n := kinds(e.notes("carol", "")); !sameList(n, []string{"item_deleted:ACME-1"}) {
		t.Fatalf("strict deletion, carol: %v", n)
	}

	// No longer an admin: the entries are gone from the list.
	if _, err := e.pool.Exec(context.Background(), `UPDATE workspace_members SET role = 'member' WHERE user_id = $1`, e.userID("carol")); err != nil {
		t.Fatal(err)
	}
	if n := e.notes("carol", ""); len(n) != 0 {
		t.Fatalf("a former admin still sees: %v", kinds(n))
	}
}
