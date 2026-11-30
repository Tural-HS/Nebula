-- Date reminders with a renewal status (ADR-0071).
--
-- A reminder rule with a status field repeats every day until the item's
-- status field is set to the rule's done choice, so date_reminder_runs gets
-- the day of the run in its key. One-shot rules (and existing rows) use the
-- default '-infinity', which keeps their "once per date" key and lets the
-- previous image, which does not write the column, keep working.
--
-- Locking: ADD COLUMN with a constant default is metadata-only; the
-- primary-key swap rebuilds the index of this small table (one row per
-- announced date) under ACCESS EXCLUSIVE for milliseconds.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE date_reminder_runs ADD COLUMN day date NOT NULL DEFAULT '-infinity';
ALTER TABLE date_reminder_runs DROP CONSTRAINT date_reminder_runs_pkey;
ALTER TABLE date_reminder_runs ADD PRIMARY KEY (item_id, field_key, due, day);

-- +goose Down
-- The daily runs are dropped; one-shot rows keep their key.
SET LOCAL lock_timeout = '5s';
DELETE FROM date_reminder_runs WHERE day <> '-infinity';
ALTER TABLE date_reminder_runs DROP CONSTRAINT date_reminder_runs_pkey;
ALTER TABLE date_reminder_runs DROP COLUMN day;
ALTER TABLE date_reminder_runs ADD PRIMARY KEY (item_id, field_key, due);
