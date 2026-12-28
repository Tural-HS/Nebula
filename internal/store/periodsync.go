package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Tural-HS/Nebula/internal/opt"
)

// Period sync (ADR-0080): a row project with periods.sync is the source of
// its period items. After a row changes, its mapped fields are written to
// the current period item of each group (one-way): created and linked when
// missing, updated when they differ, renewed (the old one closed, a new
// one linked into its chain) when the row's end date passes the current
// period's by months; a smaller move corrects the current one.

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
func choiceLabels(ctx context.Context, tx querier, wsID uuid.UUID) (map[string]map[string]string, error) {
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
	want, hasValue := groupValues(defs, fs, rowFields)
	curID, curNumber, curVersion, curFields, err := currentPeriod(ctx, tx, rowID, cfg, group)
	if errors.Is(err, pgx.ErrNoRows) {
		if !hasValue {
			return 0, nil // nothing to keep yet: no empty period items
		}
		return createPeriod(ctx, tx, wsID, rowID, uuid.Nil, title, cfg, group, want, true)
	}
	if err != nil {
		return 0, err
	}

	// A much later end date on the row is the next period (a renewed
	// policy); a slightly later one corrects the current period.
	endMoved := false
	if cfg.End != "" {
		start := ""
		if cfg.Advance != nil && cfg.Advance.Start != "" {
			start = anyText(want[cfg.Advance.Start])
		}
		newEnd, oldEnd := anyText(want[cfg.End]), anyText(curFields[cfg.End])
		if startsNextPeriod(oldEnd, newEnd, start) {
			return createPeriod(ctx, tx, wsID, rowID, curID, title, cfg, group, want, true)
		}
		endMoved = newEnd != "" && newEnd != oldEnd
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
	if endMoved {
		// The current period has no live successor, so a renewal claim on it
		// is from a deleted or refused one, for the old end date. With a new
		// end date the period may be renewed again.
		if _, err := sp.Exec(ctx, `DELETE FROM date_renewals WHERE item_id = $1 AND field_key = $2`, curID, cfg.End); err != nil {
			_ = sp.Rollback(ctx)
			return 0, err
		}
	}
	return 1, sp.Commit(ctx)
}

// minPeriodMonths: an end date moved later by less than this corrects the
// period instead of starting the next one. The shortest policy is 6 months.
const minPeriodMonths = 3

// startsNextPeriod reports whether a row's new end date is the next period's
// rather than a correction of the current one: at least minPeriodMonths
// later, or with a start date on or after the current end.
func startsNextPeriod(oldEnd, newEnd, start string) bool {
	if oldEnd == "" || newEnd <= oldEnd {
		return false
	}
	if start >= oldEnd {
		return true
	}
	o, err1 := time.Parse(time.DateOnly, oldEnd)
	n, err2 := time.Parse(time.DateOnly, newEnd)
	if err1 != nil || err2 != nil {
		return true
	}
	return !n.Before(addMonths(o, minPeriodMonths))
}

// groupValues maps a row's fields of one group to the period fields;
// hasValue reports whether any is set.
func groupValues(defs map[string]map[string]string, fs []syncedField, rowFields map[string]any) (want map[string]any, hasValue bool) {
	want = map[string]any{}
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
	return want, hasValue
}

// currentPeriod locks a row's current period item of a group: linked to
// the row, of this group, with no successor in its renewal chain; the
// newest if there are several. pgx.ErrNoRows when there is none.
func currentPeriod(ctx context.Context, tx pgx.Tx, rowID uuid.UUID, cfg PeriodsConfig, group string) (id uuid.UUID, number int64, version int, fields map[string]any, err error) {
	err = tx.QueryRow(ctx, `
		SELECT o.id, o.number, o.version, o.fields FROM item_links l
		JOIN items o ON o.id = CASE WHEN l.source_id = $1 THEN l.target_id ELSE l.source_id END
		WHERE (l.source_id = $1 OR l.target_id = $1) AND l.type = 'relates'
		  AND o.project_id = $2 AND o.deleted_at IS NULL AND o.fields->>$3 = $4
		  AND NOT EXISTS (SELECT 1 FROM date_renewals dr JOIN items n ON n.id = dr.new_item_id AND n.deleted_at IS NULL
			WHERE dr.item_id = o.id)
		ORDER BY o.created_at DESC, o.number DESC LIMIT 1 FOR UPDATE OF o`,
		rowID, cfg.Project, cfg.GroupField, group).Scan(&id, &number, &version, &fields)
	return id, number, version, fields, err
}

// NextPeriodParams starts a row's next period of one group from a year tab.
type NextPeriodParams struct {
	WorkspaceID uuid.UUID
	ProjectID   uuid.UUID
	Number      int64
	ActorID     uuid.UUID
	Version     int    // the row's version
	Field       string // a mapped row field
	Value       json.RawMessage
}

// StartNextPeriod (ADR-0086): a value typed into a group's cell in the year
// after its current period starts that year by hand. The current period
// item keeps its values (it is the earlier year's history); the row's
// fields of the group become the new year's (the typed value, the rest
// empty), and a new period item with them succeeds the current one. The
// row stays the source, so the sync that follows the row edit is a no-op.
func (s *Store) StartNextPeriod(ctx context.Context, p NextPeriodParams) (Item, error) {
	rules, err := s.GetProjectRules(ctx, p.WorkspaceID, p.ProjectID)
	if err != nil {
		return Item{}, err
	}
	cfg := rules.Periods
	if cfg == nil || !cfg.Sync || cfg.End == "" {
		return Item{}, invalid("field", "the project has no synced periods")
	}
	group := ""
	for _, m := range cfg.Map {
		if m.Field == p.Field {
			group = m.Group
		}
	}
	if group == "" {
		return Item{}, invalid("field", "is not a period column")
	}
	var fs []syncedField
	updates := map[string]json.RawMessage{}
	for _, m := range cfg.Map {
		if m.Group == group {
			fs = append(fs, syncedField{row: m.Field, period: m.From})
			updates[m.Field] = json.RawMessage("null")
		}
	}
	if len(p.Value) == 0 || bytes.Equal(bytes.TrimSpace(p.Value), []byte("null")) {
		return Item{}, invalid("value", "is required")
	}
	updates[p.Field] = p.Value
	up := UpdateItemParams{WorkspaceID: p.WorkspaceID, ProjectID: p.ProjectID, Number: p.Number, ActorID: p.ActorID,
		Version: p.Version, Fields: opt.Of(updates)}
	in, err := checkUpdate(up)
	if err != nil {
		return Item{}, err
	}
	var row Item
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		var rowID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM items WHERE workspace_id = $1 AND project_id = $2 AND number = $3 AND deleted_at IS NULL`,
			p.WorkspaceID, p.ProjectID, p.Number).Scan(&rowID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('period-sync:' || $1, 0))`, rowID.String()); err != nil {
			return err
		}
		curID, _, _, _, err := currentPeriod(ctx, tx, rowID, *cfg, group)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid("field", "the group has no period yet: fill it in the first year")
		}
		if err != nil {
			return err
		}
		if row, _, err = updateItemTx(ctx, tx, up, in, nil); err != nil {
			return err
		}
		defs, err := choiceLabels(ctx, tx, p.WorkspaceID)
		if err != nil {
			return err
		}
		want, _ := groupValues(defs, fs, row.Fields)
		n, err := createPeriod(ctx, tx, p.WorkspaceID, rowID, curID, row.Title, *cfg, group, want, true)
		if err != nil {
			return err
		}
		if n == 0 {
			return invalid("field", "the period project does not accept the new period")
		}
		return nil
	})
	return row, err
}

// createPeriod creates a period item for the row: the row's title, the
// group and the synced values. With prev, it is prev's successor: recorded
// in the renewal chain, linked like prev, and prev is closed (closePrev) or
// left open until its end (ADR-0143).
func createPeriod(ctx context.Context, tx pgx.Tx, wsID, rowID, prev uuid.UUID, title string,
	cfg PeriodsConfig, group string, want map[string]any, closePrev bool) (int, error) {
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
	if !closePrev {
		return 1, nil
	}
	return 1, closeRenewed(ctx, tx, wsID, cfg.Project, prev)
}

// sameJSON: two field values encode the same (nil and a missing value too).
func sameJSON(a, b any) bool {
	x, err1 := json.Marshal(a)
	y, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && bytes.Equal(x, y)
}
