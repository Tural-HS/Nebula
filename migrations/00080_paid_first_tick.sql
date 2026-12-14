-- The first "paid" tick of a period is its payment day (ADR-0125).
--
-- Until now (ADR-0120) a tick undone and set again recorded the period's
-- days late as of the second tick, keeping the larger number: a customer
-- who paid one day late (within the grace) but whose tick was switched off
-- and on days later looked six days late and got a medium risk.
--
-- item_paid_marks: the day an item's paid field (the project's cycle paid
-- field, ADR-0055) was first ticked for a due date, whatever the status and
-- whether late or not. A later tick for the same due date records its days
-- late as of that first day. While the tick is undone the item is unpaid
-- and late now (risk shows it), as before. A new due date (the cycle's next
-- month, or an edit) starts without a mark.
--
-- Backfill: the marks are rebuilt from the item.updated events (the due
-- date at the tick is the event snapshot's), then item_late_periods of
-- projects with a paid field is rebuilt like 00078 did, with each tick's day
-- taken as the first tick's day. Every workspace with formula fields gets a
-- recompute, so stored risk values follow.
--
-- Locking: CREATE TABLE is a new object. Replacing the trigger function
-- takes no table lock; the trigger itself is unchanged. The rebuild reads
-- the events of the items of projects with a paid field (events_entity_idx)
-- once and rewrites their item_late_periods rows (a few thousand at most).

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE item_paid_marks (
    workspace_id uuid NOT NULL,
    item_id      uuid NOT NULL,
    due_date     date NOT NULL,
    paid_on      date NOT NULL,
    PRIMARY KEY (item_id, due_date),
    FOREIGN KEY (workspace_id, item_id) REFERENCES items (workspace_id, id) ON DELETE CASCADE
);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION items_record_late_period() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    old_cat  text;
    new_cat  text;
    today    date;
    paid_key text;
    new_paid boolean;
    paid_day date;
BEGIN
    IF current_setting('nebula.computed_only', true) = 'on' THEN
        RETURN NULL;
    END IF;
    SELECT c.paid_field INTO paid_key FROM period_cycles c WHERE c.project_id = OLD.project_id;
    SELECT (now() AT TIME ZONE w.timezone)::date INTO today FROM workspaces w WHERE w.id = NEW.workspace_id;
    -- The first tick for a due date is its payment day (ADR-0125).
    IF paid_key IS NOT NULL AND NEW.due_date IS NOT NULL AND today IS NOT NULL
       AND NEW.fields -> paid_key = 'true'::jsonb AND OLD.fields -> paid_key IS DISTINCT FROM 'true'::jsonb THEN
        INSERT INTO item_paid_marks (workspace_id, item_id, due_date, paid_on)
        VALUES (NEW.workspace_id, NEW.id, NEW.due_date, today)
        ON CONFLICT (item_id, due_date) DO NOTHING;
    END IF;
    IF OLD.due_date IS NULL THEN
        RETURN NULL;
    END IF;
    SELECT category INTO old_cat FROM statuses WHERE id = OLD.status_id;
    IF old_cat IS NULL OR old_cat NOT IN ('todo', 'in_progress') THEN
        RETURN NULL;
    END IF;
    IF today IS NULL OR OLD.due_date >= today THEN
        RETURN NULL;
    END IF;
    IF paid_key IS NOT NULL AND OLD.fields -> paid_key = 'true'::jsonb THEN
        RETURN NULL; -- already paid: the period ended on the tick
    END IF;
    new_paid := paid_key IS NOT NULL AND NEW.fields -> paid_key = 'true'::jsonb;
    SELECT category INTO new_cat FROM statuses WHERE id = NEW.status_id;
    IF new_cat = 'done' OR (new_paid AND new_cat IN ('todo', 'in_progress', 'done'))
       OR (new_cat IN ('todo', 'in_progress') AND NEW.due_date IS DISTINCT FROM OLD.due_date
           AND current_setting('nebula.cycle_write', true) = 'on') THEN
        paid_day := today;
        IF new_paid THEN
            SELECT LEAST(today, m.paid_on) INTO paid_day FROM item_paid_marks m
            WHERE m.item_id = NEW.id AND m.due_date = OLD.due_date;
            paid_day := COALESCE(paid_day, today);
        END IF;
        IF paid_day > OLD.due_date THEN
            INSERT INTO item_late_periods (workspace_id, item_id, due_date, days_late)
            VALUES (NEW.workspace_id, NEW.id, OLD.due_date, paid_day - OLD.due_date)
            ON CONFLICT (item_id, due_date) DO UPDATE
                SET days_late = GREATEST(item_late_periods.days_late, EXCLUDED.days_late), recorded_at = now();
        END IF;
        DELETE FROM item_late_marks WHERE item_id = NEW.id AND due_date = OLD.due_date;
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

-- Marks from history: the first tick per item and due date at the tick.
INSERT INTO item_paid_marks (workspace_id, item_id, due_date, paid_on)
SELECT i.workspace_id, i.id, (e.payload -> 'snapshot' ->> 'due_date')::date,
       min((e.occurred_at AT TIME ZONE w.timezone)::date)
FROM events e
JOIN items i ON i.id = e.entity_id AND i.workspace_id = e.workspace_id
JOIN period_cycles c ON c.project_id = i.project_id AND c.paid_field IS NOT NULL
JOIN workspaces w ON w.id = i.workspace_id
WHERE e.entity_type = 'item' AND e.action = 'item.updated'
  AND jsonb_typeof(e.payload -> 'snapshot') = 'object'
  AND e.payload -> 'snapshot' ->> 'due_date' ~ '^\d{4}-\d{2}-\d{2}$'
  AND e.payload -> 'snapshot' -> ('fields.' || c.paid_field) = 'true'::jsonb
  AND e.payload -> 'changes' ? ('fields.' || c.paid_field)
  AND e.payload -> 'changes' -> ('fields.' || c.paid_field) -> 'from' IS DISTINCT FROM 'true'::jsonb
GROUP BY 1, 2, 3
ON CONFLICT DO NOTHING;

-- Rebuild the history of projects with a paid field (00078's replay, with
-- a tick counted on the first tick's day).
DELETE FROM item_late_periods l USING items i, period_cycles c
WHERE i.id = l.item_id AND c.project_id = i.project_id AND c.paid_field IS NOT NULL;

INSERT INTO item_late_periods (workspace_id, item_id, due_date, days_late)
SELECT x.workspace_id, x.item_id, x.old_due, max(x.eff - x.old_due)
FROM (
    SELECT y.*, CASE WHEN y.new_paid IS TRUE
                     THEN LEAST(y.day, COALESCE((SELECT m.paid_on FROM item_paid_marks m
                                                  WHERE m.item_id = y.item_id AND m.due_date = y.old_due), y.day))
                     ELSE y.day END AS eff
    FROM (
        SELECT i.workspace_id, i.id AS item_id,
               (e.occurred_at AT TIME ZONE w.timezone)::date AS day,
               CASE WHEN e.payload -> 'changes' ? 'due_date'
                    THEN (e.payload -> 'changes' -> 'due_date' ->> 'from')::date
                    ELSE (e.payload -> 'snapshot' ->> 'due_date')::date END AS old_due,
               COALESCE(so.category, e.payload -> 'snapshot' ->> 'status_category') AS old_cat,
               e.payload -> 'snapshot' ->> 'status_category' AS new_cat,
               e.payload -> 'changes' ? 'due_date' AND e.payload ? 'cycle' AS cycle_due,
               e.payload -> 'snapshot' -> ('fields.' || c.paid_field) = 'true'::jsonb AS new_paid,
               CASE WHEN e.payload -> 'changes' ? ('fields.' || c.paid_field)
                    THEN e.payload -> 'changes' -> ('fields.' || c.paid_field) -> 'from' = 'true'::jsonb
                    ELSE e.payload -> 'snapshot' -> ('fields.' || c.paid_field) = 'true'::jsonb END AS old_paid
        FROM events e
        JOIN items i ON i.id = e.entity_id AND i.workspace_id = e.workspace_id
        JOIN period_cycles c ON c.project_id = i.project_id AND c.paid_field IS NOT NULL
        JOIN workspaces w ON w.id = i.workspace_id
        LEFT JOIN statuses so ON e.payload -> 'changes' ? 'status_id'
            AND so.id::text = e.payload -> 'changes' -> 'status_id' ->> 'from'
        WHERE e.entity_type = 'item' AND e.action = 'item.updated'
          AND (e.payload -> 'changes' ? 'status_id' OR e.payload -> 'changes' ? 'due_date'
               OR e.payload -> 'changes' ? ('fields.' || c.paid_field))
          AND jsonb_typeof(e.payload -> 'snapshot') = 'object'
    ) y
    WHERE y.old_due IS NOT NULL AND y.old_due < y.day
      AND y.old_cat IN ('todo', 'in_progress')
      AND y.old_paid IS NOT TRUE
      AND (y.new_cat = 'done' OR y.new_paid IS TRUE OR (y.new_cat IN ('todo', 'in_progress') AND y.cycle_due))
) x
WHERE x.eff > x.old_due
GROUP BY 1, 2, 3;

-- Stored risk values follow the rebuilt history.
INSERT INTO formula_recompute (workspace_id)
SELECT DISTINCT f.workspace_id FROM field_definitions f
WHERE f.field_type = 'formula' AND f.archived_at IS NULL
ON CONFLICT (workspace_id) DO UPDATE SET pending = true, after_id = NULL, requested_at = now(), finished_at = NULL;

-- +goose Down
-- 00078's trigger function comes back; rebuilt rows stay (a re-tick then
-- counts from its own day again). The marks are dropped; the previous image
-- does not read them.
SET LOCAL lock_timeout = '5s';
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION items_record_late_period() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    old_cat  text;
    new_cat  text;
    today    date;
    paid_key text;
    new_paid boolean;
BEGIN
    IF OLD.due_date IS NULL OR current_setting('nebula.computed_only', true) = 'on' THEN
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
    SELECT c.paid_field INTO paid_key FROM period_cycles c WHERE c.project_id = OLD.project_id;
    IF paid_key IS NOT NULL AND OLD.fields -> paid_key = 'true'::jsonb THEN
        RETURN NULL; -- already paid: the period ended on the tick
    END IF;
    new_paid := paid_key IS NOT NULL AND NEW.fields -> paid_key = 'true'::jsonb;
    SELECT category INTO new_cat FROM statuses WHERE id = NEW.status_id;
    IF new_cat = 'done' OR (new_paid AND new_cat IN ('todo', 'in_progress', 'done'))
       OR (new_cat IN ('todo', 'in_progress') AND NEW.due_date IS DISTINCT FROM OLD.due_date
           AND current_setting('nebula.cycle_write', true) = 'on') THEN
        INSERT INTO item_late_periods (workspace_id, item_id, due_date, days_late)
        VALUES (NEW.workspace_id, NEW.id, OLD.due_date, today - OLD.due_date)
        ON CONFLICT (item_id, due_date) DO UPDATE
            SET days_late = GREATEST(item_late_periods.days_late, EXCLUDED.days_late), recorded_at = now();
        DELETE FROM item_late_marks WHERE item_id = NEW.id AND due_date = OLD.due_date;
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd
DROP TABLE IF EXISTS item_paid_marks;
