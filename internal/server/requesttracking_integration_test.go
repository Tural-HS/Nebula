package server

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/database"
)

// reqKinds lists the notification kinds a user has about one request,
// newest first.
func (e *p1env) reqKinds(user, id string) []string {
	e.t.Helper()
	var out []string
	for _, n := range e.notes(user, "") {
		if n["request_id"] == id {
			out = append(out, n["kind"].(string))
		}
	}
	return out
}

func (e *p1env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func steps(r map[string]any) []string {
	var out []string
	for _, s := range r["steps"].([]any) {
		out = append(out, s.(map[string]any)["action"].(string))
	}
	return out
}

func ts(t *testing.T, v any) time.Time {
	t.Helper()
	s, ok := v.(string)
	if !ok {
		t.Fatalf("not a time: %v", v)
	}
	tm, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatal(err)
	}
	return tm
}

// Tracked member requests (ADR-0126): deadline by kind, the life cycle with
// its timeline, pauses that move the deadline, the late reason, the admin
// excuse, and the "near" / "overdue" notices to the recipient.
func TestMemberRequestTracking(t *testing.T) {
	e := newP1Env(t)
	e.setup() // alice owner, bob guest, carol member, dave outsider
	e.must(200, "eve", "GET", "/api/v1/me", nil)
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/members", map[string]any{"email": "eve@example.com", "role": "member"})
	eve := e.userID("eve")
	ctx := context.Background()
	var wsID uuid.UUID
	if err := e.pool.QueryRow(ctx, `SELECT id FROM workspaces WHERE slug = 'acme'`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	clock, err := e.st.WorkClock(ctx, wsID)
	if err != nil {
		t.Fatal(err)
	}
	path := func(id, step string) string { return myRequestsPath + "/" + id + step }

	t.Run("work hours", func(t *testing.T) {
		const p = "/api/v1/workspaces/acme/calendar/work-hours"
		if h := e.must(200, "carol", "GET", p, nil).Body; h["start"] != "09:00" || h["end"] != "18:00" {
			t.Fatalf("default: %v", h)
		}
		e.must(403, "carol", "PUT", p, map[string]any{"start": "08:00", "end": "17:00"})
		e.must(422, "alice", "PUT", p, map[string]any{"start": "18:00", "end": "09:00"})
		e.must(422, "alice", "PUT", p, map[string]any{"start": "9", "end": "18:00"})
		e.must(200, "alice", "PUT", p, map[string]any{"start": "08:00", "end": "17:00"})
		if n := e.countEvents(`action = 'workspace.work_hours_changed'`); n != 1 {
			t.Fatalf("audit: %d", n)
		}
		e.must(200, "alice", "PUT", p, map[string]any{"start": "09:00", "end": "18:00"})
	})

	t.Run("deadline by kind, or given", func(t *testing.T) {
		s := e.must(200, "carol", "GET", "/api/v1/workspaces/acme/member-requests/due-suggestions", nil).Body
		if s["urgent"] == nil || s["normal"] == nil || !ts(t, s["urgent"]).Before(ts(t, s["normal"])) {
			t.Fatalf("suggestions: %v", s)
		}
		r := e.must(201, "carol", "POST", sendRequestPath, map[string]any{"recipient_id": eve, "body": "Təcili", "kind": "urgent"}).Body
		if r["tracked"] != true || r["kind"] != "urgent" || r["due_at"] != r["effective_due_at"] || r["overdue"] != false {
			t.Fatalf("urgent: %v", r)
		}
		if w := clock.Between(ts(t, r["created_at"]), ts(t, r["due_at"])); w <= 4*time.Hour-time.Minute || w > 4*time.Hour {
			t.Fatalf("urgent is due in %s of working time", w)
		}
		r = e.must(201, "carol", "POST", sendRequestPath, map[string]any{"recipient_id": eve, "body": "Adi"}).Body
		if w := clock.Between(ts(t, r["created_at"]), ts(t, r["due_at"])); r["kind"] != "normal" || w <= 18*time.Hour-time.Minute || w > 18*time.Hour {
			t.Fatalf("normal: %v, %s", r["kind"], w)
		}
		want := time.Now().Add(72 * time.Hour).Truncate(time.Minute)
		r = e.must(201, "carol", "POST", sendRequestPath, map[string]any{"recipient_id": eve, "body": "Verilmiş",
			"due_at": want.Add(17 * time.Second).Format(time.RFC3339Nano)}).Body
		if !ts(t, r["due_at"]).Equal(want) {
			t.Fatalf("given due: %v, want %s", r["due_at"], want)
		}
		if got := steps(e.must(200, "carol", "GET", path(r["id"].(string), ""), nil).Body); strings.Join(got, ",") != "sent" {
			t.Fatalf("steps: %v", got)
		}
		e.must(422, "carol", "POST", sendRequestPath, map[string]any{"recipient_id": eve, "body": "x", "due_at": time.Now().Add(-time.Hour)})
		e.must(422, "carol", "POST", sendRequestPath, map[string]any{"recipient_id": eve, "body": "x", "due_at": time.Now().AddDate(2, 0, 0)})
		e.must(422, "carol", "POST", sendRequestPath, map[string]any{"recipient_id": eve, "body": "x", "kind": "later"})
	})

	id := e.must(201, "carol", "POST", sendRequestPath, map[string]any{"recipient_id": eve, "body": "Müqavilə", "kind": "normal"}).Body["id"].(string)
	e.drain()

	t.Run("first open is the seen step, once", func(t *testing.T) {
		e.must(204, "carol", "POST", path(id, "/seen"), nil) // the sender's open is not "seen"
		e.must(204, "eve", "POST", path(id, "/seen"), nil)
		e.must(204, "eve", "POST", path(id, "/seen"), nil)
		r := e.must(200, "eve", "GET", path(id, ""), nil).Body
		if r["first_seen_at"] == nil || strings.Join(steps(r), ",") != "sent,seen" {
			t.Fatalf("seen: %v %v", r["first_seen_at"], steps(r))
		}
	})

	t.Run("accept with a counter-proposal; the sender decides", func(t *testing.T) {
		before := e.must(200, "eve", "GET", path(id, ""), nil).Body["due_at"]
		e.must(403, "carol", "POST", path(id, "/accept"), map[string]any{})
		e.must(422, "eve", "POST", path(id, "/accept"), map[string]any{"proposed_due_at": time.Now().Add(-time.Minute)})
		prop := time.Now().AddDate(0, 0, 5).Truncate(time.Minute)
		r := e.must(200, "eve", "POST", path(id, "/accept"), map[string]any{"proposed_due_at": prop}).Body
		if r["status"] != "accepted" || r["accepted_at"] == nil || !ts(t, r["proposed_due_at"]).Equal(prop) || r["due_at"] != before {
			t.Fatalf("accepted: %v", r)
		}
		e.must(409, "eve", "POST", path(id, "/accept"), map[string]any{})
		e.drain()
		if got := e.reqKinds("carol", id); strings.Join(got, ",") != "request_due_proposed" {
			t.Fatalf("carol: %v", got)
		}
		e.must(403, "eve", "POST", path(id, "/proposal"), map[string]any{"accept": true})
		e.must(422, "carol", "POST", path(id, "/proposal"), map[string]any{})
		r = e.must(200, "carol", "POST", path(id, "/proposal"), map[string]any{"accept": false}).Body
		if r["proposed_due_at"] != nil || r["due_at"] != before {
			t.Fatalf("rejected: %v", r)
		}
		e.must(409, "carol", "POST", path(id, "/proposal"), map[string]any{"accept": true})
		e.drain()
		if got := e.reqKinds("eve", id); strings.Join(got, ",") != "request_proposal_answered,request" {
			t.Fatalf("eve: %v", got)
		}
	})

	t.Run("the sender changes the deadline", func(t *testing.T) {
		due := time.Now().AddDate(0, 0, 3).Truncate(time.Minute)
		e.must(403, "eve", "PUT", path(id, "/due"), map[string]any{"due_at": due})
		e.must(422, "carol", "PUT", path(id, "/due"), map[string]any{})
		r := e.must(200, "carol", "PUT", path(id, "/due"), map[string]any{"due_at": due}).Body
		if !ts(t, r["due_at"]).Equal(due) || !ts(t, r["effective_due_at"]).Equal(due) {
			t.Fatalf("due: %v", r)
		}
		e.drain()
		if got := e.reqKinds("eve", id); got[0] != "request_due_changed" {
			t.Fatalf("eve: %v", got)
		}
	})

	t.Run("waiting pauses the clock and moves the deadline", func(t *testing.T) {
		e.must(403, "carol", "POST", path(id, "/wait"), nil)
		r := e.must(200, "eve", "POST", path(id, "/wait"), nil).Body
		if r["status"] != "waiting" || r["waiting_since"] == nil {
			t.Fatalf("waiting: %v", r)
		}
		e.must(200, "eve", "POST", path(id, "/wait"), nil) // again: no-op
		e.drain()
		if got := e.reqKinds("carol", id); got[0] != "request_waiting" {
			t.Fatalf("carol: %v", got)
		}
		// A week of waiting always holds working time.
		e.exec(`UPDATE member_request_pauses SET started_at = now() - interval '7 days' WHERE request_id = $1`, id)
		before := ts(t, r["due_at"])
		r = e.must(200, "carol", "POST", path(id, "/resume"), nil).Body
		if r["status"] != "accepted" || r["waiting_since"] != nil || !ts(t, r["effective_due_at"]).After(before) || !ts(t, r["due_at"]).Equal(before) {
			t.Fatalf("resumed: %v", r)
		}
		p := r["pauses"].([]any)
		if len(p) != 1 || p[0].(map[string]any)["ended_at"] == nil || p[0].(map[string]any)["work_minutes"].(float64) < 9*60 {
			t.Fatalf("pauses: %v", p)
		}
		e.must(409, "carol", "POST", path(id, "/resume"), nil)
		e.drain()
		if got := e.reqKinds("eve", id); got[0] != "request_resumed" {
			t.Fatalf("eve: %v", got)
		}
	})

	t.Run("late resolve needs a reason; an admin may excuse it", func(t *testing.T) {
		// Far enough back that the week of waiting above (which moves the
		// effective due date on by its working time) still leaves working
		// minutes late on a weekend too.
		e.exec(`UPDATE member_requests SET due_at = now() - interval '20 days', effective_due_at = now() - interval '20 days',
			near_at = now() - interval '21 days' WHERE id = $1`, id)
		if r := e.must(200, "eve", "GET", path(id, ""), nil).Body; r["overdue"] != true {
			t.Fatalf("overdue: %v", r["overdue"])
		}
		r := e.call("eve", "POST", path(id, "/answer"), map[string]any{"done": true})
		if r.Status != 422 || !contains(r.Raw, "late_reason") {
			t.Fatalf("no reason: %d %s", r.Status, r.Raw)
		}
		got := e.must(200, "eve", "POST", path(id, "/answer"), map[string]any{"done": true, "late_reason": "Bank gec cavab verdi"}).Body
		if got["status"] != "done" || got["late_minutes"].(float64) <= 0 || got["late_reason"] != "Bank gec cavab verdi" || got["excused"] != false {
			t.Fatalf("late: %v", got)
		}
		excuse := "/api/v1/workspaces/acme/member-requests/" + id + "/excuse"
		e.must(403, "carol", "POST", excuse, map[string]any{"excused": true})
		e.must(422, "alice", "POST", excuse, map[string]any{})
		e.must(204, "alice", "POST", excuse, map[string]any{"excused": true})
		if r := e.must(200, "eve", "GET", path(id, ""), nil).Body; r["excused"] != true || !strings.HasSuffix(strings.Join(steps(r), ","), "resolved,excused") {
			t.Fatalf("excused: %v %v", r["excused"], steps(r))
		}
		e.must(404, "alice", "GET", path(id, ""), nil) // still no reading the request itself
	})

	t.Run("reopen, resolve again, confirm", func(t *testing.T) {
		e.must(403, "eve", "POST", path(id, "/reopen"), nil)
		r := e.must(200, "carol", "POST", path(id, "/reopen"), nil).Body
		if r["status"] != "accepted" || r["reopen_count"] != 1.0 || r["late_minutes"] != nil || r["excused"] != false || r["done_at"] != nil {
			t.Fatalf("reopened: %v", r)
		}
		e.drain()
		if got := e.reqKinds("eve", id); got[0] != "request_reopened" {
			t.Fatalf("eve: %v", got)
		}
		e.must(409, "carol", "POST", path(id, "/confirm"), nil)
		e.must(200, "eve", "POST", path(id, "/answer"), map[string]any{"done": true, "late_reason": "Yenə gecikdi"})
		e.must(403, "eve", "POST", path(id, "/confirm"), nil)
		r = e.must(200, "carol", "POST", path(id, "/confirm"), nil).Body
		if r["status"] != "confirmed" || r["confirmed_at"] == nil {
			t.Fatalf("confirmed: %v", r)
		}
		e.must(409, "carol", "POST", path(id, "/reopen"), nil)
		e.must(409, "carol", "PUT", path(id, "/due"), map[string]any{"due_at": time.Now().Add(time.Hour)})
		want := "sent,seen,accepted,due_proposed,proposal_rejected,due_changed,waiting,resumed,resolved,excused,reopened,resolved,confirmed"
		if got := strings.Join(steps(r), ","); got != want {
			t.Fatalf("timeline:\n got %s\nwant %s", got, want)
		}
		// Only who and when reach the audit log, never the text.
		if n := e.countEvents(`entity_type = 'member_request' AND payload::text LIKE '%Müqavilə%'`); n != 0 {
			t.Fatalf("text in events: %d", n)
		}
	})

	t.Run("deadline near, then overdue, once each", func(t *testing.T) {
		r := e.must(201, "carol", "POST", sendRequestPath, map[string]any{"recipient_id": eve, "body": "Saat", "kind": "urgent"}).Body
		rid := r["id"].(string)
		e.exec(`UPDATE member_requests SET near_at = now() - interval '1 minute', effective_due_at = now() + interval '1 hour' WHERE id = $1`, rid)
		e.eng.Tick(ctx)
		e.eng.Tick(ctx)
		e.drain()
		if got := e.reqKinds("eve", rid); strings.Join(got, ",") != "request_due_near,request" {
			t.Fatalf("near: %v", got)
		}
		e.exec(`UPDATE member_requests SET effective_due_at = now() - interval '1 minute' WHERE id = $1`, rid)
		e.eng.Tick(ctx)
		e.eng.Tick(ctx)
		e.drain()
		if got := e.reqKinds("eve", rid); strings.Join(got, ",") != "request_overdue,request_due_near,request" {
			t.Fatalf("overdue: %v", got)
		}
		// A waiting request is paused: no notice.
		w := e.must(201, "carol", "POST", sendRequestPath, map[string]any{"recipient_id": eve, "body": "Gözləyir"}).Body["id"].(string)
		e.must(200, "eve", "POST", path(w, "/wait"), nil)
		e.exec(`UPDATE member_requests SET near_at = now() - interval '2 hours', effective_due_at = now() - interval '1 hour' WHERE id = $1`, w)
		e.eng.Tick(ctx)
		e.drain()
		for _, k := range e.reqKinds("eve", w) {
			if k == "request_overdue" || k == "request_due_near" {
				t.Fatalf("waiting request announced: %v", k)
			}
		}
	})

	t.Run("requests from before tracking are never late", func(t *testing.T) {
		r := e.must(201, "carol", "POST", sendRequestPath, map[string]any{"recipient_id": eve, "body": "Köhnə"}).Body
		old := r["id"].(string)
		e.exec(`UPDATE member_requests SET tracked = false, due_at = NULL, effective_due_at = NULL, near_at = NULL,
			created_at = now() - interval '30 days' WHERE id = $1`, old)
		e.must(422, "carol", "PUT", path(old, "/due"), map[string]any{"due_at": time.Now().Add(time.Hour)})
		got := e.must(200, "eve", "POST", path(old, "/answer"), map[string]any{"done": true}).Body
		if got["status"] != "done" || got["late_minutes"] != nil || got["tracked"] != false || got["first_seen_at"] != nil {
			t.Fatalf("legacy resolve: %v", got)
		}
	})
}

// Migration 00085 on requests sent before it: untracked, their known times
// become the timeline, the unknown ones stay empty; down and up again keep
// them.
func TestMemberRequestTrackingMigration(t *testing.T) {
	e, owner := newP1EnvOwner(t)
	e.setup()
	e.must(200, "eve", "GET", "/api/v1/me", nil)
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/members", map[string]any{"email": "eve@example.com", "role": "member"})
	eve := e.userID("eve")
	open := e.must(201, "carol", "POST", sendRequestPath, map[string]any{"recipient_id": eve, "body": "Açıq"}).Body["id"].(string)
	done := e.must(201, "carol", "POST", sendRequestPath, map[string]any{"recipient_id": eve, "body": "Bitib"}).Body["id"].(string)
	e.must(200, "eve", "POST", myRequestsPath+"/"+done+"/answer", map[string]any{"reply": "Oldu", "done": true})
	e.must(200, "eve", "POST", myRequestsPath+"/"+open+"/accept", map[string]any{})

	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	// Step down past 00085 (later migrations first).
	for {
		var v int
		if err := owner.QueryRow(ctx, `SELECT max(version_id) FROM goose_db_version WHERE is_applied`).Scan(&v); err != nil {
			t.Fatal(err)
		}
		if v < 85 {
			break
		}
		if err := database.Migrate(ctx, owner, "down", logger); err != nil {
			t.Fatalf("down from %d: %v", v, err)
		}
	}
	var status string
	if err := owner.QueryRow(ctx, `SELECT status FROM member_requests WHERE id = $1`, open).Scan(&status); err != nil || status != "open" {
		t.Fatalf("accepted after down: %q %v", status, err)
	}
	if err := database.Migrate(ctx, owner, "up", logger); err != nil {
		t.Fatalf("up: %v", err)
	}
	r := e.must(200, "carol", "GET", myRequestsPath+"/"+done, nil).Body
	if r["tracked"] != false || r["due_at"] != nil || r["first_seen_at"] != nil || r["accepted_at"] != nil || r["kind"] != "normal" ||
		strings.Join(steps(r), ",") != "sent,replied,resolved" {
		t.Fatalf("legacy done: %v %v", r, steps(r))
	}
	if r := e.must(200, "carol", "GET", myRequestsPath+"/"+open, nil).Body; r["status"] != "open" || strings.Join(steps(r), ",") != "sent" {
		t.Fatalf("legacy open: %v %v", r["status"], steps(r))
	}
	if c := e.must(200, "eve", "GET", myRequestsPath+"/counts", nil).Body; c["inbox_open"] != 1.0 {
		t.Fatalf("counts: %v", c)
	}
}
