package server

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/Tural-HS/Nebula/migrations"
)

// Cumulative lateness (ADR-0102): @link_late_total sums the days late of
// every period of the linked payment card, so paying never lowers it, while
// @link_overdue still shows only what is overdue now. Synthetic data.
func TestFormulaLinkLateTotal(t *testing.T) {
	e := newEnv(t)
	e.formulaSetup()
	ctx := context.Background()
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "nv", "name": "Contract", "type": "text"})
	e.must(200, "alice", "PUT", bindPath("task", "nv"), map[string]any{})
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/projects", map[string]any{"key": "PAY", "name": "Payments"})
	// No grace: this test pins the day-by-day rule; ADR-0120's grace has its own test.
	e.must(200, "alice", "PUT", "/api/v1/workspaces/acme/projects/PAY/rules", map[string]any{"grace_days": 0})
	const pay = "/api/v1/workspaces/acme/projects/PAY/items"

	var today time.Time
	if err := e.pool.QueryRow(ctx, `SELECT (now() AT TIME ZONE timezone)::date FROM workspaces WHERE slug = 'acme'`).Scan(&today); err != nil {
		t.Fatal(err)
	}
	day := func(offset int) string { return today.AddDate(0, 0, offset).Format(time.DateOnly) }

	link := map[string]any{"project": "PAY", "match": "nv"}
	for key, expr := range map[string]string{"late_now": "@link_overdue", "risk": "@link_late_total"} {
		e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": key, "name": key, "type": "formula",
			"options": map[string]any{"formula": map[string]any{"expression": expr, "scale": 0, "link": link, "bands": []any{3, 15}}}})
		e.must(200, "alice", "PUT", bindPath("task", key), map[string]any{})
	}
	// A formula may combine both built-ins.
	pv := e.must(200, "alice", "POST", fieldsPath+"/formula-preview", map[string]any{"expression": "@link_late_total - @link_overdue", "link": link})
	if pv.Body["valid"] != true {
		t.Fatalf("both built-ins: %s", pv.Raw)
	}
	if r := e.call("alice", "POST", fieldsPath+"/formula-preview", map[string]any{"expression": "@link_late_total"}); r.Body["valid"] != false {
		t.Fatalf("@link_late_total without a link: %s", r.Raw)
	}

	e.must(201, "carol", "POST", items, map[string]any{"title": "Contract 1", "fields": map[string]any{"nv": "C-1"}})
	check := func(step string, lateNow, risk any) {
		t.Helper()
		e.recompute()
		f := itemFields(t, e.must(200, "carol", "GET", items+"/1", nil))
		if f["late_now"] != lateNow || f["risk"] != risk {
			t.Fatalf("%s: late_now %v risk %v, want %v %v", step, f["late_now"], f["risk"], lateNow, risk)
		}
	}
	check("no payment card", nil, nil)

	card := e.must(201, "carol", "POST", pay, map[string]any{"title": "Payment C-1", "due_date": day(-10), "fields": map[string]any{"nv": "C-1"}}).Body
	statusID := card["status"].(map[string]any)["id"].(string)
	var wfID, doneID, todoID string
	if err := e.pool.QueryRow(ctx, `SELECT s.workflow_id::text,
			(SELECT id::text FROM statuses WHERE workflow_id = s.workflow_id AND category = 'done' LIMIT 1),
			(SELECT id::text FROM statuses WHERE workflow_id = s.workflow_id AND category = 'todo' LIMIT 1)
		FROM statuses s WHERE s.id = $1`, statusID).Scan(&wfID, &doneID, &todoID); err != nil {
		t.Fatal(err)
	}
	var canceledID string
	if err := e.pool.QueryRow(ctx, `SELECT id::text FROM statuses WHERE workflow_id = $1 AND category = 'canceled' LIMIT 1`, wfID).Scan(&canceledID); err != nil {
		canceledID = e.must(201, "alice", "POST", "/api/v1/workspaces/acme/workflows/"+wfID+"/statuses",
			map[string]any{"name": "Canceled", "category": "canceled"}).Body["id"].(string)
	}
	patch := func(path string, body map[string]any) {
		t.Helper()
		body["version"] = e.must(200, "carol", "GET", path, nil).Body["version"]
		e.must(200, "carol", "PATCH", path, body)
	}

	check("10 days late", float64(10), float64(10))
	// Paid 10 days late: overdue now drops to 0, the total keeps the 10.
	patch(pay+"/1", map[string]any{"status_id": doneID})
	check("paid late", float64(0), float64(10))
	// Reopened and paid again: the same period is not counted twice.
	patch(pay+"/1", map[string]any{"status_id": todoID})
	check("reopened", float64(10), float64(10))
	patch(pay+"/1", map[string]any{"status_id": doneID})
	check("paid again", float64(0), float64(10))
	// Open again with the next due date (not yet due).
	patch(pay+"/1", map[string]any{"status_id": todoID, "due_date": day(20)})
	check("next period", float64(0), float64(10))
	// That period is 4 days late now: the totals add up.
	patch(pay+"/1", map[string]any{"due_date": day(-4)})
	check("second period late", float64(4), float64(14))
	// A due date edited by hand corrects the same period: nothing is frozen.
	patch(pay+"/1", map[string]any{"due_date": day(-1)})
	check("corrected by hand", float64(1), float64(11))
	// The monthly cycle gives a late open card its next due date: the late
	// days of the period it ends are frozen (the cycle code marks its writes;
	// its own path is covered by TestCycleDueDatesDailyStep).
	cycleWrite := func(due string) {
		t.Helper()
		tx, err := e.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `SELECT set_config('nebula.cycle_write', 'on', true)`); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE items SET due_date = $1::date, version = version + 1
			WHERE id = (SELECT i.id FROM items i JOIN projects p ON p.id = i.project_id WHERE p.key = 'PAY' AND i.number = 1)`, due); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	cycleWrite(day(25))
	check("rolled by the cycle", float64(0), float64(11))
	cycleWrite(day(-3))
	check("next month late", float64(3), float64(14))
	// Canceled: that period's open days are not recorded.
	patch(pay+"/1", map[string]any{"status_id": canceledID})
	check("canceled", float64(0), float64(11))

	// A second card of the same contract adds its own periods; paid on time
	// adds nothing.
	e.must(201, "carol", "POST", pay, map[string]any{"title": "Payment C-1 (b)", "due_date": day(-2), "fields": map[string]any{"nv": "C-1"}})
	check("two cards", float64(2), float64(13))
	e.must(201, "carol", "POST", pay, map[string]any{"title": "Payment C-1 (c)", "due_date": day(3), "fields": map[string]any{"nv": "C-1"}})
	patch(pay+"/3", map[string]any{"status_id": doneID})
	check("paid on time", float64(2), float64(13))
	// A deleted card no longer counts.
	e.must(204, "carol", "DELETE", pay+"/2", nil)
	check("deleted card", float64(0), float64(11))

	// The migration's backfill replays the same rule over the events: it
	// rebuilds what the trigger recorded through the API (the direct cycle
	// writes above left no event, so their row is set aside).
	type row struct {
		item, due string
		days      int
	}
	rows := func() []row {
		t.Helper()
		r, err := e.pool.Query(ctx, `SELECT item_id::text, due_date::text, days_late FROM item_late_periods ORDER BY 1, 2`)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		var out []row
		for r.Next() {
			var x row
			if err := r.Scan(&x.item, &x.due, &x.days); err != nil {
				t.Fatal(err)
			}
			out = append(out, x)
		}
		return out
	}
	if n := e.count(`SELECT count(*) FROM item_late_periods WHERE due_date = $1::date AND days_late = 1`, day(-1)); n != 1 {
		t.Fatalf("the cycle did not freeze the corrected period: %d", n)
	}
	if _, err := e.pool.Exec(ctx, `DELETE FROM item_late_periods WHERE due_date = $1::date`, day(-1)); err != nil {
		t.Fatal(err)
	}
	recorded := rows()
	if len(recorded) != 1 {
		t.Fatalf("recorded periods: %v", recorded)
	}
	src, err := fs.ReadFile(migrations.FS, "00070_item_late_periods.sql")
	if err != nil {
		t.Fatal(err)
	}
	up := string(src)
	start := strings.Index(up, "INSERT INTO item_late_periods (workspace_id, item_id, due_date, days_late)\nSELECT")
	end := strings.Index(up, "-- +goose Down")
	if start < 0 || end < start {
		t.Fatal("backfill statement not found in the migration")
	}
	if _, err := e.pool.Exec(ctx, `DELETE FROM item_late_periods`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, up[start:end]); err != nil {
		t.Fatalf("backfill: %v", err)
	}
	backfilled := rows()
	if len(backfilled) != len(recorded) {
		t.Fatalf("backfill %v, trigger %v", backfilled, recorded)
	}
	for i := range recorded {
		if backfilled[i] != recorded[i] {
			t.Fatalf("backfill %v, trigger %v", backfilled, recorded)
		}
	}
}
