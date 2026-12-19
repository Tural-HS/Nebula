package server

// Document templates (ADR-0092). Synthetic people: alice owner, bob guest,
// carol member (prepares documents), eve member outside the private
// document project, erin member (approves). Names and numbers are made up.

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tural-HS/Nebula/internal/pdfconv"
)

const (
	docTemplates = "/api/v1/workspaces/acme/document-templates"
	docItems     = "/api/v1/workspaces/acme/projects/DOC/items"
	sigBytes     = "FAKE-SIGNATURE-JPEG"
)

// testTemplate is a minimal .docx with placeholders and one signature image.
func testTemplate(t *testing.T, body string) []byte {
	t.Helper()
	doc := `<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="w" xmlns:r="r" xmlns:wp="wp" xmlns:a="a"><w:body>` + body +
		`<w:p><w:r><w:drawing><wp:anchor><wp:docPr id="1" name="Imza" descr="nebula:signature"/><a:blip r:embed="rId9"/></wp:anchor></w:drawing></w:r></w:p>` +
		`</w:body></w:document>`
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range map[string]string{
		"[Content_Types].xml":          `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml":            doc,
		"word/_rels/document.xml.rels": `<Relationships><Relationship Id="rId9" Target="media/image1.jpg"/></Relationships>`,
		"word/media/image1.jpg":        sigBytes,
	} {
		w, _ := zw.Create(name)
		_, _ = io.WriteString(w, content)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const poaBody = `<w:p><w:r><w:t xml:space="preserve">№ KOD </w:t></w:r><w:r><w:t>{{field.phone | phone_local}}</w:t></w:r></w:p>` +
	`<w:p><w:r><w:t>{{field.full_name | upper}} / {{field.dl_number}} / {{field.plate}}</w:t></w:r></w:p>` +
	`<w:p><w:r><w:t>{{field.issue_date}} – {{field.valid_until}} ({{key}})</w:t></w:r></w:p>`

func (e *attachEnv) sendTemplate(token, method, path string, config map[string]any, name string, data []byte) resp {
	e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if config != nil {
		b, _ := json.Marshal(config)
		_ = mw.WriteField("config", string(b))
	}
	hdr := textproto.MIMEHeader{}
	hdr.Set("Content-Disposition", `form-data; name="file"; filename="`+name+`"`)
	hdr.Set("Content-Type", "application/octet-stream")
	pw, _ := mw.CreatePart(hdr)
	_, _ = pw.Write(data)
	_ = mw.Close()
	req := httptest.NewRequestWithContext(e.t.Context(), method, path, &buf)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	r := resp{Status: rec.Code, Raw: rec.Body.String()}
	_ = json.Unmarshal(rec.Body.Bytes(), &r.Body)
	return r
}

// docxText returns word/document.xml and the signature image of a download.
func docxText(t *testing.T, b []byte) (doc, sig string) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	for _, f := range zr.File {
		rc, _ := f.Open()
		body, _ := io.ReadAll(rc)
		_ = rc.Close()
		switch f.Name {
		case "word/document.xml":
			doc = string(body)
		case "word/media/image1.jpg":
			sig = string(body)
		}
	}
	return doc, sig
}

func (e *attachEnv) docSetup() (cfg, wf map[string]any, todo, inProgress, done string) {
	e.t.Helper()
	wf, todo, inProgress, done = e.approvalSetup() // alice, bob, carol, eve, erin
	for _, f := range []struct{ key, typ string }{
		{"full_name", "text"}, {"phone", "text"}, {"dl_number", "text"}, {"plate", "text"},
		{"issue_date", "date"}, {"valid_until", "date"},
	} {
		e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": f.key, "name": f.key, "type": f.typ})
	}
	wfID := wf["id"].(string)
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/item-types", map[string]any{"key": "driver", "name": "Sürücü", "workflow_id": wfID})
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/item-types", map[string]any{"key": "poa", "name": "Etibarnamə", "workflow_id": wfID})
	for typ, keys := range map[string][]string{
		"task":   {"full_name", "phone", "dl_number", "plate"},
		"driver": {"full_name", "phone", "dl_number"},
		"poa":    {"full_name", "phone", "dl_number", "plate", "issue_date", "valid_until"},
	} {
		for _, k := range keys {
			e.must(200, "alice", "PUT", bindPath(typ, k), map[string]any{"required": false})
		}
	}
	e.must(200, "alice", "PUT", policyPath(wf, done), map[string]any{"min_approvals": 1, "approver_user_ids": []string{e.userID("erin")},
		"reapprove_on_change": true})
	// The document project is private: carol and erin are in it, eve is not.
	e.must(201, "alice", "POST", projectsPath, map[string]any{"key": "DOC", "name": "Etibarnamələr", "visibility": "private"})
	for _, u := range []string{"carol", "erin"} {
		e.must(204, "alice", "PUT", projectsPath+"/DOC/members/"+e.userID(u), map[string]any{})
	}
	cfg = map[string]any{"name": "Etibarnamə", "project": "DOC", "source_project": "ACME", "type_key": "poa",
		"copy_fields": []string{"full_name", "phone", "dl_number", "plate"}, "holder_type_key": "driver",
		"holder_fields": []string{"full_name", "phone", "dl_number"}, "start_field": "issue_date", "end_field": "valid_until",
		"valid_months": 1, "signed_status_ids": []string{done}, "uploaded_status_id": done}
	return cfg, wf, todo, inProgress, done
}

func TestDocumentTemplatesIssueSignRenew(t *testing.T) {
	// A fake Gotenberg: the "PDF" is the .docx behind a PDF header, so the
	// tests can still see whether it carries the signature (ADR-0095).
	var converterDown atomic.Bool
	conv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, _, err := r.FormFile("files")
		if err != nil || converterDown.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		body, _ := io.ReadAll(f)
		_, _ = w.Write(append([]byte("%PDF-1.7\n"), body...))
	}))
	defer conv.Close()
	pdf, err := pdfconv.New(conv.URL, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	e := newAttachEnv(t, Attachments{MaxFileBytes: 5 << 20, MaxPerItem: 50}, func(d *Deps) { d.PDF = pdf })
	cfg, wf, todo, _, done := e.docSetup()
	fromPDF := func(b []byte) []byte {
		t.Helper()
		if !bytes.HasPrefix(b, []byte("%PDF-1.7\n")) {
			t.Fatalf("not a PDF: %.20q", b)
		}
		return b[len("%PDF-1.7\n"):]
	}
	tpl := testTemplate(t, poaBody)

	// Only admins manage templates; bad settings and bad files are refused.
	if r := e.sendTemplate("carol", "POST", docTemplates, cfg, "poa.docx", tpl); r.Status != 403 {
		t.Fatalf("member creates a template: %d", r.Status)
	}
	with := func(k string, v any) map[string]any {
		out := map[string]any{}
		for kk, vv := range cfg {
			out[kk] = vv
		}
		out[k] = v
		return out
	}
	for name, tc := range map[string]struct {
		cfg  map[string]any
		file string
		data []byte
	}{
		"unguarded signed status":             {with("signed_status_ids", []string{todo}), "poa.docx", tpl},
		"field not on the type":               {with("copy_fields", []string{"issue_date", "nope"}), "poa.docx", tpl},
		"holder field not on the holder type": {with("holder_fields", []string{"plate"}), "poa.docx", tpl},
		"dates half set":                      {with("valid_months", nil), "poa.docx", tpl},
		"upload status elsewhere":             {with("uploaded_status_id", "01a2b3c4-0000-7000-8000-000000000000"), "poa.docx", tpl},
		"source is the project":               {with("source_project", "DOC"), "poa.docx", tpl},
		"unknown field":                       {cfg, "poa.docx", testTemplate(t, `<w:p><w:r><w:t>{{field.nope}}</w:t></w:r></w:p>`)},
		"unknown name":                        {cfg, "poa.docx", testTemplate(t, `<w:p><w:r><w:t>{{customer}}</w:t></w:r></w:p>`)},
		"not docx":                            {cfg, "poa.pdf", tpl},
		"not zip":                             {cfg, "poa.docx", []byte("%PDF-1.7")},
	} {
		if r := e.sendTemplate("alice", "POST", docTemplates, tc.cfg, tc.file, tc.data); r.Status != 422 {
			t.Errorf("%s: %d %s", name, r.Status, r.Raw)
		}
	}
	// The signing approval must send edits of the document's content back for
	// re-approval, or a later edit would go out under the signature.
	policy := func(body map[string]any) {
		body["min_approvals"], body["approver_user_ids"] = 1, []string{e.userID("erin")}
		e.must(200, "alice", "PUT", policyPath(wf, done), body)
	}
	for name, body := range map[string]map[string]any{
		"no re-approval":             {"reapprove_on_change": false},
		"re-approval misses a field": {"reapprove_on_change": true, "reapprove_fields": []string{"title", "fields.full_name"}},
	} {
		policy(body)
		if r := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", tpl); r.Status != 422 || !strings.Contains(r.Raw, "re-approve") {
			t.Errorf("%s: %d %s", name, r.Status, r.Raw)
		}
	}
	policy(map[string]any{"reapprove_on_change": true})
	// A formula value changes without an edit, a new version or re-approval:
	// it cannot be under a signature. Without signed statuses it may be used.
	e.must(201, "alice", "POST", fieldsPath, formulaBody("days_left", "1 * 2", 0))
	e.must(200, "alice", "PUT", bindPath("poa", "days_left"), map[string]any{"required": false})
	withFormula := testTemplate(t, poaBody+`<w:p><w:r><w:t>{{field.days_left}}</w:t></w:r></w:p>`)
	if r := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", withFormula); r.Status != 422 ||
		r.Body["error"].(map[string]any)["field"] != "signed_status_ids" || !strings.Contains(r.Raw, "field.days_left") {
		t.Fatalf("formula placeholder in a signed template: %d %s", r.Status, r.Raw)
	}
	unsigned := e.sendTemplate("alice", "POST", docTemplates, with("signed_status_ids", []string{}), "poa.docx", withFormula)
	if unsigned.Status != 201 {
		t.Fatalf("formula placeholder in an unsigned template: %d %s", unsigned.Status, unsigned.Raw)
	}
	if r := e.call("alice", "PATCH", docTemplates+"/"+unsigned.Body["id"].(string), cfg); r.Status != 422 || !strings.Contains(r.Raw, "formula") {
		t.Fatalf("signed statuses added to a template with a formula placeholder: %d %s", r.Status, r.Raw)
	}
	e.must(200, "alice", "POST", docTemplates+"/"+unsigned.Body["id"].(string)+"/archive", map[string]any{})
	created := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", tpl)
	if created.Status != 201 || created.Body["signatures"] != 1.0 || len(created.Body["placeholders"].([]any)) != 7 {
		t.Fatalf("create: %d %s", created.Status, created.Raw)
	}
	if strings.Contains(created.Raw, "storage_key") {
		t.Fatal("the blob key leaks")
	}
	templateID := created.Body["id"].(string)
	if rec := e.download("carol", docTemplates+"/"+templateID+"/file"); rec.Code != 403 {
		t.Fatalf("member downloads the template (it holds the signature): %d", rec.Code)
	}
	if rec := e.download("alice", docTemplates+"/"+templateID+"/file"); rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), tpl) {
		t.Fatalf("admin download: %d", rec.Code)
	}
	// Every copy of the file (it holds the signature) is audited; refused ones are not copies.
	if n := e.count(`SELECT count(*) FROM events WHERE action = 'document_template.downloaded' AND actor_id IS NOT NULL
		AND payload ->> 'sha256' = '` + created.Body["sha256"].(string) + `'`); n != 1 {
		t.Fatalf("download audit events: %d", n)
	}

	// A lease and its extra driver.
	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri Bir", "fields": map[string]any{
		"full_name": "Əliyev Vəli Səməd oğlu", "phone": "0501234567", "dl_number": "XX000001", "plate": "00-ZZ-000"}})
	e.must(201, "carol", "POST", items, map[string]any{"title": "Sürücü İki", "type": "driver", "parent": "ACME-1", "fields": map[string]any{
		"full_name": "İsmayılova Aygün Rəşid qızı", "phone": "+994 55 765 43 21", "dl_number": "XX000002"}})
	info := e.must(200, "carol", "GET", items+"/1/documents", nil).Body
	if len(info["templates"].([]any)) != 1 || len(info["holders"].([]any)) != 1 || info["document"] != nil {
		t.Fatalf("panel: %v", info)
	}
	// eve cannot see the private document project: no templates, and no issuing.
	if got := e.must(200, "eve", "GET", items+"/1/documents", nil).Body["templates"].([]any); len(got) != 0 {
		t.Fatalf("eve sees templates of a private project: %v", got)
	}
	if r := e.call("eve", "POST", items+"/1/documents", map[string]any{"template_id": templateID}); r.Status != 403 {
		t.Fatalf("eve issues into a private project: %d %s", r.Status, r.Raw)
	}
	if r := e.call("bob", "POST", items+"/1/documents", map[string]any{"template_id": templateID}); r.Status != 403 {
		t.Fatalf("guest issues: %d", r.Status)
	}
	if r := e.call("carol", "POST", items+"/1/documents", map[string]any{"template_id": templateID, "holder": 1}); r.Status != 422 {
		t.Fatalf("the lease itself as a driver: %d %s", r.Status, r.Raw)
	}

	// Issue for the driver: holder fields win, the plate comes from the lease.
	r := e.must(201, "carol", "POST", items+"/1/documents", map[string]any{"template_id": templateID, "holder": 2})
	item := r.Body["item"].(map[string]any)
	f := item["fields"].(map[string]any)
	today := e.wsToday("acme")
	if item["key"] != "DOC-1" || item["title"] != "Sürücü İki" || f["full_name"] != "İsmayılova Aygün Rəşid qızı" || f["plate"] != "00-ZZ-000" ||
		f["issue_date"] != today.Format(time.DateOnly) || f["valid_until"] != monthLater(today).Format(time.DateOnly) {
		t.Fatalf("issued item: %v", item)
	}
	if r.Body["draft"] == nil || r.Body["draft_error"] != nil {
		t.Fatalf("draft: %s", r.Raw)
	}
	draft := r.Body["draft"].(map[string]any)
	rec := e.download("carol", docItems+"/1/attachments/"+draft["id"].(string)+"/content")
	doc, sig := docxText(t, rec.Body.Bytes())
	for _, want := range []string{"557654321", "İSMAYILOVA AYGÜN RƏŞİD QIZI / XX000002 / 00-ZZ-000", today.Format("02.01.2006"), "(DOC-1)"} {
		if !strings.Contains(doc, want) {
			t.Errorf("draft lacks %q:\n%s", want, doc)
		}
	}
	// The signature keeps its place on the page, with a blank image.
	if sig == sigBytes || sig == "" || !strings.Contains(doc, "nebula:signature") {
		t.Fatal("the draft carries the signature, or lost its place")
	}
	if links := e.linksOf("carol", items+"/1"); len(links) != 1 || !strings.Contains(links[0], "DOC-1") {
		t.Fatalf("lease links: %v", links)
	}
	if got := e.must(200, "carol", "GET", items+"/1/documents", nil).Body["issued"].([]any); len(got) != 1 {
		t.Fatalf("issued list: %v", got)
	}

	// No signature before approval.
	if r := e.call("carol", "POST", docItems+"/1/documents/render", map[string]any{"signed": true}); r.Status != 409 || errCode(r) != "signing_not_allowed" {
		t.Fatalf("signed before approval: %d %s", r.Status, r.Raw)
	}
	req := lastApproval(e.must(201, "carol", "POST", docItems+"/1/approvals", map[string]any{"version": 1, "to_status_id": done}))
	e.must(200, "erin", "POST", docItems+"/1/approvals/"+req["id"].(string)+"/approve", map[string]any{})
	panel := e.must(200, "carol", "GET", docItems+"/1/documents", nil).Body["document"].(map[string]any)
	if panel["signed_allowed"] != true || panel["source"] != "ACME-1" || panel["holder"] != "ACME-2" || panel["uploaded_status_id"] != done {
		t.Fatalf("document panel after approval: %v", panel)
	}
	// A template stored before formula placeholders were refused is not signed either.
	if _, err := e.pool.Exec(context.Background(), `UPDATE document_templates SET placeholders = placeholders || '[{"name": "field.days_left"}]' WHERE id = $1`, templateID); err != nil {
		t.Fatal(err)
	}
	panel = e.must(200, "carol", "GET", docItems+"/1/documents", nil).Body["document"].(map[string]any)
	if panel["signed_allowed"] != false || !strings.Contains(panel["signed_blocking"].(string), "formula") {
		t.Fatalf("signing with a formula placeholder: %v", panel)
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE document_templates SET placeholders = placeholders - (jsonb_array_length(placeholders) - 1) WHERE id = $1`, templateID); err != nil {
		t.Fatal(err)
	}
	signed := e.must(201, "carol", "POST", docItems+"/1/documents/render", map[string]any{"signed": true}).Body
	if !strings.Contains(signed["filename"].(string), "imzalı") {
		t.Fatalf("signed file name: %v", signed["filename"])
	}
	rec = e.download("carol", docItems+"/1/attachments/"+signed["id"].(string)+"/content")
	if _, sig := docxText(t, rec.Body.Bytes()); sig != sigBytes {
		t.Fatal("the signed document lost its signature")
	}

	// The signed document as PDF too, the preview shows it signed, and the
	// lease's list offers the signed export.
	signedPDF := e.must(201, "carol", "POST", docItems+"/1/documents/render", map[string]any{"signed": true, "format": "pdf"}).Body
	if name := signedPDF["filename"].(string); !strings.HasSuffix(name, "(imzalı).pdf") || signedPDF["content_type"] != "application/pdf" {
		t.Fatalf("signed PDF attachment: %v", signedPDF)
	}
	rec = e.download("carol", docItems+"/1/attachments/"+signedPDF["id"].(string)+"/content")
	if _, sig := docxText(t, fromPDF(rec.Body.Bytes())); sig != sigBytes {
		t.Fatal("the signed PDF lost its signature")
	}

	// The template can name its documents (ADR-0098): placeholders fill the
	// name, {{issued}} is the document's creation day, unsafe characters go.
	setOutputName := func(name string) resp {
		var cur map[string]any
		for _, x := range e.must(200, "alice", "GET", docTemplates, nil).Body["templates"].([]any) {
			if m := x.(map[string]any); m["id"] == templateID {
				cur = m
			}
		}
		in := map[string]any{"output_name": name}
		for _, k := range []string{"name", "project", "source_project", "type_key", "copy_fields", "holder_type_key", "holder_fields",
			"start_field", "end_field", "valid_months", "signed_status_ids", "uploaded_status_id"} {
			in[k] = cur[k]
		}
		if in["source_project"] == nil {
			in["source_project"] = ""
		}
		return e.call("alice", "PATCH", docTemplates+"/"+templateID, in)
	}
	for _, badName := range []string{"{{field.nope}}", "{{title | shout}}", "{{customer}}", strings.Repeat("x", 201)} {
		if r := setOutputName(badName); r.Status != 422 || !strings.Contains(r.Raw, "output_name") {
			t.Fatalf("output name %q: %d %s", badName, r.Status, r.Raw)
		}
	}
	if r := setOutputName("{{field.full_name | upper}} / EETL {{field.phone | phone_local}} {{issued}}"); r.Status != 200 {
		t.Fatalf("set output name: %d %s", r.Status, r.Raw)
	}
	var issued string
	if err := e.pool.QueryRow(context.Background(), `SELECT to_char((i.created_at AT TIME ZONE w.timezone)::date, 'DD.MM.YYYY')
		FROM items i JOIN projects p ON p.id = i.project_id JOIN workspaces w ON w.id = i.workspace_id
		WHERE w.slug = 'acme' AND p.key = 'DOC' AND i.number = 1`).Scan(&issued); err != nil {
		t.Fatal(err)
	}
	wantName := "İSMAYILOVA AYGÜN RƏŞİD QIZI EETL 557654321 " + issued // DOC-1 is the driver's
	named := e.must(201, "carol", "POST", docItems+"/1/documents/render", map[string]any{"signed": true, "format": "pdf"}).Body
	if named["filename"] != wantName+".pdf" {
		t.Fatalf("named PDF: %v, want %q", named["filename"], wantName+".pdf")
	}
	if r := setOutputName(""); r.Status != 200 || r.Body["output_name"] != "" {
		t.Fatalf("clear output name: %d %s", r.Status, r.Raw)
	}
	if r := e.call("carol", "POST", docItems+"/1/documents/render", map[string]any{"signed": true, "format": "odt"}); r.Status != 422 {
		t.Fatalf("unknown format: %d %s", r.Status, r.Raw)
	}
	rec = e.download("carol", docItems+"/1/documents/preview")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/pdf" || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("preview: %d %v", rec.Code, rec.Header())
	}
	if _, sig := docxText(t, fromPDF(rec.Body.Bytes())); sig != sigBytes {
		t.Fatal("the preview of an approved document should be signed")
	}
	// A signed preview is a signed copy: audited like a download.
	if n := e.count(`SELECT count(*) FROM events WHERE action = 'document.previewed' AND payload->>'signed' = 'true'`); n != 1 {
		t.Fatalf("signed preview audit events: %d", n)
	}
	if rec = e.download("eve", docItems+"/1/documents/preview"); rec.Code != 404 {
		t.Fatalf("preview by someone outside the private project: %d", rec.Code)
	}
	lease := e.must(200, "carol", "GET", items+"/1/documents", nil).Body
	if lease["pdf_enabled"] != true || lease["issued"].([]any)[0].(map[string]any)["signed_allowed"] != true {
		t.Fatalf("lease panel after approval: %v", lease)
	}
	converterDown.Store(true)
	// A new rendering (different bytes: no cache hit) with the converter down.
	if r := e.call("carol", "POST", docItems+"/1/documents/render", map[string]any{"signed": false, "format": "pdf"}); r.Status != 503 || !strings.Contains(r.Raw, "pdf_unavailable") || strings.Contains(r.Raw, "503") {
		t.Fatalf("converter down: %d %s", r.Status, r.Raw)
	}
	converterDown.Store(false)

	// A change after approval sends it back (ADR-0034): no signature again.
	cur := e.must(200, "carol", "GET", docItems+"/1", nil).Body
	e.must(200, "carol", "PATCH", docItems+"/1", map[string]any{"version": cur["version"], "fields": map[string]any{"plate": "00-ZZ-001"}})
	if r := e.call("carol", "POST", docItems+"/1/documents/render", map[string]any{"signed": true}); r.Status != 409 {
		t.Fatalf("signed after a change: %d %s", r.Status, r.Raw)
	}
	rec = e.download("carol", docItems+"/1/documents/preview")
	if _, sig := docxText(t, fromPDF(rec.Body.Bytes())); rec.Code != 200 || sig == sigBytes {
		t.Fatalf("the preview after a change should be the draft: %d", rec.Code)
	}
	if n := e.count(`SELECT count(*) FROM events WHERE action = 'document.previewed'`); n != 1 {
		t.Fatalf("a draft preview is not audited: %d events", n)
	}
	if got := e.must(200, "carol", "GET", items+"/1/documents", nil).Body["issued"].([]any)[0].(map[string]any); got["signed_allowed"] != false {
		t.Fatalf("lease list after a change: %v", got)
	}

	// Renewal: the next month, from the lease's and driver's current data.
	e.must(200, "carol", "PATCH", items+"/2", map[string]any{"version": 1, "fields": map[string]any{"dl_number": "XX000003"}})
	r = e.must(201, "carol", "POST", docItems+"/1/documents/renew", map[string]any{})
	next := r.Body["item"].(map[string]any)
	nf := next["fields"].(map[string]any)
	oldEnd, _ := time.Parse(time.DateOnly, f["valid_until"].(string))
	if next["key"] != "DOC-2" || nf["issue_date"] != e.wsToday("acme").Format(time.DateOnly) || nf["valid_until"] != monthLater(oldEnd.AddDate(0, 0, 1)).Format(time.DateOnly) || nf["dl_number"] != "XX000003" {
		t.Fatalf("renewal: %v", next)
	}
	if r := e.call("carol", "POST", docItems+"/1/documents/renew", map[string]any{}); r.Status != 409 || errCode(r) != "already_renewed" {
		t.Fatalf("second renewal: %d %s", r.Status, r.Raw)
	}
	panel = e.must(200, "carol", "GET", docItems+"/2/documents", nil).Body["document"].(map[string]any)
	if panel["renewed_from"] != "DOC-1" {
		t.Fatalf("renewal panel: %v", panel)
	}

	// The lease holds it itself; a missing value is reported, the item still exists.
	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri Üç", "fields": map[string]any{"full_name": "Üç", "phone": "501112233"}})
	r = e.must(201, "carol", "POST", items+"/3/documents", map[string]any{"template_id": templateID})
	de := r.Body["draft_error"].(map[string]any)
	if r.Body["draft"] != nil || de["code"] != "missing_values" || !strings.Contains(de["message"].(string), "field.dl_number") {
		t.Fatalf("missing values: %s", r.Raw)
	}
	if r := e.call("carol", "POST", docItems+"/3/documents/render", map[string]any{}); r.Status != 422 {
		t.Fatalf("draft with missing values: %d %s", r.Status, r.Raw)
	}
	// An ordinary item is not a document.
	if r := e.call("carol", "POST", items+"/3/documents/render", map[string]any{}); r.Status != 422 {
		t.Fatalf("render a non-document: %d %s", r.Status, r.Raw)
	}

	// Renewal copies the lease's current data: a member of the document
	// project who cannot see the lease project may not renew.
	e.must(200, "alice", "PATCH", projectsPath+"/ACME", map[string]any{"visibility": "private"})
	e.must(204, "alice", "PUT", projectsPath+"/DOC/members/"+e.userID("eve"), map[string]any{})
	if r := e.call("eve", "POST", docItems+"/2/documents/renew", map[string]any{}); r.Status != 403 {
		t.Fatalf("renewal without access to the source: %d %s", r.Status, r.Raw)
	}
	// Nor does the document's panel name the lease or driver to her.
	panel = e.must(200, "eve", "GET", docItems+"/2/documents", nil).Body["document"].(map[string]any)
	if panel["source"] != nil || panel["holder"] != nil || panel["renewed_from"] != "DOC-1" {
		t.Fatalf("panel leaks items of a project eve cannot see: %v", panel)
	}
	if panel = e.must(200, "alice", "GET", docItems+"/2/documents", nil).Body["document"].(map[string]any); panel["source"] != "ACME-1" {
		t.Fatalf("panel for an admin: %v", panel)
	}
	e.must(200, "alice", "PATCH", projectsPath+"/ACME", map[string]any{"visibility": "workspace"})

	// Replacing the file purges the old blob only; the live one survives purges.
	e.sendTemplate("alice", "PUT", docTemplates+"/"+templateID+"/file", nil, "poa-v2.docx", testTemplate(t, poaBody))
	e.purge()
	e.must(201, "carol", "POST", docItems+"/2/documents/render", map[string]any{})

	// Archived: nothing new.
	e.must(200, "alice", "POST", docTemplates+"/"+templateID+"/archive", map[string]any{})
	if r := e.call("carol", "POST", items+"/1/documents", map[string]any{"template_id": templateID}); r.Status != 422 {
		t.Fatalf("issue with an archived template: %d %s", r.Status, r.Raw)
	}
	if n := e.count(`SELECT count(*) FROM events WHERE action IN ('document.issued', 'document.rendered', 'document_template.created', 'document_template.file_replaced', 'document_template.archived')`); n != 14 { // 10 + the unsigned formula template's created and archived + the signed PDF + the named PDF
		t.Fatalf("audit events: %d", n)
	}
	var orphan int
	_ = e.pool.QueryRow(context.Background(), `SELECT count(*) FROM document_templates t
		JOIN attachment_blob_purges p ON p.storage_key = t.storage_key`).Scan(&orphan)
	if orphan != 0 {
		t.Fatal("a live template blob is queued for purge")
	}
}

// monthLater is one month on, clamped to the month's last day.
func monthLater(d time.Time) time.Time {
	first := time.Date(d.Year(), d.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(d.Day(), last), 0, 0, 0, 0, time.UTC)
}
