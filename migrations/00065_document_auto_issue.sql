-- Documents issued by automation (ADR-0097): the issue_document rule action
-- creates a document (e.g. a power of attorney) when a trigger item reaches a
-- status, optionally approved on the spot. auto_key is the action's dedupe
-- key (template, trigger item, period, holder): a retried job, a re-opened
-- and re-completed item or a rule chain issues one document per period.
-- The new notification kind "document_ready" tells the document project's
-- members that an automatically approved (signed) document is ready.
--
-- Locking: ADD COLUMN without a default and an index on a small table
-- (document_issues has a few rows per issued document); the CHECK rescans
-- notifications once.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE document_issues ADD COLUMN auto_key text CHECK (char_length(auto_key) <= 300);
CREATE UNIQUE INDEX document_issues_auto_key_idx ON document_issues (workspace_id, auto_key) WHERE auto_key IS NOT NULL;

ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'mention', 'assigned', 'overdue', 'comment',
    'approval_requested', 'approval_applied', 'approval_rejected', 'approval_canceled',
    'status_changed', 'assignee_changed', 'due_changed', 'link_added',
    'approval_overdue', 'approval_invalidated', 'sla_at_risk', 'sla_breached',
    'anniversary',
    'date_reminder',
    'document_ready'));

-- +goose Down
SET LOCAL lock_timeout = '5s';
DELETE FROM notifications WHERE kind = 'document_ready';
ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'mention', 'assigned', 'overdue', 'comment',
    'approval_requested', 'approval_applied', 'approval_rejected', 'approval_canceled',
    'status_changed', 'assignee_changed', 'due_changed', 'link_added',
    'approval_overdue', 'approval_invalidated', 'sla_at_risk', 'sla_breached',
    'anniversary',
    'date_reminder'));
DROP INDEX IF EXISTS document_issues_auto_key_idx;
ALTER TABLE document_issues DROP COLUMN IF EXISTS auto_key;
