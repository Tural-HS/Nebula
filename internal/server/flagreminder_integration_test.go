package server

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// Unticked boolean fields announced every day until ticked (ADR-0133):
// only items whose type carries a field, only open ones, once a day, to the
// assignee (or the viewers), the reminder address and item.date_reminder
// webhooks.
func TestFlagReminders(t *testing.T) {
	e := newP1Env(t)
	e.setup() // alice owner, bob guest, carol member
	ctx := context.Background()
	carol := e.userID("carol")
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "sms_radar", "name": "SMS Radar", "type": "boolean"})
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "portal_reg", "name": "Portalda qeydiyyat", "type": "boolean"})
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "nv", "name": "NV", "type": "text"})
	for _, k := range []string{"sms_radar", "portal_reg"} {
		e.must(200, "alice", "PUT", bindPath("task", k), map[string]any{"required": false})
	}
	e.must(200, "alice", "PATCH", "/api/v1/workspaces/acme", map[string]any{"overdue_digest_hour": 0})

	e.must(201, "alice", "POST", items, map[string]any{"title": "Heç biri", "assignee_id": carol})                                           // ACME-1: both missing
	e.must(201, "alice", "POST", items, map[string]any{"title": "Yarım", "assignee_id": carol, "fields": map[string]any{"sms_radar": true}}) // ACME-2: portal missing
	e.must(201, "alice", "POST", items, map[string]any{"title": "Hazır", "assignee_id": carol,
		"fields": map[string]any{"sms_radar": true, "portal_reg": true}}) // ACME-3: done
	e.must(201, "alice", "POST", items, map[string]any{"title": "Sürücü", "type": "bug", "assignee_id": carol}) // ACME-4: type without the fields
	e.must(201, "alice", "POST", items, map[string]any{"title": "İcraçısız"})                                   // ACME-5: no assignee

	rules := "/api/v1/workspaces/acme/projects/ACME/rules"
	flag := func(notify string, fields ...string) map[string]any {
		return map[string]any{"flag_reminder": map[string]any{"fields": fields, "notify": notify}, "remind_email": "office@example.com"}
	}
	e.must(422, "alice", "PUT", rules, flag("assignee"))
	e.must(422, "alice", "PUT", rules, flag("assignee", "nv"))
	e.must(422, "alice", "PUT", rules, flag("everyone", "sms_radar"))
	e.must(422, "alice", "PUT", rules, flag("assignee", "sms_radar", "sms_radar"))
	e.must(403, "carol", "PUT", rules, flag("assignee", "sms_radar", "portal_reg"))
	got := e.must(200, "alice", "PUT", rules, flag("assignee", "sms_radar", "portal_reg")).Body
	if f, _ := got["flag_reminder"].(map[string]any); f == nil || f["notify"] != "assignee" {
		t.Fatalf("saved: %v", got)
	}
	if f, _ := e.must(200, "carol", "GET", rules, nil).Body["flag_reminder"].(map[string]any); f == nil || len(f["fields"].([]any)) != 2 {
		t.Fatalf("read back: %v", f)
	}

	n, err := e.st.EmitFlagReminders(ctx)
	if err != nil || n != 3 {
		t.Fatalf("emitted %d, %v; want 3 (ACME-1, 2, 5)", n, err)
	}
	if n, _ := e.st.EmitFlagReminders(ctx); n != 0 {
		t.Fatalf("second run the same day emitted %d", n)
	}
	var lines []string
	rows, err := e.pool.Query(ctx, `SELECT payload->>'field_name' FROM events WHERE action = 'item.date_reminder' AND payload->>'kind' = 'flags' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, s)
	}
	if !slices.Equal(lines, []string{"SMS Radar, Portalda qeydiyyat", "Portalda qeydiyyat", "SMS Radar, Portalda qeydiyyat"}) {
		t.Fatalf("event lines: %q", lines)
	}
	e.drain()
	reminders := func(user string) []string {
		var out []string
		for _, k := range kinds(e.notes(user, "")) {
			if strings.HasPrefix(k, "date_reminder:") {
				out = append(out, k)
			}
		}
		slices.Sort(out)
		return out
	}
	// Assignee only: carol gets her two items; the owner, who sees the
	// project, gets none; ACME-5 without an assignee notifies nobody in the app.
	if got := reminders("carol"); !slices.Equal(got, []string{"date_reminder:ACME-1", "date_reminder:ACME-2"}) {
		t.Fatalf("carol: %v", got)
	}
	if got := reminders("alice"); len(got) != 0 {
		t.Fatalf("alice: %v", got)
	}
	var subject, body, to string
	if err := e.pool.QueryRow(ctx, `SELECT payload->>'subject', payload->>'body', payload->'to'->>0 FROM jobs WHERE kind = 'email.send' AND payload->>'subject' LIKE '⚠️%'`).Scan(&subject, &body, &to); err != nil {
		t.Fatal(err)
	}
	if to != "office@example.com" || subject != "⚠️ Aktivləşdirilməyib (3)" || !strings.Contains(body, "ACME-2 Yarım — aktivləşdirilməyib: Portalda qeydiyyat") {
		t.Fatalf("mail: %q %q %q", to, subject, body)
	}

	// The next day (the runs moved back a day) everything still unticked
	// comes again; ticking and closing stop it.
	if _, err := e.pool.Exec(ctx, `UPDATE date_reminder_runs SET due = due - 1, day = day - 1 WHERE field_key = '#flags'`); err != nil {
		t.Fatal(err)
	}
	v := e.must(200, "alice", "GET", items+"/2", nil).Body["version"]
	e.must(200, "alice", "PATCH", items+"/2", map[string]any{"version": v, "fields": map[string]any{"portal_reg": true}})
	var doneID string
	for _, it := range e.must(200, "carol", "GET", "/api/v1/workspaces/acme/item-types", nil).Body["item_types"].([]any) {
		for _, s := range it.(map[string]any)["statuses"].([]any) {
			if s.(map[string]any)["name"] == "Done" && it.(map[string]any)["key"] == "task" {
				doneID = s.(map[string]any)["id"].(string)
			}
		}
	}
	v = e.must(200, "alice", "GET", items+"/5", nil).Body["version"]
	e.must(200, "alice", "PATCH", items+"/5", map[string]any{"version": v, "status_id": doneID})
	if n, err := e.st.EmitFlagReminders(ctx); err != nil || n != 1 {
		t.Fatalf("next day: %d %v; want 1 (ACME-1)", n, err)
	}

	// "viewers": like date reminders, everyone who sees the project (no guests).
	e.must(200, "alice", "PUT", rules, flag("viewers", "sms_radar"))
	if _, err := e.pool.Exec(ctx, `DELETE FROM date_reminder_runs WHERE field_key = '#flags'`); err != nil {
		t.Fatal(err)
	}
	if n, err := e.st.EmitFlagReminders(ctx); err != nil || n != 1 {
		t.Fatalf("viewers: %d %v; want 1 (ACME-1)", n, err)
	}
	e.drain()
	if got := reminders("alice"); !slices.Equal(got, []string{"date_reminder:ACME-1"}) {
		t.Fatalf("viewers, alice: %v", got)
	}
	if got := reminders("bob"); len(got) != 0 {
		t.Fatalf("guest: %v", got)
	}

	// Off: nothing.
	e.must(200, "alice", "PUT", rules, map[string]any{"flag_reminder": nil})
	if _, err := e.pool.Exec(ctx, `DELETE FROM date_reminder_runs`); err != nil {
		t.Fatal(err)
	}
	if n, err := e.st.EmitFlagReminders(ctx); err != nil || n != 0 {
		t.Fatalf("off: %d %v", n, err)
	}
}
