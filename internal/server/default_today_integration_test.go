package server

import (
	"testing"
	"time"
)

// Date fields can default to today on new items (ADR-0112). Synthetic data.
func TestDateDefaultToday(t *testing.T) {
	e := newP1Env(t)
	e.setup()

	// The option: date fields only, on create and update, audited.
	if r := e.call("alice", "POST", fieldsPath, map[string]any{"key": "memo", "name": "Memo", "type": "text",
		"options": map[string]any{"default_today": true}}); r.Status != 422 {
		t.Fatalf("default_today on a new text field: %d %s", r.Status, r.Raw)
	}
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "sent", "name": "Sent", "type": "date"})
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "other", "name": "Other", "type": "date"})
	f := e.must(200, "alice", "PATCH", fieldsPath+"/sent", map[string]any{"options": map[string]any{"default_today": true}}).Body
	if f["options"].(map[string]any)["default_today"] != true {
		t.Fatalf("default_today not stored: %v", f)
	}
	if n := e.count(`SELECT count(*) FROM events WHERE action = 'field.updated' AND payload->'changes' ? 'options.default_today'`); n != 1 {
		t.Fatalf("default_today audit events: %d", n)
	}
	for _, k := range []string{"sent", "other"} {
		e.must(200, "alice", "PUT", bindPath("task", k), map[string]any{"required": false})
	}

	today := e.wsToday("acme").Format(time.DateOnly)
	fields := func(body map[string]any) map[string]any {
		t.Helper()
		m, _ := body["fields"].(map[string]any)
		return m
	}
	// Not given: today. Other date fields stay empty.
	one := fields(e.must(201, "carol", "POST", items, map[string]any{"title": "One", "fields": map[string]any{}}).Body)
	if one["sent"] != today || one["other"] != nil {
		t.Fatalf("defaults: %v (today %s)", one, today)
	}
	// Given: kept. Explicit null: left empty.
	two := fields(e.must(201, "carol", "POST", items, map[string]any{"title": "Two", "fields": map[string]any{"sent": "2026-01-05"}}).Body)
	if two["sent"] != "2026-01-05" {
		t.Fatalf("given date replaced: %v", two)
	}
	three := fields(e.must(201, "carol", "POST", items, map[string]any{"title": "Three", "fields": map[string]any{"sent": nil}}).Body)
	if three["sent"] != nil {
		t.Fatalf("explicit null replaced: %v", three)
	}
	// Turned off: no default.
	e.must(200, "alice", "PATCH", fieldsPath+"/sent", map[string]any{"options": map[string]any{"default_today": false}})
	four := fields(e.must(201, "carol", "POST", items, map[string]any{"title": "Four", "fields": map[string]any{}}).Body)
	if four["sent"] != nil {
		t.Fatalf("default after turning off: %v", four)
	}
}
