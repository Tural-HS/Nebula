package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/formula"
)

func TestFormulaGraph(t *testing.T) {
	defs := map[string]formulaDef{
		"amount": {key: "amount", typ: FieldNumber},
		"note":   {key: "note", typ: FieldText},
		"old":    {key: "old", typ: FieldNumber, archived: true},
	}
	add := func(key, expr string) error {
		opts, _, err := compileFormulaDef(context.Background(), nil, uuid.Nil, defs, key, FormulaInput{Expression: expr}) // no link: no queries
		if err == nil {
			defs[key] = formulaDef{key: key, typ: FieldFormula, formula: opts}
		}
		return err
	}
	if err := add("a", "amount + 1"); err != nil {
		t.Fatal(err)
	}
	if err := add("b", "a * 2"); err != nil {
		t.Fatal(err)
	}
	for expr, want := range map[string]string{
		"b + 1":      "circular reference: a → b → a",
		"a":          "cannot use its own value",
		"old":        `field "old" is archived`,
		"note":       "is a text field",
		"@created":   `unknown field "@created"`,
		"amount + x": `unknown field "x"`,
	} {
		err := add("a", expr)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("a = %s: %v, want %q", expr, err, want)
		}
	}
	// Chains: c1 -> c2 -> ... are bounded, from either end.
	prev := "amount"
	for i := range maxFormulaChain {
		key := fmt.Sprintf("c%d", i)
		if err := add(key, prev+" + 1"); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		prev = key
	}
	if err := add("too_deep", prev+" + 1"); err == nil || !strings.Contains(err.Error(), "levels deep") {
		t.Fatalf("chain limit: %v", err)
	}
}

func TestSameStoredValue(t *testing.T) {
	for _, tc := range []struct {
		a, b any
		want bool
	}{
		{18.36, json.Number("18.36"), true},
		{1000000000000000.1, json.Number("1000000000000000.1"), true},
		{18.0, json.Number("18"), true},
		{18.36, json.Number("18.37"), false},
		{nil, nil, true},
		{nil, 1.0, false},
		{map[string]any{"error": "division_by_zero"}, map[string]any{"error": "division_by_zero"}, true},
		{map[string]any{"error": "overflow"}, 1.0, false},
	} {
		if got := sameStoredValue(formula.TypeNumber, tc.a, tc.b); got != tc.want {
			t.Errorf("sameStoredValue(%v, %v) = %v", tc.a, tc.b, got)
		}
	}
}

// The link built-ins (ADR-0089, ADR-0102) are numbers, known only to a
// linked formula, and read the value of their own name.
func TestLinkBuiltins(t *testing.T) {
	defs := map[string]formulaDef{}
	for _, ref := range []string{LinkOverdueRef, LinkLateTotalRef} {
		if !isLinkRef(ref) {
			t.Errorf("%s is not a link built-in", ref)
		}
		if typ, err := formulaResolver(defs, "risk", true)(ref); err != nil || typ != formula.TypeNumber {
			t.Errorf("%s linked: %v %v", ref, typ, err)
		}
		if _, err := formulaResolver(defs, "risk", false)(ref); err == nil || !strings.Contains(err.Error(), ref) {
			t.Errorf("%s without a link: %v", ref, err)
		}
	}
	if isLinkRef(formula.DueDateRef) || isLinkRef("@link") {
		t.Error("not link built-ins")
	}
	lv := linkValues{overdue: formula.FromJSON(formula.TypeNumber, 2.0), total: formula.FromJSON(formula.TypeNumber, 14.0)}
	if lv.ref(LinkOverdueRef).JSON(0) != lv.overdue.JSON(0) || lv.ref(LinkLateTotalRef).JSON(0) != lv.total.JSON(0) {
		t.Error("ref reads the wrong value")
	}
	if !noLinkValues.overdue.Null || !noLinkValues.total.Null {
		t.Error("no link values must be empty")
	}
}
