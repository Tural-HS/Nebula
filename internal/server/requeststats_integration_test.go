package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

const statsPath = "/api/v1/workspaces/acme/member-requests/stats"

// Request performance (ADR-0127): fixed times in a past week (UTC, working
// hours 09:00-18:00, Saturday and Sunday off) give known numbers.
func TestRequestStats(t *testing.T) {
	e := newP1Env(t)
	e.setup() // alice owner, bob guest, carol member, dave outsider
	e.must(200, "eve", "GET", "/api/v1/me", nil)
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/members", map[string]any{"email": "eve@example.com", "role": "member"})
	eve, carol := e.userID("eve"), e.userID("carol")
	e.exec(`UPDATE workspaces SET timezone = 'UTC' WHERE slug = 'acme'`)

	send := func(to, body string) string {
		return e.must(201, "carol", "POST", sendRequestPath, map[string]any{"recipient_id": to, "body": body}).Body["id"].(string)
	}
	set := func(id, sql string) { e.exec(`UPDATE member_requests SET `+sql+` WHERE id = $1`, id) }
	a, b, c, d := send(eve, "A"), send(eve, "B"), send(eve, "C"), send(eve, "D")
	// A: Monday, accepted after 1 h, resolved on time after 6 h.
	set(a, `created_at = '2026-11-02 09:00Z', accepted_at = '2026-11-02 10:00Z', status = 'done', done_at = '2026-11-02 15:00Z', late_minutes = 0`)
	// B: replied after 30 min, waited 2 h, resolved 30 min late.
	set(b, `created_at = '2026-11-03 09:00Z', accepted_at = '2026-11-03 10:00Z', status = 'done', done_at = '2026-11-04 12:00Z', late_minutes = 30, late_reason = 'Bank'`)
	e.exec(`INSERT INTO member_request_events (request_id, workspace_id, actor_id, action, at) SELECT id, workspace_id, recipient_id, 'replied', '2026-11-03 09:30Z' FROM member_requests WHERE id = $1`, b)
	e.exec(`INSERT INTO member_request_pauses (request_id, workspace_id, started_at, ended_at) SELECT id, workspace_id, '2026-11-03 12:00Z', '2026-11-03 14:00Z' FROM member_requests WHERE id = $1`, b)
	// C: 15 min late but excused: counts as on time.
	set(c, `created_at = '2026-11-04 09:00Z', accepted_at = '2026-11-04 09:10Z', status = 'confirmed', done_at = '2026-11-04 10:00Z', confirmed_at = '2026-11-04 11:00Z', late_minutes = 15, excused_at = now()`)
	// D: open, past its deadline.
	set(d, `created_at = '2026-11-05 09:00Z', effective_due_at = '2026-11-05 13:00Z', due_at = '2026-11-05 13:00Z', near_at = '2026-11-05 12:00Z'`)
	// Not counted: an untracked one, and carol's own inbox is separate.
	set(send(eve, "Köhnə"), `tracked = false, due_at = NULL, effective_due_at = NULL, near_at = NULL, created_at = '2026-11-02 09:00Z'`)
	x := e.must(201, "eve", "POST", sendRequestPath, map[string]any{"recipient_id": carol, "body": "X"}).Body["id"].(string)
	set(x, `created_at = '2026-11-06 09:00Z', status = 'done', done_at = '2026-11-06 09:30Z', late_minutes = 0, effective_due_at = '2026-11-06 13:00Z'`)

	const week = "?from=2026-11-02&to=2026-11-08"
	row := func(rows []any, id string) map[string]any {
		for _, r := range rows {
			if r.(map[string]any)["user_id"] == id {
				return r.(map[string]any)
			}
		}
		t.Fatalf("no row for %s", id)
		return nil
	}

	t.Run("admin panel", func(t *testing.T) {
		s := e.must(200, "alice", "GET", statsPath+week, nil).Body
		ev := row(s["rows"].([]any), eve)
		want := map[string]float64{"received": 4, "resolved": 3, "open": 1, "overdue_now": 1, "on_time": 2, "late": 1, "excused": 1,
			"response_median": 30, "response_avg": 33, "resolution_median": 360, "resolution_avg": 340, "paused_minutes": 120}
		for k, v := range want {
			if ev[k] != v {
				t.Errorf("eve %s = %v, want %v", k, ev[k], v)
			}
		}
		if p := ev["on_time_pct"].(float64); p < 66.6 || p > 66.7 {
			t.Errorf("on time %%: %v", p)
		}
		cr := row(s["rows"].([]any), carol)
		if cr["received"] != 1.0 || cr["on_time_pct"] != 100.0 {
			t.Errorf("carol: %v", cr)
		}
		al := row(s["rows"].([]any), e.userID("alice"))
		if al["received"] != 0.0 || al["on_time_pct"] != nil || al["response_median"] != nil {
			t.Errorf("alice: %v", al)
		}
		for _, r := range s["rows"].([]any) {
			if r.(map[string]any)["user_id"] == e.userID("bob") {
				t.Errorf("a guest has a row")
			}
		}
		if tot := s["total"].(map[string]any); tot["received"] != 5.0 || tot["resolved"] != 4.0 || tot["open"] != 1.0 {
			t.Errorf("total: %v", tot)
		}
		// Another week: only the open one, as open now.
		s = e.must(200, "alice", "GET", statsPath+"?from=2026-10-01&to=2026-10-07", nil).Body
		if ev := row(s["rows"].([]any), eve); ev["received"] != 0.0 || ev["open"] != 1.0 || ev["resolved"] != 0.0 {
			t.Errorf("other week: %v", ev)
		}
		e.must(422, "alice", "GET", statsPath+"?from=2026-11-08&to=2026-11-02", nil)
		e.must(422, "alice", "GET", statsPath+"?from=2025-01-01&to=2026-11-02", nil)
		e.must(422, "alice", "GET", statsPath+"?from=x&to=2026-11-02", nil)
	})

	t.Run("employees see only their own", func(t *testing.T) {
		e.must(403, "carol", "GET", statsPath+week, nil)
		e.must(403, "eve", "GET", statsPath+"/users/"+eve+"/requests"+week, nil)
		e.must(403, "eve", "GET", statsPath+"/export"+week, nil)
		e.must(403, "bob", "GET", statsPath+"/me"+week, nil)
		e.must(404, "dave", "GET", statsPath+"/me"+week, nil)
		s := e.must(200, "eve", "GET", statsPath+"/me"+week, nil).Body
		rows := s["rows"].([]any)
		if len(rows) != 1 || rows[0].(map[string]any)["user_id"] != eve || rows[0].(map[string]any)["received"] != 4.0 {
			t.Fatalf("eve's own: %v", rows)
		}
	})

	t.Run("one employee's requests, without their text", func(t *testing.T) {
		raw := e.must(200, "alice", "GET", statsPath+"/users/"+eve+"/requests"+week, nil)
		list := raw.Body["requests"].([]any)
		if len(list) != 4 {
			t.Fatalf("eve's requests: %d", len(list))
		}
		if strings.Contains(raw.Raw, `"body"`) {
			t.Fatalf("request text in the panel: %s", raw.Raw)
		}
		var bReq map[string]any
		for _, r := range list {
			if r.(map[string]any)["id"] == b {
				bReq = r.(map[string]any)
			}
		}
		if bReq["resolution_minutes"] != 600.0 || bReq["response_minutes"] != 30.0 || bReq["paused_minutes"] != 120.0 ||
			bReq["late_reason"] != "Bank" || bReq["party"] != false || len(bReq["pauses"].([]any)) != 1 {
			t.Fatalf("B: %v", bReq)
		}
		if got := steps(bReq); strings.Join(got, ",") != "replied,sent" && strings.Join(got, ",") != "sent,replied" {
			t.Fatalf("B steps: %v", got)
		}
	})

	t.Run("excel export", func(t *testing.T) {
		e.must(400, "alice", "GET", statsPath+"/export"+week+"&lang=xx", nil)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, statsPath+"/export"+week+"&lang=az", nil)
		req.Header.Set("Authorization", "Bearer alice")
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Type"), "spreadsheetml") {
			t.Fatalf("export: %d %s", rec.Code, rec.Header())
		}
		f, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		rows, err := f.GetRows(f.GetSheetName(0))
		if err != nil {
			t.Fatal(err)
		}
		if rows[0][0] != "Əməkdaş" || rows[len(rows)-1][0] != "Cəmi" {
			t.Fatalf("sheet: %v", rows)
		}
		found := false
		for _, r := range rows {
			if r[0] == "Eve" {
				found = r[1] == "4" && r[10] == "0:30" && r[12] == "6:00"
			}
		}
		if !found {
			t.Fatalf("eve's row: %v", rows)
		}
	})
}
