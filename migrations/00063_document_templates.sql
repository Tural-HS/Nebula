-- Document templates (ADR-0092): a Word template a project fills from an
-- item, e.g. a power of attorney filled from a lease record.
--
-- document_templates: the .docx (in the blob store, like attachments) and
-- how an issued document is made: the project it lands in (project_id), the
-- project whose items issue it (source_project_id), the fields copied from
-- the source item and from the chosen holder (a subtask of holder_type_key,
-- e.g. an extra driver), the start and end date fields and the validity in
-- months, the statuses in which the signed version may be rendered, and
-- the status an item moves to once its signed scan (PDF) is uploaded.
-- Those statuses must be guarded by an approval policy; the store checks it
-- when the template is saved and again on every signed rendering.
--
-- document_issues: one row per issued document item, so the database of
-- issued documents stays searchable as ordinary items while renewal knows
-- the source, the holder and the document it renews.
--
-- Locking: two new, empty tables.

-- +goose Up
SET LOCAL lock_timeout = '5s';
CREATE TABLE document_templates (
    id                uuid        PRIMARY KEY,
    workspace_id      uuid        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    project_id        uuid        NOT NULL,
    source_project_id uuid,
    name              text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    type_key          text        NOT NULL DEFAULT '',
    copy_fields       text[]      NOT NULL DEFAULT '{}' CHECK (cardinality(copy_fields) <= 60),
    holder_type_key   text        NOT NULL DEFAULT '',
    holder_fields     text[]      NOT NULL DEFAULT '{}' CHECK (cardinality(holder_fields) <= 30),
    start_field       text        NOT NULL DEFAULT '',
    end_field         text        NOT NULL DEFAULT '',
    valid_months      integer     CHECK (valid_months BETWEEN 1 AND 120),
    signed_status_ids uuid[]      NOT NULL DEFAULT '{}' CHECK (cardinality(signed_status_ids) <= 10),
    uploaded_status_id uuid       REFERENCES statuses (id) ON DELETE SET NULL,
    file_name         text        NOT NULL,
    storage_key       text        NOT NULL UNIQUE CHECK (storage_key ~ '^[0-9a-f]{64}$'),
    size_bytes        bigint      NOT NULL CHECK (size_bytes > 0),
    sha256            bytea       NOT NULL,
    placeholders      jsonb       NOT NULL DEFAULT '[]',
    signatures        integer     NOT NULL DEFAULT 0,
    created_by        uuid        REFERENCES users (id) ON DELETE SET NULL,
    updated_by        uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    archived_at       timestamptz,
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects (workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, source_project_id) REFERENCES projects (workspace_id, id) ON DELETE SET NULL (source_project_id),
    CHECK (source_project_id IS NULL OR source_project_id <> project_id),
    CHECK ((start_field = '') = (end_field = '') AND (end_field = '') = (valid_months IS NULL))
);
CREATE INDEX document_templates_project_idx ON document_templates (project_id);
CREATE INDEX document_templates_source_idx ON document_templates (source_project_id) WHERE source_project_id IS NOT NULL;
CREATE INDEX document_templates_uploaded_status_idx ON document_templates (uploaded_status_id) WHERE uploaded_status_id IS NOT NULL;
CREATE INDEX document_templates_created_by_idx ON document_templates (created_by) WHERE created_by IS NOT NULL;
CREATE INDEX document_templates_updated_by_idx ON document_templates (updated_by) WHERE updated_by IS NOT NULL;

CREATE TABLE document_issues (
    item_id        uuid        PRIMARY KEY,
    workspace_id   uuid        NOT NULL,
    template_id    uuid        NOT NULL,
    source_item_id uuid,
    holder_item_id uuid,
    renewed_from   uuid,
    created_by     uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, item_id) REFERENCES items (workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, template_id) REFERENCES document_templates (workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (source_item_id) REFERENCES items (id) ON DELETE SET NULL,
    FOREIGN KEY (holder_item_id) REFERENCES items (id) ON DELETE SET NULL,
    FOREIGN KEY (renewed_from) REFERENCES items (id) ON DELETE SET NULL
);
CREATE INDEX document_issues_template_idx ON document_issues (template_id);
CREATE INDEX document_issues_source_idx ON document_issues (source_item_id) WHERE source_item_id IS NOT NULL;
CREATE INDEX document_issues_holder_idx ON document_issues (holder_item_id) WHERE holder_item_id IS NOT NULL;
CREATE INDEX document_issues_renewed_idx ON document_issues (renewed_from) WHERE renewed_from IS NOT NULL;
CREATE INDEX document_issues_created_by_idx ON document_issues (created_by) WHERE created_by IS NOT NULL;

-- A template's old blob is purged like a deleted attachment's (after the
-- purge delay, so a point-in-time restore still finds it) when its row goes
-- or its file is replaced.
-- +goose StatementBegin
CREATE FUNCTION document_templates_queue_purge() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO attachment_blob_purges (storage_key, kind) VALUES (OLD.storage_key, 'deleted')
    ON CONFLICT (storage_key) DO UPDATE SET kind = 'deleted', purge_after = now();
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER document_templates_purge_delete AFTER DELETE ON document_templates
    FOR EACH ROW EXECUTE FUNCTION document_templates_queue_purge();
CREATE TRIGGER document_templates_purge_replace AFTER UPDATE OF storage_key ON document_templates
    FOR EACH ROW WHEN (OLD.storage_key IS DISTINCT FROM NEW.storage_key) EXECUTE FUNCTION document_templates_queue_purge();

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP TABLE IF EXISTS document_issues;
-- DROP TABLE fires no row triggers: queue the template blobs for purging
-- first, or they would stay in storage with nothing pointing at them.
INSERT INTO attachment_blob_purges (storage_key, kind)
    SELECT storage_key, 'deleted' FROM document_templates
    ON CONFLICT (storage_key) DO NOTHING;
DROP TABLE IF EXISTS document_templates;
DROP FUNCTION IF EXISTS document_templates_queue_purge();
