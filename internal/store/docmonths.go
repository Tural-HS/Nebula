package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Per-source validity of issued documents (ADR-0134): a template's
// months_field names a field of the source item (a lease's "Etibarnamə
// müddəti") that says how many months each of its documents runs. A number
// field holds the months; a select field's choice labels start with them
// ("1 ay", "3 ay", "12 ay"). An empty or unreadable value falls back to the
// template's valid_months.

// maxValidMonths bounds a document's validity, as valid_months does.
const maxValidMonths = 120

// labelMonths reads the whole number a choice label starts with ("3 ay" →
// 3); ok is false when it does not start with 1–120 followed by a
// non-digit or the end.
func labelMonths(label string) (int, bool) {
	label = strings.TrimSpace(label)
	end := strings.IndexFunc(label, func(r rune) bool { return !unicode.IsDigit(r) })
	if end == -1 {
		end = len(label)
	}
	if end == 0 || end > 3 {
		return 0, false
	}
	n, err := strconv.Atoi(label[:end])
	if err != nil || n < 1 || n > maxValidMonths {
		return 0, false
	}
	return n, true
}

// validateMonthsField checks a template's months_field: an active number
// field, or an active select field whose every live choice starts with a
// number of months. Returns the trimmed key ("" = none).
func validateMonthsField(ctx context.Context, q querier, wsID uuid.UUID, key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", nil
	}
	if !fieldKeyRe.MatchString(key) {
		return "", invalid("months_field", "must be a field key")
	}
	f, err := scanField(q.QueryRow(ctx, fieldSelect+` WHERE workspace_id = $1 AND key = $2`, wsID, key))
	if errors.Is(err, ErrNotFound) {
		return "", invalid("months_field", "unknown field")
	}
	if err != nil {
		return "", err
	}
	if f.Archived {
		return "", invalid("months_field", "the field is archived")
	}
	switch f.Type {
	case FieldNumber:
	case FieldSelect:
		live := 0
		for _, c := range f.Options.Choices {
			if c.Archived {
				continue
			}
			live++
			if _, ok := labelMonths(c.Label); !ok {
				return "", invalid("months_field", "choice %q does not start with a number of months (1–%d)", c.Label, maxValidMonths)
			}
		}
		if live == 0 {
			return "", invalid("months_field", "the field has no choices")
		}
	default:
		return "", invalid("months_field", "must be a number or select field")
	}
	return key, nil
}

// sourceMonths is how many months a document of the template issued for
// the source runs: the source's months field, else valid_months. ok is
// false when the template keeps no period.
func sourceMonths(ctx context.Context, q querier, wsID uuid.UUID, t DocumentTemplate, fields map[string]any) (int, bool, error) {
	if t.ValidMonths == nil {
		return 0, false, nil
	}
	months := *t.ValidMonths
	if t.MonthsField == "" {
		return months, true, nil
	}
	switch v := fields[t.MonthsField].(type) {
	case float64:
		if v >= 1 && v <= maxValidMonths && v == float64(int(v)) {
			months = int(v)
		}
	case string:
		if v == "" {
			break
		}
		var label string
		err := q.QueryRow(ctx, `SELECT c->>'label' FROM field_definitions f, jsonb_array_elements(f.options->'choices') c
			WHERE f.workspace_id = $1 AND f.key = $2 AND f.field_type = $3 AND c->>'id' = $4`,
			wsID, t.MonthsField, FieldSelect, v).Scan(&label)
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		if err != nil {
			return 0, false, err
		}
		if n, ok := labelMonths(label); ok {
			months = n
		}
	}
	return months, true, nil
}

// seriesEnd is the latest end date among the live, not cancelled documents
// of a series (template, source, holder); nil when there is none with a
// readable end date.
func seriesEnd(ctx context.Context, q querier, wsID uuid.UUID, t DocumentTemplate, srcID uuid.UUID, holderID *uuid.UUID) (*time.Time, error) {
	if t.EndField == "" {
		return nil, nil //nolint:nilnil // the template keeps no period
	}
	var end *time.Time
	err := q.QueryRow(ctx, `SELECT max((i.fields->>$5)::date) FROM document_issues d
		JOIN items i ON i.id = d.item_id JOIN statuses st ON st.id = i.status_id
		WHERE d.workspace_id = $1 AND d.template_id = $2 AND d.source_item_id = $3
		  AND d.holder_item_id IS NOT DISTINCT FROM $4
		  AND i.deleted_at IS NULL AND st.category <> 'canceled'
		  AND jsonb_typeof(i.fields->$5) = 'string' AND (i.fields->>$5) ~ '^\d{4}-\d{2}-\d{2}$'`,
		wsID, t.ID, srcID, holderID, t.EndField).Scan(&end)
	if err != nil || end == nil {
		return nil, err
	}
	d := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)
	return &d, nil
}
