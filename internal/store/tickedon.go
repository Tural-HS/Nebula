package store

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// fillTickedOn sets Item.TickedOn on a page of items: for every yes/no field
// whose value is true, the day (workspace time zone) it was last switched on.
// Same rule as switchedOnDay: the latest item.updated event that set it to
// true, or item.created with it true (ADR-0105). One query for the page;
// items without a true value are not looked up. A key whose events were
// never recorded (e.g. imported data) is left out.
func fillTickedOn(ctx context.Context, q querier, wsID uuid.UUID, items []Item) error {
	var ids []uuid.UUID
	var keys []string
	index := map[uuid.UUID]int{}
	for i, it := range items {
		for k, v := range it.Fields {
			if b, ok := v.(bool); ok && b && fieldKeyRe.MatchString(k) {
				ids = append(ids, it.ID)
				keys = append(keys, k)
				index[it.ID] = i
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.Query(ctx, `SELECT k.item_id, k.key, max((e.occurred_at AT TIME ZONE w.timezone)::date)::text
		FROM unnest($2::uuid[], $3::text[]) AS k(item_id, key)
		JOIN events e ON e.entity_type = 'item' AND e.entity_id = k.item_id AND e.workspace_id = $1
		JOIN workspaces w ON w.id = e.workspace_id
		WHERE (e.action = 'item.updated' AND e.payload->'changes'->('fields.' || k.key)->'to' = 'true'::jsonb)
		   OR (e.action = 'item.created' AND e.payload->'fields'->k.key = 'true'::jsonb)
		GROUP BY k.item_id, k.key`, wsID, ids, keys)
	if err != nil {
		return err
	}
	type tick struct {
		id       uuid.UUID
		key, day string
	}
	ticks, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (tick, error) {
		var t tick
		err := r.Scan(&t.id, &t.key, &t.day)
		return t, err
	})
	if err != nil {
		return err
	}
	for _, t := range ticks {
		it := &items[index[t.id]]
		if it.TickedOn == nil {
			it.TickedOn = map[string]string{}
		}
		it.TickedOn[t.key] = t.day
	}
	return nil
}
