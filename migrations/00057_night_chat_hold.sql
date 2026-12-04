-- Night hold for chat messages (ADR-0085): with the flag on, chat webhook
-- messages (Mattermost/Slack) of events between local midnight and the
-- morning digest time are delivered at the digest time instead.
--
-- Locking: ADD COLUMN with a constant default is metadata-only.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE workspaces ADD COLUMN night_chat_hold boolean NOT NULL DEFAULT false;

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE workspaces DROP COLUMN night_chat_hold;
