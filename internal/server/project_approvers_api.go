package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/store"
)

// projectApproverRoutes: a project's own approvers per guarded status
// (ADR-0091). Members who see the project may read them (guests may not:
// the list names approvers of every guarded status); admins change them.
func (a *api) projectApproverRoutes(r chi.Router) {
	r.With(requireRole(store.RoleMember)).Get("/approvers", a.listProjectApprovers)
	r.With(requireRole(store.RoleAdmin)).Put("/approvers/{statusID}", a.putProjectApprovers)
	r.With(requireRole(store.RoleAdmin)).Delete("/approvers/{statusID}", a.deleteProjectApprovers)
}

func (a *api) listProjectApprovers(w http.ResponseWriter, r *http.Request) {
	list, err := a.store.ListProjectApprovers(r.Context(), workspaceFrom(r).ID, projectFrom(r).ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"approvers": list})
}

func statusParam(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "statusID"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "status not found")
		return uuid.Nil, false
	}
	return id, true
}

func (a *api) putProjectApprovers(w http.ResponseWriter, r *http.Request) {
	id, ok := statusParam(w, r)
	if !ok {
		return
	}
	var body store.ApproverSet
	if !a.decode(w, r, &body) {
		return
	}
	rule, err := a.store.SetProjectApprovers(r.Context(), workspaceFrom(r).ID, projectFrom(r).ID, principal(r).UserID, id, body)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (a *api) deleteProjectApprovers(w http.ResponseWriter, r *http.Request) {
	id, ok := statusParam(w, r)
	if !ok {
		return
	}
	if err := a.store.ClearProjectApprovers(r.Context(), workspaceFrom(r).ID, projectFrom(r).ID, principal(r).UserID, id); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
