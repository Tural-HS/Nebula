-- Year tabs above a project's table (ADR-0075): project_rules.periods names
-- the project whose linked items hold one period each (e.g. SIG policies of
-- a REY lease), the select field that splits them into groups (KASKO,
-- MTPL) and the columns shown per group. NULL = no year tabs.
--
-- Locking: ADD COLUMN without a default is metadata-only.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE project_rules ADD COLUMN periods jsonb;

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE project_rules DROP COLUMN IF EXISTS periods;
