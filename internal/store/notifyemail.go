package store

import (
	"context"
	"errors"
	"net/mail"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// NotifyEmail returns the workspace's single notification address
// (ADR-0078), nil when mail goes to each recipient's own address.
func (s *Store) NotifyEmail(ctx context.Context, wsID uuid.UUID) (*string, error) {
	var addr *string
	err := s.pool.QueryRow(ctx, `SELECT notify_email FROM workspaces WHERE id = $1`, wsID).Scan(&addr)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return addr, err
}

// SetNotifyEmail sets (a bare address) or clears (nil) the workspace's
// notification address and records workspace.updated (admin+, checked by
// the caller).
func (s *Store) SetNotifyEmail(ctx context.Context, wsID, actorID uuid.UUID, addr *string) (*string, error) {
	if addr != nil {
		a, err := mail.ParseAddress(strings.TrimSpace(*addr))
		if err != nil || a.Address == "" || len(a.Address) > 254 {
			return nil, invalid("notify_email", "must be an email address")
		}
		addr = &a.Address
	}
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var cur *string
		if err := tx.QueryRow(ctx, `SELECT notify_email FROM workspaces WHERE id = $1 FOR UPDATE`, wsID).Scan(&cur); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE workspaces SET notify_email = $2 WHERE id = $1`, wsID, addr); err != nil {
			return err
		}
		return appendEvent(ctx, tx, wsID, actorID, "workspace", wsID, "workspace.updated",
			map[string]any{"changes": map[string]any{"notify_email": diff(cur, addr)}})
	})
	return addr, err
}
