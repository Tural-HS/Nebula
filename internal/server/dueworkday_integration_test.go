package server

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// Due date reminders in working days (ADR-0124): a rule on the item's own
// due date, counted in working days of the workspace calendar, announces
// each open, unpaid item once per due date.
func TestDueDateWorkdayReminders(t *testing.T) {
	e := newP1Env(t)
	e.setup() // alice owner, bob guest, carol member
	e.dueCycleFields()
	ctx := context.Background()
	e.must(200, "alice", "PATCH", "/api/v1/workspaces/acme", map[string]any{"overdue_digest_hour": 0})
	today := e.wsToday("acme")
	at := func(n int) string { return ymd(today.AddDate(0, 0, n)) }
	// Tomorrow is the only day off (like a Sunday): two working days ahead
	// reach the day after the day after tomorrow.
	e.must(200, "alice", "PUT", calPath+"/weekend", map[string]any{"weekend_days": []int{int(today.AddDate(0, 0, 1).Weekday())}})
	e.must(200, "alice", "PUT", cyclePath, dueCycle(nil))
	if _, err := e.pool.Exec(ctx, `DELETE FROM workspace_calendar_days`); err != nil { // no holidays in the way
		t.Fatal(err)
	}

	item := func(title string, due int, paid bool) {
		e.must(201, "alice", "POST", items, map[string]any{"title": title, "due_date": at(due),
			"fields": map[string]any{"loan_date": at(due), "paid": paid, "monthly": 100, "balance": 0}})
	}
	item("Üç gün", 3, false)   // ACME-1: its reminder day is today
	item("Dörd gün", 4, false) // ACME-2: reminder day tomorrow's next working day
	item("İki gün", 2, false)  // ACME-3: reminder day was yesterday (rule saved late)
	item("Keçib", -1, false)   // ACME-4: past
	item("Ödənib", 2, true)    // ACME-5: paid already
	item("Bağlı", 3, false)    // ACME-6: closed below
	item("Bu gün", 0, false)   // ACME-7: due today
	var doneID string
	for _, it := range e.must(200, "carol", "GET", "/api/v1/workspaces/acme/item-types", nil).Body["item_types"].([]any) {
		for _, s := range it.(map[string]any)["statuses"].([]any) {
			if s.(map[string]any)["name"] == "Done" && it.(map[string]any)["key"] == "task" {
				doneID = s.(map[string]any)["id"].(string)
			}
		}
	}
	e.must(200, "alice", "PATCH", items+"/6", map[string]any{"version": 1, "status_id": doneID})

	rules := "/api/v1/workspaces/acme/projects/ACME/rules"
	rule := func(r ...map[string]any) map[string]any {
		list := make([]any, len(r))
		for i := range r {
			list[i] = r[i]
		}
		return map[string]any{"reminders": list, "remind_email": "pay@example.com"}
	}
	due2 := map[string]any{"field": "due_date", "days": 2, "workdays": true}
	e.must(422, "alice", "PUT", rules, rule(due2, due2))
	e.must(422, "alice", "PUT", rules, rule(map[string]any{"field": "due_date", "days": 2, "status_field": "paid", "pending": "a", "done": "b"}))
	e.must(422, "alice", "PUT", rules, rule(map[string]any{"field": "due_date", "days": 0, "workdays": true}))
	e.must(403, "carol", "PUT", rules, rule(due2))
	got := e.must(200, "alice", "PUT", rules, rule(due2)).Body
	if r, _ := got["reminders"].([]any); len(r) != 1 || r[0].(map[string]any)["workdays"] != true {
		t.Fatalf("saved: %v", got)
	}
	if r, _ := e.must(200, "carol", "GET", rules, nil).Body["reminders"].([]any); len(r) != 1 || r[0].(map[string]any)["field"] != "due_date" {
		t.Fatalf("read back: %v", r)
	}

	n, err := e.st.EmitDateDueReminders(ctx)
	if err != nil || n != 3 {
		t.Fatalf("emitted %d, %v; want 3 (in 3 working-day-days, in 2 and today)", n, err)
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
	want := []string{"date_reminder:ACME-1", "date_reminder:ACME-3", "date_reminder:ACME-7"}
	for _, u := range []string{"alice", "carol"} {
		if got := reminders(u); !slices.Equal(got, want) {
			t.Fatalf("%s: %v", u, got)
		}
	}
	if got := reminders("bob"); len(got) != 0 {
		t.Fatalf("guest got %v", got)
	}
	var subject, body string
	if err := e.pool.QueryRow(ctx, `SELECT payload->>'subject', payload->>'body' FROM jobs WHERE kind = 'email.send'`).Scan(&subject, &body); err != nil {
		t.Fatal(err)
	}
	if subject != "⏳ Tarix xatırlatmaları (3)" || !strings.Contains(body, "ACME-1 Üç gün — Son tarix") {
		t.Fatalf("mail: %q %q", subject, body)
	}

	// A new due date (the cycle's next month, or an edit) is announced again
	// when its reminder day comes; the same date never twice.
	v := e.must(200, "alice", "GET", items+"/2", nil).Body["version"]
	e.must(200, "alice", "PATCH", items+"/2", map[string]any{"version": v, "due_date": at(3)})
	if n, err := e.st.EmitDateDueReminders(ctx); err != nil || n != 1 {
		t.Fatalf("moved due date: %d %v", n, err)
	}
	// Calendar-day rules on fields keep working beside it.
	e.must(200, "alice", "PUT", rules, rule(due2, map[string]any{"field": "loan_date", "days": 2}))
	if n, err := e.st.EmitDateDueReminders(ctx); err != nil || n != 3 {
		t.Fatalf("calendar-day field rule: %d %v; want 3 (loan dates today, in 2 days, ACME-5 too)", n, err)
	}
}
