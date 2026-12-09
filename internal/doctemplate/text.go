package doctemplate

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxFileNameRunes caps a file name made by FileName (without extension).
const MaxFileNameRunes = 150

// ParseText returns the placeholders of a plain-text pattern, such as the
// file name of rendered documents: "{{title | upper}} - EETL {{field.phone | phone_local}}".
func ParseText(s string) ([]Placeholder, error) {
	var out []Placeholder
	seen := map[Placeholder]bool{}
	for _, m := range placeholderRe.FindAllStringSubmatch(s, -1) {
		p := Placeholder{Name: m[1], Filter: m[2]}
		if len(m[0]) > maxPlaceholderLen {
			return nil, bad("placeholder %q is too long", m[0])
		}
		if p.Filter != "" && filters[p.Filter] == nil {
			return nil, bad("unknown filter %q in %s (known: upper, phone_local)", p.Filter, p)
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	rest := placeholderRe.ReplaceAllString(s, "")
	if strings.Contains(rest, "{{") || strings.Contains(rest, "}}") {
		return nil, bad("a placeholder is not written correctly near %q", snippet(rest))
	}
	return out, nil
}

// FillText replaces the placeholders of a plain-text pattern. A placeholder
// without a value becomes empty.
func FillText(s string, value Value) string {
	return placeholderRe.ReplaceAllStringFunc(s, func(m string) string {
		sm := placeholderRe.FindStringSubmatch(m)
		v, ok := value(sm[1])
		v = strings.TrimSpace(strings.Join(strings.Fields(v), " "))
		if !ok || v == "" {
			return ""
		}
		if f := filters[sm[2]]; f != nil {
			v = f(v)
		}
		return v
	})
}

// FileName makes s safe as a file name on every common system: path
// separators, reserved punctuation and control characters are dropped,
// whitespace is collapsed, letters of any script (Azerbaijani included) are
// kept. It returns "" when nothing usable is left.
func FileName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == utf8.RuneError, unicode.IsControl(r), strings.ContainsRune(`/\:*?"<>|`, r):
			b.WriteRune(' ')
		case unicode.IsSpace(r):
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	if rs := []rune(out); len(rs) > MaxFileNameRunes {
		out = strings.TrimSpace(string(rs[:MaxFileNameRunes]))
	}
	// Dots or dashes alone are no name; a leading dot hides the file.
	out = strings.TrimLeft(out, ". ")
	out = strings.TrimRight(out, ". ")
	if strings.Trim(out, "-_ ") == "" {
		return ""
	}
	return out
}
