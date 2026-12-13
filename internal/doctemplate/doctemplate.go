// Package doctemplate fills Word (.docx) templates (ADR-0092).
//
// A template is an ordinary .docx with placeholders typed into its text:
// {{field.dl_number}}, {{title | upper}}, {{today}}. Rendering replaces each
// placeholder with its value and leaves everything else in the package
// byte for byte: fonts, images, headers, the layout the author drew in Word.
//
// Images whose Word alt text (description or title) contains
// "nebula:signature" are the signature and seal. A draft rendering keeps
// their place on the page (the layout must not move: text that flows around
// the seal stays where it is) but blanks their image files, so a draft never
// carries the signature, not even inside the zip; only a signed rendering
// keeps the images.
//
// No third-party code: archive/zip, regexp and encoding/xml are enough for
// the subset of OOXML a fill needs, and every byte of an untrusted upload is
// bounded before it is read.
package doctemplate

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// Limits on an uploaded template. A real form letter is tens of kilobytes;
// the sample power of attorney with a seal and a signature is under 1 MiB.
const (
	MaxTemplateBytes  = 10 << 20  // the .docx itself
	maxEntries        = 1000      // zip entries
	maxPartBytes      = 20 << 20  // one uncompressed XML part we rewrite
	maxTotalBytes     = 100 << 20 // all uncompressed entries together
	maxPlaceholderLen = 200
)

// SignatureMarker is the alt text that marks a signature or seal image.
const SignatureMarker = "nebula:signature"

// Placeholder is one {{name | filter}} in a template.
type Placeholder struct {
	Name   string `json:"name"`             // "title", "today", "field.<key>"
	Filter string `json:"filter,omitempty"` // "", "upper", "phone_local"
}

func (p Placeholder) String() string {
	if p.Filter == "" {
		return "{{" + p.Name + "}}"
	}
	return "{{" + p.Name + " | " + p.Filter + "}}"
}

// Filters a placeholder may use.
var filters = map[string]func(string) string{
	"upper":       Upper,
	"phone_local": PhoneLocal,
}

// Error is a template the package refuses, with a message for the person who
// uploaded it.
type Error struct{ Message string }

func (e *Error) Error() string { return e.Message }

func bad(format string, a ...any) error { return &Error{Message: fmt.Sprintf(format, a...)} }

// MissingError lists placeholders that have no value. A legal document with a
// blank where the licence number belongs is worse than no document.
type MissingError struct{ Names []string }

func (e *MissingError) Error() string {
	return "no value for " + strings.Join(e.Names, ", ")
}

// Template is a parsed, validated .docx.
type Template struct {
	raw          []byte
	parts        map[string][]byte // rewritten XML parts, by zip name
	placeholders []Placeholder
	signatures   int
	// signatureMedia are the image files the signature drawings show.
	signatureMedia map[string]bool
	// bodies counts {{body}} placeholders (a letterhead has one, ADR-0111).
	bodies int
	// styles and theme are read only for a letter's layout (ADR-0115).
	styles, theme []byte
}

// Placeholders are the distinct placeholders, in first-seen order.
func (t *Template) Placeholders() []Placeholder { return t.placeholders }

// Signatures is the number of signature images.
func (t *Template) Signatures() int { return t.signatures }

var (
	// textRe matches a run's text element. "<w:t" must be followed by a
	// space or ">", so <w:tab/>, <w:tbl> and <w:tc> do not match.
	textRe = regexp.MustCompile(`<w:t(\s[^>]*)?>([^<]*)</w:t>`)
	// placeholderRe is one placeholder in the concatenated text of a paragraph.
	placeholderRe = regexp.MustCompile(`\{\{\s*([a-z][a-z0-9_]*(?:\.[a-z][a-z0-9_]*)?)\s*(?:\|\s*([a-z_]+)\s*)?\}\}`)
	drawingRe     = regexp.MustCompile(`(?s)<w:drawing>.*?</w:drawing>|<w:pict>.*?</w:pict>|<w:pict\s[^>]*>.*?</w:pict>`)
	docPrRe       = regexp.MustCompile(`<(?:wp:docPr|v:shape|v:imagedata)\b[^>]*>`)
	relRefRe      = regexp.MustCompile(`\br:(?:embed|id|link)="([^"]+)"`)
	relRe         = regexp.MustCompile(`<Relationship\b[^>]*>`)
	attrRe        = regexp.MustCompile(`\b(Id|Target|TargetMode)="([^"]*)"`)
)

// textPart reports whether a zip entry holds document text we fill.
func textPart(name string) bool {
	if name == "word/document.xml" || name == "word/footnotes.xml" || name == "word/endnotes.xml" {
		return true
	}
	dir, file := path.Split(name)
	return dir == "word/" && strings.HasSuffix(file, ".xml") &&
		(strings.HasPrefix(file, "header") || strings.HasPrefix(file, "footer"))
}

// Parse validates an uploaded .docx and finds its placeholders and
// signature images.
func Parse(b []byte) (*Template, error) {
	if len(b) > MaxTemplateBytes {
		return nil, bad("the template is larger than %d MiB", MaxTemplateBytes>>20)
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, bad("not a Word document (.docx)")
	}
	if len(zr.File) > maxEntries {
		return nil, bad("the document has too many parts")
	}
	t := &Template{raw: b, parts: map[string][]byte{}, signatureMedia: map[string]bool{}}
	var total uint64
	seen := map[string]bool{}
	var contentTypes []byte
	for _, f := range zr.File {
		name := f.Name
		if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") ||
			strings.Contains(name, "..") || path.Clean(name) != name {
			return nil, bad("the document has an invalid part name")
		}
		if seen[strings.ToLower(name)] {
			return nil, bad("the document has a duplicate part")
		}
		seen[strings.ToLower(name)] = true
		total += f.UncompressedSize64
		if total > maxTotalBytes {
			return nil, bad("the document is too large when unpacked")
		}
		lower := strings.ToLower(name)
		if strings.HasSuffix(lower, "vbaproject.bin") || strings.HasSuffix(lower, "vbadata.xml") {
			return nil, bad("documents with macros are not accepted")
		}
		if name == "[Content_Types].xml" {
			if contentTypes, err = readEntry(f); err != nil {
				return nil, err
			}
		}
		if name == "word/styles.xml" || name == "word/theme/theme1.xml" {
			body, err := readEntry(f)
			if err != nil {
				return nil, err
			}
			if name == "word/styles.xml" {
				t.styles = body
			} else {
				t.theme = body
			}
		}
		if textPart(name) || strings.HasPrefix(name, "word/_rels/") {
			body, err := readEntry(f)
			if err != nil {
				return nil, err
			}
			t.parts[name] = body
		}
	}
	if contentTypes == nil || t.parts["word/document.xml"] == nil {
		return nil, bad("not a Word document (.docx)")
	}
	if bytes.Contains(bytes.ToLower(contentTypes), []byte("macroenabled")) {
		return nil, bad("documents with macros are not accepted")
	}
	if err := t.scan(zr); err != nil {
		return nil, err
	}
	return t, nil
}

func readEntry(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > maxPartBytes {
		return nil, bad("a document part is too large")
	}
	rc, err := f.Open()
	if err != nil {
		return nil, bad("the document is damaged")
	}
	defer func() { _ = rc.Close() }()
	// The header's size is the sender's claim; the reader is the bound.
	body, err := io.ReadAll(io.LimitReader(rc, maxPartBytes+1))
	if err != nil || len(body) > maxPartBytes {
		return nil, bad("the document is damaged or a part is too large")
	}
	return body, nil
}

// scan collects placeholders and signature images and checks that every
// "{{" in the text starts a well-formed placeholder.
func (t *Template) scan(zr *zip.Reader) error {
	names := make([]string, 0, len(t.parts))
	for name := range t.parts {
		if textPart(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	// document.xml first, so the placeholder order follows the page.
	sort.SliceStable(names, func(i, j int) bool { return names[i] == "word/document.xml" && names[j] != names[i] })
	seen := map[Placeholder]bool{}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	for _, name := range names {
		body := t.parts[name]
		for _, para := range paragraphs(body) {
			text := para.text()
			for _, m := range placeholderRe.FindAllStringSubmatch(text, -1) {
				p := Placeholder{Name: m[1], Filter: m[2]}
				if len(m[0]) > maxPlaceholderLen {
					return bad("placeholder %q is too long", m[0])
				}
				if p.Name == BodyPlaceholder {
					if err := t.checkBody(name, text, m[0], p.Filter); err != nil {
						return err
					}
				} else if p.Filter != "" && filters[p.Filter] == nil {
					return bad("unknown filter %q in %s (known: upper, phone_local)", p.Filter, p)
				}
				if !seen[p] {
					seen[p] = true
					t.placeholders = append(t.placeholders, p)
				}
			}
			rest := placeholderRe.ReplaceAllString(text, "")
			if strings.Contains(rest, "{{") || strings.Contains(rest, "}}") {
				return bad("a placeholder is not written correctly near %q", snippet(rest))
			}
		}
		rels := t.rels(name)
		for _, d := range drawingRe.FindAll(body, -1) {
			if !isSignature(d) {
				continue
			}
			t.signatures++
			for _, m := range relRefRe.FindAllSubmatch(d, -1) {
				target, ok := rels[string(m[1])]
				if !ok {
					continue
				}
				f := files[target]
				if f == nil {
					return bad("a signature image is linked, not embedded")
				}
				ext := strings.ToLower(path.Ext(target))
				if blankImage(ext) == nil {
					return bad("signature images must be PNG or JPEG (found %s)", ext)
				}
				t.signatureMedia[target] = true
			}
		}
	}
	return nil
}

func snippet(s string) string {
	i := strings.Index(s, "{{")
	if i < 0 {
		i = strings.Index(s, "}}")
	}
	lo, hi := max(0, i-20), min(len(s), i+20)
	return strings.ToValidUTF8(s[lo:hi], "")
}

func isSignature(drawing []byte) bool {
	for _, tag := range docPrRe.FindAll(drawing, -1) {
		if bytes.Contains(bytes.ToLower(tag), []byte(SignatureMarker)) {
			return true
		}
	}
	return false
}

// rels maps the relationship ids of an XML part to zip entry names.
func (t *Template) rels(part string) map[string]string {
	dir, file := path.Split(part)
	body := t.parts[dir+"_rels/"+file+".rels"]
	out := map[string]string{}
	for _, rel := range relRe.FindAll(body, -1) {
		var id, target, mode string
		for _, a := range attrRe.FindAllSubmatch(rel, -1) {
			switch string(a[1]) {
			case "Id":
				id = string(a[2])
			case "Target":
				target = string(a[2])
			case "TargetMode":
				mode = string(a[2])
			}
		}
		if id == "" || target == "" || mode == "External" {
			continue
		}
		if strings.HasPrefix(target, "/") {
			out[id] = strings.TrimPrefix(target, "/")
			continue
		}
		out[id] = path.Clean(dir + target)
	}
	return out
}

// Value returns the text for a placeholder (without its filter applied) and
// whether it has one.
type Value func(name string) (string, bool)

// Render fills the template. signed keeps the signature images; a draft
// removes them. Every placeholder must have a non-empty value.
func (t *Template) Render(value Value, signed bool) ([]byte, error) {
	return t.render(value, signed, nil)
}

// render fills the template; a non-nil body is a letter's text for the
// {{body}} paragraph (RenderLetter).
func (t *Template) render(value Value, signed bool, letterText []Block) ([]byte, error) {
	letter := letterText != nil
	vals := map[Placeholder]string{}
	var missing []string
	for _, p := range t.placeholders {
		if letter && p.Name == BodyPlaceholder {
			continue
		}
		v, ok := value(p.Name)
		v = strings.TrimSpace(strings.Join(strings.Fields(v), " "))
		if !ok || v == "" {
			missing = append(missing, p.Name)
			continue
		}
		if p.Filter != "" {
			v = filters[p.Filter](v)
		}
		vals[p] = v
	}
	if len(missing) > 0 {
		return nil, &MissingError{Names: dedupe(missing)}
	}
	zr, err := zip.NewReader(bytes.NewReader(t.raw), int64(len(t.raw)))
	if err != nil {
		return nil, err
	}
	// Word saves a picture of the first page as the package thumbnail, and
	// file managers and mail clients show it: in a draft that picture would
	// still carry the signature. Drafts drop it with its relationship and
	// content-type override.
	var thumbs map[string]bool
	if !signed {
		thumbs = thumbnails(zr)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		switch {
		case thumbs[f.Name]:
			continue
		case len(thumbs) > 0 && (f.Name == "_rels/.rels" || f.Name == "[Content_Types].xml"):
			body, err := readEntry(f)
			if err != nil {
				return nil, err
			}
			body = dropThumbnailRefs(body, thumbs)
			if err := wellFormed(body); err != nil {
				return nil, fmt.Errorf("doctemplate: %s: %w", f.Name, err)
			}
			if err := writeEntry(zw, f, body); err != nil {
				return nil, err
			}
		case textPart(f.Name):
			part := t.parts[f.Name]
			var pPr, rPr string
			cut := false
			if letter && f.Name == "word/document.xml" {
				part, pPr, rPr, cut = cutBody(part)
				if !cut {
					return nil, bad("the {{body}} paragraph was not found")
				}
			}
			body := fill(part, vals)
			if cut {
				body = bytes.Replace(body, []byte(bodyMarker), bodyXML(letterText, pPr, rPr), 1)
			}
			if err := wellFormed(body); err != nil {
				return nil, fmt.Errorf("doctemplate: %s: %w", f.Name, err)
			}
			if err := writeEntry(zw, f, body); err != nil {
				return nil, err
			}
		case !signed && t.signatureMedia[f.Name]:
			if err := writeEntry(zw, f, blankImage(strings.ToLower(path.Ext(f.Name)))); err != nil {
				return nil, err
			}
		default:
			if err := copyRaw(zw, f); err != nil {
				return nil, err
			}
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// thumbnailRelType is the package relationship type of the thumbnail.
const thumbnailRelType = "/metadata/thumbnail"

var (
	relTypeRe  = regexp.MustCompile(`\bType="([^"]*)"`)
	overrideRe = regexp.MustCompile(`<Override\b[^>]*>`)
	partNameRe = regexp.MustCompile(`\bPartName="([^"]*)"`)
)

// thumbnails returns the zip entries that are package thumbnails: the
// targets of thumbnail relationships in _rels/.rels, and docProps/thumbnail.*
// by name (in case the relationship is missing or unusual).
func thumbnails(zr *zip.Reader) map[string]bool {
	out := map[string]bool{}
	present := map[string]bool{}
	for _, f := range zr.File {
		present[f.Name] = true
		if strings.HasPrefix(strings.ToLower(f.Name), "docprops/thumbnail.") {
			out[f.Name] = true
		}
		if f.Name != "_rels/.rels" {
			continue
		}
		body, err := readEntry(f)
		if err != nil {
			continue
		}
		for _, rel := range relRe.FindAll(body, -1) {
			if m := relTypeRe.FindSubmatch(rel); m == nil || !strings.HasSuffix(string(m[1]), thumbnailRelType) {
				continue
			}
			for _, a := range attrRe.FindAllSubmatch(rel, -1) {
				if string(a[1]) == "Target" {
					out[path.Clean(strings.TrimPrefix(string(a[2]), "/"))] = true
				}
			}
		}
	}
	for name := range out {
		if !present[name] {
			delete(out, name)
		}
	}
	return out
}

// dropThumbnailRefs removes the relationships (in _rels/.rels) and content
// type overrides (in [Content_Types].xml) that point at dropped thumbnails.
func dropThumbnailRefs(body []byte, thumbs map[string]bool) []byte {
	refersTo := func(el []byte) bool {
		if m := partNameRe.FindSubmatch(el); m != nil {
			return thumbs[strings.TrimPrefix(string(m[1]), "/")]
		}
		if m := relTypeRe.FindSubmatch(el); m != nil && strings.HasSuffix(string(m[1]), thumbnailRelType) {
			return true
		}
		for _, a := range attrRe.FindAllSubmatch(el, -1) {
			if string(a[1]) == "Target" && thumbs[path.Clean(strings.TrimPrefix(string(a[2]), "/"))] {
				return true
			}
		}
		return false
	}
	for _, re := range []struct {
		open  *regexp.Regexp
		close string
	}{{relRe, "</Relationship>"}, {overrideRe, "</Override>"}} {
		var out []byte
		last := 0
		for _, loc := range re.open.FindAllIndex(body, -1) {
			if loc[0] < last || !refersTo(body[loc[0]:loc[1]]) {
				continue
			}
			end := loc[1]
			if !bytes.HasSuffix(body[loc[0]:loc[1]], []byte("/>")) {
				// <Relationship ...></Relationship>: drop the closing tag too.
				if i := bytes.Index(body[end:], []byte(re.close)); i >= 0 {
					end += i + len(re.close)
				}
			}
			out = append(out, body[last:loc[0]]...)
			last = end
		}
		body = append(out, body[last:]...)
	}
	return body
}

func dedupe(s []string) []string {
	seen := map[string]bool{}
	out := s[:0]
	for _, v := range s {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func writeEntry(zw *zip.Writer, f *zip.File, body []byte) error {
	w, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Deflate, Modified: f.Modified})
	if err != nil {
		return err
	}
	_, err = w.Write(body)
	return err
}

func copyRaw(zw *zip.Writer, f *zip.File) error {
	r, err := f.OpenRaw()
	if err != nil {
		return err
	}
	h := f.FileHeader
	w, err := zw.CreateRaw(&h)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	return err
}

func wellFormed(b []byte) error {
	d := xml.NewDecoder(bytes.NewReader(b))
	for {
		_, err := d.RawToken()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// ---------------------------------------------------------------------------
// Text runs
// ---------------------------------------------------------------------------

type textToken struct {
	start, end int    // the whole <w:t ...>...</w:t> element in the part
	attrs      string // attributes of <w:t>, with the leading space
	text       string // unescaped
}

type paragraph []textToken

func (p paragraph) text() string {
	var b strings.Builder
	for _, t := range p {
		b.WriteString(t.text)
	}
	return b.String()
}

// paragraphs groups a part's text elements by paragraph: a placeholder that
// Word split across runs (spell check, an edit in the middle) is still found,
// but one never spans two paragraphs.
func paragraphs(body []byte) []paragraph {
	var out []paragraph
	var cur paragraph
	last := 0
	for _, m := range textRe.FindAllSubmatchIndex(body, -1) {
		if len(cur) > 0 && bytes.Contains(body[last:m[0]], []byte("</w:p>")) {
			out = append(out, cur)
			cur = nil
		}
		attrs := ""
		if m[2] >= 0 {
			attrs = string(body[m[2]:m[3]])
		}
		cur = append(cur, textToken{start: m[0], end: m[1], attrs: attrs, text: unescape(string(body[m[4]:m[5]]))})
		last = m[1]
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// fill replaces the placeholders of every paragraph. The text of a
// placeholder split across runs goes into the run where it starts, so the
// value takes that run's font.
func fill(body []byte, vals map[Placeholder]string) []byte {
	type edit struct {
		start, end int
		text       []byte
	}
	var edits []edit
	for _, para := range paragraphs(body) {
		full := para.text()
		matches := placeholderRe.FindAllStringSubmatchIndex(full, -1)
		if len(matches) == 0 {
			continue
		}
		offs := make([]int, len(para))
		texts := make([]string, len(para))
		n := 0
		for i, tk := range para {
			offs[i] = n
			texts[i] = tk.text
			n += len(tk.text)
		}
		tokenAt := func(pos int) int {
			i := sort.Search(len(offs), func(i int) bool { return offs[i] > pos }) - 1
			// Skip empty runs that share the offset.
			for i+1 < len(offs) && offs[i+1] == pos && len(texts[i]) == 0 {
				i++
			}
			return i
		}
		// Last to first: an edit only touches text at or after its own start,
		// so earlier matches still find their original offsets.
		for k := len(matches) - 1; k >= 0; k-- {
			m := matches[k]
			p := Placeholder{Name: full[m[2]:m[3]]}
			if m[4] >= 0 {
				p.Filter = full[m[4]:m[5]]
			}
			repl := vals[p]
			a, b := tokenAt(m[0]), tokenAt(m[1]-1)
			if a == b {
				texts[a] = texts[a][:m[0]-offs[a]] + repl + texts[a][m[1]-offs[a]:]
				continue
			}
			texts[a] = texts[a][:m[0]-offs[a]] + repl
			for i := a + 1; i < b; i++ {
				texts[i] = ""
			}
			texts[b] = texts[b][m[1]-offs[b]:]
		}
		for i, tk := range para {
			if texts[i] == tk.text {
				continue
			}
			edits = append(edits, edit{tk.start, tk.end, textElement(tk.attrs, texts[i])})
		}
	}
	if len(edits) == 0 {
		return body
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	var out bytes.Buffer
	out.Grow(len(body) + 256)
	pos := 0
	for _, e := range edits {
		out.Write(body[pos:e.start])
		out.Write(e.text)
		pos = e.end
	}
	out.Write(body[pos:])
	return out.Bytes()
}

func textElement(attrs, text string) []byte {
	if text != strings.TrimSpace(text) && !strings.Contains(attrs, "xml:space") {
		attrs += ` xml:space="preserve"`
	}
	return []byte("<w:t" + attrs + ">" + escape(text) + "</w:t>")
}

var unescaper = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&quot;", `"`, "&apos;", "'", "&amp;", "&")

func unescape(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	if strings.Contains(s, "&#") {
		// Character references are rare in Word output; let the XML
		// decoder read them rather than decoding by hand.
		var v struct {
			Text string `xml:",chardata"`
		}
		if xml.Unmarshal([]byte("<x>"+s+"</x>"), &v) == nil {
			return v.Text
		}
	}
	return unescaper.Replace(s)
}

func escape(s string) string {
	var b strings.Builder
	// EscapeText also escapes newlines and tabs as character references,
	// which Word reads back as the same characters. Values have no newlines
	// (Render collapses whitespace).
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// ---------------------------------------------------------------------------
// Filters
// ---------------------------------------------------------------------------

// Upper upper-cases with the Azerbaijani (Turkic) dotted and dotless i:
// "Əli" → "ƏLİ", "İsmayıl" → "İSMAYIL".
func Upper(s string) string { return strings.ToUpperSpecial(unicode.TurkishCase, s) }

// PhoneLocal is an Azerbaijani phone number without the country code or
// trunk zero: "+994 50 123 45 67", "0501234567" and "501234567" all give
// "501234567". Other input keeps its digits.
func PhoneLocal(s string) string {
	var d strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			d.WriteRune(r)
		}
	}
	n := d.String()
	if strings.HasPrefix(n, "00994") {
		n = n[5:]
	} else if strings.HasPrefix(n, "994") && len(n) > 9 {
		n = n[3:]
	}
	return strings.TrimLeft(n, "0")
}

// ---------------------------------------------------------------------------
// Blank images
// ---------------------------------------------------------------------------

var blankJPEG, blankPNG = func() ([]byte, []byte) {
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.White)
	var j, p bytes.Buffer
	_ = jpeg.Encode(&j, img, nil)
	img.Set(0, 0, color.Transparent)
	_ = png.Encode(&p, img)
	return j.Bytes(), p.Bytes()
}()

func blankImage(ext string) []byte {
	switch ext {
	case ".jpg", ".jpeg":
		return blankJPEG
	case ".png":
		return blankPNG
	}
	return nil
}
