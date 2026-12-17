package server

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/Tural-HS/Nebula/internal/store"
)

// deletedRoutes serve a project's deleted archive (ADR-0132): admins list
// soft-deleted items and restore them one by one.
func (a *api) deletedRoutes(r chi.Router) {
	admin := r.With(requireRole(store.RoleAdmin))
	admin.Get("/items/deleted", a.listDeleted)
	admin.Post("/items/{number}/restore", a.restoreItem)
	// A cancelled item of a strict project (ADR-0140).
	admin.Post("/items/{number}/restore-cancelled", a.restoreCancelled)
}

func (a *api) restoreCancelled(w http.ResponseWriter, r *http.Request) {
	n, ok := itemNumber(r)
	if !ok {
		a.fail(w, r, store.ErrNotFound)
		return
	}
	item, err := a.store.RestoreCancelled(r.Context(), workspaceFrom(r).ID, projectFrom(r).ID, n, principal(r).UserID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.logger.InfoContext(r.Context(), "cancelled item restored", "project", projectFrom(r).Key, "number", n, "actor_id", principal(r).UserID)
	writeJSON(w, http.StatusOK, item)
}

func (a *api) listDeleted(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var after int64
	if v := q.Get("after"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			writeError(w, http.StatusBadRequest, "invalid_cursor", "after must be an item number")
			return
		}
		after = n
	}
	limit := 0
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 || n > store.MaxDeletedPage {
			writeError(w, http.StatusBadRequest, "invalid_limit", "limit must be between 1 and "+strconv.Itoa(store.MaxDeletedPage))
			return
		}
		limit = n
	}
	page, err := a.store.DeletedItems(r.Context(), workspaceFrom(r).ID, projectFrom(r).ID, after, limit)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (a *api) restoreItem(w http.ResponseWriter, r *http.Request) {
	n, ok := itemNumber(r)
	if !ok {
		a.fail(w, r, store.ErrNotFound)
		return
	}
	item, err := a.store.RestoreItem(r.Context(), workspaceFrom(r).ID, projectFrom(r).ID, n, principal(r).UserID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.logger.InfoContext(r.Context(), "item restored", "project", projectFrom(r).Key, "number", n, "actor_id", principal(r).UserID)
	writeJSON(w, http.StatusOK, item)
}
