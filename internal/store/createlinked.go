package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// create_linked (ADR-0079): when an item is created, create an item in
// another project with a fixed field value (e.g. policy kind KASKO), the
// source's title and some of its fields, linked to it ("relates").

// validateCreateLinked checks a create_linked action at rule save time.
func validateCreateLinked(ctx context.Context, q querier, wsID uuid.UUID, path, trigger string, a Action) error {
	if trigger != TriggerItemCreated {
		return invalid(path+".type", "create_linked is only allowed on item.created")
	}
	if !projectKeyRe.MatchString(a.Project) {
		return invalid(path+".project", "must be a project key")
	}
	var archived bool
	err := q.QueryRow(ctx, `SELECT archived_at IS NOT NULL OR deletion_requested_at IS NOT NULL
		FROM projects WHERE workspace_id = $1 AND key = $2`, wsID, a.Project).Scan(&archived)
	if errors.Is(err, pgx.ErrNoRows) {
		return invalid(path+".project", "unknown project")
	}
	if err != nil {
		return err
	}
	if archived {
		return invalid(path+".project", "project is archived")
	}
	if !fieldKeyRe.MatchString(a.Key) {
		return invalid(path+".key", "must be a field key")
	}
	var typ string
	err = q.QueryRow(ctx, `SELECT field_type FROM field_definitions WHERE workspace_id = $1 AND key = $2 AND archived_at IS NULL`,
		wsID, a.Key).Scan(&typ)
	if errors.Is(err, pgx.ErrNoRows) {
		return invalid(path+".key", "unknown field")
	}
	if err != nil {
		return err
	}
	if typ == FieldFormula {
		return invalid(path+".key", "a formula field cannot be set")
	}
	if len(a.Value) == 0 || len(a.Value) > maxConditionValue || string(a.Value) == "null" || string(a.Value) == `""` {
		return invalid(path+".value", "is required")
	}
	if len(a.Fields) > maxCopyFields {
		return invalid(path+".fields", "at most %d fields", maxCopyFields)
	}
	for i, k := range a.Fields {
		if !fieldKeyRe.MatchString(k) {
			return invalid(fmt.Sprintf("%s.fields[%d]", path, i), "must be a field key")
		}
		if k == a.Key {
			return invalid(fmt.Sprintf("%s.fields[%d]", path, i), "the fixed field cannot be copied")
		}
		if slices.Index(a.Fields, k) != i {
			return invalid(fmt.Sprintf("%s.fields[%d]", path, i), "duplicate field %q", k)
		}
	}
	if len(a.Fields) > 0 {
		var n int
		if err := q.QueryRow(ctx, `SELECT count(*) FROM field_definitions WHERE workspace_id = $1 AND key = ANY($2)
			AND archived_at IS NULL AND field_type <> 'formula'`, wsID, a.Fields).Scan(&n); err != nil {
			return err
		}
		if n != len(a.Fields) {
			return invalid(path+".fields", "unknown or computed field")
		}
	}
	return nil
}

// CreateLinkedParams is one create_linked action applied to its source.
type CreateLinkedParams struct {
	WorkspaceID uuid.UUID
	SourceID    uuid.UUID
	ProjectKey  string
	Key         string
	Value       json.RawMessage
	// Src: the source's field values; Fields: the ones copied.
	Src    map[string]any
	Fields []string
}

// CreateLinkedItem creates the linked item of a create_linked action
// unless the source already has a live linked item in that project with the
// fixed value (a retried job, a renewed period): created is false then.
// It runs as the system. ErrNotFound: the project is gone or archived, or
// the source was deleted meanwhile.
//
// An advisory lock on (source, project, key, value) and the check inside
// it keep a retried and a running job from creating it twice; the source is
// locked so it cannot be deleted while it gets linked.
func (s *Store) CreateLinkedItem(ctx context.Context, p CreateLinkedParams) (item Item, created bool, err error) {
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		var projectID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM projects WHERE workspace_id = $1 AND key = $2
			AND archived_at IS NULL AND deletion_requested_at IS NULL`, p.WorkspaceID, p.ProjectKey).Scan(&projectID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1 || ':' || $2 || ':' || $3 || ':' || $4, 0))`,
			p.SourceID.String(), projectID.String(), p.Key, string(p.Value)); err != nil {
			return err
		}
		var srcProject uuid.UUID
		err = tx.QueryRow(ctx, `SELECT project_id FROM items WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL FOR UPDATE`,
			p.WorkspaceID, p.SourceID).Scan(&srcProject)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if srcProject == projectID {
			return nil // never within the source's own project
		}
		var exists bool
		var links int
		if err := tx.QueryRow(ctx, `SELECT
				EXISTS (SELECT 1 FROM item_links l
					JOIN items o ON o.id = CASE WHEN l.source_id = $2 THEN l.target_id ELSE l.source_id END
					WHERE (l.source_id = $2 OR l.target_id = $2) AND l.type = 'relates'
					  AND o.project_id = $3 AND o.deleted_at IS NULL AND o.fields @> jsonb_build_object($4::text, $5::jsonb)),
				(SELECT count(*) FROM item_links WHERE source_id = $2 OR target_id = $2)
			FROM workspaces WHERE id = $1`,
			p.WorkspaceID, p.SourceID, projectID, p.Key, string(p.Value)).Scan(&exists, &links); err != nil {
			return err
		}
		if exists {
			return nil
		}
		if links >= MaxLinksPerItem {
			return invalid("source", "an item can have at most %d links", MaxLinksPerItem)
		}

		typeKey, bound, err := targetType(ctx, tx, p.WorkspaceID, projectID)
		if err != nil {
			return err
		}
		if typeKey != "" && !bound[p.Key] {
			return invalid("key", "the target item type does not use field %q", p.Key)
		}
		values := map[string]json.RawMessage{p.Key: p.Value}
		for _, k := range p.Fields {
			v, ok := p.Src[k]
			if !ok || v == nil || (typeKey != "" && !bound[k]) {
				continue
			}
			b, err := json.Marshal(v)
			if err != nil {
				return err
			}
			values[k] = b
		}
		var title string
		if err := tx.QueryRow(ctx, `SELECT title FROM items WHERE id = $1`, p.SourceID).Scan(&title); err != nil {
			return err
		}
		item, err = createItemTx(ctx, tx, CreateItemParams{
			WorkspaceID: p.WorkspaceID, ProjectID: projectID, Title: title, TypeKey: typeKey, Fields: values,
		}, nil)
		if err != nil {
			return err
		}
		// The new item is the link's source, as when a person links a
		// policy to its lease from the policy.
		id := newID()
		if _, err := tx.Exec(ctx, `INSERT INTO item_links (id, workspace_id, source_id, target_id, type)
			VALUES ($1, $2, $3, $4, $5)`, id, p.WorkspaceID, item.ID, p.SourceID, LinkRelates); err != nil {
			return err
		}
		if err := linkEvents(ctx, tx, p.WorkspaceID, uuid.Nil, "link.added", id, LinkRelates, item.ID, p.SourceID); err != nil {
			return err
		}
		created = true
		return nil
	})
	return item, created, err
}
