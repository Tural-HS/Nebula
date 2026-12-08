-- Project approvers (ADR-0091): a project may name its own approvers for a
-- status whose workflow requires approval. The workflow keeps the rule (how
-- many approvals, re-approval, deadline); the project only replaces who may
-- approve. A request snapshots the approvers when it opens (ADR-0026), so
-- changing this never moves an open request.
--
-- Locking: a new, empty table.

-- +goose Up
SET LOCAL lock_timeout = '5s';
CREATE TABLE project_approvers (
    workspace_id      uuid        NOT NULL,
    project_id        uuid        NOT NULL,
    status_id         uuid        NOT NULL REFERENCES statuses (id) ON DELETE CASCADE,
    approver_roles    text[]      NOT NULL DEFAULT '{}',
    approver_user_ids uuid[]      NOT NULL DEFAULT '{}',
    updated_by        uuid        REFERENCES users (id) ON DELETE SET NULL,
    updated_at        timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, status_id),
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects (workspace_id, id) ON DELETE CASCADE,
    CHECK (approver_roles <@ ARRAY['member', 'admin', 'owner']::text[]),
    CHECK (cardinality(approver_user_ids) <= 50),
    CHECK (cardinality(approver_roles) > 0 OR cardinality(approver_user_ids) > 0)
);
CREATE INDEX project_approvers_status_idx ON project_approvers (status_id);
CREATE INDEX project_approvers_updated_by_idx ON project_approvers (updated_by) WHERE updated_by IS NOT NULL;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP TABLE IF EXISTS project_approvers;
