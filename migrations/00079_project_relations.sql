-- Related projects (ADR-0122): the strip of related projects above a
-- project's items is derived from the setup (document templates, registers,
-- rules, linked formulas, period tables). An admin can correct it per project:
--
-- project_relations: one row per (project, other project). mode 'add' joins
-- the two projects' groups (both directions, like a derived link); mode
-- 'hide' keeps the other project off this project's strip only.
--
-- Locking: one new, empty table; the foreign keys take SHARE ROW EXCLUSIVE on
-- projects and users for milliseconds.

-- +goose Up
SET LOCAL lock_timeout = '5s';
CREATE TABLE project_relations (
    workspace_id uuid        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    project_id   uuid        NOT NULL,
    other_id     uuid        NOT NULL,
    mode         text        NOT NULL CHECK (mode IN ('add', 'hide')),
    created_by   uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, other_id),
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects (workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, other_id) REFERENCES projects (workspace_id, id) ON DELETE CASCADE,
    CHECK (project_id <> other_id)
);
CREATE INDEX project_relations_workspace_idx ON project_relations (workspace_id);
CREATE INDEX project_relations_other_idx ON project_relations (other_id);
CREATE INDEX project_relations_created_by_idx ON project_relations (created_by) WHERE created_by IS NOT NULL;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP TABLE IF EXISTS project_relations;
