package server

import (
	"context"
	"strings"
	"testing"
	"time"
)

// monthsSetup: the document template with a months field (ADR-0134), a
// lease select "Etibarnamə müddəti" (1/3/6/12 ay), the payment project PAY
// and the rules of a new lease (from its loan date) and a paid installment
// (from its due date). Returns the template id and the choice ids by label.
func monthsSetup(t *testing.T, e *attachEnv) (string, map[string]string, string) {
	t.Helper()
	cfg, _, _, _, done := e.docSetup()
	for _, f := range []struct{ key, typ string }{{"contract", "text"}, {"paid", "boolean"}, {"loan", "date"}, {"term_text", "text"}} {
		e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": f.key, "name": f.key, "type": f.typ})
		e.must(200, "alice", "PUT", bindPath("task", f.key), map[string]any{"required": false})
	}
	sel := e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "poa_months", "name": "Etibarnamə müddəti", "type": "select",
		"options": map[string]any{"choices": []any{map[string]any{"label": "1 ay"}, map[string]any{"label": "3 ay"},
			map[string]any{"label": "6 ay"}, map[string]any{"label": "12 ay"}}}}).Body
	e.must(200, "alice", "PUT", bindPath("task", "poa_months"), map[string]any{"required": false})
	choices := map[string]string{}
	for _, c := range sel["options"].(map[string]any)["choices"].([]any) {
		m := c.(map[string]any)
		choices[m["label"].(string)] = m["id"].(string)
	}
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "poa_bad", "name": "Pis", "type": "select",
		"options": map[string]any{"choices": []any{map[string]any{"label": "Üç ay"}}}})

	// The months field is checked: a text field, a select whose label has no
	// number, and one without valid_months are refused.
	for field, value := range map[string]any{"term_text": "term_text", "poa_bad": "poa_bad", "unknown": "nope"} {
		c := clone(cfg)
		c["months_field"] = value
		if r := e.callTemplate("alice", c); r.Status != 422 || errField(r) != "months_field" {
			t.Fatalf("months_field %s: %d %s", field, r.Status, r.Raw)
		}
	}
	c := clone(cfg)
	c["months_field"] = "poa_months"
	delete(c, "valid_months")
	delete(c, "start_field")
	delete(c, "end_field")
	if r := e.callTemplate("alice", c); r.Status != 422 {
		t.Fatalf("months_field without valid_months: %d %s", r.Status, r.Raw)
	}
	cfg["months_field"] = "poa_months"
	tpl := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", testTemplate(t, poaBody)).Body
	if tpl["months_field"] != "poa_months" {
		t.Fatalf("template: %v", tpl)
	}
	templateID := tpl["id"].(string)

	e.must(201, "alice", "POST", projectsPath, map[string]any{"key": "PAY", "name": "Payments"})
	rules := "/api/v1/workspaces/acme/automations"
	e.must(201, "alice", "POST", rules, map[string]any{"name": "Yeni müqavilə", "trigger": "item.created",
		"conditions": []any{map[string]any{"field": "project", "op": "eq", "value": "ACME"}, map[string]any{"field": "fields.loan", "op": "is_not_empty"}},
		"actions":    []any{map[string]any{"type": "issue_document", "template_id": templateID, "start_from": "loan"}}})
	e.must(201, "alice", "POST", rules, map[string]any{"name": "Ödəniş", "trigger": "item.updated",
		"conditions": []any{
			map[string]any{"field": "project", "op": "eq", "value": "PAY"},
			map[string]any{"field": "changed", "op": "includes", "value": "fields.paid"},
			map[string]any{"field": "fields.paid", "op": "eq", "value": true},
		},
		"actions": []any{map[string]any{"type": "issue_document", "template_id": templateID, "match": "contract", "holders": "all",
			"start_from": "due_date", "start_on": "paid"}}})
	return templateID, choices, done
}

func clone(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// callTemplate uploads a template and returns the response, whatever it is.
func (e *attachEnv) callTemplate(user string, cfg map[string]any) resp {
	e.t.Helper()
	return e.sendTemplate(user, "POST", docTemplates, cfg, "poa.docx", testTemplate(e.t, poaBody))
}

// docsOfName lists the DOC items of a holder name, newest first by start.
func docsOfName(e *attachEnv, name string) []map[string]any {
	var out []map[string]any
	for _, it := range e.must(200, "alice", "GET", docItems, nil).Body["items"].([]any) {
		d := it.(map[string]any)
		if d["fields"].(map[string]any)["full_name"] == name {
			out = append(out, d)
		}
	}
	return out
}

// Each customer's power of attorney runs for their own months (ADR-0134):
// the new lease's first one, the monthly payment that skips while the
// current one still covers the next due date, the driver who ends with the
// customer, and the issue dialog's start, months and chosen end.
func TestDocumentMonthsPerCustomer(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	templateID, choices, _ := monthsSetup(t, e)
	payItems := "/api/v1/workspaces/acme/projects/PAY/items"
	today := e.wsToday("acme")
	day := func(d time.Time) string { return d.Format(time.DateOnly) }
	loan := today.AddDate(0, 0, -3)

	// A 3-month and a default (no value: valid_months, 1) customer.
	three := e.must(201, "carol", "POST", items, map[string]any{"title": "Üç", "fields": map[string]any{"full_name": "Üç", "contract": "C-3",
		"loan": day(loan), "poa_months": choices["3 ay"]}}).Body
	e.must(201, "carol", "POST", items, map[string]any{"title": "Bir", "fields": map[string]any{"full_name": "Bir", "contract": "C-1", "loan": day(loan)}})
	e.drain()
	for name, months := range map[string]int{"Üç": 3, "Bir": 1} {
		d := docsOfName(e, name)
		if len(d) != 1 {
			t.Fatalf("%s: %d documents", name, len(d))
		}
		f := d[0]["fields"].(map[string]any)
		if f["issue_date"] != day(e.wsToday("acme")) || f["valid_until"] != day(addMonthsTest(loan, months)) {
			t.Fatalf("%s: %v – %v, want %d months from %s", name, f["issue_date"], f["valid_until"], months, day(loan))
		}
	}

	// The issue dialog's data: the start and the customer's months.
	info := e.must(200, "carol", "GET", items+"/"+formatNumber(three["number"])+"/documents", nil).Body
	tpls := info["templates"].([]any)
	if len(tpls) != 1 || tpls[0].(map[string]any)["months"] != float64(3) || tpls[0].(map[string]any)["start"] == nil {
		t.Fatalf("issuable: %v", tpls)
	}

	// Paying the first installment (due a month after the loan): the
	// 3-month one still covers the next due date, nothing is issued and no
	// number is spent; the 1-month customer gets the next month's.
	pay := func(contract string, due time.Time) {
		t.Helper()
		body := e.must(201, "carol", "POST", payItems, map[string]any{"title": contract, "due_date": day(due), "fields": map[string]any{"contract": contract}}).Body
		e.must(200, "carol", "PATCH", payItems+"/"+formatNumber(body["number"]), map[string]any{"version": body["version"], "fields": map[string]any{"paid": true}})
		e.drain()
	}
	first := addMonthsTest(loan, 1)
	pay("C-3", first)
	pay("C-1", first)
	if d := docsOfName(e, "Üç"); len(d) != 1 {
		t.Fatalf("3-month customer reissued on a monthly payment: %d documents", len(d))
	}
	if d := docsOfName(e, "Bir"); len(d) != 2 {
		t.Fatalf("1-month customer: %d documents, want 2", len(d))
	}
	// The second installment: the 3-month one ends on the third due date,
	// still past the next; the third: it no longer covers the next period,
	// a new 3-month one starts on its due date.
	pay("C-3", addMonthsTest(loan, 2))
	if d := docsOfName(e, "Üç"); len(d) != 1 {
		t.Fatalf("after the 2nd installment: %d documents", len(d))
	}
	third := addMonthsTest(loan, 3)
	pay("C-3", third)
	d := docsOfName(e, "Üç")
	if len(d) != 2 {
		t.Fatalf("after the 3rd installment: %d documents, want 2", len(d))
	}
	var newest map[string]any
	for _, x := range d {
		f := x["fields"].(map[string]any)
		if newest == nil || f["valid_until"].(string) > newest["valid_until"].(string) {
			newest = f
		}
	}
	if newest["issue_date"] != day(e.wsToday("acme")) || newest["valid_until"] != day(addMonthsTest(third, 3)) {
		t.Fatalf("renewed 3-month: %v – %v", newest["issue_date"], newest["valid_until"])
	}

	// By hand, with an end chosen in the dialog: kept; an end before the
	// start or more than 120 months later is refused.
	n := formatNumber(three["number"])
	if r := e.call("carol", "POST", items+"/"+n+"/documents", map[string]any{"template_id": templateID, "end": "2000-01-01"}); r.Status != 422 || errField(r) != "end" {
		t.Fatalf("end before start: %d %s", r.Status, r.Raw)
	}
	if r := e.call("carol", "POST", items+"/"+n+"/documents", map[string]any{"template_id": templateID, "end": "not a date"}); r.Status != 422 {
		t.Fatalf("bad end: %d %s", r.Status, r.Raw)
	}
	info = e.must(200, "carol", "GET", items+"/"+n+"/documents", nil).Body
	start := info["templates"].([]any)[0].(map[string]any)["start"].(string)
	if start != day(third) {
		t.Fatalf("dialog start %s, want the last paid installment %s", start, day(third))
	}
	s, _ := time.Parse(time.DateOnly, start)
	want := day(s.AddDate(0, 0, 45))
	got := e.must(201, "carol", "POST", items+"/"+n+"/documents", map[string]any{"template_id": templateID, "end": want}).Body["item"].(map[string]any)["fields"].(map[string]any)
	if got["valid_until"] != want {
		t.Fatalf("chosen end: %v, want %s", got["valid_until"], want)
	}
}

// A driver added mid-period gets the customer's current period, whatever
// its length (ADR-0134).
func TestDriverEndsWithCustomer(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	templateID, choices, _ := monthsSetup(t, e)
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/automations", map[string]any{"name": "Sürücü", "trigger": "item.created",
		"conditions": []any{map[string]any{"field": "type", "op": "eq", "value": "driver"}},
		"actions":    []any{map[string]any{"type": "issue_document", "template_id": templateID, "holders": "trigger"}}})
	today := e.wsToday("acme")
	loan := today.AddDate(0, 0, -10)
	lease := e.must(201, "carol", "POST", items, map[string]any{"title": "Altı", "fields": map[string]any{"full_name": "Altı", "contract": "C-6",
		"loan": loan.Format(time.DateOnly), "poa_months": choices["6 ay"]}}).Body
	e.drain()
	e.must(201, "carol", "POST", items, map[string]any{"title": "Sürücü", "type": "driver", "parent": lease["key"],
		"fields": map[string]any{"full_name": "Sürücü"}})
	e.drain()
	d := docsOfName(e, "Sürücü")
	if len(d) != 1 {
		t.Fatalf("driver documents: %d", len(d))
	}
	f := d[0]["fields"].(map[string]any)
	if f["issue_date"] != e.wsToday("acme").Format(time.DateOnly) || f["valid_until"] != addMonthsTest(loan, 6).Format(time.DateOnly) {
		t.Fatalf("driver period %v – %v", f["issue_date"], f["valid_until"])
	}
}

// A customer who falls into the risk project with a document still in
// force: the linked risk entry gets a system comment saying until when,
// its project's members an in-app notification, once per end date; with
// no document in force nothing happens (ADR-0134).
func TestWarnDocumentsInForce(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	templateID, choices, done := monthsSetup(t, e)
	ctx := context.Background()
	today := e.wsToday("acme")
	loan := today.AddDate(0, 0, -3)
	e.must(201, "carol", "POST", items, map[string]any{"title": "Üç", "fields": map[string]any{"full_name": "Üç", "contract": "C-3",
		"loan": loan.Format(time.DateOnly), "poa_months": choices["3 ay"]}})
	e.must(201, "carol", "POST", items, map[string]any{"title": "Yox", "fields": map[string]any{"full_name": "Yox", "contract": "C-9"}})
	e.drain()

	// Only a document in force counts: sign the issued one (in production
	// the template signs directly, ADR-0103).
	if _, err := e.pool.Exec(ctx, `UPDATE items SET status_id = $1 WHERE project_id = (SELECT id FROM projects WHERE key = 'DOC')`, done); err != nil {
		t.Fatal(err)
	}
	e.must(201, "alice", "POST", projectsPath, map[string]any{"key": "RSK", "name": "Risk"})
	rsk := "/api/v1/workspaces/acme/projects/RSK/items"
	payItems := "/api/v1/workspaces/acme/projects/PAY/items"
	rules := "/api/v1/workspaces/acme/automations"
	// Validation: a template is required; only the documented triggers.
	if r := e.call("alice", "POST", rules, map[string]any{"name": "x", "trigger": "item.created", "conditions": []any{},
		"actions": []any{map[string]any{"type": "warn_documents", "template_id": templateID}}}); r.Status != 422 {
		t.Fatalf("item.created: %d %s", r.Status, r.Raw)
	}
	e.must(201, "alice", "POST", rules, map[string]any{"name": "Gecikmə → xəbərdarlıq", "trigger": "item.updated",
		"conditions": []any{
			map[string]any{"field": "project", "op": "eq", "value": "PAY"},
			map[string]any{"field": "changed", "op": "includes", "value": "fields.late_flag"},
		},
		"actions": []any{map[string]any{"type": "warn_documents", "template_id": templateID, "match": "contract", "project": "RSK"}}})
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "late_flag", "name": "late", "type": "boolean"})
	e.must(200, "alice", "PUT", bindPath("task", "late_flag"), map[string]any{"required": false})

	late := func(contract string) (string, string) {
		t.Helper()
		p := e.must(201, "carol", "POST", payItems, map[string]any{"title": contract, "fields": map[string]any{"contract": contract}}).Body
		r := e.must(201, "carol", "POST", rsk, map[string]any{"title": contract}).Body
		e.must(201, "carol", "POST", payItems+"/"+formatNumber(p["number"])+"/links", map[string]any{"type": "relates", "target": r["key"]})
		v := e.must(200, "carol", "GET", payItems+"/"+formatNumber(p["number"]), nil).Body["version"]
		e.must(200, "carol", "PATCH", payItems+"/"+formatNumber(p["number"]), map[string]any{"version": v, "fields": map[string]any{"late_flag": true}})
		e.drain()
		return formatNumber(p["number"]), formatNumber(r["number"])
	}
	payN, rskN := late("C-3")
	comments := e.must(200, "alice", "GET", rsk+"/"+rskN+"/comments", nil).Body["comments"].([]any)
	if len(comments) != 1 {
		t.Fatalf("risk entry comments: %v", comments)
	}
	c := comments[0].(map[string]any)
	until := addMonthsTest(loan, 3).Format("02.01.2006")
	if c["system"] != true || c["author"] != nil || !strings.Contains(c["body"].(string), until+" tarixinə qədər") {
		t.Fatalf("warning comment: %v (want until %s)", c, until)
	}
	found := false
	for _, k := range kinds(e.notes("carol", "")) {
		if strings.HasPrefix(k, "document_valid:RSK-") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no document_valid notification: %v", kinds(e.notes("carol", "")))
	}
	// Once per end date: ticking again writes nothing new.
	for _, val := range []bool{false, true} {
		v := e.must(200, "carol", "GET", payItems+"/"+payN, nil).Body["version"]
		e.must(200, "carol", "PATCH", payItems+"/"+payN, map[string]any{"version": v, "fields": map[string]any{"late_flag": val}})
	}
	e.drain()
	if n := len(e.must(200, "alice", "GET", rsk+"/"+rskN+"/comments", nil).Body["comments"].([]any)); n != 1 {
		t.Fatalf("repeated warning: %d comments", n)
	}
	// Nothing is revoked.
	var canceled int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM items i JOIN statuses s ON s.id = i.status_id JOIN projects p ON p.id = i.project_id
		WHERE p.key = 'DOC' AND s.category = 'canceled'`).Scan(&canceled); err != nil || canceled != 0 {
		t.Fatalf("revoked: %d %v", canceled, err)
	}
	// No document in force: no warning.
	_, rskNone := late("C-9")
	if n := len(e.must(200, "alice", "GET", rsk+"/"+rskNone+"/comments", nil).Body["comments"].([]any)); n != 0 {
		t.Fatalf("warning without a document: %d", n)
	}
}

// The expiry reminder of a document is not sent once a newer one of its
// series follows it, nor for a cancelled one (ADR-0134).
func TestExpiryReminderSkipsSuperseded(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	templateID, _, _ := monthsSetup(t, e)
	ctx := context.Background()
	e.must(200, "alice", "PATCH", "/api/v1/workspaces/acme", map[string]any{"overdue_digest_hour": 0})
	e.must(200, "alice", "PUT", "/api/v1/workspaces/acme/projects/DOC/rules", map[string]any{
		"reminders": []any{map[string]any{"field": "valid_until", "days": 40}}})
	// Two customers by hand: each gets a one-month document, ending within 40 days.
	for _, name := range []string{"Köhnə", "Tək"} {
		n := formatNumber(e.must(201, "carol", "POST", items, map[string]any{"title": name, "fields": map[string]any{"full_name": name}}).Body["number"])
		e.must(201, "carol", "POST", items+"/"+n+"/documents", map[string]any{"template_id": templateID})
		if name == "Köhnə" {
			// A newer one follows the first: only the newer is announced.
			e.must(201, "carol", "POST", items+"/"+n+"/documents", map[string]any{"template_id": templateID,
				"end": e.wsToday("acme").AddDate(0, 0, 20).Format(time.DateOnly)})
		}
	}
	e.drain()
	if _, err := e.st.EmitDateDueReminders(ctx); err != nil {
		t.Fatal(err)
	}
	e.drain()
	var got []string
	rows, err := e.pool.Query(ctx, `SELECT i.fields->>'full_name', i.fields->>'valid_until' FROM date_reminder_runs r JOIN items i ON i.id = r.item_id
		WHERE r.field_key = 'valid_until' ORDER BY 1, 2`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name, until string
		if err := rows.Scan(&name, &until); err != nil {
			t.Fatal(err)
		}
		got = append(got, name+" "+until)
	}
	want := []string{"Köhnə " + e.wsToday("acme").AddDate(0, 0, 20).Format(time.DateOnly)}
	if len(got) != 2 || got[0] != want[0] || !strings.HasPrefix(got[1], "Tək ") {
		t.Fatalf("announced: %v, want the newer Köhnə and Tək", got)
	}
}

// addMonthsTest mirrors the store's month arithmetic (clamped to the
// month's last day).
func addMonthsTest(d time.Time, months int) time.Time {
	first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, months, 0)
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(d.Day(), last), 0, 0, 0, 0, time.UTC)
}
