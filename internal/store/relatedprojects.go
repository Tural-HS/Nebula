package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Related projects (ADR-0122): a project page shows quick links to the
// projects that work together with it (REY → MAH → RSK, REY → ETB → RST).
// The group is derived from the setup: two projects are linked when one
// issues documents into the other (template source, register), a rule of
// one copies to, creates in or deletes from the other, a formula of one
// reads the other, or one shows the other's periods. Admins correct it per
// project with project_relations ('add' links two projects, 'hide' keeps a
// project off this project's strip). The group is everything reachable
// through those links, so all the projects of one chain list each other.

const (
	// maxRelatedProjects caps the strip (the current project included).
	maxRelatedProjects = 20
	// maxRelationSettings caps a project's added and hidden lists each.
	maxRelationSettings = 20
)

// RelatedProject is one entry of a project's related strip.
type RelatedProject struct {
	Key        string `json:"key"`
	Name       string `json:"name"`
	Visibility string `json:"visibility"`
	// Current: the project the strip is shown on.
	Current bool `json:"current"`
}

// RelationSettings is a project's own correction of its group (admins).
type RelationSettings struct {
	// Auto: the projects linked to this one directly by the setup.
	Auto []string `json:"auto"`
	// Added: linked by hand (both projects' groups join).
	Added []string `json:"added"`
	// Hidden: never shown on this project's strip.
	Hidden []string `json:"hidden"`
}

// relationGraph is the workspace's live projects and their links.
type relationGraph struct {
	byID  map[uuid.UUID]relNode
	byKey map[string]uuid.UUID
	auto  map[uuid.UUID]map[uuid.UUID]bool // derived links, both directions
	added map[uuid.UUID]map[uuid.UUID]bool // admin links, both directions
	// ownAdded: project -> the projects its own settings add.
	ownAdded map[uuid.UUID]map[uuid.UUID]bool
	hidden   map[uuid.UUID]map[uuid.UUID]bool // project -> hidden on its strip
}

type relNode struct {
	key, name, visibility string
	visible               bool
}

func link(m map[uuid.UUID]map[uuid.UUID]bool, a, b uuid.UUID) {
	if a == b {
		return
	}
	if m[a] == nil {
		m[a] = map[uuid.UUID]bool{}
	}
	m[a][b] = true
}

// derivedLinksSQL lists the project pairs the setup links, by id. Formula
// links bind to projects through their item type: a project whose default
// type carries the formula field reads the linked project.
const derivedLinksSQL = `
SELECT project_id, source_project_id FROM document_templates
 WHERE workspace_id = $1 AND archived_at IS NULL AND source_project_id IS NOT NULL
UNION
SELECT t.project_id, p.id FROM document_templates t
  JOIN projects p ON p.workspace_id = t.workspace_id AND p.key = t.register ->> 'project'
 WHERE t.workspace_id = $1 AND t.archived_at IS NULL AND t.register IS NOT NULL
UNION
SELECT p.id, l.id FROM field_definitions f
  JOIN item_type_fields itf ON itf.field_id = f.id
  JOIN projects p ON p.workspace_id = f.workspace_id AND p.default_type_id = itf.item_type_id
  JOIN projects l ON l.workspace_id = f.workspace_id AND l.id::text = f.options -> 'formula' -> 'link' ->> 'project_id'
 WHERE f.workspace_id = $1 AND f.archived_at IS NULL AND f.field_type = 'formula'
UNION
SELECT r.project_id, p.id FROM project_rules r
  JOIN projects p ON p.workspace_id = r.workspace_id AND p.id::text = r.periods ->> 'project'
 WHERE r.workspace_id = $1 AND r.periods IS NOT NULL`

// loadRelationGraph reads the workspace's live projects (with whether the
// viewer may open each) and every link between them.
func loadRelationGraph(ctx context.Context, q querier, wsID uuid.UUID, v Viewer) (*relationGraph, error) {
	g := &relationGraph{
		byID: map[uuid.UUID]relNode{}, byKey: map[string]uuid.UUID{},
		auto: map[uuid.UUID]map[uuid.UUID]bool{}, added: map[uuid.UUID]map[uuid.UUID]bool{},
		ownAdded: map[uuid.UUID]map[uuid.UUID]bool{}, hidden: map[uuid.UUID]map[uuid.UUID]bool{},
	}
	rows, err := q.Query(ctx, `SELECT p.id, p.key, p.name, p.visibility, `+linkVisibleFor("p", "$2", "$3", "$4")+`
		FROM projects p WHERE p.workspace_id = $1 AND p.archived_at IS NULL AND p.deletion_requested_at IS NULL`,
		wsID, v.UserID, RoleAtLeast(v.Role, RoleAdmin), v.AllowedProjects)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id uuid.UUID
		var n relNode
		if err := rows.Scan(&id, &n.key, &n.name, &n.visibility, &n.visible); err != nil {
			rows.Close()
			return nil, err
		}
		g.byID[id], g.byKey[n.key] = n, id
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	pairs, err := q.Query(ctx, derivedLinksSQL, wsID)
	if err != nil {
		return nil, err
	}
	var a, b uuid.UUID
	if _, err := pgx.ForEachRow(pairs, []any{&a, &b}, func() error {
		link(g.auto, a, b)
		link(g.auto, b, a)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := g.readRules(ctx, q, wsID); err != nil {
		return nil, err
	}

	rel, err := q.Query(ctx, `SELECT project_id, other_id, mode FROM project_relations WHERE workspace_id = $1`, wsID)
	if err != nil {
		return nil, err
	}
	var mode string
	if _, err := pgx.ForEachRow(rel, []any{&a, &b, &mode}, func() error {
		if mode == "add" {
			link(g.added, a, b)
			link(g.added, b, a)
			link(g.ownAdded, a, b)
		} else {
			link(g.hidden, a, b)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return g, nil
}

// readRules adds the links of enabled rules: a rule limited to some projects
// (a "project" condition) that copies to, creates in or deletes from
// another project links them. A rule for every project links nothing: it
// says nothing about which projects work together.
func (g *relationGraph) readRules(ctx context.Context, q querier, wsID uuid.UUID) error {
	rows, err := q.Query(ctx, `SELECT conditions, actions FROM automation_rules WHERE workspace_id = $1 AND is_enabled`, wsID)
	if err != nil {
		return err
	}
	var conds []Condition
	var acts []Action
	_, err = pgx.ForEachRow(rows, []any{&conds, &acts}, func() error {
		from := ruleProjects(conds)
		for _, act := range acts {
			if !linkingAction[act.Type] {
				continue
			}
			to, ok := g.byKey[strings.ToUpper(act.Project)]
			if !ok {
				continue
			}
			for _, k := range from {
				if src, ok := g.byKey[k]; ok {
					link(g.auto, src, to)
					link(g.auto, to, src)
				}
			}
		}
		conds, acts = nil, nil
		return nil
	})
	return err
}

// linkingAction: rule actions that work on items of another project.
var linkingAction = map[string]bool{"copy_fields": true, "create_linked": true, "delete_linked": true}

// ruleProjects returns the project keys a rule is limited to ("project" eq
// or in); nil when it is not limited.
func ruleProjects(conds []Condition) []string {
	var out []string
	for _, c := range conds {
		if c.Field != "project" {
			continue
		}
		switch c.Op {
		case "eq":
			var k string
			if json.Unmarshal(c.Value, &k) == nil && k != "" {
				out = append(out, strings.ToUpper(k))
			}
		case "in":
			var ks []string
			if json.Unmarshal(c.Value, &ks) == nil {
				for _, k := range ks {
					out = append(out, strings.ToUpper(k))
				}
			}
		}
	}
	return out
}

// group returns the projects reachable from id through links, walking only
// projects the viewer may open, so a private project neither shows nor
// links two others for someone who cannot see it.
func (g *relationGraph) group(id uuid.UUID) []uuid.UUID {
	seen := map[uuid.UUID]bool{id: true}
	queue := []uuid.UUID{id}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, m := range []map[uuid.UUID]map[uuid.UUID]bool{g.auto, g.added} {
			for next := range m[cur] {
				if n, ok := g.byID[next]; ok && n.visible && !seen[next] {
					seen[next] = true
					queue = append(queue, next)
				}
			}
		}
	}
	out := make([]uuid.UUID, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	return out
}

// RelatedProjects returns the strip of a project: its group in key order,
// the project itself marked current, without what it hides. Empty when the
// project is alone (nothing to switch to).
func (s *Store) RelatedProjects(ctx context.Context, wsID, projectID uuid.UUID, v Viewer) ([]RelatedProject, error) {
	g, err := loadRelationGraph(ctx, s.pool, wsID, v)
	if err != nil {
		return nil, err
	}
	if n, ok := g.byID[projectID]; !ok || !n.visible {
		return nil, ErrNotFound
	}
	return g.strip(projectID), nil
}

func (g *relationGraph) strip(projectID uuid.UUID) []RelatedProject {
	out := []RelatedProject{}
	for _, id := range g.group(projectID) {
		if g.hidden[projectID][id] {
			continue
		}
		n := g.byID[id]
		out = append(out, RelatedProject{Key: n.key, Name: n.name, Visibility: n.visibility, Current: id == projectID})
	}
	if len(out) < 2 {
		return []RelatedProject{}
	}
	slices.SortFunc(out, func(a, b RelatedProject) int { return strings.Compare(a.Key, b.Key) })
	if len(out) > maxRelatedProjects {
		// Keep the current project, then the first others by key.
		cur := slices.IndexFunc(out, func(r RelatedProject) bool { return r.Current })
		keep := append([]RelatedProject{}, out[:maxRelatedProjects-1]...)
		if cur >= maxRelatedProjects-1 {
			keep = append(keep, out[cur])
			slices.SortFunc(keep, func(a, b RelatedProject) int { return strings.Compare(a.Key, b.Key) })
		} else {
			keep = append(keep, out[maxRelatedProjects-1])
		}
		out = keep
	}
	return out
}

// GetRelationSettings returns the project's derived neighbours and its own
// additions and hidden projects (admins: every project is visible to them).
func (s *Store) GetRelationSettings(ctx context.Context, wsID, projectID uuid.UUID, v Viewer) (RelationSettings, error) {
	g, err := loadRelationGraph(ctx, s.pool, wsID, v)
	if err != nil {
		return RelationSettings{}, err
	}
	return g.settings(projectID), nil
}

func (g *relationGraph) settings(projectID uuid.UUID) RelationSettings {
	keys := func(m map[uuid.UUID]bool) []string {
		out := []string{}
		for id := range m {
			if n, ok := g.byID[id]; ok {
				out = append(out, n.key)
			}
		}
		slices.Sort(out)
		return out
	}
	// Added lists this project's own rows only (g.added is symmetric).
	return RelationSettings{Auto: keys(g.auto[projectID]), Added: keys(g.ownAdded[projectID]), Hidden: keys(g.hidden[projectID])}
}

// SaveRelationSettings replaces the project's added and hidden projects
// (admin+, checked by the caller) and records project.relations_updated.
func (s *Store) SaveRelationSettings(ctx context.Context, wsID, projectID, actorID uuid.UUID, in RelationSettings) (RelationSettings, error) {
	if len(in.Added) > maxRelationSettings || len(in.Hidden) > maxRelationSettings {
		return RelationSettings{}, invalid("added", "at most %d projects each", maxRelationSettings)
	}
	var out RelationSettings
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		// Serializes two admins saving the same project.
		var selfKey string
		if err := tx.QueryRow(ctx, `SELECT key FROM projects WHERE workspace_id = $1 AND id = $2 FOR UPDATE`, wsID, projectID).Scan(&selfKey); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		ids := map[string]uuid.UUID{}
		seen := map[string]string{}
		for _, list := range []struct {
			name string
			keys []string
		}{{"added", in.Added}, {"hidden", in.Hidden}} {
			for i, raw := range list.keys {
				k := strings.ToUpper(strings.TrimSpace(raw))
				path := fmt.Sprintf("%s[%d]", list.name, i)
				if k == selfKey {
					return invalid(path, "a project cannot be related to itself")
				}
				if prev, dup := seen[k]; dup {
					return invalid(path, "%s is already listed in %s", k, prev)
				}
				seen[k] = list.name
				id, err := projectIDByKey(ctx, tx, wsID, k, path)
				if err != nil {
					return err
				}
				ids[k] = id
			}
		}
		before, err := relationRows(ctx, tx, projectID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM project_relations WHERE project_id = $1`, projectID); err != nil {
			return err
		}
		out = RelationSettings{Added: normKeys(in.Added), Hidden: normKeys(in.Hidden)}
		for mode, list := range map[string][]string{"add": out.Added, "hide": out.Hidden} {
			for _, k := range list {
				if _, err := tx.Exec(ctx, `INSERT INTO project_relations (workspace_id, project_id, other_id, mode, created_by)
					VALUES ($1, $2, $3, $4, $5)`, wsID, projectID, ids[k], mode, nullUUID(actorID)); err != nil {
					return err
				}
			}
		}
		after := map[string][]string{"added": out.Added, "hidden": out.Hidden}
		if slices.Equal(before["added"], after["added"]) && slices.Equal(before["hidden"], after["hidden"]) {
			return nil
		}
		return appendEvent(ctx, tx, wsID, actorID, "project", projectID, "project.relations_updated",
			map[string]any{"changes": map[string]any{"added": diff(before["added"], after["added"]), "hidden": diff(before["hidden"], after["hidden"])}})
	})
	return out, err
}

// relationRows returns a project's stored additions and hidden projects by key.
func relationRows(ctx context.Context, q querier, projectID uuid.UUID) (map[string][]string, error) {
	out := map[string][]string{"added": {}, "hidden": {}}
	rows, err := q.Query(ctx, `SELECT r.mode, p.key FROM project_relations r JOIN projects p ON p.id = r.other_id
		WHERE r.project_id = $1 ORDER BY p.key`, projectID)
	if err != nil {
		return nil, err
	}
	var mode, key string
	_, err = pgx.ForEachRow(rows, []any{&mode, &key}, func() error {
		if mode == "add" {
			out["added"] = append(out["added"], key)
		} else {
			out["hidden"] = append(out["hidden"], key)
		}
		return nil
	})
	return out, err
}

func normKeys(in []string) []string {
	out := make([]string, 0, len(in))
	for _, k := range in {
		out = append(out, strings.ToUpper(strings.TrimSpace(k)))
	}
	slices.Sort(out)
	return out
}
