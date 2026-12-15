package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Tural-HS/Nebula/internal/opt"
)

// renewedFromKey is the extra payload key of the item.created event of a
// renewal (ADR-0073): the ID of the item it renews.
const renewedFromKey = "renewed_from"

// maxRenewalsPerRun bounds one scheduler run.
const maxRenewalsPerRun = 100

// RenewDoneItems renews the items whose renewal status was set to Done
// (ADR-0073): for every reminder rule with renew_from, each live item that
// is not canceled, whose status field is the rule's Done choice, whose
// period has valid dates and that was not renewed yet gets a successor in
// the same project. Returns the number of new items.
func (s *Store) RenewDoneItems(ctx context.Context) (int, error) {
	ctx = withSystem(ctx)
	rows, err := s.pool.Query(ctx, `
		SELECT i.id, i.workspace_id, i.project_id, rule->>'field', rule->>'renew_from', rule->>'status_field',
			COALESCE(rule->'renew_clear', '[]')
		FROM project_rules r
		JOIN projects p ON p.id = r.project_id AND p.archived_at IS NULL
		JOIN workspaces w ON w.id = r.workspace_id AND w.archived_at IS NULL
		CROSS JOIN LATERAL jsonb_array_elements(r.reminders) AS rule
		JOIN items i ON i.workspace_id = r.workspace_id AND i.project_id = r.project_id AND i.deleted_at IS NULL
			AND i.passive_at IS NULL -- ADR-0131
		JOIN statuses st ON st.id = i.status_id AND st.category <> 'canceled'
		WHERE COALESCE(rule->>'renew_from', '') <> '' AND COALESCE(rule->>'done', '') <> ''
		  AND i.fields->>(rule->>'status_field') = rule->>'done'
		  AND (i.fields->>(rule->>'field')) ~ '^\d{4}-\d{2}-\d{2}$'
		  AND NOT EXISTS (SELECT 1 FROM date_renewals d WHERE d.item_id = i.id AND d.field_key = rule->>'field')
		ORDER BY i.created_at LIMIT $1`, maxRenewalsPerRun)
	if err != nil {
		return 0, err
	}
	type cand struct {
		item, ws, project   uuid.UUID
		field, from, status string
		clear               []string
	}
	cands, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (cand, error) {
		var c cand
		return c, r.Scan(&c.item, &c.ws, &c.project, &c.field, &c.from, &c.status, &c.clear)
	})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, c := range cands {
		var made bool
		err := s.inTx(ctx, func(tx pgx.Tx) error {
			var err error
			made, err = renewItem(ctx, tx, c.ws, c.project, c.item, c.field, c.from, c.status, c.clear)
			return err
		})
		if err != nil {
			return n, err
		}
		if made {
			n++
		}
	}
	return n, nil
}

// renewItem creates the successor of one item. It claims the renewal first,
// so a concurrent run or a retry never makes two; an item whose copy the
// workspace no longer accepts (e.g. a field became required) is marked
// renewed without a successor rather than retried every run.
func renewItem(ctx context.Context, tx pgx.Tx, ws, project, itemID uuid.UUID, field, from, status string, empty []string) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO date_renewals (item_id, field_key) VALUES ($1, $2) ON CONFLICT DO NOTHING`, itemID, field)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	var (
		title    string
		desc     *string
		typeKey  string
		assignee *uuid.UUID
		due      *string
		fields   map[string]json.RawMessage
	)
	err = tx.QueryRow(ctx, `SELECT i.title, i.description, t.key, i.assignee_id, i.due_date::text, i.fields
		FROM items i JOIN item_types t ON t.id = i.item_type_id WHERE i.id = $1 AND i.deleted_at IS NULL FOR UPDATE OF i`, itemID).
		Scan(&title, &desc, &typeKey, &assignee, &due, &fields)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	end, err := time.Parse(time.DateOnly, jsonText(fields[field]))
	if err != nil {
		return false, nil
	}
	start, startErr := time.Parse(time.DateOnly, jsonText(fields[from]))
	next := periodAfter(start, end, startErr == nil)

	// Only writable fields are copied: formulas are recomputed, archived
	// fields cannot be written.
	writable := map[string]bool{}
	wrows, err := tx.Query(ctx, `SELECT key FROM field_definitions
		WHERE workspace_id = $1 AND archived_at IS NULL AND field_type <> 'formula'`, ws)
	if err != nil {
		return false, err
	}
	keys, err := pgx.CollectRows(wrows, pgx.RowTo[string])
	if err != nil {
		return false, err
	}
	for _, k := range keys {
		writable[k] = true
	}
	out := map[string]json.RawMessage{}
	for k, v := range fields {
		if writable[k] {
			out[k] = v
		}
	}
	delete(out, status)
	for _, k := range empty {
		delete(out, k)
	}
	out[from] = jsonString(end.Format(time.DateOnly))
	out[field] = jsonString(next.Format(time.DateOnly))
	if due != nil {
		if d, err := time.Parse(time.DateOnly, *due); err == nil {
			s := d.Add(next.Sub(end)).Format(time.DateOnly)
			due = &s
		}
	}

	sp, err := tx.Begin(ctx)
	if err != nil {
		return false, err
	}
	item, err := createItemTx(ctx, sp, CreateItemParams{WorkspaceID: ws, ProjectID: project, Title: title, Description: desc,
		TypeKey: typeKey, AssigneeID: assignee, DueDate: due, Fields: out}, map[string]any{renewedFromKey: itemID})
	if err != nil {
		_ = sp.Rollback(ctx)
		var ve *ValidationError
		if errors.As(err, &ve) || errors.Is(err, ErrNotFound) {
			return false, nil // claimed without a successor: not retried
		}
		return false, err
	}
	if err := sp.Commit(ctx); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE date_renewals SET new_item_id = $1 WHERE item_id = $2 AND field_key = $3`,
		item.ID, itemID, field); err != nil {
		return false, err
	}
	if err := linkRenewal(ctx, tx, ws, itemID, item.ID); err != nil {
		return false, err
	}
	return true, closeRenewed(ctx, tx, ws, project, itemID)
}

// closeRenewed moves a renewed item to its workflow's first done status
// (ADR-0074), so lists of open items show only the current period. It runs
// in a savepoint: an item the move cannot touch (a pending approval, a
// completion rule) stays open, and the renewal still stands.
func closeRenewed(ctx context.Context, tx pgx.Tx, ws, project, itemID uuid.UUID) error {
	var (
		number  int64
		version int
		done    *uuid.UUID
		open    bool
	)
	err := tx.QueryRow(ctx, `SELECT i.number, i.version, cur.category NOT IN ('done', 'canceled'),
			(SELECT s.id FROM statuses s WHERE s.workflow_id = t.workflow_id AND s.category = 'done' ORDER BY s.position, s.name LIMIT 1)
		FROM items i JOIN item_types t ON t.id = i.item_type_id JOIN statuses cur ON cur.id = i.status_id
		WHERE i.id = $1 AND i.deleted_at IS NULL`, itemID).Scan(&number, &version, &open, &done)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (!open || done == nil)) {
		return nil
	}
	if err != nil {
		return err
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	p := UpdateItemParams{WorkspaceID: ws, ProjectID: project, Number: number, Version: version, StatusID: opt.Of(*done)}
	in, err := checkUpdate(p)
	if err == nil {
		_, _, err = updateItemTx(ctx, sp, p, in, nil)
	}
	if err != nil {
		_ = sp.Rollback(ctx)
		var ve *ValidationError
		var ce *ConflictError
		var fe *ForbiddenError
		if errors.As(err, &ve) || errors.As(err, &ce) || errors.As(err, &fe) {
			return nil
		}
		return err
	}
	return sp.Commit(ctx)
}

// Period is one item of a renewal chain (ADR-0074), oldest first.
type Period struct {
	Number  int64   `json:"number"`
	Start   *string `json:"start"`
	End     *string `json:"end"`
	Current bool    `json:"current"` // the item asked about
	Open    bool    `json:"open"`
}

// ItemPeriods lists the renewal chain an item belongs to (ADR-0073): its
// predecessors and successors in the same project, oldest first, with the
// dates of the project's renewal rule. An item never renewed nor renewed
// from returns an empty list.
func (s *Store) ItemPeriods(ctx context.Context, wsID, projectID uuid.UUID, number int64) ([]Period, error) {
	rules, err := s.GetProjectRules(ctx, wsID, projectID)
	if err != nil {
		return nil, err
	}
	var from, field string
	for _, r := range rules.Reminders {
		if r.RenewFrom != "" {
			from, field = r.RenewFrom, r.Field
			break
		}
	}
	rows, err := s.pool.Query(ctx, `
		WITH RECURSIVE me AS (
			SELECT id FROM items WHERE workspace_id = $1 AND project_id = $2 AND number = $3 AND deleted_at IS NULL
		), back(id, depth) AS (
			SELECT r.item_id, 1 FROM date_renewals r JOIN me ON r.new_item_id = me.id
			UNION ALL
			SELECT r.item_id, b.depth + 1 FROM date_renewals r JOIN back b ON r.new_item_id = b.id WHERE b.depth < 100
		), fwd(id, depth) AS (
			SELECT r.new_item_id, 1 FROM date_renewals r JOIN me ON r.item_id = me.id WHERE r.new_item_id IS NOT NULL
			UNION ALL
			SELECT r.new_item_id, f.depth + 1 FROM date_renewals r JOIN fwd f ON r.item_id = f.id
			WHERE r.new_item_id IS NOT NULL AND f.depth < 100
		), chain AS (
			SELECT id, -depth AS pos FROM back UNION ALL SELECT id, 0 FROM me UNION ALL SELECT id, depth FROM fwd
		)
		SELECT i.number, i.fields->>$4, i.fields->>$5, c.pos = 0, st.category NOT IN ('done', 'canceled')
		FROM chain c
		JOIN items i ON i.id = c.id AND i.project_id = $2 AND i.deleted_at IS NULL
		JOIN statuses st ON st.id = i.status_id
		ORDER BY c.pos`, wsID, projectID, number, from, field)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Period, error) {
		var p Period
		return p, r.Scan(&p.Number, &p.Start, &p.End, &p.Current, &p.Open)
	})
	if err != nil || len(out) < 2 {
		return []Period{}, err
	}
	return out, nil
}

// periodAfter is the end of the period that follows [start, end]: as many
// whole months as the period has when it spans whole months (04.12.2025 –
// 04.12.2026 is followed by one ending 04.12.2027), else as many days;
// a year when the start is missing or not before the end.
func periodAfter(start, end time.Time, hasStart bool) time.Time {
	if !hasStart || !start.Before(end) {
		return end.AddDate(1, 0, 0)
	}
	months := (end.Year()-start.Year())*12 + int(end.Month()-start.Month())
	if months > 0 && start.AddDate(0, months, 0).Equal(end) {
		return end.AddDate(0, months, 0)
	}
	return end.Add(end.Sub(start))
}

// linkRenewal relates the successor to the original and to the items the
// original relates to in other projects (e.g. its lease), each recorded
// as a system link.added on both sides.
func linkRenewal(ctx context.Context, tx pgx.Tx, ws, oldID, succ uuid.UUID) error {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT CASE WHEN l.source_id = $1 THEN l.target_id ELSE l.source_id END
		FROM item_links l
		JOIN items o ON o.id = CASE WHEN l.source_id = $1 THEN l.target_id ELSE l.source_id END AND o.deleted_at IS NULL
		JOIN items me ON me.id = $1
		WHERE (l.source_id = $1 OR l.target_id = $1) AND l.type = 'relates' AND o.project_id <> me.project_id`, oldID)
	if err != nil {
		return err
	}
	others, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, other := range append([]uuid.UUID{oldID}, others...) {
		id := newID()
		tag, err := tx.Exec(ctx, `INSERT INTO item_links (id, workspace_id, source_id, target_id, type)
			VALUES ($1, $2, $3, $4, 'relates') ON CONFLICT DO NOTHING`, id, ws, succ, other)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		if err := linkEvents(ctx, tx, ws, uuid.Nil, "link.added", id, LinkRelates, succ, other); err != nil {
			return err
		}
	}
	return nil
}

// jsonText is a JSON string value's text ("" for anything else).
func jsonText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}
