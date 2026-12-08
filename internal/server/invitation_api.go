package server

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Tural-HS/Nebula/internal/store"
)

// Invitations (ADR-0016). Managing them is admin+ within a workspace;
// previewing and accepting is for the signed-in invitee and not workspace
// scoped. Tokens travel in request bodies, never in URLs, so they do not end
// up in access or proxy logs.

func (a *api) invitationAdminRoutes(r chi.Router) {
	admin := r.With(requireRole(store.RoleAdmin))
	admin.Get("/invitations", a.listInvitations)
	admin.Post("/invitations", a.createInvitation)
	admin.Post("/invitations/{invitationID}/resend", a.resendInvitation)
	admin.Delete("/invitations/{invitationID}", a.revokeInvitation)
	admin.Post("/invitations/{invitationID}/account", a.retryInvitationAccount) // ADR-0046
}

func (a *api) invitationPublicRoutes(r chi.Router) {
	r.Post("/invitations/preview", a.previewInvitation)
	r.Post("/invitations/accept", a.acceptInvitation)
	// The caller's own pending invitations, found by their verified email, so a
	// person who signs in without the emailed link still sees them (home page).
	r.Get("/me/invitations", a.listMyInvitations)
	r.Post("/me/invitations/{invitationID}/accept", a.acceptMyInvitation)
}

// acceptURL builds the email link; it fails closed without a public URL so a
// link to the wrong host (e.g. localhost) is never mailed.
func (a *api) acceptURL() (func(string) string, bool) {
	if a.publicURL == "" {
		return nil, false
	}
	base := strings.TrimRight(a.publicURL, "/")
	return func(token string) string { return base + "/invite/" + url.PathEscape(token) }, true
}

func (a *api) listInvitations(w http.ResponseWriter, r *http.Request) {
	list, err := a.store.ListInvitations(r.Context(), workspaceFrom(r).ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invitations": nonNil(list), "account_provisioning": a.accountsEnabled(workspaceFrom(r))})
}

func (a *api) createInvitation(w http.ResponseWriter, r *http.Request) {
	link, ok := a.acceptURL()
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "public_url_missing", "invitations need NEBULA_PUBLIC_URL to be configured")
		return
	}
	var body struct {
		Email string `json:"email"`
		Role  string `json:"role"`
		// CreateAccount: also create a Keycloak account if the address has
		// none (ADR-0046). The invitation is committed first.
		CreateAccount bool `json:"create_account"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	ws := workspaceFrom(r)
	refund := func() {}
	if body.CreateAccount {
		if a.accountsDisabled(w, ws) {
			return
		}
		// Taken before the invitation so a 429 leaves no invitation behind
		// without its account; given back when the invitation is refused.
		var ok bool
		if refund, ok = a.takeAccount(w, r, ws.ID); !ok {
			return
		}
	}
	inv, err := a.store.CreateInvitation(r.Context(), store.InviteParams{
		WorkspaceID: ws.ID, ActorID: principal(r).UserID, ActorRole: ws.Role, Email: body.Email, Role: body.Role, AcceptURL: link,
	})
	if err != nil {
		refund()
		a.fail(w, r, err)
		return
	}
	out := struct {
		store.Invitation
		Account *accountView `json:"account,omitempty"`
	}{Invitation: inv}
	if body.CreateAccount {
		// The invitation stands even if Keycloak fails: the outcome says
		// what happened, and POST …/account retries.
		view, err := a.provisionAccount(r, ws.ID, inv.ID, inv.Email, "")
		if err != nil {
			a.fail(w, r, err)
			return
		}
		out.Account, out.AccountStatus = &view, &view.Status
		if view.Code != "" {
			out.AccountError = &view.Code
		}
	}
	writeJSON(w, http.StatusCreated, out)
}

func (a *api) resendInvitation(w http.ResponseWriter, r *http.Request) {
	link, ok := a.acceptURL()
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "public_url_missing", "invitations need NEBULA_PUBLIC_URL to be configured")
		return
	}
	id, ok := a.uuidParam(w, r, "invitationID")
	if !ok {
		return
	}
	if err := a.store.ResendInvitation(r.Context(), workspaceFrom(r).ID, principal(r).UserID, id, link); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) revokeInvitation(w http.ResponseWriter, r *http.Request) {
	id, ok := a.uuidParam(w, r, "invitationID")
	if !ok {
		return
	}
	if err := a.store.RevokeInvitation(r.Context(), workspaceFrom(r).ID, principal(r).UserID, id); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) previewInvitation(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	p, err := a.store.PreviewInvitation(r.Context(), body.Token, principal(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *api) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	slug, err := a.store.AcceptInvitation(r.Context(), body.Token, principal(r))
	if errors.Is(err, store.ErrInvitationEmailMismatch) {
		msg := "sign in with the invited email address"
		if !principal(r).EmailVerified {
			msg = "your identity provider has not verified your email address"
		}
		writeError(w, http.StatusForbidden, "invitation_email_mismatch", msg)
		return
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspace": slug})
}

func (a *api) listMyInvitations(w http.ResponseWriter, r *http.Request) {
	list, err := a.store.MyInvitations(r.Context(), principal(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invitations": nonNil(list)})
}

func (a *api) acceptMyInvitation(w http.ResponseWriter, r *http.Request) {
	id, ok := a.uuidParam(w, r, "invitationID")
	if !ok {
		return
	}
	slug, err := a.store.AcceptMyInvitation(r.Context(), id, principal(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspace": slug})
}
