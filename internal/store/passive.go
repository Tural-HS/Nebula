package store

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Active / passive items (ADR-0131). A passive item (a customer who finished
// or left) is out of the working lists, which show it only under the
// "passive" state filter, and out of every scheduled step: the monthly close
// and due date step, date and anniversary reminders, renewals, overdue and
// late events, the digests and automatic documents. It still opens by its
// link, is found by search, and keeps its history. Making an item passive or
// active again is audited (item.deactivated / item.reactivated) and moves its
// version, like any edit.
//
// The linked items of other projects (a lease's monthly payments and risk
// entries) are offered, never changed silently: PassiveLinked lists them, and
// SetPassive changes only the ones the caller confirmed.

// Item list states (ListItemsParams.State).
const (
	StateActive  = "active"
	StatePassive = "passive"
	StateAll     = "all"
)

// Events of a state change.
const (
	ActionItemDeactivated = "item.deactivated"
	ActionItemReactivated = "item.reactivated"
)

const (
	// maxPassiveLinked caps the linked items one change may offer or touch.
	maxPassiveLinked = 200
	// passiveLinkDepth: how many hops from the selected items the linked
	// items are looked for (lease → monthly payment → risk entry).
	passiveLinkDepth = 3
)

// LinkedTarget is a linked item the caller confirmed, by key, with the
// version it last saw.
type LinkedTarget struct {
	Key     string `json:"key"`
	Version int    `json:"version"`
}

// PassiveCandidate is a linked item a state change offers to change too.
type PassiveCandidate struct {
	Key         string `json:"key"`
	Number      int64  `json:"number"`
	ProjectKey  string `json:"project_key"`
	ProjectName string `json:"project_name"`
	Title       string `json:"title"`
	Status      Status `json:"status"`
	Passive     bool   `json:"passive"`
	Version     int    `json:"version"`
}

// SetPassiveParams make items of one project passive (or active again), and
// the linked items the caller confirmed with them.
type SetPassiveParams struct {
	WorkspaceID uuid.UUID
	ProjectID   uuid.UUID
	ActorID     uuid.UUID
	Viewer      Viewer
	Passive     bool
	Items       []BulkTarget
	Linked      []LinkedTarget
}

// PassiveResult is a committed state change.
type PassiveResult struct {
	BulkID    uuid.UUID `json:"bulk_id"`
	Items     []Item    `json:"items"`  // the selected items as now stored
	Linked    []Item    `json:"linked"` // the confirmed linked items as now stored
	Changed   int       `json:"changed"`
	Unchanged int       `json:"unchanged"` // already in the requested state
}

// checkTargets validates a list of selected items like a bulk change does.
func checkTargets(items []BulkTarget) error {
	if len(items) == 0 {
		return invalid("items", "select at least one item")
	}
	if len(items) > MaxBulkItems {
		return invalid("items", "at most %d items per request", MaxBulkItems)
	}
	seen := make(map[int64]bool, len(items))
	for _, t := range items {
		if t.Number < 1 || t.Version < 1 {
			return invalid("items", "every item needs a number and the version you last read")
		}
		if seen[t.Number] {
			return invalid("items", "item %d is listed twice", t.Number)
		}
		seen[t.Number] = true
	}
	return nil
}

// PassiveLinked lists the items linked to the given items of a project that
// the viewer can see and that are not yet in the requested state: what
// making them passive (passive) or active again (!passive) offers to change
// too. Links are the item links (both directions), sub-items, and the match
// fields the setup already joins projects by (linked formulas, copy_fields,
// issue_document; e.g. a lease number: the same value in another project),
// followed passiveLinkDepth hops. Only projects the viewer can see count.
func (s *Store) PassiveLinked(ctx context.Context, wsID, projectID uuid.UUID, numbers []int64, passive bool, v Viewer) ([]PassiveCandidate, error) {
	if len(numbers) == 0 {
		return nil, invalid("items", "select at least one item")
	}
	if len(numbers) > MaxBulkItems {
		return nil, invalid("items", "at most %d items per request", MaxBulkItems)
	}
	var out []PassiveCandidate
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		start, err := itemIDsByNumber(ctx, tx, wsID, projectID, numbers)
		if err != nil {
			return err
		}
		ids, err := passiveReach(ctx, tx, wsID, start, v)
		if err != nil {
			return err
		}
		out, err = passiveCandidates(ctx, tx, ids, passive)
		return err
	})
	if out == nil {
		out = []PassiveCandidate{}
	}
	return out, err
}

// itemIDsByNumber resolves live items of a project; any missing number is
// ErrNotFound.
func itemIDsByNumber(ctx context.Context, q querier, wsID, projectID uuid.UUID, numbers []int64) ([]uuid.UUID, error) {
	rows, err := q.Query(ctx, `SELECT id FROM items
		WHERE workspace_id = $1 AND project_id = $2 AND number = ANY($3) AND deleted_at IS NULL`, wsID, projectID, numbers)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	if len(ids) != len(slices.Compact(slices.Sorted(slices.Values(numbers)))) {
		return nil, ErrNotFound
	}
	return ids, nil
}

// passiveMatchKeys lists the fields the setup joins items of two projects by:
// linked formulas (ADR-0089), copy_fields (ADR-0056) and issue_document
// (ADR-0097) match fields.
func passiveMatchKeys(ctx context.Context, q querier, wsID uuid.UUID) ([]string, error) {
	rows, err := q.Query(ctx, `
		SELECT options -> 'formula' -> 'link' ->> 'match' FROM field_definitions
		WHERE workspace_id = $1 AND field_type = 'formula' AND archived_at IS NULL
		  AND options -> 'formula' -> 'link' ->> 'match' IS NOT NULL
		UNION
		SELECT a ->> 'match' FROM automation_rules r CROSS JOIN LATERAL jsonb_array_elements(r.actions) a
		WHERE r.workspace_id = $1 AND r.is_enabled AND COALESCE(a ->> 'match', '') <> ''`, wsID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// passiveReach returns the items reachable from start (start excluded) that
// the viewer can see in live projects, at most maxPassiveLinked+1 of them.
func passiveReach(ctx context.Context, q querier, wsID uuid.UUID, start []uuid.UUID, v Viewer) ([]uuid.UUID, error) {
	keys, err := passiveMatchKeys(ctx, q, wsID)
	if err != nil {
		return nil, err
	}
	admin := RoleAtLeast(v.Role, RoleAdmin)
	seen := make(map[uuid.UUID]bool, len(start))
	for _, id := range start {
		seen[id] = true
	}
	var out []uuid.UUID
	frontier := start
	for depth := 0; depth < passiveLinkDepth && len(frontier) > 0 && len(out) <= maxPassiveLinked; depth++ {
		rows, err := q.Query(ctx, `
			WITH x AS (SELECT id, project_id, fields FROM items WHERE workspace_id = $1 AND id = ANY($2::uuid[])),
			hit AS (
				SELECT CASE WHEN l.source_id = x.id THEN l.target_id ELSE l.source_id END AS id
				FROM x JOIN item_links l ON l.workspace_id = $1 AND (l.source_id = x.id OR l.target_id = x.id)
				UNION
				SELECT c.id FROM items c JOIN x ON c.parent_id = x.id
				WHERE NOT `+cardOnlyChild("c")+`
				UNION
				SELECT o.id FROM x
				CROSS JOIN unnest($3::text[]) AS m(key)
				JOIN items o ON o.workspace_id = $1 AND o.project_id <> x.project_id AND o.parent_id IS NULL
					AND o.fields @> jsonb_build_object(m.key, x.fields -> m.key)
				WHERE jsonb_typeof(x.fields -> m.key) IN ('string', 'number') AND x.fields ->> m.key <> '')
			SELECT o.id FROM hit
			JOIN items o ON o.id = hit.id AND o.deleted_at IS NULL
			JOIN projects op ON op.id = o.project_id AND op.archived_at IS NULL AND op.deletion_requested_at IS NULL
			JOIN statuses os ON os.id = o.status_id
			WHERE `+linkVisibleFor("op", "$4", "$5", "$6")+`
			  AND NOT (op.strict_cancel AND os.category = 'canceled') -- ADR-0121: not part of the work
			ORDER BY o.id LIMIT $7`,
			wsID, frontier, keys, v.UserID, admin, v.AllowedProjects, maxPassiveLinked+1)
		if err != nil {
			return nil, err
		}
		found, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return nil, err
		}
		frontier = frontier[:0:0]
		for _, id := range found {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
				frontier = append(frontier, id)
			}
		}
	}
	return out, nil
}

// passiveCandidates describes the items of ids not yet in the requested
// state, in project key and number order.
func passiveCandidates(ctx context.Context, q querier, ids []uuid.UUID, passive bool) ([]PassiveCandidate, error) {
	if len(ids) > maxPassiveLinked {
		return nil, invalid("items", "more than %d linked items: change them project by project", maxPassiveLinked)
	}
	rows, err := q.Query(ctx, `SELECT i.number, p.key, p.name, i.title, s.id, s.name, s.category, i.passive_at IS NOT NULL, i.version
		FROM items i JOIN projects p ON p.id = i.project_id JOIN statuses s ON s.id = i.status_id
		WHERE i.id = ANY($1::uuid[]) AND (i.passive_at IS NOT NULL) <> $2
		ORDER BY p.key, i.number`, ids, passive)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PassiveCandidate, error) {
		var c PassiveCandidate
		err := r.Scan(&c.Number, &c.ProjectKey, &c.ProjectName, &c.Title, &c.Status.ID, &c.Status.Name, &c.Status.Category, &c.Passive, &c.Version)
		c.Key = itemKey(c.ProjectKey, c.Number)
		return c, err
	})
}

// SetPassive makes the selected items passive (or active again) and, with
// them, the confirmed linked items, in one transaction: all or nothing, like
// a bulk edit (ADR-0023). Every item needs the version the caller last saw.
// A linked item must be one PassiveLinked offers for the selection.
func (s *Store) SetPassive(ctx context.Context, p SetPassiveParams) (PassiveResult, error) {
	if err := checkTargets(p.Items); err != nil {
		return PassiveResult{}, err
	}
	if len(p.Linked) > maxPassiveLinked {
		return PassiveResult{}, invalid("linked", "at most %d linked items per request", maxPassiveLinked)
	}
	type target struct {
		id      uuid.UUID
		number  int64
		key     string
		version int
		linked  bool
	}
	res := PassiveResult{BulkID: newID(), Items: []Item{}, Linked: []Item{}}
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		res.Items, res.Linked, res.Changed, res.Unchanged = []Item{}, []Item{}, 0, 0
		numbers := make([]int64, len(p.Items))
		for i, t := range p.Items {
			numbers[i] = t.Number
		}
		var targets []target
		rows, err := tx.Query(ctx, `SELECT i.id, i.number, p.key FROM items i JOIN projects p ON p.id = i.project_id
			WHERE i.workspace_id = $1 AND i.project_id = $2 AND i.number = ANY($3) AND i.deleted_at IS NULL`,
			p.WorkspaceID, p.ProjectID, numbers)
		if err != nil {
			return err
		}
		byNumber := map[int64]target{}
		var id uuid.UUID
		var n int64
		var key string
		if _, err := pgx.ForEachRow(rows, []any{&id, &n, &key}, func() error {
			byNumber[n] = target{id: id, number: n, key: itemKey(key, n)}
			return nil
		}); err != nil {
			return err
		}
		var failed []BulkItemError
		start := make([]uuid.UUID, 0, len(p.Items))
		for _, t := range p.Items {
			got, ok := byNumber[t.Number]
			if !ok {
				failed = append(failed, BulkItemError{Number: t.Number, Code: "not_found", Message: "item not found"})
				continue
			}
			got.version = t.Version
			targets = append(targets, got)
			start = append(start, got.id)
		}
		if len(p.Linked) > 0 && len(failed) == 0 {
			reach, err := passiveReach(ctx, tx, p.WorkspaceID, start, p.Viewer)
			if err != nil {
				return err
			}
			offered := make(map[uuid.UUID]bool, len(reach))
			for _, id := range reach {
				offered[id] = true
			}
			seen := map[string]bool{}
			for _, l := range p.Linked {
				pk, num, ok := parseItemKey(l.Key)
				if !ok || l.Version < 1 {
					return invalid("linked", "every linked item needs a key and the version you last read")
				}
				k := itemKey(pk, num)
				if seen[k] {
					return invalid("linked", "item %s is listed twice", k)
				}
				seen[k] = true
				var lid uuid.UUID
				err := tx.QueryRow(ctx, `SELECT i.id FROM items i JOIN projects p ON p.id = i.project_id
					WHERE i.workspace_id = $1 AND p.key = $2 AND i.number = $3 AND i.deleted_at IS NULL`,
					p.WorkspaceID, pk, num).Scan(&lid)
				if errors.Is(err, pgx.ErrNoRows) || (err == nil && !offered[lid]) {
					failed = append(failed, BulkItemError{Number: num, Key: k, Code: "not_linked",
						Message: "not linked to the selected items, or you cannot see it"})
					continue
				}
				if err != nil {
					return err
				}
				targets = append(targets, target{id: lid, number: num, key: k, version: l.Version, linked: true})
			}
		}
		if len(failed) > 0 {
			return &BulkError{Items: failed}
		}
		// One lock order (by id) for every change: overlapping requests wait
		// for each other instead of deadlocking.
		slices.SortFunc(targets, func(a, b target) int { return cmp.Compare(a.id.String(), b.id.String()) })
		from := make([]string, 0, len(p.Items))
		for _, t := range targets {
			if !t.linked {
				from = append(from, t.key)
			}
		}
		slices.Sort(from)
		for _, t := range targets {
			extra := map[string]any{"bulk": map[string]any{"id": res.BulkID, "size": len(targets)}}
			if t.linked {
				extra["linked_from"] = from
			}
			sp, err := tx.Begin(ctx)
			if err != nil {
				return err
			}
			item, changed, err := setPassiveTx(ctx, sp, p.WorkspaceID, t.id, t.version, p.Passive, p.ActorID, extra)
			if err != nil {
				_ = sp.Rollback(ctx)
				ie, ok := bulkItemError(t.number, err)
				if !ok {
					return err
				}
				if t.linked {
					ie.Key = t.key
				}
				failed = append(failed, ie)
				continue
			}
			if err := sp.Commit(ctx); err != nil {
				return err
			}
			if changed {
				res.Changed++
			} else {
				res.Unchanged++
			}
			if t.linked {
				res.Linked = append(res.Linked, item)
			} else {
				res.Items = append(res.Items, item)
			}
		}
		if len(failed) > 0 {
			return &BulkError{Items: failed}
		}
		return nil
	})
	if err != nil {
		return PassiveResult{}, err
	}
	byKey := func(a, b Item) int { return cmp.Compare(a.Key, b.Key) }
	slices.SortFunc(res.Items, func(a, b Item) int { return cmp.Compare(a.Number, b.Number) })
	slices.SortFunc(res.Linked, byKey)
	return res, nil
}

// setPassiveTx changes one item's state if version is current. An item
// already in the state is left as it is (changed false, no event).
func setPassiveTx(ctx context.Context, tx pgx.Tx, wsID, id uuid.UUID, version int, passive bool, actorID uuid.UUID, extra map[string]any) (Item, bool, error) {
	var current int
	var isPassive bool
	err := tx.QueryRow(ctx, `SELECT version, passive_at IS NOT NULL FROM items
		WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL FOR UPDATE`, wsID, id).Scan(&current, &isPassive)
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, false, ErrNotFound
	}
	if err != nil {
		return Item{}, false, err
	}
	if current != version {
		return Item{}, false, &ConflictError{Code: "version_conflict",
			Message: fmt.Sprintf("item was modified by someone else (current version %d); reload and retry", current)}
	}
	changed := isPassive != passive
	if changed {
		if _, err := tx.Exec(ctx, `UPDATE items SET passive_at = CASE WHEN $2 THEN now() END,
			version = version + 1, updated_at = now() WHERE id = $1`, id, passive); err != nil {
			return Item{}, false, err
		}
	}
	item, err := scanItem(tx.QueryRow(ctx, itemSelect+` WHERE i.id = $1`, id))
	if err != nil || !changed {
		return item, false, err
	}
	action := ActionItemReactivated
	if passive {
		action = ActionItemDeactivated
	}
	payload := map[string]any{"snapshot": Snapshot(item)}
	for k, v := range extra {
		payload[k] = v
	}
	if err := appendEvent(ctx, tx, wsID, actorID, "item", id, action, payload); err != nil {
		return Item{}, false, err
	}
	return item, true, nil
}

// itemIsPassive reports whether a live item is passive (false when it is
// gone: callers treat a missing item on their own).
func itemIsPassive(ctx context.Context, q querier, id uuid.UUID) (bool, error) {
	var passive bool
	err := q.QueryRow(ctx, `SELECT passive_at IS NOT NULL FROM items WHERE id = $1`, id).Scan(&passive)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return passive, err
}
