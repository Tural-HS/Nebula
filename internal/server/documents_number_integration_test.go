package server

// Sequential document numbers (ADR-0101) and the add-driver form fields.
// Synthetic people and numbers, as in documents_integration_test.go.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
)

const numberedBody = `<w:p><w:r><w:t xml:space="preserve">№ {{doc_number}}</w:t></w:r></w:p>` +
	`<w:p><w:r><w:t>{{field.full_name | upper}} / {{field.dl_number}} / {{field.plate}}</w:t></w:r></w:p>` +
	`<w:p><w:r><w:t>{{field.issue_date}} – {{field.valid_until}} ({{key}})</w:t></w:r></w:p>`

func TestDocumentNumbers(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, _, _, _, _ := e.docSetup()
	tpl := testTemplate(t, numberedBody)
	with := func(kv ...any) map[string]any {
		out := map[string]any{}
		for k, v := range cfg {
			out[k] = v
		}
		for i := 0; i < len(kv); i += 2 {
			out[kv[i].(string)] = kv[i+1]
		}
		return out
	}

	// {{doc_number}} without a prefix would stay blank on every document.
	if r := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", tpl); r.Status != 422 || !strings.Contains(r.Raw, "number_prefix") {
		t.Fatalf("doc_number without a prefix: %d %s", r.Status, r.Raw)
	}
	plain := testTemplate(t, poaBody)
	if r := e.sendTemplate("alice", "POST", docTemplates, with("output_name", "{{title}} {{doc_number}}"), "poa.docx", plain); r.Status != 422 ||
		!strings.Contains(r.Raw, "number_prefix") {
		t.Fatalf("doc_number in the output name without a prefix: %d %s", r.Status, r.Raw)
	}
	for _, bad := range []string{"ETL/", "{x}", strings.Repeat("A", 21)} {
		if r := e.sendTemplate("alice", "POST", docTemplates, with("number_prefix", bad), "poa.docx", tpl); r.Status != 422 {
			t.Errorf("prefix %q: %d %s", bad, r.Status, r.Raw)
		}
	}
	numbered := with("number_prefix", " ETL- ", "output_name", "{{title | upper}} - {{doc_number}}")
	created := e.sendTemplate("alice", "POST", docTemplates, numbered, "poa.docx", tpl)
	if created.Status != 201 || created.Body["number_prefix"] != "ETL-" || created.Body["next_number"] != 1.0 {
		t.Fatalf("create: %d %s", created.Status, created.Raw)
	}
	templateID := created.Body["id"].(string)
	// Two templates with one prefix would both give out ETL-1.
	if r := e.sendTemplate("alice", "POST", docTemplates, with("number_prefix", "etl-"), "poa.docx", tpl); r.Status != 422 ||
		!strings.Contains(r.Raw, "another template") {
		t.Fatalf("second template with the prefix: %d %s", r.Status, r.Raw)
	}
	// Taking the prefix away while the file shows the number is refused.
	if r := e.call("alice", "PATCH", docTemplates+"/"+templateID, with("number_prefix", "", "output_name", "")); r.Status != 422 {
		t.Fatalf("prefix removed: %d %s", r.Status, r.Raw)
	}

	// Leases issued at once: each document gets its own number, no gaps.
	const n = 12
	for i := 1; i <= n; i++ {
		e.must(201, "carol", "POST", items, map[string]any{"title": fmt.Sprintf("Müştəri %d", i), "fields": map[string]any{
			"full_name": fmt.Sprintf("Soyad%d Ad Ata oğlu", i), "dl_number": fmt.Sprintf("XX%06d", i), "plate": "00-ZZ-000"}})
	}
	var wg sync.WaitGroup
	errs := make(chan string, n)
	for i := 1; i <= n; i++ {
		wg.Go(func() {
			if r := e.call("carol", "POST", fmt.Sprintf("%s/%d/documents", items, i), map[string]any{"template_id": templateID}); r.Status != 201 {
				errs <- fmt.Sprintf("issue %d: %d %s", i, r.Status, r.Raw)
			}
		})
	}
	wg.Wait()
	close(errs)
	for msg := range errs {
		t.Error(msg)
	}
	got := e.docNumbers()
	want := make([]string, 0, n)
	for i := 1; i <= n; i++ {
		want = append(want, fmt.Sprintf("ETL-%d", i))
	}
	if !slices.Equal(sortedNumbers(got), want) {
		t.Fatalf("numbers: %v", got)
	}

	// The number is in the document and its file name, and a re-render keeps it.
	num := e.docNumberOf("DOC-1")
	r := e.must(201, "carol", "POST", docItems+"/1/documents/render", map[string]any{"signed": false}).Body
	if name := r["filename"].(string); !strings.HasSuffix(name, " - "+num+".docx") {
		t.Fatalf("file name: %q", name)
	}
	doc, _ := docxText(t, e.download("carol", docItems+"/1/attachments/"+r["id"].(string)+"/content").Body.Bytes())
	if !strings.Contains(doc, "№ "+num+"<") {
		t.Fatalf("document lacks %q:\n%s", num, doc)
	}
	e.must(201, "carol", "POST", docItems+"/1/documents/render", map[string]any{"signed": false})
	if again := e.docNumberOf("DOC-1"); again != num {
		t.Fatalf("re-render changed the number: %s -> %s", num, again)
	}
	panel := e.must(200, "carol", "GET", docItems+"/1/documents", nil).Body["document"].(map[string]any)
	if panel["doc_number"] != num {
		t.Fatalf("panel number: %v", panel)
	}

	// A renewal gets the next number; the renewed one keeps its own.
	renewed := e.must(201, "carol", "POST", docItems+"/1/documents/renew", map[string]any{}).Body["item"].(map[string]any)
	if got := e.docNumberOf(renewed["key"].(string)); got != fmt.Sprintf("ETL-%d", n+1) {
		t.Fatalf("renewal number: %s", got)
	}
	if e.docNumberOf("DOC-1") != num {
		t.Fatal("renewal changed the renewed document's number")
	}
	// A deleted document's number is not given again. Documents are
	// deleted from the last one (ADR-0146): the renewal.
	e.must(204, "carol", "DELETE", fmt.Sprintf("%s/%d", docItems, splitKeyNumber(renewed["key"].(string))), nil)
	next := e.must(201, "carol", "POST", items+"/1/documents", map[string]any{"template_id": templateID}).Body["item"].(map[string]any)
	if got := e.docNumberOf(next["key"].(string)); got != fmt.Sprintf("ETL-%d", n+2) {
		t.Fatalf("after a delete: %s", got)
	}
	// A new prefix numbers on from the same counter.
	e.must(200, "alice", "PATCH", docTemplates+"/"+templateID, with("number_prefix", "ETN-", "output_name", numbered["output_name"]))
	next = e.must(201, "carol", "POST", items+"/2/documents", map[string]any{"template_id": templateID}).Body["item"].(map[string]any)
	if got := e.docNumberOf(next["key"].(string)); got != fmt.Sprintf("ETN-%d", n+3) {
		t.Fatalf("after the prefix change: %s", got)
	}
	// Issue events record the number.
	if c := e.count(`SELECT count(*) FROM events WHERE action = 'document.issued' AND payload ->> 'doc_number' LIKE 'ET_-%'`); c != n+3 {
		t.Fatalf("issue events with a number: %d", c)
	}
}

func TestDocumentNumbersOff(t *testing.T) {
	// A template without a prefix numbers nothing and its counter stays.
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, _, _, _, _ := e.docSetup()
	created := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", testTemplate(t, poaBody))
	if created.Status != 201 {
		t.Fatalf("create: %d %s", created.Status, created.Raw)
	}
	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri Bir", "fields": map[string]any{"full_name": "X", "phone": "0501234567"}})
	e.must(201, "carol", "POST", items+"/1/documents", map[string]any{"template_id": created.Body["id"]})
	if got := e.docNumbers(); len(got) != 1 || got[0] != "" {
		t.Fatalf("numbers: %v", got)
	}
	if c := e.count(`SELECT next_number FROM document_templates`); c != 1 {
		t.Fatalf("counter moved: %d", c)
	}
}

func TestDriverFormFields(t *testing.T) {
	// The add-driver form asks for the holder fields the document prints: a
	// driver's phone is copied but not printed, so it is not asked, and a
	// driver without one gets a complete document.
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, _, _, _, _ := e.docSetup()
	cfg["number_prefix"] = "ETL-"
	created := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", testTemplate(t, numberedBody))
	if created.Status != 201 {
		t.Fatalf("create: %d %s", created.Status, created.Raw)
	}
	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri Bir", "fields": map[string]any{
		"full_name": "Soyad Ad Ata oğlu", "phone": "0501234567", "dl_number": "XX000001", "plate": "00-ZZ-000"}})
	e.must(201, "carol", "POST", items, map[string]any{"title": "Sürücü İki", "type": "driver", "parent": "ACME-1", "fields": map[string]any{
		"full_name": "Soyad İki Ata qızı", "dl_number": "XX000002"}})
	info := e.must(200, "carol", "GET", items+"/1/documents", nil).Body
	tpl := info["templates"].([]any)[0].(map[string]any)
	if fmt.Sprint(tpl["holder_form_fields"]) != "[full_name dl_number]" {
		t.Fatalf("holder form fields: %v", tpl["holder_form_fields"])
	}
	// The new-lease form asks the same of each additional driver.
	ht := e.must(200, "carol", "GET", "/api/v1/workspaces/acme/projects/ACME/document-holders", nil).Body["holder_types"].([]any)
	if len(ht) != 1 || fmt.Sprint(ht[0].(map[string]any)["form_fields"]) != "[full_name dl_number]" {
		t.Fatalf("holder types: %v", ht)
	}
	r := e.must(201, "carol", "POST", items+"/1/documents", map[string]any{"template_id": created.Body["id"], "holder": 2})
	if r.Body["draft"] == nil || r.Body["draft_error"] != nil {
		t.Fatalf("driver without a phone: %s", r.Raw)
	}
	if e.docNumberOf("DOC-1") != "ETL-1" {
		t.Fatalf("driver document number: %s", e.docNumberOf("DOC-1"))
	}
}

// docNumbers lists every issued document's number ("" when it has none).
func (e *attachEnv) docNumbers() []string {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT COALESCE(doc_number, '') FROM document_issues ORDER BY created_at`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// docNumberOf is the number of the document item with this key.
func (e *attachEnv) docNumberOf(key string) string {
	e.t.Helper()
	var s *string
	err := e.pool.QueryRow(context.Background(), `SELECT d.doc_number FROM document_issues d JOIN items i ON i.id = d.item_id
		JOIN projects p ON p.id = i.project_id WHERE p.key || '-' || i.number = $1`, key).Scan(&s)
	if err != nil {
		e.t.Fatalf("%s: %v", key, err)
	}
	if s == nil {
		return ""
	}
	return *s
}

// sortedNumbers orders "ETL-n" by n.
func sortedNumbers(in []string) []string {
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b string) int {
		var x, y int
		_, _ = fmt.Sscanf(a[strings.LastIndex(a, "-")+1:], "%d", &x)
		_, _ = fmt.Sscanf(b[strings.LastIndex(b, "-")+1:], "%d", &y)
		return x - y
	})
	return out
}
