package kcadmin_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/kcadmin"
)

// TestLiveDevKeycloak runs against a real Keycloak with the dev realm
// (deploy/keycloak/nebula-realm.json) and Mailpit, e.g.
//
//	NEBULA_TEST_KEYCLOAK_URL=http://localhost:8081 go test ./internal/kcadmin -run Live
//
// It creates one synthetic account per run (kc-live-<uuid>@example.com).
func TestLiveDevKeycloak(t *testing.T) {
	base := os.Getenv("NEBULA_TEST_KEYCLOAK_URL")
	if base == "" {
		t.Skip("NEBULA_TEST_KEYCLOAK_URL is not set")
	}
	c, err := kcadmin.New(kcadmin.Config{BaseURL: base, Realm: "nebula", ClientID: "nebula-provisioner",
		ClientSecret: "nebula-provisioner-dev-only", LoginClientID: "nebula-web"})
	if err != nil {
		t.Fatal(err)
	}
	email := "kc-live-" + uuid.NewString()[:8] + "@example.com"
	var owned string
	res := c.Provision(t.Context(), email, "", func(id string) error { owned = id; return nil })
	if res.Status != kcadmin.StatusEmailSent || !res.Created || owned == "" {
		t.Fatalf("new account: %+v", res)
	}
	// Keycloak sent the set-password mail through the realm's SMTP (Mailpit).
	if !mailpitHas(t, email, "login-actions/action-token") {
		t.Fatal("no Keycloak email with an action link in Mailpit")
	}
	// Retry for our account without a password: resent, not recreated.
	if r := c.Provision(t.Context(), email, owned, func(string) error { t.Fatal("recreated"); return nil }); r.Status != kcadmin.StatusEmailSent || r.Created {
		t.Fatalf("retry: %+v", r)
	}
	// Retry that never learned the ID (failed record): the realm kept the
	// nebula_provisioned tag (declared in the user profile), so it is
	// recognised and adopted.
	var adopted string
	if r := c.Provision(t.Context(), email, "", func(id string) error { adopted = id; return nil }); r.Status != kcadmin.StatusEmailSent || adopted != owned {
		t.Fatalf("retry without ID: %+v (adopted %q)", r, adopted)
	}
	// Seed user alice: existing, untouched.
	if r := c.Provision(t.Context(), "alice@example.com", "", func(string) error { t.Fatal("created alice"); return nil }); r.Status != kcadmin.StatusExisting {
		t.Fatalf("alice: %+v", r)
	}
}

func mailpitHas(t *testing.T, to, needle string) bool {
	t.Helper()
	api := os.Getenv("NEBULA_TEST_MAILPIT_API")
	if api == "" {
		api = "http://localhost:8025/api/v1"
	}
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(300 * time.Millisecond) {
		res, err := get(t, api+"/search?query="+url.QueryEscape("to:"+to))
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Messages []struct {
				ID string `json:"ID"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(res.Body).Decode(&body)
		_ = res.Body.Close()
		for _, m := range body.Messages {
			msg, err := get(t, api+"/message/"+m.ID)
			if err != nil {
				t.Fatal(err)
			}
			var full struct{ Text string }
			_ = json.NewDecoder(msg.Body).Decode(&full)
			_ = msg.Body.Close()
			if strings.Contains(full.Text, needle) {
				return true
			}
		}
	}
	return false
}

// get fetches a local Mailpit API URL (test helper).
func get(t *testing.T, u string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	return http.DefaultClient.Do(req) // #nosec G107 G704 -- test helper, local Mailpit
}
