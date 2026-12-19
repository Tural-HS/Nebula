package server

import (
	"context"
	"testing"
	"time"
)

// Period advance (ADR-0143): a week before a lease's KASKO ends, next year's
// KASKO starts by itself: dates moved on, the insurer kept, the renewal
// status pending, the rest empty. The current period stays open until its
// end; a closed lease starts nothing.
func TestPeriodAdvance(t *testing.T) {
	e := newP1Env(t)
	e.setup()
	ctx := context.Background()
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/projects", map[string]any{"key": "LEAS", "name": "Leases"})
	leas := "/api/v1/workspaces/acme/projects/LEAS/items"
	sel := func(key string, labels ...string) map[string]string {
		var choices []any
		for _, l := range labels {
			choices = append(choices, map[string]any{"label": l})
		}
		b := e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": key, "name": key, "type": "select", "options": map[string]any{"choices": choices}}).Body
		ids := map[string]string{}
		for _, c := range b["options"].(map[string]any)["choices"].([]any) {
			m := c.(map[string]any)
			ids[m["label"].(string)] = m["id"].(string)
		}
		return ids
	}
	kind := sel("kind", "KASKO", "MTPL")
	pIns := sel("p_ins", "Qala", "Ateshgah")
	kIns := sel("k_ins", "Qala", "Ateshgah")
	pSt := sel("p_status", "Gözləyir", "Tamamlandı")
	kSt := sel("k_status", "Gözləyir", "Tamamlandı")
	for _, k := range []string{"p_start", "p_end", "k_start", "k_end", "m_end"} {
		e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": k, "name": k, "type": "date"})
	}
	for _, k := range []string{"p_num", "k_num"} {
		e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": k, "name": k, "type": "text"})
	}
	for _, k := range []string{"kind", "p_ins", "p_status", "p_start", "p_end", "p_num", "k_ins", "k_status", "k_start", "k_end", "k_num", "m_end"} {
		e.must(200, "alice", "PUT", bindPath("task", k), map[string]any{})
	}
	acmeID := e.must(200, "alice", "GET", "/api/v1/workspaces/acme/projects/ACME", nil).Body["id"]
	rules := "/api/v1/workspaces/acme/projects/LEAS/rules"
	cfg := map[string]any{"project": acmeID, "group_field": "kind", "columns": []string{"p_ins", "p_end"}, "sync": true, "end": "p_end",
		"map": []any{
			map[string]any{"field": "k_start", "group": kind["KASKO"], "from": "p_start"},
			map[string]any{"field": "k_end", "group": kind["KASKO"], "from": "p_end"},
			map[string]any{"field": "k_ins", "group": kind["KASKO"], "from": "p_ins"},
			map[string]any{"field": "k_status", "group": kind["KASKO"], "from": "p_status"},
			map[string]any{"field": "k_num", "group": kind["KASKO"], "from": "p_num"},
			map[string]any{"field": "m_end", "group": kind["MTPL"], "from": "p_end"},
		},
		"advance": map[string]any{"days": 7, "start": "p_start", "keep": []string{"p_ins"}, "status": "p_status", "pending": pSt["Gözləyir"]}}
	bad := map[string]any{"days": 7, "status": "p_status", "pending": kSt["Gözləyir"]} // a choice of another field
	cfgBad := map[string]any{}
	for k, v := range cfg {
		cfgBad[k] = v
	}
	cfgBad["advance"] = bad
	e.must(422, "alice", "PUT", rules, map[string]any{"periods": cfgBad})
	e.must(200, "alice", "PUT", rules, map[string]any{"periods": cfg})

	day := func(d time.Time) string { return d.Format(time.DateOnly) }
	today := time.Now().UTC().Truncate(24 * time.Hour)
	end := today.AddDate(0, 0, 3)
	start := end.AddDate(-1, 0, 0)
	e.must(201, "alice", "POST", leas, map[string]any{"title": "Lease 1", "fields": map[string]any{
		"k_start": day(start), "k_end": day(end), "k_ins": kIns["Qala"], "k_status": kSt["Tamamlandı"], "k_num": "N-1",
		"m_end": day(today.AddDate(0, 0, 40))}})
	e.must(201, "alice", "POST", leas, map[string]any{"title": "Lease 2", "fields": map[string]any{"k_end": day(today.AddDate(0, 0, 2))}})
	e.drain()
	// Lease 2 is closed: it starts nothing.
	if _, err := e.pool.Exec(ctx, `UPDATE items SET status_id = (SELECT s.id FROM statuses s JOIN item_types t ON t.workflow_id = s.workflow_id
		WHERE t.id = items.item_type_id AND s.category = 'done' LIMIT 1) WHERE title = 'Lease 2' AND project_id = (SELECT id FROM projects WHERE key = 'LEAS')`); err != nil {
		t.Fatal(err)
	}

	n, err := e.st.AdvancePeriods(ctx)
	if err != nil || n != 1 {
		t.Fatalf("advance: %d %v, want 1 (KASKO of lease 1 only)", n, err)
	}
	if n, err := e.st.AdvancePeriods(ctx); err != nil || n != 0 {
		t.Fatalf("second run: %d %v", n, err)
	}
	periods := func() map[string]map[string]any { // p_end -> policy
		out := map[string]map[string]any{}
		for _, it := range e.must(200, "alice", "GET", items, nil).Body["items"].([]any) {
			p := it.(map[string]any)
			f := p["fields"].(map[string]any)
			if f["kind"] == kind["KASKO"] && p["title"] == "Lease 1" {
				out[f["p_end"].(string)] = p
			}
		}
		return out
	}
	next := day(end.AddDate(1, 0, 0))
	ps := periods()
	if len(ps) != 2 || ps[day(end)] == nil || ps[next] == nil {
		t.Fatalf("KASKO periods: %v", ps)
	}
	if c := ps[day(end)]["status"].(map[string]any)["category"]; c != "todo" {
		t.Fatalf("current period closed before its end: %v", c)
	}
	nf := ps[next]["fields"].(map[string]any)
	if nf["p_start"] != day(end) || nf["p_ins"] != pIns["Qala"] || nf["p_status"] != pSt["Gözləyir"] || nf["p_num"] != nil {
		t.Fatalf("next period: %v", nf)
	}
	row := e.must(200, "alice", "GET", leas+"/1", nil).Body["fields"].(map[string]any)
	if row["k_end"] != next || row["k_start"] != day(end) || row["k_status"] != kSt["Gözləyir"] || row["k_num"] != nil || row["k_ins"] != kIns["Qala"] {
		t.Fatalf("row: %v", row)
	}

	// A closed lease's periods are closed (ADR-0144).
	if c := e.count(`SELECT count(*) FROM items i JOIN statuses s ON s.id = i.status_id
		WHERE i.title = 'Lease 2' AND i.project_id = (SELECT id FROM projects WHERE key = 'ACME') AND s.category <> 'done'`); c != 0 {
		t.Fatalf("closed lease has %d open periods", c)
	}

	// The current period closes once its end has passed.
	if _, err := e.pool.Exec(ctx, `UPDATE items SET fields = fields || jsonb_build_object('p_end', $1::text) WHERE id = $2::uuid`,
		day(today.AddDate(0, 0, -1)), ps[day(end)]["id"]); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.AdvancePeriods(ctx); err != nil {
		t.Fatal(err)
	}
	if c := e.count(`SELECT count(*) FROM items i JOIN statuses s ON s.id = i.status_id WHERE i.id = $1::uuid AND s.category = 'done'`, ps[day(end)]["id"]); c != 1 {
		t.Fatalf("ended period still open")
	}
}
