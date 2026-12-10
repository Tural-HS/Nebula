-- Late payment history (ADR-0102): a cumulative risk score must not drop
-- when a late card is paid. item_late_periods keeps, per item and due date,
-- how many days the item was late when that period ended. A period ends
-- late when an open (todo / in_progress) item whose due date is before the
-- workspace's today
--   * moves to a done status (paid: the days until that day are frozen), or
--   * stays open but the monthly cycle (ADR-0055: the close, or the daily
--     roll of a carried item once it is paid) gives it its next due date.
--     The cycle code marks those writes with nebula.cycle_write = on.
-- A due date edited by hand is a correction or a postponement of the same
-- period: nothing is frozen, the period counts against its new date. Moving
-- to a canceled status records nothing. The row trigger below is the
-- single place that notices, whatever path wrote the item (edits, bulk
-- edits, imports, the monthly close, rules). A period that ends late again
-- (reopened and closed later) keeps the larger number.
--
-- Backfill: the same rule is replayed over the item.updated events, whose
-- payload holds the changes (status_id, due_date: from/to) and a snapshot of
-- the item after the write; cycle writes carry a "cycle" key. Items created
-- already done have no history.
--
-- Locking: CREATE TABLE and its index are new objects. CREATE TRIGGER takes
-- a SHARE ROW EXCLUSIVE lock on items for a moment; no table is rewritten.
-- The backfill reads events of items (events_entity_idx) once.

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE item_late_periods (
    workspace_id uuid NOT NULL,
    item_id      uuid NOT NULL,
    due_date     date NOT NULL,
    days_late    integer NOT NULL CHECK (days_late > 0),
    recorded_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (item_id, due_date),
    FOREIGN KEY (workspace_id, item_id) REFERENCES items (workspace_id, id) ON DELETE CASCADE
);

-- +goose StatementBegin
CREATE FUNCTION items_record_late_period() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    old_cat text;
    new_cat text;
    today   date;
BEGIN
    IF OLD.due_date IS NULL THEN
        RETURN NULL;
    END IF;
    SELECT category INTO old_cat FROM statuses WHERE id = OLD.status_id;
    IF old_cat IS NULL OR old_cat NOT IN ('todo', 'in_progress') THEN
        RETURN NULL;
    END IF;
    SELECT (now() AT TIME ZONE w.timezone)::date INTO today FROM workspaces w WHERE w.id = NEW.workspace_id;
    IF today IS NULL OR OLD.due_date >= today THEN
        RETURN NULL;
    END IF;
    SELECT category INTO new_cat FROM statuses WHERE id = NEW.status_id;
    IF new_cat = 'done' OR (new_cat IN ('todo', 'in_progress') AND NEW.due_date IS DISTINCT FROM OLD.due_date
                            AND current_setting('nebula.cycle_write', true) = 'on') THEN
        INSERT INTO item_late_periods (workspace_id, item_id, due_date, days_late)
        VALUES (NEW.workspace_id, NEW.id, OLD.due_date, today - OLD.due_date)
        ON CONFLICT (item_id, due_date) DO UPDATE
            SET days_late = GREATEST(item_late_periods.days_late, EXCLUDED.days_late), recorded_at = now();
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER items_late_period AFTER UPDATE ON items
    FOR EACH ROW
    WHEN (OLD.status_id IS DISTINCT FROM NEW.status_id OR OLD.due_date IS DISTINCT FROM NEW.due_date)
    EXECUTE FUNCTION items_record_late_period();

-- Replay the rule over past item.updated events.
INSERT INTO item_late_periods (workspace_id, item_id, due_date, days_late)
SELECT x.workspace_id, x.item_id, x.old_due, max(x.day - x.old_due)
FROM (
    SELECT i.workspace_id, i.id AS item_id,
           (e.occurred_at AT TIME ZONE w.timezone)::date AS day,
           CASE WHEN e.payload -> 'changes' ? 'due_date'
                THEN (e.payload -> 'changes' -> 'due_date' ->> 'from')::date
                ELSE (e.payload -> 'snapshot' ->> 'due_date')::date END AS old_due,
           COALESCE(so.category, e.payload -> 'snapshot' ->> 'status_category') AS old_cat,
           e.payload -> 'snapshot' ->> 'status_category' AS new_cat,
           e.payload -> 'changes' ? 'due_date' AND e.payload ? 'cycle' AS cycle_due
    FROM events e
    JOIN items i ON i.id = e.entity_id AND i.workspace_id = e.workspace_id
    JOIN workspaces w ON w.id = i.workspace_id
    LEFT JOIN statuses so ON e.payload -> 'changes' ? 'status_id'
        AND so.id::text = e.payload -> 'changes' -> 'status_id' ->> 'from'
    WHERE e.entity_type = 'item' AND e.action = 'item.updated'
      AND (e.payload -> 'changes' ? 'status_id' OR e.payload -> 'changes' ? 'due_date')
      AND jsonb_typeof(e.payload -> 'snapshot') = 'object'
) x
WHERE x.old_due IS NOT NULL AND x.old_due < x.day
  AND x.old_cat IN ('todo', 'in_progress')
  AND (x.new_cat = 'done' OR (x.new_cat IN ('todo', 'in_progress') AND x.cycle_due))
GROUP BY 1, 2, 3;

-- +goose Down
-- Older releases do not know @link_late_total: a formula that uses it no
-- longer compiles there and its stored values are left as they are. The
-- history is dropped; replaying the up migration rebuilds it from events.
SET LOCAL lock_timeout = '5s';
DROP TRIGGER IF EXISTS items_late_period ON items;
DROP FUNCTION IF EXISTS items_record_late_period();
DROP TABLE IF EXISTS item_late_periods;
