package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Filters on year columns (ADR-0083 addendum). A mapped column shows a value
// for every year, the row itself holds only the newest one. A filter on such
// a column finds the row when any of its years matches. Filters on several
// columns of one group (KASKO's insurer and end date) must match in the same
// year.

// listFieldConditions builds the item list's field filters: mapped columns
// look at every year, all others at the row's own fields.
func (s *Store) listFieldConditions(ctx context.Context, p ListItemsParams) ([]fieldCond, error) {
	if len(p.FieldFilters) == 0 {
		return nil, nil
	}
	// Every filter is checked first, whichever way it is applied.
	own, err := fieldFilterConditions(ctx, s.pool, p.WorkspaceID, p.FieldFilters)
	if err != nil {
		return nil, err
	}
	cfg, err := s.filterPeriods(ctx, p)
	if err != nil || cfg == nil {
		return own, err
	}
	rest := map[string]string{}
	byGroup := map[string][]PeriodMap{}
	for key, v := range p.FieldFilters {
		i := slices.IndexFunc(cfg.Map, func(m PeriodMap) bool { return m.Field == key })
		if i < 0 {
			rest[key] = v
			continue
		}
		byGroup[cfg.Map[i].Group] = append(byGroup[cfg.Map[i].Group], cfg.Map[i])
	}
	if len(byGroup) == 0 {
		return own, nil
	}
	out, err := fieldFilterConditions(ctx, s.pool, p.WorkspaceID, rest)
	if err != nil {
		return nil, err
	}
	labels, err := choiceLabels(ctx, s.pool, p.WorkspaceID)
	if err != nil {
		return nil, err
	}
	for group, maps := range byGroup {
		c, err := s.groupCondition(ctx, p, *cfg, group, maps, labels)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// filterPeriods returns the project's column map, or nil when it has none or
// the viewer cannot see the periods' project (its values must not leak
// through a filter; the table shows such a viewer no years either).
func (s *Store) filterPeriods(ctx context.Context, p ListItemsParams) (*PeriodsConfig, error) {
	if p.Viewer == nil {
		return nil, nil
	}
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT periods FROM project_rules
		WHERE workspace_id = $1 AND project_id = $2 AND periods IS NOT NULL`, p.WorkspaceID, p.ProjectID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cfg PeriodsConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	if len(cfg.Map) == 0 {
		return nil, nil
	}
	visible, err := s.periodsVisible(ctx, p.WorkspaceID, cfg.Project, *p.Viewer)
	if err != nil || !visible {
		return nil, err
	}
	return &cfg, nil
}

// periodsVisible reports whether the viewer sees the periods' project.
func (s *Store) periodsVisible(ctx context.Context, wsID, projectID uuid.UUID, v Viewer) (bool, error) {
	var visible bool
	err := s.pool.QueryRow(ctx, `SELECT `+visibleProjectFor("p", "$3", "$4")+` FROM projects p
		WHERE p.id = $1 AND p.workspace_id = $2 AND p.archived_at IS NULL`,
		projectID, wsID, v.UserID, RoleAtLeast(v.Role, RoleAdmin)).Scan(&visible)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return visible, err
}

// groupCondition: the row's own values match every filter of the group, or
// one linked period item of the group does.
func (s *Store) groupCondition(ctx context.Context, p ListItemsParams, cfg PeriodsConfig, group string, maps []PeriodMap,
	labels map[string]map[string]string) (fieldCond, error) {
	rowFilters, periodFilters := map[string]string{}, map[string]string{}
	inPeriods := true
	for _, m := range maps {
		v := p.FieldFilters[m.Field]
		rowFilters[m.Field] = v
		pv, ok := periodFilterValue(labels, m, v)
		if _, twice := periodFilters[m.From]; !ok || twice {
			inPeriods = false
			continue
		}
		periodFilters[m.From] = pv
	}
	own, err := fieldFilterConditions(ctx, s.pool, p.WorkspaceID, rowFilters)
	if err != nil {
		return fieldCond{}, err
	}
	out := joinConds(own)
	if !inPeriods {
		return out, nil
	}
	conds, err := fieldFilterConditions(ctx, s.pool, p.WorkspaceID, periodFilters)
	if err != nil {
		return fieldCond{}, err
	}
	year := joinConds(conds)
	return fieldCond{
		SQL: "(" + out.SQL + ` OR EXISTS (SELECT 1 FROM item_links pl
			JOIN items per ON per.id = CASE WHEN pl.source_id = i.id THEN pl.target_id ELSE pl.source_id END
			WHERE (pl.source_id = i.id OR pl.target_id = i.id) AND pl.type = 'relates'
			  AND per.project_id = ?::uuid AND per.deleted_at IS NULL AND per.fields ->> ?::text = ?::text
			  AND ` + strings.ReplaceAll(year.SQL, "i.fields", "per.fields") + "))",
		Args: append(append(out.Args, cfg.Project, cfg.GroupField, group), year.Args...),
	}, nil
}

func joinConds(conds []fieldCond) fieldCond {
	var sql []string
	var args []any
	for _, c := range conds {
		sql = append(sql, "("+c.SQL+")")
		args = append(args, c.Args...)
	}
	return fieldCond{SQL: "(" + strings.Join(sql, " AND ") + ")", Args: args}
}

// periodFilterValue is a filter on a row's column for the period item's
// field. Two select fields have their own choice IDs, matched by label as
// the sync does; false when the period field has none of the choices.
func periodFilterValue(labels map[string]map[string]string, m PeriodMap, v string) (string, bool) {
	_, sel := labels[m.Field]
	if m.Field == m.From || !sel || v == FilterEmpty || v == FilterSet {
		return v, true
	}
	rest, many := strings.CutPrefix(v, "in:")
	var ids []string
	for id := range strings.SplitSeq(rest, ",") {
		if to, ok := convert(labels, m.Field, m.From, strings.TrimSpace(id)).(string); ok {
			ids = append(ids, to)
		}
	}
	if len(ids) == 0 {
		return "", false
	}
	if many {
		return "in:" + strings.Join(ids, ","), true
	}
	return ids[0], true
}
