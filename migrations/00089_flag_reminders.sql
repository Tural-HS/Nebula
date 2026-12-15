-- Daily reminders for unticked boolean fields (ADR-0133).
--
-- project_rules.flag_reminder: {"fields": [boolean field keys], "notify":
-- "assignee" | "viewers"}. Every day, after the workspace's digest time,
-- each open item whose item type carries one of the fields and has it not
-- ticked is announced once (item.date_reminder, payload kind "flags"),
-- until every such field is ticked or the item is closed. The day's runs
-- reuse date_reminder_runs (field_key '#flags', due = day = today).
--
-- Locking: ADD COLUMN without a default is metadata-only: ACCESS EXCLUSIVE
-- on project_rules for milliseconds, no rewrite.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE project_rules ADD COLUMN flag_reminder jsonb
    CONSTRAINT project_rules_flag_reminder_check CHECK (flag_reminder IS NULL OR jsonb_typeof(flag_reminder) = 'object');

-- +goose Down
-- Only the setting is lost; the runs stay (harmless, cascade with items).
-- The previous image does not read the column.
SET LOCAL lock_timeout = '5s';
ALTER TABLE project_rules DROP COLUMN IF EXISTS flag_reminder;
