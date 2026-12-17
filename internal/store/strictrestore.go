package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Restore of a cancelled item in a strict project (ADR-0140). A workspace
// admin brings a document (or any item) cancelled by mistake back: it gets
// the status it had before the cancel and takes back the numbers the cancel
// released, if nobody took them since. A document brings back the register
// entries cancelled with it. A register entry of a cancelled document is
// restored through its document.

// EventItemRestored records a restore (on the item, besides its
// item.updated status change).
const EventItemRestored = "item.restored"

// RestoreCancelled restores a cancelled item of a strict project.
func (s *Store) RestoreCancelled(ctx context.Context, wsID, projectID uuid.UUID, number int64, actorID uuid.UUID) (Item, error) {
	var item Item
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM items WHERE workspace_id = $1 AND project_id = $2 AND number = $3 AND deleted_at IS NULL FOR UPDATE`,
			wsID, projectID, number).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		strict, err := projectStrictCancel(ctx, tx, projectID)
		if err != nil {
			return err
		}
		if !strict {
			return &ConflictError{Code: "restore_not_strict", Message: "only an item of a strictly cancelling project is restored this way"}
		}
		var owner *string
		if err := tx.QueryRow(ctx, `SELECT dp.key || '-' || di.number FROM item_links l
			JOIN document_issues d ON d.item_id = l.target_id
			JOIN items di ON di.id = d.item_id AND di.deleted_at IS NULL
			JOIN projects dp ON dp.id = di.project_id
			JOIN statuses ds ON ds.id = di.status_id AND ds.category = 'canceled'
			WHERE l.source_id = $1 AND l.type = 'relates' LIMIT 1`, id).Scan(&owner); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if owner != nil {
			return &ConflictError{Code: "restore_document_first",
				Message: fmt.Sprintf("this entry belongs to the cancelled document %s: restore the document, its entry comes back with it", *owner)}
		}
		if err := restoreOne(ctx, tx, wsID, actorID, id); err != nil {
			return err
		}
		// The register entries cancelled with this document.
		rows, err := tx.Query(ctx, `SELECT DISTINCT e.entity_id FROM events e
			JOIN items s ON s.id = e.entity_id AND s.deleted_at IS NULL
			JOIN statuses st ON st.id = s.status_id AND st.category = 'canceled'
			WHERE e.workspace_id = $1 AND e.entity_type = 'item' AND e.action = 'item.updated'
			  AND e.payload->>'cancelled_with' = $2::text`, wsID, id)
		if err != nil {
			return err
		}
		entries, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		for _, e := range entries {
			if _, err := tx.Exec(ctx, `SELECT 1 FROM items WHERE id = $1 FOR UPDATE`, e); err != nil {
				return err
			}
			if err := restoreOne(ctx, tx, wsID, actorID, e); err != nil {
				return err
			}
		}
		// Last: the document's number, now that its entry holds it again.
		if err := restoreDocNumber(ctx, tx, wsID, actorID, id); err != nil {
			return err
		}
		item, err = scanItem(tx.QueryRow(ctx, itemSelect+` WHERE i.id = $1`, id))
		return err
	})
	return item, err
}

// restoreOne takes back the item's freed auto numbers and moves it to the
// status it had before it was cancelled.
func restoreOne(ctx context.Context, tx pgx.Tx, wsID, actorID, itemID uuid.UUID) error {
	var projectID, cur uuid.UUID
	var number int64
	var version int
	var cat string
	if err := tx.QueryRow(ctx, `SELECT i.project_id, i.number, i.version, i.status_id, s.category FROM items i
		JOIN statuses s ON s.id = i.status_id WHERE i.id = $1`, itemID).Scan(&projectID, &number, &version, &cur, &cat); err != nil {
		return err
	}
	if cat != "canceled" {
		return &ConflictError{Code: "not_cancelled", Message: "the item is not cancelled"}
	}
	// The status before the cancel: the latest move into the current one.
	var back *uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT (e.payload->'changes'->'status_id'->>'from')::uuid FROM events e
		WHERE e.entity_type = 'item' AND e.entity_id = $1 AND e.action = 'item.updated'
		  AND e.payload->'changes'->'status_id'->>'to' = $2::text
		ORDER BY e.occurred_at DESC, e.id DESC LIMIT 1`, itemID, cur).Scan(&back); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if back == nil {
		var initial uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT s.id FROM items i JOIN item_types t ON t.id = i.item_type_id
			JOIN statuses s ON s.workflow_id = t.workflow_id AND s.is_initial WHERE i.id = $1`, itemID).Scan(&initial); err != nil {
			return err
		}
		back = &initial
	}
	if err := reclaimAutoNumbers(ctx, tx, wsID, itemID); err != nil {
		return err
	}
	p := UpdateItemParams{WorkspaceID: wsID, ProjectID: projectID, Number: number, ActorID: actorID, Version: version,
		revert: true, restore: true}
	p.StatusID.Set, p.StatusID.Value = true, *back
	in, err := checkUpdate(p)
	if err != nil {
		return err
	}
	if _, _, err := updateItemTx(ctx, tx, p, in, map[string]any{"restored": true}); err != nil {
		return err
	}
	return appendEvent(ctx, tx, wsID, actorID, "item", itemID, EventItemRestored, map[string]any{"status_id": *back})
}

// reclaimAutoNumbers takes the item's auto numbers out of the pool again.
// A number given to another item since then cannot come back.
func reclaimAutoNumbers(ctx context.Context, tx pgx.Tx, wsID, itemID uuid.UUID) error {
	rows, err := tx.Query(ctx, `SELECT f.id, f.key, i.fields -> f.key FROM items i
		JOIN item_type_fields b ON b.item_type_id = i.item_type_id
		JOIN field_definitions f ON f.id = b.field_id AND f.workspace_id = $2 AND f.next_number IS NOT NULL
		WHERE i.id = $1 AND i.fields ? f.key`, itemID, wsID)
	if err != nil {
		return err
	}
	type num struct {
		field uuid.UUID
		key   string
		raw   json.RawMessage
	}
	nums, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (num, error) {
		var n num
		return n, r.Scan(&n.field, &n.key, &n.raw)
	})
	if err != nil {
		return err
	}
	for _, n := range nums {
		var v float64
		if json.Unmarshal(n.raw, &v) != nil || v < 1 || v != float64(int64(v)) {
			continue
		}
		// The field row lock, as takeFieldNumber: no new item takes it meanwhile.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM field_definitions WHERE id = $1 FOR UPDATE`, n.field); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM field_number_pool WHERE field_id = $1 AND number = $2`, n.field, int64(v)); err != nil {
			return err
		}
		var holder *string
		if err := tx.QueryRow(ctx, `SELECT p.key || '-' || i.number FROM items i
			JOIN projects p ON p.id = i.project_id JOIN statuses s ON s.id = i.status_id
			WHERE i.workspace_id = $1 AND i.id <> $2 AND i.deleted_at IS NULL AND s.category <> 'canceled'
			  AND i.fields -> $3 = $4::jsonb LIMIT 1`, wsID, itemID, n.key, string(n.raw)).Scan(&holder); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if holder != nil {
			return &ConflictError{Code: "restore_number_taken",
				Message: fmt.Sprintf("number %d was given to %s since; the item cannot take it back", int64(v), *holder)}
		}
	}
	return nil
}

// restoreDocNumber gives a document its released number back.
func restoreDocNumber(ctx context.Context, tx pgx.Tx, wsID, actorID, itemID uuid.UUID) error {
	var templateID uuid.UUID
	var cur *string
	err := tx.QueryRow(ctx, `SELECT template_id, doc_number FROM document_issues WHERE item_id = $1`, itemID).Scan(&templateID, &cur)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && cur != nil) {
		return nil
	}
	if err != nil {
		return err
	}
	var released *string
	if err := tx.QueryRow(ctx, `SELECT payload->>'doc_number' FROM events
		WHERE entity_type = 'item' AND entity_id = $1 AND action = 'document.number_released'
		ORDER BY occurred_at DESC, id DESC LIMIT 1`, itemID).Scan(&released); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if released == nil {
		return nil
	}
	var taken bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM document_issues WHERE template_id = $1 AND doc_number = $2 AND item_id <> $3)`,
		templateID, *released, itemID).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return &ConflictError{Code: "restore_number_taken", Message: fmt.Sprintf("document number %s was given again since", *released)}
	}
	if _, err := tx.Exec(ctx, `UPDATE document_issues SET doc_number = $2 WHERE item_id = $1`, itemID, *released); err != nil {
		return err
	}
	return appendEvent(ctx, tx, wsID, actorID, "item", itemID, "document.number_restored", map[string]any{"doc_number": *released})
}
