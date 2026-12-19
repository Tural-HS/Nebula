package store

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Tural-HS/Nebula/internal/opt"
)

// AlignedStart is one document whose start date AlignDocumentStarts set.
type AlignedStart struct {
	Key  string `json:"key"`
	From string `json:"from"`
	To   string `json:"to"`
}

// AlignDocumentStarts sets the start date field of the workspace's live
// issued documents to their day of issue (ADR-0145), the date the document
// itself carries, for documents issued before the start field meant that.
// The end date is kept. With apply false it only lists them. The change is
// the system's (the issued-period guard is a person's rule) and is
// recorded as item.updated.
func (s *Store) AlignDocumentStarts(ctx context.Context, wsID uuid.UUID, apply bool) ([]AlignedStart, error) {
	ctx = withSystem(ctx)
	var out []AlignedStart
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT i.project_id, i.number, i.version, p.key || '-' || i.number, t.start_field,
				COALESCE(i.fields->>t.start_field, ''), to_char((i.created_at AT TIME ZONE w.timezone)::date, 'YYYY-MM-DD')
			FROM document_issues d
			JOIN document_templates t ON t.id = d.template_id AND COALESCE(t.start_field, '') <> ''
			JOIN items i ON i.id = d.item_id AND i.deleted_at IS NULL
			JOIN projects p ON p.id = i.project_id
			JOIN statuses st ON st.id = i.status_id AND st.category <> 'canceled'
			JOIN workspaces w ON w.id = d.workspace_id
			WHERE d.workspace_id = $1
			  AND COALESCE(i.fields->>t.start_field, '') <> to_char((i.created_at AT TIME ZONE w.timezone)::date, 'YYYY-MM-DD')
			ORDER BY i.created_at FOR UPDATE OF i`, wsID)
		if err != nil {
			return err
		}
		type doc struct {
			project    uuid.UUID
			number     int64
			version    int
			key, field string
			from, to   string
		}
		docs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (doc, error) {
			var d doc
			return d, r.Scan(&d.project, &d.number, &d.version, &d.key, &d.field, &d.from, &d.to)
		})
		if err != nil {
			return err
		}
		for _, d := range docs {
			out = append(out, AlignedStart{Key: d.key, From: d.from, To: d.to})
			if !apply {
				continue
			}
			v, err := json.Marshal(d.to)
			if err != nil {
				return err
			}
			p := UpdateItemParams{WorkspaceID: wsID, ProjectID: d.project, Number: d.number, Version: d.version,
				Fields: opt.Of(map[string]json.RawMessage{d.field: v})}
			in, err := checkUpdate(p)
			if err != nil {
				return err
			}
			if _, _, err := updateItemTx(ctx, tx, p, in, nil); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}
