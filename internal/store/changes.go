package store

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Changes (ADR-0147): the admins' readable history of item changes across
// all projects, from the same append-only events as the audit log: who
// (a person, or the system and the rule), when, which item of which project,
// and which field went from what to what. Statuses and people are given by
// name; field values as stored (the page names select choices).

const maxChangesPage = 100

// ChangesParams filters the history. Empty values do not filter.
type ChangesParams struct {
	WorkspaceID uuid.UUID
	Project     string // project key
	Actor       string // a user id, or "system"
	From, To    string // YYYY-MM-DD, inclusive, in the workspace time zone
	Item        string // "MAH-12", or text in the item's title
	Field       string // "status_id", "due_date", "fields.paid", ...
	Before      int64  // event id cursor
	Limit       int
}

// Change is one field of a change.
type Change struct {
	Key  string `json:"key"`
	From any    `json:"from"`
	To   any    `json:"to"`
}

// ChangeEntry is one event of an item.
type ChangeEntry struct {
	ID         int64     `json:"id"`
	OccurredAt time.Time `json:"occurred_at"`
	Action     string    `json:"action"` // item.created, item.updated, item.deleted, ...
	ActorID    *string   `json:"actor_id"`
	Actor      *string   `json:"actor"` // the person's name; nil: the system
	Rule       *string   `json:"rule"`  // the rule that made the change, if any
	Project    string    `json:"project"`
	ItemKey    string    `json:"item_key"`
	ItemTitle  string    `json:"item_title"`
	Changes    []Change  `json:"changes"`
}

var (
	changeKeyRe   = regexp.MustCompile(`^(status_id|assignee_id|due_date|title|description|parent_id|passive|fields\.[a-z][a-z0-9_]{0,62})$`)
	changeItemRe  = regexp.MustCompile(`^([A-Z][A-Z0-9]{0,9})-([0-9]{1,9})$`)
	changeDateRe  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	changeProjRe  = regexp.MustCompile(`^[A-Z][A-Z0-9]{0,9}$`)
	changeSkipped = map[string]bool{"version": true, "updated_at": true}
)

// ItemChanges lists item changes newest first, with the next cursor (0: no
// more). Admins only (the API checks the role).
func (s *Store) ItemChanges(ctx context.Context, p ChangesParams) ([]ChangeEntry, int64, error) {
	limit := min(max(p.Limit, 1), maxChangesPage)
	where := []string{"e.workspace_id = $1", "e.entity_type = 'item'", "e.action LIKE 'item.%'"}
	args := []any{p.WorkspaceID}
	add := func(cond string, v ...any) {
		for _, x := range v {
			args = append(args, x)
			cond = strings.Replace(cond, "?", fmt.Sprintf("$%d", len(args)), 1)
		}
		where = append(where, cond)
	}
	if p.Before > 0 {
		add("e.id < ?", p.Before)
	}
	if p.Project != "" {
		if !changeProjRe.MatchString(p.Project) {
			return nil, 0, invalid("project", "must be a project key")
		}
		add("p.key = ?", p.Project)
	}
	switch p.Actor {
	case "":
	case "system":
		where = append(where, "e.actor_id IS NULL")
	default:
		id, err := uuid.Parse(p.Actor)
		if err != nil {
			return nil, 0, invalid("actor", `must be a user id or "system"`)
		}
		add("e.actor_id = ?", id)
	}
	for _, d := range []struct {
		v, name, cond string
	}{{p.From, "from", "e.occurred_at >= (?::date)::timestamp AT TIME ZONE w.timezone"},
		{p.To, "to", "e.occurred_at < (?::date + 1)::timestamp AT TIME ZONE w.timezone"}} {
		if d.v == "" {
			continue
		}
		if _, err := time.Parse(time.DateOnly, d.v); err != nil || !changeDateRe.MatchString(d.v) {
			return nil, 0, invalid(d.name, "must be a date (YYYY-MM-DD)")
		}
		add(d.cond, d.v)
	}
	if q := strings.TrimSpace(p.Item); q != "" {
		if len(q) > 100 {
			return nil, 0, invalid("item", "at most 100 characters")
		}
		if m := changeItemRe.FindStringSubmatch(strings.ToUpper(q)); m != nil {
			add("p.key = ? AND i.number = ?::bigint", m[1], m[2])
		} else {
			// Azerbaijani letters and case folded, like the table search.
			add(`lower(search_fold(i.title)) LIKE '%' || lower(search_fold(?::text)) || '%'`, likeEscape(q))
		}
	}
	if p.Field != "" {
		if !changeKeyRe.MatchString(p.Field) {
			return nil, 0, invalid("field", "unknown field")
		}
		add("e.payload -> 'changes' -> ? IS NOT NULL", p.Field)
	}
	args = append(args, limit+1)
	rows, err := s.pool.Query(ctx, `SELECT e.id, e.occurred_at, e.action, e.actor_id::text, u.display_name, r.name,
			p.key, p.key || '-' || i.number, i.title, COALESCE(e.payload -> 'changes', '{}'::jsonb)
		FROM events e
		JOIN workspaces w ON w.id = e.workspace_id
		JOIN items i ON i.id = e.entity_id
		JOIN projects p ON p.id = i.project_id
		LEFT JOIN users u ON u.id = e.actor_id
		LEFT JOIN automation_rules r ON r.id = e.automation_rule_id
		WHERE `+strings.Join(where, " AND ")+fmt.Sprintf(" ORDER BY e.id DESC LIMIT $%d", len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	type raw struct {
		ChangeEntry
		changes map[string]struct {
			From any `json:"from"`
			To   any `json:"to"`
		}
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (raw, error) {
		var x raw
		var changes []byte
		if err := r.Scan(&x.ID, &x.OccurredAt, &x.Action, &x.ActorID, &x.Actor, &x.Rule,
			&x.Project, &x.ItemKey, &x.ItemTitle, &changes); err != nil {
			return x, err
		}
		return x, json.Unmarshal(changes, &x.changes)
	})
	if err != nil {
		return nil, 0, err
	}
	var next int64
	if len(list) > limit {
		list = list[:limit]
		next = list[limit-1].ID
	}

	// Statuses and people by name.
	ids := map[string]bool{}
	for _, x := range list {
		for k, c := range x.changes {
			if k == "status_id" || k == "assignee_id" {
				for _, v := range []any{c.From, c.To} {
					if s, ok := v.(string); ok {
						ids[s] = true
					}
				}
			}
		}
	}
	names := map[string]string{}
	if len(ids) > 0 {
		keys := make([]uuid.UUID, 0, len(ids))
		for k := range ids {
			if id, err := uuid.Parse(k); err == nil {
				keys = append(keys, id)
			}
		}
		rows, err := s.pool.Query(ctx, `SELECT id::text, name FROM statuses WHERE id = ANY($1)
			UNION ALL SELECT u.id::text, u.display_name FROM users u JOIN workspace_members m ON m.user_id = u.id AND m.workspace_id = $2
			WHERE u.id = ANY($1)`, keys, p.WorkspaceID)
		if err != nil {
			return nil, 0, err
		}
		for rows.Next() {
			var id, name string
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return nil, 0, err
			}
			names[id] = name
		}
		if err := rows.Err(); err != nil {
			return nil, 0, err
		}
	}
	named := func(v any) any {
		if s, ok := v.(string); ok {
			if n, ok := names[s]; ok {
				return n
			}
		}
		return v
	}

	out := make([]ChangeEntry, len(list))
	for i, x := range list {
		e := x.ChangeEntry
		e.Changes = []Change{}
		for k, c := range x.changes {
			if changeSkipped[k] {
				continue
			}
			ch := Change{Key: k, From: c.From, To: c.To}
			if k == "status_id" || k == "assignee_id" {
				ch.From, ch.To = named(c.From), named(c.To)
			}
			e.Changes = append(e.Changes, ch)
		}
		sortChanges(e.Changes)
		out[i] = e
	}
	return out, next, nil
}

// sortChanges puts the status first, then the item's own columns, then the
// fields, each by key: the same order on every row.
func sortChanges(cs []Change) {
	rank := func(k string) int {
		switch {
		case k == "status_id":
			return 0
		case strings.HasPrefix(k, "fields."):
			return 2
		}
		return 1
	}
	for i := 1; i < len(cs); i++ {
		for j := i; j > 0; j-- {
			a, b := cs[j-1], cs[j]
			if rank(a.Key) < rank(b.Key) || (rank(a.Key) == rank(b.Key) && a.Key <= b.Key) {
				break
			}
			cs[j-1], cs[j] = b, a
		}
	}
}
