package server

import (
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Tural-HS/Nebula/internal/kcadmin"
	"github.com/Tural-HS/Nebula/internal/kcadmin/kcadmintest"
	"github.com/Tural-HS/Nebula/internal/observability"
	"github.com/Tural-HS/Nebula/internal/store"
	"github.com/Tural-HS/Nebula/internal/testdb"
)

const invBase = "/api/v1/workspaces/acme/invitations"

// newAccountEnv is the base env with invitations (public URL) and account
// provisioning against a fake Keycloak; withKC false leaves it disabled.
func newAccountEnv(t *testing.T, withKC bool) (*env, *kcadmintest.Server) {
	t.Helper()
	pool := testdb.New(t)
	d := Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Metrics: observability.NewMetrics(),
		DB: pool, Store: store.New(pool), Verifier: testUsers, Version: "test",
		RequestTimeout: 30 * time.Second, PublicURL: "https://nebula.test",
	}
	var kc *kcadmintest.Server
	if withKC {
		kc = kcadmintest.New(t)
		c, err := kcadmin.New(kcadmin.Config{BaseURL: kc.URL, Realm: kcadmintest.Realm, ClientID: kcadmintest.ClientID,
			ClientSecret: kcadmintest.Secret, LoginClientID: "nebula-web"})
		if err != nil {
			t.Fatal(err)
		}
		d.Accounts = c
	}
	e := &env{t: t, h: NewAPIHandler(d), pool: pool}
	e.setup()
	// dave is an admin (not owner); bob guest, carol member (setup).
	e.must(201, "alice", "POST", "/api/v1/workspaces/acme/members", map[string]any{"email": "dave@example.com", "role": "admin"})
	return e, kc
}

func account(r resp) map[string]any {
	a, _ := r.Body["account"].(map[string]any)
	return a
}

func TestInvitationAccountAuthorization(t *testing.T) {
	e, kc := newAccountEnv(t, true)
	body := map[string]any{"email": "newbie@example.com", "role": "member", "create_account": true}
	for _, tok := range []string{"bob", "carol"} { // guest, member
		e.must(403, tok, "POST", invBase, body)
	}
	e.must(401, "", "POST", invBase, body)
	if m := kc.Mutations(); len(m) != 0 {
		t.Fatalf("guest/member reached Keycloak: %v", m)
	}

	// An admin may; the account is created and the email sent.
	got := e.must(201, "dave", "POST", invBase, body)
	if a := account(got); a["status"] != "email_sent" || got.Body["account_status"] != "email_sent" || got.Body["email"] != "newbie@example.com" {
		t.Fatalf("admin invite: %s", got.Raw)
	}
	u := kc.ByEmail("newbie@example.com")
	if u == nil || len(kc.Emails) != 1 {
		t.Fatalf("keycloak user %+v, emails %v", u, kc.Emails)
	}
	id := got.Body["id"].(string)
	for _, tok := range []string{"bob", "carol"} {
		e.must(403, tok, "POST", invBase+"/"+id+"/account", nil)
	}
	// The retry by an admin finds Nebula's own account without a password and resends.
	if r := e.must(200, "alice", "POST", invBase+"/"+id+"/account", nil); account(r)["status"] != "email_sent" {
		t.Fatalf("retry: %s", r.Raw)
	}
	if len(kc.Users) != 1 || len(kc.Emails) != 2 {
		t.Fatalf("users %d, emails %d", len(kc.Users), len(kc.Emails))
	}

	list := e.must(200, "dave", "GET", invBase, nil)
	if list.Body["account_provisioning"] != true || !strings.Contains(list.Raw, `"account_status":"email_sent"`) {
		t.Fatalf("list: %s", list.Raw)
	}
	// Role rules of invitations still apply: an admin cannot invite an owner.
	e.must(403, "dave", "POST", invBase, map[string]any{"email": "boss@example.com", "role": "owner", "create_account": true})
	if kc.ByEmail("boss@example.com") != nil {
		t.Fatal("refused invitation created an account")
	}
}

func TestInvitationAccountExistingIsNotModified(t *testing.T) {
	e, kc := newAccountEnv(t, true)
	kc.Add("Known@Example.com", true)
	got := e.must(201, "alice", "POST", invBase, map[string]any{"email": "known@example.com", "role": "member", "create_account": true})
	if a := account(got); a["status"] != "existing" || a["code"] != nil {
		t.Fatalf("existing: %s", got.Raw)
	}
	id := got.Body["id"].(string)
	if r := e.must(200, "alice", "POST", invBase+"/"+id+"/account", nil); account(r)["status"] != "existing" {
		t.Fatalf("retry: %s", r.Raw)
	}
	if m := kc.Mutations(); len(m) != 0 {
		t.Fatalf("existing account modified: %v", m)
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
	got := e.must(201, "alice", "POST", invBase, map[string]any{"email": "late@example.com", "role": "member", "create_account": true})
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
	if r := e.must(200, "alice", "POST", invBase+"/"+id+"/account", nil); account(r)["status"] != "email_sent" {
		t.Fatalf("retry after fix: %s", r.Raw)
	}
	if len(kc.Users) != 1 || len(kc.Emails) != 1 {
		t.Fatalf("users %d, emails %d", len(kc.Users), len(kc.Emails))
	}

	// Audit: one event per attempt, outcome and code, never a secret or token.
	rows, err := e.pool.Query(t.Context(), `SELECT payload->>'outcome', coalesce(payload->>'code', ''), (payload->>'created')::bool
		FROM events WHERE action = 'invitation.account_provisioned' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	var got3 []string
	for rows.Next() {
		var o, c string
		var created bool
		if err := rows.Scan(&o, &c, &created); err != nil {
			t.Fatal(err)
		}
		got3 = append(got3, o+"/"+c+"/"+map[bool]string{true: "created", false: "-"}[created])
	}
	if strings.Join(got3, " ") != "email_failed/idp_email_failed/created email_failed/idp_email_failed/- email_sent//-" {
		t.Fatalf("events: %v", got3)
	}
	var n int
	if err := e.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM events WHERE payload::text ~* $1)
		+ (SELECT count(*) FROM jobs WHERE payload::text ~* $1)`, kcadmintest.Secret+"|access_token|secret smtp detail|"+kc.ByEmail("late@example.com").ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("secrets in events/jobs: %d, %v", n, err)
	}
}

func TestInvitationAccountDisabledAndLimits(t *testing.T) {
	e, _ := newAccountEnv(t, false)
	r := e.must(409, "alice", "POST", invBase, map[string]any{"email": "x@example.com", "role": "member", "create_account": true})
	if errCode(r) != "account_provisioning_disabled" {
		t.Fatalf("disabled: %s", r.Raw)
	}
	if list := e.must(200, "alice", "GET", invBase, nil); list.Body["account_provisioning"] != false || strings.Contains(list.Raw, "x@example.com") {
		t.Fatalf("a refused request left an invitation: %s", list.Raw)
	}
	inv := e.must(201, "alice", "POST", invBase, map[string]any{"email": "x@example.com", "role": "member"})
	e.must(409, "alice", "POST", invBase+"/"+inv.Body["id"].(string)+"/account", nil)

	e2, kc := newAccountEnv(t, true)
	for i := range accountBurst {
		e2.must(201, "alice", "POST", invBase, map[string]any{"email": "u" + string(rune('a'+i)) + "@example.com", "role": "member", "create_account": true})
	}
	r = e2.must(429, "alice", "POST", invBase, map[string]any{"email": "over@example.com", "role": "member", "create_account": true})
	if r.Status != 429 || kc.ByEmail("over@example.com") != nil {
		t.Fatalf("rate limit: %s", r.Raw)
	}
	// A revoked invitation cannot be used to create accounts.
	inv = e2.must(201, "alice", "POST", invBase, map[string]any{"email": "rev@example.com", "role": "member"})
	e2.must(204, "alice", "DELETE", invBase+"/"+inv.Body["id"].(string), nil)
	e2.must(404, "alice", "POST", invBase+"/"+inv.Body["id"].(string)+"/account", nil)
}
