package server

// issue_document automation (ADR-0097): a monthly payment (PAY item) that
// reaches a status issues the power of attorney of its lease (ACME item, by
// contract number) for the customer and the extra driver, approved on the
// spot when the rule says so. Synthetic people and numbers only.

import (
	"context"
	"testing"
	"time"
)

func TestIssueDocumentAction(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, wf, todo, inProgress, done := e.docSetup()
	wfID := wf["id"].(string)
	templateID := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", testTemplate(t, poaBody)).Body["id"].(string)
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "contract", "name": "Contract", "type": "text"})
	e.must(200, "alice", "PUT", bindPath("task", "contract"), map[string]any{"required": false})
	e.must(201, "alice", "POST", projectsPath, map[string]any{"key": "PAY", "name": "Payments"})
	payItems := "/api/v1/workspaces/acme/projects/PAY/items"

	// The create form asks for drivers where a template has them (ADR-0099);
	// eve does not see the document project, so she is not asked.
	holderTypes := func(token, project string) []any {
		return e.must(200, token, "GET", "/api/v1/workspaces/acme/projects/"+project+"/document-holders", nil).Body["holder_types"].([]any)
	}
	if ht := holderTypes("carol", "ACME"); len(ht) != 1 || ht[0].(map[string]any)["key"] != "driver" || ht[0].(map[string]any)["name"] != "Sürücü" {
		t.Fatalf("ACME holder types: %v", ht)
	}
	if ht := holderTypes("carol", "PAY"); len(ht) != 0 {
		t.Fatalf("PAY holder types: %v", ht)
	}
	if ht := holderTypes("eve", "ACME"); len(ht) != 0 {
		t.Fatalf("holder types without the document project: %v", ht)
	}

	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri Bir", "fields": map[string]any{
		"full_name": "Əliyev Vəli Səməd oğlu", "phone": "0501234567", "dl_number": "XX000001", "plate": "00-ZZ-000", "contract": "C-1"}})
	e.must(201, "carol", "POST", items, map[string]any{"title": "Sürücü İki", "type": "driver", "parent": "ACME-1", "fields": map[string]any{
		"full_name": "İsmayılova Aygün Rəşid qızı", "phone": "+994 55 765 43 21", "dl_number": "XX000002"}})
	e.must(201, "carol", "POST", payItems, map[string]any{"title": "Müştəri Bir", "due_date": "2027-01-18", "fields": map[string]any{"contract": "C-1"}})

	base := "/api/v1/workspaces/acme/automations"
	act := func(extra map[string]any) map[string]any {
		a := map[string]any{"type": "issue_document", "template_id": templateID, "match": "contract", "holders": "all"}
		for k, v := range extra {
			a[k] = v
		}
		return a
	}
	rule := func(trigger string, a map[string]any) map[string]any {
		return map[string]any{"name": "Ödəniş → etibarnamə", "trigger": trigger,
			"conditions": []any{
				map[string]any{"field": "project", "op": "eq", "value": "PAY"},
				map[string]any{"field": "changed", "op": "includes", "value": "status_id"},
				map[string]any{"field": "status", "op": "eq", "value": inProgress},
			},
			"actions": []any{a}}
	}
	t.Run("validation", func(t *testing.T) {
		if r := e.call("carol", "POST", base, rule("item.updated", act(nil))); r.Status != 403 {
			t.Fatalf("member creates a rule: %d", r.Status)
		}
		for name, c := range map[string]struct {
			trigger string
			action  map[string]any
			field   string
		}{
			"overdue trigger":  {"item.overdue", act(nil), "actions[0].type"},
			"no template":      {"item.updated", act(map[string]any{"template_id": nil}), "actions[0].template_id"},
			"unknown template": {"item.updated", act(map[string]any{"template_id": "01a2b3c4-0000-7000-8000-000000000000"}), "actions[0].template_id"},
			"bad holders":      {"item.updated", act(map[string]any{"holders": "some"}), "actions[0].holders"},
			"unknown match":    {"item.updated", act(map[string]any{"match": "nope"}), "actions[0].match"},
			"date match":       {"item.updated", act(map[string]any{"match": "issue_date"}), "actions[0].match"},
			"unknown start_on": {"item.updated", act(map[string]any{"start_on": "nope"}), "actions[0].start_on"},
			"text start_on":    {"item.updated", act(map[string]any{"start_on": "contract"}), "actions[0].start_on"},
		} {
			body := rule(c.trigger, c.action)
			if c.trigger != "item.updated" {
				body["conditions"] = []any{}
			}
			if r := e.call("alice", "POST", base, body); r.Status != 422 || errField(r) != c.field {
				t.Errorf("%s: %d %s", name, r.Status, r.Raw)
			}
		}
	})

	// The client cannot name who answers for the approvals: the saving admin does.
	created := e.must(201, "alice", "POST", base, rule("item.updated", act(map[string]any{"approve": true, "approved_by": e.userID("carol")}))).Body
	ruleID := created["id"].(string)
	if got := created["actions"].([]any)[0].(map[string]any)["approved_by"]; got != e.userID("alice") {
		t.Fatalf("approved_by: %v", got)
	}

	docs := func() []map[string]any {
		var out []map[string]any
		for _, it := range e.must(200, "alice", "GET", docItems, nil).Body["items"].([]any) {
			out = append(out, it.(map[string]any))
		}
		return out
	}
	move := func(status string) {
		t.Helper()
		cur := e.must(200, "carol", "GET", payItems+"/1", nil).Body
		e.must(200, "carol", "PATCH", payItems+"/1", map[string]any{"version": cur["version"], "status_id": status})
		e.drain()
	}

	move(inProgress)
	got := docs()
	if len(got) != 2 {
		t.Fatalf("issued: %v", got)
	}
	today := e.wsToday("acme")
	for _, d := range got {
		st := d["status"].(map[string]any)["id"]
		f := d["fields"].(map[string]any)
		if st != done || f["issue_date"] != today.Format(time.DateOnly) || f["plate"] != "00-ZZ-000" {
			t.Errorf("document %v: status %v fields %v", d["key"], st, f)
		}
	}
	// Approved for real: the signed render opens, as after erin's approval.
	for _, n := range []string{"1", "2"} {
		e.must(201, "carol", "POST", docItems+"/"+n+"/documents/render", map[string]any{"signed": true})
	}
	if n := e.count(`SELECT count(*) FROM approval_requests WHERE state = 'approved' AND requested_by = $1 AND closed_by = $1`, e.userID("alice")); n != 2 {
		t.Fatalf("approved requests: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM events WHERE action = 'approval.applied' AND payload -> 'auto' ->> 'rule_id' = $1`, ruleID); n != 2 {
		t.Fatalf("audited automatic approvals: %d", n)
	}
	// The document project's members hear of it; eve (outside it) does not.
	ready := func(user string) int {
		n := 0
		for _, x := range e.must(200, user, "GET", notesPath, nil).Body["notifications"].([]any) {
			if x.(map[string]any)["kind"] == "document_ready" {
				n++
			}
		}
		return n
	}
	if ready("carol") != 2 || ready("alice") != 2 || ready("eve") != 0 {
		t.Fatalf("document_ready: carol %d alice %d eve %d", ready("carol"), ready("alice"), ready("eve"))
	}

	// Re-opened and completed again in the same period: nothing new.
	move(todo)
	move(inProgress)
	if n := len(docs()); n != 2 {
		t.Fatalf("re-completed: %d documents", n)
	}

	// Next period, approval switched off (the default): renewals that wait
	// for erin, continuing the series the day after the last one ends.
	e.must(200, "alice", "PATCH", base+"/"+ruleID, map[string]any{"actions": []any{act(nil)}})
	cur := e.must(200, "carol", "GET", payItems+"/1", nil).Body
	e.must(200, "carol", "PATCH", payItems+"/1", map[string]any{"version": cur["version"], "due_date": "2027-02-18", "status_id": todo})
	e.drain()
	move(inProgress)
	got = docs()
	if len(got) != 4 {
		t.Fatalf("next period: %d documents", len(got))
	}
	// ADR-0145: the start is the day of issue; the end continues the series.
	nextEnd := monthLater(monthLater(today).AddDate(0, 0, 1)).Format(time.DateOnly)
	for _, d := range got {
		if d["key"] != "DOC-3" && d["key"] != "DOC-4" {
			continue
		}
		if d["status"].(map[string]any)["id"] != todo || d["fields"].(map[string]any)["issue_date"] != today.Format(time.DateOnly) || d["fields"].(map[string]any)["valid_until"] != nextEnd {
			t.Errorf("renewal %v: %v %v", d["key"], d["status"], d["fields"])
		}
	}
	if r := e.call("carol", "POST", docItems+"/3/documents/render", map[string]any{"signed": true}); r.Status != 409 {
		t.Fatalf("unapproved renewal signs: %d", r.Status)
	}
	if n := e.count(`SELECT count(*) FROM document_issues WHERE renewed_from IS NOT NULL`); n != 2 {
		t.Fatalf("renewals: %d", n)
	}

	// start_on: the document starts on the day the payment was ticked (its
	// audit event), not where the series left off.
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "paid", "name": "Paid", "type": "boolean"})
	e.must(200, "alice", "PUT", bindPath("task", "paid"), map[string]any{"required": false})
	e.must(200, "alice", "PATCH", base+"/"+ruleID, map[string]any{"actions": []any{act(map[string]any{"start_on": "paid"})}})
	cur = e.must(200, "carol", "GET", payItems+"/1", nil).Body
	e.must(200, "carol", "PATCH", payItems+"/1", map[string]any{"version": cur["version"], "due_date": "2027-03-18", "status_id": todo, "fields": map[string]any{"paid": true}})
	e.drain()
	move(inProgress)
	// Without start_on the series would continue after DOC-3 (a month ahead).
	paidDay := today.Format(time.DateOnly)
	n := 0
	for _, d := range docs() {
		if d["key"] == "DOC-5" || d["key"] == "DOC-6" {
			n++
			if f := d["fields"].(map[string]any); f["issue_date"] != paidDay || f["valid_until"] != monthLater(today).Format(time.DateOnly) {
				t.Errorf("paid-day document %v: %v", d["key"], f)
			}
		}
	}
	if n != 2 {
		t.Fatalf("paid-day documents: %d", n)
	}

	// holders "trigger": a driver added to the lease gets its own document
	// at once, for the customer's current period; a cancelled driver is not
	// renewed with the rest.
	if r := e.call("alice", "POST", base, rule("item.updated", act(map[string]any{"holders": "trigger"}))); r.Status != 422 || errField(r) != "actions[0].match" {
		t.Fatalf("trigger holders with match: %d %s", r.Status, r.Raw)
	}
	driverRule := map[string]any{"name": "Sürücü → etibarnamə", "trigger": "item.created",
		"conditions": []any{map[string]any{"field": "type", "op": "eq", "value": "driver"}},
		"actions":    []any{map[string]any{"type": "issue_document", "template_id": templateID, "holders": "trigger", "approve": true}}}
	e.must(201, "alice", "POST", base, driverRule)
	var customerEnd string
	for _, d := range docs() {
		if f := d["fields"].(map[string]any); d["key"] == "DOC-5" || d["key"] == "DOC-6" {
			if f["full_name"] == "Əliyev Vəli Səməd oğlu" {
				customerEnd, _ = f["valid_until"].(string)
			}
		}
	}
	e.must(201, "carol", "POST", items, map[string]any{"title": "Sürücü Üç", "type": "driver", "parent": "ACME-1", "fields": map[string]any{
		"full_name": "Quliyev Orxan Kamal oğlu", "phone": "0701112233", "dl_number": "XX000003"}})
	e.drain()
	var driverDoc map[string]any
	for _, d := range docs() {
		if d["fields"].(map[string]any)["full_name"] == "Quliyev Orxan Kamal oğlu" {
			if driverDoc != nil {
				t.Fatal("two documents for the new driver")
			}
			driverDoc = d
		}
	}
	if driverDoc == nil || driverDoc["status"].(map[string]any)["id"] != done || driverDoc["fields"].(map[string]any)["valid_until"] != customerEnd || customerEnd == "" {
		t.Fatalf("new driver's document: %v (customer ends %q)", driverDoc, customerEnd)
	}
	// A driver created under an item of another project issues nothing.
	if before := len(docs()); func() int {
		e.must(201, "carol", "POST", payItems, map[string]any{"title": "Sürücü Kənar", "type": "driver", "parent": "PAY-1", "fields": map[string]any{"full_name": "Kənar"}})
		e.drain()
		return len(docs())
	}() != before {
		t.Fatal("a driver outside the source project got a document")
	}
	// Cancel driver İki: the next period renews the customer and driver Üç only.
	canceled := ""
	if err := e.pool.QueryRow(context.Background(), `SELECT id::text FROM statuses WHERE workflow_id = $1 AND category = 'canceled' LIMIT 1`, wfID).Scan(&canceled); err != nil {
		canceled = e.must(201, "alice", "POST", "/api/v1/workspaces/acme/workflows/"+wfID+"/statuses", map[string]any{"name": "Ləğv", "category": "canceled"}).Body["id"].(string)
	}
	drv := e.must(200, "carol", "GET", items+"/2", nil).Body
	e.must(200, "carol", "PATCH", items+"/2", map[string]any{"version": drv["version"], "status_id": canceled})
	e.drain()
	before := len(docs())
	cur = e.must(200, "carol", "GET", payItems+"/1", nil).Body
	e.must(200, "carol", "PATCH", payItems+"/1", map[string]any{"version": cur["version"], "due_date": "2027-04-18", "status_id": todo})
	e.drain()
	move(inProgress)
	if got := len(docs()) - before; got != 2 {
		t.Fatalf("renewals after cancelling a driver: %d, want 2 (customer and Üç)", got)
	}

	// The drivers block (ADR-0099): holders with their status, documents
	// with their holder's number.
	panel := e.must(200, "carol", "GET", items+"/1/documents", nil).Body
	holders := map[string]string{}
	for _, h := range panel["holders"].([]any) {
		hm := h.(map[string]any)
		holders[hm["key"].(string)] = hm["status"].(map[string]any)["category"].(string)
	}
	if holders["ACME-2"] != "canceled" || len(holders) != 2 {
		t.Fatalf("holders: %v", holders)
	}
	withHolder, own := 0, 0
	for _, d := range panel["issued"].([]any) {
		if d.(map[string]any)["holder"] == nil {
			own++
		} else {
			withHolder++
		}
	}
	if own == 0 || withHolder == 0 {
		t.Fatalf("issued holders: own %d, drivers %d", own, withHolder)
	}

	// A card-only type: its sub-items leave lists, counts and the subtask
	// summary; top-level items of the type and the panel keep them.
	listed := func(q string) map[string]bool {
		out := map[string]bool{}
		for _, it := range e.must(200, "carol", "GET", items+q, nil).Body["items"].([]any) {
			out[it.(map[string]any)["key"].(string)] = true
		}
		return out
	}
	if !listed("")["ACME-2"] {
		t.Fatal("drivers listed before card_only")
	}
	if r := e.call("carol", "PATCH", "/api/v1/workspaces/acme/item-types/driver", map[string]any{"card_only": true}); r.Status != 403 {
		t.Fatalf("member sets card_only: %d", r.Status)
	}
	if r := e.call("alice", "PATCH", "/api/v1/workspaces/acme/item-types/driver", map[string]any{"card_only": nil}); r.Status != 422 {
		t.Fatalf("card_only null: %d", r.Status)
	}
	if it := e.must(200, "alice", "PATCH", "/api/v1/workspaces/acme/item-types/driver", map[string]any{"card_only": true}).Body; it["card_only"] != true {
		t.Fatalf("card_only: %v", it)
	}
	all, subs := listed(""), listed("?parent=ACME-1")
	if all["ACME-2"] || subs["ACME-2"] || !all["ACME-1"] {
		t.Fatalf("card-only drivers still listed: %v / %v", all, subs)
	}
	if sub := e.must(200, "carol", "GET", items+"/1", nil).Body["subtasks"]; sub != nil && sub.(map[string]any)["count"].(float64) != 0 {
		t.Fatalf("subtask summary counts drivers: %v", sub)
	}
	if got := len(e.must(200, "carol", "GET", items+"/1/documents", nil).Body["holders"].([]any)); got != 2 {
		t.Fatalf("panel holders with card_only: %d", got)
	}
	if e.must(200, "carol", "GET", items+"/2", nil).Body["key"] != "ACME-2" {
		t.Fatal("a card-only driver can still be opened")
	}
}
