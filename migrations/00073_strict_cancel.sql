-- Strict cancel (ADR-0110).
--
-- projects.strict_cancel: in such a project an item can be cancelled only
-- on the day it was created, a cancelled item cannot be reopened, items are
-- never deleted, and cancelled items are shown to workspace admins only.
-- Cancelling gives the item's auto numbers back (field_number_pool); the
-- next new item takes the smallest freed number before the counter.
--
-- Locking: ADD COLUMN with a constant default is metadata-only; the new
-- table is empty. The ACCESS EXCLUSIVE lock is held for milliseconds.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE projects ADD COLUMN strict_cancel boolean NOT NULL DEFAULT false;
CREATE TABLE field_number_pool (
    field_id   uuid        NOT NULL REFERENCES field_definitions (id) ON DELETE CASCADE,
    number     bigint      NOT NULL CHECK (number >= 1),
    freed_from uuid        REFERENCES items (id) ON DELETE SET NULL,
    freed_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (field_id, number)
);

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP TABLE IF EXISTS field_number_pool;
ALTER TABLE projects DROP COLUMN IF EXISTS strict_cancel;
