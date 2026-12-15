-- Tracked member requests (ADR-0126): a request gets a kind ("urgent" or
-- "normal"), a deadline with a time of day, and a life cycle whose steps are
-- recorded to the second: sent, first seen by the recipient, accepted
-- (optionally with a counter-proposed deadline), waiting on the sender (the
-- clock pauses; each pause is kept), resolved, confirmed or reopened.
--
-- member_requests gains the current state (deadline, effective deadline
-- after pauses, the time "deadline near" fires, late reason, admin excuse);
-- member_request_events keeps every step for the minute-level timeline;
-- member_request_pauses keeps each wait with its start and end.
-- Workspaces gain their working hours (default 09:00-18:00).
--
-- Existing requests: tracked = false. Their known times become events
-- (sent at created_at, replied at replied_at, resolved at done_at); first
-- seen, accepted and the deadline are unknown and stay null. They are never
-- scored.
--
-- Locking: ADD COLUMN with a constant default or none is metadata-only
-- (short ACCESS EXCLUSIVE on member_requests and workspaces). Replacing the
-- status CHECK rescans member_requests once under that lock; it holds a few
-- hundred rows. The notifications kind CHECK rescans notifications once,
-- like 00076 (bounded by the 180-day retention).

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE workspaces
    ADD COLUMN work_start_min smallint NOT NULL DEFAULT 540,
    ADD COLUMN work_end_min   smallint NOT NULL DEFAULT 1080,
    ADD CONSTRAINT workspaces_work_hours_check
        CHECK (work_start_min >= 0 AND work_end_min <= 1440 AND work_end_min - work_start_min >= 60);

ALTER TABLE member_requests
    ADD COLUMN kind text NOT NULL DEFAULT 'normal' CHECK (kind IN ('urgent', 'normal')),
    ADD COLUMN tracked boolean NOT NULL DEFAULT false,
    ADD COLUMN due_at timestamptz,
    -- due_at moved later by the working time spent waiting on the sender.
    ADD COLUMN effective_due_at timestamptz,
    -- When "deadline near" fires: three quarters of the working time from
    -- sending (or the last deadline change) to effective_due_at.
    ADD COLUMN near_at timestamptz,
    ADD COLUMN proposed_due_at timestamptz,
    ADD COLUMN first_seen_at timestamptz,
    ADD COLUMN accepted_at timestamptz,
    ADD COLUMN confirmed_at timestamptz,
    ADD COLUMN reopen_count integer NOT NULL DEFAULT 0 CHECK (reopen_count >= 0),
    -- Working minutes past effective_due_at at the last resolve (0: on time).
    ADD COLUMN late_minutes integer CHECK (late_minutes >= 0),
    ADD COLUMN late_reason text CHECK (late_reason IS NULL OR char_length(late_reason) BETWEEN 1 AND 1000),
    ADD COLUMN excused_at timestamptz,
    ADD COLUMN excused_by uuid REFERENCES users (id) ON DELETE SET NULL,
    -- The effective deadline "near" / "overdue" was last announced for.
    ADD COLUMN near_notified_for timestamptz,
    ADD COLUMN overdue_notified_for timestamptz;

ALTER TABLE member_requests DROP CONSTRAINT IF EXISTS member_requests_status_check;
ALTER TABLE member_requests DROP CONSTRAINT IF EXISTS member_requests_check1;
ALTER TABLE member_requests ADD CONSTRAINT member_requests_status_check
    CHECK (status IN ('open', 'accepted', 'waiting', 'done', 'confirmed'));
ALTER TABLE member_requests ADD CONSTRAINT member_requests_done_check
    CHECK ((status IN ('done', 'confirmed')) = (done_at IS NOT NULL));
ALTER TABLE member_requests ADD CONSTRAINT member_requests_tracked_check
    CHECK (NOT tracked OR (due_at IS NOT NULL AND effective_due_at IS NOT NULL AND near_at IS NOT NULL));

-- The deadline sweeps: open tracked requests by effective deadline.
CREATE INDEX member_requests_due_idx ON member_requests (effective_due_at)
    WHERE tracked AND status IN ('open', 'accepted');
-- The admin panel (ADR-0127): one workspace's requests by time sent.
CREATE INDEX member_requests_ws_created_idx ON member_requests (workspace_id, created_at);

CREATE TABLE member_request_events (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    request_id   uuid NOT NULL REFERENCES member_requests (id) ON DELETE CASCADE,
    workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    actor_id     uuid REFERENCES users (id) ON DELETE SET NULL,
    action       text NOT NULL CHECK (action IN ('sent', 'seen', 'accepted', 'due_proposed', 'proposal_accepted',
        'proposal_rejected', 'due_changed', 'waiting', 'resumed', 'replied', 'resolved', 'confirmed', 'reopened',
        'excused', 'unexcused', 'due_near', 'overdue')),
    at           timestamptz NOT NULL DEFAULT now(),
    -- The deadline the step set or proposed, and the one before it.
    due_at       timestamptz,
    prev_due_at  timestamptz
);
CREATE INDEX member_request_events_request_idx ON member_request_events (request_id, id);

CREATE TABLE member_request_pauses (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    request_id   uuid NOT NULL REFERENCES member_requests (id) ON DELETE CASCADE,
    workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    started_at   timestamptz NOT NULL,
    ended_at     timestamptz,
    CHECK (ended_at IS NULL OR ended_at >= started_at)
);
CREATE INDEX member_request_pauses_request_idx ON member_request_pauses (request_id, started_at);
-- At most one running pause per request.
CREATE UNIQUE INDEX member_request_pauses_open_idx ON member_request_pauses (request_id) WHERE ended_at IS NULL;

-- Existing requests: what is known becomes the timeline.
INSERT INTO member_request_events (request_id, workspace_id, actor_id, action, at)
SELECT id, workspace_id, sender_id, 'sent', created_at FROM member_requests
UNION ALL
SELECT id, workspace_id, recipient_id, 'replied', replied_at FROM member_requests WHERE replied_at IS NOT NULL
UNION ALL
SELECT id, workspace_id, recipient_id, 'resolved', done_at FROM member_requests WHERE done_at IS NOT NULL
ORDER BY 5;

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

-- +goose Down
SET LOCAL lock_timeout = '5s';
DELETE FROM notifications WHERE kind IN ('request_accepted', 'request_due_proposed', 'request_proposal_answered',
    'request_due_changed', 'request_waiting', 'request_resumed', 'request_reopened', 'request_confirmed',
    'request_due_near', 'request_overdue');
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
DROP TABLE IF EXISTS member_request_pauses;
DROP TABLE IF EXISTS member_request_events;
DROP INDEX IF EXISTS member_requests_ws_created_idx;
DROP INDEX IF EXISTS member_requests_due_idx;
-- The previous image knows only open and done: accepted and waiting are open.
ALTER TABLE member_requests DROP CONSTRAINT IF EXISTS member_requests_tracked_check;
ALTER TABLE member_requests DROP CONSTRAINT IF EXISTS member_requests_done_check;
ALTER TABLE member_requests DROP CONSTRAINT IF EXISTS member_requests_status_check;
UPDATE member_requests SET status = 'open' WHERE status IN ('accepted', 'waiting');
UPDATE member_requests SET status = 'done' WHERE status = 'confirmed';
ALTER TABLE member_requests ADD CONSTRAINT member_requests_status_check CHECK (status IN ('open', 'done'));
ALTER TABLE member_requests ADD CONSTRAINT member_requests_check1 CHECK ((status = 'done') = (done_at IS NOT NULL));
ALTER TABLE member_requests
    DROP COLUMN IF EXISTS overdue_notified_for,
    DROP COLUMN IF EXISTS near_notified_for,
    DROP COLUMN IF EXISTS excused_by,
    DROP COLUMN IF EXISTS excused_at,
    DROP COLUMN IF EXISTS late_reason,
    DROP COLUMN IF EXISTS late_minutes,
    DROP COLUMN IF EXISTS reopen_count,
    DROP COLUMN IF EXISTS confirmed_at,
    DROP COLUMN IF EXISTS accepted_at,
    DROP COLUMN IF EXISTS first_seen_at,
    DROP COLUMN IF EXISTS proposed_due_at,
    DROP COLUMN IF EXISTS near_at,
    DROP COLUMN IF EXISTS effective_due_at,
    DROP COLUMN IF EXISTS due_at,
    DROP COLUMN IF EXISTS tracked,
    DROP COLUMN IF EXISTS kind;
ALTER TABLE workspaces
    DROP CONSTRAINT IF EXISTS workspaces_work_hours_check,
    DROP COLUMN IF EXISTS work_end_min,
    DROP COLUMN IF EXISTS work_start_min;
