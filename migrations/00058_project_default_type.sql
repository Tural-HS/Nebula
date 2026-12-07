-- Project default item type (ADR-0087): the type a new item gets in the
-- project's add row and create dialog. NULL keeps the old behaviour (the
-- most common type among the loaded items). Only a live (not archived) type
-- of the workspace qualifies (checked in the store); deleting the type
-- clears the default.
--
-- Locking: ADD COLUMN NULL is metadata-only. The composite foreign key takes
-- SHARE ROW EXCLUSIVE on projects and item_types while it checks existing
-- rows, which are all NULL here (no lookups), for milliseconds.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE projects ADD COLUMN default_type_id uuid NULL;
ALTER TABLE projects ADD CONSTRAINT projects_default_type_fkey
    FOREIGN KEY (workspace_id, default_type_id) REFERENCES item_types (workspace_id, id)
    ON DELETE SET NULL (default_type_id);

-- +goose Down
-- Only the default choice is lost. The previous image does not read the
-- column, so it runs on either schema.
SET LOCAL lock_timeout = '5s';
ALTER TABLE projects DROP COLUMN IF EXISTS default_type_id;
