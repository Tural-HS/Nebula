package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Tural-HS/Nebula/internal/opt"
)

// Period sync (ADR-0080): a row project with periods.sync is the source of
// its period items. After a row changes, its mapped fields are written to
// the current period item of each group (one-way): created and linked when
// missing, updated when they differ, renewed (the old one closed, a new
// one linked into its chain) when the row's end date passes the current
// period's.

// syncedField is one row field written to a period field.
type syncedField struct{ row, period string }

// SyncPeriods syncs one row item. changed counts the period items created,
// renewed or updated. A row of a project without a synced config, or a
// deleted row, is a no-op.
func (s *Store) SyncPeriods(ctx context.Context, wsID, itemID uuid.UUID) (changed int, err error) {
	var projectID uuid.UUID
	var raw []byte
	err = s.pool.QueryRow(ctx, `SELECT i.project_id, r.periods FROM items i
		JOIN project_rules r ON r.project_id = i.project_id
		WHERE i.workspace_id = $1 AND i.id = $2 AND i.deleted_at IS NULL AND r.periods IS NOT NULL`, wsID, itemID).Scan(&projectID, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var cfg PeriodsConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return 0, err
	}
	if !cfg.Sync || len(cfg.Map) == 0 {
		return 0, nil
	}
	groups := []string{}
	byGroup := map[string][]syncedField{}
	for _, m := range cfg.Map {
		if _, ok := byGroup[m.Group]; !ok {
			groups = append(groups, m.Group)
		}
		byGroup[m.Group] = append(byGroup[m.Group], syncedField{row: m.Field, period: m.From})
	}
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		// One sync of a row at a time: two quick edits must not both create
		// the missing period item.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('period-sync:' || $1, 0))`, itemID.String()); err != nil {
			return err
		}
		var title string
		var fields map[string]any
		err := tx.QueryRow(ctx, `SELECT title, fields FROM items WHERE id = $1 AND deleted_at IS NULL`, itemID).Scan(&title, &fields)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		defs, err := choiceLabels(ctx, tx, wsID)
		if err != nil {
			return err
		}
		for _, g := range groups {
			n, err := syncGroup(ctx, tx, wsID, itemID, title, fields, cfg, g, byGroup[g], defs)
			if err != nil {
				return err
			}
			changed += n
		}
		return nil
	})
	return changed, err
}

// choiceLabels maps each select field to its choices (ID -> label), so a
// value moves between two select fields by label.
func choiceLabels(ctx context.Context, tx pgx.Tx, wsID uuid.UUID) (map[string]map[string]string, error) {
	rows, err := tx.Query(ctx, `SELECT key, options FROM field_definitions
		WHERE workspace_id = $1 AND field_type = 'select' AND archived_at IS NULL`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]string{}
	for rows.Next() {
		var key string
		var o FieldOptions
		if err := rows.Scan(&key, &o); err != nil {
			return nil, err
		}
		m := map[string]string{}
		for _, c := range o.Choices {
			if !c.Archived {
				m[c.ID] = c.Label
			}
		}
		out[key] = m
	}
	return out, rows.Err()
}

// convert is a row value for a period field: as is, or for two different
// select fields the choice with the same label (nil when there is none).
func convert(defs map[string]map[string]string, from, to string, v any) any {
	if v == nil || from == to {
		return v
	}
	src, srcSel := defs[from]
	dst, dstSel := defs[to]
	if !srcSel && !dstSel {
		return v
	}
	id, ok := v.(string)
	if !srcSel || !dstSel || !ok {
		return nil
	}
	label := src[id]
	for did, l := range dst {
		if label != "" && l == label {
			return did
		}
	}
	return nil
}

// syncGroup syncs one group (e.g. KASKO) of a row.
func syncGroup(ctx context.Context, tx pgx.Tx, wsID, rowID uuid.UUID, title string, rowFields map[string]any,
	cfg PeriodsConfig, group string, fs []syncedField, defs map[string]map[string]string) (int, error) {
	want := map[string]any{}
	hasValue := false
	for _, f := range fs {
		v := convert(defs, f.row, f.period, rowFields[f.row])
		if s, ok := v.(string); ok && s == "" {
			v = nil
		}
		want[f.period] = v
		if v != nil {
			hasValue = true
		}
	}

	// The current period item: linked to the row, of this group, with no
	// successor in its renewal chain; the newest if there are several.
	var (
		curID      uuid.UUID
		curNumber  int64
		curVersion int
		curFields  map[string]any
	)
	err := tx.QueryRow(ctx, `
		SELECT o.id, o.number, o.version, o.fields FROM item_links l
		JOIN items o ON o.id = CASE WHEN l.source_id = $1 THEN l.target_id ELSE l.source_id END
		WHERE (l.source_id = $1 OR l.target_id = $1) AND l.type = 'relates'
		  AND o.project_id = $2 AND o.deleted_at IS NULL AND o.fields->>$3 = $4
		  AND NOT EXISTS (SELECT 1 FROM date_renewals dr JOIN items n ON n.id = dr.new_item_id AND n.deleted_at IS NULL
			WHERE dr.item_id = o.id)
		ORDER BY o.created_at DESC, o.number DESC LIMIT 1 FOR UPDATE OF o`,
		rowID, cfg.Project, cfg.GroupField, group).Scan(&curID, &curNumber, &curVersion, &curFields)
	if errors.Is(err, pgx.ErrNoRows) {
		if !hasValue {
			return 0, nil // nothing to keep yet: no empty period items
		}
		return createPeriod(ctx, tx, wsID, rowID, uuid.Nil, title, cfg, group, want)
	}
	if err != nil {
		return 0, err
	}

	// A later end date on the row is the next period (a renewed policy).
	if cfg.End != "" {
		newEnd, _ := want[cfg.End].(string)
		oldEnd, _ := curFields[cfg.End].(string)
		if newEnd != "" && oldEnd != "" && newEnd > oldEnd {
			return createPeriod(ctx, tx, wsID, rowID, curID, title, cfg, group, want)
		}
	}

	patch := map[string]json.RawMessage{}
	for k, v := range want {
		if sameJSON(v, curFields[k]) {
			continue
		}
		b, err := json.Marshal(v)
		if err != nil {
			return 0, err
		}
		patch[k] = b
	}
	if len(patch) == 0 {
		return 0, nil
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return 0, err
	}
	p := UpdateItemParams{WorkspaceID: wsID, ProjectID: cfg.Project, Number: curNumber, Version: curVersion, Fields: opt.Of(patch)}
	in, err := checkUpdate(p)
	if err == nil {
		_, _, err = updateItemTx(ctx, sp, p, in, nil)
	}
	if err != nil {
		_ = sp.Rollback(ctx)
		var ve *ValidationError
		var ce *ConflictError
		var fe *ForbiddenError
		if errors.As(err, &ve) || errors.As(err, &ce) || errors.As(err, &fe) {
			return 0, nil // the period item refuses it (e.g. approval lock); the next row edit retries
		}
		return 0, err
	}
	return 1, sp.Commit(ctx)
}

// createPeriod creates a period item for the row: the row's title, the
// group and the synced values. With prev, it is prev's successor: recorded
// in the renewal chain, linked like prev, and prev is closed.
func createPeriod(ctx context.Context, tx pgx.Tx, wsID, rowID, prev uuid.UUID, title string,
	cfg PeriodsConfig, group string, want map[string]any) (int, error) {
	typeKey, bound, err := targetType(ctx, tx, wsID, cfg.Project)
	if err != nil {
		return 0, err
	}
	values := map[string]json.RawMessage{}
	keys := []string{cfg.GroupField}
	for k := range want {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		v := want[k]
		if k == cfg.GroupField {
			v = group
		}
		if v == nil || (typeKey != "" && !bound[k]) {
			continue
		}
		b, err := json.Marshal(v)
		if err != nil {
			return 0, err
		}
		values[k] = b
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return 0, err
	}
	meta := map[string]any{"period_sync": rowID}
	if prev != uuid.Nil {
		meta[renewedFromKey] = prev
	}
	item, err := createItemTx(ctx, sp, CreateItemParams{WorkspaceID: wsID, ProjectID: cfg.Project, Title: title, TypeKey: typeKey, Fields: values}, meta)
	if err != nil {
		_ = sp.Rollback(ctx)
		var ve *ValidationError
		if errors.As(err, &ve) || errors.Is(err, ErrNotFound) {
			return 0, nil // the period project does not accept it (e.g. a required field)
		}
		return 0, err
	}
	if err := sp.Commit(ctx); err != nil {
		return 0, err
	}
	if prev == uuid.Nil {
		id := newID()
		if _, err := tx.Exec(ctx, `INSERT INTO item_links (id, workspace_id, source_id, target_id, type)
			VALUES ($1, $2, $3, $4, 'relates')`, id, wsID, item.ID, rowID); err != nil {
			return 0, err
		}
		return 1, linkEvents(ctx, tx, wsID, uuid.Nil, "link.added", id, LinkRelates, item.ID, rowID)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO date_renewals (item_id, field_key, new_item_id) VALUES ($1, $2, $3)
		ON CONFLICT (item_id, field_key) DO UPDATE SET new_item_id = EXCLUDED.new_item_id`, prev, cfg.End, item.ID); err != nil {
		return 0, err
	}
	if err := linkRenewal(ctx, tx, wsID, prev, item.ID); err != nil {
		return 0, err
	}
	return 1, closeRenewed(ctx, tx, wsID, cfg.Project, prev)
}

// sameJSON: two field values encode the same (nil and a missing value too).
func sameJSON(a, b any) bool {
	x, err1 := json.Marshal(a)
	y, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && bytes.Equal(x, y)
}
