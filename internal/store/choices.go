package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// AddChoice appends one choice to a select or multi_select field while an
// item is being edited (ADR-0090). Admins may always do it; members only when
// the field allows it (options.member_choices). Adding a label that already
// exists (case-insensitive) returns that choice instead of a duplicate, so a
// double submit or two people typing the same word is harmless. Choices are
// never removed here: tidying up (rename, color, archive) stays an admin task
// in the field settings.
func (s *Store) AddChoice(ctx context.Context, wsID, actorID uuid.UUID, admin bool, key, label string) (Choice, bool, error) {
	label, err := text("label", label, 1, maxChoiceLabel)
	if err != nil {
		return Choice{}, false, err
	}
	var (
		out     Choice
		created bool
	)
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		// Same serialization as UpdateField: definition changes go one at a time.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM workspaces WHERE id = $1 FOR NO KEY UPDATE`, wsID); err != nil {
			return err
		}
		cur, err := scanField(tx.QueryRow(ctx, fieldSelect+` WHERE workspace_id = $1 AND key = $2 FOR UPDATE`, wsID, key))
		if err != nil {
			return err
		}
		switch {
		case !isChoiceType(cur.Type):
			return invalid("field", "only select and multi_select fields have choices")
		case cur.Archived:
			return invalid("field", "field is archived")
		case !admin && !cur.Options.MemberChoices:
			return ErrForbidden
		}
		for _, c := range cur.Options.Choices {
			if !strings.EqualFold(c.Label, label) {
				continue
			}
			if c.Archived {
				return &ConflictError{Code: "choice_archived",
					Message: fmt.Sprintf("choice %q exists but is archived; an admin can restore it in the field settings", c.Label)}
			}
			out = c
			return nil
		}
		if len(cur.Options.Choices) >= maxChoices {
			return &ConflictError{Code: "choice_limit_reached", Message: fmt.Sprintf("a field can have at most %d choices", maxChoices)}
		}
		out = Choice{ID: newChoiceID(), Label: label}
		opts := cur.Options
		opts.Choices = append(append([]Choice{}, cur.Options.Choices...), out)
		if _, err := tx.Exec(ctx, `UPDATE field_definitions SET options = $1 WHERE id = $2`, opts, cur.ID); err != nil {
			return err
		}
		created = true
		return appendEvent(ctx, tx, wsID, actorID, "field", cur.ID, "field.choice_added",
			map[string]any{"key": cur.Key, "choice_id": out.ID, "label": out.Label})
	})
	return out, created, err
}
