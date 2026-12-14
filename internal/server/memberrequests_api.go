package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/ratelimit"
	"github.com/Tural-HS/Nebula/internal/store"
)

// Member requests (ADR-0119): sending is per workspace (the recipient is a
// member of it); reading and answering are the caller's own, across their
// workspaces, like "My requests" of forms.
const (
	requestSendRPS   = 0.2 // one request every 5 s on average
	requestSendBurst = 10
)

// memberRequestWorkspaceRoutes are under /workspaces/{workspace}.
func (a *api) memberRequestWorkspaceRoutes(r chi.Router) {
	lim := ratelimit.New(requestSendRPS, requestSendBurst)
	r.With(requireRole(store.RoleMember), ratelimit.Middleware(lim, func(r *http.Request) string {
		return principal(r).UserID.String()
	}, writeError)).Post("/member-requests", a.createMemberRequest)
}

// memberRequestRoutes are the caller's own requests.
func (a *api) memberRequestRoutes(r chi.Router) {
	r.Get("/me/member-requests", a.listMemberRequests)
	r.Get("/me/member-requests/counts", a.countMemberRequests)
	r.Get("/me/member-requests/{requestID}", a.getMemberRequest)
	r.Post("/me/member-requests/{requestID}/seen", a.markMemberRequestSeen)
	r.Post("/me/member-requests/{requestID}/answer", a.answerMemberRequest)
	r.Delete("/me/member-requests/{requestID}", a.deleteMemberRequest)
}

func (a *api) createMemberRequest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RecipientID uuid.UUID `json:"recipient_id"`
		Body        string    `json:"body"`
		ItemKey     string    `json:"item_key"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	out, err := a.store.CreateMemberRequest(r.Context(), workspaceFrom(r).ID, viewer(r), store.NewMemberRequest{
		RecipientID: body.RecipientID, Body: body.Body, ItemKey: body.ItemKey,
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/me/member-requests/"+out.ID.String())
	writeJSON(w, http.StatusCreated, out)
}

func (a *api) listMemberRequests(w http.ResponseWriter, r *http.Request) {
	q, ok := strictQuery(w, r)
	if !ok {
		return
	}
	limit, ok := pageLimit(w, q, 100)
	if !ok {
		return
	}
	f := store.MemberRequestFilter{Limit: limit}
	switch q.Get("box") {
	case "", "inbox":
		f.Box = "inbox"
	case "sent":
		f.Box = "sent"
	default:
		writeError(w, http.StatusBadRequest, "bad_request", "box must be inbox or sent")
		return
	}
	switch q.Get("open") {
	case "", "false":
	case "true":
		f.OpenOnly = true
	default:
		writeError(w, http.StatusBadRequest, "bad_request", "open must be true or false")
		return
	}
	if c := q.Get("cursor"); c != "" {
		id, err := uuid.Parse(c)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid cursor")
			return
		}
		f.Before = id
	}
	list, next, err := a.store.ListMemberRequests(r.Context(), principal(r).UserID, f)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	resp := map[string]any{"requests": list, "next_cursor": nil}
	if next != uuid.Nil {
		resp["next_cursor"] = next.String()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *api) countMemberRequests(w http.ResponseWriter, r *http.Request) {
	c, err := a.store.CountMemberRequests(r.Context(), principal(r).UserID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, c)
}

func (a *api) getMemberRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := a.uuidParam(w, r, "requestID")
	if !ok {
		return
	}
	out, err := a.store.GetMemberRequest(r.Context(), principal(r).UserID, id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) markMemberRequestSeen(w http.ResponseWriter, r *http.Request) {
	id, ok := a.uuidParam(w, r, "requestID")
	if !ok {
		return
	}
	if err := a.store.MarkMemberRequestSeen(r.Context(), principal(r).UserID, id); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) answerMemberRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := a.uuidParam(w, r, "requestID")
	if !ok {
		return
	}
	var body struct {
		Reply *string `json:"reply"`
		Done  bool    `json:"done"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	out, err := a.store.AnswerMemberRequest(r.Context(), principal(r).UserID, id, store.RequestAnswer{Reply: body.Reply, Done: body.Done})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) deleteMemberRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := a.uuidParam(w, r, "requestID")
	if !ok {
		return
	}
	if err := a.store.DeleteMemberRequest(r.Context(), principal(r).UserID, id); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
