package server

// Letter blanks (ADR-0111). Synthetic names and numbers only.

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Tural-HS/Nebula/internal/pdfconv"
)

const letterBody = `<w:p><w:r><w:t xml:space="preserve">№ {{doc_number}} / {{issued}}</w:t></w:r></w:p>` +
	`<w:p><w:pPr><w:jc w:val="both"/></w:pPr><w:r><w:rPr><w:sz w:val="24"/></w:rPr><w:t>{{body}}</w:t></w:r></w:p>` +
	`<w:p><w:r><w:t>Direktor</w:t></w:r></w:p>`

// letterhead is a .docx with a header (the letterhead) and the given main
// text; sig adds a signature image.
func letterhead(t *testing.T, body string, sig bool) []byte {
	t.Helper()
	if sig {
		body += `<w:p><w:r><w:drawing><wp:anchor><wp:docPr id="1" name="Imza" descr="nebula:signature"/><a:blip r:embed="rId9"/></wp:anchor></w:drawing></w:r></w:p>`
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range map[string]string{
		"[Content_Types].xml":          `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml":            `<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="w" xmlns:r="r" xmlns:wp="wp" xmlns:a="a"><w:body>` + body + `</w:body></w:document>`,
		"word/header1.xml":             `<w:hdr xmlns:w="w"><w:p><w:r><w:t>FinTez test blank</w:t></w:r></w:p></w:hdr>`,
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

func TestLetterBlank(t *testing.T) {
	conv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, _, err := r.FormFile("files")
		if err != nil {
			http.Error(w, "bad", http.StatusBadRequest)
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
	cfg, wf, _, _, _ := e.docSetup()
	kinds := e.registerSetup(wf)
	// carol writes letters; eve is not in the register project.
	e.must(204, "alice", "PUT", projectsPath+"/REG/members/"+e.userID("carol"), map[string]any{})
	const regBase = "/api/v1/workspaces/acme/projects/REG"

	// The etibarnamə template records its documents in the register.
	cfg["number_prefix"] = ""
	cfg["register"] = map[string]any{"project": "REG", "type_key": "outgoing", "number_field": "reg_no", "doc_number_field": "reg_doc",
		"date_field": "reg_date", "values": map[string]any{"reg_kind": kinds["Etibarnamə"]}}
	poaID := e.sendTemplate("alice", "POST", docTemplates, cfg, "poa.docx", testTemplate(t, numberedBody)).Body["id"].(string)

	letterCfg := func(change func(c map[string]any)) map[string]any {
		c := map[string]any{"name": "Məktub blankı", "project": "REG", "type_key": "outgoing",
			"letter": map[string]any{"number_field": "reg_no", "date_field": "reg_date", "values": map[string]any{"reg_kind": kinds["Məktub"]}}}
		if change != nil {
			change(c)
		}
		return c
	}
	// Bad blanks are refused when saved.
	for name, tc := range map[string]struct {
		cfg  map[string]any
		file []byte
	}{
		"no body":        {letterCfg(nil), letterhead(t, `<w:p><w:r><w:t>{{title}}</w:t></w:r></w:p>`, false)},
		"body not alone": {letterCfg(nil), letterhead(t, `<w:p><w:r><w:t>Mətn: {{body}}</w:t></w:r></w:p>`, false)},
		"signature":      {letterCfg(nil), letterhead(t, letterBody, true)},
		"unknown field":  {letterCfg(nil), letterhead(t, letterBody+`<w:p><w:r><w:t>{{field.nope}}</w:t></w:r></w:p>`, false)},
		"source project": {letterCfg(func(c map[string]any) { c["source_project"] = "ACME" }), letterhead(t, letterBody, false)},
		"number prefix":  {letterCfg(func(c map[string]any) { c["number_prefix"] = "M-" }), letterhead(t, letterBody, false)},
		"not auto-numbered": {letterCfg(func(c map[string]any) {
			c["letter"].(map[string]any)["number_field"] = "reg_doc"
		}), letterhead(t, letterBody, false)},
		"required unfilled":           {letterCfg(func(c map[string]any) { delete(c["letter"].(map[string]any), "values") }), letterhead(t, letterBody, false)},
		"body in a document template": {cfg, letterhead(t, letterBody, true)},
	} {
		r := e.sendTemplate("alice", "POST", docTemplates, tc.cfg, "blank.docx", tc.file)
		if r.Status != 422 {
			t.Errorf("%s: %d %s", name, r.Status, r.Raw)
		}
	}
	if r := e.sendTemplate("carol", "POST", docTemplates, letterCfg(nil), "blank.docx", letterhead(t, letterBody, false)); r.Status != 403 {
		t.Fatalf("member uploads a blank: %d", r.Status)
	}
	// No blank yet: nothing to create letters from.
	if b := e.must(200, "carol", "GET", regBase+"/letter-blanks", nil).Body; len(b["blanks"].([]any)) != 0 {
		t.Fatalf("blanks before upload: %v", b)
	}
	if r := e.call("carol", "POST", regBase+"/letters", map[string]any{"title": "x"}); r.Status != 422 {
		t.Fatalf("letter without a blank: %d %s", r.Status, r.Raw)
	}
	created := e.sendTemplate("alice", "POST", docTemplates, letterCfg(nil), "blank.docx", letterhead(t, letterBody, false))
	if created.Status != 201 || created.Body["letter"] == nil {
		t.Fatalf("blank: %d %s", created.Status, created.Raw)
	}
	blankID := created.Body["id"].(string)
	// One live blank per project and type.
	if r := e.sendTemplate("alice", "POST", docTemplates, letterCfg(nil), "blank2.docx", letterhead(t, letterBody, false)); r.Status != 409 {
		t.Fatalf("second blank: %d %s", r.Status, r.Raw)
	}
	// A letter blank issues nothing.
	e.must(201, "carol", "POST", items, map[string]any{"title": "Müştəri", "fields": map[string]any{"full_name": "Bir Ad", "dl_number": "XX000001", "plate": "00-ZZ-001"}})
	if r := e.call("carol", "POST", items+"/1/documents", map[string]any{"template_id": blankID}); r.Status != 422 {
		t.Fatalf("document from a letter blank: %d %s", r.Status, r.Raw)
	}

	blanks := e.must(200, "carol", "GET", regBase+"/letter-blanks", nil).Body
	if list := blanks["blanks"].([]any); len(list) != 1 || list[0].(map[string]any)["template_id"] != blankID || blanks["pdf_enabled"] != true {
		t.Fatalf("blanks: %v", blanks)
	}
	if r := e.call("eve", "GET", regBase+"/letter-blanks", nil); r.Status != 404 && r.Status != 403 {
		t.Fatalf("eve sees the register's blanks: %d", r.Status)
	}
	if r := e.call("eve", "POST", regBase+"/letters", map[string]any{"title": "x"}); r.Status != 404 && r.Status != 403 {
		t.Fatalf("eve writes a letter: %d", r.Status)
	}

	// Letters and etibarnamə documents share one sequence: document 1,
	// letter 2, document 3, letter 4.
	e.must(201, "carol", "POST", items+"/1/documents", map[string]any{"template_id": poaID})
	letter := e.must(201, "carol", "POST", regBase+"/letters", map[string]any{"title": "Bank MMC"}).Body
	e.must(201, "carol", "POST", items+"/1/documents", map[string]any{"template_id": poaID})
	second := e.must(201, "carol", "POST", regBase+"/letters", map[string]any{"title": "Vergi"}).Body
	var tz string
	if err := e.pool.QueryRow(context.Background(), `SELECT timezone FROM workspaces WHERE slug = 'acme'`).Scan(&tz); err != nil {
		t.Fatal(err)
	}
	today := time.Now().In(zone(t, tz)).Format(time.DateOnly)
	fields := letter["fields"].(map[string]any)
	if fields["reg_no"] != 2.0 || fields["reg_kind"] != kinds["Məktub"] || fields["reg_date"] != today || letter["description"] != nil {
		t.Fatalf("letter: %v %v", fields, letter["description"])
	}
	if n := second["fields"].(map[string]any)["reg_no"]; n != 4.0 {
		t.Fatalf("second letter number: %v", n)
	}
	letterPath := regItems + "/" + jsonNumber(letter["number"])

	// The documents panel knows it is a letter; a document's register entry is not one.
	if info := e.must(200, "carol", "GET", letterPath+"/documents", nil).Body; info["letter"] == nil ||
		info["letter"].(map[string]any)["template_id"] != blankID {
		t.Fatalf("letter panel: %v", info)
	}
	if info := e.must(200, "carol", "GET", regItems+"/1/documents", nil).Body; info["letter"] != nil {
		t.Fatalf("a document's register entry shows as a letter: %v", info)
	}

	// An empty letter exports: the letterhead with an empty body.
	att := e.must(201, "carol", "POST", letterPath+"/documents/render", map[string]any{"format": "docx"}).Body
	// Named after the letter and its register number (ADR-0156).
	if att["filename"] != "Bank MMC № 2.docx" {
		t.Fatalf("file name: %v", att["filename"])
	}
	doc, _ := docxText(t, e.download("carol", letterPath+"/attachments/"+att["id"].(string)+"/content").Body.Bytes())
	if !strings.Contains(doc, "№ 2 / ") || strings.Contains(doc, "{{body}}") || !strings.Contains(doc, `<w:p><w:pPr><w:jc w:val="both"/></w:pPr></w:p>`) {
		t.Fatalf("empty letter:\n%s", doc)
	}

	// The text is the description; Markdown becomes Word paragraphs.
	v := e.must(200, "carol", "GET", letterPath, nil).Body["version"]
	e.must(200, "carol", "PATCH", letterPath, map[string]any{"version": v,
		"description": "{align=center} Hörmətli cənab,\n\nBu **vacib** <məktub>.\n\n1. birinci\n2. {align=right size=9} ikinci"})
	pdfAtt := e.must(201, "carol", "POST", letterPath+"/documents/render", map[string]any{"format": "pdf"}).Body
	if pdfAtt["content_type"] != "application/pdf" || pdfAtt["filename"] != "Bank MMC № 2.pdf" {
		t.Fatalf("pdf: %v", pdfAtt)
	}
	raw := e.download("carol", letterPath+"/attachments/"+pdfAtt["id"].(string)+"/content").Body.Bytes()
	doc, _ = docxText(t, bytes.TrimPrefix(raw, []byte("%PDF-1.7\n")))
	for _, want := range []string{"Hörmətli cənab,", `<w:b/><w:bCs/><w:sz w:val="24"/></w:rPr><w:t xml:space="preserve">vacib</w:t>`,
		"&lt;məktub&gt;", `<w:t xml:space="preserve">1.</w:t><w:tab/>`, `<w:ind w:left="720" w:hanging="360"/><w:jc w:val="both"/>`, "Direktor",
		// Each paragraph's own alignment (ADR-0137); the others keep the blank's.
		`<w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:rPr><w:sz w:val="24"/></w:rPr><w:t xml:space="preserve">Hörmətli cənab,</w:t>`,
		`<w:ind w:left="720" w:hanging="360"/><w:jc w:val="right"/><w:rPr><w:sz w:val="18"/><w:szCs w:val="18"/></w:rPr></w:pPr><w:r><w:rPr><w:sz w:val="18"/><w:szCs w:val="18"/></w:rPr><w:t xml:space="preserve">2.</w:t>`} {
		if !strings.Contains(doc, want) {
			t.Fatalf("letter lacks %q:\n%s", want, doc)
		}
	}
	if c := e.count(`SELECT count(*) FROM events WHERE action = 'document.rendered' AND payload->>'template_id' = '` + blankID + `'`); c != 2 {
		t.Fatalf("renders audited: %d", c)
	}
	// The preview is the draft; a signed letter does not exist.
	rec := e.download("carol", letterPath+"/documents/preview")
	if rec.Code != 200 {
		t.Fatalf("preview: %d", rec.Code)
	}
	if doc, _ := docxText(t, bytes.TrimPrefix(rec.Body.Bytes(), []byte("%PDF-1.7\n"))); !strings.Contains(doc, "vacib") {
		t.Fatalf("preview:\n%s", doc)
	}
	if r := e.call("carol", "POST", letterPath+"/documents/render", map[string]any{"signed": true}); r.Status != 409 || errCode(r) != "signing_not_allowed" {
		t.Fatalf("signed letter: %d %s", r.Status, r.Raw)
	}

	// The sheet the letter is written on (ADR-0115): the letterhead with
	// markers in place of the text, and the text's layout from the blank.
	sheet := e.must(200, "carol", "GET", letterPath+"/letter/sheet", nil).Body
	if sheet["signed"] != false || len(sheet["markers"].([]any)) != 3 {
		t.Fatalf("sheet: %v", sheet)
	}
	if l := sheet["layout"].(map[string]any); l["align"] != "justify" || l["size_pt"] != 12.0 {
		t.Fatalf("sheet layout: %v", l)
	}
	sheetPDF, err := base64.StdEncoding.DecodeString(sheet["pdf"].(string))
	if err != nil {
		t.Fatal(err)
	}
	doc, _ = docxText(t, bytes.TrimPrefix(sheetPDF, []byte("%PDF-1.7\n")))
	if !strings.Contains(doc, "NEBULABODYA</w:t><w:br/>") || !strings.Contains(doc, "NEBULABODYC") || strings.Contains(doc, "vacib") || !strings.Contains(doc, "№ 2 / ") {
		t.Fatalf("sheet document:\n%s", doc)
	}
	if r := e.call("eve", "GET", letterPath+"/letter/sheet", nil); r.Status != 404 && r.Status != 403 {
		t.Fatalf("eve reads the sheet: %d", r.Status)
	}
	if r := e.call("carol", "GET", regItems+"/1/letter/sheet", nil); r.Status != 422 {
		t.Fatalf("sheet of a register entry that is no letter: %d %s", r.Status, r.Raw)
	}
	if c := e.count(`SELECT count(*) FROM events WHERE action = 'document.previewed' AND payload->>'sheet' = 'true'`); c != 0 {
		t.Fatalf("unsigned sheet audited: %d", c)
	}

	// Direct signing (ADR-0113): an admin turns it on, then the blank may
	// hold the signature and seal, and every letter carries them.
	if r := e.call("carol", "PATCH", docTemplates+"/"+blankID, letterCfg(func(c map[string]any) { c["direct_sign"] = true })); r.Status != 403 {
		t.Fatalf("member turns on direct signing: %d %s", r.Status, r.Raw)
	}
	if r := e.sendTemplate("alice", "PUT", docTemplates+"/"+blankID+"/file", nil, "signed.docx", letterhead(t, letterBody, true)); r.Status != 422 {
		t.Fatalf("signature image without direct signing: %d %s", r.Status, r.Raw)
	}
	if b := e.must(200, "alice", "PATCH", docTemplates+"/"+blankID, letterCfg(func(c map[string]any) { c["direct_sign"] = true })).Body; b["direct_sign"] != true {
		t.Fatalf("direct_sign not stored: %v", b)
	}
	if r := e.sendTemplate("alice", "PUT", docTemplates+"/"+blankID+"/file", nil, "signed.docx", letterhead(t, letterBody, true)); r.Status != 200 {
		t.Fatalf("signed blank with direct signing: %d %s", r.Status, r.Raw)
	}
	signedAtt := e.must(201, "carol", "POST", letterPath+"/documents/render", map[string]any{"format": "docx"}).Body
	if doc, _ := docxText(t, e.download("carol", letterPath+"/attachments/"+signedAtt["id"].(string)+"/content").Body.Bytes()); !strings.Contains(doc, `descr="nebula:signature"`) || !strings.Contains(doc, "vacib") {
		t.Fatalf("signed letter lacks the signature:\n%s", doc)
	}
	if r := e.call("carol", "POST", letterPath+"/documents/render", map[string]any{"signed": true}); r.Status != 201 {
		t.Fatalf("signed letter with direct signing: %d %s", r.Status, r.Raw)
	}
	// A signed letter's sheet is signed too, and every copy is audited.
	if sheet := e.must(200, "carol", "GET", letterPath+"/letter/sheet", nil).Body; sheet["signed"] != true {
		t.Fatalf("signed sheet: %v", sheet["signed"])
	}
	if c := e.count(`SELECT count(*) FROM events WHERE action = 'document.previewed' AND payload->>'sheet' = 'true' AND payload->>'signed' = 'true'`); c != 1 {
		t.Fatalf("signed sheet audited: %d", c)
	}
	// Turning it off with the signed file still in place is refused.
	if r := e.call("alice", "PATCH", docTemplates+"/"+blankID, letterCfg(nil)); r.Status != 422 {
		t.Fatalf("direct signing off with a signed blank: %d %s", r.Status, r.Raw)
	}

	// Cancelling a letter on its day gives its number back (ADR-0110): the
	// next etibarnamə takes it.
	e.must(200, "alice", "PATCH", projectsPath+"/REG", map[string]any{"strict_cancel": true})
	e.must(201, "alice", "POST", wfBase+"/"+wf["id"].(string)+"/statuses", map[string]any{"name": "Ləğv edildi", "category": "canceled"})
	var canceled string
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM statuses WHERE workflow_id = $1 AND category = 'canceled'`,
		wf["id"]).Scan(&canceled); err != nil {
		t.Fatal(err)
	}
	secondPath := regItems + "/" + jsonNumber(second["number"])
	v = e.must(200, "carol", "GET", secondPath, nil).Body["version"]
	e.must(200, "carol", "PATCH", secondPath, map[string]any{"version": v, "status_id": canceled})
	key := e.must(201, "carol", "POST", items+"/1/documents", map[string]any{"template_id": poaID}).Body["item"].(map[string]any)["key"].(string)
	if got := e.docNumberOf(key); got != "4" {
		t.Fatalf("the next document after a cancelled letter: %s", got)
	}
	if n := e.must(201, "carol", "POST", regBase+"/letters", map[string]any{"title": "Növbəti"}).Body["fields"].(map[string]any)["reg_no"]; n != 5.0 {
		t.Fatalf("the next letter: %v", n)
	}

	// An archived blank: no button, no export; restoring it works while it
	// is the only one.
	e.must(200, "alice", "POST", docTemplates+"/"+blankID+"/archive", nil)
	if b := e.must(200, "carol", "GET", regBase+"/letter-blanks", nil).Body; len(b["blanks"].([]any)) != 0 {
		t.Fatalf("archived blank listed: %v", b)
	}
	if r := e.call("carol", "POST", letterPath+"/documents/render", map[string]any{}); r.Status != 422 {
		t.Fatalf("export with an archived blank: %d %s", r.Status, r.Raw)
	}
	if r := e.sendTemplate("alice", "POST", docTemplates, letterCfg(nil), "blank2.docx", letterhead(t, letterBody, false)); r.Status != 201 {
		t.Fatalf("new blank after archiving: %d %s", r.Status, r.Raw)
	}
	if r := e.call("alice", "POST", docTemplates+"/"+blankID+"/restore", nil); r.Status != 409 || errCode(r) != "letter_blank_exists" {
		t.Fatalf("restoring a second blank: %d %s", r.Status, r.Raw)
	}
	e.must(201, "carol", "POST", letterPath+"/documents/render", map[string]any{})
}

func jsonNumber(v any) string { return strconv.Itoa(int(v.(float64))) }
