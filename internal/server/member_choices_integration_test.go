package server

import "testing"

// Members add choices while editing an item (ADR-0090). Synthetic data.
func TestMemberChoices(t *testing.T) {
	e := newEnv(t)
	e.setup()
	choices := fieldsPath + "/platform/choices"
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "platform", "name": "Platform", "type": "multi_select",
		"options": map[string]any{"choices": []any{map[string]any{"label": "Instagram"}}}})
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "note", "name": "Note", "type": "text"})

	// Off by default: members cannot add, admins can.
	if r := e.call("carol", "POST", choices, map[string]any{"label": "TikTok"}); r.Status != 403 {
		t.Fatalf("member without permission: %d %s", r.Status, r.Raw)
	}
	r := e.must(201, "alice", "POST", choices, map[string]any{"label": "TikTok"})
	if r.Body["choice"].(map[string]any)["label"] != "TikTok" {
		t.Fatalf("admin add: %s", r.Raw)
	}

	// The flag: choice fields only, audited.
	if r := e.call("alice", "PATCH", fieldsPath+"/note", map[string]any{"options": map[string]any{"member_choices": true}}); r.Status != 422 {
		t.Fatalf("flag on a text field: %d %s", r.Status, r.Raw)
	}
	f := e.must(200, "alice", "PATCH", fieldsPath+"/platform", map[string]any{"options": map[string]any{"member_choices": true}}).Body
	if f["options"].(map[string]any)["member_choices"] != true {
		t.Fatalf("flag not stored: %v", f)
	}

	// Members add; the same label (any case) returns the existing choice.
	r = e.must(201, "carol", "POST", choices, map[string]any{"label": "LinkedIn"})
	id := r.Body["choice"].(map[string]any)["id"]
	if n := len(r.Body["field"].(map[string]any)["options"].(map[string]any)["choices"].([]any)); n != 3 {
		t.Fatalf("field returned with %d choices", n)
	}
	if again := e.must(200, "carol", "POST", choices, map[string]any{"label": "  linkedin "}); again.Body["choice"].(map[string]any)["id"] != id {
		t.Fatalf("duplicate label made a new choice: %s", again.Raw)
	}
	// The new choice is usable on an item at once.
	e.must(200, "alice", "PUT", bindPath("task", "platform"), map[string]any{})
	it := e.must(201, "carol", "POST", items, map[string]any{"title": "Post", "fields": map[string]any{}}).Body
	e.must(200, "carol", "PATCH", items+"/1", map[string]any{"version": it["version"], "fields": map[string]any{"platform": []any{id}}})

	// Guests and outsiders cannot add; bad labels are rejected.
	for who, want := range map[string]int{"bob": 403, "dave": 404} {
		if r := e.call(who, "POST", choices, map[string]any{"label": "YouTube"}); r.Status != want {
			t.Errorf("%s: %d %s", who, r.Status, r.Raw)
		}
	}
	for _, label := range []string{"", "   ", string(make([]byte, 101))} {
		if r := e.call("carol", "POST", choices, map[string]any{"label": label}); r.Status != 422 {
			t.Errorf("label %q: %d", label, r.Status)
		}
	}

	// An archived label is not silently re-added.
	cs := e.must(200, "alice", "GET", fieldsPath+"/platform", nil).Body["options"].(map[string]any)["choices"].([]any)
	list := []any{}
	for _, c := range cs {
		m := c.(map[string]any)
		list = append(list, map[string]any{"id": m["id"], "label": m["label"], "archived": m["label"] == "TikTok"})
	}
	e.must(200, "alice", "PATCH", fieldsPath+"/platform", map[string]any{"options": map[string]any{"choices": list}})
	if r := e.call("carol", "POST", choices, map[string]any{"label": "tiktok"}); r.Status != 409 || errCode(r) != "choice_archived" {
		t.Fatalf("archived label: %d %s", r.Status, r.Raw)
	}

	// Switched off again: members are refused; every addition is in the audit log.
	e.must(200, "alice", "PATCH", fieldsPath+"/platform", map[string]any{"options": map[string]any{"member_choices": false}})
	if r := e.call("carol", "POST", choices, map[string]any{"label": "YouTube"}); r.Status != 403 {
		t.Fatalf("flag off: %d", r.Status)
	}
	if n := e.count(`SELECT count(*) FROM events WHERE action = 'field.choice_added'`); n != 2 {
		t.Fatalf("choice_added events: %d", n)
	}
	if r := e.call("alice", "POST", fieldsPath+"/note/choices", map[string]any{"label": "x"}); r.Status != 422 {
		t.Fatalf("text field: %d", r.Status)
	}
}
