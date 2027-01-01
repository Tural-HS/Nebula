package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Payments that end with the lease (ADR-0157). A cycle may name the project
// that holds the leases (end_project_id) and the field a lease and its
// monthly payment item share (end_match, e.g. the car's number). The titles
// must be equal as well: the same car can later go to another customer.
//
// Once every such lease is closed, the payment item gets no new month. It
// stays for the month it was paid in, so that month's totals and snapshot
// keep the payment, and an amount due before the lease closed stays until it
// is paid. After that the daily step makes it passive (ADR-0131).

// EndedItem is an item whose lease is closed, and since when.
type EndedItem struct {
	Number int64  `json:"number"`
	On     string `json:"on"` // YYYY-MM-DD, the last day the lease was open
}

// endedSelect lists the items of project $2 whose leases are all closed, with
// the day the last one closed (its last status change; a lease created
// closed: the day it was created).
const endedSelect = `SELECT i.id, i.number, max(coalesce(closed.at, l.created_at) AT TIME ZONE w.timezone)::date AS ended_on
	FROM period_cycles c
	JOIN workspaces w ON w.id = c.workspace_id
	JOIN items i ON i.workspace_id = c.workspace_id AND i.project_id = c.project_id
		AND i.deleted_at IS NULL AND i.passive_at IS NULL
	JOIN items l ON l.workspace_id = c.workspace_id AND l.project_id = c.end_project_id
		AND l.deleted_at IS NULL AND l.parent_id IS NULL
		AND l.fields @> jsonb_build_object(c.end_match, i.fields -> c.end_match)
		AND lower(btrim(l.title)) = lower(btrim(i.title))
	JOIN statuses ls ON ls.id = l.status_id
	LEFT JOIN LATERAL (SELECT max(e.occurred_at) AS at FROM events e
		WHERE e.entity_type = 'item' AND e.entity_id = l.id AND e.action = 'item.updated'
		  AND e.payload -> 'changes' ? 'status_id') closed ON ls.category IN ('done', 'canceled')
	WHERE c.workspace_id = $1 AND c.project_id = $2
	  AND jsonb_typeof(i.fields -> c.end_match) IN ('string', 'number') AND i.fields ->> c.end_match <> ''
	GROUP BY i.id, i.number
	HAVING bool_and(ls.category IN ('done', 'canceled'))`

// endedItems lists the project's items whose lease is closed, by number;
// empty when the cycle names no lease project.
func endedItems(ctx context.Context, q querier, wsID, projectID uuid.UUID) ([]EndedItem, error) {
	rows, err := q.Query(ctx, `SELECT number, ended_on::text FROM (`+endedSelect+`) x ORDER BY number`, wsID, projectID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[EndedItem])
	if out == nil {
		out = []EndedItem{}
	}
	return out, err
}

// endedDates is endedItems by item number.
func endedDates(ctx context.Context, q querier, wsID, projectID uuid.UUID) (map[int64]string, error) {
	list, err := endedItems(ctx, q, wsID, projectID)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(list))
	for _, e := range list {
		out[e.Number] = e.On
	}
	return out, nil
}

// endedCandidates selects, from the ended items x (joined to i, s and c), the
// ones with nothing left to do; $3 is today:
//   - no due date, or one after the lease closed and not paid: nothing is owed;
//   - paid (or closed), in a month already closed, so its snapshot has it,
//     with no later month still owed (ADR-0159).
const endedCandidates = `(i.due_date IS NULL
	OR (i.due_date > x.ended_on AND s.category NOT IN ('done', 'canceled')
		AND (c.paid_field IS NULL OR i.fields -> c.paid_field IS DISTINCT FROM 'true'::jsonb))
	OR (i.due_date < date_trunc('month', $3::date)::date
		AND (s.category IN ('done', 'canceled') OR (c.paid_field IS NOT NULL AND i.fields -> c.paid_field = 'true'::jsonb))
		AND NOT EXISTS (SELECT 1 FROM item_arrears a WHERE a.item_id = i.id AND a.due_date > i.due_date AND a.amount > 0)
		AND EXISTS (SELECT 1 FROM period_closes pc WHERE pc.project_id = c.project_id
			AND pc.period >= date_trunc('month', i.due_date::timestamp)::date)))`

// retireEnded makes the ended items with nothing left to do passive and
// returns how many. It runs in the daily step, under the cycle's row lock.
func retireEnded(ctx context.Context, tx pgx.Tx, wsID, projectID uuid.UUID, today time.Time, limit int) (int, error) {
	rows, err := tx.Query(ctx, `SELECT i.id, i.version, x.ended_on::text
		FROM (`+endedSelect+`) x
		JOIN items i ON i.id = x.id
		JOIN statuses s ON s.id = i.status_id
		JOIN period_cycles c ON c.project_id = i.project_id
		WHERE `+endedCandidates+`
		ORDER BY i.number LIMIT $4 FOR UPDATE OF i SKIP LOCKED`, wsID, projectID, today, limit)
	if err != nil {
		return 0, err
	}
	type target struct {
		ID      uuid.UUID
		Version int
		On      string
	}
	targets, err := pgx.CollectRows(rows, pgx.RowToStructByPos[target])
	if err != nil {
		return 0, err
	}
	n := 0
	for _, t := range targets {
		_, changed, err := setPassiveTx(ctx, tx, wsID, t.ID, t.Version, true, uuid.Nil,
			map[string]any{"cycle": map[string]any{"ended_on": t.On}})
		if err != nil {
			return n, err
		}
		if changed {
			n++
		}
	}
	return n, nil
}

// validateCycleEnd checks the lease settings: both or neither, another live
// project of the workspace, and a field that is not computed.
func validateCycleEnd(ctx context.Context, q querier, wsID uuid.UUID, in *CycleInput) error {
	if in.EndMatch != nil && *in.EndMatch == "" {
		in.EndMatch = nil
	}
	if in.EndProjectID == nil {
		in.EndMatch = nil
		return nil
	}
	if in.DueDayField == nil {
		return invalid("end_project_id", "needs due_day_field")
	}
	if in.EndMatch == nil {
		return invalid("end_match", "choose the field both projects share")
	}
	var ok bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM projects WHERE workspace_id = $1 AND id = $2 AND deletion_requested_at IS NULL)`,
		wsID, *in.EndProjectID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return invalid("end_project_id", "unknown project")
	}
	var typ string
	err := q.QueryRow(ctx, `SELECT field_type FROM field_definitions
		WHERE workspace_id = $1 AND key = $2 AND archived_at IS NULL`, wsID, *in.EndMatch).Scan(&typ)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && typ != FieldText && typ != FieldNumber) {
		return invalid("end_match", "must be an active text or number field of this workspace")
	}
	return err
}
