// Package kcadmintest is an in-memory Keycloak admin API for tests: the
// token endpoint and the few user endpoints kcadmin uses. Every request is
// recorded so tests can assert that existing accounts are never modified.
package kcadmintest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

// Fake Keycloak credentials for tests.
const (
	Realm    = "nebula"
	ClientID = "nebula-provisioner"
	Secret   = "fake-provisioner-secret"
)

// User is an account in the fake realm.
type User struct {
	ID              string
	Username, Email string
	Password        bool
	RequiredActions []string
}

// Server is a fake Keycloak. Set SMTPBroken to make execute-actions-email
// fail like a realm without SMTP.
type Server struct {
	*httptest.Server
	mu         sync.Mutex
	Users      map[string]*User // by ID
	Requests   []string         // "METHOD /path" in order
	Emails     []string         // user IDs that got an actions email
	Actions    [][]string       // actions of each email
	Lifespans  []string
	ClientIDs  []string
	SMTPBroken bool
	TokenCalls int
	tokens     map[string]bool
}

// New starts a fake Keycloak; it stops with the test.
func New(t *testing.T) *Server {
	t.Helper()
	s := &Server{Users: map[string]*User{}, tokens: map[string]bool{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// Add puts an existing account into the realm and returns it.
func (s *Server) Add(email string, password bool) *User {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := &User{ID: uuid.NewString(), Username: strings.ToLower(email), Email: strings.ToLower(email), Password: password}
	s.Users[u.ID] = u
	return u
}

// ByEmail returns the account with this email, or nil.
func (s *Server) ByEmail(email string) *User {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.byEmail(email)
}

func (s *Server) byEmail(email string) *User {
	for _, u := range s.Users {
		if strings.EqualFold(u.Email, email) {
			return u
		}
	}
	return nil
}

// RevokeTokens makes every issued token invalid (an expired token).
func (s *Server) RevokeTokens() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens = map[string]bool{}
}

// Mutations lists recorded requests other than GET and the token endpoint.
func (s *Server) Mutations() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, r := range s.Requests {
		if !strings.HasPrefix(r, "GET ") && !strings.Contains(r, "/protocol/openid-connect/token") {
			out = append(out, r)
		}
	}
	return out
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Requests = append(s.Requests, r.Method+" "+r.URL.Path)
	admin := "/admin/realms/" + Realm
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/realms/"+Realm+"/protocol/openid-connect/token":
		s.TokenCalls++
		id, secret, ok := r.BasicAuth()
		id, _ = url.QueryUnescape(id)
		secret, _ = url.QueryUnescape(secret)
		if !ok || id != ClientID || secret != Secret || r.FormValue("grant_type") != "client_credentials" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
			return
		}
		tok := uuid.NewString()
		s.tokens[tok] = true
		writeJSON(w, http.StatusOK, map[string]any{"access_token": tok, "expires_in": 300, "token_type": "Bearer"})
		return
	case !strings.HasPrefix(r.URL.Path, admin+"/"):
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if !s.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")] {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	rest := strings.Split(strings.TrimPrefix(r.URL.Path, admin+"/"), "/")
	switch {
	case r.Method == http.MethodGet && len(rest) == 1 && rest[0] == "users":
		out := []map[string]any{}
		if u := s.byEmail(r.URL.Query().Get("email")); u != nil && r.URL.Query().Get("exact") == "true" {
			out = append(out, map[string]any{"id": u.ID, "username": u.Username, "email": u.Email})
		}
		writeJSON(w, http.StatusOK, out)
	case r.Method == http.MethodPost && len(rest) == 1 && rest[0] == "users":
		var body struct {
			Username        string   `json:"username"`
			Email           string   `json:"email"`
			RequiredActions []string `json:"requiredActions"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		for _, u := range s.Users {
			if strings.EqualFold(u.Username, body.Username) || strings.EqualFold(u.Email, body.Email) {
				writeJSON(w, http.StatusConflict, map[string]any{"errorMessage": "User exists with same username"})
				return
			}
		}
		u := &User{ID: uuid.NewString(), Username: body.Username, Email: body.Email, RequiredActions: body.RequiredActions}
		s.Users[u.ID] = u
		w.Header().Set("Location", "http://keycloak.internal.test"+admin+"/users/"+u.ID)
		w.WriteHeader(http.StatusCreated)
	case len(rest) == 3 && rest[0] == "users" && r.Method == http.MethodGet && rest[2] == "credentials":
		u := s.Users[rest[1]]
		if u == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		creds := []map[string]any{}
		if u.Password {
			creds = append(creds, map[string]any{"type": "password"})
		}
		writeJSON(w, http.StatusOK, creds)
	case len(rest) == 3 && rest[0] == "users" && r.Method == http.MethodPut && rest[2] == "execute-actions-email":
		u := s.Users[rest[1]]
		if u == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if s.SMTPBroken {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"errorMessage": "Failed to send execute actions email: secret smtp detail"})
			return
		}
		var actions []string
		_ = json.NewDecoder(r.Body).Decode(&actions)
		s.Emails = append(s.Emails, u.ID)
		s.Actions = append(s.Actions, actions)
		s.Lifespans = append(s.Lifespans, r.URL.Query().Get("lifespan"))
		s.ClientIDs = append(s.ClientIDs, r.URL.Query().Get("client_id"))
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
