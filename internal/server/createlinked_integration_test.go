package server

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/store"
)

// create_linked automation action (ADR-0079): a new lease (ACME item) gets
// one KASKO and one MTPL item in a SIG-style project, linked to it.
func TestCreateLinkedAction(t *testing.T) {
	e := newP1Env(t)
	e.setup()
	base := "/api/v1/workspaces/acme/automations"
	sigItems := "/api/v1/workspaces/acme/projects/SIG/items"
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/projects", map[string]any{"key": "SIG", "name": "Insurance"})
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/projects", map[string]any{"key": "OLD", "name": "Old"})
	e.must(200, "alice", "POST", "/api/v1/workspaces/acme/projects/OLD/archive", nil)
	kind := e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "policy_kind", "name": "Kind", "type": "select",
		"options": map[string]any{"choices": []any{map[string]any{"label": "KASKO"}, map[string]any{"label": "MTPL"}}}}).Body
	choices := kind["options"].(map[string]any)["choices"].([]any)
	kasko, mtpl := choices[0].(map[string]any)["id"].(string), choices[1].(map[string]any)["id"].(string)
	for _, f := range []map[string]any{
		{"key": "nv_number", "name": "NV", "type": "text"},
		{"key": "note", "name": "Note", "type": "text"},
		formulaBody("double", "1 * 2", 2),
	} {
		e.must(201, "alice", "POST", fieldsPath, f)
	}
	for _, k := range []string{"policy_kind", "nv_number"} {
		e.must(200, "alice", "PUT", bindPath("task", k), map[string]any{})
	}

	act := func(project, key string, value any, fields ...string) map[string]any {
		return map[string]any{"type": "create_linked", "project": project, "key": key, "value": value, "fields": fields}
	}
	t.Run("validation", func(t *testing.T) {
		cases := map[string]struct {
			trigger string
			actions []any
			field   string
		}{
			"updated trigger":  {"item.updated", []any{act("SIG", "policy_kind", kasko)}, "actions[0].type"},
			"unknown project":  {"item.created", []any{act("NOPE", "policy_kind", kasko)}, "actions[0].project"},
			"archived project": {"item.created", []any{act("OLD", "policy_kind", kasko)}, "actions[0].project"},
			"unknown key":      {"item.created", []any{act("SIG", "nope", kasko)}, "actions[0].key"},
			"formula key":      {"item.created", []any{act("SIG", "double", 1)}, "actions[0].key"},
			"empty value":      {"item.created", []any{act("SIG", "policy_kind", "")}, "actions[0].value"},
			"unknown field":    {"item.created", []any{act("SIG", "policy_kind", kasko, "nope")}, "actions[0].fields"},
			"key copied":       {"item.created", []any{act("SIG", "policy_kind", kasko, "policy_kind")}, "actions[0].fields[0]"},
			"same kind twice":  {"item.created", []any{act("SIG", "policy_kind", kasko), act("SIG", "policy_kind", kasko)}, "actions[1]"},
		}
		for name, c := range cases {
			r := e.call("alice", "POST", base, map[string]any{"name": "v", "trigger": c.trigger, "actions": c.actions})
			if r.Status != 422 || errField(r) != c.field {
				t.Errorf("%s: %d %s", name, r.Status, r.Raw)
			}
		}
	})

	e.must(201, "alice", "POST", base, map[string]any{
		"name": "Lease policies", "trigger": "item.created",
		"conditions": []any{map[string]any{"field": "project", "op": "eq", "value": "ACME"}},
		"actions":    []any{act("SIG", "policy_kind", kasko, "nv_number", "note"), act("SIG", "policy_kind", mtpl, "nv_number")},
	})
	lease := e.must(201, "carol", "POST", items, map[string]any{"title": "Lease 1", "fields": map[string]any{"nv_number": "NV-1"}}).Body
	e.drain()

	sig := func() []map[string]any {
		var out []map[string]any
		for _, it := range e.must(200, "alice", "GET", sigItems, nil).Body["items"].([]any) {
			out = append(out, it.(map[string]any))
		}
		return out
	}
	t.Run("creates one linked item per kind", func(t *testing.T) {
		got := sig()
		if len(got) != 2 {
			t.Fatalf("SIG items: %d", len(got))
		}
		kinds := map[string]bool{}
		for _, it := range got {
			f := it["fields"].(map[string]any)
			kinds[f["policy_kind"].(string)] = true
			if it["title"] != "Lease 1" || f["nv_number"] != "NV-1" || f["note"] != nil {
				t.Fatalf("SIG item: %v %v", it["title"], f)
			}
		}
		if !kinds[kasko] || !kinds[mtpl] {
			t.Fatalf("kinds: %v", kinds)
		}
		n := e.count(`SELECT count(*) FROM item_links l JOIN items s ON s.id = l.source_id JOIN projects p ON p.id = s.project_id
			WHERE p.key = 'SIG' AND l.target_id = $1::uuid AND l.type = 'relates'`, lease["id"])
		if n != 2 {
			t.Fatalf("links to the lease: %d", n)
		}
	})

	t.Run("a retried action creates nothing", func(t *testing.T) {
		var wsID, leaseID uuid.UUID
		if err := e.pool.QueryRow(context.Background(), `SELECT workspace_id, id FROM items WHERE id = $1::uuid`, lease["id"]).Scan(&wsID, &leaseID); err != nil {
			t.Fatal(err)
		}
		_, created, err := e.st.CreateLinkedItem(context.Background(), store.CreateLinkedParams{
			WorkspaceID: wsID, SourceID: leaseID, ProjectKey: "SIG", Key: "policy_kind", Value: json.RawMessage(`"` + kasko + `"`),
		})
		if err != nil || created {
			t.Fatalf("retry: created=%v err=%v", created, err)
		}
		if n := len(sig()); n != 2 {
			t.Fatalf("SIG items after retry: %d", n)
		}
	})

	t.Run("created items do not cascade", func(t *testing.T) {
		e.must(201, "carol", "POST", sigItems, map[string]any{"title": "Manual", "fields": map[string]any{"policy_kind": kasko}})
		e.drain()
		if n := len(sig()); n != 3 {
			t.Fatalf("SIG items: %d", n)
		}
	})
}
