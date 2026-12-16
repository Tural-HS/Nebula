package server

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/store"
)

// Payment undo (ADR-0135): a "paid" tick and everything it caused (the
// rules' edits, the monthly roll, the risk entry it deleted, the documents
// it issued, the late history it wrote) is undone as one operation from the
// payment journal. Synthetic people and numbers only.
func TestPaymentRevert(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, _, todo, inProgress, _ := e.docSetup()
	templateID := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", testTemplate(t, poaBody)).Body["id"].(string)
	e.dueCycleFields()
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "contract", "name": "Contract", "type": "text"})
	e.must(200, "alice", "PUT", bindPath("task", "contract"), map[string]any{"required": false})
	const ws = "/api/v1/workspaces/acme"
	for _, p := range []string{"PAY", "RSK"} {
		e.must(201, "alice", "POST", ws+"/projects", map[string]any{"key": p, "name": p})
	}
	const pay, rsk = ws + "/projects/PAY/items", ws + "/projects/RSK/items"
	e.must(200, "alice", "PUT", ws+"/projects/PAY/cycle", dueCycle(nil))
	ctx := context.Background()

	paidCond := func(paid bool) []any {
		op := "eq"
		if !paid {
			op = "neq"
		}
		return []any{
			map[string]any{"field": "project", "op": "eq", "value": "PAY"},
			map[string]any{"field": "changed", "op": "includes", "value": "fields.paid"},
			map[string]any{"field": "fields.paid", "op": op, "value": true},
		}
	}
	for _, r := range []map[string]any{
		{"name": "Paid → balance", "trigger": "item.updated", "conditions": paidCond(true),
			"actions": []any{map[string]any{"type": "set_field", "key": "balance", "value": nil}}},
		{"name": "Paid → status", "trigger": "item.updated", "conditions": paidCond(true),
			"actions": []any{map[string]any{"type": "set_status", "status_id": inProgress}}},
		{"name": "Paid → out of risk", "trigger": "item.updated", "conditions": paidCond(true),
			"actions": []any{map[string]any{"type": "delete_linked", "project": "RSK"}}},
		{"name": "Paid → POA", "trigger": "item.updated", "conditions": paidCond(true),
			"actions": []any{map[string]any{"type": "issue_document", "template_id": templateID, "match": "contract", "holders": "all"}}},
		// Unticked by hand: the balance comes back from the monthly amount.
		{"name": "Unpaid → balance", "trigger": "item.updated", "conditions": paidCond(false),
			"actions": []any{map[string]any{"type": "set_field", "key": "balance", "from": "monthly"}}},
		{"name": "Late → risk", "trigger": "item.late",
			"conditions": []any{map[string]any{"field": "project", "op": "eq", "value": "PAY"}},
			"actions":    []any{map[string]any{"type": "create_linked", "project": "RSK", "fields": []any{"contract"}}}},
	} {
		e.must(201, "alice", "POST", ws+"/automations", r)
	}

	today := e.today()
	thisMonth := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	lateDue := ymd(thisMonth.AddDate(0, -1, 4)) // the 5th of last month
	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri Bir", "fields": map[string]any{"full_name": "Bir", "contract": "C-1"}})
	card := e.must(201, "carol", "POST", pay, map[string]any{"title": "Müştəri Bir", "due_date": lateDue,
		"fields": map[string]any{"contract": "C-1", "loan_date": "2025-04-05", "monthly": 120, "balance": 40}}).Body
	cardID := card["id"].(string)
	get := func() map[string]any { return e.must(200, "carol", "GET", pay+"/1", nil).Body }
	patch := func(user string, body map[string]any) resp {
		t.Helper()
		body["version"] = get()["version"]
		return e.must(200, user, "PATCH", pay+"/1", body)
	}
	liveRisk := func() int {
		return e.count(`SELECT count(*) FROM items i JOIN projects p ON p.id = i.project_id WHERE p.key = 'RSK' AND i.deleted_at IS NULL`)
	}
	liveDocs := func() int {
		return e.count(`SELECT count(*) FROM items i JOIN projects p ON p.id = i.project_id JOIN statuses s ON s.id = i.status_id
			WHERE p.key = 'DOC' AND i.deleted_at IS NULL AND s.category <> 'canceled'`)
	}
	late := func(table string) int {
		return e.count(`SELECT count(*) FROM `+table+` WHERE item_id = $1::uuid AND due_date = $2::date`, cardID, lateDue)
	}

	// Late past the grace: in the risk project. Last month closed (the card is carried).
	if n, err := e.st.EmitLate(ctx, 100); err != nil || n != 1 {
		t.Fatalf("emit late: %d %v", n, err)
	}
	e.drain()
	if liveRisk() != 1 {
		t.Fatalf("risk entries: %d", liveRisk())
	}
	e.must(201, "alice", "POST", ws+"/projects/PAY/cycle/close", map[string]any{})

	t.Run("undo from the toast", func(t *testing.T) {
		r := patch("carol", map[string]any{"fields": map[string]any{"paid": true}})
		pmt, _ := r.Body["payment"].(map[string]any)
		if pmt == nil {
			t.Fatalf("no payment in the response: %s", r.Raw)
		}
		event := int64(pmt["event_id"].(float64))
		e.drain()
		// The monthly roll of a paid late card (ADR-0055), part of the payment.
		if n, err := e.st.EmitCycleDueDates(ctx, time.Now()); err != nil || n != 1 {
			t.Fatalf("roll: %d %v", n, err)
		}
		e.drain()
		it := get()
		f := it["fields"].(map[string]any)
		if it["due_date"] == lateDue || f["paid"] != nil || f["balance"] != 120.0 || it["status"].(map[string]any)["id"] != inProgress {
			t.Fatalf("after payment and roll: %v", it)
		}
		if liveRisk() != 0 || liveDocs() != 1 || late("item_late_periods") != 1 || late("item_late_marks") != 0 {
			t.Fatalf("payment effects: risk %d docs %d periods %d marks %d", liveRisk(), liveDocs(), late("item_late_periods"), late("item_late_marks"))
		}
		if n := e.count(`SELECT count(*) FROM item_payment_effects WHERE payment_event_id = $1`, event); n < 6 {
			t.Fatalf("journal effects: %d", n)
		}

		undo := ws + "/projects/PAY/items/1/payments/" + itoa(event) + "/undo"
		if r := e.call("bob", "POST", undo, nil); r.Status != 403 {
			t.Fatalf("guest: %d", r.Status)
		}
		if r := e.call("eve", "POST", undo, nil); r.Status != 403 {
			t.Fatalf("another member: %d %s", r.Status, r.Raw)
		}
		if r := e.call("carol", "POST", ws+"/projects/RSK/items/1/payments/"+itoa(event)+"/undo", nil); r.Status != 404 {
			t.Fatalf("other item: %d", r.Status)
		}
		// Undone 55 s after the tick, after the roll (~30 s): inside the minute.
		if _, err := e.pool.Exec(ctx, `UPDATE item_payments SET created_at = now() - interval '55 seconds' WHERE event_id = $1`, event); err != nil {
			t.Fatal(err)
		}
		out := e.must(200, "carol", "POST", undo, nil).Body
		if rs := out["restored"].([]any); len(rs) != 1 || rs[0] != "RSK-1" {
			t.Fatalf("restored: %v", out)
		}
		if cd := out["cancelled_documents"].([]any); len(cd) != 1 {
			t.Fatalf("cancelled documents: %v", out)
		}
		it = get()
		f = it["fields"].(map[string]any)
		if it["due_date"] != lateDue || f["paid"] != nil || f["balance"] != 40.0 || it["status"].(map[string]any)["id"] != todo {
			t.Fatalf("after undo: %v", it)
		}
		if liveRisk() != 1 || liveDocs() != 0 || late("item_late_periods") != 0 || late("item_late_marks") != 1 || late("item_paid_marks") != 0 {
			t.Fatalf("undo effects: risk %d docs %d periods %d marks %d paid %d", liveRisk(), liveDocs(), late("item_late_periods"),
				late("item_late_marks"), late("item_paid_marks"))
		}
		if n := e.count(`SELECT count(*) FROM item_links l JOIN items s ON s.id = l.source_id JOIN items d ON d.id = l.target_id
			WHERE (s.id = $1::uuid OR d.id = $1::uuid) AND l.type = 'relates'`, cardID); n != 1 {
			t.Fatalf("risk link: %d", n)
		}
		if n := e.count(`SELECT count(*) FROM document_issues WHERE doc_number IS NOT NULL`); n != 0 {
			t.Fatalf("document numbers kept: %d", n)
		}
		// No rule runs on the revert's writes; nothing new is queued.
		var revEvent int64
		if err := e.pool.QueryRow(ctx, `SELECT revert_event_id FROM item_payments WHERE event_id = $1`, event).Scan(&revEvent); err != nil {
			t.Fatal(err)
		}
		e.drain()
		if n := e.countEvents(`id > $1 AND source = 'automation'`, revEvent); n != 0 {
			t.Fatalf("rules ran after the revert: %d", n)
		}
		if n := e.countEvents(`action = 'item.updated' AND payload ? 'payment_revert'`); n < 1 {
			t.Fatalf("revert edits not marked: %d", n)
		}
		if n := e.countEvents(`action = 'item.payment_reverted'`); n != 1 {
			t.Fatalf("revert events: %d", n)
		}
		// Idempotent.
		if again := e.must(200, "carol", "POST", undo, nil).Body; again["already_reverted"] != true {
			t.Fatalf("again: %v", again)
		}
		if n := e.countEvents(`action = 'item.payment_reverted'`); n != 1 {
			t.Fatalf("revert events after a repeat: %d", n)
		}
	})

	t.Run("reverted before the rules ran", func(t *testing.T) {
		patch("carol", map[string]any{"fields": map[string]any{"paid": true}})
		last := e.must(200, "alice", "GET", ws+"/projects/PAY/items/1/payments/last", nil).Body
		if last["revertible"] != true {
			t.Fatalf("last: %v", last)
		}
		if r := e.call("carol", "GET", ws+"/projects/PAY/items/1/payments/last", nil); r.Status != 403 {
			t.Fatalf("member reads last: %d", r.Status)
		}
		e.must(200, "alice", "POST", ws+"/projects/PAY/items/1/payments/last/revert", nil)
		e.drain()
		it := get()
		if f := it["fields"].(map[string]any); f["paid"] != nil || f["balance"] != 40.0 || it["status"].(map[string]any)["id"] != todo {
			t.Fatalf("after an early revert: %v", it)
		}
		if liveRisk() != 1 || liveDocs() != 0 {
			t.Fatalf("rules acted for a reverted payment: risk %d docs %d", liveRisk(), liveDocs())
		}
		if r := e.call("alice", "GET", ws+"/projects/PAY/items/1/payments/last", nil); r.Status != 404 {
			t.Fatalf("last after revert: %d", r.Status)
		}
	})

	t.Run("windows and order", func(t *testing.T) {
		e.must(200, "alice", "PATCH", ws+"/projects/DOC", map[string]any{"strict_cancel": true})
		first := int64(patch("carol", map[string]any{"fields": map[string]any{"paid": true}}).Body["payment"].(map[string]any)["event_id"].(float64))
		e.drain()
		undo := ws + "/projects/PAY/items/1/payments/" + itoa(first) + "/undo"
		// The toast's minute (ADR-0135): still open at 55 s, closed at 75 s.
		if store.PaymentUndoWindow < time.Minute || store.PaymentUndoWindow > 75*time.Second {
			t.Fatalf("undo window: %s", store.PaymentUndoWindow)
		}
		if _, err := e.pool.Exec(ctx, `UPDATE item_payments SET created_at = now() - interval '75 seconds' WHERE event_id = $1`, first); err != nil {
			t.Fatal(err)
		}
		if r := e.call("carol", "POST", undo, nil); r.Status != 409 || errCode(r) != "payment_undo_expired" {
			t.Fatalf("late undo: %d %s", r.Status, r.Raw)
		}
		if _, err := e.pool.Exec(ctx, `UPDATE item_payments SET paid_on = paid_on - 1 WHERE event_id = $1`, first); err != nil {
			t.Fatal(err)
		}
		if r := e.call("alice", "POST", undo, nil); r.Status != 409 || errCode(r) != "payment_revert_window" {
			t.Fatalf("another day: %d %s", r.Status, r.Raw)
		}
		if _, err := e.pool.Exec(ctx, `UPDATE item_payments SET paid_on = paid_on + 1 WHERE event_id = $1`, first); err != nil {
			t.Fatal(err)
		}
		// Unticked by hand and ticked again: two payments; the older one waits.
		patch("carol", map[string]any{"fields": map[string]any{"paid": nil}})
		e.drain()
		second := int64(patch("carol", map[string]any{"fields": map[string]any{"paid": true}}).Body["payment"].(map[string]any)["event_id"].(float64))
		e.drain()
		if r := e.call("alice", "POST", undo, nil); r.Status != 409 || errCode(r) != "payment_not_last" {
			t.Fatalf("older first: %d %s", r.Status, r.Raw)
		}
		out := e.must(200, "alice", "POST", ws+"/projects/PAY/items/1/payments/last/revert", nil).Body
		if out["payment_event_id"] != float64(second) {
			t.Fatalf("last revert: %v", out)
		}
		// The same month's document was issued once, by the first payment.
		if cd := out["cancelled_documents"].([]any); len(cd) != 0 {
			t.Fatalf("second payment's documents: %v", out)
		}
		out = e.must(200, "alice", "POST", undo, nil).Body
		// A strict document project cancels the document (its number is freed).
		if cd := out["cancelled_documents"].([]any); out["payment_event_id"] != float64(first) || len(cd) != 1 {
			t.Fatalf("first revert: %v", out)
		}
		it := get()
		if f := it["fields"].(map[string]any); f["paid"] != nil || f["balance"] != 40.0 || it["due_date"] != lateDue || it["status"].(map[string]any)["id"] != todo {
			t.Fatalf("after both: %v", it)
		}
		if liveRisk() != 1 || liveDocs() != 0 || late("item_late_periods") != 0 || late("item_late_marks") != 1 || late("item_paid_marks") != 0 {
			t.Fatalf("after both: risk %d docs %d periods %d marks %d paid %d", liveRisk(), liveDocs(), late("item_late_periods"),
				late("item_late_marks"), late("item_paid_marks"))
		}
		if n := e.count(`SELECT count(*) FROM items i JOIN projects p ON p.id = i.project_id JOIN statuses s ON s.id = i.status_id
			WHERE p.key = 'DOC' AND s.category = 'canceled'`); n != 1 {
			t.Fatalf("cancelled documents: %d", n)
		}
	})

	t.Run("late history correction", func(t *testing.T) {
		var wsID, itemID uuid.UUID
		if err := e.pool.QueryRow(ctx, `SELECT workspace_id, id FROM items WHERE id = $1::uuid`, cardID).Scan(&wsID, &itemID); err != nil {
			t.Fatal(err)
		}
		other := ymd(thisMonth)
		if _, err := e.pool.Exec(ctx, `
			WITH a AS (INSERT INTO item_late_periods (workspace_id, item_id, due_date, days_late) VALUES ($1, $2, $3::date, 45), ($1, $2, $4::date, 15)),
			     b AS (INSERT INTO item_paid_marks (workspace_id, item_id, due_date, paid_on) VALUES ($1, $2, $3::date, $4::date), ($1, $2, $4::date, $4::date)),
			     c AS (DELETE FROM item_late_marks WHERE item_id = $2)
			INSERT INTO item_late_marks (workspace_id, item_id, due_date) VALUES ($1, $2, $4::date)`, wsID, itemID, lateDue, other); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-time.Hour)
		c := store.LateHistoryCorrection{WorkspaceID: wsID, ItemID: itemID, RemovePeriods: []string{lateDue, other},
			RemovePaidMarks: []string{lateDue, other}, RemoveLateMarks: []string{other}, AddLateMark: &lateDue, AddLateMarkAt: &at,
			Reason: "test", DryRun: true}
		before, after, err := e.st.CorrectLateHistory(ctx, c)
		if err != nil || len(before.Periods) != 2 || len(after.Periods) != 0 || len(after.LateMarks) != 1 || after.LateMarks[0] != lateDue {
			t.Fatalf("dry run: %v %v %v", before, after, err)
		}
		if late("item_late_periods") != 1 {
			t.Fatal("dry run wrote")
		}
		c.DryRun = false
		if _, _, err := e.st.CorrectLateHistory(ctx, c); err != nil {
			t.Fatal(err)
		}
		if late("item_late_periods") != 0 || late("item_paid_marks") != 0 || late("item_late_marks") != 1 {
			t.Fatal("correction not applied")
		}
		if n := e.countEvents(`action = 'item.late_history_corrected' AND entity_id = $1::uuid`, cardID); n != 1 {
			t.Fatalf("correction events: %d", n)
		}
		// A pre-journal payment's cancelled document still holds its
		// auto-issue key: released, so the genuine payment issues it again.
		var docID, cancelled uuid.UUID
		if err := e.pool.QueryRow(ctx, `SELECT i.id, i.status_id FROM items i JOIN projects p ON p.id = i.project_id
			JOIN statuses s ON s.id = i.status_id WHERE p.key = 'DOC' AND s.category = 'canceled' LIMIT 1`).Scan(&docID, &cancelled); err != nil {
			t.Fatal(err)
		}
		key := templateID + ":" + cardID + ":" + lateDue + ":x:-"
		if _, err := e.pool.Exec(ctx, `UPDATE document_issues SET auto_key = $2 WHERE item_id = $1`, docID, key); err != nil {
			t.Fatal(err)
		}
		rel := store.LateHistoryCorrection{WorkspaceID: wsID, ItemID: itemID, ReleaseAutoIssuePeriods: []string{lateDue}, Reason: "test"}
		if _, err := e.pool.Exec(ctx, `UPDATE items SET status_id = $2 WHERE id = $1`, docID, todo); err != nil {
			t.Fatal(err)
		}
		var conflict *store.ConflictError
		if _, _, err := e.st.CorrectLateHistory(ctx, rel); !errors.As(err, &conflict) || conflict.Code != "document_live" {
			t.Fatalf("live document released: %v", err)
		}
		if _, err := e.pool.Exec(ctx, `UPDATE items SET status_id = $2 WHERE id = $1`, docID, cancelled); err != nil {
			t.Fatal(err)
		}
		before, after, err = e.st.CorrectLateHistory(ctx, rel)
		if err != nil || len(before.AutoIssueKeys) != 1 || len(after.AutoIssueKeys) != 0 {
			t.Fatalf("release: %v %v %v", before, after, err)
		}
		if n := e.count(`SELECT count(*) FROM document_issues WHERE auto_key IS NOT NULL`); n != 0 {
			t.Fatalf("keys kept: %d", n)
		}

		c.RemovePeriods = []string{"2026-13-01"}
		if _, _, err := e.st.CorrectLateHistory(ctx, c); err == nil {
			t.Fatal("bad date accepted")
		}
	})
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
