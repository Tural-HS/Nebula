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
	// No reminder address: no email at all.
	var mails int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM jobs WHERE kind IN ('email.send', 'date_reminder.mail')`).Scan(&mails); err != nil {
		t.Fatal(err)
	}
	if mails != 0 {
		t.Fatalf("emails without an address: %d", mails)
	}

	// A renewal (a new date) is announced again when it comes close.
	v := e.must(200, "alice", "GET", items+"/2", nil).Body["version"]
	e.must(200, "alice", "PATCH", items+"/2", map[string]any{"version": v, "fields": map[string]any{"kasko_end": day(3)}})
	// With an address (ADR-0070): the run's reminders in one message to it.
	e.must(422, "alice", "PUT", rules, map[string]any{"remind_email": "not an address"})
	e.must(200, "alice", "PUT", rules, map[string]any{"reminders": []any{map[string]any{"field": "kasko_end", "days": 7}}, "remind_email": "ops@example.com"})
	e.must(201, "alice", "POST", items, map[string]any{"title": "Altı gün", "fields": map[string]any{"kasko_end": day(6)}}) // ACME-5
	if n, err := e.st.EmitDateDueReminders(ctx); err != nil || n != 2 {
		t.Fatalf("after the date changed and a new item: %d %v", n, err)
	}
	e.drain()
	rows, err := e.pool.Query(ctx, `SELECT payload->>'subject', payload->>'body', payload->'to'->>0 FROM jobs WHERE kind = 'email.send'`)
	if err != nil {
		t.Fatal(err)
	}
	type mail struct{ subject, body, to string }
	var sent []mail
	for rows.Next() {
		var m mail
		if err := rows.Scan(&m.subject, &m.body, &m.to); err != nil {
			t.Fatal(err)
		}
		sent = append(sent, m)
	}
	if len(sent) != 1 || sent[0].to != "ops@example.com" || sent[0].subject != "⏳ Tarix xatırlatmaları (2)" ||
		!strings.Contains(sent[0].body, "ACME-2 Səkkiz gün — KASKO bitmə") || !strings.Contains(sent[0].body, "ACME-5 Altı gün") {
		t.Fatalf("combined mail: %+v", sent)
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

// Reminders with a renewal status (ADR-0071): the reminder sets the status
// field to Pending and repeats every day, past the date too, until it is
// Done. A Done left over from the previous date does not hide a new date.
func TestDateRemindersStatus(t *testing.T) {
	e := newP1Env(t)
	e.setup()
	ctx := context.Background()
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "kasko_end", "name": "KASKO bitmə", "type": "date"})
	st := e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "kasko_st", "name": "KASKO statusu", "type": "select",
		"options": map[string]any{"choices": []map[string]any{{"label": "Gözləyir"}, {"label": "Görüldü"}}}})
	ids := choiceIDs(t, st)
	pending, done := ids["Gözləyir"], ids["Görüldü"]
	for _, k := range []string{"kasko_end", "kasko_st"} {
		e.must(200, "alice", "PUT", bindPath("task", k), map[string]any{"required": false})
	}
	e.must(200, "alice", "PATCH", "/api/v1/workspaces/acme", map[string]any{"overdue_digest_hour": 0})
	today := e.wsToday("acme")
	day := func(n int) string { return today.AddDate(0, 0, n).Format("2006-01-02") }

	e.must(201, "alice", "POST", items, map[string]any{"title": "Köhnə görüldü", "fields": map[string]any{"kasko_end": day(5), "kasko_st": done}}) // ACME-1
	e.must(201, "alice", "POST", items, map[string]any{"title": "Keçib", "fields": map[string]any{"kasko_end": day(-3)}})                          // ACME-2
	e.must(201, "alice", "POST", items, map[string]any{"title": "Uzaq", "fields": map[string]any{"kasko_end": day(20)}})                           // ACME-3

	rules := "/api/v1/workspaces/acme/projects/ACME/rules"
	rule := func(r map[string]any) map[string]any {
		return map[string]any{"reminders": []any{r}, "remind_email": "ops@example.com"}
	}
	e.must(422, "alice", "PUT", rules, rule(map[string]any{"field": "kasko_end", "days": 7, "pending": pending, "done": done}))
	e.must(422, "alice", "PUT", rules, rule(map[string]any{"field": "kasko_end", "days": 7, "status_field": "kasko_st", "pending": done, "done": done}))
	e.must(422, "alice", "PUT", rules, rule(map[string]any{"field": "kasko_end", "days": 7, "status_field": "kasko_end", "pending": pending, "done": done}))
	e.must(422, "alice", "PUT", rules, rule(map[string]any{"field": "kasko_end", "days": 7, "status_field": "kasko_st", "pending": "nope", "done": done}))
	e.must(200, "alice", "PUT", rules, rule(map[string]any{"field": "kasko_end", "days": 7, "status_field": "kasko_st", "pending": pending, "done": done}))

	emit := func(want int, why string) {
		t.Helper()
		if n, err := e.st.EmitDateDueReminders(ctx); err != nil || n != want {
			t.Fatalf("%s: emitted %d, %v; want %d", why, n, err, want)
		}
	}
	status := func(n string) any {
		t.Helper()
		f, _ := e.must(200, "alice", "GET", items+"/"+n, nil).Body["fields"].(map[string]any)
		return f["kasko_st"]
	}
	nextDay := func() {
		t.Helper()
		if _, err := e.pool.Exec(ctx, `UPDATE date_reminder_runs SET day = day - 1 WHERE day <> '-infinity'`); err != nil {
			t.Fatal(err)
		}
	}

	emit(2, "first run: a stale Done and a past date")
	if status("1") != pending || status("2") != pending || status("3") != nil {
		t.Fatalf("statuses: %v %v %v", status("1"), status("2"), status("3"))
	}
	emit(0, "same day")
	nextDay()
	emit(2, "next day, both still pending")

	v := e.must(200, "alice", "GET", items+"/1", nil).Body["version"]
	e.must(200, "alice", "PATCH", items+"/1", map[string]any{"version": v, "fields": map[string]any{"kasko_st": done}})
	nextDay()
	emit(1, "ACME-1 done")
	if status("1") != done {
		t.Fatalf("done was overwritten: %v", status("1"))
	}
	v = e.must(200, "alice", "GET", items+"/2", nil).Body["version"]
	e.must(200, "alice", "PATCH", items+"/2", map[string]any{"version": v, "fields": map[string]any{"kasko_end": day(365), "kasko_st": done}})
	nextDay()
	emit(0, "renewed")

	e.drain()
	var mails int
	var body string
	if err := e.pool.QueryRow(ctx, `SELECT count(*), max(payload->>'body') FILTER (WHERE payload->>'body' LIKE '%ACME-2%')
		FROM jobs WHERE kind = 'email.send'`).Scan(&mails, &body); err != nil {
		t.Fatal(err)
	}
	// The test's clock does not move, so all runs share today's mail key:
	// one message (a real next day has its own).
	if mails != 1 || !strings.Contains(body, "3 gün keçib") || !strings.Contains(body, "5 gün qalıb") {
		t.Fatalf("mails %d, body %q", mails, body)
	}
}

// Renewal on Done (ADR-0073): Done creates the next period's item once,
// with the dates moved on, the status and the listed fields emptied, linked
// to the original and to its links in other projects.
func TestDateRenewalOnDone(t *testing.T) {
	e := newP1Env(t)
	e.setup()
	ctx := context.Background()
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/projects", map[string]any{"key": "LEAS", "name": "Lizinq"})
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/projects/LEAS/items", map[string]any{"title": "İcarə"}) // LEAS-1
	for _, f := range []map[string]any{
		{"key": "p_start", "name": "Başlanğıc", "type": "date"},
		{"key": "p_end", "name": "Bitmə", "type": "date"},
		{"key": "p_no", "name": "Müqavilə №", "type": "text"},
		{"key": "p_value", "name": "Dəyər", "type": "number"},
	} {
		e.must(201, "alice", "POST", fieldsPath, f)
	}
	st := e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "p_st", "name": "Status", "type": "select",
		"options": map[string]any{"choices": []map[string]any{{"label": "Gözləyir"}, {"label": "Görüldü"}}}})
	ids := choiceIDs(t, st)
	for _, k := range []string{"p_start", "p_end", "p_no", "p_value", "p_st"} {
		e.must(200, "alice", "PUT", bindPath("task", k), map[string]any{"required": false})
	}
	rules := "/api/v1/workspaces/acme/projects/ACME/rules"
	base := map[string]any{"field": "p_end", "days": 7, "status_field": "p_st", "pending": ids["Gözləyir"], "done": ids["Görüldü"]}
	with := func(extra map[string]any) map[string]any {
		r := map[string]any{}
		for k, v := range base {
			r[k] = v
		}
		for k, v := range extra {
			r[k] = v
		}
		return map[string]any{"reminders": []any{r}}
	}
	e.must(422, "alice", "PUT", rules, with(map[string]any{"renew_from": "p_end"}))
	e.must(422, "alice", "PUT", rules, with(map[string]any{"renew_from": "p_no"}))
	e.must(422, "alice", "PUT", rules, with(map[string]any{"renew_from": "p_start", "renew_clear": []string{"p_end"}}))
	e.must(422, "alice", "PUT", rules, with(map[string]any{"renew_clear": []string{"p_no"}}))
	e.must(200, "alice", "PUT", rules, with(map[string]any{"renew_from": "p_start", "renew_clear": []string{"p_no"}}))

	e.must(201, "alice", "POST", items, map[string]any{"title": "KASKO", "fields": map[string]any{
		"p_start": "2025-12-04", "p_end": "2026-12-04", "p_no": "MV-1", "p_value": 39400, "p_st": ids["Gözləyir"]}}) // ACME-1
	e.must(201, "carol", "POST", items+"/1/links", map[string]any{"type": "relates", "target": "LEAS-1"})
	e.must(201, "alice", "POST", items, map[string]any{"title": "Qonşu"}) // ACME-2
	e.must(201, "alice", "POST", items+"/1/links", map[string]any{"type": "relates", "target": "ACME-2"})

	renew := func(want int, why string) {
		t.Helper()
		if n, err := e.st.RenewDoneItems(ctx); err != nil || n != want {
			t.Fatalf("%s: renewed %d, %v; want %d", why, n, err, want)
		}
	}
	renew(0, "pending")
	v := e.must(200, "alice", "GET", items+"/1", nil).Body["version"]
	e.must(200, "alice", "PATCH", items+"/1", map[string]any{"version": v, "fields": map[string]any{"p_st": ids["Görüldü"]}})
	renew(1, "done")
	renew(0, "again")

	next := e.must(200, "alice", "GET", items+"/3", nil).Body
	f, _ := next["fields"].(map[string]any)
	if next["title"] != "KASKO" || f["p_start"] != "2026-12-04" || f["p_end"] != "2027-12-04" || f["p_value"] != 39400.0 ||
		f["p_no"] != nil || f["p_st"] != nil {
		t.Fatalf("successor: %v %v", next["title"], f)
	}
	var targets []string
	for _, l := range e.must(200, "alice", "GET", items+"/3/links", nil).Body["links"].([]any) {
		m, _ := l.(map[string]any)
		it, _ := m["item"].(map[string]any)
		key, _ := it["key"].(string)
		targets = append(targets, key)
	}
	slices.Sort(targets)
	if !slices.Equal(targets, []string{"ACME-1", "LEAS-1"}) {
		t.Fatalf("successor links: %v", targets)
	}

	// The original is closed (ADR-0074); both see the chain, oldest first.
	if cat := e.must(200, "alice", "GET", items+"/1", nil).Body["status"].(map[string]any)["category"]; cat != "done" {
		t.Fatalf("original not closed: %v", cat)
	}
	for _, n := range []string{"1", "3"} {
		ps, _ := e.must(200, "alice", "GET", items+"/"+n+"/periods", nil).Body["periods"].([]any)
		if len(ps) != 2 {
			t.Fatalf("periods of %s: %v", n, ps)
		}
		first, _ := ps[0].(map[string]any)
		second, _ := ps[1].(map[string]any)
		if first["number"] != 1.0 || first["start"] != "2025-12-04" || first["open"] != false ||
			second["number"] != 3.0 || second["end"] != "2027-12-04" || second["open"] != true ||
			first["current"] != (n == "1") || second["current"] != (n == "3") {
			t.Fatalf("periods of %s: %v", n, ps)
		}
	}
	if ps, _ := e.must(200, "alice", "GET", items+"/2/periods", nil).Body["periods"].([]any); len(ps) != 0 {
		t.Fatalf("an item never renewed: %v", ps)
	}

	// Year tabs on the lease project (ADR-0075): LEAS-1's periods by year.
	acmeID := e.must(200, "alice", "GET", "/api/v1/workspaces/acme/projects/ACME", nil).Body["id"]
	leasRules := "/api/v1/workspaces/acme/projects/LEAS/rules"
	e.must(422, "alice", "PUT", leasRules, map[string]any{"periods": map[string]any{"project": acmeID, "group_field": "p_end", "columns": []string{"p_end"}}})
	e.must(422, "alice", "PUT", leasRules, map[string]any{"periods": map[string]any{"project": acmeID, "group_field": "p_st", "columns": []string{}}})
	e.must(200, "alice", "PUT", leasRules, map[string]any{"periods": map[string]any{"project": acmeID, "group_field": "p_st", "columns": []string{"p_end", "p_value"}}})
	// A column map (ADR-0077): row fields, choices of the group field, period fields.
	pend := ids["Gözləyir"]
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "lease_end", "name": "KASKO bitmə", "type": "date"})
	mapped := func(m map[string]any) map[string]any {
		return map[string]any{"periods": map[string]any{"project": acmeID, "group_field": "p_st", "columns": []string{}, "map": []any{m}}}
	}
	e.must(422, "alice", "PUT", leasRules, mapped(map[string]any{"field": "lease_end", "group": "nope", "from": "p_end"}))
	e.must(422, "alice", "PUT", leasRules, mapped(map[string]any{"field": "nope", "group": pend, "from": "p_end"}))
	e.must(422, "alice", "PUT", leasRules, mapped(map[string]any{"field": "lease_end", "group": pend, "from": "nope"}))
	e.must(200, "alice", "PUT", leasRules, mapped(map[string]any{"field": "lease_end", "group": pend, "from": "p_end"}))
	pt := e.must(200, "alice", "GET", "/api/v1/workspaces/acme/projects/LEAS/periods", nil).Body
	if cfg, _ := pt["config"].(map[string]any); len(cfg["map"].([]any)) != 1 {
		t.Fatalf("map not returned: %v", pt["config"])
	}
	cells, _ := pt["cells"].([]any)
	if pt["years"] != 2.0 || len(cells) != 2 {
		t.Fatalf("period table: %v", pt)
	}
	for i, want := range []float64{1, 3} {
		c, _ := cells[i].(map[string]any)
		if c["row"] != 1.0 || c["year"] != float64(i+1) || c["number"] != want || c["project_key"] != "ACME" {
			t.Fatalf("cell %d: %v", i, c)
		}
	}

	// Back to pending and Done again: still one successor.
	v = e.must(200, "alice", "GET", items+"/1", nil).Body["version"]
	e.must(200, "alice", "PATCH", items+"/1", map[string]any{"version": v, "fields": map[string]any{"p_st": ids["Gözləyir"]}})
	v = e.must(200, "alice", "GET", items+"/1", nil).Body["version"]
	e.must(200, "alice", "PATCH", items+"/1", map[string]any{"version": v, "fields": map[string]any{"p_st": ids["Görüldü"]}})
	renew(0, "toggled")
}
