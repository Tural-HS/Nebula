package server

import "testing"

// Project approvers (ADR-0091): a project names its own approvers for a
// status its workflow guards. Synthetic people: alice owner, bob guest,
// carol member (preparer), eve and erin members, dave outsider.
func TestProjectApprovers(t *testing.T) {
	e := newP1Env(t)
	wf, todo, inProgress, done := e.approvalSetup()
	eve, erin, bob, dave := e.userID("eve"), e.userID("erin"), e.userID("bob"), e.userID("dave")
	e.must(200, "alice", "PUT", policyPath(wf, done), map[string]any{"min_approvals": 1, "approver_roles": []string{"member"}})
	base := projectsPath + "/ACME/approvers"
	at := base + "/" + done

	// Members who see the project read the list; the workflow's approvers apply.
	list := e.must(200, "carol", "GET", base, nil).Body["approvers"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["status_id"] != done || list[0].(map[string]any)["project"] != nil {
		t.Fatalf("initial list: %v", list)
	}
	// Guests do not: the list names the approvers of every guarded status.
	if r := e.call("bob", "GET", base, nil); r.Status != 403 {
		t.Fatalf("guest reads approvers: %d %s", r.Status, r.Raw)
	}
	if r := e.call("carol", "PUT", at, map[string]any{"approver_user_ids": []string{erin}}); r.Status != 403 {
		t.Fatalf("member sets approvers: %d", r.Status)
	}
	for name, tc := range map[string]struct {
		path string
		body map[string]any
	}{
		"nobody":     {at, map[string]any{}},
		"guest":      {at, map[string]any{"approver_user_ids": []string{bob}}},
		"outsider":   {at, map[string]any{"approver_user_ids": []string{dave}}},
		"guest role": {at, map[string]any{"approver_roles": []string{"guest"}}},
		"unguarded":  {base + "/" + todo, map[string]any{"approver_user_ids": []string{erin}}},
	} {
		if r := e.call("alice", "PUT", tc.path, tc.body); r.Status != 422 {
			t.Errorf("%s: %d %s", name, r.Status, r.Raw)
		}
	}
	got := e.must(200, "alice", "PUT", at, map[string]any{"approver_user_ids": []string{erin, erin}}).Body
	if got["in_use"] != true {
		t.Fatalf("own approvers mark the rule in use: %v", got)
	}
	if p := got["project"].(map[string]any); len(p["approver_user_ids"].([]any)) != 1 || len(p["approver_roles"].([]any)) != 0 {
		t.Fatalf("stored: %v", got)
	}

	// A request in this project asks erin only; eve (a member) is not an approver here.
	e.must(201, "carol", "POST", items, map[string]any{"title": "Post 1"})
	e.must(200, "carol", "PATCH", items+"/1", map[string]any{"version": 1, "status_id": inProgress})
	r := e.must(201, "carol", "POST", items+"/1/approvals", map[string]any{"version": 2, "to_status_id": done})
	req := lastApproval(r)
	if as := req["approvers"].([]any); len(as) != 1 || as[0].(map[string]any)["id"] != erin {
		t.Fatalf("approvers of the request: %v", req["approvers"])
	}
	approve := items + "/1/approvals/" + req["id"].(string) + "/approve"
	if r := e.call("eve", "POST", approve, map[string]any{}); r.Status != 403 || errCode(r) != "not_an_approver" {
		t.Fatalf("workflow approver outside the project's set: %d %s", r.Status, r.Raw)
	}
	e.drain()
	if got := kinds(e.notes("eve", "")); contains(joinKinds(got), "approval_requested") {
		t.Errorf("eve was asked: %v", got)
	}
	e.must(200, "erin", "POST", approve, map[string]any{})

	// The workflow's minimum rises above the project's set: requests stop with a clear error.
	e.must(200, "alice", "PUT", policyPath(wf, done), map[string]any{"min_approvals": 2, "approver_roles": []string{"member"}})
	e.must(201, "carol", "POST", items, map[string]any{"title": "Post 2"})
	e.must(200, "carol", "PATCH", items+"/2", map[string]any{"version": 1, "status_id": inProgress})
	if r := e.call("carol", "POST", items+"/2/approvals", map[string]any{"version": 2, "to_status_id": done}); r.Status != 409 || errCode(r) != "project_approvers_too_few" {
		t.Fatalf("too few project approvers: %d %s", r.Status, r.Raw)
	}
	if r := e.call("alice", "PUT", at, map[string]any{"approver_user_ids": []string{erin}}); r.Status != 422 {
		t.Fatalf("one approver for two approvals: %d %s", r.Status, r.Raw)
	}
	e.must(200, "alice", "PUT", at, map[string]any{"approver_user_ids": []string{erin, eve}})

	// Back to the workflow's approvers.
	e.must(204, "alice", "DELETE", at, nil)
	e.must(204, "alice", "DELETE", at, nil) // idempotent
	if p := e.must(200, "alice", "GET", base, nil).Body["approvers"].([]any)[0].(map[string]any); p["project"] != nil || p["in_use"] != true {
		t.Fatalf("after clear (items use the workflow, so it stays in use): %v", p)
	}
	r = e.must(201, "carol", "POST", items+"/2/approvals", map[string]any{"version": 2, "to_status_id": done})
	if roles := lastApproval(r)["approver_roles"]; roles == nil {
		t.Fatalf("workflow approvers after clear: %v", lastApproval(r))
	}

	// A private project accepts only people who can see it.
	e.must(201, "alice", "POST", projectsPath, map[string]any{"key": "SEC", "name": "Gizli", "visibility": "private"})
	if p := e.must(200, "alice", "GET", projectsPath+"/SEC/approvers", nil).Body["approvers"].([]any)[0].(map[string]any); p["in_use"] != false {
		t.Fatalf("a project without items of the workflow: %v", p)
	}
	if r := e.call("alice", "PUT", projectsPath+"/SEC/approvers/"+done, map[string]any{"approver_user_ids": []string{eve}}); r.Status != 422 {
		t.Fatalf("approver who cannot see the private project: %d %s", r.Status, r.Raw)
	}
	if n := e.count(`SELECT count(*) FROM events WHERE action IN ('project.approvers_set', 'project.approvers_cleared')`); n != 3 {
		t.Fatalf("audit events: %d", n)
	}

	// Deleting the workflow's rule clears the projects' own approvers with it:
	// they must not come back silently when the rule is set again.
	e.must(200, "alice", "PUT", at, map[string]any{"approver_user_ids": []string{erin, eve}})
	e.must(200, "alice", "DELETE", policyPath(wf, done), nil)
	if n := e.count(`SELECT count(*) FROM project_approvers`); n != 0 {
		t.Fatalf("project approvers left after the rule was deleted: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM events WHERE action = 'project.approvers_cleared' AND payload ->> 'reason' = 'approval_policy.deleted'`); n != 1 {
		t.Fatalf("approvers_cleared events for the deleted rule: %d", n)
	}
	e.must(200, "alice", "PUT", policyPath(wf, done), map[string]any{"min_approvals": 1, "approver_roles": []string{"member"}})
	if p := e.must(200, "alice", "GET", base, nil).Body["approvers"].([]any)[0].(map[string]any); p["project"] != nil {
		t.Fatalf("old project approvers came back with the new rule: %v", p)
	}
}

func joinKinds(k []string) string {
	out := ""
	for _, s := range k {
		out += s + ","
	}
	return out
}
