package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Guards of issued documents (ADR-0136).
//
//   - Payment first: a person cannot issue (or renew) a document of a
//     template that a payment rule issues (an enabled issue_document rule
//     with match and start_on, e.g. "MAH: paid → power of attorney") while
//     the source has an installment whose due date has passed and which is
//     not marked paid. The rule issues it once the installment is paid. A
//     new contract (no installment due yet) is not held back.
//   - The period of an issued document (the template's start and end
//     fields) is fixed once issued: only a workspace admin may correct it,
//     and only on the day the document was issued.

// unpaidInstallment is the earliest overdue, unpaid installment of src for
// the payment rules of t: its key ("MAH-52") and due date. ok is false when
// there is none.
func unpaidInstallment(ctx context.Context, q querier, wsID uuid.UUID, t DocumentTemplate, src issueSource, today time.Time) (key string, due time.Time, ok bool, err error) {
	// The payment project is the rule's "project is" condition: an
	// installment is an item of that project sharing the match value.
	rows, err := q.Query(ctx, `SELECT DISTINCT a->>'match', a->>'start_on', c->>'value'
		FROM automation_rules r, jsonb_array_elements(r.actions) a, jsonb_array_elements(r.conditions) c
		WHERE r.workspace_id = $1 AND r.is_enabled AND a->>'type' = $2 AND a->>'template_id' = $3
		  AND coalesce(a->>'match', '') <> '' AND coalesce(a->>'start_on', '') <> ''
		  AND c->>'field' = 'project' AND c->>'op' = 'eq' AND jsonb_typeof(c->'value') = 'string'`,
		wsID, ActionIssueDocument, t.ID.String())
	if err != nil {
		return "", time.Time{}, false, err
	}
	type rule struct{ match, startOn, project string }
	rules, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (rule, error) {
		var x rule
		err := r.Scan(&x.match, &x.startOn, &x.project)
		return x, err
	})
	if err != nil {
		return "", time.Time{}, false, err
	}
	for _, r := range rules {
		if !fieldKeyRe.MatchString(r.match) || !fieldKeyRe.MatchString(r.startOn) {
			continue // saved rules were validated; never build on anything else
		}
		v, has := src.fields[r.match]
		if !has || v == nil || v == "" {
			continue
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return "", time.Time{}, false, err
		}
		var k string
		var d time.Time
		err = q.QueryRow(ctx, `SELECT p.key || '-' || i.number, i.due_date
			FROM items i JOIN projects p ON p.id = i.project_id JOIN statuses s ON s.id = i.status_id
			WHERE i.workspace_id = $1 AND p.key = $2 AND i.id <> $3 AND i.deleted_at IS NULL AND i.passive_at IS NULL
			  AND i.fields @> jsonb_build_object($4::text, $5::jsonb)
			  AND i.due_date < $6::date AND coalesce(i.fields->$7, 'false'::jsonb) <> 'true'::jsonb
			  AND s.category NOT IN ('done', 'canceled')
			ORDER BY i.due_date, i.number LIMIT 1`,
			wsID, r.project, src.id, r.match, string(raw), today, r.startOn).Scan(&k, &d)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return "", time.Time{}, false, err
		}
		if !ok || d.Before(due) {
			key, due, ok = k, d, true
		}
	}
	return key, due, ok, nil
}

// paymentDueToday is the source's installment due today under an exclusive
// payment rule of t (ADR-0142): an enabled issue_document rule for t with
// exclusive, a match field and a "project is" condition, and an item of
// that project with the source's match value and today's due date. On that
// day the rule renews the documents of the customer and the drivers once
// the payment is done; nobody issues them by hand.
func paymentDueToday(ctx context.Context, q querier, wsID uuid.UUID, t DocumentTemplate, src issueSource, today time.Time) (key string, ok bool, err error) {
	rows, err := q.Query(ctx, `SELECT DISTINCT a->>'match', c->>'value'
		FROM automation_rules r, jsonb_array_elements(r.actions) a, jsonb_array_elements(r.conditions) c
		WHERE r.workspace_id = $1 AND r.is_enabled AND a->>'type' = $2 AND a->>'template_id' = $3
		  AND a->'exclusive' = 'true'::jsonb AND coalesce(a->>'match', '') <> ''
		  AND c->>'field' = 'project' AND c->>'op' = 'eq' AND jsonb_typeof(c->'value') = 'string'`,
		wsID, ActionIssueDocument, t.ID.String())
	if err != nil {
		return "", false, err
	}
	type rule struct{ match, project string }
	rules, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (rule, error) {
		var x rule
		err := r.Scan(&x.match, &x.project)
		return x, err
	})
	if err != nil {
		return "", false, err
	}
	for _, r := range rules {
		if !fieldKeyRe.MatchString(r.match) {
			continue
		}
		v, has := src.fields[r.match]
		if !has || v == nil || v == "" {
			continue
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return "", false, err
		}
		var k string
		err = q.QueryRow(ctx, `SELECT p.key || '-' || i.number FROM items i JOIN projects p ON p.id = i.project_id
			WHERE i.workspace_id = $1 AND p.key = $2 AND i.id <> $3 AND i.deleted_at IS NULL AND i.passive_at IS NULL
			  AND i.fields @> jsonb_build_object($4::text, $5::jsonb) AND i.due_date = $6::date
			ORDER BY i.number LIMIT 1`, wsID, r.project, src.id, r.match, string(raw), today).Scan(&k)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return "", false, err
		}
		return k, true, nil
	}
	return "", false, nil
}

// requireNotPaymentDay refuses a person's issue or renewal, for the
// customer and the drivers alike, on the source's payment day (ADR-0142).
func requireNotPaymentDay(ctx context.Context, q querier, wsID uuid.UUID, t DocumentTemplate, src issueSource, today time.Time) error {
	key, ok, err := paymentDueToday(ctx, q, wsID, t, src, today)
	if err != nil || !ok {
		return err
	}
	return &ConflictError{Code: "document_payment_day", Message: fmt.Sprintf(
		"today is the payment day (%s): the documents are renewed automatically once the payment is done", key)}
}

// requirePaid refuses a person's issue while the source owes a payment.
func requirePaid(ctx context.Context, q querier, wsID uuid.UUID, t DocumentTemplate, src issueSource, today time.Time) error {
	key, due, ok, err := unpaidInstallment(ctx, q, wsID, t, src, today)
	if err != nil || !ok {
		return err
	}
	return &ConflictError{Code: "document_unpaid", Message: fmt.Sprintf(
		"%s (due %s) is not paid; the document is issued automatically once it is marked paid", key, due.Format("02.01.2006"))}
}

// checkDocumentPeriod guards a person's change of an issued document's
// period fields: an admin, on the day of issue, and the end after the start.
func checkDocumentPeriod(ctx context.Context, q querier, itemID uuid.UUID, admin bool, changes map[string]any, fields map[string]any) error {
	var startField, endField string
	var issuedToday bool
	err := q.QueryRow(ctx, `SELECT t.start_field, t.end_field,
			(d.created_at AT TIME ZONE w.timezone)::date = (now() AT TIME ZONE w.timezone)::date
		FROM document_issues d JOIN document_templates t ON t.id = d.template_id JOIN workspaces w ON w.id = d.workspace_id
		WHERE d.item_id = $1 AND t.valid_months IS NOT NULL`, itemID).Scan(&startField, &endField, &issuedToday)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // not a document with a period
	}
	if err != nil {
		return err
	}
	_, s := changes["fields."+startField]
	_, e := changes["fields."+endField]
	if !s && !e {
		return nil
	}
	if !admin {
		return &ConflictError{Code: "document_period_admin",
			Message: "only a workspace admin can change the period of an issued document"}
	}
	if !issuedToday {
		return &ConflictError{Code: "document_period_locked",
			Message: "the period of an issued document can be changed only on the day it was issued"}
	}
	start, okS := dateField(fields, startField)
	end, okE := dateField(fields, endField)
	if !okS || !okE {
		return invalid("fields."+endField, "an issued document needs both its start and end date")
	}
	if !end.After(start) {
		return invalid("fields."+endField, "must be after the start date %s", start.Format("02.01.2006"))
	}
	if end.After(addMonths(start, maxValidMonths)) {
		return invalid("fields."+endField, "must be at most %d months after the start date", maxValidMonths)
	}
	return nil
}

func dateField(fields map[string]any, key string) (time.Time, bool) {
	v, ok := fields[key].(string)
	if !ok {
		return time.Time{}, false
	}
	d, err := time.Parse(time.DateOnly, v)
	return d, err == nil
}

// requireSourceOpen refuses a person's issue or renewal of a rule-issued
// document (a template of an exclusive issue_document rule) for a closed
// source (ADR-0144): a lease that is done or canceled gets no power of
// attorney, for the customer or the drivers.
func requireSourceOpen(ctx context.Context, q querier, wsID uuid.UUID, t DocumentTemplate, src issueSource) error {
	var closed bool
	err := q.QueryRow(ctx, `SELECT s.category IN ('done', 'canceled') FROM items i JOIN statuses s ON s.id = i.status_id WHERE i.id = $1`,
		src.id).Scan(&closed)
	if err != nil || !closed {
		return err
	}
	var ruled bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM automation_rules r, jsonb_array_elements(r.actions) a
		WHERE r.workspace_id = $1 AND r.is_enabled AND a->>'type' = $2 AND a->>'template_id' = $3
		  AND a->'exclusive' = 'true'::jsonb)`, wsID, ActionIssueDocument, t.ID.String()).Scan(&ruled); err != nil || !ruled {
		return err
	}
	return &ConflictError{Code: "document_source_closed",
		Message: "the contract is closed: no power of attorney is issued for it"}
}
