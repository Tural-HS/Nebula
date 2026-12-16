package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The deleted archive of a project (ADR-0132): soft-deleted items, listed
// for admins with who deleted them and when, and restorable one by one.
// Strict projects never soft-delete (their "Sil" is a cancelled status,
// ADR-0110/0121), so their archive stays the category=canceled list.

// ActionItemRestored records a soft-deleted item coming back.
const ActionItemRestored = "item.restored"

// MaxDeletedPage bounds one page of the deleted archive.
const MaxDeletedPage = 200

// DeletedItem is one row of the deleted archive.
type DeletedItem struct {
	Number      int64       `json:"number"`
	Key         string      `json:"key"`
	Title       string      `json:"title"`
	Type        ItemTypeRef `json:"type"`
	Status      Status      `json:"status"`
	DeletedAt   time.Time   `json:"deleted_at"`
	DeletedByID *uuid.UUID  `json:"deleted_by_id"`
	DeletedBy   *string     `json:"deleted_by"`
}

// DeletedPage is a page of the archive, newest deletion first. Next is the
// cursor of the following page ("" on the last one).
type DeletedPage struct {
	Items []DeletedItem `json:"items"`
	Next  string        `json:"next"`
}

// DeletedItems lists a project's soft-deleted items, newest deletion first.
// The cursor is the number of the last item of the previous page; items
// are ordered by (deleted_at, number) so the cursor resolves its own time.
func (s *Store) DeletedItems(ctx context.Context, wsID, projectID uuid.UUID, after int64, limit int) (DeletedPage, error) {
	if limit <= 0 || limit > MaxDeletedPage {
		limit = MaxDeletedPage
	}
	rows, err := s.pool.Query(ctx, `
		WITH cur AS (SELECT deleted_at, number FROM items
			WHERE project_id = $2 AND number = $3 AND deleted_at IS NOT NULL)
		SELECT i.number, p.key || '-' || i.number, i.title, t.id, t.key, t.name, st.id, st.name, st.category,
			i.deleted_at, ev.actor_id, u.display_name
		FROM items i
		JOIN projects p ON p.id = i.project_id
		JOIN item_types t ON t.id = i.item_type_id
		JOIN statuses st ON st.id = i.status_id
		LEFT JOIN LATERAL (SELECT e.actor_id FROM events e
			WHERE e.entity_type = 'item' AND e.entity_id = i.id AND e.action = 'item.deleted'
			ORDER BY e.id DESC LIMIT 1) ev ON true
		LEFT JOIN users u ON u.id = ev.actor_id
		WHERE i.workspace_id = $1 AND i.project_id = $2 AND i.deleted_at IS NOT NULL
		  AND ($3 = 0 OR (i.deleted_at, i.number) < (SELECT deleted_at, number FROM cur))
		ORDER BY i.deleted_at DESC, i.number DESC
		LIMIT $4`, wsID, projectID, after, limit+1)
	if err != nil {
		return DeletedPage{}, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (DeletedItem, error) {
		var d DeletedItem
		err := r.Scan(&d.Number, &d.Key, &d.Title, &d.Type.ID, &d.Type.Key, &d.Type.Name,
			&d.Status.ID, &d.Status.Name, &d.Status.Category, &d.DeletedAt, &d.DeletedByID, &d.DeletedBy)
		return d, err
	})
	if err != nil {
		return DeletedPage{}, err
	}
	page := DeletedPage{Items: list}
	if len(list) > limit {
		page.Items = list[:limit]
		page.Next = fmt.Sprint(list[limit-1].Number)
	}
	return page, nil
}

// RestoreItem brings a soft-deleted item back with its number (ADR-0132).
// What the deletion undid stays undone: its links were removed and its
// subtasks detached (both recorded), and its document number was released
// (ADR-0121), so a restored document has none until it is issued again.
// A status that is no longer in its type's workflow falls back to the
// workflow's initial status, recorded in the event.
func (s *Store) RestoreItem(ctx context.Context, wsID, projectID uuid.UUID, number int64, actorID uuid.UUID) (Item, error) {
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		return restoreItemTx(ctx, tx, wsID, projectID, number, actorID)
	})
	if err != nil {
		return Item{}, err
	}
	return s.GetItem(ctx, wsID, projectID, number)
}

// restoreItemTx is RestoreItem inside the caller's transaction.
func restoreItemTx(ctx context.Context, tx pgx.Tx, wsID, projectID uuid.UUID, number int64, actorID uuid.UUID) error {
	var id, statusID, workflowID uuid.UUID
	var parent *uuid.UUID
	var deletedAt time.Time
	err := tx.QueryRow(ctx, `SELECT i.id, i.status_id, t.workflow_id, i.parent_id, i.deleted_at
		FROM items i JOIN item_types t ON t.id = i.item_type_id
		WHERE i.workspace_id = $1 AND i.project_id = $2 AND i.number = $3 AND i.deleted_at IS NOT NULL
		FOR UPDATE OF i`, wsID, projectID, number).Scan(&id, &statusID, &workflowID, &parent, &deletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if strict, err := projectStrictCancel(ctx, tx, projectID); err != nil {
		return err
	} else if strict {
		return &ConflictError{Code: "strict_cancel_no_restore",
			Message: "items of this project are cancelled, not deleted; its archive has nothing to restore"}
	}
	payload := map[string]any{"deleted_at": deletedAt}
	// The type's workflow may have changed since: deleted items do not
	// hold it back (itemtypes.go), so the status may be foreign now.
	var inWorkflow bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM statuses WHERE id = $1 AND workflow_id = $2)`,
		statusID, workflowID).Scan(&inWorkflow); err != nil {
		return err
	}
	if !inWorkflow {
		var to uuid.UUID
		var from, toName string
		if err := tx.QueryRow(ctx, `SELECT s.id, s.name, (SELECT name FROM statuses WHERE id = $2)
			FROM statuses s WHERE s.workflow_id = $1 ORDER BY s.is_initial DESC, s.position LIMIT 1`,
			workflowID, statusID).Scan(&to, &toName, &from); err != nil {
			return err
		}
		statusID = to
		payload["status"] = diff(from, toName)
	}
	// A parent deleted after its subtask detached it (subtasks.go), so a
	// parent link still set points at a live item; check it anyway.
	if parent != nil {
		var live bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM items WHERE id = $1 AND deleted_at IS NULL)`, *parent).Scan(&live); err != nil {
			return err
		}
		if !live {
			parent = nil
			payload["parent_detached"] = true
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE items SET deleted_at = NULL, status_id = $2, parent_id = $3,
		version = version + 1 WHERE id = $1`, id, statusID, parent); err != nil {
		return err
	}
	if err := refreshFormulaParents(ctx, tx, wsID, nil, parent); err != nil { // ADR-0118
		return err
	}
	return appendEvent(ctx, tx, wsID, actorID, "item", id, ActionItemRestored, payload)
}
