// Package kcadmin creates Keycloak accounts for invited people (ADR-0046).
//
// It talks to the Keycloak admin REST API of one realm (never master) as the
// service account of a dedicated confidential client that holds only the
// realm-management roles manage-users and view-users. It can look users up,
// create a user and ask Keycloak to email a set-password link; it never
// changes or deletes an existing account.
//
// Every request goes through a safehttp client (no redirects, no proxy,
// timeouts) to URLs built from configuration only: nothing in a Keycloak
// response is ever used as a request URL.
package kcadmin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/safehttp"
)

// Actions are the required actions of a new account: set a password and
// enrol an authenticator app, also when the person signs in another way.
var Actions = []string{"UPDATE_PASSWORD", "CONFIGURE_TOTP"}

// EmailActions are the actions of the link Keycloak emails. VERIFY_EMAIL
// makes Keycloak mark the address verified when the link is followed (the
// other actions alone leave emailVerified false), which invitations need
// (ADR-0016). It is not a required action of the account itself: without
// the link nobody can sign in anyway, and a verification mail at sign-in
// would need SMTP again.
var EmailActions = []string{"VERIFY_EMAIL", "UPDATE_PASSWORD", "CONFIGURE_TOTP"}

// LinkLifespan is how long the set-password link in Keycloak's email works.
const LinkLifespan = 72 * time.Hour

const (
	requestTimeout = 10 * time.Second
	maxBody        = 1 << 20
	tokenLeeway    = 30 * time.Second
)

// Statuses of an account attempt, stored on the invitation.
const (
	StatusExisting    = "existing"     // an account exists; nothing in Keycloak was changed
	StatusEmailSent   = "email_sent"   // Nebula's account; Keycloak sent the set-password email
	StatusEmailFailed = "email_failed" // Nebula's account; Keycloak could not send the email (SMTP)
	StatusFailed      = "failed"       // nothing was created (Keycloak unreachable, refused, conflict)
)

// Error codes shown to admins and recorded in the audit event.
const (
	CodeEmailFailed  = "idp_email_failed"
	CodeUnavailable  = "idp_unavailable"
	CodeUnauthorized = "idp_unauthorized"
	CodeConflict     = "idp_conflict"
	CodeError        = "idp_error"
)

// Config is the provisioning client's configuration.
type Config struct {
	BaseURL       string // Keycloak base URL reachable from Nebula, e.g. http://keycloak:8080
	Realm         string // the realm Nebula signs users into; never "master"
	ClientID      string // confidential client with a service account
	ClientSecret  string
	LoginClientID string        // the web client: "back to application" after the actions
	Timeout       time.Duration // per request; default 10s
}

// Client is safe for concurrent use. Account operations are serialized so two
// admins retrying at once cannot create two users for one address.
type Client struct {
	cfg   Config
	http  *http.Client
	opts  safehttp.Options
	admin string // <base>/admin/realms/<realm>
	token string // <base>/realms/<realm>/protocol/openid-connect/token

	mu       sync.Mutex // serializes Provision
	tokMu    sync.Mutex
	access   string
	tokenExp time.Time
	now      func() time.Time
}

// New returns a client. The Keycloak address is operator configuration (an
// internal service, typically a private IP), so private targets are allowed;
// redirects and proxies are still refused by safehttp.
func New(cfg Config) (*Client, error) {
	if cfg.Realm == "" || strings.EqualFold(cfg.Realm, "master") {
		return nil, errors.New("kcadmin: the realm must be set and must not be master")
	}
	if cfg.ClientID == "" || cfg.ClientSecret == "" || cfg.LoginClientID == "" {
		return nil, errors.New("kcadmin: client id, secret and login client id are required")
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = requestTimeout
	}
	opts := safehttp.Options{AllowPrivate: true, Timeout: cfg.Timeout}
	base, err := safehttp.ValidateURL(cfg.BaseURL, opts)
	if err != nil {
		return nil, fmt.Errorf("kcadmin: base URL: %w", err)
	}
	if base.RawQuery != "" {
		return nil, errors.New("kcadmin: base URL must not contain a query")
	}
	root := strings.TrimRight(base.String(), "/")
	realm := url.PathEscape(cfg.Realm)
	return &Client{
		cfg: cfg, http: safehttp.NewClient(opts), opts: opts,
		admin: root + "/admin/realms/" + realm,
		token: root + "/realms/" + realm + "/protocol/openid-connect/token",
		now:   time.Now,
	}, nil
}

// Error is a failed Keycloak call. It never contains a response body, a
// token or the secret: only the operation, the HTTP status and a code.
type Error struct {
	Op     string
	Status int // 0: no response (network error, timeout)
	Code   string
	err    error
}

func (e *Error) Error() string {
	if e.Status == 0 {
		return fmt.Sprintf("keycloak %s: %s", e.Op, e.Code)
	}
	return fmt.Sprintf("keycloak %s: HTTP %d (%s)", e.Op, e.Status, e.Code)
}

func (e *Error) Unwrap() error { return e.err }

func codeFor(status int) string {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return CodeUnauthorized
	case status == http.StatusConflict:
		return CodeConflict
	case status >= 500:
		return CodeUnavailable
	default:
		return CodeError
	}
}

// accessToken returns a cached service account token, fetching a new one
// shortly before the old one expires.
func (c *Client) accessToken(ctx context.Context, refresh bool) (string, error) {
	c.tokMu.Lock()
	defer c.tokMu.Unlock()
	if !refresh && c.access != "" && c.now().Before(c.tokenExp) {
		return c.access, nil
	}
	c.access = ""
	form := url.Values{"grant_type": {"client_credentials"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.token, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	// client_secret_basic: RFC 6749 2.3.1 form-encodes both parts.
	req.SetBasicAuth(url.QueryEscape(c.cfg.ClientID), url.QueryEscape(c.cfg.ClientSecret))
	res, err := safehttp.Do(ctx, c.http, c.opts, req)
	if err != nil {
		return "", &Error{Op: "token", Code: CodeUnavailable, err: err}
	}
	defer drain(res)
	if res.StatusCode != http.StatusOK {
		code := codeFor(res.StatusCode)
		if res.StatusCode == http.StatusBadRequest { // invalid_client / unauthorized_client
			code = CodeUnauthorized
		}
		return "", &Error{Op: "token", Status: res.StatusCode, Code: code}
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&tok); err != nil || tok.AccessToken == "" {
		return "", &Error{Op: "token", Status: res.StatusCode, Code: CodeError}
	}
	c.access = tok.AccessToken
	c.tokenExp = c.now().Add(time.Duration(tok.ExpiresIn)*time.Second - tokenLeeway)
	return c.access, nil
}

// call sends one admin API request; a 401 refreshes the token once.
func (c *Client) call(ctx context.Context, op, method, rawURL string, body any) (*http.Response, error) {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	for attempt := 0; ; attempt++ {
		tok, err := c.accessToken(ctx, attempt > 0)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, method, rawURL, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := safehttp.Do(ctx, c.http, c.opts, req)
		if err != nil {
			return nil, &Error{Op: op, Code: CodeUnavailable, err: err}
		}
		if res.StatusCode == http.StatusUnauthorized && attempt == 0 {
			drain(res)
			continue
		}
		return res, nil
	}
}

func drain(res *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, maxBody))
	_ = res.Body.Close()
}

type user struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Email    string `json:"email"`
}

// findByEmail returns the ID of the account with exactly this email, or "".
func (c *Client) findByEmail(ctx context.Context, email string) (string, error) {
	q := url.Values{"email": {email}, "exact": {"true"}, "briefRepresentation": {"true"}, "max": {"5"}}
	res, err := c.call(ctx, "find user", http.MethodGet, c.admin+"/users?"+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	defer drain(res)
	if res.StatusCode != http.StatusOK {
		return "", &Error{Op: "find user", Status: res.StatusCode, Code: codeFor(res.StatusCode)}
	}
	var users []user
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&users); err != nil {
		return "", &Error{Op: "find user", Status: res.StatusCode, Code: CodeError, err: err}
	}
	for _, u := range users {
		if strings.EqualFold(u.Email, email) {
			if _, err := uuid.Parse(u.ID); err != nil {
				return "", &Error{Op: "find user", Status: res.StatusCode, Code: CodeError}
			}
			return u.ID, nil
		}
	}
	return "", nil
}

func (c *Client) userURL(id, suffix string) string {
	return c.admin + "/users/" + url.PathEscape(id) + suffix
}

// hasPassword reports whether the account has a password credential.
func (c *Client) hasPassword(ctx context.Context, id string) (bool, error) {
	res, err := c.call(ctx, "credentials", http.MethodGet, c.userURL(id, "/credentials"), nil)
	if err != nil {
		return false, err
	}
	defer drain(res)
	if res.StatusCode != http.StatusOK {
		return false, &Error{Op: "credentials", Status: res.StatusCode, Code: codeFor(res.StatusCode)}
	}
	var creds []struct {
		Type string `json:"type"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&creds); err != nil {
		return false, &Error{Op: "credentials", Status: res.StatusCode, Code: CodeError, err: err}
	}
	for _, cr := range creds {
		if cr.Type == "password" {
			return true, nil
		}
	}
	return false, nil
}

// create makes an account without credentials (nobody can sign in until the
// emailed actions are done) and returns its ID. A taken username or email is
// an Error with CodeConflict.
func (c *Client) create(ctx context.Context, email string) (string, error) {
	body := map[string]any{
		"username": email, "email": email, "enabled": true, "emailVerified": false,
		"requiredActions": Actions,
	}
	res, err := c.call(ctx, "create user", http.MethodPost, c.admin+"/users", body)
	if err != nil {
		return "", err
	}
	defer drain(res)
	if res.StatusCode != http.StatusCreated {
		return "", &Error{Op: "create user", Status: res.StatusCode, Code: codeFor(res.StatusCode)}
	}
	// Only the last path segment of Location is used, and only if it is a
	// UUID: the header is never requested (it could name another host).
	loc, err := url.Parse(res.Header.Get("Location"))
	if err != nil {
		return "", &Error{Op: "create user", Status: res.StatusCode, Code: CodeError, err: err}
	}
	id := path.Base(loc.Path)
	if _, err := uuid.Parse(id); err != nil {
		return "", &Error{Op: "create user", Status: res.StatusCode, Code: CodeError, err: err}
	}
	return id, nil
}

// sendActions asks Keycloak to email the set-password link. Keycloak sends it
// with the realm's own SMTP settings; without them this fails.
func (c *Client) sendActions(ctx context.Context, id string) error {
	q := url.Values{"client_id": {c.cfg.LoginClientID}, "lifespan": {strconv.Itoa(int(LinkLifespan.Seconds()))}}
	res, err := c.call(ctx, "execute-actions-email", http.MethodPut, c.userURL(id, "/execute-actions-email?"+q.Encode()), EmailActions)
	if err != nil {
		return err
	}
	defer drain(res)
	if res.StatusCode != http.StatusNoContent && res.StatusCode != http.StatusOK {
		code := codeFor(res.StatusCode)
		if code != CodeUnauthorized {
			code = CodeEmailFailed // SMTP missing or failing (500), or the mail was refused
		}
		return &Error{Op: "execute-actions-email", Status: res.StatusCode, Code: code}
	}
	return nil
}

// Result is the outcome of Provision.
type Result struct {
	Status  string // StatusExisting, StatusEmailSent, StatusEmailFailed, StatusFailed
	Created bool   // this attempt created the account
	UserID  string // the account Nebula owns (created now or earlier); "" otherwise
	Code    string // set when Status is StatusEmailFailed or StatusFailed
	Err     error  // the failed call, for the server log (no secrets)
}

// Provision makes sure email has an account (ADR-0046):
//
//   - an account with this email exists and is not ownedID (or already has a
//     password): StatusExisting, nothing is changed;
//   - ownedID (created by Nebula earlier) still has no password: the
//     set-password email is sent again;
//   - no account: it is created, onCreated records its ID (so a retry knows
//     Nebula owns it), then the email is sent.
//
// onCreated failing stops before the email, so an unrecorded account never
// receives a link. Provision never returns an error: failures are a Result.
func (c *Client) Provision(ctx context.Context, email, ownedID string, onCreated func(id string) error) Result {
	c.mu.Lock()
	defer c.mu.Unlock()

	id, err := c.findByEmail(ctx, email)
	if err != nil {
		return failed(err)
	}
	created := false
	switch {
	case id != "" && id != ownedID:
		return Result{Status: StatusExisting}
	case id != "": // ours: resend only while it has no password
		has, err := c.hasPassword(ctx, id)
		if err != nil {
			return failed(err)
		}
		if has {
			return Result{Status: StatusExisting, UserID: id}
		}
	default:
		id, err = c.create(ctx, email)
		var ke *Error
		if errors.As(err, &ke) && ke.Code == CodeConflict {
			// Created concurrently (console, another replica) or a username clash.
			if other, ferr := c.findByEmail(ctx, email); ferr == nil && other != "" {
				return Result{Status: StatusExisting}
			}
			return failed(err)
		}
		if err != nil {
			return failed(err)
		}
		created = true
		if err := onCreated(id); err != nil {
			return Result{Status: StatusFailed, Created: true, Code: CodeError, Err: err}
		}
	}
	if err := c.sendActions(ctx, id); err != nil {
		// The account exists and is ours; only the email is missing.
		r := failed(err) // CodeEmailFailed, or CodeUnauthorized for a refused token
		r.Status, r.Created, r.UserID = StatusEmailFailed, created, id
		return r
	}
	return Result{Status: StatusEmailSent, Created: created, UserID: id}
}

func failed(err error) Result {
	code := CodeError
	var ke *Error
	switch {
	case errors.As(err, &ke):
		code = ke.Code
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled):
		code = CodeUnavailable
	}
	return Result{Status: StatusFailed, Code: code, Err: err}
}
