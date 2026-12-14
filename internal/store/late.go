package store

import (
	"context"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Late past the grace (ADR-0120). An item is late when it is open, its due
// date has passed in the workspace's time zone, it is not paid (the paid
// field of its project's monthly cycle, ADR-0055) and more days have passed
// than its project's grace. Within the grace nothing counts; past it, the
// days count from the due date.

const (
	// DefaultGraceDays applies to projects that set no grace.
	DefaultGraceDays = 3
	// MaxGraceDays caps project_rules.grace_days (the column's CHECK).
	MaxGraceDays = 60
	// TriggerItemLate is emitted once per item and due date when it is late
	// past its project's grace, and again only after the period ended
	// (paid, done, next due date) and the item is late again.
	TriggerItemLate = "item.late"
	// ActionItemLate is the event of TriggerItemLate.
	ActionItemLate = TriggerItemLate
)

var defaultGraceSQL = strconv.Itoa(DefaultGraceDays)

// graceOf is a stored grace or the default.
func graceOf(g *int) int {
	if g == nil {
		return DefaultGraceDays
	}
	return *g
}

// EmitLate emits item.late for up to limit newly late items and returns how
// many it emitted. Only workspaces with an enabled item.late rule are
// scanned: the event exists for rules, and a rule saved later still sees the
// items that are late then. Idempotent like EmitOverdue (marker rows).
func (s *Store) EmitLate(ctx context.Context, limit int) (int, error) {
	ctx = withSystem(ctx)
	n := 0
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			WITH cand AS (
				SELECT i.workspace_id, i.id, i.due_date, COALESCE(r.grace_days, `+defaultGraceSQL+`) AS grace
				FROM items i
				JOIN workspaces w ON w.id = i.workspace_id AND w.archived_at IS NULL
				JOIN projects   p ON p.id = i.project_id AND p.archived_at IS NULL
				JOIN statuses   s ON s.id = i.status_id
				LEFT JOIN project_rules r ON r.project_id = i.project_id
				LEFT JOIN period_cycles c ON c.project_id = i.project_id
				WHERE `+openOverdue+`
				  AND `+localToday+` - i.due_date > COALESCE(r.grace_days, `+defaultGraceSQL+`)
				  AND (c.paid_field IS NULL OR i.fields -> c.paid_field IS DISTINCT FROM 'true'::jsonb)
				  AND EXISTS (SELECT 1 FROM automation_rules a
					WHERE a.workspace_id = i.workspace_id AND a.is_enabled AND a.trigger = '`+TriggerItemLate+`')
				  AND NOT EXISTS (SELECT 1 FROM item_late_marks m WHERE m.item_id = i.id AND m.due_date = i.due_date)
				ORDER BY i.due_date, i.id
				LIMIT $1),
			ins AS (
				INSERT INTO item_late_marks (workspace_id, item_id, due_date)
				SELECT workspace_id, id, due_date FROM cand
				ON CONFLICT DO NOTHING
				RETURNING workspace_id, item_id)
			SELECT ins.workspace_id, ins.item_id, cand.grace FROM ins JOIN cand ON cand.id = ins.item_id`, limit)
		if err != nil {
			return err
		}
		type mark struct {
			ws, item uuid.UUID
			grace    int
		}
		marks, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (mark, error) {
			var m mark
			return m, r.Scan(&m.ws, &m.item, &m.grace)
		})
		if err != nil {
			return err
		}
		for _, m := range marks {
			it, err := scanItem(tx.QueryRow(ctx, itemSelect+` WHERE i.id = $1`, m.item))
			if err != nil {
				return err
			}
			entry, err := overdueEntry(ctx, tx, m.item)
			if err != nil {
				return err
			}
			payload := map[string]any{"snapshot": Snapshot(it), "grace_days": m.grace}
			for k, v := range entry {
				payload[k] = v
			}
			if err := appendEvent(ctx, tx, m.ws, uuid.Nil, "item", m.item, ActionItemLate, payload); err != nil {
				return err
			}
		}
		n = len(marks)
		return nil
	})
	return n, err
}
