package server

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// Strict cancel (ADR-0110): documents and their register entries are
// cancelled on their day only, never reopened or deleted; a cancelled
// document's number is given to the next one; non-admins do not see them.
func TestStrictCancel(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, wf, todo, _, _ := e.docSetup()
	kinds := e.registerSetup(wf)
	e.must(201, "alice", "POST", wfBase+"/"+wf["id"].(string)+"/statuses", map[string]any{"name": "Ləğv edildi", "category": "canceled"})
	var canceled string
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM statuses WHERE workflow_id = $1 AND category = 'canceled'`,
		wf["id"]).Scan(&canceled); err != nil {
		t.Fatal(err)
	}
	cfg["number_prefix"] = ""
	cfg["register"] = map[string]any{"project": "REG", "type_key": "outgoing", "number_field": "reg_no", "doc_number_field": "reg_doc",
		"date_field": "reg_date", "values": map[string]any{"reg_kind": kinds["Etibarnamə"]}}
	templateID := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", testTemplate(t, numberedBody)).Body["id"].(string)
	for _, key := range []string{"DOC", "REG"} {
		if p := e.must(200, "alice", "PATCH", projectsPath+"/"+key, map[string]any{"strict_cancel": true}).Body; p["strict_cancel"] != true {
			t.Fatalf("%s strict_cancel: %v", key, p)
		}
	}
	if r := e.call("carol", "PATCH", projectsPath+"/DOC", map[string]any{"strict_cancel": false}); r.Status != 403 {
		t.Fatalf("member changes strict_cancel: %d", r.Status)
	}
	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri", "fields": map[string]any{"full_name": "Bir", "dl_number": "XX000001"}})
	issue := func() (string, map[string]any) {
		t.Helper()
		doc := e.must(201, "carol", "POST", items+"/1/documents", map[string]any{"template_id": templateID}).Body["item"].(map[string]any)
		return doc["key"].(string), doc
	}
	keyA, _ := issue()
	keyB, docB := issue()
	keyC, docC := issue()
	if a, b, c := e.docNumberOf(keyA), e.docNumberOf(keyB), e.docNumberOf(keyC); a != "1" || b != "2" || c != "3" {
		t.Fatalf("numbers %s %s %s", a, b, c)
	}
	path := func(key string) string { return docItems + "/" + formatNumber(must64(t, key)) }

	// Deleting is refused, for admins too.
	if r := e.call("alice", "DELETE", path(keyA), nil); r.Status != 409 || errCode(r) != "strict_cancel_no_delete" {
		t.Fatalf("delete: %d %s", r.Status, r.Raw)
	}
	// A register entry follows its document: it is not cancelled alone.
	var entryA int64
	if err := e.pool.QueryRow(context.Background(), `SELECT s.number FROM document_issues d JOIN items di ON di.id = d.item_id
		JOIN projects dp ON dp.id = di.project_id JOIN item_links l ON l.target_id = d.item_id JOIN items s ON s.id = l.source_id
		WHERE dp.key || '-' || di.number = $1`, keyA).Scan(&entryA); err != nil {
		t.Fatal(err)
	}
	entry := e.must(200, "alice", "GET", fmt.Sprintf("%s/%d", regItems, entryA), nil).Body
	if r := e.call("alice", "PATCH", fmt.Sprintf("%s/%d", regItems, entryA), map[string]any{"version": entry["version"], "status_id": canceled}); r.Status != 409 || errCode(r) != "cancel_document_first" {
		t.Fatalf("cancel entry alone: %d %s", r.Status, r.Raw)
	}

	// Documents are removed from the last one (ADR-0146): B (2) not while C (3) is live.
	if r := e.call("carol", "PATCH", path(keyB), map[string]any{"version": docB["version"], "status_id": canceled}); r.Status != 409 || errCode(r) != "document_not_last" {
		t.Fatalf("cancel B before C: %d %s", r.Status, r.Raw)
	}
	// Cancelling C, then B, the same day frees 3 and 2 and cancels their entries.
	e.must(200, "carol", "PATCH", path(keyC), map[string]any{"version": docC["version"], "status_id": canceled})
	e.must(200, "carol", "PATCH", path(keyB), map[string]any{"version": docB["version"], "status_id": canceled})
	if got := e.docNumberOf(keyB); got != "" {
		t.Fatalf("cancelled document keeps %q", got)
	}
	if c := e.count(`SELECT count(*) FROM items i JOIN projects p ON p.id = i.project_id JOIN statuses s ON s.id = i.status_id
		WHERE p.key = 'REG' AND s.category = 'canceled' AND (i.fields->>'reg_no')::int = 2`); c != 1 {
		t.Fatalf("entry 2 not cancelled: %d", c)
	}
	keyD, _ := issue()
	keyE, _ := issue()
	if d, en := e.docNumberOf(keyD), e.docNumberOf(keyE); d != "2" || en != "3" {
		t.Fatalf("after cancel: %s %s, want 2 3", d, en)
	}
	// A hand-written letter also takes a freed number first.
	docE := e.must(200, "carol", "GET", path(keyE), nil).Body
	e.must(200, "carol", "PATCH", path(keyE), map[string]any{"version": docE["version"], "status_id": canceled})
	letter := e.must(201, "alice", "POST", regItems, map[string]any{"title": "Bank", "type": "outgoing", "fields": map[string]any{"reg_kind": kinds["Məktub"]}}).Body
	if no := letter["fields"].(map[string]any)["reg_no"]; no != 3.0 {
		t.Fatalf("letter number %v, want 3", no)
	}

	// Restarting the counter (ADR-0117) drops freed numbers at or above the
	// new start, so the numbers come in order: 2 (still freed), then 3, 4.
	e.must(200, "alice", "PATCH", fmt.Sprintf("%s/%d", regItems, splitKeyNumber(letter["key"].(string))), map[string]any{"version": letter["version"], "status_id": canceled})
	e.must(200, "alice", "PATCH", path(keyD), map[string]any{"version": e.must(200, "alice", "GET", path(keyD), nil).Body["version"], "status_id": canceled})
	var pooled int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM field_number_pool p JOIN field_definitions f ON f.id = p.field_id WHERE f.key = 'reg_no'`).Scan(&pooled); err != nil || pooled != 2 {
		t.Fatalf("pool before restart: %d %v, want 2", pooled, err)
	}
	if r := e.call("alice", "PATCH", fieldsPath+"/reg_no", map[string]any{"next_number": 1}); r.Status != 422 {
		t.Fatalf("restart below a live number: %d %s", r.Status, r.Raw)
	}
	e.must(200, "alice", "PATCH", fieldsPath+"/reg_no", map[string]any{"next_number": 3})
	for _, want := range []float64{2, 3, 4} {
		l := e.must(201, "alice", "POST", regItems, map[string]any{"title": "Bank", "type": "outgoing", "fields": map[string]any{"reg_kind": kinds["Məktub"]}}).Body
		if no := l["fields"].(map[string]any)["reg_no"]; no != want {
			t.Fatalf("after restart: letter number %v, want %v", no, want)
		}
	}
	var dropped string
	if err := e.pool.QueryRow(context.Background(), `SELECT payload->'changes'->>'number_pool_dropped' FROM events WHERE action = 'field.updated' ORDER BY occurred_at DESC LIMIT 1`).Scan(&dropped); err != nil || dropped != "[3]" {
		t.Fatalf("audit of dropped pool numbers: %q %v", dropped, err)
	}

	// Cancelled stays cancelled.
	docB = e.must(200, "alice", "GET", path(keyB), nil).Body
	if r := e.call("alice", "PATCH", path(keyB), map[string]any{"version": docB["version"], "status_id": todo}); r.Status != 409 || errCode(r) != "cancel_final" {
		t.Fatalf("reopen: %d %s", r.Status, r.Raw)
	}

	// Non-admins do not see cancelled items; admins do.
	if r := e.call("carol", "GET", path(keyB), nil); r.Status != 404 {
		t.Fatalf("member sees cancelled: %d", r.Status)
	}
	listed := func(user string, query ...string) map[string]bool {
		out := map[string]bool{}
		for _, it := range e.must(200, user, "GET", docItems+strings.Join(query, ""), nil).Body["items"].([]any) {
			out[it.(map[string]any)["key"].(string)] = true
		}
		return out
	}
	if l := listed("carol"); l[keyB] || !l[keyA] {
		t.Fatalf("member list: %v", l)
	}
	// Removed items are listed only in the admins' archive (ADR-0121).
	if l := listed("alice"); l[keyB] || !l[keyA] {
		t.Fatalf("admin list: %v", l)
	}
	if l := listed("alice", "?category=canceled"); !l[keyB] || l[keyA] {
		t.Fatalf("admin archive: %v", l)
	}
	if l := listed("carol", "?category=canceled"); len(l) != 0 {
		t.Fatalf("member archive: %v", l)
	}
	e.must(200, "alice", "GET", path(keyB), nil) // an admin still opens it
	for _, d := range e.must(200, "carol", "GET", items+"/1/documents", nil).Body["issued"].([]any) {
		if d.(map[string]any)["key"] == keyB {
			t.Fatal("member sees the cancelled document on the lease")
		}
	}

	// The next day it can no longer be cancelled, and it is not offered.
	if _, err := e.pool.Exec(context.Background(), `UPDATE items SET created_at = created_at - interval '1 day'
		WHERE id = (SELECT i.id FROM items i JOIN projects p ON p.id = i.project_id WHERE p.key || '-' || i.number = $1)`, keyA); err != nil {
		t.Fatal(err)
	}
	docA := e.must(200, "carol", "GET", path(keyA), nil).Body
	if r := e.call("carol", "PATCH", path(keyA), map[string]any{"version": docA["version"], "status_id": canceled}); r.Status != 409 || errCode(r) != "cancel_window" {
		t.Fatalf("cancel next day: %d %s", r.Status, r.Raw)
	}
	for _, s := range e.must(200, "carol", "GET", path(keyA)+"/transitions", nil).Body["statuses"].([]any) {
		if s.(map[string]any)["category"] == "canceled" {
			t.Fatal("cancel offered the next day")
		}
	}

	// A deleted document gives its number back (ADR-0121), so the number
	// can be given again after a restart.
	e.must(200, "alice", "PATCH", projectsPath+"/DOC", map[string]any{"strict_cancel": false})
	numA := e.docNumberOf(keyA)
	e.must(204, "alice", "DELETE", path(keyA), nil)
	var held int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM document_issues d JOIN document_templates t ON t.id = d.template_id
		WHERE d.doc_number = $1`, numA).Scan(&held); err != nil || held != 0 {
		t.Fatalf("deleted document keeps number %s: %d %v", numA, held, err)
	}
	var released string
	if err := e.pool.QueryRow(context.Background(), `SELECT payload->>'doc_number' FROM events WHERE action = 'document.number_released'
		AND payload->>'reason' = 'item_deleted'`).Scan(&released); err != nil || released != numA {
		t.Fatalf("release event: %q %v", released, err)
	}
}

func must64(t *testing.T, key string) any {
	t.Helper()
	k := splitKeyNumber(key)
	if k < 0 {
		t.Fatalf("bad key %q", key)
	}
	return float64(k)
}

func splitKeyNumber(key string) int64 {
	var p string
	var n int64
	for i := len(key) - 1; i >= 0; i-- {
		if key[i] == '-' {
			p = key[i+1:]
			break
		}
	}
	if _, err := fmt.Sscan(p, &n); err != nil {
		return -1
	}
	return n
}
