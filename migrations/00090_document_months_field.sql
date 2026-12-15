-- Per-source validity of issued documents (ADR-0134).
--
-- document_templates.months_field: a field of the source item (a number, or
-- a select whose choice labels start with a whole number of months, e.g.
-- "3 ay") that sets how long each document runs, e.g. a customer's power of
-- attorney for 1, 3, 6 or 12 months. '' = valid_months for everyone. A
-- template with a months field keeps valid_months as the fallback, so the
-- field only goes with a validity period.
--
-- notifications.kind gains 'document_valid': a customer who falls into the
-- risk project still holds a document in force (warn_documents action).
--
-- Locking: ADD COLUMN with a constant default is metadata-only; it takes
-- ACCESS EXCLUSIVE on document_templates (a handful of rows) for
-- milliseconds. The CHECK swap on notifications validates the table once
-- under ACCESS EXCLUSIVE (thousands of rows: well under a second; earlier
-- kind additions did the same). lock_timeout guards a long queue.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE document_templates ADD COLUMN months_field text NOT NULL DEFAULT '';
ALTER TABLE document_templates ADD CONSTRAINT document_templates_months_field_check
    CHECK (months_field = '' OR valid_months IS NOT NULL);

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

-- +goose Down
SET LOCAL lock_timeout = '5s';
DELETE FROM notifications WHERE kind = 'document_valid';
ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'mention', 'assigned', 'overdue', 'comment',
    'approval_requested', 'approval_applied', 'approval_rejected', 'approval_canceled',
    'status_changed', 'assignee_changed', 'due_changed', 'link_added',
    'approval_overdue', 'approval_invalidated', 'sla_at_risk', 'sla_breached',
    'anniversary',
    'date_reminder',
    'document_ready',
    'request', 'request_replied', 'request_done',
    'request_accepted', 'request_due_proposed', 'request_proposal_answered', 'request_due_changed',
    'request_waiting', 'request_resumed', 'request_reopened', 'request_confirmed',
    'request_due_near', 'request_overdue'));
ALTER TABLE document_templates DROP CONSTRAINT IF EXISTS document_templates_months_field_check;
ALTER TABLE document_templates DROP COLUMN IF EXISTS months_field;
