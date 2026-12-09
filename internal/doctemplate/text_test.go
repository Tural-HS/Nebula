package doctemplate

import (
	"strings"
	"testing"
)

func TestParseText(t *testing.T) {
	ps, err := ParseText("{{title | upper}} - EETL {{field.phone | phone_local}} {{title|upper}}")
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 2 || ps[0] != (Placeholder{Name: "title", Filter: "upper"}) || ps[1] != (Placeholder{Name: "field.phone", Filter: "phone_local"}) {
		t.Fatalf("placeholders = %v", ps)
	}
	for _, bad := range []string{"{{title | shout}}", "{{title", "x }} y", "{{ Field.X }}"} {
		if _, err := ParseText(bad); err == nil {
			t.Errorf("ParseText(%q) = nil error", bad)
		}
	}
	if ps, err := ParseText("plain name"); err != nil || len(ps) != 0 {
		t.Fatalf("plain: %v %v", ps, err)
	}
}

func TestFillTextAndFileName(t *testing.T) {
	vals := map[string]string{"title": "qüdrət  ələsgərov elşən oğlu", "field.phone": "+994515838075"}
	value := func(n string) (string, bool) { v, ok := vals[n]; return v, ok }
	got := FileName(FillText("{{title | upper}} - EETL {{field.phone | phone_local}}", value))
	if got != "QÜDRƏT ƏLƏSGƏROV ELŞƏN OĞLU - EETL 515838075" {
		t.Fatalf("name = %q", got)
	}
	if got := FillText("a {{field.none}} b", value); got != "a  b" {
		t.Fatalf("missing value = %q", got)
	}
	cases := map[string]string{
		`a/b\c:d*e?f"g<h>i|j`: "a b c d e f g h i j",
		"..hidden..":          "hidden",
		" - ":                 "",
		"line\nbreak\ttab":    "line break tab",
	}
	for in, want := range cases {
		if got := FileName(in); got != want {
			t.Errorf("FileName(%q) = %q, want %q", in, got, want)
		}
	}
	if got := FileName(strings.Repeat("ə", 400)); len([]rune(got)) != MaxFileNameRunes {
		t.Errorf("long name has %d runes", len([]rune(got)))
	}
}
