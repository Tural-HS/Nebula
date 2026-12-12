package server

import (
	"context"
	"strings"
	"testing"
	"time"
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
	// is held for the daily combined mail (ADR-0081), nothing goes out yet.
	carolID := e.must(200, "carol", "GET", "/api/v1/me", nil).Body["id"]
	e.must(201, "alice", "POST", items, map[string]any{"title": "Ad günü bu gün"}) // ACME-1
	e.must(200, "alice", "PATCH", items+"/1", map[string]any{"version": 1, "assignee_id": carolID})
	e.drain()
	if msgs := e.mail.messages(); len(msgs) != 0 {
		t.Fatalf("mail sent before the daily mail: %d", len(msgs))
	}
	if n := e.count(`SELECT count(*) FROM mail_digest`); n == 0 {
		t.Fatal("assignment mail not held")
	}

	// Birthdays join the same day's mail.
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "bday", "name": "Ad günü", "type": "date"})
	e.must(200, "alice", "PUT", bindPath("task", "bday"), map[string]any{"required": false})
	// Every day: on a weekend the digest is skipped otherwise (ADR-0068).
	e.must(200, "alice", "PATCH", ws, map[string]any{"overdue_digest_hour": 0, "overdue_digest_minute": 0, "overdue_digest_days_off": true})
	today := e.wsToday("acme")
	born := today.AddDate(-40, 0, 0).Format("2006-01-02")
	v := e.must(200, "alice", "GET", items+"/1", nil).Body["version"]
	e.must(200, "alice", "PATCH", items+"/1", map[string]any{"version": v, "fields": map[string]any{"bday": born}, "due_date": today.Format("2006-01-02")})
	e.must(200, "alice", "PUT", "/api/v1/workspaces/acme/projects/ACME/date-reminder", map[string]any{"field": "bday"})
	if n, err := e.st.EmitDateReminders(ctx); err != nil || n != 1 {
		t.Fatalf("anniversaries: %d %v", n, err)
	}
	// The due/overdue digest joins it too, not only chat.
	if n, err := e.st.EmitOverdueDigests(ctx); err != nil || n != 1 {
		t.Fatalf("overdue digest: %d %v", n, err)
	}
	e.drain()
	e.drain()
	e.drain()
	if msgs := e.mail.messages(); len(msgs) != 0 {
		t.Fatalf("mail sent before the daily mail: %d", len(msgs))
	}

	// One combined mail, once a day (00:15 is past in any test run but the
	// first quarter hour after midnight).
	if e.wsNow("acme").Hour() == 0 && e.wsNow("acme").Minute() < 15 {
		t.Skip("too close to midnight in the workspace time zone")
	}
	if n, err := e.st.FlushMailDigests(ctx); err != nil || n != 1 {
		t.Fatalf("flush: %d %v", n, err)
	}
	if n, err := e.st.FlushMailDigests(ctx); err != nil || n != 0 {
		t.Fatalf("second flush the same day: %d %v", n, err)
	}
	e.drain()
	msgs := e.mail.messages()
	if len(msgs) != 1 {
		t.Fatalf("daily mails: %d", len(msgs))
	}
	m := msgs[0]
	if len(m.To) != 1 || m.To[0] != "ops@example.com" || !strings.HasPrefix(m.Subject, "📬 Nebula") {
		t.Fatalf("daily mail: %v %q", m.To, m.Subject)
	}
	if !strings.Contains(m.Body, "🎂 Bu gün: Ad günü — ACME-1 Ad günü bu gün") || !strings.Contains(m.Body, "(40 yaş)") ||
		!strings.Contains(m.Body, "ACME-1") || !strings.Contains(m.Body, "📅 Bu gün son tarix (1):\n• ACME-1 Ad günü bu gün") {
		t.Fatalf("daily mail body: %q", m.Body)
	}
	if n := e.count(`SELECT count(*) FROM mail_digest`); n != 0 {
		t.Fatalf("held mail left: %d", n)
	}

	// Mail held after today's mail waits for tomorrow's.
	v = e.must(200, "alice", "GET", items+"/1", nil).Body["version"]
	e.must(200, "alice", "PATCH", items+"/1", map[string]any{"version": v, "assignee_id": nil})
	v = e.must(200, "alice", "GET", items+"/1", nil).Body["version"]
	e.must(200, "alice", "PATCH", items+"/1", map[string]any{"version": v, "assignee_id": carolID})
	e.drain()
	if n, err := e.st.FlushMailDigests(ctx); err != nil || n != 0 || len(e.mail.messages()) != 1 {
		t.Fatalf("a second mail today: %d %v", n, err)
	}

	// Invitations still go to the person invited.
	before := len(e.mail.messages())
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

// wsNow is the wall clock in the workspace's time zone.
func (e *p1env) wsNow(slug string) time.Time {
	e.t.Helper()
	var d time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT (now() AT TIME ZONE timezone)::timestamp FROM workspaces WHERE slug = $1`, slug).Scan(&d); err != nil {
		e.t.Fatal(err)
	}
	return d
}
