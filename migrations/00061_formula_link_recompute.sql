-- Linked formulas (ADR-0089): a formula with options.formula.link reads
-- @link_overdue from the items of another project that share a match value
-- (e.g. REY reads how late the MAH card with the same nv_number is). Those
-- source items change through many paths (edits, bulk edits, imports, the
-- monthly close, recurring tasks, rules), so one row trigger on items is the
-- single place that notices: when an item of a linked source project is
-- created, deleted, or changes status, due date, fields or project, the
-- workspace's formula recompute pass is (re)started. The worker picks it up
-- within a minute (ADR-0030).
--
-- The recompute's own writes set nebula.computed_only and are ignored, so
-- two formulas linked to each other's projects cannot loop.
--
-- Cost: one indexed lookup in field_definitions per written item (a few
-- hundred rows per workspace at most); the upsert runs only for items of a
-- linked project.
--
-- Locking: CREATE TRIGGER takes a SHARE ROW EXCLUSIVE lock on items for a
-- moment; no table is rewritten.

-- +goose Up
SET LOCAL lock_timeout = '5s';

-- +goose StatementBegin
CREATE FUNCTION items_formula_link_source() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    ws   uuid;
    pnew uuid;
    pold uuid;
BEGIN
    IF current_setting('nebula.computed_only', true) = 'on' THEN
        RETURN NULL;
    END IF;
    IF TG_OP = 'DELETE' THEN
        ws := OLD.workspace_id; pold := OLD.project_id;
    ELSIF TG_OP = 'INSERT' THEN
        ws := NEW.workspace_id; pnew := NEW.project_id;
    ELSE
        ws := NEW.workspace_id; pnew := NEW.project_id; pold := OLD.project_id;
    END IF;
    IF EXISTS (SELECT 1 FROM field_definitions f
               WHERE f.workspace_id = ws AND f.field_type = 'formula' AND f.archived_at IS NULL
                 AND (f.options -> 'formula' -> 'link' ->> 'project_id') IN (pnew::text, pold::text)) THEN
        INSERT INTO formula_recompute (workspace_id) VALUES (ws)
        ON CONFLICT (workspace_id) DO UPDATE SET pending = true, after_id = NULL, requested_at = now(), finished_at = NULL;
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER items_formula_link_insert_delete AFTER INSERT OR DELETE ON items
    FOR EACH ROW EXECUTE FUNCTION items_formula_link_source();
CREATE TRIGGER items_formula_link_update AFTER UPDATE ON items
    FOR EACH ROW
    WHEN (OLD.status_id IS DISTINCT FROM NEW.status_id OR OLD.due_date IS DISTINCT FROM NEW.due_date
          OR OLD.fields IS DISTINCT FROM NEW.fields OR OLD.deleted_at IS DISTINCT FROM NEW.deleted_at
          OR OLD.project_id IS DISTINCT FROM NEW.project_id)
    EXECUTE FUNCTION items_formula_link_source();

-- +goose Down
-- Older releases do not know options.formula.link: a linked formula no
-- longer compiles there and its stored values are left as they are.
SET LOCAL lock_timeout = '5s';
DROP TRIGGER IF EXISTS items_formula_link_update ON items;
DROP TRIGGER IF EXISTS items_formula_link_insert_delete ON items;
DROP FUNCTION IF EXISTS items_formula_link_source();
