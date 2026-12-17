package server

import (
	"slices"
	"strings"
	"testing"
)

// Direct mail (ADR-0096): with a notification address set, an approval
// request and a send_email action marked direct still reach their own
// recipients right away; other mail keeps waiting for the daily mail.
func TestDirectMailBypassesNotificationAddress(t *testing.T) {
	e := newP1Env(t)
	wf, _, inProgress, done := e.approvalSetup()
	e.must(200, "alice", "PUT", "/api/v1/workspaces/acme/notify-email", map[string]any{"notify_email": "ops@example.com"})
	rules := "/api/v1/workspaces/acme/automations"

	t.Run("direct is only for send_email", func(t *testing.T) {
		r := e.call("alice", "POST", rules, map[string]any{"name": "x", "trigger": "item.created",
			"actions": []any{map[string]any{"type": "set_assignee", "direct": true}}})
		if r.Status != 422 || !contains(r.Raw, "direct") {
			t.Fatalf("direct on set_assignee: %d %s", r.Status, r.Raw)
		}
	})

	e.must(201, "alice", "POST", rules, map[string]any{"name": "Yeni tapşırıq", "trigger": "item.created",
		"actions": []any{
			map[string]any{"type": "send_email", "to": []string{"erin@example.com"}, "subject": "Dərhal {{item.key}}", "body": "x", "direct": true},
			map[string]any{"type": "send_email", "to": []string{"erin@example.com"}, "subject": "Toplu {{item.key}}", "body": "y"},
		}})
	e.must(201, "carol", "POST", items, map[string]any{"title": "Ödəniş 1"}) // ACME-1
	e.drain()
	msgs := e.mail.messages()
	if len(msgs) != 1 || !slices.Equal(msgs[0].To, []string{"erin@example.com"}) || msgs[0].Subject != "Dərhal ACME-1" {
		t.Fatalf("after create: %+v", msgs)
	}
	if n := e.count(`SELECT count(*) FROM mail_digest WHERE subject = 'Toplu ACME-1'`); n != 1 {
		t.Fatalf("non-direct mail not held: %d", n)
	}

	// An approval request mails exactly the approvers the bell reached:
	// eve and erin, not carol who asked.
	e.must(200, "alice", "PUT", policyPath(wf, done), map[string]any{"min_approvals": 1, "approver_roles": []string{"member"}})
	e.must(200, "carol", "PATCH", items+"/1", map[string]any{"version": e.version("1"), "status_id": inProgress})
	before := len(e.mail.messages())
	e.must(201, "carol", "POST", items+"/1/approvals", map[string]any{"version": e.version("1"), "to_status_id": done})
	e.drain()
	e.drain()
	msgs = e.mail.messages()[before:]
	if len(msgs) != 1 {
		t.Fatalf("approval mails: %+v", msgs)
	}
	m := msgs[0]
	var to []string
	for _, a := range m.To {
		to = append(to, strings.ToLower(a))
	}
	slices.Sort(to)
	if !slices.Equal(to, []string{"erin@example.com", "eve@example.com"}) {
		t.Fatalf("approval mail to %v", m.To)
	}
	if m.Subject != "Təsdiqinizi gözləyir: ACME-1 Ödəniş 1" || !strings.Contains(m.Body, "təsdiqinizi istəyir") || !strings.Contains(m.Body, "ACME-1 Ödəniş 1") {
		t.Fatalf("approval mail: %q %q", m.Subject, m.Body)
	}
}

// ADR-0139: direct mail whose only recipient is the notification address
// itself (a project's reminder address set to it) joins the daily mail;
// direct mail to anyone else still leaves at once.
func TestDirectMailToNotificationAddressJoinsDailyMail(t *testing.T) {
	e := newP1Env(t)
	e.approvalSetup() // members: alice, bob, carol, eve, erin
	e.must(200, "alice", "PUT", "/api/v1/workspaces/acme/notify-email", map[string]any{"notify_email": "Erin@example.com"})
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/automations", map[string]any{"name": "Xatırlatma", "trigger": "item.created",
		"actions": []any{
			map[string]any{"type": "send_email", "to": []string{"erin@example.com"}, "subject": "Ümumi {{item.key}}", "body": "x", "direct": true},
			map[string]any{"type": "send_email", "to": []string{"eve@example.com"}, "subject": "Şəxsi {{item.key}}", "body": "y", "direct": true},
		}})
	e.must(201, "carol", "POST", items, map[string]any{"title": "Sığorta"}) // ACME-1
	e.drain()
	msgs := e.mail.messages()
	if len(msgs) != 1 || !slices.Equal(msgs[0].To, []string{"eve@example.com"}) {
		t.Fatalf("sent at once: %+v", msgs)
	}
	if n := e.count(`SELECT count(*) FROM mail_digest WHERE subject = 'Ümumi ACME-1'`); n != 1 {
		t.Fatalf("mail to the notification address not held: %d", n)
	}
}
