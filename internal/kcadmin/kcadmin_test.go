package kcadmin_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Tural-HS/Nebula/internal/kcadmin"
	"github.com/Tural-HS/Nebula/internal/kcadmin/kcadmintest"
)

func newClient(t *testing.T, base, secret string) *kcadmin.Client {
	t.Helper()
	c, err := kcadmin.New(kcadmin.Config{BaseURL: base, Realm: kcadmintest.Realm, ClientID: kcadmintest.ClientID,
		ClientSecret: secret, LoginClientID: "nebula-web"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func record(ids *[]string) func(string) error {
	return func(id string) error { *ids = append(*ids, id); return nil }
}

func TestNewRefusesMasterAndMissingSettings(t *testing.T) {
	for name, cfg := range map[string]kcadmin.Config{
		"master":    {BaseURL: "http://kc:8080", Realm: "Master", ClientID: "c", ClientSecret: "s", LoginClientID: "w"},
		"no realm":  {BaseURL: "http://kc:8080", ClientID: "c", ClientSecret: "s", LoginClientID: "w"},
		"no secret": {BaseURL: "http://kc:8080", Realm: "nebula", ClientID: "c", LoginClientID: "w"},
		"bad url":   {BaseURL: "ftp://kc", Realm: "nebula", ClientID: "c", ClientSecret: "s", LoginClientID: "w"},
		"creds":     {BaseURL: "http://u:p@kc", Realm: "nebula", ClientID: "c", ClientSecret: "s", LoginClientID: "w"},
	} {
		if _, err := kcadmin.New(cfg); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestProvisionCreatesAccountAndSendsActionsEmail(t *testing.T) {
	kc := kcadmintest.New(t)
	c := newClient(t, kc.URL, kcadmintest.Secret)
	var created []string
	res := c.Provision(t.Context(), "new@example.com", "", record(&created))
	if res.Status != kcadmin.StatusEmailSent || !res.Created || res.Code != "" || res.Err != nil {
		t.Fatalf("result %+v", res)
	}
	u := kc.ByEmail("new@example.com")
	if u == nil || len(created) != 1 || created[0] != u.ID || res.UserID != u.ID {
		t.Fatalf("user %+v, recorded %v", u, created)
	}
	if u.Username != "new@example.com" || !slices.Equal(u.RequiredActions, []string{"UPDATE_PASSWORD", "CONFIGURE_TOTP"}) {
		t.Fatalf("new user %+v", u)
	}
	if !slices.Equal(kc.Emails, []string{u.ID}) || !slices.Equal(kc.Actions[0], []string{"VERIFY_EMAIL", "UPDATE_PASSWORD", "CONFIGURE_TOTP"}) ||
		kc.Lifespans[0] != "259200" || kc.ClientIDs[0] != "nebula-web" {
		t.Fatalf("email %v %v %v %v", kc.Emails, kc.Actions, kc.Lifespans, kc.ClientIDs)
	}
	// Nothing outside the nebula realm was touched.
	for _, r := range kc.Requests {
		if !strings.Contains(r, "/realms/nebula/") || strings.Contains(r, "master") {
			t.Fatalf("request outside the realm: %s", r)
		}
	}
}

func TestProvisionNeverModifiesExistingAccount(t *testing.T) {
	kc := kcadmintest.New(t)
	existing := kc.Add("Known@Example.com", true)
	c := newClient(t, kc.URL, kcadmintest.Secret)
	var created []string
	for _, owned := range []string{"", "00000000-0000-0000-0000-000000000001"} {
		res := c.Provision(t.Context(), "known@example.com", owned, record(&created))
		if res.Status != kcadmin.StatusExisting || res.Created || res.UserID != "" {
			t.Fatalf("owned %q: %+v", owned, res)
		}
	}
	// Even an account Nebula created is left alone once it has a password.
	res := c.Provision(t.Context(), "known@example.com", existing.ID, record(&created))
	if res.Status != kcadmin.StatusExisting {
		t.Fatalf("own account with password: %+v", res)
	}
	if m := kc.Mutations(); len(m) != 0 || len(created) != 0 || len(kc.Emails) != 0 {
		t.Fatalf("existing account was modified: %v", m)
	}
}

func TestProvisionWithoutSMTPThenRetry(t *testing.T) {
	kc := kcadmintest.New(t)
	kc.SMTPBroken = true
	c := newClient(t, kc.URL, kcadmintest.Secret)
	var created []string
	res := c.Provision(t.Context(), "late@example.com", "", record(&created))
	if res.Status != kcadmin.StatusEmailFailed || res.Code != kcadmin.CodeEmailFailed || !res.Created || len(created) != 1 {
		t.Fatalf("result %+v", res)
	}
	if strings.Contains(res.Err.Error(), "secret smtp detail") {
		t.Fatal("Keycloak's response body leaked into the error")
	}

	// A retry without knowing the account is ours: it is someone's account now.
	if r := c.Provision(t.Context(), "late@example.com", "", record(&created)); r.Status != kcadmin.StatusExisting {
		t.Fatalf("unowned retry: %+v", r)
	}
	// SMTP fixed, retry with the recorded owner: the email goes out, no second account.
	kc.SMTPBroken = false
	r := c.Provision(t.Context(), "late@example.com", created[0], record(&created))
	if r.Status != kcadmin.StatusEmailSent || r.Created || len(kc.Users) != 1 || len(created) != 1 {
		t.Fatalf("retry: %+v, users %d", r, len(kc.Users))
	}
}

func TestProvisionStopsWhenOwnershipCannotBeRecorded(t *testing.T) {
	kc := kcadmintest.New(t)
	c := newClient(t, kc.URL, kcadmintest.Secret)
	res := c.Provision(t.Context(), "x@example.com", "", func(string) error { return errors.New("db down") })
	if res.Status != kcadmin.StatusFailed || !res.Created || len(kc.Emails) != 0 {
		t.Fatalf("result %+v, emails %v", res, kc.Emails)
	}
}

func TestProvisionWrongSecretAndUnreachable(t *testing.T) {
	kc := kcadmintest.New(t)
	res := newClient(t, kc.URL, "wrong").Provision(t.Context(), "a@example.com", "", record(new([]string)))
	if res.Status != kcadmin.StatusFailed || res.Code != kcadmin.CodeUnauthorized || strings.Contains(res.Err.Error(), "wrong") {
		t.Fatalf("wrong secret: %+v", res)
	}

	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	res = newClient(t, dead.URL, kcadmintest.Secret).Provision(t.Context(), "a@example.com", "", record(new([]string)))
	if res.Status != kcadmin.StatusFailed || res.Code != kcadmin.CodeUnavailable {
		t.Fatalf("unreachable: %+v", res)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if res := newClient(t, kc.URL, kcadmintest.Secret).Provision(ctx, "a@example.com", "", record(new([]string))); res.Status != kcadmin.StatusFailed {
		t.Fatalf("canceled: %+v", res)
	}
}

func TestTokenIsCachedAndRefreshedOn401(t *testing.T) {
	kc := kcadmintest.New(t)
	c := newClient(t, kc.URL, kcadmintest.Secret)
	kc.Add("a@example.com", true)
	for range 3 {
		c.Provision(t.Context(), "a@example.com", "", record(new([]string)))
	}
	if kc.TokenCalls != 1 {
		t.Fatalf("token calls %d, want 1 (cached)", kc.TokenCalls)
	}
	kc.RevokeTokens()
	if res := c.Provision(t.Context(), "a@example.com", "", record(new([]string))); res.Status != kcadmin.StatusExisting {
		t.Fatalf("after revoke: %+v", res)
	}
	if kc.TokenCalls != 2 {
		t.Fatalf("token calls %d, want 2 (refreshed once)", kc.TokenCalls)
	}
}

func TestRedirectsAndForeignLocationAreNotFollowed(t *testing.T) {
	var hits []string
	evil := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { hits = append(hits, r.URL.Path) }))
	defer evil.Close()
	kc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/token"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"t","expires_in":300}`))
		case r.Method == http.MethodGet:
			http.Redirect(w, r, evil.URL+"/steal", http.StatusFound)
		}
	}))
	defer kc.Close()
	res := newClient(t, kc.URL, "s").Provision(t.Context(), "a@example.com", "", record(new([]string)))
	if res.Status != kcadmin.StatusFailed || len(hits) != 0 {
		t.Fatalf("result %+v, evil hits %v", res, hits)
	}

	// Location naming another host: only its UUID is used, it is never requested.
	kc2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/token"):
			_, _ = w.Write([]byte(`{"access_token":"t","expires_in":300}`))
		case r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`[]`))
		case r.Method == http.MethodPost:
			w.Header().Set("Location", evil.URL+"/not-a-uuid")
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer kc2.Close()
	res = newClient(t, kc2.URL, "s").Provision(t.Context(), "a@example.com", "", record(new([]string)))
	if res.Status != kcadmin.StatusFailed || res.Code != kcadmin.CodeError || len(hits) != 0 {
		t.Fatalf("foreign location: %+v, hits %v", res, hits)
	}
}
