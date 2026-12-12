package server

// Auto-numbered fields and document registers (ADR-0107). Synthetic people,
// plates and numbers, as in documents_integration_test.go.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

const regItems = "/api/v1/workspaces/acme/projects/REG/items"

// registerSetup adds an outgoing-letters register: project REG (private,
// carol is not in it), type "outgoing" with an auto-numbered reg_no.
// It returns the choice ids of reg_kind by label.
func (e *attachEnv) registerSetup(wf map[string]any) map[string]string {
	e.t.Helper()
	if r := e.call("alice", "POST", fieldsPath, map[string]any{"key": "bad_no", "name": "x", "type": "text", "next_number": 1}); r.Status != 422 {
		e.t.Fatalf("auto-numbered text field: %d %s", r.Status, r.Raw)
	}
	f := e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "reg_no", "name": "G№", "type": "number", "next_number": 1}).Body
	if f["next_number"] != 1.0 {
		e.t.Fatalf("reg_no: %v", f)
	}
	for _, f := range []struct{ key, typ string }{{"reg_date", "date"}, {"reg_doc", "text"}, {"reg_summary", "text"}} {
		e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": f.key, "name": f.key, "type": f.typ})
	}
	kind := e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "reg_kind", "name": "Növ", "type": "select",
		"options": map[string]any{"choices": []map[string]any{{"label": "Etibarnamə"}, {"label": "Məktub"}}}}).Body
	choices := map[string]string{}
	for _, c := range kind["options"].(map[string]any)["choices"].([]any) {
		m := c.(map[string]any)
		choices[m["label"].(string)] = m["id"].(string)
	}
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/item-types", map[string]any{"key": "outgoing", "name": "Gedən", "workflow_id": wf["id"]})
	// reg_no is required: the server fills it, so it never blocks a create.
	for k, req := range map[string]bool{"reg_no": true, "reg_kind": true, "reg_date": false, "reg_doc": false, "reg_summary": false} {
		e.must(200, "alice", "PUT", bindPath("outgoing", k), map[string]any{"required": req})
	}
	e.must(201, "alice", "POST", projectsPath, map[string]any{"key": "REG", "name": "Reyestr", "visibility": "private"})
	return choices
}

func (e *attachEnv) regNumbers() []int {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT (i.fields->>'reg_no')::int FROM items i JOIN projects p ON p.id = i.project_id
		WHERE p.key = 'REG' AND i.deleted_at IS NULL ORDER BY 1`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var n int
		if err := rows.Scan(&n); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

func TestAutoNumberFields(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	_, wf, _, _, _ := e.docSetup()
	kinds := e.registerSetup(wf)
	letter := func(title string) map[string]any {
		return map[string]any{"title": title, "type": "outgoing", "fields": map[string]any{"reg_kind": kinds["Məktub"]}}
	}

	first := e.must(201, "alice", "POST", regItems, letter("Bank")).Body
	if first["fields"].(map[string]any)["reg_no"] != 1.0 {
		t.Fatalf("first letter: %v", first["fields"])
	}
	// Nobody writes the number: a value sent on create (a copied item) is
	// replaced, an edit may keep it but not change or clear it.
	sent := letter("Sığorta")
	sent["fields"].(map[string]any)["reg_no"] = 7
	if got := e.must(201, "alice", "POST", regItems, sent).Body["fields"].(map[string]any)["reg_no"]; got != 2.0 {
		t.Fatalf("number sent on create: %v", got)
	}
	version := first["version"]
	for _, v := range []any{9, nil} {
		if r := e.call("alice", "PATCH", regItems+"/1", map[string]any{"version": version, "fields": map[string]any{"reg_no": v}}); r.Status != 422 ||
			!strings.Contains(r.Raw, "numbered automatically") {
			t.Fatalf("number edited to %v: %d %s", v, r.Status, r.Raw)
		}
	}
	kept := e.must(200, "alice", "PATCH", regItems+"/1", map[string]any{"version": version, "title": "Bank (cavab)",
		"fields": map[string]any{"reg_no": 1}}).Body
	version = kept["version"]
	// The counter moves only above every number in use.
	if r := e.call("alice", "PATCH", fieldsPath+"/reg_no", map[string]any{"next_number": 1}); r.Status != 422 || !strings.Contains(r.Raw, "not cancelled (2)") {
		t.Fatalf("counter below the numbers in use: %d %s", r.Status, r.Raw)
	}
	if r := e.call("carol", "PATCH", fieldsPath+"/reg_no", map[string]any{"next_number": 50}); r.Status != 403 {
		t.Fatalf("member moves the counter: %d", r.Status)
	}
	e.must(200, "alice", "PATCH", fieldsPath+"/reg_no", map[string]any{"next_number": 100})
	if c := e.count(`SELECT count(*) FROM events WHERE action = 'field.updated' AND payload -> 'changes' ? 'next_number'`); c != 1 {
		t.Fatalf("counter change not audited: %d", c)
	}

	// Concurrent creates: each its own number, no gaps.
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() { e.must(201, "alice", "POST", regItems, letter(fmt.Sprintf("Məktub %d", i))) })
	}
	wg.Wait()
	want := []int{1, 2}
	for n := 100; n < 108; n++ {
		want = append(want, n)
	}
	if got := e.regNumbers(); !slices.Equal(got, want) {
		t.Fatalf("numbers: %v", got)
	}

	// An import numbers its rows in file order; a dry run takes nothing.
	csv := "Ad;Növ\nA;Məktub\nB;Məktub\n"
	mapping := map[string]any{"columns": []map[string]any{{"column": 0, "target": "title"}, {"column": 1, "target": "field.reg_kind"}},
		"default_type": "outgoing"}
	if r := e.env.upload("alice", "/api/v1/workspaces/acme/projects/REG/imports?dry_run=true", "r.csv", []byte(csv), "", mapping); r.Status != 200 {
		t.Fatalf("dry run: %d %s", r.Status, r.Raw)
	}
	if r := e.env.upload("alice", "/api/v1/workspaces/acme/projects/REG/imports", "r.csv", []byte(csv), "", mapping); r.Status != 200 && r.Status != 201 {
		t.Fatalf("import: %d %s", r.Status, r.Raw)
	}
	if c := e.count(`SELECT count(*) FROM items WHERE title = 'A' AND (fields->>'reg_no')::int = 108`); c != 1 {
		t.Fatalf("import numbers: %v", e.regNumbers())
	}
	if c := e.count(`SELECT count(*) FROM items WHERE title = 'B' AND (fields->>'reg_no')::int = 109`); c != 1 {
		t.Fatalf("import numbers: %v", e.regNumbers())
	}
	// Turning numbering off makes the field an ordinary one again.
	e.must(200, "alice", "PATCH", fieldsPath+"/reg_no", map[string]any{"next_number": nil})
	e.must(200, "alice", "PATCH", regItems+"/1", map[string]any{"version": version, "fields": map[string]any{"reg_no": 5}})
}

func TestDocumentRegister(t *testing.T) {
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50})
	cfg, wf, _, _, _ := e.docSetup()
	kinds := e.registerSetup(wf)
	tpl := testTemplate(t, numberedBody)
	cfg["number_prefix"] = "ETL-"
	cfg["output_name"] = "{{title | upper}} - {{doc_number}}"
	register := map[string]any{"project": "REG", "type_key": "outgoing", "number_field": "reg_no", "doc_number_field": "reg_doc",
		"date_field": "reg_date", "values": map[string]any{"reg_kind": kinds["Etibarnamə"]}, "fields": map[string]any{"reg_summary": "plate"}}
	withRegister := func(change func(r map[string]any)) map[string]any {
		out := map[string]any{}
		for k, v := range cfg {
			out[k] = v
		}
		r := map[string]any{}
		for k, v := range register {
			r[k] = v
		}
		if change != nil {
			change(r)
		}
		out["register"] = r
		return out
	}

	// A template without a register numbers from its own counter (ADR-0101).
	created := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", tpl)
	if created.Status != 201 {
		t.Fatalf("create: %d %s", created.Status, created.Raw)
	}
	templateID := created.Body["id"].(string)
	for i := 1; i <= 2; i++ {
		e.must(201, "carol", "POST", items, map[string]any{"title": fmt.Sprintf("Müştəri %d", i), "fields": map[string]any{
			"full_name": fmt.Sprintf("Soyad%d Ad", i), "dl_number": fmt.Sprintf("XX%06d", i), "plate": fmt.Sprintf("00-ZZ-%03d", i)}})
	}
	e.must(201, "carol", "POST", items+"/1/documents", map[string]any{"template_id": templateID})
	if got := e.docNumberOf("DOC-1"); got != "ETL-1" {
		t.Fatalf("before the register: %s", got)
	}

	// Bad registers are refused.
	for name, change := range map[string]func(r map[string]any){
		"unknown project":      func(r map[string]any) { r["project"] = "NOPE" },
		"documents' project":   func(r map[string]any) { r["project"] = "DOC" },
		"not auto-numbered":    func(r map[string]any) { r["number_field"] = "reg_doc" },
		"date into text":       func(r map[string]any) { r["date_field"] = "reg_doc" },
		"text into date":       func(r map[string]any) { r["fields"] = map[string]any{"reg_date": "plate"} },
		"not a document field": func(r map[string]any) { r["fields"] = map[string]any{"reg_summary": "nope"} },
		"field filled twice":   func(r map[string]any) { r["fields"] = map[string]any{"reg_doc": "plate"} },
		"number as a value":    func(r map[string]any) { r["values"] = map[string]any{"reg_kind": kinds["Etibarnamə"], "reg_no": 3} },
		"bad choice":           func(r map[string]any) { r["values"] = map[string]any{"reg_kind": "nope"} },
		"required unfilled":    func(r map[string]any) { delete(r, "values") },
	} {
		if r := e.call("alice", "PATCH", docTemplates+"/"+templateID, withRegister(change)); r.Status != 422 {
			t.Errorf("%s: %d %s", name, r.Status, r.Raw)
		}
	}

	// Letters 1 and 2 are typed in by hand; the counter then starts at 102.
	for _, title := range []string{"Bank", "Sığorta"} {
		e.must(201, "alice", "POST", regItems, map[string]any{"title": title, "type": "outgoing", "fields": map[string]any{"reg_kind": kinds["Məktub"]}})
	}
	e.must(200, "alice", "PATCH", fieldsPath+"/reg_no", map[string]any{"next_number": 102})
	if r := e.must(200, "alice", "PATCH", docTemplates+"/"+templateID, withRegister(nil)).Body; r["register"] == nil {
		t.Fatalf("register not saved: %v", r)
	}

	// The document issued before keeps ETL-1 and is registered as 102.
	var docID uuid.UUID
	if err := e.pool.QueryRow(context.Background(), `SELECT item_id FROM document_issues WHERE doc_number = 'ETL-1'`).Scan(&docID); err != nil {
		t.Fatal(err)
	}
	var ws uuid.UUID
	var tz string
	if err := e.pool.QueryRow(context.Background(), `SELECT id, timezone FROM workspaces WHERE slug = 'acme'`).Scan(&ws, &tz); err != nil {
		t.Fatal(err)
	}
	entry, created1, err := e.st.RegisterIssuedDocument(context.Background(), ws, docID)
	if err != nil || !created1 {
		t.Fatalf("backfill: %v %v", created1, err)
	}
	if entry.Fields["reg_no"] != 102.0 || entry.Fields["reg_doc"] != "ETL-1" || entry.Fields["reg_summary"] != "00-ZZ-001" ||
		entry.Fields["reg_kind"] != kinds["Etibarnamə"] || entry.Title != "Müştəri 1" {
		t.Fatalf("backfilled entry: %s %v", entry.Title, entry.Fields)
	}
	if again, created2, err := e.st.RegisterIssuedDocument(context.Background(), ws, docID); err != nil || created2 || again.ID != entry.ID {
		t.Fatalf("backfill re-run: %v %v", created2, err)
	}

	// A new document is numbered by the register: ETL-103 is entry 103,
	// though carol cannot see the register project.
	e.must(201, "carol", "POST", items+"/2/documents", map[string]any{"template_id": templateID})
	if got := e.docNumberOf("DOC-2"); got != "ETL-103" {
		t.Fatalf("registered document number: %s", got)
	}
	got := e.must(200, "alice", "GET", regItems+"/4", nil).Body
	fields := got["fields"].(map[string]any)
	today := time.Now().In(zone(t, tz)).Format(time.DateOnly)
	if fields["reg_no"] != 103.0 || fields["reg_doc"] != "ETL-103" || fields["reg_date"] != today || fields["reg_summary"] != "00-ZZ-002" ||
		got["title"] != "Müştəri 2" {
		t.Fatalf("entry: %v %v", got["title"], fields)
	}
	if r := e.call("carol", "GET", regItems+"/4", nil); r.Status != 404 && r.Status != 403 {
		t.Fatalf("carol sees the register: %d", r.Status)
	}
	if c := e.count(`SELECT count(*) FROM item_links l JOIN items s ON s.id = l.source_id JOIN items d ON d.id = l.target_id
		JOIN projects sp ON sp.id = s.project_id JOIN projects dp ON dp.id = d.project_id
		WHERE sp.key = 'REG' AND dp.key = 'DOC' AND l.type = 'relates'`); c != 2 {
		t.Fatalf("register links: %d", c)
	}

	// Letters and documents share the counter, also when issued at once.
	var wg sync.WaitGroup
	for i := range 5 {
		wg.Go(func() {
			if i%2 == 0 {
				e.must(201, "carol", "POST", items+"/1/documents", map[string]any{"template_id": templateID})
			} else {
				e.must(201, "alice", "POST", regItems, map[string]any{"title": "Məktub", "type": "outgoing", "fields": map[string]any{"reg_kind": kinds["Məktub"]}})
			}
		})
	}
	wg.Wait()
	want := []int{1, 2, 102, 103, 104, 105, 106, 107, 108}
	if got := e.regNumbers(); !slices.Equal(got, want) {
		t.Fatalf("register numbers: %v", got)
	}
	// Every registered document's number is its entry's number.
	if c := e.count(`SELECT count(*) FROM document_issues d
		JOIN item_links l ON l.target_id = d.item_id AND l.type = 'relates'
		JOIN items s ON s.id = l.source_id JOIN projects p ON p.id = s.project_id AND p.key = 'REG'
		WHERE d.doc_number <> 'ETL-1' AND d.doc_number <> 'ETL-' || (s.fields->>'reg_no')`); c != 0 {
		t.Fatalf("%d documents numbered apart from their entries", c)
	}
	// A renewal is a new document: a new entry.
	e.must(201, "carol", "POST", docItems+"/2/documents/renew", map[string]any{})
	if got := e.regNumbers(); got[len(got)-1] != 109 {
		t.Fatalf("renewal entry: %v", got)
	}

	// Restart (ADR-0108): the counter cannot go back while the entries
	// holding the numbers are live; once they are cancelled it can.
	if r := e.call("alice", "PATCH", fieldsPath+"/reg_no", map[string]any{"next_number": 102}); r.Status != 422 {
		t.Fatalf("restart over live entries: %d %s", r.Status, r.Raw)
	}
	e.must(201, "alice", "POST", wfBase+"/"+wf["id"].(string)+"/statuses", map[string]any{"name": "Ləğv edildi", "category": "canceled"})
	var canceled string
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM statuses WHERE workflow_id = $1 AND category = 'canceled'`,
		wf["id"]).Scan(&canceled); err != nil {
		t.Fatal(err)
	}
	var live []int
	if err := e.pool.QueryRow(context.Background(), `SELECT array_agg(i.number ORDER BY i.number) FROM items i
		JOIN projects p ON p.id = i.project_id AND p.key = 'REG' WHERE (i.fields->>'reg_no')::int >= 102`).Scan(&live); err != nil {
		t.Fatal(err)
	}
	for _, n := range live {
		path := fmt.Sprintf("%s/%d", regItems, n)
		v := e.must(200, "alice", "GET", path, nil).Body["version"]
		e.must(200, "alice", "PATCH", path, map[string]any{"version": v, "status_id": canceled})
	}
	if r := e.call("alice", "PATCH", fieldsPath+"/reg_no", map[string]any{"next_number": 2}); r.Status != 422 {
		t.Fatalf("restart over the live letter 2: %d %s", r.Status, r.Raw)
	}
	e.must(200, "alice", "PATCH", fieldsPath+"/reg_no", map[string]any{"next_number": 102})

	// ETL-102 is free: the next document takes it. The numbers after it
	// that belong to cancelled documents are skipped, so the document
	// number stays the entry's number.
	taken := map[int]bool{}
	rows, err := e.pool.Query(context.Background(), `SELECT substr(doc_number, 5)::int FROM document_issues WHERE doc_number LIKE 'ETL-1__'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n int
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		taken[n] = true
	}
	rows.Close()
	if taken[102] || !taken[103] {
		t.Fatalf("test assumes ETL-102 free and ETL-103 taken: %v", taken)
	}
	wantNext := 103
	for taken[wantNext] {
		wantNext++
	}
	for i, want := range []int{102, wantNext} {
		doc := e.must(201, "carol", "POST", items+"/2/documents", map[string]any{"template_id": templateID}).Body["item"].(map[string]any)
		key := doc["key"].(string)
		if got := e.docNumberOf(key); got != fmt.Sprintf("ETL-%d", want) {
			t.Fatalf("restart document %d: %s, want ETL-%d", i, got, want)
		}
		var regNo int
		var skipped []byte
		if err := e.pool.QueryRow(context.Background(), `SELECT (s.fields->>'reg_no')::int, ev.payload->'skipped_numbers'
			FROM document_issues d JOIN items di ON di.id = d.item_id
			JOIN item_links l ON l.target_id = d.item_id JOIN items s ON s.id = l.source_id
			JOIN events ev ON ev.entity_id = s.id AND ev.action = 'item.created'
			WHERE d.doc_number = $1`, fmt.Sprintf("ETL-%d", want)).Scan(&regNo, &skipped); err != nil {
			t.Fatal(err)
		}
		if regNo != want {
			t.Fatalf("entry of ETL-%d has number %d", want, regNo)
		}
		if i == 1 && !strings.HasPrefix(string(skipped), "[103") {
			t.Fatalf("skipped numbers not recorded: %s", skipped)
		}
	}

	// Without a prefix the document number is the register's number alone
	// ("№ 102" on paper, ADR-0109); a template without a register still
	// needs a prefix to print {{doc_number}}.
	plain := withRegister(nil)
	plain["number_prefix"] = ""
	e.must(200, "alice", "PATCH", docTemplates+"/"+templateID, plain)
	doc := e.must(201, "carol", "POST", items+"/2/documents", map[string]any{"template_id": templateID}).Body["item"].(map[string]any)
	var plainNo, plainReg string
	if err := e.pool.QueryRow(context.Background(), `SELECT d.doc_number, s.fields->>'reg_no' FROM document_issues d
		JOIN items di ON di.id = d.item_id JOIN projects dp ON dp.id = di.project_id
		JOIN item_links l ON l.target_id = d.item_id JOIN items s ON s.id = l.source_id
		WHERE dp.key || '-' || di.number = $1`, doc["key"]).Scan(&plainNo, &plainReg); err != nil {
		t.Fatal(err)
	}
	if plainNo != plainReg || strings.Contains(plainNo, "ETL") {
		t.Fatalf("plain number %q, register %q", plainNo, plainReg)
	}
	noRegister := map[string]any{}
	for k, v := range cfg {
		noRegister[k] = v
	}
	noRegister["number_prefix"] = ""
	if r := e.call("alice", "PATCH", docTemplates+"/"+templateID, noRegister); r.Status != 422 || errField(r) != "number_prefix" {
		t.Fatalf("no prefix, no register: %d %s", r.Status, r.Raw)
	}

	// A register that can no longer take entries stops the issue: no
	// document goes out unregistered.
	e.must(200, "alice", "PATCH", fieldsPath+"/reg_no", map[string]any{"next_number": nil})
	before := e.count(`SELECT count(*) FROM document_issues`)
	if r := e.call("carol", "POST", items+"/1/documents", map[string]any{"template_id": templateID}); r.Status != 422 || !strings.Contains(r.Raw, "register") {
		t.Fatalf("issue without a register counter: %d %s", r.Status, r.Raw)
	}
	if after := e.count(`SELECT count(*) FROM document_issues`); after != before {
		t.Fatalf("a document went out unregistered: %d -> %d", before, after)
	}
}

func zone(t *testing.T, tz string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(tz)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}
