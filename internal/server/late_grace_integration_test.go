package server

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/Tural-HS/Nebula/migrations"
)

// Late grace (ADR-0120): within the payment project's grace (default 3
// days) an unpaid card is not late for risk; past it, the days count from the
// due date. The "paid" tick (the project's cycle paid field) ends a period
// like done does. item.late feeds a risk project with create_linked, and
// delete_linked removes the entry once the payment is ticked. Synthetic data.
func TestLateGrace(t *testing.T) {
	e := newP1Env(t)
	e.setup()
	ctx := context.Background()
	const ws = "/api/v1/workspaces/acme"
	for _, f := range []map[string]any{
		{"key": "nv", "name": "Contract", "type": "text"},
		{"key": "paid", "name": "Paid", "type": "boolean"},
		{"key": "note", "name": "Note", "type": "text"},
	} {
		e.must(201, "alice", "POST", fieldsPath, f)
		e.must(200, "alice", "PUT", bindPath("task", f["key"].(string)), map[string]any{})
	}
	e.must(201, "alice", "POST", ws+"/projects", map[string]any{"key": "PAY", "name": "Payments"})
	e.must(201, "alice", "POST", ws+"/projects", map[string]any{"key": "RSK", "name": "Risk"})
	const pay = ws + "/projects/PAY/items"
	const rsk = ws + "/projects/RSK/items"
	// The payment project's cycle names its paid field (ADR-0055).
	if _, err := e.pool.Exec(ctx, `INSERT INTO period_cycles (project_id, workspace_id, due_day_field, paid_field)
		SELECT p.id, p.workspace_id, 'due', 'paid' FROM projects p WHERE p.key = 'PAY'`); err != nil {
		t.Fatal(err)
	}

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
	e.must(201, "carol", "POST", items, map[string]any{"title": "Lease 1", "fields": map[string]any{"nv": "C-1"}})
	check := func(step string, lateNow, risk any) {
		t.Helper()
		e.recompute()
		f := itemFields(t, e.must(200, "carol", "GET", items+"/1", nil))
		if f["late_now"] != lateNow || f["risk"] != risk {
			t.Fatalf("%s: late_now %v risk %v, want %v %v", step, f["late_now"], f["risk"], lateNow, risk)
		}
	}
	patch := func(path string, body map[string]any) {
		t.Helper()
		body["version"] = e.must(200, "carol", "GET", path, nil).Body["version"]
		e.must(200, "carol", "PATCH", path, body)
	}
	card := e.must(201, "carol", "POST", pay, map[string]any{"title": "Payment C-1", "due_date": day(-3), "fields": map[string]any{"nv": "C-1"}}).Body
	var doneID string
	if err := e.pool.QueryRow(ctx, `SELECT id::text FROM statuses WHERE workflow_id =
		(SELECT workflow_id FROM statuses WHERE id = $1::uuid) AND category = 'done' LIMIT 1`,
		card["status"].(map[string]any)["id"]).Scan(&doneID); err != nil {
		t.Fatal(err)
	}

	{ // risk
		check("3 days late, within the grace", float64(0), float64(0))
		patch(pay+"/1", map[string]any{"due_date": day(-4)})
		check("4 days late: counts from the due date", float64(4), float64(4))
		// Paid 4 days late: the tick ends the period, done later adds nothing.
		patch(pay+"/1", map[string]any{"fields": map[string]any{"paid": true}})
		check("paid late", float64(0), float64(4))
		patch(pay+"/1", map[string]any{"status_id": doneID})
		check("done after the tick", float64(0), float64(4))
		if n := e.count(`SELECT count(*) FROM item_late_periods`); n != 1 {
			t.Fatalf("periods: %d", n)
		}

		// Paid within the grace: no risk, though the card is done only later.
		e.must(201, "carol", "POST", pay, map[string]any{"title": "Payment C-1 (b)", "due_date": day(-2), "fields": map[string]any{"nv": "C-1"}})
		patch(pay+"/2", map[string]any{"fields": map[string]any{"paid": true}})
		check("paid within the grace", float64(0), float64(4))
		// A tick undone: the card is late again (still within the grace).
		patch(pay+"/2", map[string]any{"fields": map[string]any{"paid": nil}})
		check("tick undone", float64(0), float64(4))

		// Recorded periods within the grace never count; past it, all days do.
		if _, err := e.pool.Exec(ctx, `INSERT INTO item_late_periods (workspace_id, item_id, due_date, days_late)
			SELECT workspace_id, id, d::date, n FROM items, (VALUES ($1, 3), ($2, 5)) v(d, n)
			WHERE id = $3::uuid`, day(-60), day(-90), card["id"]); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(ctx, `INSERT INTO formula_recompute (workspace_id) SELECT id FROM workspaces WHERE slug = 'acme'
			ON CONFLICT (workspace_id) DO UPDATE SET pending = true, after_id = NULL, finished_at = NULL`); err != nil {
			t.Fatal(err)
		}
		check("history past the grace", float64(0), float64(9))

		// The grace is a project setting; 0 counts every day, and a change
		// recomputes at once.
		e.must(200, "alice", "PUT", ws+"/projects/PAY/rules", map[string]any{"grace_days": 0})
		check("no grace", float64(2), float64(14))
		if r := e.must(200, "carol", "GET", ws+"/projects/PAY/rules", nil); r.Body["grace_days"] != float64(0) {
			t.Fatalf("rules: %s", r.Raw)
		}
		for _, bad := range []any{-1, 61} {
			if r := e.call("alice", "PUT", ws+"/projects/PAY/rules", map[string]any{"grace_days": bad}); r.Status != 422 || errField(r) != "grace_days" {
				t.Fatalf("grace %v: %d %s", bad, r.Status, r.Raw)
			}
		}
		e.must(200, "alice", "PUT", ws+"/projects/PAY/rules", map[string]any{"grace_days": nil})
		check("default again", float64(0), float64(9))
	}

	{ // backfill replays the paid tick like the trigger
		if _, err := e.pool.Exec(ctx, `DELETE FROM item_late_periods WHERE due_date IN ($1::date, $2::date)`, day(-60), day(-90)); err != nil {
			t.Fatal(err)
		}
		before := latePeriods(t, e.env)
		src, err := fs.ReadFile(migrations.FS, "00077_late_grace.sql")
		if err != nil {
			t.Fatal(err)
		}
		up := string(src)
		start := strings.Index(up, "DELETE FROM item_late_periods l USING")
		end := strings.Index(up, "-- +goose Down")
		if start < 0 || end < start {
			t.Fatal("rebuild statements not found in the migration")
		}
		if _, err := e.pool.Exec(ctx, `DELETE FROM item_late_periods`); err != nil {
			t.Fatal(err)
		}
		for _, stmt := range strings.Split(up[start:end], ";\n") {
			if strings.TrimSpace(stmt) == "" {
				continue
			}
			if _, err := e.pool.Exec(ctx, stmt); err != nil {
				t.Fatalf("rebuild: %v", err)
			}
		}
		if after := latePeriods(t, e.env); strings.Join(after, ",") != strings.Join(before, ",") {
			t.Fatalf("rebuild %v, trigger %v", after, before)
		}
	}

	{ // late customers go to the risk project and leave it when paid
		const autos = ws + "/automations"
		// Nothing is scanned without an item.late rule.
		if n, err := e.st.EmitLate(ctx, 100); err != nil || n != 0 {
			t.Fatalf("emit without a rule: %d %v", n, err)
		}
		for name, c := range map[string]struct {
			trigger string
			action  map[string]any
			field   string
		}{
			"delete on created": {"item.created", map[string]any{"type": "delete_linked", "project": "RSK"}, "actions[0].type"},
			"delete with key":   {"item.updated", map[string]any{"type": "delete_linked", "project": "RSK", "key": "nv"}, "actions[0]"},
			"delete unknown":    {"item.updated", map[string]any{"type": "delete_linked", "project": "NOPE"}, "actions[0].project"},
			"value without key": {"item.late", map[string]any{"type": "create_linked", "project": "RSK", "value": "x"}, "actions[0].value"},
		} {
			r := e.call("alice", "POST", autos, map[string]any{"name": "v", "trigger": c.trigger, "actions": []any{c.action}})
			if r.Status != 422 || errField(r) != c.field {
				t.Errorf("%s: %d %s", name, r.Status, r.Raw)
			}
		}
		e.must(201, "alice", "POST", autos, map[string]any{
			"name": "Late → risk", "trigger": "item.late",
			"conditions": []any{map[string]any{"field": "project", "op": "eq", "value": "PAY"}},
			"actions":    []any{map[string]any{"type": "create_linked", "project": "RSK", "fields": []any{"nv", "paid"}}},
		})
		e.must(201, "alice", "POST", autos, map[string]any{
			"name": "Paid → out of risk", "trigger": "item.updated",
			"conditions": []any{
				map[string]any{"field": "project", "op": "eq", "value": "PAY"},
				map[string]any{"field": "changed", "op": "includes", "value": "fields.paid"},
				map[string]any{"field": "fields.paid", "op": "eq", "value": true},
			},
			"actions": []any{map[string]any{"type": "delete_linked", "project": "RSK"}},
		})
		rskItems := func() []map[string]any {
			var out []map[string]any
			for _, it := range e.must(200, "alice", "GET", rsk, nil).Body["items"].([]any) {
				out = append(out, it.(map[string]any))
			}
			return out
		}
		emit := func(want int) {
			t.Helper()
			n, err := e.st.EmitLate(ctx, 100)
			if err != nil || n != want {
				t.Fatalf("emit: %d %v, want %d", n, err, want)
			}
			e.drain()
		}

		// PAY-2 is 2 days late (within the grace); a third card is 5 days late.
		e.must(201, "carol", "POST", pay, map[string]any{"title": "Payment C-2", "due_date": day(-5), "fields": map[string]any{"nv": "C-2"}})
		emit(1)
		got := rskItems()
		if len(got) != 1 || got[0]["title"] != "Payment C-2" || got[0]["fields"].(map[string]any)["nv"] != "C-2" {
			t.Fatalf("risk items: %v", got)
		}
		if n := e.count(`SELECT count(*) FROM item_links l JOIN items s ON s.id = l.source_id JOIN items d ON d.id = l.target_id
			JOIN projects ps ON ps.id = s.project_id JOIN projects pd ON pd.id = d.project_id
			WHERE ps.key = 'RSK' AND pd.key = 'PAY' AND d.number = 3 AND l.type = 'relates'`); n != 1 {
			t.Fatalf("links: %d", n)
		}
		if n := e.count(`SELECT count(*) FROM events WHERE action = 'item.late'`); n != 1 {
			t.Fatalf("item.late events: %d", n)
		}
		// Once per due date: no duplicate on the next scan.
		emit(0)
		if n := len(rskItems()); n != 1 {
			t.Fatalf("risk items after rescan: %d", n)
		}
		// The note people write in the risk project stays until payment.
		patch(rsk+"/1", map[string]any{"fields": map[string]any{"note": "called, promised Friday"}})

		// Paid: the entry is deleted (audited), the payment card stays.
		patch(pay+"/3", map[string]any{"fields": map[string]any{"paid": true}})
		e.drain()
		if n := len(rskItems()); n != 0 {
			t.Fatalf("risk items after payment: %d", n)
		}
		if n := e.count(`SELECT count(*) FROM events e JOIN items i ON i.id = e.entity_id JOIN projects p ON p.id = i.project_id
			WHERE p.key = 'RSK' AND e.action = 'item.deleted' AND e.source = 'automation'`); n != 1 {
			t.Fatalf("audited deletes: %d", n)
		}
		e.must(200, "carol", "GET", pay+"/3", nil)

		// The tick undone while still late: late again, a fresh entry.
		patch(pay+"/3", map[string]any{"fields": map[string]any{"paid": nil}})
		emit(1)
		if got := rskItems(); len(got) != 1 || got[0]["fields"].(map[string]any)["note"] != nil {
			t.Fatalf("risk items when late again: %v", got)
		}
	}
}

// latePeriods lists item_late_periods as "item/due/days", sorted.
func latePeriods(t *testing.T, e *env) []string {
	t.Helper()
	r, err := e.pool.Query(context.Background(), `SELECT item_id::text || '/' || due_date::text || '/' || days_late FROM item_late_periods ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var out []string
	for r.Next() {
		var s string
		if err := r.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}
