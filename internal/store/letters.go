package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Tural-HS/Nebula/internal/doctemplate"
)

// Letter blanks (ADR-0111): a template with a letter setting is the
// letterhead of a register's outgoing letters. A letter is an ordinary item
// of the template's project and item type: it takes the register number of
// the type's auto-numbered field when it is created (the counter and pool
// etibarnamə documents share, ADR-0107/0110), and its text is the item's
// Markdown description, poured into the {{body}} paragraph on export.

// LetterConfig is how a letterhead's letters are created.
type LetterConfig struct {
	// NumberField: the auto-numbered field of the letter type ({{doc_number}}).
	NumberField string `json:"number_field"`
	// DateField: optional date field set to the day the letter is created.
	DateField string `json:"date_field,omitempty"`
	// Values: fixed values of a new letter, e.g. the kind "Məktub".
	Values map[string]json.RawMessage `json:"values,omitempty"`
}

// LetterBlank is a project's live letterhead, for its "create" button.
type LetterBlank struct {
	TemplateID uuid.UUID `json:"template_id"`
	Name       string    `json:"name"`
	TypeKey    string    `json:"type_key"`
	// NumberField: the register number of its letters (reg_out_no).
	NumberField string `json:"number_field"`
}

func hasBody(ps []doctemplate.Placeholder) bool {
	return slices.ContainsFunc(ps, func(p doctemplate.Placeholder) bool { return p.Name == doctemplate.BodyPlaceholder })
}

// validateLetterTemplate checks a letterhead: a project and item type, the
// {{body}} placeholder, no signature images, none of a document template's
// settings, and a letter setting every new letter can be created with.
func validateLetterTemplate(ctx context.Context, q querier, wsID uuid.UUID, c templateConfig, in DocumentTemplateInput,
	placeholders []doctemplate.Placeholder, signatures int) (templateConfig, error) {
	var err error
	if in.OutputName, err = validateOutputName(ctx, q, wsID, in.OutputName); err != nil {
		return c, err
	}
	if c.projectID, err = projectIDByKey(ctx, q, wsID, strings.TrimSpace(in.Project), "project"); err != nil {
		return c, err
	}
	in.Project = strings.TrimSpace(in.Project)
	in.TypeKey = strings.TrimSpace(in.TypeKey)
	if in.TypeKey == "" {
		return c, invalid("type_key", "is required")
	}
	if c.typeFields, _, err = typeFieldTypes(ctx, q, wsID, in.TypeKey, "type_key"); err != nil {
		return c, err
	}
	for field, set := range map[string]bool{
		"source_project":     strings.TrimSpace(in.SourceProject) != "",
		"copy_fields":        len(in.CopyFields) > 0,
		"holder_type_key":    strings.TrimSpace(in.HolderTypeKey) != "" || len(in.HolderFields) > 0,
		"valid_months":       in.ValidMonths != nil || strings.TrimSpace(in.StartField) != "" || strings.TrimSpace(in.EndField) != "" || strings.TrimSpace(in.MonthsField) != "",
		"signed_status_ids":  len(in.SignedStatusIDs) > 0,
		"uploaded_status_id": in.UploadedStatusID != nil,
		"auto_approve":       in.AutoApprove,
		"number_prefix":      strings.TrimSpace(in.NumberPrefix) != "",
		"register":           in.Register != nil,
	} {
		if set {
			return c, invalid(field, "a letter blank does not use this setting: its letters are items of its own project")
		}
	}
	if !hasBody(placeholders) {
		return c, invalid("file", "a letter blank needs a {{body}} paragraph where the letter's text goes")
	}
	if signatures > 0 && !in.DirectSign {
		// Letters are signed by hand (ADR-0111) unless an admin turns on
		// direct signing for the letterhead (ADR-0113).
		return c, invalid("file", "a letter blank holds signature images (%s) only with direct signing turned on", doctemplate.SignatureMarker)
	}
	rest := slices.DeleteFunc(slices.Clone(placeholders), func(p doctemplate.Placeholder) bool { return p.Name == doctemplate.BodyPlaceholder })
	if err := checkPlaceholders(ctx, q, wsID, rest); err != nil {
		return c, err
	}
	// The setting must create a valid item: the register check of ADR-0107
	// (auto-numbered field, date field, fixed values, required fields), with
	// the letter's project as the register.
	reg, err := validateRegister(ctx, q, wsID, uuid.Nil, &DocumentRegister{
		Project: in.Project, TypeKey: in.TypeKey, NumberField: in.Letter.NumberField,
		DateField: in.Letter.DateField, Values: in.Letter.Values,
	}, nil)
	if err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			field := "letter" + strings.TrimPrefix(ve.Field, "register")
			msg := strings.ReplaceAll(ve.Message, "register.", "letter.")
			return c, invalid(field, "%s", msg)
		}
		return c, err
	}
	in.Letter = &LetterConfig{NumberField: reg.NumberField, DateField: reg.DateField, Values: reg.Values}
	in.SourceProject, in.HolderTypeKey, in.StartField, in.EndField, in.NumberPrefix = "", "", "", "", ""
	in.CopyFields, in.HolderFields = []string{}, []string{}
	c.signedStatusesSorted = []uuid.UUID{}
	c.in = in
	return c, nil
}

// checkLetterFree refuses a second live letterhead for the same project and
// item type: the "create" button would not know which to use. Callers hold
// the template row or the workspace's template lock; the partial unique
// index is the last line.
func checkLetterFree(ctx context.Context, q querier, self, projectID uuid.UUID, typeKey string, letter bool) error {
	if !letter {
		return nil
	}
	var taken bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM document_templates
		WHERE project_id = $1 AND type_key = $2 AND letter IS NOT NULL AND archived_at IS NULL AND id <> $3)`,
		projectID, typeKey, self).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return &ConflictError{Code: "letter_blank_exists", Message: "the project already has a letter blank for item type " + strconv.Quote(typeKey) + "; archive it first"}
	}
	return nil
}

// LetterBlanks lists a project's live letterheads.
func (s *Store) LetterBlanks(ctx context.Context, wsID, projectID uuid.UUID) ([]LetterBlank, error) {
	rows, err := s.pool.Query(ctx, `SELECT t.id, t.name, t.type_key, t.letter ->> 'number_field' FROM document_templates t
		JOIN item_types ty ON ty.workspace_id = t.workspace_id AND ty.key = t.type_key AND ty.archived_at IS NULL
		WHERE t.workspace_id = $1 AND t.project_id = $2 AND t.letter IS NOT NULL AND t.archived_at IS NULL
		ORDER BY t.name`, wsID, projectID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (LetterBlank, error) {
		var b LetterBlank
		return b, r.Scan(&b.TemplateID, &b.Name, &b.TypeKey, &b.NumberField)
	})
	return nonNilSlice(out), err
}

// CreateLetterParams create a letter from a project's letterhead.
type CreateLetterParams struct {
	WorkspaceID uuid.UUID
	ProjectID   uuid.UUID
	ActorID     uuid.UUID
	// TemplateID picks the letterhead; uuid.Nil = the project's only one.
	TemplateID uuid.UUID
	Title      string
}

// CreateLetter creates an empty letter: an item of the letterhead's type
// with its fixed values and today's date. Its register number comes from
// the item's creation (the shared counter and pool).
func (s *Store) CreateLetter(ctx context.Context, p CreateLetterParams) (Item, error) {
	blanks, err := s.LetterBlanks(ctx, p.WorkspaceID, p.ProjectID)
	if err != nil {
		return Item{}, err
	}
	var t *LetterBlank
	for i := range blanks {
		if blanks[i].TemplateID == p.TemplateID || p.TemplateID == uuid.Nil && len(blanks) == 1 {
			t = &blanks[i]
		}
	}
	if t == nil {
		if len(blanks) > 1 && p.TemplateID == uuid.Nil {
			return Item{}, invalid("template_id", "the project has several letter blanks: choose one")
		}
		return Item{}, invalid("template_id", "the project has no such letter blank")
	}
	full, err := s.GetDocumentTemplate(ctx, p.WorkspaceID, t.TemplateID)
	if err != nil {
		return Item{}, err
	}
	cfg := full.Letter
	fields := make(map[string]json.RawMessage, len(cfg.Values)+1)
	for k, v := range cfg.Values {
		fields[k] = v
	}
	if cfg.DateField != "" {
		var tz string
		if err := s.pool.QueryRow(ctx, `SELECT timezone FROM workspaces WHERE id = $1`, p.WorkspaceID).Scan(&tz); err != nil {
			return Item{}, err
		}
		loc, err := time.LoadLocation(tz)
		if err != nil {
			loc = time.UTC
		}
		fields[cfg.DateField] = jsonString(time.Now().In(loc).Format(time.DateOnly))
	}
	return s.CreateItem(ctx, CreateItemParams{
		WorkspaceID: p.WorkspaceID, ProjectID: p.ProjectID, ActorID: p.ActorID,
		Title: p.Title, TypeKey: t.TypeKey, Fields: fields,
	})
}

// letterTemplateFor returns the live letterhead of an item's project and
// type, if there is one and the item is not a document's register entry.
func letterTemplateFor(ctx context.Context, q querier, wsID, itemID uuid.UUID) (*DocumentTemplate, error) {
	t, err := scanTemplate(q.QueryRow(ctx, templateSelect+`
		JOIN items i ON i.project_id = t.project_id JOIN item_types ty ON ty.id = i.item_type_id AND ty.key = t.type_key
		WHERE t.workspace_id = $1 AND i.id = $2 AND t.letter IS NOT NULL AND t.archived_at IS NULL
		  -- A document's register entry (ADR-0107) is that document's record, not a letter.
		  AND NOT EXISTS (SELECT 1 FROM item_links l JOIN document_issues d ON d.item_id = l.target_id
			WHERE l.source_id = i.id AND l.type = 'relates')`, wsID, itemID))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// letterName names an exported letter whose letterhead has no output name of
// its own: who it is about and its register number (ADR-0156).
const letterName = "{{title}} № {{doc_number}}"

// letterJob is the render job of a letter: its letterhead, its values with
// {{doc_number}} = the register number, and its text.
func letterJob(ctx context.Context, q querier, wsID uuid.UUID, t DocumentTemplate, item Item) (RenderJob, error) {
	ps := t.Placeholders
	if t.OutputName == "" {
		t.OutputName = letterName
	}
	if extra, err := doctemplate.ParseText(t.OutputName); err == nil {
		ps = append(slices.Clone(ps), extra...)
	}
	values, err := documentValues(ctx, q, wsID, item, ps)
	if err != nil {
		return RenderJob{}, err
	}
	if v, ok := item.Fields[t.Letter.NumberField]; ok && v != nil {
		if f, ok := v.(float64); ok {
			values[docNumber] = strconv.FormatFloat(f, 'f', -1, 64)
		} else if b, err := json.Marshal(v); err == nil {
			values[docNumber] = strings.Trim(string(b), `"`)
		}
	}
	body := []doctemplate.Block{}
	if item.Description != nil {
		body = doctemplate.ParseMarkdown(*item.Description)
	}
	return RenderJob{ItemID: item.ID, Template: t, ItemKey: item.Key, Version: item.Version, Values: values,
		Letter: true, Body: body}, nil
}
