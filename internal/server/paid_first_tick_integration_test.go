package server

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/Tural-HS/Nebula/migrations"
)

// The first "paid" tick of a period is its payment day (ADR-0125): a tick
// undone and set again days later does not make an on-time payment late.
// Synthetic data.
func TestPaidFirstTick(t *testing.T) {
	e := newP1Env(t)
	e.setup()
	ctx := context.Background()
	const ws = "/api/v1/workspaces/acme"
	for _, f := range []map[string]any{
		{"key": "nv", "name": "Contract", "type": "text"},
		{"key": "paid", "name": "Paid", "type": "boolean"},
	} {
		e.must(201, "alice", "POST", fieldsPath, f)
		e.must(200, "alice", "PUT", bindPath("task", f["key"].(string)), map[string]any{})
	}
	e.must(201, "alice", "POST", ws+"/projects", map[string]any{"key": "PAY", "name": "Payments"})
	const pay = ws + "/projects/PAY/items"
	if _, err := e.pool.Exec(ctx, `INSERT INTO period_cycles (project_id, workspace_id, due_day_field, paid_field)
		SELECT p.id, p.workspace_id, 'due', 'paid' FROM projects p WHERE p.key = 'PAY'`); err != nil {
		t.Fatal(err)
	}
	today := e.wsToday("acme")
	day := func(offset int) string { return today.AddDate(0, 0, offset).Format(time.DateOnly) }
	link := map[string]any{"project": "PAY", "match": "nv"}
	for key, expr := range map[string]string{"late_now": "@link_overdue", "risk": "@link_late_total"} {
		e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": key, "name": key, "type": "formula",
			"options": map[string]any{"formula": map[string]any{"expression": expr, "scale": 0, "link": link, "bands": []any{3, 15}}}})
		e.must(200, "alice", "PUT", bindPath("task", key), map[string]any{})
	}
	check := func(n, step string, lateNow, risk any) {
		t.Helper()
		e.recompute()
		f := itemFields(t, e.must(200, "carol", "GET", items+"/"+n, nil))
		if f["late_now"] != lateNow || f["risk"] != risk {
			t.Fatalf("%s: late_now %v risk %v, want %v %v", step, f["late_now"], f["risk"], lateNow, risk)
		}
	}
	patch := func(path string, body map[string]any) {
		t.Helper()
		body["version"] = e.must(200, "carol", "GET", path, nil).Body["version"]
		e.must(200, "carol", "PATCH", path, body)
	}
	// shift moves a card's period back by n days, as if its first tick had
	// happened n days ago (the trigger only knows today). The events stay
	// (append-only); the backfill is checked on synthetic events below.
	shift := func(id string, n int) {
		t.Helper()
		tx, err := e.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `SELECT set_config('nebula.computed_only', 'on', true)`); err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{
			`UPDATE items SET due_date = due_date - $2::int WHERE id = $1::uuid`,
			`UPDATE item_paid_marks SET due_date = due_date - $2::int, paid_on = paid_on - $2::int WHERE item_id = $1::uuid`,
			`UPDATE item_late_periods SET due_date = due_date - $2::int WHERE item_id = $1::uuid`,
		} {
			if _, err := tx.Exec(ctx, q, id, n); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}

	// C-1: due yesterday, ticked today (1 day late, within the grace); five
	// days later the tick is switched off and on again.
	e.must(201, "carol", "POST", items, map[string]any{"title": "Lease 1", "fields": map[string]any{"nv": "C-1"}}) // ACME-1
	c1 := e.must(201, "carol", "POST", pay, map[string]any{"title": "Payment C-1", "due_date": day(-1), "fields": map[string]any{"nv": "C-1"}}).Body
	patch(pay+"/1", map[string]any{"fields": map[string]any{"paid": true}})
	shift(c1["id"].(string), 5) // due 6 days ago, first tick 5 days ago
	check("1", "paid 1 day late", float64(0), float64(0))
	patch(pay+"/1", map[string]any{"fields": map[string]any{"paid": false}})
	check("1", "tick undone: unpaid and late now", float64(6), float64(6))
	patch(pay+"/1", map[string]any{"fields": map[string]any{"paid": true}})
	check("1", "ticked again: the first tick counts", float64(0), float64(0))

	// C-2: ticked before its due date, switched off and on after it.
	e.must(201, "carol", "POST", items, map[string]any{"title": "Lease 2", "fields": map[string]any{"nv": "C-2"}}) // ACME-2
	c2 := e.must(201, "carol", "POST", pay, map[string]any{"title": "Payment C-2", "due_date": day(1), "fields": map[string]any{"nv": "C-2"}}).Body
	patch(pay+"/2", map[string]any{"fields": map[string]any{"paid": true}})
	shift(c2["id"].(string), 7) // due 6 days ago, ticked 7 days ago
	patch(pay+"/2", map[string]any{"fields": map[string]any{"paid": nil}})
	patch(pay+"/2", map[string]any{"fields": map[string]any{"paid": true}})
	check("2", "paid early, re-ticked late", float64(0), float64(0))

	// C-3: really paid late (first tick 6 days after the due date) still counts.
	e.must(201, "carol", "POST", items, map[string]any{"title": "Lease 3", "fields": map[string]any{"nv": "C-3"}}) // ACME-3
	e.must(201, "carol", "POST", pay, map[string]any{"title": "Payment C-3", "due_date": day(-6), "fields": map[string]any{"nv": "C-3"}})
	patch(pay+"/3", map[string]any{"fields": map[string]any{"paid": true}})
	check("3", "paid 6 days late", float64(0), float64(6))

	// The backfill replays the events: C-4 was ticked 5 days ago (1 day
	// late), switched off and on today; C-3's real events say 6 days.
	e.must(201, "carol", "POST", pay, map[string]any{"title": "Payment C-4", "due_date": day(-6), "fields": map[string]any{"nv": "C-4"}})
	var c4 string
	if err := e.pool.QueryRow(ctx, `SELECT i.id::text FROM items i JOIN projects p ON p.id = i.project_id WHERE p.key = 'PAY' AND i.number = 4`).Scan(&c4); err != nil {
		t.Fatal(err)
	}
	for _, ev := range []struct {
		ago      int
		from, to any
	}{{5, nil, true}, {0, true, false}, {0, false, true}} {
		snap := map[string]any{"due_date": day(-6), "status_category": "todo", "fields.paid": ev.to}
		chg := map[string]any{"fields.paid": map[string]any{"from": ev.from, "to": ev.to}}
		if _, err := e.pool.Exec(ctx, `INSERT INTO events (workspace_id, entity_type, entity_id, action, payload, occurred_at)
			SELECT workspace_id, 'item', id, 'item.updated', jsonb_build_object('changes', $2::jsonb, 'snapshot', $3::jsonb),
				now() - make_interval(days => $4::int) FROM items WHERE id = $1::uuid`, c4, chg, snap, ev.ago); err != nil {
			t.Fatal(err)
		}
	}
	src, err := fs.ReadFile(migrations.FS, "00080_paid_first_tick.sql")
	if err != nil {
		t.Fatal(err)
	}
	up := string(src)
	start := strings.Index(up, "-- Marks from history")
	end := strings.Index(up, "-- +goose Down")
	if start < 0 || end < start {
		t.Fatal("backfill statements not found in the migration")
	}
	if _, err := e.pool.Exec(ctx, `DELETE FROM item_paid_marks; DELETE FROM item_late_periods`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, up[start:end]); err != nil {
		t.Fatal(err)
	}
	period := func(item string) (days int, ok bool) {
		t.Helper()
		err := e.pool.QueryRow(ctx, `SELECT days_late FROM item_late_periods l JOIN items i ON i.id = l.item_id
			JOIN projects p ON p.id = i.project_id WHERE p.key = 'PAY' AND i.number = `+item).Scan(&days)
		return days, err == nil
	}
	if d, ok := period("4"); !ok || d != 1 {
		t.Fatalf("C-4 rebuilt: %d %v, want 1 (first tick)", d, ok)
	}
	if d, ok := period("3"); !ok || d != 6 {
		t.Fatalf("C-3 rebuilt: %d %v, want 6", d, ok)
	}
	if n := e.count(`SELECT count(*) FROM item_paid_marks m JOIN items i ON i.id = m.item_id WHERE i.id = '` + c4 + `'::uuid AND m.paid_on = '` + day(-5) + `'`); n != 1 {
		t.Fatalf("C-4 mark: %d", n)
	}
}
