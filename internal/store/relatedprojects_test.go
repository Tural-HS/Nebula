package store

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"
)

func TestRuleProjects(t *testing.T) {
	c := func(field, op, value string) Condition {
		return Condition{Field: field, Op: op, Value: json.RawMessage(value)}
	}
	for name, tc := range map[string]struct {
		conds []Condition
		want  []string
	}{
		"none":        {nil, nil},
		"eq":          {[]Condition{c("project", "eq", `"mah"`)}, []string{"MAH"}},
		"in":          {[]Condition{c("project", "in", `["REY","MAH"]`)}, []string{"REY", "MAH"}},
		"neq ignored": {[]Condition{c("project", "neq", `"MAH"`)}, nil},
		"other field": {[]Condition{c("status", "eq", `"x"`)}, nil},
		"bad value":   {[]Condition{c("project", "eq", `5`)}, nil},
	} {
		if got := ruleProjects(tc.conds); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

// The strip is capped, and the current project always stays on it.
func TestStripCapKeepsCurrent(t *testing.T) {
	g := &relationGraph{byID: map[uuid.UUID]relNode{}, byKey: map[string]uuid.UUID{},
		auto: map[uuid.UUID]map[uuid.UUID]bool{}, added: map[uuid.UUID]map[uuid.UUID]bool{}, hidden: map[uuid.UUID]map[uuid.UUID]bool{}}
	var hub, last uuid.UUID
	for i := range maxRelatedProjects + 5 {
		id := uuid.New()
		g.byID[id] = relNode{key: fmt.Sprintf("P%02d", i), visible: true}
		if i == 0 {
			hub = id
		} else {
			link(g.auto, hub, id)
			link(g.auto, id, hub)
		}
		last = id
	}
	out := g.strip(last)
	if len(out) != maxRelatedProjects || !out[len(out)-1].Current || out[len(out)-1].Key != fmt.Sprintf("P%02d", maxRelatedProjects+4) {
		t.Fatalf("strip: %d entries, last %+v", len(out), out[len(out)-1])
	}
	if !slices.IsSortedFunc(out, func(a, b RelatedProject) int { return compareKeys(a.Key, b.Key) }) {
		t.Fatal("not in key order")
	}
}

func compareKeys(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
