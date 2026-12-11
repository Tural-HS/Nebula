package server

import (
	"context"
	"testing"
	"time"
)

// Yes/no fields can be calendar card badges (ADR-0105); list responses carry
// the day each true yes/no field was last ticked, from the audit log.
// Synthetic data.
func TestCardBadgeTickedOn(t *testing.T) {
	e := newP1Env(t)
	e.setup()

	// The option: yes/no fields only, on create and update, audited.
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "note", "name": "Note", "type": "text"})
	if r := e.call("alice", "POST", fieldsPath, map[string]any{"key": "memo", "name": "Memo", "type": "text",
		"options": map[string]any{"card_badge": true}}); r.Status != 422 {
		t.Fatalf("card_badge on a new text field: %d %s", r.Status, r.Raw)
	}
	if r := e.call("alice", "PATCH", fieldsPath+"/note", map[string]any{"options": map[string]any{"card_badge": true}}); r.Status != 422 {
		t.Fatalf("card_badge on a text field: %d %s", r.Status, r.Raw)
	}
	f := e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "paid", "name": "Paid", "type": "boolean",
		"options": map[string]any{"card_badge": true}}).Body
	if f["options"].(map[string]any)["card_badge"] != true {
		t.Fatalf("card_badge not stored: %v", f)
	}
	e.must(201, "alice", "POST", fieldsPath, map[string]any{"key": "portal", "name": "Portal", "type": "boolean"})
	e.must(200, "alice", "PATCH", fieldsPath+"/portal", map[string]any{"options": map[string]any{"card_badge": true}})
	f = e.must(200, "alice", "PATCH", fieldsPath+"/portal", map[string]any{"options": map[string]any{"card_badge": false}}).Body
	if _, on := f["options"].(map[string]any)["card_badge"]; on {
		t.Fatalf("card_badge not cleared: %v", f)
	}
	if n := e.count(`SELECT count(*) FROM events WHERE action = 'field.updated' AND payload->'changes' ? 'options.card_badge'`); n != 2 {
		t.Fatalf("card_badge audit events: %d", n)
	}
	for _, k := range []string{"paid", "portal"} {
		e.must(200, "alice", "PUT", bindPath("task", k), map[string]any{"required": false})
	}

	today := e.wsToday("acme")
	day := func(back int) string { return today.AddDate(0, 0, -back).Format(time.DateOnly) }
	// 1: created paid. 2: paid a week ago (a backdated audit event; events
	// are append-only, so it is an extra row) and portal set with no event.
	// 3: nothing ticked.
	one := e.must(201, "carol", "POST", items, map[string]any{"title": "One", "fields": map[string]any{"paid": true}}).Body
	two := e.must(201, "carol", "POST", items, map[string]any{"title": "Two", "fields": map[string]any{}}).Body
	e.must(201, "carol", "POST", items, map[string]any{"title": "Three", "fields": map[string]any{"paid": false}})
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `INSERT INTO events (workspace_id, actor_id, entity_type, entity_id, action, payload, occurred_at)
		SELECT workspace_id, NULL, 'item', id, 'item.updated', '{"changes": {"fields.paid": {"from": null, "to": true}}}', now() - interval '7 days'
		FROM items WHERE id = $1`, two["id"]); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE items SET fields = fields || '{"paid": true, "portal": true}', version = version + 1 WHERE id = $1`, two["id"]); err != nil {
		t.Fatal(err)
	}

	ticked := func() map[string]map[string]any {
		t.Helper()
		out := map[string]map[string]any{}
		for _, it := range e.must(200, "carol", "GET", items, nil).Body["items"].([]any) {
			m := it.(map[string]any)
			if tk, ok := m["ticked_on"].(map[string]any); ok {
				out[m["title"].(string)] = tk
			}
		}
		return out
	}
	got := ticked()
	if len(got) != 2 || got["One"]["paid"] != day(0) || len(got["One"]) != 1 {
		t.Fatalf("ticked_on: %v (today %s)", got, day(0))
	}
	// Portal is true but was never switched on in the audit log: left out.
	if got["Two"]["paid"] != day(7) || len(got["Two"]) != 1 {
		t.Fatalf("paid a week ago: %v (want %s)", got["Two"], day(7))
	}

	// A single item does not carry it.
	if r := e.must(200, "carol", "GET", items+"/2", nil); r.Body["ticked_on"] != nil {
		t.Fatalf("single item has ticked_on: %s", r.Raw)
	}

	// Unticked: gone. Ticked again: the latest day counts.
	v := e.must(200, "carol", "PATCH", items+"/1", map[string]any{"version": one["version"], "fields": map[string]any{"paid": false}}).Body["version"]
	if got := ticked(); got["One"] != nil {
		t.Fatalf("unticked item still dated: %v", got["One"])
	}
	e.must(200, "carol", "PATCH", items+"/1", map[string]any{"version": v, "fields": map[string]any{"paid": true}})
	v = e.must(200, "carol", "GET", items+"/2", nil).Body["version"]
	v = e.must(200, "carol", "PATCH", items+"/2", map[string]any{"version": v, "fields": map[string]any{"paid": false}}).Body["version"]
	e.must(200, "carol", "PATCH", items+"/2", map[string]any{"version": v, "fields": map[string]any{"paid": true}})
	if got := ticked(); got["One"]["paid"] != day(0) || got["Two"]["paid"] != day(0) {
		t.Fatalf("ticked again: %v", got)
	}
}
