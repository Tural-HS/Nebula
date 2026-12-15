package engine

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/store"
)

// issueDocuments runs one issue_document action (ADR-0097). A retried job
// finds the documents it issued and does nothing. Configuration that no
// longer fits (the template archived, a missing value) is logged; it would
// fail again on retry.
func (e *Engine) issueDocuments(ctx context.Context, log *slog.Logger, wsID uuid.UUID, rule store.Rule, item store.Item, a store.Action) error {
	log = log.With("action", store.ActionIssueDocument)
	got, err := e.Store.AutoIssueDocuments(ctx, store.AutoIssueParams{
		WorkspaceID: wsID, RuleID: rule.ID, RuleName: rule.Name, Trigger: item, Action: a,
	})
	var ve *store.ValidationError
	var ce *store.ConflictError
	switch {
	case errors.Is(err, store.ErrNotFound):
		log.Warn("issue_document template or source is gone")
		return nil
	case errors.As(err, &ve):
		log.Warn("issue_document could not issue the document", "field", ve.Field, "reason", ve.Message)
		return nil
	case errors.As(err, &ce):
		log.Warn("issue_document could not issue the document", "code", ce.Code, "reason", ce.Message)
		return nil
	case err != nil:
		return err
	}
	for _, d := range got {
		if d.NotApproved != "" {
			log.Warn("issue_document left the document for approval", "document", d.Item.Key, "reason", d.NotApproved)
			continue
		}
		log.Info("issue_document issued the document", "document", d.Item.Key, "approved", d.Approved)
	}
	return nil
}

// warnDocuments runs one warn_documents action (ADR-0134). A retried job
// finds the warning written and does nothing.
func (e *Engine) warnDocuments(ctx context.Context, log *slog.Logger, wsID uuid.UUID, rule store.Rule, item store.Item, a store.Action) error {
	log = log.With("action", store.ActionWarnDocuments)
	got, err := e.Store.WarnValidDocuments(ctx, store.WarnDocumentsParams{
		WorkspaceID: wsID, RuleID: rule.ID, RuleName: rule.Name, Trigger: item, Action: a,
	})
	var ve *store.ValidationError
	switch {
	case errors.Is(err, store.ErrNotFound):
		log.Warn("warn_documents template is gone")
		return nil
	case errors.As(err, &ve):
		log.Warn("warn_documents could not warn", "field", ve.Field, "reason", ve.Message)
		return nil
	case err != nil:
		return err
	}
	for _, w := range got {
		log.Info("warn_documents warned of documents in force", "target", w.ItemKey, "until", w.Until, "documents", len(w.Documents))
	}
	return nil
}
