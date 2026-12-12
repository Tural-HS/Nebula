package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Document registers (ADR-0107): a template can record every document it
// issues as an entry of a register (an item in another project, e.g. the
// outgoing letters register), in the issuing transaction. The document
// number shares the register's auto-numbered field: ETL-132 is entry 132.

const (
	maxRegisterValues = 20
	maxRegisterFields = 30
)

// DocumentRegister is where a template's documents are recorded.
type DocumentRegister struct {
	// Project and TypeKey: the register entries' project and item type.
	Project string `json:"project"`
	TypeKey string `json:"type_key"`
	// NumberField: an auto-numbered field of the register type. Its counter
	// numbers both the entry and the document.
	NumberField string `json:"number_field"`
	// DocNumberField: optional text field of the register type that gets
	// the document number ("ETL-132").
	DocNumberField string `json:"doc_number_field,omitempty"`
	// DateField: optional date field of the register type that gets the day
	// of issue (workspace time zone).
	DateField string `json:"date_field,omitempty"`
	// Values: fixed values of the entry, e.g. the kind "Etibarnamə".
	Values map[string]json.RawMessage `json:"values,omitempty"`
	// Fields: register field ← document item field, copied at issue.
	Fields map[string]string `json:"fields,omitempty"`
}

// validateRegister checks a template's register against the document item
// type's fields (docFields) and returns it normalized.
func validateRegister(ctx context.Context, q querier, wsID, docProjectID uuid.UUID, r *DocumentRegister, docFields map[string]string) (*DocumentRegister, error) {
	if r == nil {
		return nil, nil
	}
	out := DocumentRegister{
		Project: strings.TrimSpace(r.Project), TypeKey: strings.TrimSpace(r.TypeKey),
		NumberField: strings.TrimSpace(r.NumberField), DocNumberField: strings.TrimSpace(r.DocNumberField),
		DateField: strings.TrimSpace(r.DateField),
	}
	projectID, err := projectIDByKey(ctx, q, wsID, out.Project, "register.project")
	if err != nil {
		return nil, err
	}
	if projectID == docProjectID {
		return nil, invalid("register.project", "must differ from the documents' project")
	}
	if out.TypeKey == "" {
		return nil, invalid("register.type_key", "is required")
	}
	var typeID uuid.UUID
	err = q.QueryRow(ctx, `SELECT id FROM item_types WHERE workspace_id = $1 AND key = $2 AND archived_at IS NULL`,
		wsID, out.TypeKey).Scan(&typeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, invalid("register.type_key", "no active item type %q", out.TypeKey)
	}
	if err != nil {
		return nil, err
	}
	type binding struct {
		typ      string
		auto     bool
		required bool
	}
	rows, err := q.Query(ctx, `SELECT f.key, f.field_type, f.next_number IS NOT NULL, b.is_required
		FROM item_type_fields b JOIN field_definitions f ON f.id = b.field_id
		WHERE b.item_type_id = $1 AND f.archived_at IS NULL`, typeID)
	if err != nil {
		return nil, err
	}
	bound := map[string]binding{}
	var k string
	var b binding
	if _, err := pgx.ForEachRow(rows, []any{&k, &b.typ, &b.auto, &b.required}, func() error { bound[k] = b; return nil }); err != nil {
		return nil, err
	}

	if f, ok := bound[out.NumberField]; !ok || !f.auto {
		return nil, invalid("register.number_field", "must be an auto-numbered field of item type %q", out.TypeKey)
	}
	set := map[string]string{out.NumberField: "register.number_field"} // field → the setting that fills it
	claim := func(key, path string) error {
		if prev, taken := set[key]; taken {
			return invalid(path, "field %q is already filled by %s", key, prev)
		}
		set[key] = path
		return nil
	}
	settable := func(key, path string) (binding, error) {
		f, ok := bound[key]
		switch {
		case !ok:
			return f, invalid(path, "item type %q does not use field %q", out.TypeKey, key)
		case f.typ == FieldFormula:
			return f, invalid(path, "%q is a formula field: it computes itself", key)
		case f.auto:
			return f, invalid(path, "%q is numbered automatically", key)
		}
		return f, claim(key, path)
	}
	if out.DocNumberField != "" {
		f, err := settable(out.DocNumberField, "register.doc_number_field")
		if err != nil {
			return nil, err
		}
		if f.typ != FieldText {
			return nil, invalid("register.doc_number_field", "must be a text field")
		}
	}
	if out.DateField != "" {
		f, err := settable(out.DateField, "register.date_field")
		if err != nil {
			return nil, err
		}
		if f.typ != FieldDate {
			return nil, invalid("register.date_field", "must be a date field")
		}
	}
	if len(r.Values) > maxRegisterValues {
		return nil, invalid("register.values", "at most %d values", maxRegisterValues)
	}
	if len(r.Fields) > maxRegisterFields {
		return nil, invalid("register.fields", "at most %d fields", maxRegisterFields)
	}
	if len(r.Values) > 0 {
		for key := range r.Values {
			if _, err := settable(key, "register.values."+key); err != nil {
				return nil, err
			}
		}
		// The values as an item would take them: valid choices, members, ...
		schema, err := loadFieldSchema(ctx, q, wsID, typeID, fieldKeys(r.Values))
		if err != nil {
			return nil, err
		}
		vals, _, err := applyFields(ctx, q, wsID, schema, out.TypeKey, map[string]any{}, r.Values, false)
		if err != nil {
			var ve *ValidationError
			if errors.As(err, &ve) {
				return nil, invalid("register."+strings.TrimPrefix(ve.Field, "fields."), "%s", ve.Message)
			}
			return nil, err
		}
		if len(vals) != len(r.Values) {
			return nil, invalid("register.values", "values cannot be empty")
		}
		out.Values = make(map[string]json.RawMessage, len(vals))
		for key, v := range vals {
			raw, err := json.Marshal(v)
			if err != nil {
				return nil, err
			}
			out.Values[key] = raw
		}
	}
	if len(r.Fields) > 0 {
		out.Fields = make(map[string]string, len(r.Fields))
		for to, from := range r.Fields {
			to, from = strings.TrimSpace(to), strings.TrimSpace(from)
			path := "register.fields." + to
			f, err := settable(to, path)
			if err != nil {
				return nil, err
			}
			srcType, ok := docFields[from]
			if !ok {
				return nil, invalid(path, "the document item type does not use field %q", from)
			}
			if srcType != f.typ {
				return nil, invalid(path, "%q is a %s field, %q a %s field", from, srcType, to, f.typ)
			}
			out.Fields[to] = from
		}
	}
	// Every entry must be creatable: required fields need a source.
	var missing []string
	for key, f := range bound {
		if f.required && !f.auto {
			if _, ok := set[key]; !ok {
				missing = append(missing, key)
			}
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return nil, invalid("register", "required field(s) of item type %q are not filled: %s", out.TypeKey, strings.Join(missing, ", "))
	}
	return &out, nil
}

// registerEntryParams is one register entry to create for a document.
type registerEntryParams struct {
	t   DocumentTemplate
	doc Item
	// docNo: the document's number when it already has one (a backfill);
	// nil = number the document from the register counter.
	docNo    *string
	existing bool
	issuedBy uuid.UUID
}

// createRegisterEntry creates the register entry of a document and links it
// to the document. It returns the document number: the given one, or the
// template's prefix with the entry's number. The entry is created by the
// system: whoever issues the document need not be in the register project.
// maxSkippedNumbers bounds the search for a free document number.
const maxSkippedNumbers = 1000

func createRegisterEntry(ctx context.Context, tx pgx.Tx, wsID uuid.UUID, p registerEntryParams) (Item, *string, error) {
	r := p.t.Register
	projectID, err := projectIDByKey(ctx, tx, wsID, r.Project, "register.project")
	if err != nil {
		return Item{}, nil, err
	}
	var fieldID uuid.UUID
	err = tx.QueryRow(ctx, `SELECT id FROM field_definitions WHERE workspace_id = $1 AND key = $2
		AND next_number IS NOT NULL AND archived_at IS NULL`, wsID, r.NumberField).Scan(&fieldID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, nil, invalid("register.number_field", "field %q is no longer numbered automatically", r.NumberField)
	}
	if err != nil {
		return Item{}, nil, err
	}
	n, err := takeFieldNumber(ctx, tx, fieldID)
	if err != nil {
		return Item{}, nil, err
	}
	docNo := p.docNo
	var skipped []int64
	if !p.existing {
		// After a restart (ADR-0108) a number may already belong to a
		// cancelled document of this template: the document number is
		// unique per template, so the register number goes on until it
		// is free. The skipped numbers are kept in the entry's event.
		for {
			s := p.t.NumberPrefix + strconv.FormatInt(n, 10)
			var taken bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM document_issues
				WHERE template_id = $1 AND doc_number = $2)`, p.t.ID, s).Scan(&taken); err != nil {
				return Item{}, nil, err
			}
			if !taken {
				docNo = &s
				break
			}
			if len(skipped) >= maxSkippedNumbers {
				return Item{}, nil, invalid("register.number_field",
					"more than %d document numbers in a row are already taken; set the counter past them", maxSkippedNumbers)
			}
			skipped = append(skipped, n)
			if n, err = takeFieldNumber(ctx, tx, fieldID); err != nil {
				return Item{}, nil, err
			}
		}
	}

	values := make(map[string]json.RawMessage, len(r.Values)+len(r.Fields)+2)
	for k, v := range r.Values {
		values[k] = v
	}
	for to, from := range r.Fields {
		v, ok := p.doc.Fields[from]
		if !ok || v == nil {
			continue
		}
		b, err := json.Marshal(v)
		if err != nil {
			return Item{}, nil, err
		}
		values[to] = b
	}
	if r.DateField != "" {
		loc, err := workspaceLocation(ctx, tx, wsID)
		if err != nil {
			return Item{}, nil, err
		}
		values[r.DateField] = jsonString(p.doc.CreatedAt.In(loc).Format(time.DateOnly))
	}
	if r.DocNumberField != "" && docNo != nil {
		values[r.DocNumberField] = jsonString(*docNo)
	}
	extra := map[string]any{"document_item_id": p.doc.ID, "document_template_id": p.t.ID, "document_number": docNo}
	if p.issuedBy != uuid.Nil {
		extra["issued_by"] = p.issuedBy
	}
	if len(skipped) > 0 {
		extra["skipped_numbers"] = skipped
	}
	entry, err := createItemTx(ctx, tx, CreateItemParams{
		WorkspaceID: wsID, ProjectID: projectID, Title: p.doc.Title, TypeKey: r.TypeKey, Fields: values,
		presetNumbers: map[string]int64{r.NumberField: n},
	}, extra)
	if err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			// Name the register: the caller is issuing a document.
			return Item{}, nil, invalid("register", "the register entry cannot be created: %s %s", ve.Field, ve.Message)
		}
		return Item{}, nil, err
	}
	var links int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM item_links WHERE source_id = $1 OR target_id = $1`, p.doc.ID).Scan(&links); err != nil {
		return Item{}, nil, err
	}
	if links >= MaxLinksPerItem {
		return Item{}, nil, invalid("register", "the document already has %d links", MaxLinksPerItem)
	}
	linkID := newID()
	if _, err := tx.Exec(ctx, `INSERT INTO item_links (id, workspace_id, source_id, target_id, type) VALUES ($1, $2, $3, $4, $5)`,
		linkID, wsID, entry.ID, p.doc.ID, LinkRelates); err != nil {
		return Item{}, nil, err
	}
	if err := linkEvents(ctx, tx, wsID, uuid.Nil, "link.added", linkID, LinkRelates, entry.ID, p.doc.ID); err != nil {
		return Item{}, nil, err
	}
	return entry, docNo, nil
}

// RegisterIssuedDocument records a document issued before its template had
// a register (a one-off backfill, ADR-0107). The document keeps its number;
// the entry gets the next register number and the day the document was
// issued. created is false when the document already has its entry.
func (s *Store) RegisterIssuedDocument(ctx context.Context, wsID, docItemID uuid.UUID) (entry Item, created bool, err error) {
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		var templateID uuid.UUID
		var docNo *string
		var createdBy *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT template_id, doc_number, created_by FROM document_issues
			WHERE workspace_id = $1 AND item_id = $2 FOR UPDATE`, wsID, docItemID).Scan(&templateID, &docNo, &createdBy)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		t, err := scanTemplate(tx.QueryRow(ctx, templateSelect+` WHERE t.workspace_id = $1 AND t.id = $2`, wsID, templateID))
		if err != nil {
			return err
		}
		if t.Register == nil {
			return invalid("register", "template %q has no register", t.Name)
		}
		doc, err := scanItem(tx.QueryRow(ctx, itemSelect+` WHERE i.id = $1 AND i.deleted_at IS NULL`, docItemID))
		if err != nil {
			return err
		}
		// One entry per document: a re-run finds it.
		var existing *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT o.id FROM item_links l
			JOIN items o ON o.id = l.source_id
			JOIN projects p ON p.id = o.project_id
			JOIN item_types ty ON ty.id = o.item_type_id
			WHERE l.target_id = $1 AND l.type = $2 AND o.deleted_at IS NULL AND p.key = $3 AND ty.key = $4
			LIMIT 1`, docItemID, LinkRelates, t.Register.Project, t.Register.TypeKey).Scan(&existing); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if existing != nil {
			entry, err = scanItem(tx.QueryRow(ctx, itemSelect+` WHERE i.id = $1`, *existing))
			return err
		}
		var by uuid.UUID
		if createdBy != nil {
			by = *createdBy
		}
		entry, _, err = createRegisterEntry(ctx, tx, wsID, registerEntryParams{t: t, doc: doc, docNo: docNo, existing: true, issuedBy: by})
		if err != nil {
			return err
		}
		created = true
		return nil
	})
	if err != nil {
		return Item{}, false, fmt.Errorf("register document %s: %w", docItemID, err)
	}
	return entry, created, nil
}
