-- Fields a phone's list card shows (ADR-0153).
--
-- project_rules.card_fields: up to 4 field keys, in order; empty means the
-- view's first columns.
--
-- Locking: ADD COLUMN with a constant default is metadata-only: ACCESS
-- EXCLUSIVE on project_rules for milliseconds, no rewrite.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE project_rules ADD COLUMN card_fields text[] NOT NULL DEFAULT '{}';

-- +goose Down
-- Only the setting is lost; the previous image does not read the column.
SET LOCAL lock_timeout = '5s';
ALTER TABLE project_rules DROP COLUMN IF EXISTS card_fields;
