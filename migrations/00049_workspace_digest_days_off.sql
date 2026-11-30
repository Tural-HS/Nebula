-- Morning digest on days off too (ADR-0068): FinTez wants
-- the digest every day, Sundays and public holidays included, while the
-- calendar keeps Sunday and the holidays as days off. Items due on the days
-- off that follow are listed a day early in the digest either way.
--
-- Locking: ADD COLUMN with a constant default is metadata-only in
-- PostgreSQL 11+: ACCESS EXCLUSIVE on workspaces for milliseconds, no rewrite.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE workspaces ADD COLUMN overdue_digest_days_off boolean NOT NULL DEFAULT false;

-- +goose Down
-- Digests skip days off again. The previous image does not read the column.
SET LOCAL lock_timeout = '5s';
ALTER TABLE workspaces DROP COLUMN IF EXISTS overdue_digest_days_off;
