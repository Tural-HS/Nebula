package server

import (
	"context"
	"testing"
)

// The deleted archive of a project (ADR-0132): admins list soft-deleted
// items with who deleted them, newest first, and restore them with their
// number; links stay removed, a foreign status falls back to the initial
// one, strict projects refuse. Synthetic data.
func TestDeletedArchive(t *testing.T) {
	e := newEnv(t)
	e.setup() // alice owner, bob guest, carol member
	const ws = "/api/v1/workspaces/acme"
	const deleted = items + "/deleted"
	carol := e.must(200, "carol", "GET", "/api/v1/me", nil).Body["display_name"]

	for _, title := range []string{"One", "Two", "Three"} {
		e.must(201, "carol", "POST", items, map[string]any{"title": title})
	}
	e.must(201, "carol", "POST", items+"/1/links", map[string]any{"type": "relates", "target": "ACME-3"})
	e.must(204, "carol", "DELETE", items+"/1", nil)
	e.must(204, "carol", "DELETE", items+"/2", nil)

	numbers := func(b map[string]any) []float64 {
		var out []float64
		for _, it := range b["items"].([]any) {
			out = append(out, it.(map[string]any)["number"].(float64))
		}
		return out
	}

	t.Run("roles and validation", func(t *testing.T) {
		for _, u := range []string{"carol", "bob"} {
			if r := e.call(u, "GET", deleted, nil); r.Status != 403 {
				t.Errorf("%s lists: %d", u, r.Status)
			}
			if r := e.call(u, "POST", items+"/1/restore", nil); r.Status != 403 {
				t.Errorf("%s restores: %d", u, r.Status)
			}
		}
		for _, q := range []string{"?after=x", "?after=0", "?limit=0", "?limit=201"} {
			if r := e.call("alice", "GET", deleted+q, nil); r.Status != 400 {
				t.Errorf("%s: %d %s", q, r.Status, r.Raw)
			}
		}
	})

	t.Run("list", func(t *testing.T) {
		b := e.must(200, "alice", "GET", deleted, nil).Body
		if got := numbers(b); len(got) != 2 || got[0] != 2 || got[1] != 1 || b["next"] != "" {
			t.Fatalf("archive: %v", b)
		}
		first := b["items"].([]any)[0].(map[string]any)
		if first["key"] != "ACME-2" || first["title"] != "Two" || first["deleted_by"] != carol || first["deleted_at"] == nil ||
			first["status"].(map[string]any)["name"] == nil || first["type"].(map[string]any)["key"] != "task" {
			t.Fatalf("row: %v", first)
		}
		p1 := e.must(200, "alice", "GET", deleted+"?limit=1", nil).Body
		if got := numbers(p1); len(got) != 1 || got[0] != 2 || p1["next"] != "2" {
			t.Fatalf("page 1: %v", p1)
		}
		p2 := e.must(200, "alice", "GET", deleted+"?limit=1&after=2", nil).Body
		if got := numbers(p2); len(got) != 1 || got[0] != 1 || p2["next"] != "" {
			t.Fatalf("page 2: %v", p2)
		}
		if keys := listKeys(t, e.must(200, "alice", "GET", items, nil)); len(keys) != 1 || keys[0] != "ACME-3" {
			t.Fatalf("live list: %v", keys)
		}
	})

	t.Run("restore", func(t *testing.T) {
		e.must(404, "alice", "POST", items+"/99/restore", nil)
		e.must(404, "alice", "POST", items+"/3/restore", nil) // live
		it := e.must(200, "alice", "POST", items+"/1/restore", nil).Body
		if it["key"] != "ACME-1" || it["title"] != "One" {
			t.Fatalf("restored: %v", it)
		}
		e.must(404, "alice", "POST", items+"/1/restore", nil) // already back
		if got := numbers(e.must(200, "alice", "GET", deleted, nil).Body); len(got) != 1 || got[0] != 2 {
			t.Fatalf("archive after restore: %v", got)
		}
		e.must(200, "carol", "GET", items+"/1", nil)
		if l := e.must(200, "carol", "GET", items+"/1/links", nil).Body["links"].([]any); len(l) != 0 {
			t.Fatalf("links came back: %v", l)
		}
		if act := e.must(200, "carol", "GET", items+"/1/activity", nil).Raw; !contains(act, "item.restored") || !contains(act, "item.deleted") {
			t.Fatalf("activity: %s", act)
		}
		// Search finds it again (migration 00018 re-indexes a restore).
		if r := e.must(200, "carol", "GET", ws+"/search?q=One", nil).Raw; !contains(r, "ACME-1") {
			t.Fatalf("search: %s", r)
		}
	})

	t.Run("status outside the type's workflow", func(t *testing.T) {
		wf := e.must(201, "alice", "POST", wfBase, map[string]any{"name": "Drivers", "statuses": []map[string]any{
			{"name": "Active", "category": "todo"}, {"name": "Removed", "category": "canceled"}}}).Body
		e.must(201, "alice", "POST", ws+"/item-types", map[string]any{"key": "driver", "name": "Driver", "workflow_id": wf["id"]})
		e.must(201, "carol", "POST", items, map[string]any{"title": "Driver", "type": "driver"}) // ACME-4
		e.must(204, "carol", "DELETE", items+"/4", nil)
		// Deleted items do not hold the workflow back.
		var taskWF string
		if err := e.pool.QueryRow(context.Background(), `SELECT workflow_id::text FROM item_types WHERE key = 'task'`).Scan(&taskWF); err != nil {
			t.Fatal(err)
		}
		e.must(200, "alice", "PATCH", ws+"/item-types/driver", map[string]any{"workflow_id": taskWF})
		it := e.must(200, "alice", "POST", items+"/4/restore", nil).Body
		var initial string
		if err := e.pool.QueryRow(context.Background(), `SELECT s.name FROM statuses s JOIN item_types t ON t.workflow_id = s.workflow_id
			WHERE t.key = 'driver' ORDER BY s.is_initial DESC, s.position LIMIT 1`).Scan(&initial); err != nil {
			t.Fatal(err)
		}
		if it["status"].(map[string]any)["name"] != initial {
			t.Fatalf("status: %v want %s", it["status"], initial)
		}
		if act := e.must(200, "alice", "GET", items+"/4/activity", nil).Raw; !contains(act, "Active") {
			t.Fatalf("status change not recorded: %s", act)
		}
	})

	t.Run("strict project", func(t *testing.T) {
		const old = ws + "/projects/OLD/items"
		e.must(201, "alice", "POST", ws+"/projects", map[string]any{"key": "OLD", "name": "Old"})
		e.must(201, "carol", "POST", old, map[string]any{"title": "Before strict"})
		e.must(204, "carol", "DELETE", old+"/1", nil)
		e.must(200, "alice", "PATCH", projectsPath+"/OLD", map[string]any{"strict_cancel": true})
		if r := e.call("alice", "POST", old+"/1/restore", nil); r.Status != 409 || errCode(r) != "strict_cancel_no_restore" {
			t.Fatalf("strict restore: %d %s", r.Status, r.Raw)
		}
	})
}
