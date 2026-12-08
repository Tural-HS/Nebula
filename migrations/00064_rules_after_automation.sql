-- Rules after automation (ADR-0093): a rule may opt in to run on changes made
-- by another rule, one level deep. The chain depth of an automation event
-- rides in its payload ("automation_depth"), so events gain no column and
-- older code still writes them after a rollback.
--
-- Locking: ADD COLUMN with a constant default, metadata only.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE automation_rules ADD COLUMN after_automation boolean NOT NULL DEFAULT false;

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE automation_rules DROP COLUMN IF EXISTS after_automation;
