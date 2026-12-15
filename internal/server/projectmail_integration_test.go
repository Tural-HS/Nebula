package server

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// Project mail only to the project's address (ADR-0129): with mail_only on,
// rule mail, mentions and the project's overdue digest lines go right away to
// the project's reminder address, never to the workspace's notification
// address or its daily mail; other projects keep the daily mail.
func TestProjectMailOnly(t *testing.T) {
	e := newP1Env(t)
	e.setup() // alice owner, bob guest, carol member
	ctx := context.Background()
	ws := "/api/v1/workspaces/acme"
	ops := ws + "/projects/OPS/items"
	rules := ws + "/projects/ACME/rules"
	e.must(201, "alice", "POST", ws+"/projects", map[string]any{"key": "OPS", "name": "Ops"})
	e.must(200, "alice", "PUT", ws+"/notify-email", map[string]any{"notify_email": "ops@example.com"})
	e.must(200, "alice", "PATCH", ws, map[string]any{"overdue_digest_hour": 0, "overdue_digest_minute": 0, "overdue_digest_days_off": true})

	got := e.must(200, "alice", "PUT", rules, map[string]any{"mail_only": true, "remind_email": "pay@example.com"}).Body
	if got["mail_only"] != true || got["remind_email"] != "pay@example.com" {
		t.Fatalf("saved: %v", got)
	}
	if got := e.must(200, "carol", "GET", rules, nil).Body; got["mail_only"] != true {
		t.Fatalf("read back: %v", got)
	}
	if n := e.count(`SELECT count(*) FROM events WHERE action = 'project_rules.updated' AND (payload->>'mail_only')::boolean`); n != 1 {
		t.Fatalf("audit events with mail_only: %d", n)
	}

	e.must(201, "alice", "POST", ws+"/automations", map[string]any{"name": "Yeni", "trigger": "item.created",
		"actions": []any{map[string]any{"type": "send_email", "to": []string{"carol@example.com"}, "subject": "Yeni {{item.key}}", "body": "x"}}})
	yesterday := e.wsToday("acme").AddDate(0, 0, -1).Format("2006-01-02")
	e.must(201, "alice", "POST", items, map[string]any{"title": "Ödəniş", "due_date": yesterday}) // ACME-1
	e.must(201, "alice", "POST", ops, map[string]any{"title": "Başqa iş", "due_date": yesterday}) // OPS-1
	e.drain()

	// Rule mail: ACME's goes to its own address now, OPS's waits for the daily mail.
	msgs := e.mail.messages()
	if len(msgs) != 1 || !slices.Equal(msgs[0].To, []string{"pay@example.com"}) || msgs[0].Subject != "Yeni ACME-1" {
		t.Fatalf("rule mail: %+v", msgs)
	}
	if n := e.count(`SELECT count(*) FROM mail_digest WHERE subject = 'Yeni OPS-1'`); n != 1 {
		t.Fatalf("OPS rule mail not held: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM mail_digest WHERE subject LIKE '%ACME%'`); n != 0 {
		t.Fatalf("ACME mail held for the daily mail: %d", n)
	}

	// A mention on an ACME item: the project's address too.
	e.must(201, "carol", "POST", items+"/1/comments", map[string]any{"body": "Bax " + mention(e.userID("bob"))})
	e.drain()
	msgs = e.mail.messages()
	if len(msgs) != 2 || !slices.Equal(msgs[1].To, []string{"pay@example.com"}) || !strings.Contains(msgs[1].Subject, "[ACME-1]") {
		t.Fatalf("mention mail: %+v", msgs)
	}

	// The overdue digest: ACME's lines as their own mail, right away.
	if n, err := e.st.EmitOverdueDigests(ctx); err != nil || n != 1 {
		t.Fatalf("overdue digest: %d %v", n, err)
	}
	e.drain()
	e.drain()
	msgs = e.mail.messages()
	if len(msgs) != 3 {
		t.Fatalf("after the digest: %+v", msgs)
	}
	m := msgs[2]
	if !slices.Equal(m.To, []string{"pay@example.com"}) || !strings.HasPrefix(m.Subject, "ACME · 📋 Son tarixlər: gecikmədə 1") ||
		!strings.Contains(m.Body, "⚠️ Gecikmədə olanlar (1):\n• ACME-1 Ödəniş") || strings.Contains(m.Body, "OPS-1") {
		t.Fatalf("project digest: %q %q", m.Subject, m.Body)
	}

	if e.wsNow("acme").Hour() == 0 && e.wsNow("acme").Minute() < 15 {
		t.Skip("too close to midnight in the workspace time zone")
	}
	if n, err := e.st.FlushMailDigests(ctx); err != nil || n != 1 {
		t.Fatalf("flush: %d %v", n, err)
	}
	e.drain()
	msgs = e.mail.messages()
	if len(msgs) != 4 {
		t.Fatalf("daily mails: %+v", msgs)
	}
	m = msgs[3]
	if !slices.Equal(m.To, []string{"ops@example.com"}) || !strings.Contains(m.Body, "OPS-1") || strings.Contains(m.Body, "ACME") ||
		!strings.Contains(m.Body, "gecikmədə 1") {
		t.Fatalf("daily mail: %q %q", m.Subject, m.Body)
	}

	// Mail only without an address: not mailed at all.
	e.must(200, "alice", "PUT", rules, map[string]any{"mail_only": true})
	e.must(201, "alice", "POST", items, map[string]any{"title": "Ünvansız"}) // ACME-2
	e.drain()
	if n := len(e.mail.messages()); n != 4 {
		t.Fatalf("mail without an address: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM mail_digest WHERE subject LIKE '%ACME-2%'`); n != 0 {
		t.Fatalf("held: %d", n)
	}

	// Off again: ACME's mail joins the daily mail like before.
	e.must(200, "alice", "PUT", rules, map[string]any{"remind_email": "pay@example.com"})
	e.must(201, "alice", "POST", items, map[string]any{"title": "Yenə"}) // ACME-3
	e.drain()
	if n := e.count(`SELECT count(*) FROM mail_digest WHERE subject = 'Yeni ACME-3'`); n != 1 {
		t.Fatalf("mail_only off: held %d", n)
	}
}
