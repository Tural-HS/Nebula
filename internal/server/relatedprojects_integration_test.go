package server

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// Related projects (ADR-0122): the strip is derived from the setup and
// corrected per project by admins; it lists only projects the viewer can open.
func TestRelatedProjects(t *testing.T) {
	ctx := context.Background()
	e := newP1Env(t)
	e.setup()
	const ws = "/api/v1/workspaces/acme"
	for _, p := range [][2]string{{"PAY", "Payments"}, {"RSK", "Risk"}, {"DOC", "Documents"}, {"REG", "Register"}, {"LONE", "Alone"}, {"OLD", "Old"}} {
		e.must(201, "alice", "POST", ws+"/projects", map[string]any{"key": p[0], "name": p[1]})
	}
	e.must(201, "alice", "POST", ws+"/projects", map[string]any{"key": "PRIV", "name": "Private", "visibility": "private"})
	e.must(201, "alice", "POST", ws+"/projects", map[string]any{"key": "HID", "name": "Behind private"})

	id := func(key string) uuid.UUID {
		var out uuid.UUID
		if err := e.pool.QueryRow(ctx, `SELECT id FROM projects WHERE key = $1`, key).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	var wsID uuid.UUID
	if err := e.pool.QueryRow(ctx, `SELECT id FROM workspaces WHERE slug = 'acme'`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}

	// ACME's default type carries a formula reading PAY (ADR-0089).
	var taskID string
	for _, it := range e.must(200, "alice", "GET", ws+"/item-types", nil).Body["item_types"].([]any) {
		if m := it.(map[string]any); m["key"] == "task" {
			taskID = m["id"].(string)
		}
	}
	e.must(200, "alice", "PATCH", ws+"/projects/ACME", map[string]any{"default_type_id": taskID})
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "nv", "name": "Contract", "type": "text"})
	e.must(200, "alice", "PUT", bindPath("task", "nv"), map[string]any{})
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "risk", "name": "Risk", "type": "formula",
		"options": map[string]any{"formula": map[string]any{"expression": "@link_overdue", "scale": 0, "link": map[string]any{"project": "PAY", "match": "nv"}}}})
	e.must(200, "alice", "PUT", bindPath("task", "risk"), map[string]any{})

	// ACME issues documents into DOC, which records them in REG (ADR-0092,
	// 0107); an archived template links nothing (OLD).
	tpl := func(project, source, register string, archived bool) {
		reg := any(nil)
		if register != "" {
			reg = `{"project":"` + register + `"}`
		}
		src := any(nil)
		if source != "" {
			src = id(source)
		}
		if _, err := e.pool.Exec(ctx, `INSERT INTO document_templates (id, workspace_id, project_id, source_project_id, name, file_name,
			storage_key, size_bytes, sha256, register, archived_at)
			VALUES ($1, $2, $3, $4, 'T', 't.docx', $5, 1, '\x00', $6::jsonb, CASE WHEN $7 THEN now() END)`,
			uuid.New(), wsID, id(project), src, strings.ReplaceAll(uuid.NewString()+uuid.NewString(), "-", ""), reg, archived); err != nil {
			t.Fatal(err)
		}
	}
	tpl("DOC", "ACME", "REG", false)
	tpl("OLD", "LONE", "", true)

	// A rule limited to PAY creates items in RSK (ADR-0079, 0120); a rule for
	// every project links nothing; a disabled one neither.
	rule := func(name, conds, actions string, enabled bool) {
		if _, err := e.pool.Exec(ctx, `INSERT INTO automation_rules (id, workspace_id, name, trigger, conditions, actions, is_enabled)
			VALUES ($1, $2, $3, 'item.created', $4::jsonb, $5::jsonb, $6)`, uuid.New(), wsID, name, conds, actions, enabled); err != nil {
			t.Fatal(err)
		}
	}
	rule("late", `[{"field":"project","op":"in","value":["PAY"]}]`, `[{"type":"create_linked","project":"RSK","key":"nv","value":"x"}]`, true)
	rule("any", `[]`, `[{"type":"copy_fields","project":"LONE","match":"nv","fields":["nv"]}]`, true)
	rule("off", `[{"field":"project","op":"eq","value":"OLD"}]`, `[{"type":"copy_fields","project":"LONE","match":"nv","fields":["nv"]}]`, false)

	strip := func(t *testing.T, user, project string) []string {
		t.Helper()
		var out []string
		for _, p := range e.must(200, user, "GET", ws+"/projects/"+project+"/related", nil).Body["projects"].([]any) {
			m := p.(map[string]any)
			k := m["key"].(string)
			if m["current"] == true {
				k = "*" + k
			}
			out = append(out, k)
		}
		return out
	}
	want := func(t *testing.T, user, project string, keys ...string) {
		t.Helper()
		if got := strip(t, user, project); !slices.Equal(got, keys) {
			t.Errorf("%s on %s: %v, want %v", user, project, got, keys)
		}
	}

	t.Run("derived group, the whole chain on every member", func(t *testing.T) {
		want(t, "carol", "ACME", "*ACME", "DOC", "PAY", "REG", "RSK")
		want(t, "carol", "REG", "ACME", "DOC", "PAY", "*REG", "RSK")
		want(t, "carol", "RSK", "ACME", "DOC", "PAY", "REG", "*RSK")
		want(t, "carol", "LONE") // alone: nothing to switch to
		want(t, "carol", "OLD")
	})

	settings := ws + "/projects/ACME/related/settings"
	t.Run("settings validation and access", func(t *testing.T) {
		e.must(403, "carol", "GET", settings, nil)
		e.must(403, "carol", "PUT", settings, map[string]any{"added": []string{}, "hidden": []string{}})
		for name, c := range map[string]struct {
			body  map[string]any
			field string
		}{
			"self":         {map[string]any{"added": []string{"ACME"}}, "added[0]"},
			"unknown":      {map[string]any{"hidden": []string{"NOPE"}}, "hidden[0]"},
			"in both":      {map[string]any{"added": []string{"LONE"}, "hidden": []string{"lone"}}, "hidden[0]"},
			"listed twice": {map[string]any{"added": []string{"LONE", "LONE"}}, "added[1]"},
		} {
			if r := e.call("alice", "PUT", settings, c.body); r.Status != 422 || errField(r) != c.field {
				t.Errorf("%s: %d %s", name, r.Status, r.Raw)
			}
		}
		got := e.must(200, "alice", "GET", settings, nil).Body
		if auto := got["auto"].([]any); len(auto) != 2 || auto[0] != "DOC" || auto[1] != "PAY" {
			t.Errorf("auto: %v", got)
		}
	})

	t.Run("admin adds and hides", func(t *testing.T) {
		got := e.must(200, "alice", "PUT", settings, map[string]any{"added": []string{"lone", "PRIV"}, "hidden": []string{"REG"}}).Body
		if a, h := got["added"].([]any), got["hidden"].([]any); len(a) != 2 || a[0] != "LONE" || a[1] != "PRIV" || len(h) != 1 || h[0] != "REG" {
			t.Fatalf("saved: %v", got)
		}
		// PRIV links HID; only PRIV's members (and admins) walk through it.
		e.must(200, "alice", "PUT", ws+"/projects/PRIV/related/settings", map[string]any{"added": []string{"HID"}})
		want(t, "alice", "ACME", "*ACME", "DOC", "HID", "LONE", "PAY", "PRIV", "RSK")
		want(t, "carol", "ACME", "*ACME", "DOC", "LONE", "PAY", "RSK")
		// Hiding is this project's own: REG still lists ACME and the rest.
		want(t, "carol", "REG", "ACME", "DOC", "LONE", "PAY", "*REG", "RSK")
		// An addition joins both groups.
		want(t, "carol", "LONE", "ACME", "DOC", "*LONE", "PAY", "REG", "RSK")
		e.must(404, "carol", "GET", ws+"/projects/PRIV/related", nil)

		var n int
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE action = 'project.relations_updated' AND entity_id = $1`, id("ACME")).Scan(&n); err != nil || n != 1 {
			t.Errorf("audit events: %d %v", n, err)
		}
		// Saving the same lists again records nothing.
		e.must(200, "alice", "PUT", settings, map[string]any{"added": []string{"LONE", "PRIV"}, "hidden": []string{"REG"}})
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE action = 'project.relations_updated' AND entity_id = $1`, id("ACME")).Scan(&n); err != nil || n != 1 {
			t.Errorf("audit events after a no-op save: %d %v", n, err)
		}
	})

	t.Run("archived projects drop out", func(t *testing.T) {
		e.must(200, "alice", "POST", ws+"/projects/LONE/archive", nil)
		want(t, "carol", "ACME", "*ACME", "DOC", "PAY", "RSK")
		if got := e.must(200, "alice", "GET", settings, nil).Body["added"].([]any); len(got) != 1 || got[0] != "PRIV" {
			t.Errorf("added after archive: %v", got)
		}
	})
}
