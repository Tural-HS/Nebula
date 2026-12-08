package doctemplate

// All names, numbers and phones below are made up.

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

const docHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><w:body>`

const docTail = `</w:body></w:document>`

func drawing(id, descr string) string {
	return `<w:r><w:drawing><wp:anchor><wp:docPr id="1" name="Picture" descr="` + descr + `"/><a:blip r:embed="` + id + `"/></wp:anchor></w:drawing></w:r>`
}

const rels = `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
	`<Relationship Id="rIdSig" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/sig.jpg"/>` +
	`<Relationship Id="rIdLogo" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/logo.png"/>` +
	`<Relationship Id="rIdWeb" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.org" TargetMode="External"/>` +
	`</Relationships>`

type entry struct{ name, body string }

func build(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.Create(e.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, e.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func docx(t *testing.T, body string, extra ...entry) []byte {
	t.Helper()
	base := []entry{
		{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`},
		{"word/document.xml", docHead + body + docTail},
		{"word/_rels/document.xml.rels", rels},
		{"word/media/sig.jpg", "SIGNATURE-BYTES"},
		{"word/media/logo.png", "LOGO-BYTES"},
	}
	return build(t, append(base, extra...)...)
}

func entries(t *testing.T, b []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = string(body)
	}
	return out
}

func values(m map[string]string) Value {
	return func(name string) (string, bool) {
		v, ok := m[name]
		return v, ok
	}
}

func para(runs ...string) string {
	var b strings.Builder
	b.WriteString("<w:p>")
	for _, r := range runs {
		b.WriteString(`<w:r><w:rPr><w:b/></w:rPr><w:t xml:space="preserve">` + r + `</w:t></w:r>`)
	}
	b.WriteString("</w:p>")
	return b.String()
}

func TestRenderSplitRunsFiltersAndEscaping(t *testing.T) {
	body := para("№ KOD ", "{{field.", "phone | phone", "_local}}") +
		para("Verilir {{ title | upper }} (", "{{field.dl_number}}", ") – {{field.note}}.") +
		`<w:p><w:r><w:t>{{today}}</w:t></w:r><w:proofErr w:type="spellStart"/><w:r><w:t>x</w:t></w:r></w:p>`
	tpl, err := Parse(docx(t, body))
	if err != nil {
		t.Fatal(err)
	}
	got := tpl.Placeholders()
	want := []Placeholder{{"field.phone", "phone_local"}, {"title", "upper"}, {"field.dl_number", ""}, {"field.note", ""}, {"today", ""}}
	if len(got) != len(want) {
		t.Fatalf("placeholders %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("placeholder %d = %v, want %v", i, got[i], want[i])
		}
	}
	out, err := tpl.Render(values(map[string]string{
		"field.phone":     "+994 50 123 45 67",
		"title":           "Məmmədov Əli İsmayıl oğlu",
		"field.dl_number": "XX000001",
		"field.note":      `A & B <c> "d"`,
		"today":           "01.02.2030",
	}), false)
	if err != nil {
		t.Fatal(err)
	}
	doc := entries(t, out)["word/document.xml"]
	for _, s := range []string{
		`<w:t xml:space="preserve">№ KOD </w:t>`,
		`<w:t xml:space="preserve">501234567</w:t>`,
		"MƏMMƏDOV ƏLİ İSMAYIL OĞLU",
		"XX000001",
		"A &amp; B &lt;c&gt; &#34;d&#34;",
		"01.02.2030",
	} {
		if !strings.Contains(doc, s) {
			t.Errorf("document lacks %q:\n%s", s, doc)
		}
	}
	if strings.Contains(doc, "{{") || strings.Contains(doc, "}}") || strings.Contains(doc, "_local") {
		t.Errorf("placeholder left behind:\n%s", doc)
	}
	// Emptied runs stay as runs (their formatting intact), just without text.
	if n := strings.Count(doc, "<w:r>"); n != 9 {
		t.Errorf("runs changed: %d", n)
	}
}

func TestPlaceholderDoesNotSpanParagraphs(t *testing.T) {
	_, err := Parse(docx(t, para("{{field.")+para("x}}")))
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("got %v, want a template error", err)
	}
}

func TestParseRefusesBadTemplates(t *testing.T) {
	cases := map[string][]byte{
		"not zip":        []byte("hello"),
		"no document":    build(t, entry{"[Content_Types].xml", "<Types/>"}),
		"unknown filter": docx(t, para("{{title | lower}}")),
		"broken":         docx(t, para("{{ title")),
		"stray close":    docx(t, para("title }}")),
		"uppercase key":  docx(t, para("{{Title}}")),
		"macro part":     docx(t, para("x"), entry{"word/vbaProject.bin", "x"}),
		"traversal":      docx(t, para("x"), entry{"../evil.xml", "x"}),
		"backslash":      docx(t, para("x"), entry{`word\evil.xml`, "x"}),
		"macro type": build(t,
			entry{"[Content_Types].xml", `<Types><Override ContentType="application/vnd.ms-word.document.macroEnabled.main+xml"/></Types>`},
			entry{"word/document.xml", docHead + para("x") + docTail}),
		"emf signature": build(t,
			entry{"[Content_Types].xml", "<Types/>"},
			entry{"word/document.xml", docHead + `<w:p>` + drawing("rIdEmf", SignatureMarker) + `</w:p>` + docTail},
			entry{"word/_rels/document.xml.rels", `<Relationships><Relationship Id="rIdEmf" Target="media/sig.emf"/></Relationships>`},
			entry{"word/media/sig.emf", "x"}),
	}
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Parse(b)
			var e *Error
			if !errors.As(err, &e) {
				t.Fatalf("got %v, want a template error", err)
			}
		})
	}
}

func TestParseRefusesOversize(t *testing.T) {
	if _, err := Parse(make([]byte, MaxTemplateBytes+1)); err == nil {
		t.Fatal("oversize template accepted")
	}
}

func TestRenderMissingValues(t *testing.T) {
	tpl, err := Parse(docx(t, para("{{title}} {{field.a}} {{field.b | upper}} {{field.b}}")))
	if err != nil {
		t.Fatal(err)
	}
	_, err = tpl.Render(values(map[string]string{"title": "x", "field.a": "   "}), true)
	var m *MissingError
	if !errors.As(err, &m) {
		t.Fatalf("got %v, want MissingError", err)
	}
	if strings.Join(m.Names, ",") != "field.a,field.b" {
		t.Fatalf("missing %v", m.Names)
	}
}

func TestSignatureDraftAndSigned(t *testing.T) {
	body := `<w:p>` + drawing("rIdSig", "Direktor "+strings.ToUpper(SignatureMarker)) + drawing("rIdLogo", "logo") + `</w:p>` + para("{{title}}")
	header := `<w:hdr xmlns:w="w" xmlns:r="r" xmlns:wp="wp"><w:p><w:r><w:t>{{title}}</w:t></w:r></w:p></w:hdr>`
	tpl, err := Parse(docx(t, body, entry{"word/header1.xml", header}))
	if err != nil {
		t.Fatal(err)
	}
	if tpl.Signatures() != 1 {
		t.Fatalf("signatures = %d", tpl.Signatures())
	}
	val := values(map[string]string{"title": "Ad"})

	draft, err := tpl.Render(val, false)
	if err != nil {
		t.Fatal(err)
	}
	d := entries(t, draft)
	// The drawings keep their place (the layout must not move); only the
	// signature's image file is blank.
	if !strings.Contains(d["word/document.xml"], "rIdSig") || !strings.Contains(d["word/document.xml"], "rIdLogo") {
		t.Errorf("draft drawings wrong:\n%s", d["word/document.xml"])
	}
	if d["word/media/sig.jpg"] != string(blankJPEG) {
		t.Error("draft still carries the signature image bytes")
	}
	if d["word/media/logo.png"] != "LOGO-BYTES" {
		t.Error("draft changed an ordinary image")
	}
	if !strings.Contains(d["word/header1.xml"], "<w:t>Ad</w:t>") {
		t.Errorf("header not filled: %s", d["word/header1.xml"])
	}

	signed, err := tpl.Render(val, true)
	if err != nil {
		t.Fatal(err)
	}
	s := entries(t, signed)
	if !strings.Contains(s["word/document.xml"], "rIdSig") || s["word/media/sig.jpg"] != "SIGNATURE-BYTES" {
		t.Error("signed document lost the signature")
	}
	if len(s) != len(d) {
		t.Errorf("entry count differs: %d vs %d", len(s), len(d))
	}
}

func TestPhoneLocal(t *testing.T) {
	for in, want := range map[string]string{
		"+994 50 123 45 67": "501234567",
		"0501234567":        "501234567",
		"501234567":         "501234567",
		"00994501234567":    "501234567",
		"994501234567":      "501234567",
		"(050) 123-45-67":   "501234567",
		"":                  "",
	} {
		if got := PhoneLocal(in); got != want {
			t.Errorf("PhoneLocal(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUpperAzerbaijani(t *testing.T) {
	if got := Upper("izzət ılıq şəki çay"); got != "İZZƏT ILIQ ŞƏKİ ÇAY" {
		t.Fatal(got)
	}
}

func TestCharacterReferencesSurvive(t *testing.T) {
	tpl, err := Parse(docx(t, `<w:p><w:r><w:t>&#8470; {{title}}</w:t></w:r></w:p>`))
	if err != nil {
		t.Fatal(err)
	}
	out, err := tpl.Render(values(map[string]string{"title": "X"}), true)
	if err != nil {
		t.Fatal(err)
	}
	if doc := entries(t, out)["word/document.xml"]; !strings.Contains(doc, "№ X") {
		t.Fatal(doc)
	}
}

func TestDraftDropsThumbnail(t *testing.T) {
	body := `<w:p>` + drawing("rIdSig", SignatureMarker) + `</w:p>` + para("{{title}}")
	pkgRels := `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` +
		`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/thumbnail" Target="docProps/thumbnail.jpeg"></Relationship>` +
		`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>` +
		`</Relationships>`
	types := `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="jpeg" ContentType="image/jpeg"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
		`<Override PartName="/docProps/thumbnail.jpeg" ContentType="image/jpeg"/></Types>`
	src := build(t,
		entry{"[Content_Types].xml", types},
		entry{"_rels/.rels", pkgRels},
		entry{"docProps/core.xml", "<cp:coreProperties/>"},
		entry{"docProps/thumbnail.jpeg", "PAGE-PICTURE-WITH-SIGNATURE"},
		entry{"word/document.xml", docHead + body + docTail},
		entry{"word/_rels/document.xml.rels", rels},
		entry{"word/media/sig.jpg", "SIGNATURE-BYTES"},
		entry{"word/media/logo.png", "LOGO-BYTES"},
	)
	tpl, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	val := values(map[string]string{"title": "Ad"})

	draft, err := tpl.Render(val, false)
	if err != nil {
		t.Fatal(err)
	}
	d := entries(t, draft)
	if _, ok := d["docProps/thumbnail.jpeg"]; ok {
		t.Error("the draft keeps the page thumbnail (it shows the signature)")
	}
	for name, part := range map[string]string{"_rels/.rels": d["_rels/.rels"], "[Content_Types].xml": d["[Content_Types].xml"]} {
		if strings.Contains(part, "thumbnail") {
			t.Errorf("%s still refers to the thumbnail: %s", name, part)
		}
		if err := wellFormed([]byte(part)); err != nil {
			t.Errorf("%s is not well formed: %v", name, err)
		}
	}
	if !strings.Contains(d["_rels/.rels"], `Target="word/document.xml"`) || !strings.Contains(d["_rels/.rels"], "core-properties") {
		t.Errorf("other package relationships lost: %s", d["_rels/.rels"])
	}
	if !strings.Contains(d["[Content_Types].xml"], `PartName="/word/document.xml"`) || !strings.Contains(d["[Content_Types].xml"], `Extension="jpeg"`) {
		t.Errorf("other content types lost: %s", d["[Content_Types].xml"])
	}

	signed, err := tpl.Render(val, true)
	if err != nil {
		t.Fatal(err)
	}
	s := entries(t, signed)
	if s["docProps/thumbnail.jpeg"] != "PAGE-PICTURE-WITH-SIGNATURE" || !strings.Contains(s["_rels/.rels"], "thumbnail") {
		t.Error("the signed document lost its thumbnail")
	}
}
