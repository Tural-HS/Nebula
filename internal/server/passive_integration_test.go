package server

import (
	"context"
	"slices"
	"strconv"
	"testing"
	"time"
)

// passiveBody is a state change of items given as number/version pairs.
func passiveBody(passive bool, pairs []map[string]int, linked ...map[string]any) map[string]any {
	b := map[string]any{"passive": passive, "items": pairs}
	if len(linked) > 0 {
		b["linked"] = linked
	}
	return b
}

// Active / passive items (ADR-0131): a passive lease drops out of the lists
// (the "passive" state shows it) and of the scheduler (overdue, late, rules
// on the scheduler's events); its linked payments and risk entries are
// offered and changed only when confirmed. Synthetic data.
func TestItemPassive(t *testing.T) {
	e := newP1Env(t)
	e.setup() // alice owner, bob guest, carol member
	ctx := context.Background()
	const ws = "/api/v1/workspaces/acme"
	const pay = ws + "/projects/PAY/items"
	const rsk = ws + "/projects/RSK/items"
	for _, f := range []map[string]any{
		{"key": "nv", "name": "Contract", "type": "text"},
		{"key": "paid", "name": "Paid", "type": "boolean"},
	} {
		e.must(201, "alice", "POST", fieldsPath, f)
		e.must(200, "alice", "PUT", bindPath("task", f["key"].(string)), map[string]any{})
	}
	e.must(201, "alice", "POST", ws+"/projects", map[string]any{"key": "PAY", "name": "Payments"})
	e.must(201, "alice", "POST", ws+"/projects", map[string]any{"key": "RSK", "name": "Risk"})
	if _, err := e.pool.Exec(ctx, `INSERT INTO period_cycles (project_id, workspace_id, due_day_field, paid_field)
		SELECT p.id, p.workspace_id, 'due', 'paid' FROM projects p WHERE p.key = 'PAY'`); err != nil {
		t.Fatal(err)
	}
	// The lease reads its payments by contract number (ADR-0089): that is
	// how the setup links ACME and PAY, and what the cascade follows.
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "late_now", "name": "Late", "type": "formula",
		"options": map[string]any{"formula": map[string]any{"expression": "@link_overdue", "scale": 0,
			"link": map[string]any{"project": "PAY", "match": "nv"}}}})
	e.must(200, "alice", "PUT", bindPath("task", "late_now"), map[string]any{})
	e.must(201, "alice", "POST", ws+"/automations", map[string]any{
		"name": "Late → risk", "trigger": "item.late",
		"conditions": []any{map[string]any{"field": "project", "op": "eq", "value": "PAY"}},
		"actions":    []any{map[string]any{"type": "create_linked", "project": "RSK", "fields": []any{"nv"}}},
	})
	today := e.wsToday("acme")
	day := func(n int) string { return today.AddDate(0, 0, n).Format(time.DateOnly) }
	for _, nv := range []string{"C-1", "C-2", "C-3"} {
		e.must(201, "carol", "POST", items, map[string]any{"title": "Lease " + nv, "fields": map[string]any{"nv": nv}})
		e.must(201, "carol", "POST", pay, map[string]any{"title": "Payment " + nv, "due_date": day(-10), "fields": map[string]any{"nv": nv}})
	}
	ver := func(path string) int { return int(e.must(200, "carol", "GET", path, nil).Body["version"].(float64)) }
	setPassive := func(project string, passive bool, n int, linked ...map[string]any) resp {
		t.Helper()
		path := ws + "/projects/" + project + "/items"
		return e.must(200, "carol", "POST", path+"/passive",
			passiveBody(passive, targets(n, ver(path+"/"+strconv.Itoa(n))), linked...))
	}

	t.Run("validation and roles", func(t *testing.T) {
		for name, body := range map[string]map[string]any{
			"no state":     {"items": targets(1, 1)},
			"no items":     passiveBody(true, targets()),
			"duplicate":    passiveBody(true, targets(1, 1, 1, 1)),
			"no version":   {"passive": true, "items": []map[string]int{{"number": 1}}},
			"bad linked":   passiveBody(true, targets(1, 1), map[string]any{"key": "nope", "version": 1}),
			"unknown item": passiveBody(true, targets(99, 1)),
		} {
			if r := e.call("carol", "POST", items+"/passive", body); r.Status < 400 || r.Status >= 500 || r.Status == 200 {
				t.Errorf("%s: %d %s", name, r.Status, r.Raw)
			}
		}
		if r := e.call("bob", "POST", items+"/passive", passiveBody(true, targets(1, 1))); r.Status != 403 {
			t.Errorf("guest: %d", r.Status)
		}
		if r := e.call("bob", "POST", items+"/passive/linked", map[string]any{"items": []int{1}, "passive": true}); r.Status != 403 {
			t.Errorf("guest preview: %d", r.Status)
		}
		if r := e.call("carol", "POST", items+"/passive", passiveBody(true, targets(1, 7))); r.Status != 409 {
			t.Errorf("stale version: %d %s", r.Status, r.Raw)
		}
		if r := e.call("carol", "GET", items+"?state=archived", nil); r.Status != 422 {
			t.Errorf("bad state: %d", r.Status)
		}
	})

	// PAY-1 is passive before the scheduler runs: no overdue, no late.
	setPassive("PAY", true, 1)
	if n, err := e.st.EmitOverdue(ctx, 100); err != nil || n != 2 {
		t.Fatalf("overdue: %d %v, want PAY-2 and PAY-3", n, err)
	}
	if n, err := e.st.EmitLate(ctx, 100); err != nil || n != 2 {
		t.Fatalf("late: %d %v", n, err)
	}
	// PAY-3 goes passive while its item.late waits in the queue: the
	// scheduler's event no longer runs rules for it.
	setPassive("PAY", true, 3)
	e.drain()
	if got := listKeys(t, e.must(200, "carol", "GET", rsk, nil)); len(got) != 1 {
		t.Fatalf("risk entries: %v", got)
	}
	if n := e.count(`SELECT count(*) FROM events e JOIN items i ON i.id = e.entity_id JOIN projects p ON p.id = i.project_id
		WHERE p.key = 'PAY' AND i.number = 1 AND e.action IN ('item.overdue', 'item.late')`); n != 0 {
		t.Fatalf("scheduler events of a passive item: %d", n)
	}
	rskKey := listKeys(t, e.must(200, "carol", "GET", rsk, nil))[0] // Payment C-2's entry

	t.Run("lists and counts", func(t *testing.T) {
		if got := listKeys(t, e.must(200, "carol", "GET", pay, nil)); !slices.Equal(got, []string{"PAY-2"}) {
			t.Fatalf("active: %v", got)
		}
		if got := listKeys(t, e.must(200, "carol", "GET", pay+"?state=passive", nil)); !slices.Equal(slices.Sorted(slices.Values(got)), []string{"PAY-1", "PAY-3"}) {
			t.Fatalf("passive: %v", got)
		}
		if got := listKeys(t, e.must(200, "carol", "GET", pay+"?state=all", nil)); len(got) != 3 {
			t.Fatalf("all: %v", got)
		}
		if c := e.must(200, "carol", "GET", pay+"/counts", nil).Body; c["total"] != 1.0 {
			t.Fatalf("counts: %v", c)
		}
		if c := e.must(200, "carol", "GET", pay+"/counts?state=passive", nil).Body; c["total"] != 2.0 {
			t.Fatalf("passive counts: %v", c)
		}
		q := e.must(200, "carol", "GET", pay+"/queue-counts", nil).Body
		if q["all"] != 1.0 || q["overdue"] != 1.0 {
			t.Fatalf("queue counts: %v", q)
		}
		if q := e.must(200, "carol", "GET", pay+"/queue-counts?state=passive", nil).Body; q["all"] != 2.0 {
			t.Fatalf("passive queue counts: %v", q)
		}
		// Opened by its link, a passive item still opens and says so.
		it := e.must(200, "carol", "GET", pay+"/1", nil).Body
		if it["passive"] != true || it["passive_at"] == nil {
			t.Fatalf("passive item: %v", it)
		}
		if it := e.must(200, "carol", "GET", pay+"/2", nil).Body; it["passive"] != false || it["passive_at"] != nil {
			t.Fatalf("active item: %v", it)
		}
	})

	t.Run("cascade", func(t *testing.T) {
		preview := func(n int, passive bool) []map[string]any {
			t.Helper()
			var out []map[string]any
			for _, c := range e.must(200, "carol", "POST", items+"/passive/linked", map[string]any{"items": []int{n}, "passive": passive}).Body["items"].([]any) {
				out = append(out, c.(map[string]any))
			}
			return out
		}
		keys := func(cs []map[string]any) []string {
			var out []string
			for _, c := range cs {
				out = append(out, c["key"].(string))
			}
			return out
		}
		// Lease 2 → its payment (same contract number) → the payment's risk entry.
		offer := preview(2, true)
		if got := keys(offer); !slices.Equal(got, []string{"PAY-2", rskKey}) {
			t.Fatalf("offer: %v", got)
		}
		// Lease 1's payment is passive already: nothing to offer.
		if got := preview(1, true); len(got) != 0 {
			t.Fatalf("lease 1 offer: %v", got)
		}
		// Only what is offered for the selection may come along.
		r := e.call("carol", "POST", items+"/passive", passiveBody(true, targets(3, ver(items+"/3")),
			map[string]any{"key": "PAY-2", "version": offer[0]["version"]}))
		if r.Status != 422 {
			t.Fatalf("unlinked item: %d %s", r.Status, r.Raw)
		}
		if list := r.Body["error"].(map[string]any)["items"].([]any); list[0].(map[string]any)["code"] != "not_linked" ||
			list[0].(map[string]any)["key"] != "PAY-2" {
			t.Fatalf("unlinked report: %s", r.Raw)
		}
		var linked []map[string]any
		for _, c := range offer {
			linked = append(linked, map[string]any{"key": c["key"], "version": c["version"]})
		}
		res := setPassive("ACME", true, 2, linked...).Body
		if res["changed"] != 3.0 || len(res["linked"].([]any)) != 2 {
			t.Fatalf("cascade: %v", res)
		}
		if got := listKeys(t, e.must(200, "carol", "GET", pay, nil)); len(got) != 0 {
			t.Fatalf("payments still active: %v", got)
		}
		if got := listKeys(t, e.must(200, "carol", "GET", rsk, nil)); len(got) != 0 {
			t.Fatalf("risk still active: %v", got)
		}
		if n := e.count(`SELECT count(*) FROM events WHERE action = 'item.deactivated' AND payload -> 'bulk' ->> 'id' = $1`, res["bulk_id"]); n != 3 {
			t.Fatalf("audited changes: %d", n)
		}
		if n := e.count(`SELECT count(*) FROM events WHERE action = 'item.deactivated' AND payload -> 'linked_from' ? 'ACME-2'`); n != 2 {
			t.Fatalf("linked_from: %d", n)
		}
		// Again: already passive, nothing changes and nothing is recorded.
		if res := setPassive("ACME", true, 2).Body; res["changed"] != 0.0 || res["unchanged"] != 1.0 {
			t.Fatalf("repeat: %v", res)
		}

		// Back to active: the same links, in the other direction.
		back := preview(2, false)
		if got := keys(back); !slices.Equal(got, []string{"PAY-2", rskKey}) {
			t.Fatalf("reactivation offer: %v", got)
		}
		linked = linked[:0]
		for _, c := range back {
			linked = append(linked, map[string]any{"key": c["key"], "version": c["version"]})
		}
		if res := setPassive("ACME", false, 2, linked...).Body; res["changed"] != 3.0 {
			t.Fatalf("reactivate: %v", res)
		}
		if n := e.count(`SELECT count(*) FROM events WHERE action = 'item.reactivated'`); n != 3 {
			t.Fatalf("reactivated events: %d", n)
		}
		if got := listKeys(t, e.must(200, "carol", "GET", pay, nil)); !slices.Equal(got, []string{"PAY-2"}) {
			t.Fatalf("payments after reactivation: %v", got)
		}
	})
}

// Passive items are out of the monthly cycle (ADR-0051/0055) and of date
// reminders (ADR-0069/0124).
func TestItemPassiveCycleAndReminders(t *testing.T) {
	e := newP1Env(t)
	e.setup()
	e.dueCycleFields()
	ctx := context.Background()
	passive := func(n int) {
		t.Helper()
		e.must(200, "alice", "POST", items+"/passive", passiveBody(true, targets(n, int(e.must(200, "alice", "GET", items+"/"+strconv.Itoa(n), nil).Body["version"].(float64)))))
	}
	get := func(n string) map[string]any { return e.must(200, "alice", "GET", items+"/"+n, nil).Body }

	e.must(201, "alice", "POST", items, map[string]any{"title": "Aktiv", "fields": map[string]any{"loan_date": "2025-01-31", "monthly": 10}})
	e.must(201, "alice", "POST", items, map[string]any{"title": "Passiv", "fields": map[string]any{"loan_date": "2025-01-31", "monthly": 20, "paid": true}})
	passive(2)
	e.must(200, "alice", "PUT", cyclePath, dueCycle(nil))
	nov := time.Date(2026, time.November, 15, 12, 0, 0, 0, time.UTC)
	if n, err := e.st.EmitCycleDueDates(ctx, nov); err != nil || n != 1 {
		t.Fatalf("due step: n=%d err=%v", n, err)
	}
	if it := get("2"); it["due_date"] != nil {
		t.Fatalf("passive item got a due date: %v", it)
	}
	if p := e.must(200, "alice", "POST", cyclePath+"/preview", map[string]any{}).Body; p["items"] != 1.0 {
		t.Fatalf("preview: %v", p)
	}
	if cl := e.must(201, "alice", "POST", cyclePath+"/close", map[string]any{}).Body; cl["item_count"] != 1.0 {
		t.Fatalf("close: %v", cl)
	}
	if f := get("2")["fields"].(map[string]any); f["paid"] != true || f["balance"] != nil {
		t.Fatalf("passive item reset by the close: %v", f)
	}

	// Date reminders (sent at the digest hour).
	e.must(200, "alice", "PATCH", "/api/v1/workspaces/acme", map[string]any{"overdue_digest_hour": 0})
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "kasko_end", "name": "KASKO bitmə", "type": "date"})
	e.must(200, "alice", "PUT", bindPath("task", "kasko_end"), map[string]any{"required": false})
	soon := e.wsToday("acme").AddDate(0, 0, 3).Format(time.DateOnly)
	e.must(201, "alice", "POST", items, map[string]any{"title": "Aktiv KASKO", "fields": map[string]any{"kasko_end": soon}})  // 3
	e.must(201, "alice", "POST", items, map[string]any{"title": "Passiv KASKO", "fields": map[string]any{"kasko_end": soon}}) // 4
	passive(4)
	e.must(200, "alice", "PUT", "/api/v1/workspaces/acme/projects/ACME/rules",
		map[string]any{"reminders": []any{map[string]any{"field": "kasko_end", "days": 7}}})
	if n, err := e.st.EmitDateDueReminders(ctx); err != nil || n != 1 {
		t.Fatalf("reminders: %d %v, want only the active item", n, err)
	}
}

// A passive trigger or source issues no document (ADR-0097, ADR-0131).
func TestItemPassiveIssueDocument(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, _, todo, inProgress, _ := e.docSetup()
	templateID := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", testTemplate(t, poaBody)).Body["id"].(string)
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "contract", "name": "Contract", "type": "text"})
	e.must(200, "alice", "PUT", bindPath("task", "contract"), map[string]any{"required": false})
	e.must(201, "alice", "POST", projectsPath, map[string]any{"key": "PAY", "name": "Payments"})
	payItems := "/api/v1/workspaces/acme/projects/PAY/items"
	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri Bir", "fields": map[string]any{
		"full_name": "Əliyev Vəli Səməd oğlu", "dl_number": "XX000001", "plate": "00-ZZ-000", "contract": "C-1"}})
	e.must(201, "carol", "POST", payItems, map[string]any{"title": "Müştəri Bir", "due_date": "2027-01-18", "fields": map[string]any{"contract": "C-1"}})
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/automations", map[string]any{"name": "Ödəniş → etibarnamə", "trigger": "item.updated",
		"conditions": []any{
			map[string]any{"field": "project", "op": "eq", "value": "PAY"},
			map[string]any{"field": "changed", "op": "includes", "value": "status_id"},
			map[string]any{"field": "status", "op": "eq", "value": inProgress},
		},
		"actions": []any{map[string]any{"type": "issue_document", "template_id": templateID, "match": "contract", "holders": "all"}}})
	state := func(path string, passive bool) {
		t.Helper()
		v := int(e.must(200, "carol", "GET", path+"/1", nil).Body["version"].(float64))
		e.must(200, "carol", "POST", path+"/passive", passiveBody(passive, targets(1, v)))
	}
	move := func(status string) {
		t.Helper()
		cur := e.must(200, "carol", "GET", payItems+"/1", nil).Body
		e.must(200, "carol", "PATCH", payItems+"/1", map[string]any{"version": cur["version"], "status_id": status})
		e.drain()
	}
	docs := func() int { return len(e.must(200, "alice", "GET", docItems+"?state=all", nil).Body["items"].([]any)) }

	state(items, true) // the lease (source) is passive
	move(inProgress)
	if n := docs(); n != 0 {
		t.Fatalf("passive source: %d documents", n)
	}
	state(items, false)
	state(payItems, true) // the payment (trigger) is passive, changed by a person
	move(todo)
	move(inProgress)
	if n := docs(); n != 0 {
		t.Fatalf("passive trigger: %d documents", n)
	}
	state(payItems, false)
	move(todo)
	move(inProgress)
	if n := docs(); n == 0 {
		t.Fatal("both active: no document")
	}
}
