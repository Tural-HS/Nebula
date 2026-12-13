package doctemplate

import (
	"regexp"
	"strconv"
	"strings"
)

// A letter is written on its sheet (ADR-0115): the server renders the
// letterhead with marker paragraphs where the text goes and the browser cuts
// the page around them. What the PDF cannot tell reliably (the font's name,
// the alignment, the right edge of the text) comes from the .docx.

// Sheet markers: the body of the sheet rendering is two paragraphs, the
// first of two lines. Their positions in the PDF give the text's top, line
// pitch, paragraph gap, left edge and first-line indent.
const (
	SheetMarkerA = "NEBULABODYA"
	SheetMarkerB = "NEBULABODYB"
	SheetMarkerC = "NEBULABODYC"
)

// SheetBody is the body of a sheet rendering.
func SheetBody() []Block {
	return []Block{
		{Kind: Paragraph, Spans: []Span{{Text: SheetMarkerA + "\n" + SheetMarkerB}}},
		{Kind: Paragraph, Spans: []Span{{Text: SheetMarkerC}}},
	}
}

// Layout is what the .docx says about a letter's text. Lengths are in
// points from the page's left edge; zero means unknown.
type Layout struct {
	Font  string `json:"font"`  // "Times New Roman"; "" unknown
	Align string `json:"align"` // left, center, right, justify
	// SizePt is the text's font size; the PDF measurement is preferred.
	SizePt      float64 `json:"size_pt"`
	PageWidthPt float64 `json:"page_width_pt"`
	// MarginLeftPt is the page's left margin: list items are indented from
	// it (withIndent), not from the paragraph's own indent.
	MarginLeftPt float64 `json:"margin_left_pt"`
	// RightPt is the right edge of the text: the page width less the right
	// margin and the paragraph's right indent.
	RightPt float64 `json:"right_pt"`
}

var (
	jcRe       = regexp.MustCompile(`<w:jc\b[^>]*\bw:val="([^"]*)"`)
	indRightRe = regexp.MustCompile(`<w:ind\b[^>]*\bw:(?:right|end)="(-?\d+)"`)
	pStyleRe   = regexp.MustCompile(`<w:pStyle\b[^>]*\bw:val="([^"]*)"`)
	pgSzWRe    = regexp.MustCompile(`<w:pgSz\b[^>]*\bw:w="(\d+)"`)
	pgMarRe    = regexp.MustCompile(`<w:pgMar\b[^>]*>`)
	szRe       = regexp.MustCompile(`<w:sz\b[^>]*\bw:val="(\d+)"`)
	rFontsRe   = regexp.MustCompile(`<w:rFonts\b[^>]*>`)
	styleRe    = regexp.MustCompile(`(?s)<w:style\b([^>]*)>(.*?)</w:style>`)
	styleIDRe  = regexp.MustCompile(`\bw:styleId="([^"]*)"`)
	basedOnRe  = regexp.MustCompile(`<w:basedOn\b[^>]*\bw:val="([^"]*)"`)
	defaultsRe = regexp.MustCompile(`(?s)<w:docDefaults\b.*?</w:docDefaults>`)
	pPrDefRe   = regexp.MustCompile(`(?s)<w:pPrDefault\b.*?</w:pPrDefault>`)
	rPrDefRe   = regexp.MustCompile(`(?s)<w:rPrDefault\b.*?</w:rPrDefault>`)
)

// BodyLayout reads the layout of the {{body}} paragraph: its own settings
// first, then its paragraph style and the styles it is based on, the default
// paragraph style, the document defaults; the font through the theme.
func (t *Template) BodyLayout() Layout {
	doc := t.parts["word/document.xml"]
	cut, pPr, rPr, ok := cutBody(doc)
	if !ok {
		return Layout{}
	}
	// The section the body is in ends with the first section break after it.
	sect := ""
	if at := strings.Index(string(cut), bodyMarker); at >= 0 {
		sect = sectPrRe.FindString(string(cut[at:]))
	}
	if sect == "" {
		sect = sectPrRe.FindString(pPr)
	}
	chain := t.styleChain(pPr)
	l := Layout{
		Align: alignName(first(jcRe, append([]string{pPr}, chain.pPrs...))),
		Font:  t.fontName(append([]string{rPr}, chain.rPrs...)),
	}
	if sz := first(szRe, append([]string{rPr}, chain.rPrs...)); sz != "" {
		if half, err := strconv.ParseFloat(sz, 64); err == nil {
			l.SizePt = half / 2
		}
	}
	if w := pgSzWRe.FindStringSubmatch(sect); w != nil {
		l.PageWidthPt = twip(w[1])
	}
	mar := pgMarRe.FindString(sect)
	l.MarginLeftPt = twip(attr(mar, "left"))
	if l.PageWidthPt > 0 {
		right := twip(attr(mar, "right")) + twip(first(indRightRe, append([]string{pPr}, chain.pPrs...)))
		l.RightPt = l.PageWidthPt - right
	}
	return l
}

type styleProps struct{ pPrs, rPrs []string }

// styleChain lists the paragraph and run properties the body paragraph
// inherits, nearest first: its style and the styles it is based on (or the
// default paragraph style), then the document defaults.
func (t *Template) styleChain(pPr string) styleProps {
	var out styleProps
	styles := map[string]string{}
	var def string
	for _, m := range styleRe.FindAllStringSubmatch(string(t.styles), -1) {
		if !strings.Contains(m[1], `w:type="paragraph"`) {
			continue
		}
		if id := styleIDRe.FindStringSubmatch(m[1]); id != nil {
			styles[id[1]] = m[2]
			if strings.Contains(m[1], `w:default="1"`) || strings.Contains(m[1], `w:default="true"`) {
				def = id[1]
			}
		}
	}
	id := def
	if m := pStyleRe.FindStringSubmatch(pPr); m != nil {
		id = m[1]
	}
	for seen := map[string]bool{}; id != "" && !seen[id]; {
		seen[id] = true
		body, ok := styles[id]
		if !ok {
			break
		}
		out.pPrs = append(out.pPrs, section(body, "w:pPr"))
		out.rPrs = append(out.rPrs, section(body, "w:rPr"))
		id = ""
		if m := basedOnRe.FindStringSubmatch(body); m != nil {
			id = m[1]
		}
	}
	defaults := defaultsRe.FindString(string(t.styles))
	out.pPrs = append(out.pPrs, pPrDefRe.FindString(defaults))
	out.rPrs = append(out.rPrs, rPrDefRe.FindString(defaults))
	return out
}

// section is the first <tag>…</tag> in s.
func section(s, tag string) string {
	start := strings.Index(s, "<"+tag+">")
	if start < 0 {
		start = strings.Index(s, "<"+tag+" ")
	}
	if start < 0 {
		return ""
	}
	end := strings.Index(s[start:], "</"+tag+">")
	if end < 0 {
		return ""
	}
	return s[start : start+end+len(tag)+3]
}

// fontName is the Latin font of the nearest rFonts that names one, through
// the theme for a theme font.
func (t *Template) fontName(rPrs []string) string {
	for _, rPr := range rPrs {
		f := rFontsRe.FindString(rPr)
		if f == "" {
			continue
		}
		for _, a := range []string{"ascii", "hAnsi"} {
			if name := attr(f, a); name != "" {
				return name
			}
		}
		for _, a := range []string{"asciiTheme", "hAnsiTheme"} {
			if theme := attr(f, a); theme != "" {
				return t.themeFont(theme)
			}
		}
	}
	return ""
}

var (
	majorFontRe = regexp.MustCompile(`(?s)<a:majorFont>.*?<a:latin\b[^>]*\btypeface="([^"]*)"`)
	minorFontRe = regexp.MustCompile(`(?s)<a:minorFont>.*?<a:latin\b[^>]*\btypeface="([^"]*)"`)
)

func (t *Template) themeFont(theme string) string {
	re := minorFontRe
	if strings.HasPrefix(theme, "major") {
		re = majorFontRe
	}
	if m := re.FindSubmatch(t.theme); m != nil {
		return unescape(string(m[1]))
	}
	return ""
}

// first is the first capture of re in the nearest props that have it.
func first(re *regexp.Regexp, props []string) string {
	for _, p := range props {
		if m := re.FindStringSubmatch(p); m != nil {
			return m[1]
		}
	}
	return ""
}

// attr is the value of w:<name> in one element's start tag.
func attr(tag, name string) string {
	m := regexp.MustCompile(`\bw:` + name + `="([^"]*)"`).FindStringSubmatch(tag)
	if m == nil {
		return ""
	}
	return unescape(m[1])
}

// twip turns twentieths of a point into points.
func twip(s string) float64 {
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return n / 20
}

func alignName(jc string) string {
	switch jc {
	case "both", "distribute", "lowKashida", "mediumKashida", "highKashida", "thaiDistribute":
		return "justify"
	case "center":
		return "center"
	case "right", "end":
		return "right"
	}
	return "left"
}
