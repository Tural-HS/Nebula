-- Member requests (ADR-0119): one member sends another a short task or a
-- status question from "My requests". A request is private to its two
-- people: only the sender and the recipient read it (not even admins), and
-- its text is never part of an event payload. The recipient replies once
-- (the reply can be changed) and/or marks it done; the sender may withdraw it.
--
-- Notifications learn a third target besides items: a request. project_id and
-- item_id become nullable and a row points either at an item (both set) or at
-- a request (request_id set), never both.
--
-- Locking: a new table; on notifications DROP NOT NULL and ADD COLUMN without
-- a default are metadata-only (short ACCESS EXCLUSIVE). The target and kind
-- CHECKs each rescan notifications once under that lock, like 00065; the
-- table is bounded by retention (ADR-0017: 180 days).

-- +goose Up
SET LOCAL lock_timeout = '5s';
CREATE TABLE member_requests (
    id                uuid PRIMARY KEY,
    workspace_id      uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    sender_id         uuid NOT NULL,
    recipient_id      uuid NOT NULL,
    body              text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 4000),
    item_id           uuid,
    status            text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'done')),
    reply             text CHECK (reply IS NULL OR char_length(reply) BETWEEN 1 AND 4000),
    replied_at        timestamptz,
    done_at           timestamptz,
    recipient_seen_at timestamptz,
    sender_seen_at    timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    CHECK (sender_id <> recipient_id),
    CHECK ((status = 'done') = (done_at IS NOT NULL)),
    CHECK ((reply IS NULL) = (replied_at IS NULL)),
    -- Leaving the workspace removes the requests one sent or received.
    FOREIGN KEY (workspace_id, sender_id)    REFERENCES workspace_members (workspace_id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, recipient_id) REFERENCES workspace_members (workspace_id, user_id) ON DELETE CASCADE,
    -- A deleted item only loses the link.
    FOREIGN KEY (workspace_id, item_id)      REFERENCES items (workspace_id, id) ON DELETE SET NULL (item_id)
);
-- "Sent to me" / "sent by me", newest first (ids are UUIDv7: keyset on id).
CREATE INDEX member_requests_recipient_idx ON member_requests (recipient_id, id DESC);
CREATE INDEX member_requests_sender_idx    ON member_requests (sender_id, id DESC);
-- FK lookups on cascading deletes of memberships and items.
CREATE INDEX member_requests_ws_recipient_idx ON member_requests (workspace_id, recipient_id);
CREATE INDEX member_requests_ws_sender_idx    ON member_requests (workspace_id, sender_id);
CREATE INDEX member_requests_item_idx         ON member_requests (workspace_id, item_id) WHERE item_id IS NOT NULL;

ALTER TABLE notifications ALTER COLUMN project_id DROP NOT NULL;
ALTER TABLE notifications ALTER COLUMN item_id DROP NOT NULL;
ALTER TABLE notifications ADD COLUMN request_id uuid REFERENCES member_requests (id) ON DELETE CASCADE;
ALTER TABLE notifications ADD CONSTRAINT notifications_target_check CHECK (
    (request_id IS NULL AND project_id IS NOT NULL AND item_id IS NOT NULL)
    OR (request_id IS NOT NULL AND project_id IS NULL AND item_id IS NULL));
CREATE INDEX notifications_request_idx ON notifications (request_id) WHERE request_id IS NOT NULL;

ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'mention', 'assigned', 'overdue', 'comment',
    'approval_requested', 'approval_applied', 'approval_rejected', 'approval_canceled',
    'status_changed', 'assignee_changed', 'due_changed', 'link_added',
    'approval_overdue', 'approval_invalidated', 'sla_at_risk', 'sla_breached',
    'anniversary',
    'date_reminder',
    'document_ready',
    'request', 'request_replied', 'request_done'));

-- +goose Down
SET LOCAL lock_timeout = '5s';
-- The previous image reads project_id and item_id as NOT NULL: request
-- notifications go with the requests.
DELETE FROM notifications WHERE request_id IS NOT NULL;
ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'mention', 'assigned', 'overdue', 'comment',
    'approval_requested', 'approval_applied', 'approval_rejected', 'approval_canceled',
    'status_changed', 'assignee_changed', 'due_changed', 'link_added',
    'approval_overdue', 'approval_invalidated', 'sla_at_risk', 'sla_breached',
    'anniversary',
    'date_reminder',
    'document_ready'));
ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_target_check;
DROP INDEX IF EXISTS notifications_request_idx;
ALTER TABLE notifications DROP COLUMN IF EXISTS request_id;
ALTER TABLE notifications ALTER COLUMN item_id SET NOT NULL;
ALTER TABLE notifications ALTER COLUMN project_id SET NOT NULL;
DROP TABLE IF EXISTS member_requests;
