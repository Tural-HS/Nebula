package server

import "net/http"

// getNotifyEmail: the workspace's single notification address (ADR-0078).
func (a *api) getNotifyEmail(w http.ResponseWriter, r *http.Request) {
	addr, err := a.store.NotifyEmail(r.Context(), workspaceFrom(r).ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notify_email": addr})
}

// putNotifyEmail sets ({"notify_email": "a@b.c"}) or clears (null) it.
func (a *api) putNotifyEmail(w http.ResponseWriter, r *http.Request) {
	var body struct {
		NotifyEmail *string `json:"notify_email"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	addr, err := a.store.SetNotifyEmail(r.Context(), workspaceFrom(r).ID, principal(r).UserID, body.NotifyEmail)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notify_email": addr})
}
