package engine

import (
	"context"

	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/store"
)

// syncPeriods writes a changed row's fields to its period items (ADR-0080).
func (e *Engine) syncPeriods(ctx context.Context, j store.Job) error {
	p, err := decode[struct {
		WorkspaceID uuid.UUID `json:"workspace_id"`
		ItemID      uuid.UUID `json:"item_id"`
	}](j)
	if err != nil {
		return err
	}
	n, err := e.Store.SyncPeriods(ctx, p.WorkspaceID, p.ItemID)
	if err != nil {
		return err
	}
	if n > 0 {
		e.Logger.Info("period items synced", "item_id", p.ItemID, "changed", n)
	}
	return nil
}
