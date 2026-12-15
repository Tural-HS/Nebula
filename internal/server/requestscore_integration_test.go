package server

import (
	"bytes"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// Request score (ADR-0128): one recipient with seven tracked requests in a
// past week (UTC, 09:00-18:00) gives known parts and a known score.
func TestRequestScore(t *testing.T) {
	e := newP1Env(t)
	e.setup() // alice owner, bob guest, carol member, dave outsider
	e.must(200, "eve", "GET", "/api/v1/me", nil)
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/members", map[string]any{"email": "eve@example.com", "role": "member"})
	eve := e.userID("eve")
	e.exec(`UPDATE workspaces SET timezone = 'UTC' WHERE slug = 'acme'`)

	send := func(kind, sql string) {
		id := e.must(201, "carol", "POST", sendRequestPath, map[string]any{"recipient_id": eve, "body": "Synthetic " + kind, "kind": kind}).Body["id"].(string)
		e.exec(`UPDATE member_requests SET `+sql+` WHERE id = $1`, id)
	}
	done := `status = 'done', `
	// Norms: urgent 30 min, normal 120 min (defaults).
	send("normal", done+`created_at = '2026-11-09 09:00Z', accepted_at = '2026-11-09 10:00Z', done_at = '2026-11-09 12:00Z', late_minutes = 0`)                   // in norm
	send("normal", done+`created_at = '2026-11-09 09:00Z', accepted_at = '2026-11-09 12:00Z', done_at = '2026-11-09 15:00Z', late_minutes = 0`)                   // slow response
	send("urgent", done+`created_at = '2026-11-10 09:00Z', accepted_at = '2026-11-10 09:20Z', done_at = '2026-11-10 11:00Z', late_minutes = 0, reopen_count = 1`) // reopened
	send("urgent", done+`created_at = '2026-11-10 09:00Z', accepted_at = '2026-11-10 10:00Z', done_at = '2026-11-10 14:00Z', late_minutes = 60`)                  // slow, late
	send("normal", done+`created_at = '2026-11-11 09:00Z', accepted_at = '2026-11-11 09:30Z', done_at = '2026-11-11 10:00Z', late_minutes = 0`)
	send("normal", done+`created_at = '2026-11-11 09:00Z', accepted_at = '2026-11-11 09:45Z', done_at = '2026-11-11 11:00Z', late_minutes = 0`)
	// Open and never answered, long past its norm: a missed response.
	send("urgent", `created_at = '2026-11-12 09:00Z'`)

	const week = "?from=2026-11-09&to=2026-11-15"
	eveRow := func(path, token string) map[string]any {
		s := e.must(200, token, "GET", path, nil).Body
		for _, r := range s["rows"].([]any) {
			if r.(map[string]any)["user_id"] == eve {
				return r.(map[string]any)
			}
		}
		t.Fatalf("no row for eve")
		return nil
	}
	near := func(t *testing.T, name string, got any, want float64) {
		t.Helper()
		if v, ok := got.(float64); !ok || math.Abs(v-want) > 0.01 {
			t.Errorf("%s = %v, want %.2f", name, got, want)
		}
	}

	t.Run("parts and the default 60/20/20 score", func(t *testing.T) {
		r := eveRow(statsPath+week, "alice")
		near(t, "on_time_pct", r["on_time_pct"], 500.0/6)
		near(t, "response_pct", r["response_pct"], 400.0/7)
		near(t, "quality_pct", r["quality_pct"], 500.0/6)
		if r["response_in_norm"] != 4.0 || r["response_measured"] != 7.0 || r["reopened"] != 1.0 {
			t.Errorf("counts: %v", r)
		}
		near(t, "score", r["score"], 0.6*500/6+0.2*400/7+0.2*500/6)
		// eve sees her own score.
		near(t, "own score", eveRow(statsPath+"/me"+week, "eve")["score"], 0.6*500/6+0.2*400/7+0.2*500/6)
	})

	t.Run("not enough resolves: no score", func(t *testing.T) {
		r := eveRow(statsPath+"?from=2026-11-09&to=2026-11-10", "alice") // four resolves
		if r["resolved"] != 4.0 || r["score"] != nil || r["on_time_pct"] == nil {
			t.Errorf("below five: %v", r)
		}
		s := e.must(200, "alice", "GET", statsPath+week, nil).Body
		if s["min_resolved"] != 5.0 || s["score_settings"].(map[string]any)["on_time_weight"] != 60.0 {
			t.Errorf("settings echo: %v %v", s["min_resolved"], s["score_settings"])
		}
	})

	t.Run("admins change the weights and norms", func(t *testing.T) {
		path := "/api/v1/workspaces/acme/member-requests/score-settings"
		if got := e.must(200, "alice", "GET", path, nil).Body; got["quality_weight"] != 20.0 || got["urgent_response_min"] != 30.0 {
			t.Fatalf("defaults: %v", got)
		}
		e.must(403, "carol", "GET", path, nil)
		e.must(403, "carol", "PUT", path, map[string]any{"on_time_weight": 100, "response_weight": 0, "quality_weight": 0, "urgent_response_min": 30, "normal_response_min": 120})
		e.must(422, "alice", "PUT", path, map[string]any{"on_time_weight": 50, "response_weight": 20, "quality_weight": 20, "urgent_response_min": 30, "normal_response_min": 120})
		e.must(422, "alice", "PUT", path, map[string]any{"on_time_weight": 60, "response_weight": 20, "quality_weight": 20, "urgent_response_min": 2, "normal_response_min": 120})
		e.must(422, "alice", "PUT", path, map[string]any{"on_time_weight": 60, "response_weight": 20, "quality_weight": 20, "urgent_response_min": 30})
		e.must(200, "alice", "PUT", path, map[string]any{"on_time_weight": 50, "response_weight": 0, "quality_weight": 50, "urgent_response_min": 60, "normal_response_min": 180})
		r := eveRow(statsPath+week, "alice")
		// With the wider norms every answered request is in norm; the open
		// urgent one is still a miss. The response weight is 0.
		near(t, "response_pct", r["response_pct"], 600.0/7)
		near(t, "score", r["score"], 0.5*500/6+0.5*500/6)
		audit := e.must(200, "alice", "GET", "/api/v1/workspaces/acme/audit-log?limit=100", nil).Raw
		if !strings.Contains(audit, "workspace.request_score_changed") {
			t.Errorf("not audited")
		}
	})

	t.Run("export has the score columns", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, statsPath+"/export"+week+"&lang=en", nil)
		req.Header.Set("Authorization", "Bearer alice")
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		f, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		rows, err := f.GetRows(f.GetSheetName(0))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(rows[0][15:], "|"); got != "Pauses|Response within norm %|Quality %|Overall score %" {
			t.Fatalf("headers: %s", got)
		}
		for _, r := range rows {
			if r[0] == "Eve" && (r[17] != "83.3" || r[18] != "83.3") {
				t.Errorf("eve: %v", r)
			}
		}
	})
}
