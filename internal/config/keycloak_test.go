package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestKeycloakProvisioningDisabledByDefault(t *testing.T) {
	cfg, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Keycloak.Enabled() || !reflect.DeepEqual(cfg.Keycloak, Keycloak{}) {
		t.Fatalf("provisioning must be off by default: %+v", cfg.Keycloak)
	}
}

func TestKeycloakProvisioning(t *testing.T) {
	const secret = "kc-provisioner-Secret value" // never echoed
	dir := t.TempDir()
	file := filepath.Join(dir, "secret")
	if err := os.WriteFile(file, []byte(secret+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(env(map[string]string{
		"NEBULA_KEYCLOAK_ADMIN_URL":               "http://keycloak:8080/",
		"NEBULA_KEYCLOAK_PROVISIONER_SECRET_FILE": file,
		"NEBULA_KEYCLOAK_PROVISION_WORKSPACES":    " Pilot-Co, acme,,acme ",
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := Keycloak{AdminURL: "http://keycloak:8080", Realm: "nebula", ClientID: "nebula-provisioner",
		ClientSecret: secret, LoginClientID: "nebula-web", Workspaces: []string{"acme", "pilot-co"}}
	if !reflect.DeepEqual(cfg.Keycloak, want) || !cfg.Keycloak.Enabled() {
		t.Fatalf("got %+v", cfg.Keycloak)
	}

	for name, tc := range map[string]struct {
		vars map[string]string
		want string
	}{
		"secret missing":      {map[string]string{"NEBULA_KEYCLOAK_ADMIN_URL": "http://keycloak:8080"}, "NEBULA_KEYCLOAK_PROVISIONER_SECRET (or _FILE) is required"},
		"secret without url":  {map[string]string{"NEBULA_KEYCLOAK_PROVISIONER_SECRET": secret}, "NEBULA_KEYCLOAK_ADMIN_URL is not"},
		"master realm":        {map[string]string{"NEBULA_OIDC_ISSUER": "https://idp.example.com/realms/master"}, "master realm"},
		"issuer not keycloak": {map[string]string{"NEBULA_OIDC_ISSUER": "https://login.example.com/"}, "/realms/<realm>"},
		"http to public host": {map[string]string{"NEBULA_KEYCLOAK_ADMIN_URL": "http://auth.example.com"}, "must use https in production"},
		"http to IP":          {map[string]string{"NEBULA_KEYCLOAK_ADMIN_URL": "http://10.0.0.5:8080"}, "must use https in production"},
		"http to localhost":   {map[string]string{"NEBULA_KEYCLOAK_ADMIN_URL": "http://localhost:8080"}, "must use https in production"},
		"credentials in url":  {map[string]string{"NEBULA_KEYCLOAK_ADMIN_URL": "https://u:p@auth.example.com"}, "must not contain credentials"},
		"not a url":           {map[string]string{"NEBULA_KEYCLOAK_ADMIN_URL": "keycloak:8080"}, "absolute http(s) URL"},
		"empty client id":     {map[string]string{"NEBULA_KEYCLOAK_LOGIN_CLIENT_ID": " "}, ""}, // trimmed to default
		"bad workspace slug":  {map[string]string{"NEBULA_KEYCLOAK_PROVISION_WORKSPACES": "acme, -x,a b"}, "invalid: -x, a b"},
		"workspaces only":     {map[string]string{"NEBULA_KEYCLOAK_PROVISION_WORKSPACES": "acme"}, "NEBULA_KEYCLOAK_PROVISION_WORKSPACES is set but"},
	} {
		t.Run(name, func(t *testing.T) {
			vars := map[string]string{"NEBULA_KEYCLOAK_ADMIN_URL": "http://keycloak:8080", "NEBULA_KEYCLOAK_PROVISIONER_SECRET": secret}
			for k, v := range tc.vars {
				vars[k] = v
			}
			if name == "secret missing" {
				delete(vars, "NEBULA_KEYCLOAK_PROVISIONER_SECRET")
			}
			if name == "workspaces only" {
				delete(vars, "NEBULA_KEYCLOAK_PROVISIONER_SECRET")
			}
			if name == "secret without url" || name == "workspaces only" {
				vars["NEBULA_KEYCLOAK_ADMIN_URL"] = ""
			}
			_, err := Load(env(vars))
			if tc.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %v, want %q", err, tc.want)
			}
			if strings.Contains(err.Error(), secret) {
				t.Fatal("error leaks the secret")
			}
		})
	}
}

func TestKeycloakHTTPAllowedInDevelopment(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"NEBULA_ENV": "development", "NEBULA_OIDC_ISSUER": "http://localhost:8081/realms/nebula",
		"NEBULA_KEYCLOAK_ADMIN_URL": "http://localhost:8081", "NEBULA_KEYCLOAK_PROVISIONER_SECRET": "dev",
	}))
	if err != nil || cfg.Keycloak.Realm != "nebula" {
		t.Fatalf("cfg %+v, err %v", cfg.Keycloak, err)
	}
	// Configured but no workspace opted in: off everywhere.
	if cfg.Keycloak.Enabled() || len(cfg.Keycloak.Workspaces) != 0 {
		t.Fatalf("enabled without workspaces: %+v", cfg.Keycloak)
	}
}

func TestIssuerRealm(t *testing.T) {
	for in, want := range map[string]string{
		"https://auth.example.com/realms/nebula":        "nebula",
		"https://auth.example.com/auth/realms/acme%20x": "acme x",
		"https://auth.example.com/realms/":              "",
		"https://auth.example.com/":                     "",
		"::":                                            "",
	} {
		if got := issuerRealm(in); got != want {
			t.Errorf("issuerRealm(%q) = %q, want %q", in, got, want)
		}
	}
}
