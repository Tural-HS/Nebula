package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/Tural-HS/Nebula/internal/store"
	"github.com/Tural-HS/Nebula/internal/webpush"
)

// pushRoutes: push notifications on the signed-in user's devices (ADR-0151).
func (a *api) pushRoutes(r chi.Router) {
	r.Get("/me/push", a.getPush)
	r.Put("/me/push/subscription", a.putPushSubscription)
	// POST, not DELETE: the endpoint is a capability URL and belongs in the
	// body, not in an access log.
	r.Post("/me/push/unsubscribe", a.postPushUnsubscribe)
}

// getPush returns the key a browser needs to subscribe. Without a public URL
// (the contact push services ask for) push is off.
func (a *api) getPush(w http.ResponseWriter, r *http.Request) {
	if a.publicURL == "" {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false, "public_key": ""})
		return
	}
	public, _, err := a.store.PushKey(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "public_key": webpush.EncodeKey(public)})
}

func (a *api) putPushSubscription(w http.ResponseWriter, r *http.Request) {
	var body store.PushSubscriptionInput
	if !a.decode(w, r, &body) {
		return
	}
	if a.publicURL == "" {
		writeError(w, http.StatusConflict, "push_disabled", "push notifications are not configured")
		return
	}
	if err := a.store.SavePushSubscription(r.Context(), principal(r).UserID, body, a.webhookOpts.AllowPrivate); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) postPushUnsubscribe(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Endpoint string `json:"endpoint"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	if err := a.store.DeletePushSubscription(r.Context(), principal(r).UserID, body.Endpoint); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
