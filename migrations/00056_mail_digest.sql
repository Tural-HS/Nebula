-- One mail a day (ADR-0081): with a notification address set, notification
-- mail is held here and sent as one combined mail after the morning digest.
-- workspaces.mail_digest_on records the day it was sent.
--
-- Locking: a new, empty table; ADD COLUMN without a default is metadata-only.

-- +goose Up
SET LOCAL lock_timeout = '5s';
CREATE TABLE mail_digest (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    workspace_id uuid        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    subject      text        NOT NULL,
    body         text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX mail_digest_workspace_idx ON mail_digest (workspace_id, id);
ALTER TABLE workspaces ADD COLUMN mail_digest_on date;

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE workspaces DROP COLUMN IF EXISTS mail_digest_on;
DROP TABLE IF EXISTS mail_digest;
