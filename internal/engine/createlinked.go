package engine

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/store"
)

// createLinked runs one create_linked action (ADR-0079): an item in the
// target project with the fixed value, linked to src. A retried job finds
// the item it created and does nothing. Rejections (the target type does
// not use the field, a value no longer valid, the source at its link
// limit) are logged; they would fail again on retry.
func (e *Engine) createLinked(ctx context.Context, log *slog.Logger, wsID uuid.UUID, src store.Item, a store.Action) error {
	log = log.With("action", store.ActionCreateLinked, "target_project", a.Project, "key", a.Key)
	it, created, err := e.Store.CreateLinkedItem(ctx, store.CreateLinkedParams{
		WorkspaceID: wsID, SourceID: src.ID, ProjectKey: a.Project, Key: a.Key, Value: a.Value,
		Src: src.Fields, Fields: a.Fields,
	})
	var ve *store.ValidationError
	switch {
	case errors.Is(err, store.ErrNotFound):
		log.Warn("create_linked target project or source is gone")
	case errors.As(err, &ve):
		log.Warn("create_linked could not create the item", "field", ve.Field, "reason", ve.Message)
	case err != nil:
		return err
	case created:
		log.Info("create_linked created the item", "target", it.Key)
	}
	return nil
}

// deleteLinked runs one delete_linked action (ADR-0120). Items that refuse
// deletion are logged; a retried job finds nothing left to delete.
func (e *Engine) deleteLinked(ctx context.Context, log *slog.Logger, wsID uuid.UUID, src store.Item, a store.Action) error {
	log = log.With("action", store.ActionDeleteLinked, "target_project", a.Project)
	deleted, skipped, err := e.Store.DeleteLinkedItems(ctx, wsID, src.ID, a.Project)
	switch {
	case errors.Is(err, store.ErrNotFound):
		log.Warn("delete_linked target project or source is gone")
		return nil
	case err != nil:
		return err
	}
	if len(deleted) > 0 {
		log.Info("delete_linked deleted linked items", "targets", deleted)
	}
	if len(skipped) > 0 {
		log.Warn("delete_linked could not delete linked items", "targets", skipped)
	}
	return nil
}
