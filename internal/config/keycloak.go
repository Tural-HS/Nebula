package config

import (
	"errors"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// workspaceSlug is the workspace slug format (store.CreateWorkspace).
var workspaceSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)

// provisionWorkspaces parses NEBULA_KEYCLOAK_PROVISION_WORKSPACES: comma-
// separated workspace slugs, deduplicated and sorted.
func provisionWorkspaces(raw string) ([]string, error) {
	var out, bad []string
	for part := range strings.SplitSeq(raw, ",") {
		slug := strings.ToLower(strings.TrimSpace(part))
		switch {
		case slug == "":
		case !workspaceSlug.MatchString(slug):
			bad = append(bad, slug)
		case !slices.Contains(out, slug):
			out = append(out, slug)
		}
	}
	if len(bad) > 0 {
		return nil, errors.New("NEBULA_KEYCLOAK_PROVISION_WORKSPACES must be comma-separated workspace slugs (lowercase letters, digits, hyphens); invalid: " +
			strings.Join(bad, ", "))
	}
	slices.Sort(out)
	return out, nil
}

// loadKeycloak reads the account provisioning settings (ADR-0046). The realm
// is the one in the issuer, so accounts are created where users sign in; the
// master realm is refused. The admin API is not public (Caddy blocks /admin),
// so production reaches Keycloak over the compose network: plain http is
// allowed there only for a single-label host name such as "keycloak".
func loadKeycloak(get func(key, def string) string, getenv func(string) string, issuer, env string) (Keycloak, error) {
	k := Keycloak{
		AdminURL:      strings.TrimRight(get("NEBULA_KEYCLOAK_ADMIN_URL", ""), "/"),
		ClientID:      get("NEBULA_KEYCLOAK_PROVISIONER_CLIENT_ID", "nebula-provisioner"),
		ClientSecret:  getenv("NEBULA_KEYCLOAK_PROVISIONER_SECRET"), // not trimmed
		LoginClientID: get("NEBULA_KEYCLOAK_LOGIN_CLIENT_ID", "nebula-web"),
	}
	workspaces, wsErr := provisionWorkspaces(get("NEBULA_KEYCLOAK_PROVISION_WORKSPACES", ""))
	if k.AdminURL == "" {
		switch {
		case k.ClientSecret != "":
			return Keycloak{}, errors.New("NEBULA_KEYCLOAK_PROVISIONER_SECRET is set but NEBULA_KEYCLOAK_ADMIN_URL is not")
		case len(workspaces) > 0 || wsErr != nil:
			return Keycloak{}, errors.New("NEBULA_KEYCLOAK_PROVISION_WORKSPACES is set but NEBULA_KEYCLOAK_ADMIN_URL is not")
		}
		return Keycloak{}, nil
	}
	k.Workspaces = workspaces
	var errs []error
	if wsErr != nil {
		errs = append(errs, wsErr)
	}
	u, err := url.Parse(k.AdminURL)
	switch {
	case err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http"):
		errs = append(errs, errors.New("NEBULA_KEYCLOAK_ADMIN_URL must be an absolute http(s) URL"))
	case u.User != nil || u.RawQuery != "" || u.Fragment != "":
		errs = append(errs, errors.New("NEBULA_KEYCLOAK_ADMIN_URL must not contain credentials, a query or a fragment"))
	case env == "production" && u.Scheme != "https" && !internalHost(u.Hostname()):
		errs = append(errs, errors.New("NEBULA_KEYCLOAK_ADMIN_URL must use https in production, or http to a compose service name (e.g. http://keycloak:8080)"))
	}
	if k.ClientSecret == "" {
		errs = append(errs, errors.New("NEBULA_KEYCLOAK_PROVISIONER_SECRET (or _FILE) is required when NEBULA_KEYCLOAK_ADMIN_URL is set"))
	}
	if k.ClientID == "" || k.LoginClientID == "" {
		errs = append(errs, errors.New("NEBULA_KEYCLOAK_PROVISIONER_CLIENT_ID and NEBULA_KEYCLOAK_LOGIN_CLIENT_ID must not be empty"))
	}
	k.Realm = issuerRealm(issuer)
	switch {
	case k.Realm == "":
		errs = append(errs, errors.New("NEBULA_KEYCLOAK_ADMIN_URL needs NEBULA_OIDC_ISSUER of the form https://<host>/realms/<realm>"))
	case strings.EqualFold(k.Realm, "master"):
		errs = append(errs, errors.New("account provisioning must not use the master realm"))
	}
	return k, errors.Join(errs...)
}

// issuerRealm returns <realm> of a Keycloak issuer URL .../realms/<realm>.
func issuerRealm(issuer string) string {
	u, err := url.Parse(issuer)
	if err != nil {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if n := len(parts); n >= 2 && parts[n-2] == "realms" && parts[n-1] != "" {
		if r, err := url.PathUnescape(parts[n-1]); err == nil {
			return r
		}
	}
	return ""
}

// internalHost: a single-label name (a compose service), not an IP literal.
func internalHost(h string) bool {
	if _, err := netip.ParseAddr(h); err == nil {
		return false
	}
	return h != "" && !strings.Contains(h, ".") && !strings.EqualFold(h, "localhost")
}
