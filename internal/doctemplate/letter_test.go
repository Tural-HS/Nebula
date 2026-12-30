package doctemplate

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestParseMarkdown(t *testing.T) {
	got := ParseMarkdown("Hörmətli cənab,\r\nŞirkət MMC\n\nBu **vacib** və *təcili*, ***hər ikisi***.\n\n" +
		"- birinci\n- ikinci\n  davamı\n\n3. üç\n4) dörd\n\n## Başlıq\n\nsnake_case_name və 2*3*4 [keçid](https://x.test) ![şəkil](a.png) `kod`\n\n---\n\n**yarım\n> sitat")
	want := []Block{
		{Kind: Paragraph, Spans: []Span{{Text: "Hörmətli cənab,\nŞirkət MMC"}}},
		{Kind: Paragraph, Spans: []Span{{Text: "Bu "}, {Text: "vacib", Bold: true}, {Text: " və "}, {Text: "təcili", Italic: true}, {Text: ", "}, {Text: "hər ikisi", Bold: true, Italic: true}, {Text: "."}}},
		{Kind: Bullet, Spans: []Span{{Text: "birinci"}}},
		{Kind: Bullet, Spans: []Span{{Text: "ikinci\ndavamı"}}},
		{Kind: Numbered, Number: 3, Spans: []Span{{Text: "üç"}}},
		{Kind: Numbered, Number: 4, Spans: []Span{{Text: "dörd"}}},
		{Kind: Paragraph, Spans: []Span{{Text: "Başlıq", Bold: true}}},
		{Kind: Paragraph, Spans: []Span{{Text: "snake_case_name və 2"}, {Text: "3", Italic: true}, {Text: "4 keçid şəkil kod"}}},
		{Kind: Paragraph, Spans: []Span{{Text: "**yarım\nsitat"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %#v\nwant %#v", got, want)
	}
	if got := ParseMarkdown("  \n\n"); len(got) != 0 {
		t.Fatalf("blank body: %#v", got)
	}
	if got := inline(`\*literal\* and \_x\_`); !reflect.DeepEqual(got, []Span{{Text: "*literal* and _x_"}}) {
		t.Fatalf("escapes: %#v", got)
	}
}

const letterPara = `<w:p><w:pPr><w:spacing w:after="120"/><w:jc w:val="both"/></w:pPr>` +
	`<w:r><w:rPr><w:rFonts w:ascii="Arial"/><w:b/><w:sz w:val="24"/></w:rPr><w:t>{{</w:t></w:r><w:r><w:t>body}}</w:t></w:r></w:p>`

func TestRenderLetter(t *testing.T) {
	tpl, err := Parse(docx(t, para("№ {{doc_number}}")+letterPara+para("Direktor"),
		entry{"word/header1.xml", `<w:hdr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` + para("FinTez {{title}}") + `</w:hdr>`}))
	if err != nil {
		t.Fatal(err)
	}
	if !tpl.HasBody() {
		t.Fatal("HasBody = false")
	}
	val := values(map[string]string{"doc_number": "105", "title": "{{body}} <b>"})
	out, err := tpl.RenderLetter(val, ParseMarkdown("Salam <&> {{field.x}}\nsətir\tvə\n\n- **bənd**"), false)
	if err != nil {
		t.Fatal(err)
	}
	e := entries(t, out)
	doc := e["word/document.xml"]
	for _, want := range []string{
		"№ 105",
		// The paragraph's settings and the run's font, the placeholder run's bold dropped.
		`<w:p><w:pPr><w:spacing w:after="120"/><w:jc w:val="both"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Arial"/><w:sz w:val="24"/></w:rPr><w:t xml:space="preserve">Salam &lt;&amp;&gt; {{field.x}}</w:t><w:br/><w:t xml:space="preserve">sətir</w:t><w:tab/><w:t xml:space="preserve">və</w:t></w:r></w:p>`,
		// A list item: hanging indent before jc, the bullet, bold after the fonts.
		`<w:pPr><w:spacing w:after="120"/><w:ind w:left="720" w:hanging="360"/><w:jc w:val="both"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Arial"/><w:sz w:val="24"/></w:rPr><w:t xml:space="preserve">•</w:t><w:tab/></w:r><w:r><w:rPr><w:rFonts w:ascii="Arial"/><w:b/><w:bCs/><w:sz w:val="24"/></w:rPr><w:t xml:space="preserve">bənd</w:t></w:r>`,
		"Direktor",
	} {
		if !strings.Contains(doc, want) {
			t.Fatalf("document lacks %q:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "{{body}}") || strings.Contains(doc, bodyMarker) {
		t.Fatalf("placeholder left:\n%s", doc)
	}
	// A value that looks like the placeholder stays text.
	if h := e["word/header1.xml"]; !strings.Contains(h, "FinTez {{body}} &lt;b&gt;") {
		t.Fatalf("header: %s", h)
	}

	// An empty letter is one empty paragraph in the body's place.
	out, err = tpl.RenderLetter(val, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if doc := entries(t, out)["word/document.xml"]; !strings.Contains(doc, `<w:p><w:pPr><w:spacing w:after="120"/><w:jc w:val="both"/></w:pPr></w:p>`) {
		t.Fatalf("empty letter:\n%s", doc)
	}
	// The other placeholders still need values.
	if _, err := tpl.RenderLetter(values(map[string]string{"title": "x"}), nil, false); err == nil {
		t.Fatal("missing doc_number rendered")
	}
}

func TestRenderLetterSectionBreak(t *testing.T) {
	sect := `<w:sectPr><w:pgSz w:w="11906"/></w:sectPr>`
	tpl, err := Parse(docx(t, `<w:p><w:pPr>`+sect+`</w:pPr><w:r><w:t>{{body}}</w:t></w:r></w:p>`+para("next")))
	if err != nil {
		t.Fatal(err)
	}
	out, err := tpl.RenderLetter(values(nil), ParseMarkdown("a\n\nb"), false)
	if err != nil {
		t.Fatal(err)
	}
	doc := entries(t, out)["word/document.xml"]
	if strings.Count(doc, "<w:sectPr>") != 1 || !strings.Contains(doc, "b</w:t></w:r></w:p>") ||
		!strings.Contains(doc, `<w:p><w:pPr>`+sect+`</w:pPr><w:r><w:t xml:space="preserve">b`) {
		t.Fatalf("section break not on the last paragraph:\n%s", doc)
	}
}

func TestParseRefusesMisplacedBody(t *testing.T) {
	for name, tc := range map[string][]byte{
		"not alone": docx(t, para("Mətn: {{body}}")),
		"twice":     docx(t, para("{{body}}")+para("{{body}}")),
		"filter":    docx(t, para("{{body | upper}}")),
		"header": docx(t, para("x"), entry{"word/header1.xml",
			`<w:hdr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` + para("{{body}}") + `</w:hdr>`}),
	} {
		if _, err := Parse(tc); err == nil || !strings.Contains(err.Error(), "{{body}}") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	tpl, err := Parse(docx(t, para("{{title}}")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tpl.RenderLetter(values(map[string]string{"title": "x"}), nil, false); err == nil {
		t.Fatal("a template without {{body}} rendered as a letter")
	}
}

// TestMarkdownCases: the cases the web editor's parser shares (ADR-0115),
// so what the sheet shows is what the export prints. They live in web/ so the
// web image, built from web/ alone, has them for its type check.
func TestMarkdownCases(t *testing.T) {
	raw, err := os.ReadFile("../../web/src/lib/letter-markdown-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	type span struct {
		Text   string `json:"text"`
		Bold   bool   `json:"bold"`
		Italic bool   `json:"italic"`
	}
	type block struct {
		Kind   string `json:"kind"`
		Number int    `json:"number"`
		Align  string `json:"align"`
		Size   int    `json:"size"`
		Spans  []span `json:"spans"`
	}
	var file struct {
		Cases []struct {
			MD     string  `json:"md"`
			Blocks []block `json:"blocks"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	kinds := map[string]BlockKind{"p": Paragraph, "bullet": Bullet, "numbered": Numbered}
	for _, c := range file.Cases {
		want := []Block{}
		for _, b := range c.Blocks {
			k, ok := kinds[b.Kind]
			if !ok {
				t.Fatalf("%q: unknown kind %q", c.MD, b.Kind)
			}
			var spans []Span
			for _, s := range b.Spans {
				spans = append(spans, Span(s))
			}
			want = append(want, Block{Kind: k, Number: b.Number, Align: Align(b.Align), Size: b.Size, Spans: spans})
		}
		got := ParseMarkdown(c.MD)
		if len(got) == 0 && len(want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q:\n got  %#v\n want %#v", c.MD, got, want)
		}
	}
}

// TestRenderLetterAlign: a block's alignment replaces the letterhead
// paragraph's jc in its place in the schema's order; a block without one
// keeps the letterhead's (ADR-0137).
func TestRenderLetterAlign(t *testing.T) {
	tpl, err := Parse(docx(t, letterPara))
	if err != nil {
		t.Fatal(err)
	}
	body := ParseMarkdown("{align=center} Başlıq\n\nmətn\n\n{align=right}\\\n\n- {align=right} bənd\n\n{align=left} sol\n\n{align=justify} hər iki")
	out, err := tpl.RenderLetter(values(map[string]string{}), body, false)
	if err != nil {
		t.Fatal(err)
	}
	doc := entries(t, out)["word/document.xml"]
	for _, want := range []string{
		`<w:p><w:pPr><w:spacing w:after="120"/><w:jc w:val="center"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Arial"/><w:sz w:val="24"/></w:rPr><w:t xml:space="preserve">Başlıq</w:t>`,
		`<w:p><w:pPr><w:spacing w:after="120"/><w:jc w:val="both"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Arial"/><w:sz w:val="24"/></w:rPr><w:t xml:space="preserve">mətn</w:t>`,
		`<w:p><w:pPr><w:spacing w:after="120"/><w:jc w:val="right"/></w:pPr></w:p>`,
		`<w:pPr><w:spacing w:after="120"/><w:ind w:left="720" w:hanging="360"/><w:jc w:val="right"/></w:pPr>`,
		`<w:jc w:val="left"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Arial"/><w:sz w:val="24"/></w:rPr><w:t xml:space="preserve">sol</w:t>`,
		`<w:jc w:val="both"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Arial"/><w:sz w:val="24"/></w:rPr><w:t xml:space="preserve">hər iki</w:t>`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("missing %s\nin %s", want, doc)
		}
	}
	if n := strings.Count(doc, "<w:jc "); n != 6 {
		t.Errorf("%d jc elements, want one per paragraph (6)", n)
	}
}

// TestRenderLetterSize: a block's font size (ADR-0156) replaces the
// letterhead's in its runs and its paragraph mark; the others keep it.
func TestRenderLetterSize(t *testing.T) {
	tpl, err := Parse(docx(t, letterPara))
	if err != nil {
		t.Fatal(err)
	}
	body := ParseMarkdown("{align=center size=14} **Başlıq**\n\nmətn\n\n{size=9}\\\n\n- {size=9} bənd")
	out, err := tpl.RenderLetter(values(map[string]string{}), body, false)
	if err != nil {
		t.Fatal(err)
	}
	doc := entries(t, out)["word/document.xml"]
	for _, want := range []string{
		`<w:jc w:val="center"/><w:rPr><w:sz w:val="28"/><w:szCs w:val="28"/></w:rPr></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Arial"/><w:b/><w:bCs/><w:sz w:val="28"/><w:szCs w:val="28"/></w:rPr><w:t xml:space="preserve">Başlıq</w:t>`,
		`<w:jc w:val="both"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Arial"/><w:sz w:val="24"/></w:rPr><w:t xml:space="preserve">mətn</w:t>`,
		`<w:jc w:val="both"/><w:rPr><w:sz w:val="18"/><w:szCs w:val="18"/></w:rPr></w:pPr></w:p>`,
		`<w:sz w:val="18"/><w:szCs w:val="18"/></w:rPr><w:t xml:space="preserve">•</w:t>`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("missing %s\nin %s", want, doc)
		}
	}
}

func TestWithSize(t *testing.T) {
	const sz = `<w:sz w:val="28"/><w:szCs w:val="28"/>`
	for _, c := range []struct{ in, want string }{
		{"", sz},
		{`<w:rFonts w:ascii="Arial"/><w:color w:val="000000"/><w:sz w:val="24"/><w:szCs w:val="24"/><w:lang w:bidi="ar-KW"/>`,
			`<w:rFonts w:ascii="Arial"/><w:color w:val="000000"/>` + sz + `<w:lang w:bidi="ar-KW"/>`},
		{`<w:b/><w:rPrChange w:id="1"><w:rPr><w:sz w:val="20"/></w:rPr></w:rPrChange>`,
			`<w:b/>` + sz + `<w:rPrChange w:id="1"><w:rPr><w:sz w:val="20"/></w:rPr></w:rPrChange>`},
	} {
		if got := withSize(c.in, 14); got != c.want {
			t.Errorf("withSize(%s)\n got  %s\n want %s", c.in, got, c.want)
		}
	}
	for _, c := range []struct{ in, want string }{
		{"", `<w:pPr><w:rPr>` + sz + `</w:rPr></w:pPr>`},
		{`<w:pPr/>`, `<w:pPr><w:rPr>` + sz + `</w:rPr></w:pPr>`},
		{`<w:pPr><w:jc w:val="both"/><w:rPr><w:b/><w:sz w:val="24"/></w:rPr></w:pPr>`,
			`<w:pPr><w:jc w:val="both"/><w:rPr><w:b/>` + sz + `</w:rPr></w:pPr>`},
		{`<w:pPr><w:jc w:val="both"/><w:pPrChange w:id="1"><w:pPr/></w:pPrChange></w:pPr>`,
			`<w:pPr><w:jc w:val="both"/><w:rPr>` + sz + `</w:rPr><w:pPrChange w:id="1"><w:pPr/></w:pPrChange></w:pPr>`},
	} {
		if got := withMarkSize(c.in, 14); got != c.want {
			t.Errorf("withMarkSize(%s)\n got  %s\n want %s", c.in, got, c.want)
		}
	}
}

func TestWithJc(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"", `<w:pPr><w:jc w:val="center"/></w:pPr>`},
		{"<w:pPr/>", `<w:pPr><w:jc w:val="center"/></w:pPr>`},
		{`<w:pPr><w:spacing w:after="0"/></w:pPr>`, `<w:pPr><w:spacing w:after="0"/><w:jc w:val="center"/></w:pPr>`},
		{`<w:pPr><w:jc w:val="both"/><w:rPr><w:b/></w:rPr></w:pPr>`, `<w:pPr><w:jc w:val="center"/><w:rPr><w:b/></w:rPr></w:pPr>`},
		{`<w:pPr><w:ind w:left="1"/><w:outlineLvl w:val="0"/><w:pPrChange w:id="1"><w:pPr><w:jc w:val="left"/></w:pPr></w:pPrChange></w:pPr>`,
			`<w:pPr><w:ind w:left="1"/><w:jc w:val="center"/><w:outlineLvl w:val="0"/><w:pPrChange w:id="1"><w:pPr><w:jc w:val="left"/></w:pPr></w:pPrChange></w:pPr>`},
	} {
		if got := withJc(c.in, "center"); got != c.want {
			t.Errorf("withJc(%s)\n got  %s\n want %s", c.in, got, c.want)
		}
	}
}
