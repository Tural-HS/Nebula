package server

import (
	"context"
	"testing"
	"time"
)

// Night hold (ADR-0085): with the flag on, a chat message of an event
// between local midnight and the digest time waits for the digest time.
func TestNightChatHold(t *testing.T) {
	now := time.Now().UTC()
	if now.Hour() == 23 && now.Minute() >= 58 {
		t.Skip("too close to the end of the day for a deterministic window")
	}
	e := newP1Env(t)
	e.setup()
	rc := newReceiver(t, 200)
	ws := "/api/v1/workspaces/acme"
	items := ws + "/projects/ACME/items"
	e.must(201, "alice", "POST", ws+"/webhooks", map[string]any{"url": rc.srv.URL + "/hooks/xoxNIGHThold1234", "format": "slack", "events": []string{"item.created"}})

	// The digest at 23:59 UTC: "now" is always before it, i.e. in the night window.
	e.must(422, "alice", "PATCH", ws, map[string]any{"night_chat_hold": nil})
	got := e.must(200, "alice", "PATCH", ws, map[string]any{"timezone": "UTC", "overdue_digest_hour": 23, "overdue_digest_minute": 59, "night_chat_hold": true})
	if got.Body["night_chat_hold"] != true {
		t.Fatalf("night_chat_hold: %v", got.Body["night_chat_hold"])
	}
	e.must(201, "carol", "POST", items, map[string]any{"title": "Gecə dəyişikliyi"})
	e.drain()
	if rc.count() != 0 {
		t.Fatalf("delivered during the night: %d", rc.count())
	}
	var runAt time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT run_at FROM jobs WHERE kind = 'webhook.deliver' AND state = 'pending'`).Scan(&runAt); err != nil {
		t.Fatal(err)
	}
	want := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 0, 0, time.UTC)
	if !runAt.Equal(want) {
		t.Fatalf("run_at %v, want %v", runAt, want)
	}
	// At the digest time the held message goes out.
	if _, err := e.pool.Exec(context.Background(), `UPDATE jobs SET run_at = now() WHERE kind = 'webhook.deliver' AND state = 'pending'`); err != nil {
		t.Fatal(err)
	}
	e.drain()
	if rc.count() != 1 {
		t.Fatalf("held message: %d deliveries", rc.count())
	}

	// Off: delivered at once.
	e.must(200, "alice", "PATCH", ws, map[string]any{"night_chat_hold": false})
	e.must(201, "carol", "POST", items, map[string]any{"title": "Gündüz"})
	e.drain()
	if rc.count() != 2 {
		t.Fatalf("without the hold: %d deliveries", rc.count())
	}
}
