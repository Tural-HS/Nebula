package server

import (
	"fmt"
	"testing"
	"time"
)

// Documents follow the payment schedule (ADR-0106): an installment paid
// early or late gives the document of its own due date, a contract's first
// document starts on the loan date, and one issued by hand matches them.
func TestDocumentsFollowPaymentSchedule(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, _, _, _, _ := e.docSetup()
	templateID := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", testTemplate(t, poaBody)).Body["id"].(string)
	for _, f := range []struct{ key, typ string }{{"contract", "text"}, {"paid", "boolean"}, {"loan", "date"}} {
		e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": f.key, "name": f.key, "type": f.typ})
		e.must(200, "alice", "PUT", bindPath("task", f.key), map[string]any{"required": false})
	}
	e.must(201, "alice", "POST", projectsPath, map[string]any{"key": "PAY", "name": "Payments"})
	payItems := "/api/v1/workspaces/acme/projects/PAY/items"
	rules := "/api/v1/workspaces/acme/automations"
	today := e.wsToday("acme")
	day := func(d time.Time) string { return d.Format(time.DateOnly) }

	// start_from must be due_date or a date field.
	bad := map[string]any{"name": "Bad", "trigger": "item.created", "conditions": []any{},
		"actions": []any{map[string]any{"type": "issue_document", "template_id": templateID, "start_from": "contract"}}}
	if r := e.call("alice", "POST", rules, bad); r.Status != 422 || errField(r) != "actions[0].start_from" {
		t.Fatalf("text start_from: %d %s", r.Status, r.Raw)
	}

	// A new contract's first document starts on its loan date, moved to the
	// month that still covers today.
	e.must(201, "alice", "POST", rules, map[string]any{"name": "Yeni müqavilə", "trigger": "item.created",
		"conditions": []any{map[string]any{"field": "project", "op": "eq", "value": "ACME"}, map[string]any{"field": "fields.loan", "op": "is_not_empty"}},
		"actions":    []any{map[string]any{"type": "issue_document", "template_id": templateID, "start_from": "loan"}}})
	loan := today.AddDate(-1, 0, -3) // a year and three days ago
	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri Bir", "fields": map[string]any{"full_name": "Bir", "contract": "C-1", "loan": day(loan)}})
	e.drain()
	docsOf := func(name string) []map[string]any {
		var out []map[string]any
		for _, it := range e.must(200, "alice", "GET", docItems, nil).Body["items"].([]any) {
			d := it.(map[string]any)
			if d["fields"].(map[string]any)["full_name"] == name {
				out = append(out, d["fields"].(map[string]any))
			}
		}
		return out
	}
	first := docsOf("Bir")
	if len(first) != 1 {
		t.Fatalf("new contract documents: %v", first)
	}
	end, _ := time.Parse(time.DateOnly, first[0]["valid_until"].(string))
	if first[0]["issue_date"] != day(today) || end.Before(today) || (end.Day() != loan.Day() && end.Day() < 28) {
		t.Fatalf("new contract period %v – %v (loan %s, today %s)", first[0]["issue_date"], end, day(loan), day(today))
	}

	// Paying an installment: the document runs from its due date for a
	// month, whether paid early, late or very late.
	e.must(201, "alice", "POST", rules, map[string]any{"name": "Ödəniş", "trigger": "item.updated",
		"conditions": []any{
			map[string]any{"field": "project", "op": "eq", "value": "PAY"},
			map[string]any{"field": "changed", "op": "includes", "value": "fields.paid"},
			map[string]any{"field": "fields.paid", "op": "eq", "value": true},
		},
		"actions": []any{map[string]any{"type": "issue_document", "template_id": templateID, "match": "contract", "start_from": "due_date", "start_on": "paid"}}})
	pay := func(name, contract string, due time.Time) map[string]any {
		t.Helper()
		e.must(201, "carol", "POST", items, map[string]any{"title": name, "fields": map[string]any{"full_name": name, "contract": contract}})
		e.drain()
		body := e.must(201, "carol", "POST", payItems, map[string]any{"title": name, "due_date": day(due), "fields": map[string]any{"contract": contract}}).Body
		e.must(200, "carol", "PATCH", payItems+"/"+formatNumber(body["number"]), map[string]any{"version": body["version"], "fields": map[string]any{"paid": true}})
		e.drain()
		var got map[string]any
		for _, f := range docsOf(name) {
			if got == nil || f["valid_until"].(string) > got["valid_until"].(string) {
				got = f
			}
		}
		if got == nil {
			t.Fatalf("%s: no document", name)
		}
		return got
	}
	for _, c := range []struct {
		name, contract string
		due            time.Time
	}{
		{"Tez", "C-2", today.AddDate(0, 0, 7)},  // paid a week early
		{"Gec", "C-3", today.AddDate(0, 0, -5)}, // paid five days late
	} {
		f := pay(c.name, c.contract, c.due)
		if f["issue_date"] != day(today) || f["valid_until"] != day(monthLater(c.due)) {
			t.Errorf("%s: %v – %v, want %s – %s", c.name, f["issue_date"], f["valid_until"], day(c.due), day(monthLater(c.due)))
		}
	}
	// Two months late: the period that covers today, on the same day of month.
	old := today.AddDate(0, 0, -70)
	f := pay("Çox gec", "C-4", old)
	u, _ := time.Parse(time.DateOnly, f["valid_until"].(string))
	if f["issue_date"] != day(today) || u.Before(today) || (u.Day() != old.Day() && u.Day() < 28) {
		t.Errorf("very late: %v – %v (due %s, today %s)", f["issue_date"], u, day(old), day(today))
	}

	// By hand: the last paid installment's period, not today.
	n := formatNumber(e.must(201, "carol", "POST", items, map[string]any{"title": "Əl", "fields": map[string]any{"full_name": "Əl", "contract": "C-5"}}).Body["number"])
	e.drain()
	due := today.AddDate(0, 0, 3)
	unpaid := today.AddDate(0, 1, 3) // next month's, not paid: ignored
	e.must(201, "carol", "POST", payItems, map[string]any{"title": "Əl", "due_date": day(due), "fields": map[string]any{"contract": "C-5", "paid": true}})
	e.must(201, "carol", "POST", payItems, map[string]any{"title": "Əl", "due_date": day(unpaid), "fields": map[string]any{"contract": "C-5"}})
	e.drain()
	got := e.must(201, "carol", "POST", items+"/"+n+"/documents", map[string]any{"template_id": templateID}).Body["item"].(map[string]any)["fields"].(map[string]any)
	if got["issue_date"] != day(today) || got["valid_until"] != day(monthLater(due)) {
		t.Fatalf("by hand: %v – %v, want %s", got["issue_date"], got["valid_until"], day(due))
	}

	// By hand on the payment day, this month not paid yet: through the next
	// payment day, not a document that ends today.
	n = formatNumber(e.must(201, "carol", "POST", items, map[string]any{"title": "Bu gün", "fields": map[string]any{"full_name": "Bu gün", "contract": "C-6"}}).Body["number"])
	e.drain()
	for back := 28; back <= 31; back++ { // no such day before, e.g., 31 March
		if last := today.AddDate(0, 0, -back); monthLater(last).Equal(today) {
			e.must(201, "carol", "POST", payItems, map[string]any{"title": "Bu gün", "due_date": day(last), "fields": map[string]any{"contract": "C-6", "paid": true}})
			break
		}
	}
	e.must(201, "carol", "POST", payItems, map[string]any{"title": "Bu gün", "due_date": day(today), "fields": map[string]any{"contract": "C-6"}})
	e.drain()
	got = e.must(201, "carol", "POST", items+"/"+n+"/documents", map[string]any{"template_id": templateID}).Body["item"].(map[string]any)["fields"].(map[string]any)
	if got["issue_date"] != day(today) || got["valid_until"] != day(monthLater(today)) {
		t.Fatalf("by hand on the payment day: %v – %v, want until %s", got["issue_date"], got["valid_until"], day(monthLater(today)))
	}
}

// formatNumber prints a JSON item number for a URL.
func formatNumber(v any) string { return fmt.Sprint(int64(v.(float64))) }
