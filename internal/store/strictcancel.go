package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Strict cancel (ADR-0110): in a project with projects.strict_cancel an item
// is cancelled only on the day it was created (workspace time zone), a
// cancelled item stays cancelled, nothing is deleted, and cancelled items
// are shown to workspace admins only. Cancelling gives the item's auto
// numbers back: the next new item takes the smallest freed number first
// (takeFieldNumber), so a document cancelled by mistake leaves no gap.

// projectStrictCancel reports whether the project cancels strictly.
func projectStrictCancel(ctx context.Context, q querier, projectID uuid.UUID) (bool, error) {
	var strict bool
	err := q.QueryRow(ctx, `SELECT strict_cancel FROM projects WHERE id = $1`, projectID).Scan(&strict)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return strict, err
}

// checkStrictStatus refuses, in a strict project, reopening a cancelled
// item, cancelling one after its creation day, and cancelling a register
// entry whose document is still live (the document is cancelled instead:
// it takes its entry with it). It returns whether the move cancels.
func checkStrictStatus(ctx context.Context, tx pgx.Tx, wsID, projectID, itemID, from, to uuid.UUID) (cancels bool, err error) {
	strict, err := projectStrictCancel(ctx, tx, projectID)
	if err != nil || !strict {
		return false, err
	}
	var fromCat, toCat string
	var created time.Time
	if err := tx.QueryRow(ctx, `SELECT (SELECT category FROM statuses WHERE id = $2), (SELECT category FROM statuses WHERE id = $3),
			(SELECT created_at FROM items WHERE id = $1)`, itemID, from, to).Scan(&fromCat, &toCat, &created); err != nil {
		return false, err
	}
	if fromCat == "canceled" {
		return false, &ConflictError{Code: "cancel_final", Message: "a cancelled item cannot be reopened in this project; create a new one"}
	}
	if toCat != "canceled" {
		return false, nil
	}
	loc, err := workspaceLocation(ctx, tx, wsID)
	if err != nil {
		return false, err
	}
	if created.In(loc).Format(time.DateOnly) != time.Now().In(loc).Format(time.DateOnly) {
		return false, &ConflictError{Code: "cancel_window", Message: "an item can be cancelled only on the day it was created"}
	}
	var liveDoc *string
	if err := tx.QueryRow(ctx, `SELECT dp.key || '-' || di.number FROM item_links l
		JOIN document_issues d ON d.item_id = l.target_id
		JOIN items di ON di.id = d.item_id AND di.deleted_at IS NULL
		JOIN projects dp ON dp.id = di.project_id
		JOIN statuses ds ON ds.id = di.status_id AND ds.category <> 'canceled'
		WHERE l.source_id = $1 AND l.type = 'relates' LIMIT 1`, itemID).Scan(&liveDoc); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	if liveDoc != nil {
		return false, &ConflictError{Code: "cancel_document_first",
			Message: fmt.Sprintf("this entry belongs to document %s: cancel the document, its entry is cancelled with it", *liveDoc)}
	}
	if err := requireLastDocument(ctx, tx, itemID); err != nil {
		return false, err
	}
	return true, nil
}

// requireLastDocument refuses removing a numbered document while a later
// document of its template (a higher number) is still live (ADR-0146):
// documents are removed from the end only (108, then 107, then 106), so
// the numbers never leave a gap. Removing several at once works in that
// order.
func requireLastDocument(ctx context.Context, tx pgx.Tx, itemID uuid.UUID) error {
	rows, err := tx.Query(ctx, `
		WITH me AS (SELECT template_id, workspace_id, NULLIF(regexp_replace(doc_number, '\D', '', 'g'), '')::bigint AS n
			FROM document_issues WHERE item_id = $1 AND doc_number IS NOT NULL)
		SELECT p.key || '-' || i.number FROM document_issues d
		JOIN me ON me.template_id = d.template_id AND me.workspace_id = d.workspace_id
		JOIN items i ON i.id = d.item_id AND i.deleted_at IS NULL
		JOIN projects p ON p.id = i.project_id
		JOIN statuses s ON s.id = i.status_id AND s.category <> 'canceled'
		WHERE d.item_id <> $1 AND d.doc_number IS NOT NULL AND me.n IS NOT NULL
		  AND NULLIF(regexp_replace(d.doc_number, '\D', '', 'g'), '')::bigint > me.n
		ORDER BY NULLIF(regexp_replace(d.doc_number, '\D', '', 'g'), '')::bigint DESC LIMIT 20`, itemID)
	if err != nil {
		return err
	}
	later, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(later) == 0 {
		return err
	}
	return &ConflictError{Code: "document_not_last",
		Message: fmt.Sprintf("documents are removed from the last one: remove %s first (or select them together)", strings.Join(later, ", "))}
}

// strictCancelled runs after an item of a strict project was cancelled, in
// the same transaction: its auto numbers go back to the pool, and if it is
// a registered document, its number is released (the register entry keeps
// the record) and its live register entries are cancelled too.
func strictCancelled(ctx context.Context, tx pgx.Tx, wsID, actorID, itemID uuid.UUID) error {
	if err := releaseAutoKey(ctx, tx, wsID, actorID, itemID, "cancelled"); err != nil {
		return err
	}
	var docNo *string
	var register bool
	err := tx.QueryRow(ctx, `SELECT d.doc_number, t.register IS NOT NULL FROM document_issues d
		JOIN document_templates t ON t.id = d.template_id WHERE d.item_id = $1`, itemID).Scan(&docNo, &register)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if register && docNo != nil {
		// The number is unique per template: released, it can be given again.
		if _, err := tx.Exec(ctx, `UPDATE document_issues SET doc_number = NULL WHERE item_id = $1`, itemID); err != nil {
			return err
		}
		if err := appendEvent(ctx, tx, wsID, actorID, "item", itemID, "document.number_released",
			map[string]any{"doc_number": *docNo}); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT s.id, s.project_id, s.number, s.version, cs.id
			FROM document_issues d
			JOIN document_templates t ON t.id = d.template_id
			JOIN item_links l ON l.target_id = d.item_id AND l.type = 'relates'
			JOIN items s ON s.id = l.source_id AND s.deleted_at IS NULL
			JOIN projects sp ON sp.id = s.project_id AND sp.key = t.register ->> 'project'
			JOIN item_types st ON st.id = s.item_type_id
			JOIN statuses cur ON cur.id = s.status_id AND cur.category <> 'canceled'
			JOIN LATERAL (SELECT id FROM statuses WHERE workflow_id = st.workflow_id AND category = 'canceled'
				ORDER BY position LIMIT 1) cs ON true
			WHERE d.item_id = $1`, itemID)
		if err != nil {
			return err
		}
		type entry struct {
			id      uuid.UUID
			project uuid.UUID
			number  int64
			version int
			status  uuid.UUID
		}
		entries, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (entry, error) {
			var e entry
			return e, r.Scan(&e.id, &e.project, &e.number, &e.version, &e.status)
		})
		if err != nil {
			return err
		}
		for _, e := range entries {
			p := UpdateItemParams{WorkspaceID: wsID, ProjectID: e.project, Number: e.number, ActorID: actorID, Version: e.version}
			p.StatusID.Set, p.StatusID.Value = true, e.status
			in, err := checkUpdate(p)
			if err != nil {
				return err
			}
			if _, _, err := updateItemTx(ctx, tx, p, in, map[string]any{"cancelled_with": itemID}); err != nil {
				return err
			}
			// The entry's number is the document's: freed together, whether
			// or not the register project cancels strictly itself.
			if err := releaseAutoNumbers(ctx, tx, wsID, e.id); err != nil {
				return err
			}
		}
	}
	return releaseAutoNumbers(ctx, tx, wsID, itemID)
}

// releaseAutoNumbers puts the item's auto numbers back into the pool.
func releaseAutoNumbers(ctx context.Context, tx pgx.Tx, wsID, itemID uuid.UUID) error {
	rows, err := tx.Query(ctx, `SELECT f.id, i.fields -> f.key FROM items i
		JOIN item_type_fields b ON b.item_type_id = i.item_type_id
		JOIN field_definitions f ON f.id = b.field_id AND f.workspace_id = $2 AND f.next_number IS NOT NULL
		WHERE i.id = $1 AND i.fields ? f.key`, itemID, wsID)
	if err != nil {
		return err
	}
	type num struct {
		field uuid.UUID
		raw   json.RawMessage
	}
	nums, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (num, error) {
		var n num
		return n, r.Scan(&n.field, &n.raw)
	})
	if err != nil {
		return err
	}
	for _, n := range nums {
		var v float64
		if json.Unmarshal(n.raw, &v) != nil || v < 1 || v != float64(int64(v)) {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO field_number_pool (field_id, number, freed_from) VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING`, n.field, int64(v), itemID); err != nil {
			return err
		}
	}
	return nil
}

// takePooledNumber takes the smallest freed number of the field, if any.
// The caller holds the field row lock, so two creates never take the same.
func takePooledNumber(ctx context.Context, tx pgx.Tx, fieldID uuid.UUID) (int64, bool, error) {
	var n int64
	err := tx.QueryRow(ctx, `DELETE FROM field_number_pool WHERE field_id = $1 AND number = (
		SELECT min(number) FROM field_number_pool WHERE field_id = $1) RETURNING number`, fieldID).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return n, err == nil, err
}

// releaseAutoKey frees a removed document's rule dedupe key: the rule that
// issued it issues the same period's document again the next time it runs
// (e.g. the payment becomes done again), instead of counting the removed
// one as issued.
func releaseAutoKey(ctx context.Context, tx pgx.Tx, wsID, actorID, itemID uuid.UUID, reason string) error {
	var key *string
	err := tx.QueryRow(ctx, `WITH old AS (SELECT item_id, auto_key FROM document_issues
			WHERE item_id = $1 AND auto_key IS NOT NULL FOR UPDATE)
		UPDATE document_issues d SET auto_key = NULL FROM old WHERE d.item_id = old.item_id
		RETURNING old.auto_key`, itemID).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && key == nil) {
		return nil
	}
	if err != nil {
		return err
	}
	return appendEvent(ctx, tx, wsID, actorID, "item", itemID, "document.auto_key_released",
		map[string]any{"auto_key": *key, "reason": reason})
}

// ReleaseAutoKey frees the rule dedupe key of a document removed before
// keys were released on removal (operator repair), so its rule can issue
// the period's document again.
func (s *Store) ReleaseAutoKey(ctx context.Context, wsID, actorID, itemID uuid.UUID) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		return releaseAutoKey(ctx, tx, wsID, actorID, itemID, "operator_repair")
	})
}
