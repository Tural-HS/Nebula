-- Admin notices (ADR-0149): two notification kinds, a marked field changed
-- and an item deleted.
--
-- Locking: replacing the CHECK scans notifications once under ACCESS
-- EXCLUSIVE; the table is small (retention 180 days) and the earlier kind
-- additions did the same. lock_timeout guards a long queue.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'mention', 'assigned', 'overdue', 'comment',
    'approval_requested', 'approval_applied', 'approval_rejected', 'approval_canceled',
    'status_changed', 'assignee_changed', 'due_changed', 'link_added',
    'approval_overdue', 'approval_invalidated', 'sla_at_risk', 'sla_breached',
    'anniversary',
    'date_reminder',
    'document_ready',
    'document_valid',
    'field_changed', 'item_deleted',
    'request', 'request_replied', 'request_done',
    'request_accepted', 'request_due_proposed', 'request_proposal_answered', 'request_due_changed',
    'request_waiting', 'request_resumed', 'request_reopened', 'request_confirmed',
    'request_due_near', 'request_overdue'));

-- +goose Down
SET LOCAL lock_timeout = '5s';
DELETE FROM notifications WHERE kind IN ('field_changed', 'item_deleted');
ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'mention', 'assigned', 'overdue', 'comment',
    'approval_requested', 'approval_applied', 'approval_rejected', 'approval_canceled',
    'status_changed', 'assignee_changed', 'due_changed', 'link_added',
    'approval_overdue', 'approval_invalidated', 'sla_at_risk', 'sla_breached',
    'anniversary',
    'date_reminder',
    'document_ready',
    'document_valid',
    'request', 'request_replied', 'request_done',
    'request_accepted', 'request_due_proposed', 'request_proposal_answered', 'request_due_changed',
    'request_waiting', 'request_resumed', 'request_reopened', 'request_confirmed',
    'request_due_near', 'request_overdue'));
