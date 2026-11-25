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
// changed. Admin+ only, like every invitation route, and only in workspaces
// the operator opted in (NEBULA_KEYCLOAK_PROVISION_WORKSPACES): any signed-in
// user can create a workspace and own it.

// AccountProvisioner creates accounts in the identity provider; *kcadmin.Client.
type AccountProvisioner interface {
	Provision(ctx context.Context, email, ownedID string, onOwned func(id string) error) kcadmin.Result
}

// Account operations (invites with create_account and retries alike), per
// replica: 10 per hour per workspace, 10 per hour per acting user across
// workspaces, and 30 per hour in all, so a stolen admin session, or one
// person admin of several workspaces, cannot mass-create accounts or flood
// mailboxes through Keycloak.
const (
	accountBurst       = 10
	accountActorBurst  = 10
	accountGlobalBurst = 30
	accountWindow      = time.Hour
	accountTimeout     = 25 * time.Second // default per attempt, below the request timeout
	accountRecordTime  = 5 * time.Second  // recording the outcome, after Keycloak
)

// accountLimits are the three account rate limits.
type accountLimits struct {
	workspace, actor, global *ratelimit.Limiter
}

func perWindow(burst int) *ratelimit.Limiter {
	return ratelimit.New(float64(burst)/accountWindow.Seconds(), burst)
}

func newAccountLimits() accountLimits {
	return accountLimits{workspace: perWindow(accountBurst), actor: perWindow(accountActorBurst), global: perWindow(accountGlobalBurst)}
}

// take consumes one token from every limit, or none: when one says no, the
// tokens already taken are given back. refund undoes a granted take (the
// request turned out invalid before Keycloak was called).
func (l accountLimits) take(wsID, actorID uuid.UUID) (ok bool, wait time.Duration, refund func()) {
	var refunds []func()
	undo := func() {
		for _, f := range refunds {
			f()
		}
	}
	for _, step := range []struct {
		lim *ratelimit.Limiter
		key string
	}{{l.global, "all"}, {l.workspace, wsID.String()}, {l.actor, actorID.String()}} {
		ok, wait, r := step.lim.Take(step.key)
		if !ok {
			undo()
			return false, wait, func() {}
		}
		refunds = append(refunds, r)
	}
	return true, 0, undo
}

// accountView is the outcome shown to the admin. Messages are fixed texts per
// code: Keycloak's own responses never reach the client. Status is one of the
// store.Account* values: "the address had an account" and "Nebula created
// one" are the same account_ensured.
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

// publicStatus maps a kcadmin status to the one admins see (and the store
// keeps): existing and email_sent are both account_ensured.
func publicStatus(s string) string {
	switch s {
	case kcadmin.StatusExisting, kcadmin.StatusEmailSent:
		return store.AccountEnsured
	case kcadmin.StatusEmailFailed:
		return store.AccountEmailFailed
	default:
		return store.AccountFailed
	}
}

// accountsEnabled: the server can create accounts and the operator opted this
// workspace in.
func (a *api) accountsEnabled(ws store.Workspace) bool {
	return a.accounts != nil && a.accountWorkspaces[ws.Slug]
}

func (a *api) accountsDisabled(w http.ResponseWriter, ws store.Workspace) bool {
	if !a.accountsEnabled(ws) {
		writeError(w, http.StatusConflict, "account_provisioning_disabled",
			"creating sign-in accounts is not enabled for this workspace; the server operator enables it (NEBULA_KEYCLOAK_PROVISION_WORKSPACES)")
		return true
	}
	return false
}

// takeAccount consumes the account rate limits for this request, or answers
// 429. Call refund when the request fails before Keycloak is called.
func (a *api) takeAccount(w http.ResponseWriter, r *http.Request, wsID uuid.UUID) (refund func(), ok bool) {
	ok, wait, refund := a.accountLimits.take(wsID, principal(r).UserID)
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many account requests; try again later")
		return nil, false
	}
	return refund, true
}

// provisionAccount runs one attempt for a committed invitation and records
// it. It outlives a disconnected client: the attempt is audited either way.
func (a *api) provisionAccount(r *http.Request, wsID, invID uuid.UUID, email, owned string) (accountView, error) {
	base := context.WithoutCancel(r.Context())
	ctx, cancel := context.WithTimeout(base, a.accountTimeout)
	defer cancel()
	res := a.accounts.Provision(ctx, email, owned, func(id string) error {
		return a.store.SetInvitationAccountUser(ctx, wsID, invID, id)
	})
	// Whether the address already had an account goes to the operator log
	// only: the workspace audit log and the API answer the same either way.
	a.logger.InfoContext(ctx, "keycloak account attempt", "workspace_id", wsID, "invitation_id", invID,
		"outcome", res.Status, "created", res.Created, "code", res.Code)
	if res.Err != nil {
		// kcadmin errors name the operation and HTTP status only.
		a.logger.WarnContext(ctx, "keycloak account provisioning failed", "workspace_id", wsID,
			"invitation_id", invID, "status", res.Status, "code", res.Code, "error", res.Err)
	}
	// Recorded with its own deadline: a Keycloak call that used up the
	// attempt's time must still leave its outcome and audit event.
	rctx, rcancel := context.WithTimeout(base, accountRecordTime)
	defer rcancel()
	status := publicStatus(res.Status)
	if err := a.store.RecordInvitationAccount(rctx, wsID, principal(r).UserID, invID,
		store.AccountOutcome{Status: status, Code: res.Code}); err != nil {
		return accountView{}, err
	}
	return accountView{Status: status, Code: res.Code, Message: accountMessages[res.Code]}, nil
}

// retryInvitationAccount: POST /invitations/{id}/account. Sends the
// set-password email again for an account Nebula created (while nobody has
// set it up), or creates the account if it still does not exist.
func (a *api) retryInvitationAccount(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	if a.accountsDisabled(w, ws) {
		return
	}
	id, ok := a.uuidParam(w, r, "invitationID")
	if !ok {
		return
	}
	email, owned, err := a.store.InvitationAccount(r.Context(), ws.ID, id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if _, ok := a.takeAccount(w, r, ws.ID); !ok {
		return
	}
	view, err := a.provisionAccount(r, ws.ID, id, email, owned)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"account": view})
}

// slugSet: workspace slugs are immutable, so the slug names one workspace
// for as long as it exists.
func slugSet(slugs []string) map[string]bool {
	out := make(map[string]bool, len(slugs))
	for _, s := range slugs {
		out[s] = true
	}
	return out
}
