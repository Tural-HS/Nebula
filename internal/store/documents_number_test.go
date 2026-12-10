package store

import (
	"slices"
	"strings"
	"testing"

	"github.com/Tural-HS/Nebula/internal/doctemplate"
)

func TestValidateNumberPrefix(t *testing.T) {
	for in, want := range map[string]string{"": "", " ETL- ": "ETL-", "№ A": "№ A", "ETL_": "ETL_"} {
		if got, err := validateNumberPrefix(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"A/B", `A\B`, "{x", "x}", "A\tB", strings.Repeat("Ə", 21)} {
		if _, err := validateNumberPrefix(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestUsesDocNumber(t *testing.T) {
	ps := []doctemplate.Placeholder{{Name: "title"}, {Name: "field.phone", Filter: "phone_local"}}
	if usesDocNumber(ps, "") || usesDocNumber(ps, "{{title}}") || usesDocNumber(ps, "{{bad") {
		t.Fatal("no doc_number")
	}
	if !usesDocNumber(append(ps, doctemplate.Placeholder{Name: "doc_number"}), "") || !usesDocNumber(ps, "{{title}} {{doc_number}}") {
		t.Fatal("doc_number missed")
	}
}

func TestPrintedHolderFields(t *testing.T) {
	ps := []doctemplate.Placeholder{{Name: "field.full_name", Filter: "upper"}, {Name: "field.dl_number"}, {Name: "doc_number"}}
	if got := printedHolderFields([]string{"full_name", "phone", "dl_number"}, ps, ""); !slices.Equal(got, []string{"full_name", "dl_number"}) {
		t.Fatalf("file only: %v", got)
	}
	if got := printedHolderFields([]string{"full_name", "phone"}, ps, "{{field.phone | phone_local}}"); !slices.Equal(got, []string{"full_name", "phone"}) {
		t.Fatalf("with the output name: %v", got)
	}
	if got := printedHolderFields(nil, ps, ""); got == nil || len(got) != 0 {
		t.Fatalf("no holder fields: %#v", got)
	}
}
