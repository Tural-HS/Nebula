package server

import (
	"context"
	"fmt"
	"net/url"
	"testing"
)

// An admin restores a document cancelled by mistake in a strict project
// (ADR-0140): it gets back its status, its number and its register entry,
// unless the number was given to another document since.
func TestRestoreCancelled(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, wf, _, _, _ := e.docSetup()
	kinds := e.registerSetup(wf)
	e.must(201, "alice", "POST", wfBase+"/"+wf["id"].(string)+"/statuses", map[string]any{"name": "Silindi", "category": "canceled"})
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
		e.must(200, "alice", "PATCH", projectsPath+"/"+key, map[string]any{"strict_cancel": true})
	}
	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri", "fields": map[string]any{"full_name": "Bir", "dl_number": "XX000001"}})
	issue := func() (string, map[string]any) {
		t.Helper()
		doc := e.must(201, "carol", "POST", items+"/1/documents", map[string]any{"template_id": templateID}).Body["item"].(map[string]any)
		return doc["key"].(string), doc
	}
	path := func(key string) string { return docItems + "/" + formatNumber(must64(t, key)) }
	cancel := func(key string) {
		t.Helper()
		d := e.must(200, "alice", "GET", path(key), nil).Body
		e.must(200, "alice", "PATCH", path(key), map[string]any{"version": d["version"], "status_id": canceled})
	}
	entry := func(key string) (int64, string, any) {
		t.Helper()
		var n int64
		var cat string
		var no any
		if err := e.pool.QueryRow(context.Background(), `SELECT s.number, st.category, s.fields->'reg_no' FROM document_issues d
			JOIN items di ON di.id = d.item_id JOIN projects dp ON dp.id = di.project_id
			JOIN item_links l ON l.target_id = d.item_id JOIN items s ON s.id = l.source_id JOIN statuses st ON st.id = s.status_id
			WHERE dp.key || '-' || di.number = $1`, key).Scan(&n, &cat, &no); err != nil {
			t.Fatal(err)
		}
		return n, cat, no
	}

	keyA, docA := issue()
	statusA := docA["status"].(map[string]any)["id"]
	cancel(keyA)
	if got := e.docNumberOf(keyA); got != "" {
		t.Fatalf("cancelled document keeps %q", got)
	}
	entryA, cat, _ := entry(keyA)
	if cat != "canceled" {
		t.Fatalf("entry not cancelled with its document: %s", cat)
	}

	// Members cannot restore; the entry is restored through its document.
	if r := e.call("carol", "POST", path(keyA)+"/restore-cancelled", nil); r.Status != 403 {
		t.Fatalf("member restores: %d", r.Status)
	}
	if r := e.call("alice", "POST", fmt.Sprintf("%s/%d/restore-cancelled", regItems, entryA), nil); r.Status != 409 || errCode(r) != "restore_document_first" {
		t.Fatalf("restore entry alone: %d %s", r.Status, r.Raw)
	}

	got := e.must(200, "alice", "POST", path(keyA)+"/restore-cancelled", nil).Body
	if got["status"].(map[string]any)["id"] != statusA {
		t.Fatalf("restored status %v, want %v", got["status"], statusA)
	}
	if got["doc_number"] != "1" || e.docNumberOf(keyA) != "1" {
		t.Fatalf("restored number %v / %q, want 1", got["doc_number"], e.docNumberOf(keyA))
	}
	if _, cat, no := entry(keyA); cat == "canceled" || no != 1.0 {
		t.Fatalf("entry after restore: %s %v", cat, no)
	}
	if c := e.count(`SELECT count(*) FROM field_number_pool`); c != 0 {
		t.Fatalf("restored number still pooled: %d", c)
	}
	if c := e.count(`SELECT count(*) FROM events WHERE action = 'item.restored'`); c != 2 {
		t.Fatalf("restore events: %d, want 2 (document and entry)", c)
	}
	// A live item is not restored, and the next document takes 2.
	if r := e.call("alice", "POST", path(keyA)+"/restore-cancelled", nil); r.Status != 409 || errCode(r) != "not_cancelled" {
		t.Fatalf("restore live: %d %s", r.Status, r.Raw)
	}
	keyB, _ := issue()
	if n := e.docNumberOf(keyB); n != "2" {
		t.Fatalf("next number %s, want 2", n)
	}

	// A number given again since cannot come back.
	cancel(keyB)
	keyC, _ := issue()
	if n := e.docNumberOf(keyC); n != "2" {
		t.Fatalf("freed number not reused: %s", n)
	}
	if r := e.call("alice", "POST", path(keyB)+"/restore-cancelled", nil); r.Status != 409 || errCode(r) != "restore_number_taken" {
		t.Fatalf("restore taken number: %d %s", r.Status, r.Raw)
	}
	if _, cat, _ := entry(keyB); cat != "canceled" {
		t.Fatalf("refused restore changed the entry: %s", cat)
	}

	// The table shows the document number as a column of its own.
	cols := e.must(200, "alice", "GET", docItems+"?q=", nil).Body["items"].([]any)
	seen := map[string]any{}
	for _, it := range cols {
		m := it.(map[string]any)
		seen[m["key"].(string)] = m["doc_number"]
	}
	if seen[keyA] != "1" || seen[keyC] != "2" {
		t.Fatalf("doc_number in the list: %v", seen)
	}
}

// Table search finds every word as typed so far, anywhere in the text,
// with Azerbaijani letters folded (ADR-0140).
func TestTableSearchPartialFolded(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	e.docSetup()
	e.must(201, "carol", "POST", items, map[string]any{"title": "Anar Əliyev"})
	e.must(201, "carol", "POST", items, map[string]any{"title": "Rəşad Quliyev", "description": "Bakı, Nəsimi"})
	e.must(201, "carol", "POST", items, map[string]any{"title": "Səbinə 50%_off"})
	find := func(q string) []string {
		t.Helper()
		var out []string
		for _, it := range e.must(200, "carol", "GET", items+"?q="+url.QueryEscape(q), nil).Body["items"].([]any) {
			out = append(out, it.(map[string]any)["title"].(string))
		}
		return out
	}
	for q, want := range map[string]int{
		"an": 1, "AN": 1, "eli": 1, "Əli": 1, "iyev": 2, "liyev an": 1, "nesimi": 1, "bakı": 1, "baki": 1,
		"sebine": 1, "50%": 1, "%": 1, "_": 1, "zz": 0, "anar zz": 0,
	} {
		if got := find(q); len(got) != want {
			t.Errorf("q=%q: %v, want %d", q, got, want)
		}
	}
}
