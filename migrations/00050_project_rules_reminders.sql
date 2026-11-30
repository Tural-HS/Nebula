-- Date reminders ahead of time and month-scoped counters (ADR-0069).
--
-- project_rules.reminders: date fields (e.g. KASKO and MTPL end dates) whose
-- items are announced `days` before the date; remind_project: whose viewers
-- get the in-app notification and the email (NULL = the project itself).
-- queue_scope 'month': the counters above the list count this month's list.
-- date_reminder_runs: one row per item, field and date already announced,
-- so a reminder goes out once and a new date (a renewal) gets a new one.
--
-- Locking: ADD COLUMN with a constant default is metadata-only (PostgreSQL
-- 11+): ACCESS EXCLUSIVE on project_rules for milliseconds, no rewrite. The
-- new table is created empty.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE project_rules
    ADD COLUMN reminders jsonb NOT NULL DEFAULT '[]'
        CONSTRAINT project_rules_reminders_check CHECK (jsonb_typeof(reminders) = 'array'),
    ADD COLUMN remind_project uuid REFERENCES projects (id) ON DELETE SET NULL,
    ADD COLUMN queue_scope text NOT NULL DEFAULT ''
        CONSTRAINT project_rules_queue_scope_check CHECK (queue_scope IN ('', 'month'));

CREATE TABLE date_reminder_runs (
    item_id    uuid        NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    field_key  text        NOT NULL,
    due        date        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (item_id, field_key, due)
);

-- The new notification kind ("date_reminder"); the CHECK rescans the table once.
ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'mention', 'assigned', 'overdue', 'comment',
    'approval_requested', 'approval_applied', 'approval_rejected', 'approval_canceled',
    'status_changed', 'assignee_changed', 'due_changed', 'link_added',
    'approval_overdue', 'approval_invalidated', 'sla_at_risk', 'sla_breached',
    'anniversary',
    'date_reminder'));

-- +goose Down
-- The settings and the record of sent reminders are lost; the previous image
-- reads neither, nor sends the kind.
SET LOCAL lock_timeout = '5s';
DELETE FROM notifications WHERE kind = 'date_reminder';
ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'mention', 'assigned', 'overdue', 'comment',
    'approval_requested', 'approval_applied', 'approval_rejected', 'approval_canceled',
    'status_changed', 'assignee_changed', 'due_changed', 'link_added',
    'approval_overdue', 'approval_invalidated', 'sla_at_risk', 'sla_breached',
    'anniversary'));
DROP TABLE IF EXISTS date_reminder_runs;
ALTER TABLE project_rules
    DROP COLUMN IF EXISTS queue_scope,
    DROP COLUMN IF EXISTS remind_project,
    DROP COLUMN IF EXISTS reminders;
