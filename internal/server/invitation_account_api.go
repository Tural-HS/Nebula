package server

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/kcadmin"
	"github.com/Tural-HS/Nebula/internal/ratelimit"
	"github.com/Tural-HS/Nebula/internal/store"
)

// Keycloak accounts for invitations (ADR-0046): when an admin invites someone
// with create_account, Nebula makes sure the address has a Keycloak account
// and Keycloak emails a set-password link. Existing accounts are never
// changed. Admin+ only, like every invitation route.

// AccountProvisioner creates accounts in the identity provider; *kcadmin.Client.
type AccountProvisioner interface {
	Provision(ctx context.Context, email, ownedID string, onCreated func(id string) error) kcadmin.Result
}

// Account operations per workspace: 10 per hour (per replica), for invites
// with create_account and retries alike, so a stolen admin session cannot
// mass-create accounts or flood mailboxes through Keycloak.
const (
	accountBurst   = 10
	accountWindow  = time.Hour
	accountTimeout = 25 * time.Second // below the request timeout
)

func newAccountLimiter() *ratelimit.Limiter {
	return ratelimit.New(float64(accountBurst)/accountWindow.Seconds(), accountBurst)
}

// accountView is the outcome shown to the admin. Messages are fixed texts per
// code: Keycloak's own responses never reach the client.
type accountView struct {
	Status  string `json:"status"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

var accountMessages = map[string]string{
	kcadmin.CodeEmailFailed: "The account was created, but Keycloak could not send the set-password email. " +
		"Configure SMTP for the realm in the Keycloak admin console (Realm settings → Email, Test connection), then send the account email again.",
	kcadmin.CodeUnavailable:  "Keycloak could not be reached; try again later.",
	kcadmin.CodeUnauthorized: "Keycloak refused Nebula's provisioning client; ask the server operator to check its secret and its manage-users and view-users roles.",
	kcadmin.CodeConflict:     "Keycloak has another account with this username; it was not changed. Resolve it in the Keycloak admin console.",
	kcadmin.CodeError:        "Keycloak returned an unexpected response; try again later.",
}

func (a *api) accountsDisabled(w http.ResponseWriter) bool {
	if a.accounts == nil {
		writeError(w, http.StatusConflict, "account_provisioning_disabled",
			"creating sign-in accounts is not enabled on this server (NEBULA_KEYCLOAK_ADMIN_URL)")
		return true
	}
	return false
}

func (a *api) allowAccount(w http.ResponseWriter, wsID uuid.UUID) bool {
	if ok, wait := a.accountLimiter.Allow(wsID.String()); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many account requests; try again later")
		return false
	}
	return true
}

// provisionAccount runs one attempt for a committed invitation and records
// it. It outlives a disconnected client: the attempt is audited either way.
func (a *api) provisionAccount(r *http.Request, wsID, invID uuid.UUID, email, owned string) (accountView, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), accountTimeout)
	defer cancel()
	res := a.accounts.Provision(ctx, email, owned, func(id string) error {
		return a.store.SetInvitationAccountUser(ctx, wsID, invID, id)
	})
	if res.Err != nil {
		// kcadmin errors name the operation and HTTP status only.
		a.logger.WarnContext(ctx, "keycloak account provisioning failed", "workspace_id", wsID,
			"invitation_id", invID, "status", res.Status, "code", res.Code, "error", res.Err)
	}
	if err := a.store.RecordInvitationAccount(ctx, wsID, principal(r).UserID, invID,
		store.AccountOutcome{Status: res.Status, Code: res.Code, Created: res.Created}); err != nil {
		return accountView{}, err
	}
	return accountView{Status: res.Status, Code: res.Code, Message: accountMessages[res.Code]}, nil
}

// retryInvitationAccount: POST /invitations/{id}/account. Sends the
// set-password email again for an account Nebula created (while it has no
// password), or creates the account if it still does not exist.
func (a *api) retryInvitationAccount(w http.ResponseWriter, r *http.Request) {
	if a.accountsDisabled(w) {
		return
	}
	id, ok := a.uuidParam(w, r, "invitationID")
	if !ok {
		return
	}
	ws := workspaceFrom(r)
	email, owned, err := a.store.InvitationAccount(r.Context(), ws.ID, id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if !a.allowAccount(w, ws.ID) {
		return
	}
	view, err := a.provisionAccount(r, ws.ID, id, email, owned)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"account": view})
}
