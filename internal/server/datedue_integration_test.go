package server

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

// Dates announced ahead of time (ADR-0069): a project's rules name date
// fields and a lead time; once the date is that close, the viewers of the
// notify project get an in-app notification and an email, once per date.
func TestDateDueReminders(t *testing.T) {
	e := newP1Env(t)
	e.setup() // alice owner, bob guest, carol member
	ctx := context.Background()
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "kasko_end", "name": "KASKO bitmə", "type": "date"})
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "nv", "name": "NV", "type": "text"})
	e.must(200, "alice", "PUT", bindPath("task", "kasko_end"), map[string]any{"required": false})
	e.must(200, "alice", "PATCH", "/api/v1/workspaces/acme", map[string]any{"overdue_digest_hour": 0})
	today := e.wsToday("acme")
	day := func(n int) string { return today.AddDate(0, 0, n).Format("2006-01-02") }

	e.must(201, "alice", "POST", items, map[string]any{"title": "Yeddi gün", "fields": map[string]any{"kasko_end": day(7)}})  // ACME-1
	e.must(201, "alice", "POST", items, map[string]any{"title": "Səkkiz gün", "fields": map[string]any{"kasko_end": day(8)}}) // ACME-2
	e.must(201, "alice", "POST", items, map[string]any{"title": "Keçmiş", "fields": map[string]any{"kasko_end": day(-1)}})    // ACME-3
	e.must(201, "alice", "POST", items, map[string]any{"title": "Bu gün", "fields": map[string]any{"kasko_end": day(0)}})     // ACME-4

	rules := "/api/v1/workspaces/acme/projects/ACME/rules"
	e.must(422, "alice", "PUT", rules, map[string]any{"reminders": []any{map[string]any{"field": "nv", "days": 7}}})
	e.must(422, "alice", "PUT", rules, map[string]any{"reminders": []any{map[string]any{"field": "kasko_end", "days": 0}}})
	e.must(422, "alice", "PUT", rules, map[string]any{"queue_scope": "year"})
	e.must(403, "carol", "PUT", rules, map[string]any{})
	got := e.must(200, "alice", "PUT", rules, map[string]any{"reminders": []any{map[string]any{"field": "kasko_end", "days": 7}}}).Body
	if r, _ := got["reminders"].([]any); len(r) != 1 {
		t.Fatalf("saved: %v", got)
	}

	n, err := e.st.EmitDateDueReminders(ctx)
	if err != nil || n != 2 {
		t.Fatalf("emitted %d, %v; want 2 (today and in 7 days)", n, err)
	}
	if n, _ := e.st.EmitDateDueReminders(ctx); n != 0 {
		t.Fatalf("second run emitted %d", n)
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
	for _, u := range []string{"alice", "carol"} {
		if got := reminders(u); !slices.Equal(got, []string{"date_reminder:ACME-1", "date_reminder:ACME-4"}) {
			t.Fatalf("%s: %v", u, got)
		}
	}
	if got := reminders("bob"); len(got) != 0 {
		t.Fatalf("guest got %v", got)
	}
	// One email per person and reminder (owner and member, not the guest).
	var mails int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM jobs WHERE kind = 'email.send' AND dedupe_key LIKE 'dr:%'`).Scan(&mails); err != nil {
		t.Fatal(err)
	}
	if mails != 4 {
		t.Fatalf("reminder emails: %d, want 4", mails)
	}
	var subject string
	if err := e.pool.QueryRow(ctx, `SELECT payload->>'subject' FROM jobs WHERE kind = 'email.send' AND dedupe_key LIKE 'dr:%' AND payload->>'subject' LIKE '%ACME-1%' LIMIT 1`).Scan(&subject); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(subject, "KASKO bitmə") || !strings.Contains(subject, "7 gün qalıb") {
		t.Fatalf("subject %q", subject)
	}

	// A renewal (a new date) is announced again when it comes close.
	v := e.must(200, "alice", "GET", items+"/2", nil).Body["version"]
	e.must(200, "alice", "PATCH", items+"/2", map[string]any{"version": v, "fields": map[string]any{"kasko_end": day(3)}})
	if n, err := e.st.EmitDateDueReminders(ctx); err != nil || n != 1 {
		t.Fatalf("after the date changed: %d %v", n, err)
	}
}

// Month-scoped counters (ADR-0069): "all" and "done" count this month's list.
func TestQueueCountsMonthScope(t *testing.T) {
	e := newP1Env(t)
	e.setup()
	today := e.wsToday("acme")
	next := time.Date(today.Year(), today.Month()+1, 5, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	e.must(201, "alice", "POST", items, map[string]any{"title": "Bu ay", "due_date": today.Format("2006-01-02")})
	e.must(201, "alice", "POST", items, map[string]any{"title": "Gələn ay", "due_date": next})
	qc := items + "/queue-counts"
	if all := e.must(200, "alice", "GET", qc, nil).Body["all"]; all != 2.0 {
		t.Fatalf("unscoped all: %v", all)
	}
	e.must(200, "alice", "PUT", "/api/v1/workspaces/acme/projects/ACME/rules", map[string]any{"queue_scope": "month"})
	body := e.must(200, "alice", "GET", qc, nil).Body
	if body["all"] != 1.0 || body["week"] == nil {
		t.Fatalf("month-scoped counts: %v", body)
	}
}
