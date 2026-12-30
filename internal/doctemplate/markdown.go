package doctemplate

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// The body of a letter (ADR-0111) is the item's Markdown description. A
// letter needs little of Markdown: paragraphs, bold, italic and lists. The
// rest is shown as its text (a link's label, an image's alt text) or as
// typed. A single line break stays a line break: a letter's address block
// and salutation are typed line by line. A line of a lone backslash is an
// empty paragraph. A block may begin with an alignment mark (ADR-0137):
// "{align=center} text", "- {align=right} item"; without one it takes the
// letterhead's alignment. The mark may set the paragraph's font size too, in
// points (ADR-0156): "{size=14} text", "{align=center size=14} text".

// BlockKind is the kind of a body paragraph.
type BlockKind int

// Body paragraph kinds.
const (
	Paragraph BlockKind = iota
	Bullet
	Numbered
)

// Span is a stretch of text with one formatting. Text may hold "\n" (a line
// break) and "\t".
type Span struct {
	Text   string
	Bold   bool
	Italic bool
}

// Align is a paragraph's alignment (ADR-0137); "" keeps the alignment of
// the letterhead's {{body}} paragraph.
type Align string

// Paragraph alignments.
const (
	AlignDefault Align = ""
	AlignLeft    Align = "left"
	AlignCenter  Align = "center"
	AlignRight   Align = "right"
	AlignJustify Align = "justify"
)

// Block is one paragraph of the body.
type Block struct {
	Kind   BlockKind
	Number int // Numbered: the item's number
	Align  Align
	Size   int // font size in points (ADR-0156); 0 is the letterhead's
	Spans  []Span
}

var (
	bulletRe   = regexp.MustCompile(`^ {0,3}[-*+][ \t]+(.*)$`)
	numberedRe = regexp.MustCompile(`^ {0,3}(\d{1,9})[.)][ \t]+(.*)$`)
	headingRe  = regexp.MustCompile(`^ {0,3}#{1,6}[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$`)
	ruleRe     = regexp.MustCompile(`^ {0,3}(?:(?:-[ \t]*){3,}|(?:\*[ \t]*){3,}|(?:_[ \t]*){3,})$`)
	fenceRe    = regexp.MustCompile("^ {0,3}(?:```|~~~)")
	markRe     = regexp.MustCompile(`^ {0,3}\{(?:align=(left|center|right|justify)(?: size=([89]|[12]\d|3[0-6]))?|size=([89]|[12]\d|3[0-6]))\}[ \t]*(.*)$`)
)

// cutMark takes a block's alignment and size mark off the start of its first
// line.
func cutMark(line string) (align Align, size int, rest string) {
	m := markRe.FindStringSubmatch(line)
	if m == nil {
		return AlignDefault, 0, line
	}
	size, _ = strconv.Atoi(m[2] + m[3]) // one of them, or neither: 0
	return Align(m[1]), size, m[4]
}

// ParseMarkdown turns Markdown into body paragraphs.
func ParseMarkdown(src string) []Block {
	src = strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
	type raw struct {
		kind    BlockKind
		number  int
		align   Align
		size    int
		heading bool
		lines   []string
	}
	var blocks []raw
	open := false // the last block takes continuation lines
	next := 0     // the number the next item of a numbered list gets
	for _, line := range strings.Split(src, "\n") {
		switch {
		case strings.TrimSpace(line) == "" || ruleRe.MatchString(line) || fenceRe.MatchString(line):
			// A blank line ends a paragraph; a rule or a code fence is not
			// letter text.
			open = false
		case strings.TrimSpace(line) == `\`:
			// A lone backslash is an empty paragraph: the editor keeps the
			// blank lines a letter is spaced with (ADR-0115).
			blocks = append(blocks, raw{kind: Paragraph})
			open, next = false, 0
		case markRe.MatchString(line):
			// A marked paragraph: the mark starts a new one; what follows
			// it is text, never a list item or a heading.
			align, size, rest := cutMark(line)
			if strings.TrimSpace(rest) == `\` {
				blocks = append(blocks, raw{kind: Paragraph, align: align, size: size})
				open, next = false, 0
				continue
			}
			blocks = append(blocks, raw{kind: Paragraph, align: align, size: size, lines: []string{unquote(rest)}})
			open, next = true, 0
		case bulletRe.MatchString(line):
			align, size, rest := cutMark(bulletRe.FindStringSubmatch(line)[1])
			blocks = append(blocks, raw{kind: Bullet, align: align, size: size, lines: []string{rest}})
			open, next = true, 0
		case numberedRe.MatchString(line):
			m := numberedRe.FindStringSubmatch(line)
			n := next
			if n == 0 {
				// A list starts at its first number, as Markdown counts it.
				n, _ = strconv.Atoi(m[1])
			}
			align, size, rest := cutMark(m[2])
			blocks = append(blocks, raw{kind: Numbered, number: n, align: align, size: size, lines: []string{rest}})
			open, next = true, n+1
		case headingRe.MatchString(line):
			blocks = append(blocks, raw{kind: Paragraph, heading: true, lines: []string{headingRe.FindStringSubmatch(line)[1]}})
			open, next = false, 0
		case open:
			last := &blocks[len(blocks)-1]
			last.lines = append(last.lines, unquote(line))
		default:
			blocks = append(blocks, raw{kind: Paragraph, lines: []string{unquote(line)}})
			open, next = true, 0
		}
	}
	out := make([]Block, 0, len(blocks))
	for _, b := range blocks {
		spans := inline(strings.Join(b.lines, "\n"))
		if b.heading {
			for i := range spans {
				spans[i].Bold = true
			}
		}
		out = append(out, Block{Kind: b.kind, Number: b.number, Align: b.align, Size: b.size, Spans: spans})
	}
	return out
}

// escapable are the characters a backslash makes text. While a span is
// parsed, an escaped one is a rune of a private use plane, which no letter
// contains.
const escapable = "\\*_`[]()#+-.!>~{"

// escapedAs maps an escapable character to its stand-in, escapedFrom back.
var escapedAs, escapedFrom = func() (map[rune]rune, map[rune]rune) {
	as, from := map[rune]rune{}, map[rune]rune{}
	stand := rune(0xF0000)
	for _, c := range escapable {
		as[c], from[stand] = stand, c
		stand++
	}
	return as, from
}()

var (
	escapedRe = regexp.MustCompile(`\\[\\*_` + "`" + `\[\]()#+\-.!>~{]`)
	imageRe   = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	linkRe    = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	codeRe    = regexp.MustCompile("`+([^`]*)`+")
)

// inline splits text into spans by its emphasis: **bold** / __bold__,
// *italic* / _italic_, ***both***. A delimiter without a partner is text.
// An underscore inside a word (snake_case) is not emphasis.
func inline(s string) []Span {
	// An escaped character is text: it is set aside before the link and
	// code rules, so "\[a\](b)" and "\`" stay as typed (the editor writes
	// them, ADR-0115).
	s = escapedRe.ReplaceAllStringFunc(s, func(m string) string {
		return string(escapedAs[rune(m[1])])
	})
	s = imageRe.ReplaceAllString(s, "$1")
	s = linkRe.ReplaceAllString(s, "$1")
	s = codeRe.ReplaceAllString(s, "$1")
	r := []rune(s)
	type delim struct {
		pos  int
		ch   rune
		size int
	}
	// Find the delimiter runs first, then pair them.
	var text []rune
	var marks []delim // positions in text
	for i := 0; i < len(r); i++ {
		c := r[i]
		if orig, ok := escapedFrom[c]; ok {
			text = append(text, orig)
			continue
		}
		if c != '*' && c != '_' {
			text = append(text, c)
			continue
		}
		j := i
		for j < len(r) && r[j] == c {
			j++
		}
		n := j - i
		if c == '_' && i > 0 && j < len(r) && isWord(r[i-1]) && isWord(r[j]) {
			// snake_case
			text = append(text, r[i:j]...)
			i = j - 1
			continue
		}
		for n > 0 {
			size := min(n, 2)
			if n == 3 {
				size = 1 // *** = italic + bold, italic outside
			}
			marks = append(marks, delim{pos: len(text), ch: c, size: size})
			text = append(text, 0) // placeholder for the marker, removed below
			n -= size
		}
		i = j - 1
	}
	// Pair openers with closers of the same character and size; an
	// unpaired one is shown as typed.
	type state struct{ bold, italic bool }
	toggle := make(map[int]bool)
	for a := 0; a < len(marks); a++ {
		if toggle[a] {
			continue
		}
		for b := a + 1; b < len(marks); b++ {
			if toggle[b] || marks[b].ch != marks[a].ch || marks[b].size != marks[a].size || marks[b].pos == marks[a].pos+1 {
				continue
			}
			toggle[a], toggle[b] = true, true
			break
		}
	}
	var out []Span
	var cur state
	var buf strings.Builder
	flush := func() {
		if buf.Len() == 0 {
			return
		}
		out = append(out, Span{Text: buf.String(), Bold: cur.bold, Italic: cur.italic})
		buf.Reset()
	}
	m := 0
	for i, c := range text {
		if m < len(marks) && marks[m].pos == i {
			d := marks[m]
			if toggle[m] {
				flush()
				if d.size == 2 {
					cur.bold = !cur.bold
				} else {
					cur.italic = !cur.italic
				}
			} else {
				buf.WriteString(strings.Repeat(string(d.ch), d.size))
			}
			m++
			continue
		}
		buf.WriteRune(c)
	}
	flush()
	return out
}

func isWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// unquote drops a line's indentation and a block quote marker: a quote in a
// letter is ordinary text.
func unquote(line string) string {
	line = strings.TrimLeft(line, " \t")
	if rest, ok := strings.CutPrefix(line, ">"); ok {
		line = strings.TrimLeft(rest, " \t")
	}
	return line
}
