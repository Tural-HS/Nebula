-- One address for all notification mail of a workspace (ADR-0078): when set,
-- reminders, automation and mention mail go only there, never to people's
-- own addresses. Invitations still go to the person invited.
--
-- Locking: ADD COLUMN without a default is metadata-only.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE workspaces ADD COLUMN notify_email text
    CONSTRAINT workspaces_notify_email_check CHECK (length(notify_email) BETWEEN 3 AND 254);

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE workspaces DROP COLUMN IF EXISTS notify_email;
