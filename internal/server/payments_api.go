package server

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/Tural-HS/Nebula/internal/store"
)

// paymentRoutes undo a "paid" tick (ADR-0135). The person who ticked undoes
// their payment from the toast for a short while (store.PaymentUndoWindow);
// an admin reverts an item's last payment from the card, on the day it was
// made.
func (a *api) paymentRoutes(r chi.Router) {
	r.With(requireRole(store.RoleMember)).Post("/items/{number}/payments/{event}/undo", a.undoPayment)
	r.With(requireRole(store.RoleMember)).Put("/items/{number}/arrears/{day}", a.setArrear)
	admin := r.With(requireRole(store.RoleAdmin))
	admin.Get("/items/{number}/payments/last", a.lastPayment)
	admin.Post("/items/{number}/payments/last/revert", a.revertLastPayment)
}

func (a *api) undoPayment(w http.ResponseWriter, r *http.Request) {
	n, ok := itemNumber(r)
	event, err := strconv.ParseInt(chi.URLParam(r, "event"), 10, 64)
	if !ok || err != nil || event <= 0 {
		a.fail(w, r, store.ErrNotFound)
		return
	}
	a.revertPayment(w, r, n, event)
}

func (a *api) revertLastPayment(w http.ResponseWriter, r *http.Request) {
	n, ok := itemNumber(r)
	if !ok {
		a.fail(w, r, store.ErrNotFound)
		return
	}
	a.revertPayment(w, r, n, 0)
}

func (a *api) revertPayment(w http.ResponseWriter, r *http.Request, n, event int64) {
	ws, pr := workspaceFrom(r), projectFrom(r)
	out, err := a.store.RevertPayment(r.Context(), store.RevertPaymentParams{
		WorkspaceID: ws.ID, ProjectID: pr.ID, Number: n, EventID: event,
		ActorID: principal(r).UserID, Admin: store.RoleAtLeast(ws.Role, store.RoleAdmin),
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.logger.InfoContext(r.Context(), "payment reverted", "project", pr.Key, "number", n,
		"payment_event_id", out.PaymentEventID, "already", out.AlreadyReverted, "actor_id", principal(r).UserID)
	writeJSON(w, http.StatusOK, out)
}

// setArrear corrects what is left of one closed month (ADR-0159).
func (a *api) setArrear(w http.ResponseWriter, r *http.Request) {
	n, ok := itemNumber(r)
	if !ok {
		a.fail(w, r, store.ErrNotFound)
		return
	}
	var in struct {
		Amount *float64 `json:"amount"`
	}
	if !a.decode(w, r, &in) {
		return
	}
	if in.Amount == nil {
		a.fail(w, r, &store.ValidationError{Field: "amount", Message: "is required"})
		return
	}
	item, err := a.store.SetArrear(r.Context(), workspaceFrom(r).ID, projectFrom(r).ID, principal(r).UserID, n, chi.URLParam(r, "day"), *in.Amount)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (a *api) lastPayment(w http.ResponseWriter, r *http.Request) {
	n, ok := itemNumber(r)
	if !ok {
		a.fail(w, r, store.ErrNotFound)
		return
	}
	lp, err := a.store.LastPayment(r.Context(), workspaceFrom(r).ID, projectFrom(r).ID, n)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, lp)
}
