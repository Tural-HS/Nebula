-- Late grace and the late event (ADR-0120).
--
-- 1. project_rules.grace_days: the days after an item's due date that do not
--    count as late for risk (link built-ins, ADR-0089/0102) and for the
--    item.late event. NULL = the default, 3. A period paid or closed within
--    the grace is not late at all; past the grace it counts from the due
--    date (the grace days are not free).
--
-- 2. A period now also ends on the "paid" tick: the project's monthly cycle
--    names its paid field (period_cycles.paid_field, ADR-0055). An open,
--    unpaid item past its due date whose paid field becomes true records its
--    days late then; a later move to done (e.g. once the portal is ticked
--    too) records nothing more. Previously only done or the cycle's next due
--    date ended a period, so a customer who paid on time but whose card was
--    completed later looked late.
--
-- 3. item_late_marks: item.late is emitted once per item and due date when
--    an open, unpaid item is late past its project's grace (ADR-0120). When
--    the period ends (paid, done, cycle) the mark is removed, so an item that
--    is unpaid again while still late (a tick undone by mistake) is late
--    again.
--
-- Backfill: item_late_periods of projects with a paid field are rebuilt by
-- replaying the new rule over the item.updated events (as 00070 did); other
-- projects keep their rows, which the new rule would not change.
--
-- 4. automation_rules may use the trigger item.late.
--
-- Locking: ADD COLUMN without a default is metadata-only. Swapping the
-- trigger CHECK of automation_rules scans that small table (≤ 50 rules per
-- workspace) under its lock. CREATE TABLE is a
-- new object. Replacing the trigger takes a SHARE ROW EXCLUSIVE lock on items
-- for a moment; no table is rewritten. The rebuild reads the events of the
-- items of projects with a paid field (events_entity_idx) once.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE project_rules ADD COLUMN grace_days smallint
    CONSTRAINT project_rules_grace_days_check CHECK (grace_days BETWEEN 0 AND 60);

CREATE TABLE item_late_marks (
    workspace_id uuid NOT NULL,
    item_id      uuid NOT NULL,
    due_date     date NOT NULL,
    marked_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (item_id, due_date),
    FOREIGN KEY (workspace_id, item_id) REFERENCES items (workspace_id, id) ON DELETE CASCADE
);

-- Rules may trigger on item.late (a few rows per workspace: validated now).
ALTER TABLE automation_rules DROP CONSTRAINT automation_rules_trigger_check;
ALTER TABLE automation_rules ADD CONSTRAINT automation_rules_trigger_check
    CHECK (trigger IN ('item.created', 'item.updated', 'item.overdue', 'item.late'));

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

DROP TRIGGER items_late_period ON items;
CREATE TRIGGER items_late_period AFTER UPDATE ON items
    FOR EACH ROW
    WHEN (OLD.status_id IS DISTINCT FROM NEW.status_id OR OLD.due_date IS DISTINCT FROM NEW.due_date
          OR OLD.fields IS DISTINCT FROM NEW.fields)
    EXECUTE FUNCTION items_record_late_period();

-- Rebuild the history of projects with a paid field under the new rule.
DELETE FROM item_late_periods l USING items i, period_cycles c
WHERE i.id = l.item_id AND c.project_id = i.project_id AND c.paid_field IS NOT NULL;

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
) x
WHERE x.old_due IS NOT NULL AND x.old_due < x.day
  AND x.old_cat IN ('todo', 'in_progress')
  AND x.old_paid IS NOT TRUE
  AND (x.new_cat = 'done' OR x.new_paid IS TRUE OR (x.new_cat IN ('todo', 'in_progress') AND x.cycle_due))
GROUP BY 1, 2, 3;

-- +goose Down
-- The previous trigger (00070) comes back; rows recorded on a paid tick stay
-- (they are never larger than what the old rule would record later). The
-- grace setting and the late marks are dropped; the previous image reads
-- neither.
SET LOCAL lock_timeout = '5s';
DROP TRIGGER IF EXISTS items_late_period ON items;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION items_record_late_period() RETURNS trigger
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
DROP TABLE IF EXISTS item_late_marks;
ALTER TABLE project_rules DROP COLUMN IF EXISTS grace_days;
-- item.late rules stay (NOT VALID keeps them); the previous image never
-- emits item.late, so they do not run, and re-applying the up migration
-- brings them back to life.
ALTER TABLE automation_rules DROP CONSTRAINT automation_rules_trigger_check;
ALTER TABLE automation_rules ADD CONSTRAINT automation_rules_trigger_check
    CHECK (trigger IN ('item.created', 'item.updated', 'item.overdue')) NOT VALID;
