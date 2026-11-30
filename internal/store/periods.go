package store

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PeriodCell is one period item shown in a row's year tab (ADR-0075).
type PeriodCell struct {
	Row        int64          `json:"row"`   // the row's item number
	Year       int            `json:"year"`  // 1 = the first period of its renewal chain
	Group      string         `json:"group"` // the group field's choice ID ("" when unset)
	ProjectKey string         `json:"project_key"`
	Number     int64          `json:"number"`
	Category   string         `json:"category"`
	Version    int            `json:"version"` // for edits from the year tab (ADR-0076)
	Fields     map[string]any `json:"fields"`
}

// PeriodTable is everything a project's year tabs show.
type PeriodTable struct {
	Config *PeriodsConfig `json:"config"`
	Years  int            `json:"years"`
	Cells  []PeriodCell   `json:"cells"`
}

const maxPeriodCells = 5000

// ProjectPeriods returns, for a project with periods configured, the period
// items linked ("relates") to its live items, each with its year: its place
// in its renewal chain (ADR-0073). A viewer who cannot see the periods'
// project gets the configuration and no cells.
func (s *Store) ProjectPeriods(ctx context.Context, wsID, projectID uuid.UUID, v Viewer) (PeriodTable, error) {
	rules, err := s.GetProjectRules(ctx, wsID, projectID)
	if err != nil {
		return PeriodTable{}, err
	}
	out := PeriodTable{Config: rules.Periods, Cells: []PeriodCell{}}
	if rules.Periods == nil {
		return out, nil
	}
	var visible bool
	err = s.pool.QueryRow(ctx, `SELECT `+visibleProjectFor("p", "$3", "$4")+` FROM projects p
		WHERE p.id = $1 AND p.workspace_id = $2 AND p.archived_at IS NULL`,
		rules.Periods.Project, wsID, v.UserID, RoleAtLeast(v.Role, RoleAdmin)).Scan(&visible)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !visible) {
		return out, nil
	}
	if err != nil {
		return PeriodTable{}, err
	}
	rows, err := s.pool.Query(ctx, `
		WITH RECURSIVE rws AS (
			SELECT id, number FROM items WHERE workspace_id = $1 AND project_id = $2 AND deleted_at IS NULL
		), pol AS (
			SELECT DISTINCT r.number AS row_no, o.id
			FROM rws r
			JOIN item_links l ON (l.source_id = r.id OR l.target_id = r.id) AND l.type = 'relates'
			JOIN items o ON o.id = CASE WHEN l.source_id = r.id THEN l.target_id ELSE l.source_id END
			 AND o.project_id = $3 AND o.deleted_at IS NULL
		), anc(start, cur, d) AS (
			SELECT id, id, 0 FROM (SELECT DISTINCT id FROM pol) x
			UNION ALL
			SELECT a.start, dr.item_id, a.d + 1 FROM anc a JOIN date_renewals dr ON dr.new_item_id = a.cur WHERE a.d < 100
		), depth AS (
			SELECT start AS id, max(d) AS d FROM anc GROUP BY start
		)
		SELECT pol.row_no, depth.d + 1, COALESCE(o.fields->>$4, ''), p.key, o.number, st.category, o.version, o.fields
		FROM pol
		JOIN depth ON depth.id = pol.id
		JOIN items o ON o.id = pol.id
		JOIN projects p ON p.id = o.project_id
		JOIN statuses st ON st.id = o.status_id
		ORDER BY pol.row_no, depth.d, o.created_at
		LIMIT $5`, wsID, projectID, rules.Periods.Project, rules.Periods.GroupField, maxPeriodCells)
	if err != nil {
		return PeriodTable{}, err
	}
	out.Cells, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (PeriodCell, error) {
		var c PeriodCell
		return c, r.Scan(&c.Row, &c.Year, &c.Group, &c.ProjectKey, &c.Number, &c.Category, &c.Version, &c.Fields)
	})
	if err != nil {
		return PeriodTable{}, err
	}
	for _, c := range out.Cells {
		out.Years = max(out.Years, c.Year)
	}
	return out, nil
}
