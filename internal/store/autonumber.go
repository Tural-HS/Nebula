package store

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Auto-numbered fields (ADR-0107): a number field with a counter
// (field_definitions.next_number). Every new item whose type uses the field
// gets the next value, in the creating transaction; people and rules cannot
// write it (applyFields refuses). The counter only goes up: a rolled-back
// create gives its number back, a committed one never does.

// takeAutoNumbers sets the item's auto numbers in fields. preset holds
// numbers already taken for this item (a register entry shares its
// document's number, a backfill keeps its own); the rest come from the
// counters, in field key order. Called after the formulas are computed: the
// workspace share lock is taken before the field rows, in the same order as
// UpdateField, so the two cannot deadlock.
func takeAutoNumbers(ctx context.Context, tx pgx.Tx, wsID, typeID uuid.UUID, fields map[string]any, preset map[string]int64) error {
	rows, err := tx.Query(ctx, `SELECT f.id, f.key FROM item_type_fields b
		JOIN field_definitions f ON f.id = b.field_id
		WHERE b.item_type_id = $1 AND f.workspace_id = $2 AND f.next_number IS NOT NULL AND f.archived_at IS NULL
		ORDER BY f.key`, typeID, wsID)
	if err != nil {
		return err
	}
	type numbered struct {
		id  uuid.UUID
		key string
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (numbered, error) {
		var n numbered
		return n, r.Scan(&n.id, &n.key)
	})
	if err != nil {
		return err
	}
	for _, f := range list {
		if n, ok := preset[f.key]; ok {
			fields[f.key] = float64(n)
			continue
		}
		n, err := takeFieldNumber(ctx, tx, f.id)
		if err != nil {
			return err
		}
		fields[f.key] = float64(n)
	}
	return nil
}

// takeFieldNumber takes the next value of an auto-numbered field. The
// UPDATE locks the field row until the transaction ends, so concurrent
// creates queue and each gets its own number.
// A number freed by a strict cancel (ADR-0110) is taken first, smallest
// first; the field row is locked before the pool is read.
func takeFieldNumber(ctx context.Context, tx pgx.Tx, fieldID uuid.UUID) (int64, error) {
	var locked bool
	err := tx.QueryRow(ctx, `SELECT true FROM field_definitions
		WHERE id = $1 AND next_number IS NOT NULL AND archived_at IS NULL FOR UPDATE`, fieldID).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, invalid("next_number", "the field is not numbered automatically")
	}
	if err != nil {
		return 0, err
	}
	if n, ok, err := takePooledNumber(ctx, tx, fieldID); err != nil || ok {
		return n, err
	}
	var n int64
	err = tx.QueryRow(ctx, `UPDATE field_definitions SET next_number = next_number + 1
		WHERE id = $1 RETURNING next_number - 1`, fieldID).Scan(&n)
	return n, err
}
