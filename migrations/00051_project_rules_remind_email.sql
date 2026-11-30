-- Date reminders by email to one address (ADR-0070): FinTez wants all of a
-- day's reminders in one message to a shared mailbox, not one message per
-- person. NULL = no reminder email.
--
-- Locking: ADD COLUMN without a default is metadata-only: ACCESS EXCLUSIVE
-- on project_rules for milliseconds, no rewrite.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE project_rules ADD COLUMN remind_email text
    CONSTRAINT project_rules_remind_email_check CHECK (remind_email IS NULL OR length(remind_email) BETWEEN 3 AND 254);

-- +goose Down
-- Only the address is lost. The previous image does not read the column.
SET LOCAL lock_timeout = '5s';
ALTER TABLE project_rules DROP COLUMN IF EXISTS remind_email;
