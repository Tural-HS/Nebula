package store

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Tural-HS/Nebula/internal/doctemplate"
)

// Document templates (ADR-0092): a Word template filled from an item. A
// template lives in the project its documents land in (an "issued
// documents" project such as ETB); issuing from a source item (a lease in
// REY) creates one item there with a snapshot of the source's fields, the
// chosen holder's fields (the customer or one of the lease's driver
// subtasks) and the validity dates. The document item is then rendered to a
// .docx attachment: a draft without the signature images, or, once the item
// is in an approval-guarded status, the signed version.

const (
	maxTemplatesPerWorkspace = 50
	// Placeholders a template may use besides field.<key>.
	docTitle = "title"
	docKey   = "key"
	docToday = "today"
	// docIssued is the day the document item was created, in the workspace's
	// time zone: unlike today it does not move when the document is rendered again.
	docIssued = "issued"
	// docNumber is the document's sequential number ("ETL-7", ADR-0101),
	// given once when it is issued.
	docNumber       = "doc_number"
	maxOutputName   = 200
	maxNumberPrefix = 20
)

// EventDocumentIssued and EventDocumentRendered are audit events on the
// document item.
const (
	EventDocumentIssued   = "document.issued"
	EventDocumentRendered = "document.rendered"
	// EventDocumentPreviewed: the signed document was shown as a PDF
	// preview (ADR-0095). It can be saved from the viewer, so every signed
	// copy shown is audited like a download; draft previews are not.
	EventDocumentPreviewed = "document.previewed"
)

// DocumentTemplate is a template and how it issues documents.
type DocumentTemplate struct {
	ID               uuid.UUID `json:"id"`
	Name             string    `json:"name"`
	ProjectKey       string    `json:"project"`
	SourceProjectKey *string   `json:"source_project"`
	TypeKey          string    `json:"type_key"`
	CopyFields       []string  `json:"copy_fields"`
	HolderTypeKey    string    `json:"holder_type_key"`
	HolderFields     []string  `json:"holder_fields"`
	StartField       string    `json:"start_field"`
	EndField         string    `json:"end_field"`
	ValidMonths      *int      `json:"valid_months"`
	// MonthsField: a number or select field of the source item that sets
	// each document's validity in months (ADR-0134); "" = ValidMonths for
	// everyone. ValidMonths stays the fallback when the item has no value.
	MonthsField      string      `json:"months_field"`
	SignedStatusIDs  []uuid.UUID `json:"signed_status_ids"`
	UploadedStatusID *uuid.UUID  `json:"uploaded_status_id"`
	// OutputName names rendered documents, with placeholders; "" keeps the
	// default "<template> <key> (<kind>)".
	OutputName string `json:"output_name"`
	// AutoApprove: documents are approved as they are issued, on behalf of
	// AutoApprovedBy, the admin who turned it on (ADR-0100).
	AutoApprove    bool       `json:"auto_approve"`
	AutoApprovedBy *uuid.UUID `json:"auto_approved_by"`
	// DirectSign: documents are signed without an approval (ADR-0103): issued
	// straight into a signed status that requires none, and rendered signed
	// there. DirectSignBy is the admin who turned it on.
	DirectSign   bool       `json:"direct_sign"`
	DirectSignBy *uuid.UUID `json:"direct_sign_by"`
	// NumberPrefix numbers issued documents ("ETL-" → ETL-1, ETL-2, ...);
	// "" = no numbers. NextNumber is the number the next document gets.
	NumberPrefix string `json:"number_prefix"`
	NextNumber   int64  `json:"next_number"`
	// Register: every document is also recorded there, numbered by the
	// register's counter instead of NextNumber (ADR-0107); nil = none.
	Register *DocumentRegister `json:"register"`
	// Letter: the template is the letterhead of a register's outgoing
	// letters (ADR-0111), not a document issued from a source; nil = not.
	Letter       *LetterConfig             `json:"letter"`
	FileName     string                    `json:"file_name"`
	SizeBytes    int64                     `json:"size_bytes"`
	SHA256       string                    `json:"sha256"`
	Placeholders []doctemplate.Placeholder `json:"placeholders"`
	Signatures   int                       `json:"signatures"`
	Archived     bool                      `json:"archived"`
	CreatedAt    time.Time                 `json:"created_at"`
	UpdatedAt    time.Time                 `json:"updated_at"`

	projectID   uuid.UUID
	sourceID    *uuid.UUID
	storageKey  string
	workspaceID uuid.UUID
}

// input is the template's settings as an input, for validating them again.
func (t DocumentTemplate) input() DocumentTemplateInput {
	in := DocumentTemplateInput{Name: t.Name, Project: t.ProjectKey, TypeKey: t.TypeKey, CopyFields: t.CopyFields,
		HolderTypeKey: t.HolderTypeKey, HolderFields: t.HolderFields, StartField: t.StartField, EndField: t.EndField,
		ValidMonths: t.ValidMonths, MonthsField: t.MonthsField, SignedStatusIDs: t.SignedStatusIDs, UploadedStatusID: t.UploadedStatusID, OutputName: t.OutputName,
		AutoApprove: t.AutoApprove, DirectSign: t.DirectSign, NumberPrefix: t.NumberPrefix, Register: t.Register, Letter: t.Letter}
	if t.SourceProjectKey != nil {
		in.SourceProject = *t.SourceProjectKey
	}
	return in
}

// StorageKey is the template's blob key (server use only, never in JSON).
func (t DocumentTemplate) StorageKey() string { return t.storageKey }

// DocumentTemplateInput configures a template. Projects are given by key.
type DocumentTemplateInput struct {
	Name          string   `json:"name"`
	Project       string   `json:"project"`
	SourceProject string   `json:"source_project"`
	TypeKey       string   `json:"type_key"`
	CopyFields    []string `json:"copy_fields"`
	HolderTypeKey string   `json:"holder_type_key"`
	HolderFields  []string `json:"holder_fields"`
	StartField    string   `json:"start_field"`
	EndField      string   `json:"end_field"`
	ValidMonths   *int     `json:"valid_months"`
	// MonthsField: the source's months field (ADR-0134); "" = none. Needs
	// valid_months (the fallback).
	MonthsField     string      `json:"months_field"`
	SignedStatusIDs []uuid.UUID `json:"signed_status_ids"`
	// UploadedStatusID: where the item goes when its signed PDF is uploaded.
	UploadedStatusID *uuid.UUID `json:"uploaded_status_id"`
	// OutputName: the file name of rendered documents, e.g.
	// "{{title | upper}} - EETL {{field.phone | phone_local}}" ("" = default).
	OutputName string `json:"output_name"`
	// AutoApprove: approve each document as it is issued (ADR-0100). The
	// server records the admin who turns it on; a client cannot name one.
	AutoApprove bool `json:"auto_approve"`
	// DirectSign: sign documents without an approval (ADR-0103). The server
	// records the admin who turns it on.
	DirectSign bool `json:"direct_sign"`
	// NumberPrefix: issued documents are numbered "<prefix><n>" with the
	// template's own counter ({{doc_number}}); "" = not numbered.
	NumberPrefix string `json:"number_prefix"`
	// Register: record every document in a register (ADR-0107); nil = none.
	// The update is a full replace: omitting it removes the register.
	Register *DocumentRegister `json:"register"`
	// Letter: the template is a letterhead (ADR-0111); nil = a document
	// template. A full replace, like Register.
	Letter *LetterConfig `json:"letter"`
}

// DocumentTemplateFile is a stored, parsed .docx.
type DocumentTemplateFile struct {
	Name         string
	StorageKey   string
	Size         int64
	SHA256       []byte
	Placeholders []doctemplate.Placeholder
	Signatures   int
}

const templateSelect = `SELECT t.id, t.name, p.key, sp.key, t.type_key, t.copy_fields, t.holder_type_key, t.holder_fields,
	t.start_field, t.end_field, t.valid_months, t.months_field, t.signed_status_ids, t.uploaded_status_id, t.output_name, t.auto_approve, t.auto_approved_by, t.direct_sign, t.direct_sign_by, t.number_prefix, t.next_number, t.file_name, t.size_bytes, t.sha256, t.placeholders,
	t.signatures, t.archived_at IS NOT NULL, t.created_at, t.updated_at, t.register, t.letter, t.project_id, t.source_project_id, t.storage_key, t.workspace_id
	FROM document_templates t
	JOIN projects p ON p.id = t.project_id
	LEFT JOIN projects sp ON sp.id = t.source_project_id`

func scanTemplate(row pgx.Row) (DocumentTemplate, error) {
	var t DocumentTemplate
	var sum []byte
	err := row.Scan(&t.ID, &t.Name, &t.ProjectKey, &t.SourceProjectKey, &t.TypeKey, &t.CopyFields, &t.HolderTypeKey,
		&t.HolderFields, &t.StartField, &t.EndField, &t.ValidMonths, &t.MonthsField, &t.SignedStatusIDs, &t.UploadedStatusID, &t.OutputName, &t.AutoApprove, &t.AutoApprovedBy, &t.DirectSign, &t.DirectSignBy, &t.NumberPrefix, &t.NextNumber, &t.FileName, &t.SizeBytes, &sum,
		&t.Placeholders, &t.Signatures, &t.Archived, &t.CreatedAt, &t.UpdatedAt, &t.Register, &t.Letter, &t.projectID, &t.sourceID, &t.storageKey, &t.workspaceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	t.SHA256 = hex.EncodeToString(sum)
	return t, err
}

// ListDocumentTemplates returns the workspace's templates (admins).
func (s *Store) ListDocumentTemplates(ctx context.Context, wsID uuid.UUID) ([]DocumentTemplate, error) {
	rows, err := s.pool.Query(ctx, templateSelect+` WHERE t.workspace_id = $1 ORDER BY t.archived_at IS NOT NULL, t.name`, wsID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (DocumentTemplate, error) { return scanTemplate(r) })
}

// GetDocumentTemplate returns one template of the workspace.
func (s *Store) GetDocumentTemplate(ctx context.Context, wsID, id uuid.UUID) (DocumentTemplate, error) {
	return scanTemplate(s.pool.QueryRow(ctx, templateSelect+` WHERE t.workspace_id = $1 AND t.id = $2`, wsID, id))
}

// templateConfig is a validated input.
type templateConfig struct {
	name                 string
	projectID            uuid.UUID
	sourceID             *uuid.UUID
	in                   DocumentTemplateInput
	typeFields           map[string]string // key → field type, of the document item type
	holderFieldTypes     map[string]string
	signedStatusesSorted []uuid.UUID
}

func projectIDByKey(ctx context.Context, q querier, wsID uuid.UUID, key, field string) (uuid.UUID, error) {
	var id uuid.UUID
	err := q.QueryRow(ctx, `SELECT id FROM projects WHERE workspace_id = $1 AND key = $2
		AND archived_at IS NULL AND deletion_requested_at IS NULL`, wsID, key).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, invalid(field, "no active project %q", key)
	}
	return id, err
}

// typeFieldTypes returns the active fields bound to an item type, by key.
func typeFieldTypes(ctx context.Context, q querier, wsID uuid.UUID, typeKey, field string) (map[string]string, uuid.UUID, error) {
	var typeID, workflowID uuid.UUID
	err := q.QueryRow(ctx, `SELECT id, workflow_id FROM item_types WHERE workspace_id = $1 AND key = $2 AND archived_at IS NULL`,
		wsID, typeKey).Scan(&typeID, &workflowID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, uuid.Nil, invalid(field, "no active item type %q", typeKey)
	}
	if err != nil {
		return nil, uuid.Nil, err
	}
	rows, err := q.Query(ctx, `SELECT f.key, f.field_type FROM item_type_fields b JOIN field_definitions f ON f.id = b.field_id
		WHERE b.item_type_id = $1 AND f.archived_at IS NULL`, typeID)
	if err != nil {
		return nil, uuid.Nil, err
	}
	out := map[string]string{}
	var k, t string
	_, err = pgx.ForEachRow(rows, []any{&k, &t}, func() error { out[k] = t; return nil })
	return out, workflowID, err
}

func uniqueKeys(field string, keys []string, limit int) ([]string, error) {
	if len(keys) > limit {
		return nil, invalid(field, "at most %d fields", limit)
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if !fieldKeyRe.MatchString(k) {
			return nil, invalid(field, "%q is not a field key", k)
		}
		if seen[k] {
			return nil, invalid(field, "%q is listed twice", k)
		}
		seen[k] = true
		out = append(out, k)
	}
	return out, nil
}

func validateTemplateConfig(ctx context.Context, q querier, wsID uuid.UUID, in DocumentTemplateInput, placeholders []doctemplate.Placeholder, signatures int) (templateConfig, error) {
	var c templateConfig
	var err error
	if c.name, err = text("name", in.Name, 1, 100); err != nil {
		return c, err
	}
	if in.Letter != nil {
		return validateLetterTemplate(ctx, q, wsID, c, in, placeholders, signatures)
	}
	if hasBody(placeholders) {
		return c, invalid("file", "{{body}} is the text of a letter: only a letter blank (letter) uses it")
	}
	if in.OutputName, err = validateOutputName(ctx, q, wsID, in.OutputName); err != nil {
		return c, err
	}
	if in.NumberPrefix, err = validateNumberPrefix(in.NumberPrefix); err != nil {
		return c, err
	}
	if in.NumberPrefix == "" && in.Register == nil && usesDocNumber(placeholders, in.OutputName) {
		// Otherwise the number would silently stay blank on every document.
		// A register numbers its documents itself: without a prefix the
		// number is the register's alone ("102", ADR-0109).
		return c, invalid("number_prefix", "the template uses {{doc_number}}: set a number prefix")
	}
	if c.projectID, err = projectIDByKey(ctx, q, wsID, strings.TrimSpace(in.Project), "project"); err != nil {
		return c, err
	}
	if src := strings.TrimSpace(in.SourceProject); src != "" {
		id, err := projectIDByKey(ctx, q, wsID, src, "source_project")
		if err != nil {
			return c, err
		}
		if id == c.projectID {
			return c, invalid("source_project", "must differ from project")
		}
		c.sourceID = &id
	}
	in.TypeKey = strings.TrimSpace(in.TypeKey)
	if in.TypeKey == "" {
		return c, invalid("type_key", "is required")
	}
	var workflowID uuid.UUID
	if c.typeFields, workflowID, err = typeFieldTypes(ctx, q, wsID, in.TypeKey, "type_key"); err != nil {
		return c, err
	}
	if in.CopyFields, err = uniqueKeys("copy_fields", in.CopyFields, 60); err != nil {
		return c, err
	}
	if in.HolderFields, err = uniqueKeys("holder_fields", in.HolderFields, 30); err != nil {
		return c, err
	}
	for _, list := range []struct {
		name string
		keys []string
	}{{"copy_fields", in.CopyFields}, {"holder_fields", in.HolderFields}} {
		for _, k := range list.keys {
			t, ok := c.typeFields[k]
			if !ok {
				return c, invalid(list.name, "item type %q does not use field %q", in.TypeKey, k)
			}
			if t == FieldFormula {
				return c, invalid(list.name, "%q is a formula field: it computes itself", k)
			}
		}
	}
	in.HolderTypeKey = strings.TrimSpace(in.HolderTypeKey)
	if c.sourceID == nil && (len(in.CopyFields) > 0 || in.HolderTypeKey != "") {
		return c, invalid("source_project", "copy_fields and holder_type_key need a source project")
	}
	if (in.HolderTypeKey == "") != (len(in.HolderFields) == 0) {
		return c, invalid("holder_fields", "holder_type_key and holder_fields go together")
	}
	if in.HolderTypeKey != "" {
		if c.holderFieldTypes, _, err = typeFieldTypes(ctx, q, wsID, in.HolderTypeKey, "holder_type_key"); err != nil {
			return c, err
		}
		for _, k := range in.HolderFields {
			t, ok := c.holderFieldTypes[k]
			if !ok {
				return c, invalid("holder_fields", "item type %q does not use field %q", in.HolderTypeKey, k)
			}
			if t == FieldFormula {
				return c, invalid("holder_fields", "%q is a formula field: it computes itself", k)
			}
		}
	}
	in.StartField, in.EndField = strings.TrimSpace(in.StartField), strings.TrimSpace(in.EndField)
	if (in.StartField == "") != (in.EndField == "") || (in.EndField == "") != (in.ValidMonths == nil) {
		return c, invalid("valid_months", "start_field, end_field and valid_months go together")
	}
	if in.ValidMonths == nil && strings.TrimSpace(in.MonthsField) != "" {
		return c, invalid("months_field", "needs valid_months, the period of a source without a value")
	}
	if in.ValidMonths != nil {
		if *in.ValidMonths < 1 || *in.ValidMonths > 120 {
			return c, invalid("valid_months", "must be 1 to 120")
		}
		if in.StartField == in.EndField {
			return c, invalid("end_field", "must differ from start_field")
		}
		if in.MonthsField, err = validateMonthsField(ctx, q, wsID, in.MonthsField); err != nil {
			return c, err
		}
		for name, k := range map[string]string{"start_field": in.StartField, "end_field": in.EndField} {
			if c.typeFields[k] != FieldDate {
				return c, invalid(name, "must be a date field of item type %q", in.TypeKey)
			}
			if slices.Contains(in.CopyFields, k) || slices.Contains(in.HolderFields, k) {
				return c, invalid(name, "%q is set by the dates, not copied", k)
			}
		}
	}
	if len(in.SignedStatusIDs) > 10 {
		return c, invalid("signed_status_ids", "at most 10 statuses")
	}
	c.signedStatusesSorted = append([]uuid.UUID{}, in.SignedStatusIDs...)
	slices.SortFunc(c.signedStatusesSorted, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	c.signedStatusesSorted = slices.Compact(c.signedStatusesSorted)
	for _, id := range c.signedStatusesSorted {
		var inWorkflow bool
		if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM statuses WHERE id = $1 AND workflow_id = $2)`,
			id, workflowID).Scan(&inWorkflow); err != nil {
			return c, err
		}
		if !inWorkflow {
			return c, invalid("signed_status_ids", "status %s is not in the workflow of item type %q", id, in.TypeKey)
		}
		var reapprove bool
		var watched []string
		err := q.QueryRow(ctx, `SELECT reapprove_on_change, reapprove_fields FROM approval_policies WHERE status_id = $1`, id).
			Scan(&reapprove, &watched)
		if errors.Is(err, pgx.ErrNoRows) {
			if in.DirectSign {
				// The admin chose to sign without an approval (ADR-0103).
				continue
			}
			// The approval is what stands behind the signature (ADR-0092).
			return c, invalid("signed_status_ids", "status %s must require approval before signed documents are allowed in it", id)
		}
		if err != nil {
			return c, err
		}
		if missing := unwatchedContent(reapprove, watched, placeholders); len(missing) > 0 {
			// Otherwise an edit after the approval would go out under the signature.
			return c, invalid("signed_status_ids", "the approval of status %s must re-approve on changes to %s", id, strings.Join(missing, ", "))
		}
	}
	if in.UploadedStatusID != nil {
		var ok bool
		if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM statuses WHERE id = $1 AND workflow_id = $2)`,
			*in.UploadedStatusID, workflowID).Scan(&ok); err != nil {
			return c, err
		}
		if !ok {
			return c, invalid("uploaded_status_id", "the status is not in the workflow of item type %q", in.TypeKey)
		}
	}
	if err := checkPlaceholders(ctx, q, wsID, placeholders); err != nil {
		return c, err
	}
	if len(c.signedStatusesSorted) > 0 {
		computed, err := computedPlaceholders(ctx, q, wsID, placeholders)
		if err != nil {
			return c, err
		}
		if len(computed) > 0 {
			// A formula value changes without an edit (today(), due date,
			// linked items, a changed formula) and without a new version, so it
			// would go out under a signature no approver saw (ADR-0092).
			return c, invalid("signed_status_ids", "signed documents cannot use formula fields: %s", strings.Join(computed, ", "))
		}
	}
	if in.AutoApprove {
		// Automatic approval stands in for the approval behind the
		// signature, so there must be one to stand in for (ADR-0100).
		if len(c.signedStatusesSorted) == 0 {
			return c, invalid("auto_approve", "needs a signed status")
		}
	}
	if in.DirectSign {
		if len(c.signedStatusesSorted) == 0 {
			return c, invalid("direct_sign", "needs a signed status")
		}
		if in.AutoApprove {
			// Two answers to one question: who stands behind the signature.
			return c, invalid("direct_sign", "turn automatic approval off: documents signed without approval need none")
		}
	}
	if in.Register, err = validateRegister(ctx, q, wsID, c.projectID, in.Register, c.typeFields); err != nil {
		return c, err
	}
	// Omitted lists are empty, never NULL: the columns are NOT NULL arrays.
	in.CopyFields = nonNilSlice(in.CopyFields)
	in.HolderFields = nonNilSlice(in.HolderFields)
	c.in = in
	return c, nil
}

// unwatchedContent lists the template's content (title and field.<key>
// placeholders, as approval watch tokens) that an approval with these
// settings would not send back for re-approval when it changes. key and
// today are not item content.
func unwatchedContent(reapprove bool, watched []string, ps []doctemplate.Placeholder) []string {
	var out []string
	for _, p := range ps {
		var token string
		switch {
		case p.Name == docTitle:
			token = "title"
		case strings.HasPrefix(p.Name, "field."):
			token = "fields." + strings.TrimPrefix(p.Name, "field.")
		default:
			continue
		}
		if (!reapprove || (len(watched) > 0 && !slices.Contains(watched, token))) && !slices.Contains(out, token) {
			out = append(out, token)
		}
	}
	slices.Sort(out)
	return out
}

// validateNumberPrefix trims a number prefix and checks its length and
// characters: it goes into documents and file names.
func validateNumberPrefix(s string) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > maxNumberPrefix {
		return "", invalid("number_prefix", "at most %d characters", maxNumberPrefix)
	}
	for _, r := range s {
		if unicode.IsControl(r) || r == '/' || r == '\\' || r == '{' || r == '}' {
			return "", invalid("number_prefix", "must not contain %q", r)
		}
	}
	return s, nil
}

// usesDocNumber tells whether the template file or its output name shows the
// document number.
func usesDocNumber(ps []doctemplate.Placeholder, outputName string) bool {
	if slices.ContainsFunc(ps, func(p doctemplate.Placeholder) bool { return p.Name == docNumber }) {
		return true
	}
	if outputName == "" {
		return false
	}
	extra, err := doctemplate.ParseText(outputName)
	return err == nil && slices.ContainsFunc(extra, func(p doctemplate.Placeholder) bool { return p.Name == docNumber })
}

// checkPrefixFree refuses a number prefix another template of the workspace
// uses: both would give out "ETL-1". Callers hold the workspace's template lock.
func checkPrefixFree(ctx context.Context, q querier, wsID, self uuid.UUID, prefix string) error {
	if prefix == "" {
		return nil
	}
	var taken bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM document_templates
		WHERE workspace_id = $1 AND id <> $2 AND lower(number_prefix) = lower($3))`, wsID, self, prefix).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return invalid("number_prefix", "another template already numbers with %q", prefix)
	}
	return nil
}

// validateOutputName checks a rendered-document name pattern: its length and
// that every placeholder can have a value.
func validateOutputName(ctx context.Context, q querier, wsID uuid.UUID, s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if utf8.RuneCountInString(s) > maxOutputName {
		return "", invalid("output_name", "at most %d characters", maxOutputName)
	}
	ps, err := doctemplate.ParseText(s)
	if err != nil {
		var de *doctemplate.Error
		if errors.As(err, &de) {
			return "", invalid("output_name", "%s", de.Message)
		}
		return "", err
	}
	if err := checkPlaceholders(ctx, q, wsID, ps); err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			ve.Field = "output_name"
		}
		return "", err
	}
	return s, nil
}

// checkPlaceholders refuses names that can never have a value, so a typo in
// the template is found when it is uploaded, not when a customer waits.
func checkPlaceholders(ctx context.Context, q querier, wsID uuid.UUID, ps []doctemplate.Placeholder) error {
	var keys []string
	for _, p := range ps {
		switch {
		case p.Name == docTitle || p.Name == docKey || p.Name == docToday || p.Name == docIssued || p.Name == docNumber:
		case strings.HasPrefix(p.Name, "field."):
			keys = append(keys, strings.TrimPrefix(p.Name, "field."))
		default:
			return invalid("file", "unknown placeholder %s: use title, key, today, issued, doc_number or field.<key>", p)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	rows, err := q.Query(ctx, `SELECT key FROM field_definitions WHERE workspace_id = $1 AND key = ANY($2) AND archived_at IS NULL`, wsID, keys)
	if err != nil {
		return err
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, k := range keys {
		if !slices.Contains(found, k) {
			return invalid("file", "placeholder {{field.%s}}: no active field %q", k, k)
		}
	}
	return nil
}

// computedPlaceholders lists the template's field placeholders whose field
// is a formula (archived ones too: their stored values still render). Their
// values are recomputed in place without bumping the item's version or
// triggering re-approval, so they are not content an approval covers.
func computedPlaceholders(ctx context.Context, q querier, wsID uuid.UUID, ps []doctemplate.Placeholder) ([]string, error) {
	var keys []string
	for _, p := range ps {
		if k, ok := strings.CutPrefix(p.Name, "field."); ok && !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return nil, nil
	}
	rows, err := q.Query(ctx, `SELECT 'field.' || key FROM field_definitions
		WHERE workspace_id = $1 AND key = ANY($2) AND field_type = $3 ORDER BY key`, wsID, keys, FieldFormula)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func templatePayload(c templateConfig, f *DocumentTemplateFile) map[string]any {
	p := map[string]any{"name": c.name, "project": c.in.Project, "source_project": c.in.SourceProject,
		"type_key": c.in.TypeKey, "copy_fields": c.in.CopyFields, "holder_type_key": c.in.HolderTypeKey,
		"holder_fields": c.in.HolderFields, "start_field": c.in.StartField, "end_field": c.in.EndField,
		"valid_months": c.in.ValidMonths, "months_field": c.in.MonthsField, "signed_status_ids": c.signedStatusesSorted, "uploaded_status_id": c.in.UploadedStatusID,
		"output_name": c.in.OutputName, "auto_approve": c.in.AutoApprove, "direct_sign": c.in.DirectSign, "number_prefix": c.in.NumberPrefix,
		"register": c.in.Register, "letter": c.in.Letter}
	if f != nil {
		p["file_name"], p["size_bytes"], p["sha256"], p["signatures"] = f.Name, f.Size, hex.EncodeToString(f.SHA256), f.Signatures
	}
	return p
}

// CreateDocumentTemplate stores a template whose blob is already written
// under f.StorageKey (reserved with ReserveBlobKey).
func (s *Store) CreateDocumentTemplate(ctx context.Context, wsID, actorID uuid.UUID, in DocumentTemplateInput, f DocumentTemplateFile) (DocumentTemplate, error) {
	var out DocumentTemplate
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('nebula.doctemplates:' || $1::text, 0))`, wsID); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM document_templates WHERE workspace_id = $1`, wsID).Scan(&n); err != nil {
			return err
		}
		if n >= maxTemplatesPerWorkspace {
			return invalid("file", "a workspace can have at most %d templates", maxTemplatesPerWorkspace)
		}
		c, err := validateTemplateConfig(ctx, tx, wsID, in, f.Placeholders, f.Signatures)
		if err != nil {
			return err
		}
		if err := checkPrefixFree(ctx, tx, wsID, uuid.Nil, c.in.NumberPrefix); err != nil {
			return err
		}
		if err := checkLetterFree(ctx, tx, uuid.Nil, c.projectID, c.in.TypeKey, c.in.Letter != nil); err != nil {
			return err
		}
		name, err := text("file_name", f.Name, 1, 255)
		if err != nil {
			return err
		}
		id := newID()
		placeholders, _ := json.Marshal(f.Placeholders)
		if _, err := tx.Exec(ctx, `INSERT INTO document_templates (id, workspace_id, project_id, source_project_id, name, type_key,
				copy_fields, holder_type_key, holder_fields, start_field, end_field, valid_months, signed_status_ids, file_name,
				storage_key, size_bytes, sha256, placeholders, signatures, created_by, updated_by, uploaded_status_id, output_name,
				auto_approve, auto_approved_by, number_prefix, direct_sign, direct_sign_by, register, letter, months_field)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $20, $21, $22, $23, $24, $25, $26, $27, $28, $29, $30)`,
			id, wsID, c.projectID, c.sourceID, c.name, c.in.TypeKey, c.in.CopyFields, c.in.HolderTypeKey, c.in.HolderFields,
			c.in.StartField, c.in.EndField, c.in.ValidMonths, c.signedStatusesSorted, name, f.StorageKey, f.Size, f.SHA256,
			placeholders, f.Signatures, actorID, c.in.UploadedStatusID, c.in.OutputName, c.in.AutoApprove, autoApprover(false, nil, c.in.AutoApprove, actorID),
			c.in.NumberPrefix, c.in.DirectSign, autoApprover(false, nil, c.in.DirectSign, actorID), c.in.Register, c.in.Letter, c.in.MonthsField); err != nil {
			return err
		}
		// The blob now belongs to a row: it must not be purged.
		if _, err := tx.Exec(ctx, `DELETE FROM attachment_blob_purges WHERE storage_key = $1`, f.StorageKey); err != nil {
			return err
		}
		if err := appendEvent(ctx, tx, wsID, actorID, "document_template", id, "document_template.created", templatePayload(c, &f)); err != nil {
			return err
		}
		out, err = scanTemplate(tx.QueryRow(ctx, templateSelect+` WHERE t.id = $1`, id))
		return err
	})
	return out, err
}

// autoApprover is who answers for a template's automatic approvals: the
// admin who turns it on. Other edits while it stays on keep that admin (an
// edit is not a new consent to sign); turning it off clears it.
func autoApprover(wasOn bool, was *uuid.UUID, on bool, actorID uuid.UUID) *uuid.UUID {
	switch {
	case !on:
		return nil
	case wasOn && was != nil:
		return was
	default:
		return &actorID
	}
}

// UpdateDocumentTemplate changes a template's settings. The stored file's
// placeholders are checked again (a field may have been archived since).
func (s *Store) UpdateDocumentTemplate(ctx context.Context, wsID, actorID, id uuid.UUID, in DocumentTemplateInput) (DocumentTemplate, error) {
	var out DocumentTemplate
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		// The workspace's template lock, as on create: the prefix check below.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('nebula.doctemplates:' || $1::text, 0))`, wsID); err != nil {
			return err
		}
		cur, err := scanTemplate(tx.QueryRow(ctx, templateSelect+` WHERE t.workspace_id = $1 AND t.id = $2 FOR UPDATE OF t`, wsID, id))
		if err != nil {
			return err
		}
		c, err := validateTemplateConfig(ctx, tx, wsID, in, cur.Placeholders, cur.Signatures)
		if err != nil {
			return err
		}
		if err := checkPrefixFree(ctx, tx, wsID, id, c.in.NumberPrefix); err != nil {
			return err
		}
		if err := checkLetterFree(ctx, tx, id, c.projectID, c.in.TypeKey, c.in.Letter != nil && !cur.Archived); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE document_templates SET project_id = $2, source_project_id = $3, name = $4, type_key = $5,
				copy_fields = $6, holder_type_key = $7, holder_fields = $8, start_field = $9, end_field = $10, valid_months = $11,
				signed_status_ids = $12, updated_by = $13, uploaded_status_id = $14, output_name = $15,
				auto_approve = $16, auto_approved_by = $17, number_prefix = $18, direct_sign = $19, direct_sign_by = $20,
				register = $21, letter = $22, months_field = $23, updated_at = now() WHERE id = $1`,
			id, c.projectID, c.sourceID, c.name, c.in.TypeKey, c.in.CopyFields, c.in.HolderTypeKey, c.in.HolderFields,
			c.in.StartField, c.in.EndField, c.in.ValidMonths, c.signedStatusesSorted, actorID, c.in.UploadedStatusID, c.in.OutputName,
			c.in.AutoApprove, autoApprover(cur.AutoApprove, cur.AutoApprovedBy, c.in.AutoApprove, actorID), c.in.NumberPrefix,
			c.in.DirectSign, autoApprover(cur.DirectSign, cur.DirectSignBy, c.in.DirectSign, actorID), c.in.Register, c.in.Letter, c.in.MonthsField); err != nil {
			return err
		}
		if err := appendEvent(ctx, tx, wsID, actorID, "document_template", id, "document_template.updated", templatePayload(c, nil)); err != nil {
			return err
		}
		out, err = scanTemplate(tx.QueryRow(ctx, templateSelect+` WHERE t.id = $1`, id))
		return err
	})
	return out, err
}

// ReplaceDocumentTemplateFile swaps the .docx of a template; the old blob
// is purged after the purge delay (trigger). Documents rendered before keep
// the old text: they are attachments.
func (s *Store) ReplaceDocumentTemplateFile(ctx context.Context, wsID, actorID, id uuid.UUID, f DocumentTemplateFile) (DocumentTemplate, error) {
	var out DocumentTemplate
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		cur, err := scanTemplate(tx.QueryRow(ctx, templateSelect+` WHERE t.workspace_id = $1 AND t.id = $2 FOR UPDATE OF t`, wsID, id))
		if err != nil {
			return err
		}
		// The new file's placeholders must fit the settings (fields exist, the
		// signing approval watches them).
		if _, err := validateTemplateConfig(ctx, tx, wsID, cur.input(), f.Placeholders, f.Signatures); err != nil {
			return err
		}
		name, err := text("file_name", f.Name, 1, 255)
		if err != nil {
			return err
		}
		placeholders, _ := json.Marshal(f.Placeholders)
		if _, err := tx.Exec(ctx, `UPDATE document_templates SET file_name = $2, storage_key = $3, size_bytes = $4, sha256 = $5,
				placeholders = $6, signatures = $7, updated_by = $8, updated_at = now() WHERE id = $1`,
			id, name, f.StorageKey, f.Size, f.SHA256, placeholders, f.Signatures, actorID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM attachment_blob_purges WHERE storage_key = $1`, f.StorageKey); err != nil {
			return err
		}
		if err := appendEvent(ctx, tx, wsID, actorID, "document_template", id, "document_template.file_replaced", map[string]any{
			"file_name": name, "size_bytes": f.Size, "sha256": hex.EncodeToString(f.SHA256), "signatures": f.Signatures,
		}); err != nil {
			return err
		}
		out, err = scanTemplate(tx.QueryRow(ctx, templateSelect+` WHERE t.id = $1`, id))
		return err
	})
	return out, err
}

// SetDocumentTemplateArchived archives (no new documents, no renderings) or
// restores a template. Issued documents keep their record.
func (s *Store) SetDocumentTemplateArchived(ctx context.Context, wsID, actorID, id uuid.UUID, archived bool) (DocumentTemplate, error) {
	var out DocumentTemplate
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		if !archived {
			// One live letter blank per project and type (ADR-0111), under the
			// workspace's template lock like create and update.
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('nebula.doctemplates:' || $1::text, 0))`, wsID); err != nil {
				return err
			}
			cur, err := scanTemplate(tx.QueryRow(ctx, templateSelect+` WHERE t.workspace_id = $1 AND t.id = $2 FOR UPDATE OF t`, wsID, id))
			if err != nil {
				return err
			}
			if err := checkLetterFree(ctx, tx, id, cur.projectID, cur.TypeKey, cur.Letter != nil); err != nil {
				return err
			}
		}
		tag, err := tx.Exec(ctx, `UPDATE document_templates SET archived_at = CASE WHEN $3 THEN COALESCE(archived_at, now()) END,
			updated_by = $4, updated_at = now() WHERE workspace_id = $1 AND id = $2`, wsID, id, archived, actorID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		action := "document_template.restored"
		if archived {
			action = "document_template.archived"
		}
		if err := appendEvent(ctx, tx, wsID, actorID, "document_template", id, action, nil); err != nil {
			return err
		}
		out, err = scanTemplate(tx.QueryRow(ctx, templateSelect+` WHERE t.id = $1`, id))
		return err
	})
	return out, err
}

// RecordDocumentTemplateDownload appends document_template.downloaded: the
// file holds the signature images, so who took a copy of which version is
// audited.
func (s *Store) RecordDocumentTemplateDownload(ctx context.Context, wsID, actorID uuid.UUID, t DocumentTemplate) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		return appendEvent(ctx, tx, wsID, actorID, "document_template", t.ID, "document_template.downloaded", map[string]any{
			"file_name": t.FileName, "size_bytes": t.SizeBytes, "sha256": t.SHA256,
		})
	})
}

// ---------------------------------------------------------------------------
// Issuing
// ---------------------------------------------------------------------------

// IssueDocumentParams issue a document from a source item.
type IssueDocumentParams struct {
	WorkspaceID     uuid.UUID
	SourceProjectID uuid.UUID
	Number          int64 // the source item
	TemplateID      uuid.UUID
	// Holder is the number of a subtask of the source item whose type is the
	// template's holder type; nil: the source item itself holds it.
	Holder *int64
	// End is the last day the person chose in the issue dialog (ADR-0134);
	// nil: the source's months. Only for a template with a period.
	End   *time.Time
	Actor Viewer
}

// chosenEnd checks the end date a person chose for a document starting on
// start: after start and at most maxValidMonths months later.
func chosenEnd(t DocumentTemplate, start time.Time, end *time.Time) (*time.Time, error) {
	if end == nil {
		return nil, nil //nolint:nilnil // the source's months decide
	}
	if t.ValidMonths == nil {
		return nil, invalid("end", "the template keeps no validity period")
	}
	if !end.After(start) {
		return nil, invalid("end", "must be after the start date %s", start.Format("02.01.2006"))
	}
	if end.After(addMonths(start, maxValidMonths)) {
		return nil, invalid("end", "must be at most %d months after the start date", maxValidMonths)
	}
	return end, nil
}

type issueSource struct {
	id, projectID uuid.UUID
	title         string
	fields        map[string]any
}

func loadIssueSource(ctx context.Context, tx pgx.Tx, wsID, projectID uuid.UUID, number int64) (issueSource, error) {
	var s issueSource
	// FOR UPDATE, as AddItemLink locks a linked item: the link count checked
	// in issueTx must not be read by two issues at once (FOR SHARE lets both
	// pass the cap).
	err := tx.QueryRow(ctx, `SELECT id, project_id, title, fields FROM items
		WHERE workspace_id = $1 AND project_id = $2 AND number = $3 AND deleted_at IS NULL FOR UPDATE`,
		wsID, projectID, number).Scan(&s.id, &s.projectID, &s.title, &s.fields)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	return s, err
}

func loadHolder(ctx context.Context, tx pgx.Tx, wsID uuid.UUID, src issueSource, holderType string, number int64) (issueSource, error) {
	var h issueSource
	err := tx.QueryRow(ctx, `SELECT i.id, i.project_id, i.title, i.fields FROM items i JOIN item_types t ON t.id = i.item_type_id
		WHERE i.workspace_id = $1 AND i.project_id = $2 AND i.number = $3 AND i.deleted_at IS NULL
		  AND i.parent_id = $4 AND t.key = $5 FOR SHARE OF i`,
		wsID, src.projectID, number, src.id, holderType).Scan(&h.id, &h.projectID, &h.title, &h.fields)
	if errors.Is(err, pgx.ErrNoRows) {
		return h, invalid("holder", "item %d is not a %q of this item", number, holderType)
	}
	return h, err
}

// addMonths adds months, clamping to the month's last day (31 Jan + 1 month
// = 28/29 Feb, not 3 Mar).
func addMonths(d time.Time, months int) time.Time {
	first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, months, 0)
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(d.Day(), last), 0, 0, 0, 0, time.UTC)
}

func liveTemplate(ctx context.Context, q querier, wsID, id uuid.UUID) (DocumentTemplate, error) {
	t, err := scanTemplate(q.QueryRow(ctx, templateSelect+` WHERE t.workspace_id = $1 AND t.id = $2`, wsID, id))
	if errors.Is(err, ErrNotFound) {
		return t, invalid("template_id", "no such template")
	}
	if err != nil {
		return t, err
	}
	if t.Archived {
		return t, invalid("template_id", "the template is archived")
	}
	return t, nil
}

// issueTx creates the document item, links it to the source and records it.
// A template with a period runs it from start to end, or, with end nil, for
// the source's months (ADR-0134).
func issueTx(ctx context.Context, tx pgx.Tx, wsID uuid.UUID, actor Viewer, t DocumentTemplate, src issueSource,
	holder *issueSource, start time.Time, end *time.Time, renewedFrom *uuid.UUID) (Item, error) {
	if t.Letter != nil {
		// A letterhead issues nothing: its letters are items of its project.
		return Item{}, invalid("template_id", "template %q is a letter blank, not a document template", t.Name)
	}
	// uuid.Nil is the system (an issue_document rule, ADR-0097): the rule's
	// admin chose the projects, there is no caller to check.
	if actor.UserID != uuid.Nil {
		ok, err := canSeeProject(ctx, tx, wsID, t.projectID, actor.UserID)
		if err != nil {
			return Item{}, err
		}
		if !ok || (actor.AllowedProjects != nil && !slices.Contains(actor.AllowedProjects, t.projectID)) {
			// The document project is private and the caller is not in it.
			return Item{}, ErrForbidden
		}
	}
	values := map[string]json.RawMessage{}
	put := func(from map[string]any, k string) error {
		v, ok := from[k]
		if !ok || v == nil {
			delete(values, k)
			return nil
		}
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		values[k] = b
		return nil
	}
	for _, k := range t.CopyFields {
		if err := put(src.fields, k); err != nil {
			return Item{}, err
		}
	}
	title := src.title
	var holderID *uuid.UUID
	if holder != nil {
		for _, k := range t.HolderFields {
			if err := put(holder.fields, k); err != nil {
				return Item{}, err
			}
		}
		title, holderID = holder.title, &holder.id
	}
	if t.ValidMonths != nil {
		until := end
		if until == nil {
			months, _, err := sourceMonths(ctx, tx, wsID, t, src.fields)
			if err != nil {
				return Item{}, err
			}
			d := addMonths(start, months)
			until = &d
		}
		// ADR-0145: the start field is the day of issue, the date the
		// document itself carries ({{issued}}); the end keeps the schedule.
		issued, err := workspaceToday(ctx, tx, wsID)
		if err != nil {
			return Item{}, err
		}
		values[t.StartField] = jsonString(issued.Format(time.DateOnly))
		values[t.EndField] = jsonString(until.Format(time.DateOnly))
	}
	item, err := createItemTx(ctx, tx, CreateItemParams{
		WorkspaceID: wsID, ProjectID: t.projectID, ActorID: actor.UserID, Title: title, TypeKey: t.TypeKey, Fields: values,
	}, map[string]any{"document_template_id": t.ID})
	if err != nil {
		return Item{}, err
	}
	var links int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM item_links WHERE source_id = $1 OR target_id = $1`, src.id).Scan(&links); err != nil {
		return Item{}, err
	}
	if links >= MaxLinksPerItem {
		return Item{}, invalid("number", "the item already has %d links", MaxLinksPerItem)
	}
	linkID := newID()
	if _, err := tx.Exec(ctx, `INSERT INTO item_links (id, workspace_id, source_id, target_id, type) VALUES ($1, $2, $3, $4, $5)`,
		linkID, wsID, item.ID, src.id, LinkRelates); err != nil {
		return Item{}, err
	}
	if err := linkEvents(ctx, tx, wsID, actor.UserID, "link.added", linkID, LinkRelates, item.ID, src.id); err != nil {
		return Item{}, err
	}
	// A template with a register numbers the document with its entry
	// (ADR-0107), else with its own counter.
	var docNo *string
	if t.Register != nil {
		_, docNo, err = createRegisterEntry(ctx, tx, wsID, registerEntryParams{t: t, doc: item, issuedBy: actor.UserID})
	} else {
		docNo, err = takeDocNumber(ctx, tx, t.ID)
	}
	if err != nil {
		return Item{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO document_issues (item_id, workspace_id, template_id, source_item_id, holder_item_id, renewed_from, created_by, doc_number)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, item.ID, wsID, t.ID, src.id, holderID, renewedFrom, nullUUID(actor.UserID), docNo); err != nil {
		return Item{}, err
	}
	return item, appendEvent(ctx, tx, wsID, actor.UserID, "item", item.ID, EventDocumentIssued, map[string]any{
		"template_id": t.ID, "template": t.Name, "source_item_id": src.id, "holder_item_id": holderID, "renewed_from": renewedFrom,
		"doc_number": docNo,
	})
}

// takeDocNumber gives the next number of a numbering template ("ETL-7"),
// nil when the template has no prefix. The UPDATE locks the template row
// until the issuing transaction ends, so concurrent issues queue and each
// gets its own number; a rolled-back issue gives its number back (the
// counter rolls back with it), a committed one never does. The prefix is
// read in the same statement, not from the caller's (unlocked) copy.
func takeDocNumber(ctx context.Context, tx pgx.Tx, templateID uuid.UUID) (*string, error) {
	var prefix string
	var n int64
	err := tx.QueryRow(ctx, `UPDATE document_templates SET next_number = next_number + 1
		WHERE id = $1 AND number_prefix <> '' RETURNING number_prefix, next_number - 1`, templateID).Scan(&prefix, &n)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s := prefix + strconv.FormatInt(n, 10)
	return &s, nil
}

// IssueDocument creates a document item from a source item.
func (s *Store) IssueDocument(ctx context.Context, p IssueDocumentParams) (Item, error) {
	var item Item
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		t, err := liveTemplate(ctx, tx, p.WorkspaceID, p.TemplateID)
		if err != nil {
			return err
		}
		if t.sourceID == nil || *t.sourceID != p.SourceProjectID {
			return invalid("template_id", "the template does not issue from this project")
		}
		src, err := loadIssueSource(ctx, tx, p.WorkspaceID, p.SourceProjectID, p.Number)
		if err != nil {
			return err
		}
		var holder *issueSource
		if p.Holder != nil {
			if t.HolderTypeKey == "" {
				return invalid("holder", "the template has no holders")
			}
			h, err := loadHolder(ctx, tx, p.WorkspaceID, src, t.HolderTypeKey, *p.Holder)
			if err != nil {
				return err
			}
			holder = &h
		}
		today, err := workspaceToday(ctx, tx, p.WorkspaceID)
		if err != nil {
			return err
		}
		if p.Actor.UserID != uuid.Nil {
			// Payment first (ADR-0136): the payment rule issues it once paid.
			if err := requirePaid(ctx, tx, p.WorkspaceID, t, src, today); err != nil {
				return err
			}
			// On the payment day too a person may issue (ADR-0147, replacing
			// ADR-0142's lock); the rule then issues no second one.
			if err := requireSourceOpen(ctx, tx, p.WorkspaceID, t, src); err != nil {
				return err
			}
		}
		start, err := ruleStartDay(ctx, tx, p.WorkspaceID, t, src, today)
		if err != nil {
			return err
		}
		end, err := chosenEnd(t, start, p.End)
		if err != nil {
			return err
		}
		if item, err = issueTx(ctx, tx, p.WorkspaceID, p.Actor, t, src, holder, start, end, nil); err != nil {
			return err
		}
		return templateAutoApprove(ctx, tx, p.WorkspaceID, p.Actor.UserID, t, &item)
	})
	return item, err
}

// RenewDocument issues the next document of a series: the same template,
// source and holder with their current data, starting the day after the
// renewed one ends (or today, if it ended before today).
func (s *Store) RenewDocument(ctx context.Context, wsID, projectID uuid.UUID, number int64, actor Viewer) (Item, error) {
	var item Item
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var oldID, templateID uuid.UUID
		var srcID, holderID *uuid.UUID
		var oldFields map[string]any
		err := tx.QueryRow(ctx, `SELECT i.id, d.template_id, d.source_item_id, d.holder_item_id, i.fields
			FROM items i JOIN document_issues d ON d.item_id = i.id
			WHERE i.workspace_id = $1 AND i.project_id = $2 AND i.number = $3 AND i.deleted_at IS NULL FOR UPDATE OF i`,
			wsID, projectID, number).Scan(&oldID, &templateID, &srcID, &holderID, &oldFields)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid("number", "the item is not an issued document")
		}
		if err != nil {
			return err
		}
		t, err := liveTemplate(ctx, tx, wsID, templateID)
		if err != nil {
			return err
		}
		if srcID == nil {
			return invalid("number", "the source item of this document was deleted")
		}
		var src issueSource
		// FOR UPDATE: the link count of the source is checked in issueTx.
		err = tx.QueryRow(ctx, `SELECT id, project_id, title, fields FROM items WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, *srcID).
			Scan(&src.id, &src.projectID, &src.title, &src.fields)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid("number", "the source item of this document was deleted")
		}
		if err != nil {
			return err
		}
		// Renewal copies the source's current data: the caller must be able to
		// see it, not only the document project.
		seen, err := canSeeProject(ctx, tx, wsID, src.projectID, actor.UserID)
		if err != nil {
			return err
		}
		if !seen || (actor.AllowedProjects != nil && !slices.Contains(actor.AllowedProjects, src.projectID)) {
			return ErrForbidden
		}
		var holder *issueSource
		if holderID != nil {
			var h issueSource
			err := tx.QueryRow(ctx, `SELECT id, project_id, title, fields FROM items
				WHERE id = $1 AND parent_id = $2 AND deleted_at IS NULL FOR SHARE`, *holderID, src.id).
				Scan(&h.id, &h.projectID, &h.title, &h.fields)
			if errors.Is(err, pgx.ErrNoRows) {
				return invalid("number", "the holder of this document was removed from its source")
			}
			if err != nil {
				return err
			}
			holder = &h
		}
		var already bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM document_issues d JOIN items i ON i.id = d.item_id
			WHERE d.renewed_from = $1 AND i.deleted_at IS NULL)`, oldID).Scan(&already); err != nil {
			return err
		}
		if already {
			return &ConflictError{Code: "already_renewed", Message: "this document has already been renewed"}
		}
		start, err := workspaceToday(ctx, tx, wsID)
		if err != nil {
			return err
		}
		if actor.UserID != uuid.Nil {
			if err := requirePaid(ctx, tx, wsID, t, src, start); err != nil {
				return err
			}
			if err := requireSourceOpen(ctx, tx, wsID, t, src); err != nil {
				return err
			}
		}
		if t.ValidMonths != nil {
			if s, ok := oldFields[t.EndField].(string); ok {
				// The old one is valid through its end date: the next starts the day after.
				if end, err := time.Parse(time.DateOnly, s); err == nil && !end.Before(start) {
					start = end.AddDate(0, 0, 1)
				}
			}
		}
		if item, err = issueTx(ctx, tx, wsID, actor, t, src, holder, start, nil, &oldID); err != nil {
			return err
		}
		return templateAutoApprove(ctx, tx, wsID, actor.UserID, t, &item)
	})
	return item, err
}

// ---------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------

// RenderJob is what the server needs to fill a template for an item.
type RenderJob struct {
	ItemID   uuid.UUID
	Template DocumentTemplate
	ItemKey  string
	Version  int
	Signed   bool
	Values   map[string]string
	// Letter: the item is a letter (ADR-0111); Body is its text for the
	// template's {{body}} paragraph.
	Letter bool
	Body   []doctemplate.Block
}

// Value is the doctemplate lookup over the job's values.
func (j RenderJob) Value(name string) (string, bool) {
	v, ok := j.Values[name]
	return v, ok
}

// FileName is the attachment name of the rendered document: the template's
// output name when it has one and it fills to a usable name, else
// "<template> <key> (<kind>).docx".
func (j RenderJob) FileName() string {
	if j.Template.OutputName != "" {
		if name := doctemplate.FileName(doctemplate.FillText(j.Template.OutputName, j.Value)); name != "" {
			return name + ".docx"
		}
	}
	if j.Letter {
		return fmt.Sprintf("%s %s.docx", j.Template.Name, j.ItemKey)
	}
	kind := "qaralama"
	if j.Signed {
		kind = "imzalı"
	}
	return fmt.Sprintf("%s %s (%s).docx", j.Template.Name, j.ItemKey, kind)
}

// signedAllowed is the gate of a signed rendering: the item is in one of
// the template's signed statuses, that status still requires approval, and
// the item got there by an approval that a later change has not voided
// (ADR-0034: a change voids it and moves the item back, so this mostly
// holds by construction; checking it here keeps a policy edit or a direct
// status write from ever producing a signed document).
func signedAllowed(ctx context.Context, q querier, t DocumentTemplate, itemID, statusID uuid.UUID) (bool, string, error) {
	if t.Signatures == 0 {
		return false, "the template has no signature images", nil
	}
	if !slices.Contains(t.SignedStatusIDs, statusID) {
		return false, "the item is not in a status approved for signing", nil
	}
	var guarded, pending bool
	if err := q.QueryRow(ctx, `SELECT
			EXISTS (SELECT 1 FROM approval_policies WHERE status_id = $2),
			EXISTS (SELECT 1 FROM approval_requests WHERE item_id = $1 AND state = 'pending')`,
		itemID, statusID).Scan(&guarded, &pending); err != nil {
		return false, "", err
	}
	switch {
	case pending:
		return false, "an approval request is open", nil
	case !guarded && t.DirectSign:
		// Signed without an approval (ADR-0103): the admin who turned it on
		// answers for it, and the status asks for none.
		return true, "", nil
	case !guarded:
		return false, "the status no longer requires approval", nil
	}
	// The approval that brought the item here, with the re-approval settings
	// it was given: they decide whether later edits would have voided it.
	approval, reapprove, watched, err := coveringApproval(ctx, q, itemID, statusID)
	if err != nil {
		return false, "", err
	}
	if approval == nil {
		return false, "the item has no valid approval for this status", nil
	}
	if missing := unwatchedContent(reapprove, watched, t.Placeholders); len(missing) > 0 {
		return false, "the approval does not cover later changes to " + strings.Join(missing, ", "), nil
	}
	// Templates saved before formula placeholders were refused for signing.
	computed, err := computedPlaceholders(ctx, q, t.workspaceID, t.Placeholders)
	if err != nil {
		return false, "", err
	}
	if len(computed) > 0 {
		return false, "the template uses formula fields, which change without re-approval: " + strings.Join(computed, ", "), nil
	}
	return true, "", nil
}

// PrepareRender loads the template and values for rendering an issued
// document item. A signed rendering is refused (409 signing_not_allowed)
// unless signedAllowed holds.
func (s *Store) PrepareRender(ctx context.Context, wsID, projectID uuid.UUID, number int64, signed bool) (RenderJob, error) {
	var job RenderJob
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		item, err := scanItem(tx.QueryRow(ctx, itemSelect+`
			WHERE i.workspace_id = $1 AND i.project_id = $2 AND i.number = $3 AND i.deleted_at IS NULL`, wsID, projectID, number))
		if err != nil {
			return err
		}
		var templateID uuid.UUID
		err = tx.QueryRow(ctx, `SELECT template_id FROM document_issues WHERE item_id = $1`, item.ID).Scan(&templateID)
		if errors.Is(err, pgx.ErrNoRows) {
			// A letter of a letterhead (ADR-0111): signed only, and always,
			// when its letterhead signs directly (ADR-0113).
			lt, err := letterTemplateFor(ctx, tx, wsID, item.ID)
			if err != nil {
				return err
			}
			if lt == nil {
				return invalid("number", "the item is not an issued document")
			}
			if signed && !lt.DirectSign {
				return &ConflictError{Code: "signing_not_allowed", Message: "letters are signed by hand"}
			}
			job, err = letterJob(ctx, tx, wsID, *lt, item)
			job.Signed = lt.DirectSign
			return err
		}
		if err != nil {
			return err
		}
		t, err := liveTemplate(ctx, tx, wsID, templateID)
		if err != nil {
			return err
		}
		if signed {
			ok, why, err := signedAllowed(ctx, tx, t, item.ID, item.Status.ID)
			if err != nil {
				return err
			}
			if !ok {
				return &ConflictError{Code: "signing_not_allowed", Message: why}
			}
		}
		ps := t.Placeholders
		if t.OutputName != "" {
			// Stored names were checked when saved; a pattern that no longer parses
			// only falls back to the default name.
			if extra, err := doctemplate.ParseText(t.OutputName); err == nil {
				ps = append(slices.Clone(ps), extra...)
			}
		}
		values, err := documentValues(ctx, tx, wsID, item, ps)
		if err != nil {
			return err
		}
		job = RenderJob{ItemID: item.ID, Template: t, ItemKey: item.Key, Version: item.Version, Signed: signed, Values: values}
		return nil
	})
	return job, err
}

// RecordDocumentPreview audits a signed preview before it is served (no
// record, no preview).
func (s *Store) RecordDocumentPreview(ctx context.Context, wsID, actorID uuid.UUID, job RenderJob, sha256Hex string) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		return appendEvent(ctx, tx, wsID, actorID, "item", job.ItemID, EventDocumentPreviewed, map[string]any{
			"template_id": job.Template.ID, "signed": job.Signed, "version": job.Version, "sha256": sha256Hex,
		})
	})
}

// RecordLetterSheet audits a signed letter sheet (ADR-0115): the letterhead
// the letter is written on carries the signature and the seal, so every copy
// is accounted for like a signed preview.
func (s *Store) RecordLetterSheet(ctx context.Context, wsID, actorID uuid.UUID, job RenderJob, sha256Hex string) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		return appendEvent(ctx, tx, wsID, actorID, "item", job.ItemID, EventDocumentPreviewed, map[string]any{
			"template_id": job.Template.ID, "signed": job.Signed, "version": job.Version, "sha256": sha256Hex, "sheet": true,
		})
	})
}

// AttachRenderedParams register a rendered document as an attachment.
type AttachRenderedParams struct {
	Attachment CreateAttachmentParams
	Job        RenderJob
}

// AttachRendered records the rendered blob on the item if the item is still
// the version it was rendered from (and, for a signed document, still
// allowed to be signed): a change in between would otherwise put stale text
// under a signature.
func (s *Store) AttachRendered(ctx context.Context, p AttachRenderedParams) (Attachment, error) {
	a := p.Attachment
	name, err := text("filename", a.Filename, 1, 255)
	if err != nil {
		return Attachment{}, err
	}
	var out Attachment
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		var itemID, statusID uuid.UUID
		var version int
		err := tx.QueryRow(ctx, `SELECT id, status_id, version FROM items
			WHERE workspace_id = $1 AND project_id = $2 AND number = $3 AND deleted_at IS NULL FOR UPDATE`,
			a.WorkspaceID, a.ProjectID, a.Number).Scan(&itemID, &statusID, &version)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if version != p.Job.Version {
			return &ConflictError{Code: "version_conflict", Message: "the item changed while the document was being made; try again"}
		}
		if p.Job.Signed && p.Job.Letter {
			// A signed letter (ADR-0113): its letterhead must still sign directly.
			var direct bool
			if err := tx.QueryRow(ctx, `SELECT direct_sign AND archived_at IS NULL FROM document_templates WHERE id = $1`,
				p.Job.Template.ID).Scan(&direct); err != nil {
				return err
			}
			if !direct {
				return &ConflictError{Code: "signing_not_allowed", Message: "letters are signed by hand"}
			}
		} else if p.Job.Signed {
			ok, why, err := signedAllowed(ctx, tx, p.Job.Template, itemID, statusID)
			if err != nil {
				return err
			}
			if !ok {
				return &ConflictError{Code: "signing_not_allowed", Message: why}
			}
		} else if err := requireNoPendingApproval(ctx, tx, itemID); err != nil {
			return err
		}
		id, err := insertAttachmentTx(ctx, tx, a, itemID, name)
		if err != nil {
			return err
		}
		if err := appendEvent(ctx, tx, a.WorkspaceID, a.ActorID, "item", itemID, EventDocumentRendered, map[string]any{
			"template_id": p.Job.Template.ID, "signed": p.Job.Signed, "attachment_id": id, "sha256": hex.EncodeToString(a.SHA256),
		}); err != nil {
			return err
		}
		out, err = scanAttachment(tx.QueryRow(ctx, attachmentSelect+` WHERE a.id = $1`, id))
		return err
	})
	return out, err
}

// documentValues formats the item's values the way a document shows them:
// dates as dd.mm.yyyy, choices by label, people by name, yes/no in words.
func documentValues(ctx context.Context, q querier, wsID uuid.UUID, item Item, ps []doctemplate.Placeholder) (map[string]string, error) {
	today, err := workspaceToday(ctx, q, wsID)
	if err != nil {
		return nil, err
	}
	loc, err := workspaceLocation(ctx, q, wsID)
	if err != nil {
		return nil, err
	}
	out := map[string]string{docTitle: item.Title, docKey: item.Key, docToday: today.Format("02.01.2006"),
		docIssued: item.CreatedAt.In(loc).Format("02.01.2006")}
	// The number given at issue, never a new one: a re-render shows the same.
	var docNo *string
	if err := q.QueryRow(ctx, `SELECT doc_number FROM document_issues WHERE item_id = $1`, item.ID).Scan(&docNo); err != nil &&
		!errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if docNo != nil {
		out[docNumber] = *docNo
	}
	var keys []string
	for _, p := range ps {
		if k, ok := strings.CutPrefix(p.Name, "field."); ok {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, fieldSelect+` WHERE workspace_id = $1 AND key = ANY($2)`, wsID, keys)
	if err != nil {
		return nil, err
	}
	defs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (FieldDefinition, error) { return scanField(r) })
	if err != nil {
		return nil, err
	}
	for _, f := range defs {
		v, ok := item.Fields[f.Key]
		if !ok || v == nil {
			continue
		}
		s, err := formatDocValue(ctx, q, wsID, f, v)
		if err != nil {
			return nil, err
		}
		out["field."+f.Key] = s
	}
	return out, nil
}

// workspaceLocation is the workspace's time zone (UTC if it is unknown).
func workspaceLocation(ctx context.Context, q querier, wsID uuid.UUID) (*time.Location, error) {
	var tz string
	if err := q.QueryRow(ctx, `SELECT timezone FROM workspaces WHERE id = $1`, wsID).Scan(&tz); err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.UTC, nil //nolint:nilerr // a stored zone this build does not know: show UTC
	}
	return loc, nil
}

func formatDocValue(ctx context.Context, q querier, wsID uuid.UUID, f FieldDefinition, v any) (string, error) {
	label := func(id string) string {
		for _, c := range f.Options.Choices {
			if c.ID == id {
				return c.Label
			}
		}
		return ""
	}
	switch f.Type {
	case FieldDate:
		s, _ := v.(string)
		if d, err := time.Parse(time.DateOnly, s); err == nil {
			return d.Format("02.01.2006"), nil
		}
		return s, nil
	case FieldDateTime:
		s, _ := v.(string)
		d, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return s, nil
		}
		loc, err := workspaceLocation(ctx, q, wsID)
		if err != nil {
			return "", err
		}
		return d.In(loc).Format("02.01.2006 15:04"), nil
	case FieldBoolean:
		if b, _ := v.(bool); b {
			return "Bəli", nil
		}
		return "Xeyr", nil
	case FieldSelect:
		s, _ := v.(string)
		return label(s), nil
	case FieldMultiSelect:
		arr, _ := v.([]any)
		var labels []string
		for _, x := range arr {
			if s, ok := x.(string); ok && label(s) != "" {
				labels = append(labels, label(s))
			}
		}
		return strings.Join(labels, ", "), nil
	case FieldUser:
		s, _ := v.(string)
		id, err := uuid.Parse(s)
		if err != nil {
			return "", nil
		}
		var name string
		err = q.QueryRow(ctx, `SELECT u.display_name FROM users u JOIN workspace_members m ON m.user_id = u.id
			WHERE m.workspace_id = $1 AND u.id = $2`, wsID, id).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return name, err
	case FieldMoney:
		m, _ := v.(map[string]any)
		amount, _ := m["amount"].(string)
		currency, _ := m["currency"].(string)
		return strings.TrimSpace(amount + " " + currency), nil
	}
	switch x := v.(type) {
	case string:
		return x, nil
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), nil
	case json.Number:
		return x.String(), nil
	case bool:
		if x {
			return "Bəli", nil
		}
		return "Xeyr", nil
	}
	return fmt.Sprint(v), nil
}

// ---------------------------------------------------------------------------
// What the item panel shows
// ---------------------------------------------------------------------------

// DocumentRef is an issued document item as a list entry.
type DocumentRef struct {
	Key       string    `json:"key"`
	Title     string    `json:"title"`
	Status    Status    `json:"status"`
	Start     *string   `json:"start"`
	End       *string   `json:"end"`
	CreatedAt time.Time `json:"created_at"`
	// SignedAllowed: the signed document can be exported now (ADR-0095).
	SignedAllowed bool `json:"signed_allowed"`
	// Holder: the number of the holder sub-item (a driver) of the source
	// item; nil when the source itself holds it (ADR-0099).
	Holder *int64 `json:"holder"`
	// DocNumber: the number given at issue ("ETL-7"), nil if not numbered.
	DocNumber *string  `json:"doc_number"`
	IssuedBy  IssuedBy `json:"issued_by"`

	itemID, statusID, templateID uuid.UUID
}

// IssuedBy says how a document came to be (ADR-0147): by a rule
// (Auto, the rule's name, and the person whose change set it off, such as
// the payment tick) or by hand (User).
type IssuedBy struct {
	Auto    bool    `json:"auto"`
	User    *string `json:"user"`    // the person who issued it by hand
	Rule    *string `json:"rule"`    // the rule that issued it
	Trigger *string `json:"trigger"` // the person whose change ran the rule
}

// issuedBySQL reads IssuedBy of the document item `i`: four columns
// (auto, user, rule, trigger). Auto and user come from the creation event
// (no actor: the system), the rule from document_issues.issued_rule, the
// trigger from the payment event the document was issued for (ADR-0135).
const issuedBySQL = `(SELECT ce.actor_id IS NULL FROM events ce WHERE ce.entity_id = i.id AND ce.action = 'item.created' ORDER BY ce.id LIMIT 1),
	(SELECT u.display_name FROM events ce JOIN users u ON u.id = ce.actor_id WHERE ce.entity_id = i.id AND ce.action = 'item.created' ORDER BY ce.id LIMIT 1),
	(SELECT ir.issued_rule FROM document_issues ir WHERE ir.item_id = i.id),
	(SELECT u.display_name FROM events ce JOIN events te ON te.id = (ce.payload ->> 'payment_event')::bigint JOIN users u ON u.id = te.actor_id
		WHERE ce.entity_id = i.id AND ce.action = 'item.created' ORDER BY ce.id LIMIT 1)`

func scanIssuedBy(auto *bool, b *IssuedBy) {
	b.Auto = auto != nil && *auto
	if !b.Auto {
		b.Rule, b.Trigger = nil, nil
	}
}

// IssuableTemplate is a template the item can issue documents with.
type IssuableTemplate struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	Project       string    `json:"project"`
	HolderType    string    `json:"holder_type"`     // item type name of holders, "" when none
	HolderTypeKey string    `json:"holder_type_key"` // for adding a holder as a subtask
	// HolderFormFields: the holder fields the documents print, which the
	// add-holder form asks for (with the type's required ones); a copied
	// field the documents do not show (a driver's phone) is not asked.
	HolderFormFields []string `json:"holder_form_fields"`
	// Start is the first day a document issued now gets and Months the
	// source's validity (ADR-0134), for the issue dialog's calendar; nil
	// when the template keeps no period.
	Start  *string `json:"start"`
	Months *int    `json:"months"`
	// Unpaid: the overdue installment that holds a document back (ADR-0136),
	// nil when it may be issued.
	Unpaid *UnpaidInstallment `json:"unpaid"`
	// PaymentDay: the installment due today (ADR-0142); the rule renews the
	// documents once it is paid, and the button is off for the day.
	PaymentDay *string `json:"payment_day"`
}

// UnpaidInstallment is an overdue, unpaid installment (ADR-0136).
type UnpaidInstallment struct {
	Key string `json:"key"`
	Due string `json:"due"`
}

// printedHolderFields is the part of a template's holder fields that its
// file or output name shows as {{field.<key>}}.
func printedHolderFields(holderFields []string, ps []doctemplate.Placeholder, outputName string) []string {
	if outputName != "" {
		if extra, err := doctemplate.ParseText(outputName); err == nil {
			ps = append(slices.Clone(ps), extra...)
		}
	}
	out := []string{}
	for _, k := range holderFields {
		if slices.ContainsFunc(ps, func(p doctemplate.Placeholder) bool { return p.Name == "field."+k }) {
			out = append(out, k)
		}
	}
	return out
}

// HolderOption is a subtask that can hold a document.
type HolderOption struct {
	Number  int64  `json:"number"`
	Key     string `json:"key"`
	Title   string `json:"title"`
	Status  Status `json:"status"`
	Version int64  `json:"version"`
}

// IssuedInfo describes an issued document item.
type IssuedInfo struct {
	TemplateID  uuid.UUID `json:"template_id"`
	Template    string    `json:"template"`
	Archived    bool      `json:"archived"`
	Source      *string   `json:"source"`       // key, nil when deleted
	Holder      *string   `json:"holder"`       // key, nil: the source holds it
	RenewedFrom *string   `json:"renewed_from"` // key
	RenewedBy   *string   `json:"renewed_by"`   // key of the renewal, if any
	Signatures  int       `json:"signatures"`
	// UploadedStatusID: the status to move to after the signed PDF upload.
	UploadedStatusID *uuid.UUID `json:"uploaded_status_id"`
	SignedAllowed    bool       `json:"signed_allowed"`
	SignedBlocking   string     `json:"signed_blocking,omitempty"`
	DocNumber        *string    `json:"doc_number"`
	IssuedBy         IssuedBy   `json:"issued_by"`
}

// DocumentInfo is the documents panel of an item: what it can issue (a
// source item) and what it is (an issued document).
type DocumentInfo struct {
	Templates []IssuableTemplate `json:"templates"`
	Holders   []HolderOption     `json:"holders"`
	Issued    []DocumentRef      `json:"issued"`
	Document  *IssuedInfo        `json:"document"`
	// Sources are the items of another project this item issues documents
	// for through an issue_document rule with a match field (a monthly
	// report's lease, ADR-0109), in projects the viewer sees.
	Sources []DocumentSource `json:"sources"`
	// PDFEnabled: the server converts documents to PDF (set by the handler).
	PDFEnabled bool `json:"pdf_enabled"`
	// Letter: the item is a letter of this letterhead (ADR-0111).
	Letter *LetterBlank `json:"letter"`
}

// DocumentSource is a source item another item issues documents for.
type DocumentSource struct {
	Key     string `json:"key"`
	Project string `json:"project"`
	Number  int64  `json:"number"`
	Title   string `json:"title"`
}

// maxDocumentSources bounds the sources listed on one item (as many as one
// rule issues for, maxAutoSources).
const maxDocumentSources = maxAutoSources

// HolderType is an item type whose sub-items hold documents of a template
// issued from a project (a lease's drivers).
type HolderType struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// FormFields are the holder fields some template prints: what the
	// holder form asks besides the type's required fields (ADR-0101).
	FormFields []string `json:"form_fields"`
}

// DocumentHolderTypes lists the holder types of the active templates issuing
// from a project into a project the viewer sees (ADR-0099).
func (s *Store) DocumentHolderTypes(ctx context.Context, wsID, projectID uuid.UUID, v Viewer) ([]HolderType, error) {
	admin := v.Role == RoleAdmin || v.Role == RoleOwner
	rows, err := s.pool.Query(ctx, `SELECT ht.key, ht.name, t.holder_fields, t.placeholders, t.output_name
		FROM document_templates t
		JOIN projects p ON p.id = t.project_id
		JOIN item_types ht ON ht.workspace_id = t.workspace_id AND ht.key = t.holder_type_key AND ht.archived_at IS NULL
		WHERE t.workspace_id = $1 AND t.source_project_id = $5 AND t.archived_at IS NULL AND t.holder_type_key <> ''
		AND (p.visibility = 'workspace' OR $3 OR EXISTS (SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = $2))
		AND ($4::uuid[] IS NULL OR p.id = ANY($4))
		ORDER BY ht.key, t.id`, wsID, v.UserID, admin, v.AllowedProjects, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HolderType{}
	for rows.Next() {
		var key, name, outputName string
		var holderFields []string
		var ps []doctemplate.Placeholder
		if err := rows.Scan(&key, &name, &holderFields, &ps, &outputName); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].Key != key {
			out = append(out, HolderType{Key: key, Name: name, FormFields: []string{}})
		}
		ht := &out[len(out)-1]
		for _, f := range printedHolderFields(holderFields, ps, outputName) {
			if !slices.Contains(ht.FormFields, f) {
				ht.FormFields = append(ht.FormFields, f)
			}
		}
	}
	return out, rows.Err()
}

// documentSources lists the items an issue_document rule of this item's
// project issues documents for by a match field (ADR-0109): the rule is
// limited to the project by a "project eq" condition, and the source item
// shares the match field's value. Only enabled rules and live templates
// count, and only source projects the viewer sees.
func documentSources(ctx context.Context, tx pgx.Tx, wsID, itemID uuid.UUID, projectKey string, fields json.RawMessage, v Viewer) ([]DocumentSource, error) {
	admin := v.Role == RoleAdmin || v.Role == RoleOwner
	rows, err := tx.Query(ctx, `SELECT DISTINCT a ->> 'match', t.source_project_id
		FROM automation_rules r
		CROSS JOIN LATERAL jsonb_array_elements(r.actions) a
		JOIN document_templates t ON t.workspace_id = r.workspace_id AND t.id::text = a ->> 'template_id'
		WHERE r.workspace_id = $1 AND r.is_enabled AND a ->> 'type' = 'issue_document'
		  AND COALESCE(a ->> 'match', '') <> '' AND t.archived_at IS NULL AND t.source_project_id IS NOT NULL
		  AND r.conditions @> jsonb_build_array(jsonb_build_object('field', 'project', 'op', 'eq', 'value', $2::text))`,
		wsID, projectKey)
	if err != nil {
		return nil, err
	}
	type pair struct {
		match   string
		project uuid.UUID
	}
	pairs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (pair, error) {
		var p pair
		return p, r.Scan(&p.match, &p.project)
	})
	if err != nil {
		return nil, err
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(fields, &values); err != nil {
		return nil, err
	}
	out := []DocumentSource{}
	for _, p := range pairs {
		raw, ok := values[p.match]
		if !ok || string(raw) == "null" || string(raw) == `""` {
			continue
		}
		rows, err := tx.Query(ctx, `SELECT p.key || '-' || i.number, p.key, i.number, i.title FROM items i JOIN projects p ON p.id = i.project_id
			WHERE i.workspace_id = $1 AND i.project_id = $2 AND i.deleted_at IS NULL AND i.parent_id IS NULL AND i.id <> $3
			  AND i.fields @> jsonb_build_object($4::text, $5::jsonb)
			  AND (p.visibility = 'workspace' OR $7 OR EXISTS (SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = $6))
			  AND ($8::uuid[] IS NULL OR p.id = ANY($8))
			ORDER BY i.number LIMIT $9`, wsID, p.project, itemID, p.match, string(raw), v.UserID, admin, v.AllowedProjects, maxDocumentSources)
		if err != nil {
			return nil, err
		}
		found, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (DocumentSource, error) {
			var s DocumentSource
			return s, r.Scan(&s.Key, &s.Project, &s.Number, &s.Title)
		})
		if err != nil {
			return nil, err
		}
		for _, s := range found {
			if !slices.ContainsFunc(out, func(o DocumentSource) bool { return o.Key == s.Key }) && len(out) < maxDocumentSources {
				out = append(out, s)
			}
		}
	}
	return out, nil
}

// DocumentInfo returns the documents panel of an item for a viewer.
func (s *Store) DocumentInfo(ctx context.Context, wsID, projectID uuid.UUID, number int64, v Viewer) (DocumentInfo, error) {
	info := DocumentInfo{Templates: []IssuableTemplate{}, Holders: []HolderOption{}, Issued: []DocumentRef{}, Sources: []DocumentSource{}}
	admin := v.Role == RoleAdmin || v.Role == RoleOwner
	// visible restricts an items i / projects p row to projects the viewer
	// sees; $2 user, $3 admin, $4 allowed projects (a service token's).
	const visible = `
		AND (p.visibility = 'workspace' OR $3 OR EXISTS (SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = $2))
		AND ($4::uuid[] IS NULL OR p.id = ANY($4))`
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var itemID, statusID uuid.UUID
		var parentID *uuid.UUID
		var projectKey string
		var fields json.RawMessage
		err := tx.QueryRow(ctx, `SELECT i.id, i.status_id, i.parent_id, p.key, i.fields FROM items i JOIN projects p ON p.id = i.project_id
			WHERE i.workspace_id = $1 AND i.project_id = $2 AND i.number = $3 AND i.deleted_at IS NULL`,
			wsID, projectID, number).Scan(&itemID, &statusID, &parentID, &projectKey, &fields)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if parentID == nil {
			if info.Sources, err = documentSources(ctx, tx, wsID, itemID, projectKey, fields, v); err != nil {
				return err
			}
		}
		lt, err := letterTemplateFor(ctx, tx, wsID, itemID)
		if err != nil {
			return err
		}
		if lt != nil {
			info.Letter = &LetterBlank{TemplateID: lt.ID, Name: lt.Name, TypeKey: lt.TypeKey, NumberField: lt.Letter.NumberField}
		}
		// Templates issuing from this project into a project the viewer sees.
		rows, err := tx.Query(ctx, `SELECT t.id, t.name, p.key, t.holder_type_key, COALESCE(ht.name, ''),
				t.holder_fields, t.placeholders, t.output_name
			FROM document_templates t
			JOIN projects p ON p.id = t.project_id
			LEFT JOIN item_types ht ON ht.workspace_id = t.workspace_id AND ht.key = NULLIF(t.holder_type_key, '')
			WHERE t.workspace_id = $1 AND t.source_project_id = $5 AND t.archived_at IS NULL`+visible+`
			ORDER BY t.name`, wsID, v.UserID, admin, v.AllowedProjects, projectID)
		if err != nil {
			return err
		}
		if info.Templates, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (IssuableTemplate, error) {
			var it IssuableTemplate
			var holderFields []string
			var ps []doctemplate.Placeholder
			var outputName string
			if err := r.Scan(&it.ID, &it.Name, &it.Project, &it.HolderTypeKey, &it.HolderType, &holderFields, &ps, &outputName); err != nil {
				return it, err
			}
			it.HolderFormFields = printedHolderFields(holderFields, ps, outputName)
			return it, nil
		}); err != nil {
			return err
		}
		info.Templates = nonNilSlice(info.Templates)
		if err := issuePeriods(ctx, tx, wsID, itemID, fields, info.Templates); err != nil {
			return err
		}
		var holderTypes []string
		for _, it := range info.Templates {
			if it.HolderTypeKey != "" && !slices.Contains(holderTypes, it.HolderTypeKey) {
				holderTypes = append(holderTypes, it.HolderTypeKey)
			}
		}
		if len(holderTypes) > 0 {
			rows, err := tx.Query(ctx, `SELECT i.number, p.key || '-' || i.number, i.title, s.id, s.name, s.category, i.version FROM items i
				JOIN item_types t ON t.id = i.item_type_id JOIN projects p ON p.id = i.project_id JOIN statuses s ON s.id = i.status_id
				WHERE i.parent_id = $1 AND i.deleted_at IS NULL AND t.workspace_id = $3 AND t.key = ANY($2) ORDER BY i.number`, itemID, holderTypes, wsID)
			if err != nil {
				return err
			}
			if info.Holders, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (HolderOption, error) {
				var h HolderOption
				return h, r.Scan(&h.Number, &h.Key, &h.Title, &h.Status.ID, &h.Status.Name, &h.Status.Category, &h.Version)
			}); err != nil {
				return err
			}
		}
		// Documents issued from this item, in projects the viewer sees.
		rows, err = tx.Query(ctx, `SELECT p.key || '-' || i.number, i.title, s.id, s.name, s.category,
				i.fields ->> NULLIF(t.start_field, ''), i.fields ->> NULLIF(t.end_field, ''), i.created_at, i.id, t.id,
				(SELECT h.number FROM items h WHERE h.id = d.holder_item_id AND h.parent_id = d.source_item_id), d.doc_number,
				`+issuedBySQL+`
			FROM document_issues d
			JOIN document_templates t ON t.id = d.template_id
			JOIN items i ON i.id = d.item_id AND i.deleted_at IS NULL
			JOIN projects p ON p.id = i.project_id
			JOIN statuses s ON s.id = i.status_id
			WHERE d.source_item_id = $1`+visible+`
			  AND ($3 OR NOT (p.strict_cancel AND s.category = 'canceled'))
			ORDER BY i.created_at DESC LIMIT 100`, itemID, v.UserID, admin, v.AllowedProjects)
		if err != nil {
			return err
		}
		if info.Issued, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (DocumentRef, error) {
			var d DocumentRef
			var auto *bool
			err := r.Scan(&d.Key, &d.Title, &d.Status.ID, &d.Status.Name, &d.Status.Category, &d.Start, &d.End, &d.CreatedAt, &d.itemID, &d.templateID, &d.Holder, &d.DocNumber,
				&auto, &d.IssuedBy.User, &d.IssuedBy.Rule, &d.IssuedBy.Trigger)
			scanIssuedBy(auto, &d.IssuedBy)
			d.statusID = d.Status.ID
			return d, err
		}); err != nil {
			return err
		}
		// Which of them can be exported signed: only those in a signed
		// status are checked in full (approvals), the rest are not.
		templates := map[uuid.UUID]*DocumentTemplate{}
		for i := range info.Issued {
			d := &info.Issued[i]
			t, ok := templates[d.templateID]
			if !ok {
				lt, err := scanTemplate(tx.QueryRow(ctx, templateSelect+` WHERE t.id = $1`, d.templateID))
				if err != nil {
					return err
				}
				t = &lt
				templates[d.templateID] = t
			}
			if t.Archived || !slices.Contains(t.SignedStatusIDs, d.statusID) {
				continue
			}
			if d.SignedAllowed, _, err = signedAllowed(ctx, tx, *t, d.itemID, d.statusID); err != nil {
				return err
			}
		}
		// This item as an issued document.
		// The related items' keys only when the viewer sees their project
		// (the source is usually in another, possibly private, project).
		var templateID uuid.UUID
		var doc IssuedInfo
		var auto *bool
		err = tx.QueryRow(ctx, `SELECT d.template_id,
				(SELECT p.key || '-' || i.number FROM items i JOIN projects p ON p.id = i.project_id WHERE i.id = d.source_item_id AND i.deleted_at IS NULL`+visible+`),
				(SELECT p.key || '-' || i.number FROM items i JOIN projects p ON p.id = i.project_id WHERE i.id = d.holder_item_id AND i.deleted_at IS NULL`+visible+`),
				(SELECT p.key || '-' || i.number FROM items i JOIN projects p ON p.id = i.project_id WHERE i.id = d.renewed_from AND i.deleted_at IS NULL`+visible+`),
				(SELECT p.key || '-' || i.number FROM document_issues n JOIN items i ON i.id = n.item_id JOIN projects p ON p.id = i.project_id
					WHERE n.renewed_from = d.item_id AND i.deleted_at IS NULL`+visible+` LIMIT 1),
				d.doc_number, `+issuedBySQL+`
			FROM document_issues d JOIN items i ON i.id = d.item_id WHERE d.item_id = $1`, itemID, v.UserID, admin, v.AllowedProjects).
			Scan(&templateID, &doc.Source, &doc.Holder, &doc.RenewedFrom, &doc.RenewedBy, &doc.DocNumber, &auto, &doc.IssuedBy.User, &doc.IssuedBy.Rule, &doc.IssuedBy.Trigger)
		scanIssuedBy(auto, &doc.IssuedBy)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		t, err := scanTemplate(tx.QueryRow(ctx, templateSelect+` WHERE t.id = $1`, templateID))
		if err != nil {
			return err
		}
		doc.TemplateID, doc.Template, doc.Archived, doc.Signatures = t.ID, t.Name, t.Archived, t.Signatures
		doc.UploadedStatusID = t.UploadedStatusID
		if !t.Archived {
			if doc.SignedAllowed, doc.SignedBlocking, err = signedAllowed(ctx, tx, t, itemID, statusID); err != nil {
				return err
			}
		}
		info.Document = &doc
		return nil
	})
	return info, err
}

// issuePeriods fills the start and months of the templates that keep a
// period, as IssueDocument would date a document of the item now.
func issuePeriods(ctx context.Context, tx pgx.Tx, wsID, itemID uuid.UUID, fields json.RawMessage, ts []IssuableTemplate) error {
	if len(ts) == 0 {
		return nil
	}
	src := issueSource{id: itemID}
	if err := json.Unmarshal(fields, &src.fields); err != nil {
		return err
	}
	today, err := workspaceToday(ctx, tx, wsID)
	if err != nil {
		return err
	}
	for i := range ts {
		t, err := liveTemplate(ctx, tx, wsID, ts[i].ID)
		if err != nil {
			return err
		}
		key, due, owes, err := unpaidInstallment(ctx, tx, wsID, t, src, today)
		if err != nil {
			return err
		}
		if owes {
			ts[i].Unpaid = &UnpaidInstallment{Key: key, Due: due.Format(time.DateOnly)}
		}
		if key, ok, err := paymentDueToday(ctx, tx, wsID, t, src, today); err != nil {
			return err
		} else if ok {
			ts[i].PaymentDay = &key
		}
		months, ok, err := sourceMonths(ctx, tx, wsID, t, src.fields)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		start, err := ruleStartDay(ctx, tx, wsID, t, src, today)
		if err != nil {
			return err
		}
		day := start.Format(time.DateOnly)
		ts[i].Start, ts[i].Months = &day, &months
	}
	return nil
}
