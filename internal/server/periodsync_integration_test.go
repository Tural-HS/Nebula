package server

import (
	"context"
	"net/url"
	"strconv"
	"testing"

	"github.com/google/uuid"
)

// Period sync (ADR-0080): a lease row (LEAS) is the source of its policy
// items (ACME): created, updated, renewed one-way from the row.
func TestPeriodSync(t *testing.T) {
	e := newP1Env(t)
	e.setup()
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
	mIns := sel("m_ins", "Ateshgah", "Qala")
	for _, f := range []map[string]any{{"key": "p_end", "name": "End", "type": "date"}, {"key": "k_end", "name": "KASKO end", "type": "date"}} {
		e.must(201, "alice", "POST", fieldsPath, f)
	}
	for _, k := range []string{"kind", "p_ins", "p_end", "k_ins", "m_ins", "k_end"} {
		e.must(200, "alice", "PUT", bindPath("task", k), map[string]any{})
	}
	acmeID := e.must(200, "alice", "GET", "/api/v1/workspaces/acme/projects/ACME", nil).Body["id"]
	rules := "/api/v1/workspaces/acme/projects/LEAS/rules"
	cfg := map[string]any{"project": acmeID, "group_field": "kind", "columns": []string{"p_ins", "p_end"}, "sync": true, "end": "p_end",
		"map": []any{
			map[string]any{"field": "k_end", "group": kind["KASKO"], "from": "p_end"},
			map[string]any{"field": "k_ins", "group": kind["KASKO"], "from": "p_ins"},
			map[string]any{"field": "m_ins", "group": kind["MTPL"], "from": "p_ins"},
		}}
	bad := map[string]any{}
	for k, v := range cfg {
		bad[k] = v
	}
	bad["end"] = "k_end" // not a mapped period field
	e.must(422, "alice", "PUT", rules, map[string]any{"periods": bad})
	e.must(200, "alice", "PUT", rules, map[string]any{"periods": cfg})

	policies := func() []map[string]any {
		var out []map[string]any
		for _, it := range e.must(200, "alice", "GET", items, nil).Body["items"].([]any) {
			out = append(out, it.(map[string]any))
		}
		return out
	}
	ofKind := func(k string) []map[string]any {
		var out []map[string]any
		for _, p := range policies() {
			if p["fields"].(map[string]any)["kind"] == kind[k] {
				out = append(out, p)
			}
		}
		return out
	}

	lease := e.must(201, "alice", "POST", leas, map[string]any{"title": "Lease 1", "fields": map[string]any{"k_end": "2026-12-31", "k_ins": kIns["Qala"]}}).Body
	e.drain()
	t.Run("a new row creates only the periods it has values for", func(t *testing.T) {
		k := ofKind("KASKO")
		if len(k) != 1 || len(ofKind("MTPL")) != 0 {
			t.Fatalf("policies: %v", policies())
		}
		f := k[0]["fields"].(map[string]any)
		if f["p_end"] != "2026-12-31" || f["p_ins"] != pIns["Qala"] || k[0]["title"] != "Lease 1" {
			t.Fatalf("KASKO policy: %v %v", k[0]["title"], f)
		}
		if n := e.count(`SELECT count(*) FROM item_links WHERE target_id = $1::uuid AND type = 'relates'`, lease["id"]); n != 1 {
			t.Fatalf("links: %d", n)
		}
	})

	t.Run("a row edit updates the current period, a select moves by label", func(t *testing.T) {
		e.must(200, "alice", "PATCH", leas+"/1", map[string]any{"version": 1, "fields": map[string]any{"k_ins": kIns["Ateshgah"], "m_ins": mIns["Qala"]}})
		e.drain()
		k := ofKind("KASKO")
		if len(k) != 1 || k[0]["fields"].(map[string]any)["p_ins"] != pIns["Ateshgah"] {
			t.Fatalf("KASKO after edit: %v", k)
		}
		m := ofKind("MTPL")
		if len(m) != 1 || m[0]["fields"].(map[string]any)["p_ins"] != pIns["Qala"] {
			t.Fatalf("MTPL: %v", m)
		}
	})

	t.Run("a later end date starts the next period", func(t *testing.T) {
		e.must(200, "alice", "PATCH", leas+"/1", map[string]any{"version": 2, "fields": map[string]any{"k_end": "2027-12-31"}})
		e.drain()
		k := ofKind("KASKO")
		if len(k) != 2 {
			t.Fatalf("KASKO periods: %v", k)
		}
		var open, closed int
		for _, p := range k {
			cat := p["status"].(map[string]any)["category"]
			end := p["fields"].(map[string]any)["p_end"]
			switch {
			case cat == "done" && end == "2026-12-31":
				closed++
			case cat == "todo" && end == "2027-12-31":
				open++
			}
		}
		if open != 1 || closed != 1 {
			t.Fatalf("periods: %v", k)
		}
		pt := e.must(200, "alice", "GET", "/api/v1/workspaces/acme/projects/LEAS/periods", nil).Body
		if pt["years"] != 2.0 {
			t.Fatalf("years: %v", pt["years"])
		}
	})

	t.Run("a resync changes nothing", func(t *testing.T) {
		var ws uuid.UUID
		if err := e.pool.QueryRow(context.Background(), `SELECT workspace_id FROM items WHERE id = $1::uuid`, lease["id"]).Scan(&ws); err != nil {
			t.Fatal(err)
		}
		n, err := e.st.SyncPeriods(context.Background(), ws, uuid.MustParse(lease["id"].(string)))
		if err != nil || n != 0 {
			t.Fatalf("resync: %d %v", n, err)
		}
	})

	t.Run("period edits never flow back", func(t *testing.T) {
		k := ofKind("KASKO")
		for _, p := range k {
			if p["status"].(map[string]any)["category"] == "todo" {
				e.must(200, "alice", "PATCH", items+"/"+strconv.Itoa(int(p["number"].(float64))), map[string]any{"version": p["version"], "fields": map[string]any{"p_ins": pIns["Qala"]}})
			}
		}
		e.drain()
		if f := e.must(200, "alice", "GET", leas+"/1", nil).Body["fields"].(map[string]any); f["k_ins"] != kIns["Ateshgah"] {
			t.Fatalf("row changed: %v", f)
		}
	})

	// The row holds 2027 (year 2, Ateshgah); year 1 ended in 2026.
	t.Run("a filter on a year column looks at every year (ADR-0083)", func(t *testing.T) {
		find := func(user string, want int, kv ...string) {
			t.Helper()
			q := url.Values{}
			for i := 0; i < len(kv); i += 2 {
				q.Set("field."+kv[i], kv[i+1])
			}
			r := e.must(200, user, "GET", leas+"?"+q.Encode(), nil).Body["items"].([]any)
			c := e.must(200, user, "GET", leas+"/counts?"+q.Encode(), nil).Body["total"]
			if len(r) != want || c != float64(want) {
				t.Fatalf("%s %v: %d items, count %v, want %d", user, kv, len(r), c, want)
			}
		}
		find("alice", 1, "k_end", "2027-01-01..2027-12-31") // the row's own year
		find("alice", 1, "k_end", "2026-01-01..2026-12-31") // the year before
		find("alice", 0, "k_end", "2025-01-01..2025-12-31")
		// Year 2's policy was edited to Qala on its own; the choice goes by label.
		find("alice", 1, "k_ins", kIns["Qala"])
		find("alice", 1, "k_ins", "in:"+kIns["Qala"]+","+kIns["Ateshgah"])
		// Two filters of one group must match in the same year.
		find("alice", 1, "k_ins", kIns["Ateshgah"], "k_end", "2026-01-01..2026-12-31")
		find("alice", 0, "k_ins", kIns["Qala"], "k_end", "2026-01-01..2026-12-31")
		// Another group's year does not count.
		find("alice", 0, "m_ins", mIns["Ateshgah"])
		// A bad value is still an error.
		if r := e.call("alice", "GET", leas+"?field.k_ins=nope", nil); r.Status != 422 {
			t.Fatalf("bad choice: %d", r.Status)
		}
		// Who cannot see the policies' project filters by the row alone.
		if _, err := e.pool.Exec(context.Background(), `UPDATE projects SET visibility = 'private' WHERE id = $1::uuid`, acmeID); err != nil {
			t.Fatal(err)
		}
		find("carol", 0, "k_end", "2026-01-01..2026-12-31")
		find("carol", 1, "k_end", "2027-01-01..2027-12-31")
		if _, err := e.pool.Exec(context.Background(), `UPDATE projects SET visibility = 'workspace' WHERE id = $1::uuid`, acmeID); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("a value typed into the next year starts that year by hand", func(t *testing.T) {
		row := e.must(200, "alice", "GET", leas+"/1", nil).Body
		v := row["version"]
		// MTPL has one period (year 1); a year-2 insurer starts MTPL's year 2.
		e.must(422, "alice", "POST", leas+"/1/next-period", map[string]any{"version": v, "field": "title", "value": "x"})
		e.must(422, "alice", "POST", leas+"/1/next-period", map[string]any{"version": v, "field": "m_ins", "value": nil})
		e.must(409, "alice", "POST", leas+"/1/next-period", map[string]any{"version": 1, "field": "m_ins", "value": mIns["Ateshgah"]})
		got := e.must(200, "alice", "POST", leas+"/1/next-period", map[string]any{"version": v, "field": "m_ins", "value": mIns["Ateshgah"]}).Body
		if got["fields"].(map[string]any)["m_ins"] != mIns["Ateshgah"] {
			t.Fatalf("row: %v", got["fields"])
		}
		e.drain()
		m := ofKind("MTPL")
		if len(m) != 2 {
			t.Fatalf("MTPL periods: %v", m)
		}
		var old, cur int
		for _, p := range m {
			ins := p["fields"].(map[string]any)["p_ins"]
			switch cat := p["status"].(map[string]any)["category"]; {
			case cat == "done" && ins == pIns["Qala"]:
				old++ // year 1 keeps its insurer
			case cat == "todo" && ins == pIns["Ateshgah"]:
				cur++
			}
		}
		if old != 1 || cur != 1 {
			t.Fatalf("MTPL periods: %v", m)
		}
		// KASKO is untouched, and the period table puts MTPL's new period in year 2.
		if len(ofKind("KASKO")) != 2 {
			t.Fatalf("KASKO: %v", ofKind("KASKO"))
		}
		pt := e.must(200, "alice", "GET", "/api/v1/workspaces/acme/projects/LEAS/periods", nil).Body
		found := false
		for _, c := range pt["cells"].([]any) {
			c := c.(map[string]any)
			if c["group"] == kind["MTPL"] && c["year"] == 2.0 && c["fields"].(map[string]any)["p_ins"] == pIns["Ateshgah"] {
				found = true
			}
		}
		if !found {
			t.Fatalf("cells: %v", pt["cells"])
		}
		// A row without any MTPL period starts in year 1, not here.
		e.must(201, "alice", "POST", leas, map[string]any{"title": "Lease 2"})
		e.must(422, "alice", "POST", leas+"/2/next-period", map[string]any{"version": 1, "field": "m_ins", "value": mIns["Qala"]})
	})

	t.Run("a slightly later end date corrects the period", func(t *testing.T) {
		row := e.must(201, "alice", "POST", leas, map[string]any{"title": "Lease 3", "fields": map[string]any{"k_end": "2031-12-31"}}).Body
		n := strconv.Itoa(int(row["number"].(float64)))
		e.drain()
		setEnd := func(end string) {
			t.Helper()
			v := e.must(200, "alice", "GET", leas+"/"+n, nil).Body["version"]
			e.must(200, "alice", "PATCH", leas+"/"+n, map[string]any{"version": v, "fields": map[string]any{"k_end": end}})
			e.drain()
		}
		mine := func() map[string]map[string]any { // p_end -> policy
			out := map[string]map[string]any{}
			for _, p := range policies() {
				if p["title"] == "Lease 3" {
					out[p["fields"].(map[string]any)["p_end"].(string)] = p
				}
			}
			return out
		}
		setEnd("2032-01-08")
		if m := mine(); len(m) != 1 || m["2032-01-08"] == nil || m["2032-01-08"]["status"].(map[string]any)["category"] != "todo" {
			t.Fatalf("corrected: %v", m)
		}
		setEnd("2033-01-08")
		m := mine()
		if len(m) != 2 || m["2032-01-08"] == nil || m["2033-01-08"] == nil {
			t.Fatalf("renewed: %v", m)
		}
		// The successor is deleted: a new end date corrects the first period
		// again and frees it for the next renewal.
		first := m["2032-01-08"]["id"]
		e.must(204, "alice", "DELETE", items+"/"+strconv.Itoa(int(m["2033-01-08"]["number"].(float64))), nil)
		setEnd("2032-01-16")
		if m := mine(); len(m) != 1 || m["2032-01-16"] == nil {
			t.Fatalf("after delete: %v", m)
		}
		if c := e.count(`SELECT count(*) FROM date_renewals WHERE item_id = $1::uuid`, first); c != 0 {
			t.Fatalf("stale renewal claims: %d", c)
		}
	})
}
