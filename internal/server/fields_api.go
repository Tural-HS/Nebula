package server

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/Tural-HS/Nebula/internal/opt"
	"github.com/Tural-HS/Nebula/internal/store"
)

// fieldRoutes registers custom field definitions under /workspaces/{workspace}.
// Reads are open to every member; changes need admin (ADR-0002, ADR-0003).
func (a *api) fieldRoutes(r chi.Router) {
	r.Get("/fields", a.listFields)
	r.With(requireRole(store.RoleAdmin)).Post("/fields", a.createField)
	// Registered before /fields/{field}: a field key cannot contain "-".
	r.With(requireRole(store.RoleAdmin)).Post("/fields/formula-preview", a.previewFormula)
	r.Get("/fields/{field}", a.getField)
	r.With(requireRole(store.RoleAdmin)).Patch("/fields/{field}", a.updateField)
	// Members add choices while editing an item when the field allows it (ADR-0090).
	r.With(requireRole(store.RoleMember)).Post("/fields/{field}/choices", a.addChoice)
}

// itemTypeFieldRoutes registers field bindings relative to an item type route
// (/workspaces/{workspace}/item-types/{type}); the router must define {type}.
func (a *api) itemTypeFieldRoutes(r chi.Router) {
	r.With(requireRole(store.RoleAdmin)).Put("/fields/{field}", a.bindField)
	r.With(requireRole(store.RoleAdmin)).Delete("/fields/{field}", a.unbindField)
}

type fieldOptionsBody struct {
	Choices *[]store.ChoiceInput `json:"choices"`
	Formula *store.FormulaInput  `json:"formula"`
	Money   *store.MoneyInput    `json:"money"`
	Unit    *string              `json:"unit"`
	// MemberChoices: select and multi_select only (ADR-0090).
	MemberChoices *bool `json:"member_choices"`
	// CardBadge: boolean only (ADR-0105).
	CardBadge *bool `json:"card_badge"`
	// DefaultToday: date only (ADR-0112).
	DefaultToday *bool `json:"default_today"`
	// NotifyAdmins: any type but formula (ADR-0149).
	NotifyAdmins *bool `json:"notify_admins"`
}

func (a *api) listFields(w http.ResponseWriter, r *http.Request) {
	list, err := a.store.ListFields(r.Context(), workspaceFrom(r).ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"fields": nonNil(list)})
}

func (a *api) createField(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key     string            `json:"key"`
		Name    string            `json:"name"`
		Type    string            `json:"type"`
		Options *fieldOptionsBody `json:"options"`
		// NextNumber: auto-number the field from this value (ADR-0107).
		NextNumber *int64 `json:"next_number"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	var choices []store.ChoiceInput
	var formula *store.FormulaInput
	var money *store.MoneyInput
	var unit *string
	var memberChoices, cardBadge, defaultToday, notifyAdmins *bool
	if body.Options != nil {
		money = body.Options.Money
		unit = body.Options.Unit
		if body.Options.Choices != nil {
			choices = *body.Options.Choices
		}
		formula = body.Options.Formula
		memberChoices = body.Options.MemberChoices
		cardBadge = body.Options.CardBadge
		defaultToday = body.Options.DefaultToday
		notifyAdmins = body.Options.NotifyAdmins
	}
	ws := workspaceFrom(r)
	f, err := a.store.CreateField(r.Context(), store.CreateFieldParams{
		WorkspaceID: ws.ID, ActorID: principal(r).UserID,
		Key: body.Key, Name: body.Name, Type: body.Type, Choices: choices, Formula: formula, Money: money, Unit: unit,
		MemberChoices: memberChoices, CardBadge: cardBadge, DefaultToday: defaultToday, NotifyAdmins: notifyAdmins, NextNumber: body.NextNumber,
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set("Location", fmt.Sprintf("/api/v1/workspaces/%s/fields/%s", ws.Slug, f.Key))
	writeJSON(w, http.StatusCreated, f)
}

func (a *api) getField(w http.ResponseWriter, r *http.Request) {
	f, err := a.store.GetField(r.Context(), workspaceFrom(r).ID, chi.URLParam(r, "field"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

// updateField: key and type are immutable, so the strict decoder rejects them.
// options.choices, when sent, is the complete list (choices can be archived, not removed).
func (a *api) updateField(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     opt.Field[string] `json:"name"`
		Options  *fieldOptionsBody `json:"options"`
		Archived opt.Field[bool]   `json:"archived"`
		// NextNumber: null stops auto-numbering (ADR-0107).
		NextNumber opt.Field[int64] `json:"next_number"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	p := store.UpdateFieldParams{
		WorkspaceID: workspaceFrom(r).ID, ActorID: principal(r).UserID, Key: chi.URLParam(r, "field"),
		Name: body.Name, Archived: body.Archived, NextNumber: body.NextNumber,
	}
	if body.Options != nil {
		p.Choices = body.Options.Choices
		p.Formula = body.Options.Formula
		p.Money = body.Options.Money
		p.Unit = body.Options.Unit
		p.MemberChoices = body.Options.MemberChoices
		p.CardBadge = body.Options.CardBadge
		p.DefaultToday = body.Options.DefaultToday
		p.NotifyAdmins = body.Options.NotifyAdmins
	}
	f, err := a.store.UpdateField(r.Context(), p)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

// addChoice appends one choice (ADR-0090). 201 with the new choice; 200 with
// the existing one when the label is already there. The field is returned too,
// so a client can refresh its copy without another request.
func (a *api) addChoice(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Label string `json:"label"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	ws := workspaceFrom(r)
	key := chi.URLParam(r, "field")
	c, created, err := a.store.AddChoice(r.Context(), ws.ID, principal(r).UserID,
		store.RoleAtLeast(ws.Role, store.RoleAdmin), key, body.Label)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	f, err := a.store.GetField(r.Context(), ws.ID, key)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"choice": c, "field": f})
}

func (a *api) bindField(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Required bool `json:"required"`
		Position int  `json:"position"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	b, err := a.store.BindField(r.Context(), workspaceFrom(r).ID, principal(r).UserID,
		chi.URLParam(r, "type"), chi.URLParam(r, "field"), body.Required, body.Position)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (a *api) unbindField(w http.ResponseWriter, r *http.Request) {
	if err := a.store.UnbindField(r.Context(), workspaceFrom(r).ID, principal(r).UserID,
		chi.URLParam(r, "type"), chi.URLParam(r, "field")); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// previewFormula compiles a draft formula and computes it for a sample item
// and/or sample values, without saving anything (ADR-0030). Compile errors
// are a normal 200 response with valid=false and the error position, so the
// field editor can validate while the admin types.
func (a *api) previewFormula(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key        string                     `json:"key"`
		Expression string                     `json:"expression"`
		Scale      *int                       `json:"scale"`
		Link       *store.FormulaLinkInput    `json:"link"`  // ADR-0089
		Bands      []float64                  `json:"bands"` // ADR-0089
		Item       string                     `json:"item"`
		Values     map[string]json.RawMessage `json:"values"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	res, err := a.store.PreviewFormula(r.Context(), store.FormulaPreviewParams{
		WorkspaceID: workspaceFrom(r).ID, Viewer: viewer(r), Key: body.Key,
		Formula: store.FormulaInput{Expression: body.Expression, Scale: body.Scale, Link: body.Link, Bands: body.Bands},
		Item:    body.Item, Values: body.Values,
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
