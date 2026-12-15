-- Project mail only to the project's own address (ADR-0129).
--
-- mail_only: the project's mail never reaches the workspace's notification
-- address (workspaces.notify_email, ADR-0078) nor its daily combined mail
-- (ADR-0081). Reminders, overdue digest lines, rule mail and mentions about
-- its items go right away to project_rules.remind_email; without one they
-- are not mailed at all (the app still shows them).
--
-- Locking: ADD COLUMN with a constant default is metadata-only: ACCESS
-- EXCLUSIVE on project_rules for milliseconds, no rewrite.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE project_rules ADD COLUMN mail_only boolean NOT NULL DEFAULT false;

-- +goose Down
-- Only the setting is lost: the project's mail goes to the notification
-- address again. The previous image does not read the column.
SET LOCAL lock_timeout = '5s';
ALTER TABLE project_rules DROP COLUMN IF EXISTS mail_only;
