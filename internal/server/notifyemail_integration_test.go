package server

import (
	"context"
	"strings"
	"testing"
)

// One notification address (ADR-0078): every mail but invitations goes only
// there; birthdays reach Mattermost-style chat text and one daily mail.
func TestNotifyEmailAndBirthdays(t *testing.T) {
	e := newP1Env(t)
	e.setup() // alice owner, bob guest, carol member
	ctx := context.Background()
	ws := "/api/v1/workspaces/acme"
	e.must(403, "carol", "PUT", ws+"/notify-email", map[string]any{"notify_email": "ops@example.com"})
	e.must(422, "alice", "PUT", ws+"/notify-email", map[string]any{"notify_email": "not an address"})
	if got := e.must(200, "alice", "PUT", ws+"/notify-email", map[string]any{"notify_email": " ops@example.com "}).Body; got["notify_email"] != "ops@example.com" {
		t.Fatalf("saved: %v", got)
	}

	// The default "notify on reassignment" rule mails the new assignee: it
	// goes to the notification address instead.
	carolID := e.must(200, "carol", "GET", "/api/v1/me", nil).Body["id"]
	e.must(201, "alice", "POST", items, map[string]any{"title": "Ad günü bu gün"}) // ACME-1
	e.must(200, "alice", "PATCH", items+"/1", map[string]any{"version": 1, "assignee_id": carolID})
	e.drain()
	msgs := e.mail.messages()
	if len(msgs) == 0 {
		t.Fatal("no mail sent")
	}
	for _, m := range msgs {
		if len(m.To) != 1 || m.To[0] != "ops@example.com" {
			t.Fatalf("mail not redirected: %+v", m.To)
		}
	}

	// Birthdays: one mail a day listing them, to the notification address.
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "bday", "name": "Ad günü", "type": "date"})
	e.must(200, "alice", "PUT", bindPath("task", "bday"), map[string]any{"required": false})
	e.must(200, "alice", "PATCH", ws, map[string]any{"overdue_digest_hour": 0})
	today := e.wsToday("acme")
	born := today.AddDate(-40, 0, 0).Format("2006-01-02")
	v := e.must(200, "alice", "GET", items+"/1", nil).Body["version"]
	e.must(200, "alice", "PATCH", items+"/1", map[string]any{"version": v, "fields": map[string]any{"bday": born}})
	e.must(200, "alice", "PUT", "/api/v1/workspaces/acme/projects/ACME/date-reminder", map[string]any{"field": "bday"})
	before := len(e.mail.messages())
	if n, err := e.st.EmitDateReminders(ctx); err != nil || n != 1 {
		t.Fatalf("anniversaries: %d %v", n, err)
	}
	e.drain()
	e.drain()
	msgs = e.mail.messages()[before:]
	var bday []string
	for _, m := range msgs {
		if strings.HasPrefix(m.Subject, "🎂") {
			bday = append(bday, m.To[0]+"|"+m.Subject+"|"+m.Body)
		}
	}
	if len(bday) != 1 || !strings.HasPrefix(bday[0], "ops@example.com|🎂 Bu gün: Ad günü — ACME-1 Ad günü bu gün") ||
		!strings.Contains(bday[0], "(40 yaş)") {
		t.Fatalf("birthday mail: %q", bday)
	}

	// Invitations still go to the person invited.
	before = len(e.mail.messages())
	e.must(201, "alice", "POST", ws+"/invitations", map[string]any{"email": "erin@example.com", "role": "member"})
	e.drain()
	if inv := e.mail.messages()[before:]; len(inv) != 1 || inv[0].To[0] != "erin@example.com" {
		t.Fatalf("invitation redirected: %+v", inv)
	}

	// Cleared: mail goes to people again.
	if got := e.must(200, "alice", "PUT", ws+"/notify-email", map[string]any{"notify_email": nil}).Body; got["notify_email"] != nil {
		t.Fatalf("cleared: %v", got)
	}
}
