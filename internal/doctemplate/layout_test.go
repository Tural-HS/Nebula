package doctemplate

import (
	"strings"
	"testing"
)

const sect = `<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="142" w:right="567" w:bottom="567" w:left="1134" w:header="142" w:footer="709" w:gutter="0"/></w:sectPr>`

func TestBodyLayoutFromParagraph(t *testing.T) {
	tpl, err := Parse(docx(t, para("№ {{doc_number}}")+letterPara+para("Direktor")+sect))
	if err != nil {
		t.Fatal(err)
	}
	got := tpl.BodyLayout()
	want := Layout{Font: "Arial", Align: "justify", SizePt: 12, PageWidthPt: 595.3, MarginLeftPt: 56.7, RightPt: 595.3 - 28.35}
	if !near(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestBodyLayoutFromStyles(t *testing.T) {
	body := `<w:p><w:pPr><w:pStyle w:val="Letter"/><w:ind w:left="0" w:right="283"/></w:pPr><w:r><w:t>{{body}}</w:t></w:r></w:p>` + sect
	styles := `<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:asciiTheme="minorHAnsi"/><w:sz w:val="22"/></w:rPr></w:rPrDefault></w:docDefaults>` +
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:pPr><w:jc w:val="center"/></w:pPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Letter"><w:name w:val="Letter"/><w:basedOn w:val="Normal"/><w:rPr><w:sz w:val="28"/></w:rPr></w:style>` +
		`</w:styles>`
	theme := `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:themeElements><a:fontScheme name="x">` +
		`<a:majorFont><a:latin typeface="Cambria"/></a:majorFont><a:minorFont><a:latin typeface="Calibri"/></a:minorFont>` +
		`</a:fontScheme></a:themeElements></a:theme>`
	tpl, err := Parse(docx(t, body, entry{"word/styles.xml", styles}, entry{"word/theme/theme1.xml", theme}))
	if err != nil {
		t.Fatal(err)
	}
	got := tpl.BodyLayout()
	// Size from the style, alignment from the style it is based on, the
	// font from the defaults through the theme, the right indent its own.
	want := Layout{Font: "Calibri", Align: "center", SizePt: 14, PageWidthPt: 595.3, MarginLeftPt: 56.7, RightPt: 595.3 - 28.35 - 14.15}
	if !near(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestBodyLayoutUnknown(t *testing.T) {
	tpl, err := Parse(docx(t, para("{{body}}")))
	if err != nil {
		t.Fatal(err)
	}
	// No section, styles or alignment: what is unknown stays zero.
	if got := tpl.BodyLayout(); got != (Layout{Align: "left"}) {
		t.Fatalf("got %+v", got)
	}
	tpl, err = Parse(docx(t, para("{{title}}")))
	if err != nil {
		t.Fatal(err)
	}
	if got := tpl.BodyLayout(); got != (Layout{}) {
		t.Fatalf("no body: got %+v", got)
	}
}

func TestSheetBodyRenders(t *testing.T) {
	tpl, err := Parse(docx(t, letterPara+sect))
	if err != nil {
		t.Fatal(err)
	}
	out, err := tpl.RenderLetter(values(nil), SheetBody(), false)
	if err != nil {
		t.Fatal(err)
	}
	doc := entries(t, out)["word/document.xml"]
	for _, want := range []string{SheetMarkerA + "</w:t><w:br/>", SheetMarkerB, SheetMarkerC} {
		if !strings.Contains(doc, want) {
			t.Fatalf("missing %q in %s", want, doc)
		}
	}
	if strings.Count(doc, "<w:p>") != 2 {
		t.Fatalf("want two paragraphs: %s", doc)
	}
}

func near(a, b Layout) bool {
	eq := func(x, y float64) bool { return x-y < 0.01 && y-x < 0.01 }
	return a.Font == b.Font && a.Align == b.Align && eq(a.SizePt, b.SizePt) && eq(a.PageWidthPt, b.PageWidthPt) &&
		eq(a.MarginLeftPt, b.MarginLeftPt) && eq(a.RightPt, b.RightPt)
}
