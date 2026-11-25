package server

import (
	"io"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/kcadmin"
	"github.com/Tural-HS/Nebula/internal/kcadmin/kcadmintest"
	"github.com/Tural-HS/Nebula/internal/observability"
	"github.com/Tural-HS/Nebula/internal/store"
	"github.com/Tural-HS/Nebula/internal/testdb"
)

const (
	invBase  = "/api/v1/workspaces/acme/invitations"
	betaBase = "/api/v1/workspaces/beta/invitations"
)

// newAccountEnv is the base env with invitations (public URL) and account
// provisioning against a fake Keycloak; withKC false leaves it disabled.
// Workspaces: acme (setup; dave admin) and beta (carol owner, alice admin)
// are opted in; gamma (bob owner) is not, like any workspace a signed-in
// user creates for themselves.
func newAccountEnv(t *testing.T, withKC bool, tweak ...func(*Deps)) (*env, *kcadmintest.Server) {
	t.Helper()
	pool := testdb.New(t)
	d := Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Metrics: observability.NewMetrics(),
		DB: pool, Store: store.New(pool), Verifier: testUsers, Version: "test",
		RequestTimeout: 30 * time.Second, PublicURL: "https://nebula.test",
	}
	e := &env{t: t, h: NewAPIHandler(d), pool: pool}
	e.setup()
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/members", map[string]any{"email": "dave@example.com", "role": "admin"})
	e.must(201, "carol", "POST", "/api/v1/workspaces", map[string]any{"slug": "beta", "name": "Beta"})
	e.must(201, "carol", "POST", "/api/v1/workspaces/beta/members", map[string]any{"email": "alice@example.com", "role": "admin"})
	e.must(201, "bob", "POST", "/api/v1/workspaces", map[string]any{"slug": "gamma", "name": "Gamma"})

	var kc *kcadmintest.Server
	if withKC {
		kc = kcadmintest.New(t)
		c, err := kcadmin.New(kcadmin.Config{BaseURL: kc.URL, Realm: kcadmintest.Realm, ClientID: kcadmintest.ClientID,
			ClientSecret: kcadmintest.Secret, LoginClientID: "nebula-web"})
		if err != nil {
			t.Fatal(err)
		}
		d.Accounts = c
		d.AccountWorkspaces = []string{"acme", "beta"}
	}
	for _, f := range tweak {
		f(&d)
	}
	e.h = NewAPIHandler(d) // same database, now with Keycloak
	return e, kc
}

func account(r resp) map[string]any {
	a, _ := r.Body["account"].(map[string]any)
	return a
}

func invite(email string) map[string]any {
	return map[string]any{"email": email, "role": "member", "create_account": true}
}

func TestInvitationAccountAuthorization(t *testing.T) {
	e, kc := newAccountEnv(t, true)
	body := invite("newbie@example.com")
	for _, tok := range []string{"bob", "carol"} { // guest, member
		e.must(403, tok, "POST", invBase, body)
	}
	e.must(401, "", "POST", invBase, body)
	if m := kc.Mutations(); len(m) != 0 {
		t.Fatalf("guest/member reached Keycloak: %v", m)
	}

	// An admin may; the account is created and the email sent.
	got := e.must(201, "dave", "POST", invBase, body)
	if a := account(got); a["status"] != "account_ensured" || got.Body["account_status"] != "account_ensured" || got.Body["email"] != "newbie@example.com" {
		t.Fatalf("admin invite: %s", got.Raw)
	}
	u := kc.ByEmail("newbie@example.com")
	if u == nil || !u.Provisioned() || len(kc.Emails) != 1 {
		t.Fatalf("keycloak user %+v, emails %v", u, kc.Emails)
	}
	id := got.Body["id"].(string)
	for _, tok := range []string{"bob", "carol"} {
		e.must(403, tok, "POST", invBase+"/"+id+"/account", nil)
	}
	// The retry by an admin finds Nebula's own account without a password and resends.
	if r := e.must(200, "alice", "POST", invBase+"/"+id+"/account", nil); account(r)["status"] != "account_ensured" {
		t.Fatalf("retry: %s", r.Raw)
	}
	if len(kc.Users) != 1 || len(kc.Emails) != 2 {
		t.Fatalf("users %d, emails %d", len(kc.Users), len(kc.Emails))
	}

	list := e.must(200, "dave", "GET", invBase, nil)
	if list.Body["account_provisioning"] != true || !strings.Contains(list.Raw, `"account_status":"account_ensured"`) {
		t.Fatalf("list: %s", list.Raw)
	}
	// Role rules of invitations still apply: an admin cannot invite an owner.
	e.must(403, "dave", "POST", invBase, map[string]any{"email": "boss@example.com", "role": "owner", "create_account": true})
	if kc.ByEmail("boss@example.com") != nil {
		t.Fatal("refused invitation created an account")
	}
}

// M1: whether the address had an account is not visible to the workspace:
// not in the answer, the invitation list or the audit log.
func TestInvitationAccountExistingLooksLikeCreated(t *testing.T) {
	e, kc := newAccountEnv(t, true)
	kc.Add("Known@Example.com", true)
	known := e.must(201, "alice", "POST", invBase, invite("known@example.com"))
	fresh := e.must(201, "alice", "POST", invBase, invite("fresh@example.com"))
	if !reflect.DeepEqual(account(known), account(fresh)) || account(known)["status"] != "account_ensured" ||
		known.Body["account_status"] != fresh.Body["account_status"] || known.Body["account_error"] != nil {
		t.Fatalf("existing and new differ:\n%s\n%s", known.Raw, fresh.Raw)
	}
	id := known.Body["id"].(string)
	if r := e.must(200, "alice", "POST", invBase+"/"+id+"/account", nil); account(r)["status"] != "account_ensured" {
		t.Fatalf("retry: %s", r.Raw)
	}
	for _, m := range kc.Mutations() {
		if strings.Contains(m, kc.ByEmail("known@example.com").ID) {
			t.Fatalf("existing account modified: %v", m)
		}
	}
	audit := e.must(200, "alice", "GET", "/api/v1/workspaces/acme/audit-log", nil)
	if strings.Contains(audit.Raw, `"existing"`) || strings.Contains(audit.Raw, `"email_sent"`) || strings.Contains(audit.Raw, `"created"`) {
		t.Fatalf("audit log tells existing from created: %s", audit.Raw)
	}
	var n int
	if err := e.pool.QueryRow(t.Context(), `SELECT count(*) FROM events WHERE action = 'invitation.account_provisioned'
		AND payload->>'outcome' = 'account_ensured' AND NOT payload ? 'created'`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("events %d, %v", n, err)
	}
	// The Nebula invitation email still goes out.
	var jobs int
	if err := e.pool.QueryRow(t.Context(), `SELECT count(*) FROM jobs WHERE payload::text LIKE '%known@example.com%'`).Scan(&jobs); err != nil || jobs != 1 {
		t.Fatalf("invitation email jobs %d, err %v", jobs, err)
	}
	// Without create_account, Keycloak is not called at all.
	before := len(kc.Requests)
	e.must(201, "alice", "POST", invBase, map[string]any{"email": "plain@example.com", "role": "member"})
	if len(kc.Requests) != before {
		t.Fatal("plain invitation called Keycloak")
	}
}

func TestInvitationAccountWithoutSMTP(t *testing.T) {
	e, kc := newAccountEnv(t, true)
	kc.SMTPBroken = true
	got := e.must(201, "alice", "POST", invBase, invite("late@example.com"))
	a := account(got)
	if a["status"] != "email_failed" || a["code"] != "idp_email_failed" || !strings.Contains(a["message"].(string), "SMTP") ||
		strings.Contains(got.Raw, "secret smtp detail") {
		t.Fatalf("no smtp: %s", got.Raw)
	}
	id := got.Body["id"].(string)
	// Still failing: same answer, no second account.
	if r := e.must(200, "alice", "POST", invBase+"/"+id+"/account", nil); account(r)["code"] != "idp_email_failed" {
		t.Fatalf("retry while broken: %s", r.Raw)
	}
	kc.SMTPBroken = false
	if r := e.must(200, "alice", "POST", invBase+"/"+id+"/account", nil); account(r)["status"] != "account_ensured" {
		t.Fatalf("retry after fix: %s", r.Raw)
	}
	if len(kc.Users) != 1 || len(kc.Emails) != 1 {
		t.Fatalf("users %d, emails %d", len(kc.Users), len(kc.Emails))
	}

	// Audit: one event per attempt, outcome and code, never a secret or token.
	rows, err := e.pool.Query(t.Context(), `SELECT payload->>'outcome', coalesce(payload->>'code', '')
		FROM events WHERE action = 'invitation.account_provisioned' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	var events []string
	for rows.Next() {
		var o, c string
		if err := rows.Scan(&o, &c); err != nil {
			t.Fatal(err)
		}
		events = append(events, o+"/"+c)
	}
	if strings.Join(events, " ") != "email_failed/idp_email_failed email_failed/idp_email_failed account_ensured/" {
		t.Fatalf("events: %v", events)
	}
	var n int
	if err := e.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM events WHERE payload::text ~* $1)
		+ (SELECT count(*) FROM jobs WHERE payload::text ~* $1)`, kcadmintest.Secret+"|access_token|secret smtp detail|"+kc.ByEmail("late@example.com").ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("secrets in events/jobs: %d, %v", n, err)
	}
}

// M2: the account was made but the 201 never arrived (timeout). The retry
// knows no account ID, finds Nebula's tag and sends the email, and records
// the account on the invitation.
func TestInvitationAccountRetryAfterTimeout(t *testing.T) {
	e, kc := newAccountEnv(t, true, func(d *Deps) { d.AccountTimeout = 300 * time.Millisecond })
	stall := make(chan struct{})
	kc.AfterCreate = func() { <-stall }
	got := e.must(201, "alice", "POST", invBase, invite("slow@example.com"))
	close(stall)
	if a := account(got); a["status"] != "failed" || a["code"] != "idp_unavailable" {
		t.Fatalf("timeout: %s", got.Raw)
	}
	id := got.Body["id"].(string)
	var owned *uuid.UUID
	if err := e.pool.QueryRow(t.Context(), `SELECT account_user_id FROM workspace_invitations WHERE id = $1`, id).Scan(&owned); err != nil || owned != nil {
		t.Fatalf("owner recorded without a 201: %v %v", owned, err)
	}
	if u := kc.ByEmail("slow@example.com"); u == nil || !u.Provisioned() {
		t.Fatalf("keycloak user %+v", u)
	}
	kc.AfterCreate = nil
	if r := e.must(200, "alice", "POST", invBase+"/"+id+"/account", nil); account(r)["status"] != "account_ensured" {
		t.Fatalf("retry: %s", r.Raw)
	}
	u := kc.ByEmail("slow@example.com")
	if err := e.pool.QueryRow(t.Context(), `SELECT account_user_id FROM workspace_invitations WHERE id = $1`, id).Scan(&owned); err != nil ||
		owned == nil || owned.String() != u.ID {
		t.Fatalf("owner not recorded on retry: %v %v", owned, err)
	}
	if len(kc.Users) != 1 || len(kc.Emails) != 1 || kc.Emails[0] != u.ID {
		t.Fatalf("users %d, emails %v", len(kc.Users), kc.Emails)
	}
}

// M2: revoke does not delete the account. Inviting the address again finds
// Nebula's account and, while nobody has set it up, sends the link again.
func TestInvitationAccountReinviteAfterRevoke(t *testing.T) {
	e, kc := newAccountEnv(t, true)
	kc.SMTPBroken = true
	first := e.must(201, "alice", "POST", invBase, invite("again@example.com"))
	if account(first)["status"] != "email_failed" {
		t.Fatalf("first: %s", first.Raw)
	}
	e.must(204, "alice", "DELETE", invBase+"/"+first.Body["id"].(string), nil)
	kc.SMTPBroken = false
	second := e.must(201, "alice", "POST", invBase, invite("again@example.com"))
	u := kc.ByEmail("again@example.com")
	if account(second)["status"] != "account_ensured" || len(kc.Users) != 1 || len(kc.Emails) != 1 || kc.Emails[0] != u.ID {
		t.Fatalf("re-invite: %s, users %d, emails %v", second.Raw, len(kc.Users), kc.Emails)
	}
	// Once the person has set a password, a further invitation sends nothing.
	kc.SetPassword(u.ID)
	e.must(204, "alice", "DELETE", invBase+"/"+second.Body["id"].(string), nil)
	third := e.must(201, "alice", "POST", invBase, invite("again@example.com"))
	if account(third)["status"] != "account_ensured" || len(kc.Emails) != 1 {
		t.Fatalf("after password: %s, emails %v", third.Raw, kc.Emails)
	}
	// A revoked invitation cannot be used to create accounts.
	e.must(404, "alice", "POST", invBase+"/"+second.Body["id"].(string)+"/account", nil)
}

// M1: only workspaces the operator opted in; the rest behave as if the
// server had no Keycloak client.
func TestInvitationAccountOnlyInOptedInWorkspaces(t *testing.T) {
	e, kc := newAccountEnv(t, true)
	gamma := "/api/v1/workspaces/gamma/invitations"
	r := e.must(409, "bob", "POST", gamma, invite("probe@example.com"))
	if errCode(r) != "account_provisioning_disabled" {
		t.Fatalf("gamma: %s", r.Raw)
	}
	if list := e.must(200, "bob", "GET", gamma, nil); list.Body["account_provisioning"] != false || strings.Contains(list.Raw, "probe@example.com") {
		t.Fatalf("gamma list: %s", list.Raw)
	}
	inv := e.must(201, "bob", "POST", gamma, map[string]any{"email": "probe@example.com", "role": "member"})
	e.must(409, "bob", "POST", gamma+"/"+inv.Body["id"].(string)+"/account", nil)
	if len(kc.Requests) != 0 {
		t.Fatalf("a workspace that is not opted in reached Keycloak: %v", kc.Requests)
	}
	if list := e.must(200, "carol", "GET", betaBase, nil); list.Body["account_provisioning"] != true {
		t.Fatalf("beta list: %s", list.Raw)
	}
}

// L5: an invitation is reachable only through its own workspace.
func TestInvitationAccountCrossWorkspace(t *testing.T) {
	e, kc := newAccountEnv(t, true)
	kc.SMTPBroken = true
	acmeInv := e.must(201, "alice", "POST", invBase, invite("x@example.com")).Body["id"].(string)
	// carol owns beta and is a member of acme; alice is admin of both.
	e.must(404, "carol", "POST", betaBase+"/"+acmeInv+"/account", nil)
	e.must(404, "alice", "POST", betaBase+"/"+acmeInv+"/account", nil)
	e.must(403, "carol", "POST", invBase+"/"+acmeInv+"/account", nil)
	// dave (admin of acme only) cannot reach beta at all.
	betaInv := e.must(201, "carol", "POST", betaBase, invite("y@example.com")).Body["id"].(string)
	e.must(404, "dave", "POST", betaBase+"/"+betaInv+"/account", nil)
	e.must(404, "dave", "POST", invBase+"/"+betaInv+"/account", nil)
	if len(kc.Users) != 2 || len(kc.Emails) != 0 {
		t.Fatalf("users %d, emails %d", len(kc.Users), len(kc.Emails))
	}
}

func TestInvitationAccountDisabled(t *testing.T) {
	e, _ := newAccountEnv(t, false)
	r := e.must(409, "alice", "POST", invBase, invite("x@example.com"))
	if errCode(r) != "account_provisioning_disabled" {
		t.Fatalf("disabled: %s", r.Raw)
	}
	if list := e.must(200, "alice", "GET", invBase, nil); list.Body["account_provisioning"] != false || strings.Contains(list.Raw, "x@example.com") {
		t.Fatalf("a refused request left an invitation: %s", list.Raw)
	}
	inv := e.must(201, "alice", "POST", invBase, map[string]any{"email": "x@example.com", "role": "member"})
	e.must(409, "alice", "POST", invBase+"/"+inv.Body["id"].(string)+"/account", nil)
}

// M1/L2/L5: limits per workspace and per acting user (across workspaces);
// requests refused before Keycloak cost nothing.
func TestInvitationAccountLimits(t *testing.T) {
	e, kc := newAccountEnv(t, true)
	// Refused invitations (admin inviting an owner, invalid email) do not use tokens.
	for range accountBurst + 2 {
		e.must(403, "dave", "POST", invBase, map[string]any{"email": "boss@example.com", "role": "owner", "create_account": true})
		e.must(422, "alice", "POST", invBase, invite("not-an-email"))
	}
	for i := range accountBurst {
		e.must(201, "alice", "POST", invBase, invite("u"+string(rune('a'+i))+"@example.com"))
	}
	r := e.must(429, "alice", "POST", invBase, invite("over@example.com"))
	if r.Status != 429 || kc.ByEmail("over@example.com") != nil {
		t.Fatalf("rate limit: %s", r.Raw)
	}
	// 429 comes before the invitation: nothing is left without its account.
	if list := e.must(200, "alice", "GET", invBase, nil); strings.Contains(list.Raw, "over@example.com") {
		t.Fatalf("over-limit invitation stored: %s", list.Raw)
	}
	// The workspace is spent for everyone in it.
	e.must(429, "dave", "POST", invBase, invite("dave1@example.com"))
	// alice is spent in every workspace (per actor), beta is not spent for carol.
	e.must(429, "alice", "POST", betaBase, invite("alice-beta@example.com"))
	e.must(201, "carol", "POST", betaBase, invite("carol-beta@example.com"))
	// Retries share the limits: alice's retry in beta is refused too, but a
	// retry for an unknown invitation is a 404, not a spent token.
	inv := e.must(201, "carol", "POST", betaBase, map[string]any{"email": "plain-beta@example.com", "role": "member"}).Body["id"].(string)
	e.must(429, "alice", "POST", betaBase+"/"+inv+"/account", nil)
	e.must(404, "carol", "POST", betaBase+"/"+uuid.NewString()+"/account", nil)
}

// The global limit caps all workspaces together (per replica).
func TestAccountLimitsAllOrNothing(t *testing.T) {
	l := accountLimits{workspace: perWindow(2), actor: perWindow(5), global: perWindow(3)}
	ws1, ws2, ws3, u1, u2 := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, c := range []struct {
		ws, actor uuid.UUID
		ok        bool
	}{{ws1, u1, true}, {ws1, u1, true}, {ws1, u2, false} /* workspace */, {ws2, u2, true} /* global now spent */, {ws3, u2, false}} {
		if ok, _, _ := l.take(c.ws, c.actor); ok != c.ok {
			t.Fatalf("take(%v, %v) = %v", c.ws, c.actor, ok)
		}
	}
	// The refused takes gave their global and actor tokens back: u2 still
	// has 4 actor tokens, so only the global one stands in the way.
	l.global = perWindow(10)
	for i := range 4 {
		if ok, _, _ := l.take(uuid.New(), u2); !ok {
			t.Fatalf("actor token %d was consumed by a refused take", i)
		}
	}
	if ok, _, _ := l.take(uuid.New(), u2); ok {
		t.Fatal("actor limit not applied")
	}
	// refund gives every token back.
	l2 := accountLimits{workspace: perWindow(1), actor: perWindow(1), global: perWindow(1)}
	_, _, refund := l2.take(ws1, u1)
	refund()
	if ok, _, _ := l2.take(ws1, u1); !ok {
		t.Fatal("refund did not give the tokens back")
	}
}
