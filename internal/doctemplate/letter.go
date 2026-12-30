package doctemplate

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
)

// Letters (ADR-0111): a letterhead template has one {{body}} placeholder,
// alone in its paragraph of the main document. Rendering replaces that
// paragraph with the letter's text, one Word paragraph per body block, each
// taking the placeholder paragraph's settings (alignment, spacing, indent)
// and the placeholder run's font.

// BodyPlaceholder is the name of the letter text placeholder.
const BodyPlaceholder = "body"

// bodyMarker stands in for the body paragraph while the rest of the part is
// filled. Filled values are escaped text inside <w:t>, so they can never
// produce it.
const bodyMarker = "<!--nebula:body-->"

var (
	paraOpenRe = regexp.MustCompile(`<w:p[\s>/]`)
	runOpenRe  = regexp.MustCompile(`<w:r[\s>]`)
	pPrRe      = regexp.MustCompile(`(?s)^<w:pPr\b[^>]*>.*?</w:pPr>|^<w:pPr\b[^>]*/>`)
	rPrRe      = regexp.MustCompile(`(?s)<w:rPr\b[^>]*>(.*?)</w:rPr>|<w:rPr\b[^>]*/>`)
	sectPrRe   = regexp.MustCompile(`(?s)<w:sectPr\b.*?</w:sectPr>|<w:sectPr\b[^>]*/>`)
	indRe      = regexp.MustCompile(`<w:ind\b[^>]*/>|(?s)<w:ind\b[^>]*>.*?</w:ind>`)
	emphRe     = regexp.MustCompile(`<w:(?:b|bCs|i|iCs)\b[^>]*/>`)
	// The run properties that come before b/i in the schema's order.
	rPrHeadRe = regexp.MustCompile(`^(?:\s*<w:(?:rStyle|rFonts)\b[^>]*/>)*`)
	// The paragraph properties that come after ind in the schema's order.
	pPrTailRe = regexp.MustCompile(`<w:(?:contextualSpacing|mirrorIndents|suppressOverlap|jc|textDirection|textAlignment|textboxTightWrap|outlineLvl|divId|cnfStyle|rPr|sectPr|pPrChange)\b`)
	// The paragraph properties that come after jc in the schema's order.
	jcTailRe = regexp.MustCompile(`<w:(?:textDirection|textAlignment|textboxTightWrap|outlineLvl|divId|cnfStyle|rPr|sectPr|pPrChange)\b`)
	// The font size, and the run properties that come after it in the
	// schema's order.
	szElemRe = regexp.MustCompile(`<w:szC?s?\b[^>]*/>`)
	szTailRe = regexp.MustCompile(`<w:(?:highlight|u|effect|bdr|shd|fitText|vertAlign|rtl|cs|em|lang|eastAsianLayout|specVanish|oMath|rPrChange)\b`)
	jcElemRe = regexp.MustCompile(`<w:jc\b[^>]*/>|(?s)<w:jc\b[^>]*>.*?</w:jc>`)
)

// jcValue is a paragraph alignment as Word writes it (ST_Jc). left and right
// rather than start and end: LibreOffice, which makes the PDF, reads both.
var jcValue = map[Align]string{AlignLeft: "left", AlignCenter: "center", AlignRight: "right", AlignJustify: "both"}

// HasBody reports whether the template has the letter text placeholder.
func (t *Template) HasBody() bool {
	for _, p := range t.placeholders {
		if p.Name == BodyPlaceholder {
			return true
		}
	}
	return false
}

// checkBody is called by scan for each {{body}} found.
func (t *Template) checkBody(part, paraText, match string, filter string) error {
	switch {
	case part != "word/document.xml":
		return bad("{{body}} must be in the main text, not in a header, footer or note")
	case filter != "":
		return bad("{{body}} takes no filter")
	case strings.TrimSpace(paraText) != match:
		return bad("{{body}} must be alone in its paragraph")
	case t.bodies > 0:
		return bad("{{body}} may appear only once")
	}
	t.bodies++
	return nil
}

// RenderLetter fills a letterhead: body goes where {{body}} is, every other
// placeholder must have a value as in Render. signed keeps the signature and
// seal images (a letterhead with direct signing, ADR-0113); otherwise they
// are dropped as in a draft.
func (t *Template) RenderLetter(value Value, body []Block, signed bool) ([]byte, error) {
	if !t.HasBody() {
		return nil, bad("the template has no {{body}} placeholder")
	}
	if body == nil {
		body = []Block{}
	}
	return t.render(value, signed, body)
}

// cutBody replaces the body paragraph with bodyMarker and returns the part
// and the paragraph's properties and the placeholder run's properties.
func cutBody(part []byte) (out []byte, pPr, rPr string, ok bool) {
	for _, para := range paragraphs(part) {
		m := placeholderRe.FindStringSubmatch(para.text())
		if m == nil || m[1] != BodyPlaceholder || strings.TrimSpace(para.text()) != m[0] {
			continue
		}
		first, last := para[0].start, para[len(para)-1].end
		opens := paraOpenRe.FindAllIndex(part[:first], -1)
		if len(opens) == 0 {
			return part, "", "", false
		}
		start := opens[len(opens)-1][0]
		closeAt := bytes.Index(part[last:], []byte("</w:p>"))
		if closeAt < 0 {
			return part, "", "", false
		}
		end := last + closeAt + len("</w:p>")
		// The paragraph's own properties come first after its start tag.
		gt := bytes.IndexByte(part[start:], '>')
		inner := part[start+gt+1 : first]
		pPr = pPrRe.FindString(strings.TrimLeft(string(inner), " \t\r\n"))
		// The properties of the run the placeholder starts in.
		if runs := runOpenRe.FindAllIndex(part[:first], -1); len(runs) > 0 && runs[len(runs)-1][0] > start {
			if rm := rPrRe.FindStringSubmatch(string(part[runs[len(runs)-1][0]:first])); rm != nil {
				rPr = rm[1]
			}
		}
		out = make([]byte, 0, len(part))
		out = append(out, part[:start]...)
		out = append(out, bodyMarker...)
		out = append(out, part[end:]...)
		return out, pPr, rPr, true
	}
	return part, "", "", false
}

// bodyXML is the letter text as Word paragraphs.
func bodyXML(blocks []Block, pPr, rPr string) []byte {
	if len(blocks) == 0 {
		blocks = []Block{{}}
	}
	// A section break carried by the placeholder paragraph ends the section
	// after the last paragraph of the text, not after each one.
	sect := sectPrRe.FindString(pPr)
	basePPr := sectPrRe.ReplaceAllString(pPr, "")
	baseRPr := emphRe.ReplaceAllString(rPr, "")
	var b bytes.Buffer
	for i, blk := range blocks {
		ppr, rpr := basePPr, baseRPr
		if blk.Kind != Paragraph {
			ppr = withIndent(ppr)
		}
		if jc, ok := jcValue[blk.Align]; ok {
			ppr = withJc(ppr, jc)
		}
		if blk.Size > 0 {
			ppr, rpr = withMarkSize(ppr, blk.Size), withSize(rpr, blk.Size)
		}
		if i == len(blocks)-1 && sect != "" {
			ppr = withSect(ppr, sect)
		}
		b.WriteString("<w:p>")
		b.WriteString(ppr)
		switch blk.Kind {
		case Bullet:
			writeRun(&b, rpr, Span{Text: "•\t"})
		case Numbered:
			writeRun(&b, rpr, Span{Text: strconv.Itoa(blk.Number) + ".\t"})
		}
		for _, s := range blk.Spans {
			writeRun(&b, rpr, s)
		}
		b.WriteString("</w:p>")
	}
	return b.Bytes()
}

// withIndent gives a list item a hanging indent: the marker and a tab, the
// text aligned after it.
func withIndent(pPr string) string {
	const ind = `<w:ind w:left="720" w:hanging="360"/>`
	if pPr == "" || strings.HasSuffix(pPr, "/>") && !strings.Contains(pPr, "</w:pPr>") {
		return "<w:pPr>" + ind + "</w:pPr>"
	}
	pPr = indRe.ReplaceAllString(pPr, "")
	body := strings.TrimSuffix(pPr, "</w:pPr>")
	gt := strings.IndexByte(body, '>') + 1
	if loc := pPrTailRe.FindStringIndex(body[gt:]); loc != nil {
		at := gt + loc[0]
		return body[:at] + ind + body[at:] + "</w:pPr>"
	}
	return body + ind + "</w:pPr>"
}

// withJc sets a paragraph's alignment (ADR-0137), replacing the one the
// letterhead's paragraph has. A tracked change's old properties
// (pPrChange) are left as they are.
func withJc(pPr, val string) string {
	jc := `<w:jc w:val="` + val + `"/>`
	if pPr == "" || !strings.Contains(pPr, "</w:pPr>") {
		return "<w:pPr>" + jc + "</w:pPr>"
	}
	body := strings.TrimSuffix(pPr, "</w:pPr>")
	tail := ""
	if i := strings.Index(body, "<w:pPrChange"); i >= 0 {
		body, tail = body[:i], body[i:]
	}
	body = jcElemRe.ReplaceAllString(body, "")
	gt := strings.IndexByte(body, '>') + 1
	if loc := jcTailRe.FindStringIndex(body[gt:]); loc != nil {
		at := gt + loc[0]
		return body[:at] + jc + body[at:] + tail + "</w:pPr>"
	}
	return body + jc + tail + "</w:pPr>"
}

// withSize sets the font size, in points, of a run's properties (ADR-0156),
// replacing the one the letterhead's text has.
func withSize(rPr string, pt int) string {
	half := strconv.Itoa(2 * pt)
	sz := `<w:sz w:val="` + half + `"/><w:szCs w:val="` + half + `"/>`
	tail := ""
	if i := strings.Index(rPr, "<w:rPrChange"); i >= 0 {
		rPr, tail = rPr[:i], rPr[i:]
	}
	rPr = szElemRe.ReplaceAllString(rPr, "")
	if loc := szTailRe.FindStringIndex(rPr); loc != nil {
		return rPr[:loc[0]] + sz + rPr[loc[0]:] + tail
	}
	return rPr + sz + tail
}

// withMarkSize sets the font size of a paragraph's mark: it is what makes an
// empty paragraph as tall as its text would be.
func withMarkSize(pPr string, pt int) string {
	if pPr == "" || !strings.Contains(pPr, "</w:pPr>") {
		return "<w:pPr><w:rPr>" + withSize("", pt) + "</w:rPr></w:pPr>"
	}
	body, tail := strings.TrimSuffix(pPr, "</w:pPr>"), ""
	if i := strings.Index(body, "<w:pPrChange"); i >= 0 {
		body, tail = body[:i], body[i:]
	}
	if loc := rPrRe.FindStringSubmatchIndex(body); loc != nil {
		inner := ""
		if loc[2] >= 0 {
			inner = body[loc[2]:loc[3]]
		}
		return body[:loc[0]] + "<w:rPr>" + withSize(inner, pt) + "</w:rPr>" + body[loc[1]:] + tail + "</w:pPr>"
	}
	return body + "<w:rPr>" + withSize("", pt) + "</w:rPr>" + tail + "</w:pPr>"
}

func withSect(pPr, sect string) string {
	if pPr == "" || !strings.Contains(pPr, "</w:pPr>") {
		return "<w:pPr>" + sect + "</w:pPr>"
	}
	// sectPr comes after rPr, before pPrChange.
	if i := strings.Index(pPr, "<w:pPrChange"); i >= 0 {
		return pPr[:i] + sect + pPr[i:]
	}
	return strings.TrimSuffix(pPr, "</w:pPr>") + sect + "</w:pPr>"
}

// writeRun writes one run of the given text: line breaks and tabs become
// their Word elements, the text is escaped.
func writeRun(b *bytes.Buffer, rPr string, s Span) {
	if s.Text == "" {
		return
	}
	b.WriteString("<w:r>")
	props := rPr
	if s.Bold || s.Italic {
		var emph string
		if s.Bold {
			emph += "<w:b/><w:bCs/>"
		}
		if s.Italic {
			emph += "<w:i/><w:iCs/>"
		}
		head := rPrHeadRe.FindString(props)
		props = head + emph + props[len(head):]
	}
	if props != "" {
		b.WriteString("<w:rPr>" + props + "</w:rPr>")
	}
	for li, line := range strings.Split(s.Text, "\n") {
		if li > 0 {
			b.WriteString("<w:br/>")
		}
		for ti, piece := range strings.Split(line, "\t") {
			if ti > 0 {
				b.WriteString("<w:tab/>")
			}
			if piece != "" {
				b.WriteString(`<w:t xml:space="preserve">` + escape(piece) + "</w:t>")
			}
		}
	}
	b.WriteString("</w:r>")
}
