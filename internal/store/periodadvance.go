package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Tural-HS/Nebula/internal/opt"
)

// maxAdvancePerRun bounds one scheduler run of AdvancePeriods.
const maxAdvancePerRun = 100

// AdvancePeriods starts the next period of synced rows ahead of the current
// period's end (ADR-0143): for every project whose periods config has an
// advance, each open, live, not passive row whose current period of a group
// ends within the advance's days (or has ended) and was never renewed gets
// its next period. Returns the number of periods started.
func (s *Store) AdvancePeriods(ctx context.Context) (int, error) {
	ctx = withSystem(ctx)
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT row.workspace_id, row.project_id, row.id, o.fields->>(r.periods->>'group_field'), row.created_at
		FROM project_rules r
		JOIN projects p ON p.id = r.project_id AND p.archived_at IS NULL
		JOIN workspaces w ON w.id = r.workspace_id AND w.archived_at IS NULL
		JOIN items row ON row.project_id = r.project_id AND row.deleted_at IS NULL AND row.passive_at IS NULL
		JOIN statuses rs ON rs.id = row.status_id AND rs.category NOT IN ('done', 'canceled')
		JOIN item_links l ON (l.source_id = row.id OR l.target_id = row.id) AND l.type = 'relates'
		JOIN items o ON o.id = CASE WHEN l.source_id = row.id THEN l.target_id ELSE l.source_id END
			AND o.project_id = (r.periods->>'project')::uuid AND o.deleted_at IS NULL
		JOIN statuses os ON os.id = o.status_id AND os.category <> 'canceled'
		WHERE r.periods->>'sync' = 'true' AND jsonb_typeof(r.periods->'advance') = 'object'
		  AND COALESCE(r.periods->>'end', '') <> ''
		  AND (o.fields->>(r.periods->>'end')) ~ '^\d{4}-\d{2}-\d{2}$'
		  AND (o.fields->>(r.periods->>'end'))::date <= `+localToday+` + (r.periods->'advance'->>'days')::int
		  AND COALESCE(o.fields->>(r.periods->>'group_field'), '') <> ''
		  AND NOT EXISTS (SELECT 1 FROM date_renewals d WHERE d.item_id = o.id)
		ORDER BY row.created_at LIMIT $1`, maxAdvancePerRun)
	if err != nil {
		return 0, err
	}
	type cand struct {
		ws, project, row uuid.UUID
		group            string
	}
	cands, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (cand, error) {
		var c cand
		var created time.Time
		return c, r.Scan(&c.ws, &c.project, &c.row, &c.group, &created)
	})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, c := range cands {
		var made bool
		err := s.inTx(ctx, func(tx pgx.Tx) error {
			var err error
			made, err = s.advanceOne(ctx, tx, c.ws, c.project, c.row, c.group)
			return err
		})
		if err != nil {
			return n, err
		}
		if made {
			n++
		}
	}
	if err := s.closeEndedPeriods(ctx); err != nil {
		return n, err
	}
	if err := s.closeClosedRowPeriods(ctx); err != nil {
		return n, err
	}
	return n, nil
}

// closeClosedRowPeriods closes the open period items of rows that are done
// or canceled (ADR-0144): a closed lease's insurance cards end with it.
func (s *Store) closeClosedRowPeriods(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT o.workspace_id, o.project_id, o.id
		FROM project_rules r
		JOIN workspaces w ON w.id = r.workspace_id AND w.archived_at IS NULL
		JOIN items row ON row.project_id = r.project_id AND row.deleted_at IS NULL
		JOIN statuses rs ON rs.id = row.status_id AND rs.category IN ('done', 'canceled')
		JOIN item_links l ON (l.source_id = row.id OR l.target_id = row.id) AND l.type = 'relates'
		JOIN items o ON o.id = CASE WHEN l.source_id = row.id THEN l.target_id ELSE l.source_id END
			AND o.project_id = (r.periods->>'project')::uuid AND o.deleted_at IS NULL
		JOIN statuses os ON os.id = o.status_id AND os.category NOT IN ('done', 'canceled')
		WHERE r.periods->>'sync' = 'true' AND jsonb_typeof(r.periods->'advance') = 'object'
		LIMIT $1`, maxAdvancePerRun)
	if err != nil {
		return err
	}
	type open struct{ ws, project, item uuid.UUID }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (open, error) {
		var o open
		return o, r.Scan(&o.ws, &o.project, &o.item)
	})
	if err != nil {
		return err
	}
	for _, o := range list {
		if err := s.inTx(ctx, func(tx pgx.Tx) error {
			return closeRenewed(ctx, tx, o.ws, o.project, o.item)
		}); err != nil {
			return err
		}
	}
	return nil
}

// advanceOne starts one row's next period of one group. The current period
// is claimed in the renewal chain first: a row the next period cannot be
// written to (e.g. a required field) is claimed without a successor rather
// than retried every run.
func (s *Store) advanceOne(ctx context.Context, tx pgx.Tx, ws, project, rowID uuid.UUID, group string) (bool, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('period-sync:' || $1, 0))`, rowID.String()); err != nil {
		return false, err
	}
	var cfg *PeriodsConfig
	if err := tx.QueryRow(ctx, `SELECT periods FROM project_rules WHERE workspace_id = $1 AND project_id = $2`, ws, project).Scan(&cfg); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if cfg == nil || !cfg.Sync || cfg.End == "" || cfg.Advance == nil {
		return false, nil
	}
	a := *cfg.Advance
	var (
		number  int64
		version int
		title   string
		today   time.Time
	)
	err := tx.QueryRow(ctx, `SELECT i.number, i.version, i.title, `+localToday+`
		FROM items i JOIN workspaces w ON w.id = i.workspace_id JOIN statuses s ON s.id = i.status_id
		WHERE i.id = $1 AND i.deleted_at IS NULL AND i.passive_at IS NULL AND s.category NOT IN ('done', 'canceled')`, rowID).
		Scan(&number, &version, &title, &today)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	curID, _, _, cur, err := currentPeriod(ctx, tx, rowID, *cfg, group)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	end, err := time.Parse(time.DateOnly, anyText(cur[cfg.End]))
	if err != nil || end.After(today.AddDate(0, 0, a.Days)) {
		return false, nil
	}
	tag, err := tx.Exec(ctx, `INSERT INTO date_renewals (item_id, field_key) VALUES ($1, $2) ON CONFLICT DO NOTHING`, curID, cfg.End)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	start, startErr := time.Parse(time.DateOnly, anyText(cur[a.Start]))
	next := periodAfter(start, end, a.Start != "" && startErr == nil)

	defs, err := choiceLabels(ctx, tx, ws)
	if err != nil {
		return false, err
	}
	// The row's fields of the group become the new period's.
	var fs []syncedField
	updates := map[string]json.RawMessage{}
	for _, m := range cfg.Map {
		if m.Group != group {
			continue
		}
		fs = append(fs, syncedField{row: m.Field, period: m.From})
		var v any
		switch {
		case m.From == cfg.End:
			v = next.Format(time.DateOnly)
		case a.Start != "" && m.From == a.Start:
			v = end.Format(time.DateOnly)
		case a.Status != "" && m.From == a.Status:
			v = convert(defs, a.Status, m.Field, a.Pending)
		case slices.Contains(a.Keep, m.From):
			v = convert(defs, m.From, m.Field, cur[m.From])
		}
		b, err := json.Marshal(v)
		if err != nil {
			return false, err
		}
		updates[m.Field] = b
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return false, err
	}
	up := UpdateItemParams{WorkspaceID: ws, ProjectID: project, Number: number, Version: version, Fields: opt.Of(updates)}
	in, err := checkUpdate(up)
	var row Item
	if err == nil {
		row, _, err = updateItemTx(ctx, sp, up, in, nil)
	}
	if err != nil {
		_ = sp.Rollback(ctx)
		if refused(err) {
			return false, nil // claimed without a successor
		}
		return false, err
	}
	want, _ := groupValues(defs, fs, row.Fields)
	// Unmapped period fields of the period itself (e.g. a start date the
	// row has no column for) still carry the new period.
	want[cfg.End] = next.Format(time.DateOnly)
	if a.Start != "" {
		want[a.Start] = end.Format(time.DateOnly)
	}
	if a.Status != "" {
		want[a.Status] = a.Pending
	}
	for _, k := range a.Keep {
		if _, ok := want[k]; !ok && cur[k] != nil {
			want[k] = cur[k]
		}
	}
	made, err := createPeriod(ctx, sp, ws, rowID, curID, title, *cfg, group, want, false)
	if err != nil {
		_ = sp.Rollback(ctx)
		return false, err
	}
	if made == 0 {
		_ = sp.Rollback(ctx) // the row keeps the current period's values
		return false, nil
	}
	return true, sp.Commit(ctx)
}

// closeEndedPeriods closes the renewed periods left open by AdvancePeriods
// once their end date has passed (ADR-0143).
func (s *Store) closeEndedPeriods(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `
		SELECT o.workspace_id, o.project_id, o.id
		FROM project_rules r
		JOIN workspaces w ON w.id = r.workspace_id AND w.archived_at IS NULL
		JOIN items o ON o.project_id = (r.periods->>'project')::uuid AND o.deleted_at IS NULL
		JOIN statuses os ON os.id = o.status_id AND os.category NOT IN ('done', 'canceled')
		JOIN date_renewals d ON d.item_id = o.id AND d.new_item_id IS NOT NULL
		JOIN items n ON n.id = d.new_item_id AND n.deleted_at IS NULL
		WHERE jsonb_typeof(r.periods->'advance') = 'object'
		  AND (o.fields->>(r.periods->>'end')) ~ '^\d{4}-\d{2}-\d{2}$'
		  AND (o.fields->>(r.periods->>'end'))::date < `+localToday+`
		LIMIT $1`, maxAdvancePerRun)
	if err != nil {
		return err
	}
	type ended struct{ ws, project, item uuid.UUID }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ended, error) {
		var e ended
		return e, r.Scan(&e.ws, &e.project, &e.item)
	})
	if err != nil {
		return err
	}
	for _, e := range list {
		if err := s.inTx(ctx, func(tx pgx.Tx) error {
			return closeRenewed(ctx, tx, e.ws, e.project, e.item)
		}); err != nil {
			return err
		}
	}
	return nil
}

// refused: the write was refused by the workspace's rules, not failed.
func refused(err error) bool {
	var ve *ValidationError
	var ce *ConflictError
	var fe *ForbiddenError
	return errors.As(err, &ve) || errors.As(err, &ce) || errors.As(err, &fe) || errors.Is(err, ErrNotFound)
}

// anyText is a JSON string value as text ("" otherwise).
func anyText(v any) string {
	s, _ := v.(string)
	return s
}
