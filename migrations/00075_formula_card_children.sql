-- Card-only children in formulas (ADR-0118): @card_children counts an item's
-- live, not cancelled subtasks whose type is shown only in the parent's card
-- (item_types.card_only, ADR-0099), e.g. the drivers of a lease. Children
-- change through many paths (the card's "+ add driver" and "remove", the
-- new-lease form, bulk edits, deletes, rules), so, as for linked formulas
-- (00061), one row trigger on items notices: when a card-only subtask is
-- created, deleted, or changes status, parent or type, the workspace's
-- formula recompute pass is (re)started if an active formula uses
-- @card_children. The item write paths also refresh the parent at once; the
-- pass is the safety net for every other path (within a minute).
--
-- The recompute's own writes set nebula.computed_only and are ignored.
--
-- Cost: nothing for top-level items (parent_id is checked first); for a
-- subtask one primary-key lookup in item_types and, for a card-only one, one
-- lookup in field_definitions (a few hundred rows per workspace at most).
--
-- Locking: CREATE TRIGGER takes a SHARE ROW EXCLUSIVE lock on items for a
-- moment; no table is rewritten.

-- +goose Up
SET LOCAL lock_timeout = '5s';

-- +goose StatementBegin
CREATE FUNCTION items_formula_card_children() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    ws uuid;
BEGIN
    IF current_setting('nebula.computed_only', true) = 'on' THEN
        RETURN NULL;
    END IF;
    IF TG_OP = 'DELETE' THEN
        ws := OLD.workspace_id;
        IF OLD.parent_id IS NULL OR NOT EXISTS (SELECT 1 FROM item_types t WHERE t.id = OLD.item_type_id AND t.card_only) THEN
            RETURN NULL;
        END IF;
    ELSIF TG_OP = 'INSERT' THEN
        ws := NEW.workspace_id;
        IF NEW.parent_id IS NULL OR NOT EXISTS (SELECT 1 FROM item_types t WHERE t.id = NEW.item_type_id AND t.card_only) THEN
            RETURN NULL;
        END IF;
    ELSE
        ws := NEW.workspace_id;
        IF (NEW.parent_id IS NULL AND OLD.parent_id IS NULL)
           OR NOT EXISTS (SELECT 1 FROM item_types t WHERE t.id IN (NEW.item_type_id, OLD.item_type_id) AND t.card_only) THEN
            RETURN NULL;
        END IF;
    END IF;
    IF EXISTS (SELECT 1 FROM field_definitions f
               WHERE f.workspace_id = ws AND f.field_type = 'formula' AND f.archived_at IS NULL
                 AND f.options -> 'formula' -> 'refs' ? '@card_children') THEN
        INSERT INTO formula_recompute (workspace_id) VALUES (ws)
        ON CONFLICT (workspace_id) DO UPDATE SET pending = true, after_id = NULL, requested_at = now(), finished_at = NULL;
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER items_formula_card_children_insert_delete AFTER INSERT OR DELETE ON items
    FOR EACH ROW EXECUTE FUNCTION items_formula_card_children();
CREATE TRIGGER items_formula_card_children_update AFTER UPDATE ON items
    FOR EACH ROW
    WHEN (OLD.status_id IS DISTINCT FROM NEW.status_id OR OLD.deleted_at IS DISTINCT FROM NEW.deleted_at
          OR OLD.parent_id IS DISTINCT FROM NEW.parent_id OR OLD.item_type_id IS DISTINCT FROM NEW.item_type_id)
    EXECUTE FUNCTION items_formula_card_children();

-- +goose Down
-- Older releases do not know @card_children: a formula that uses it no
-- longer compiles there and its stored values are left as they are.
SET LOCAL lock_timeout = '5s';
DROP TRIGGER IF EXISTS items_formula_card_children_update ON items;
DROP TRIGGER IF EXISTS items_formula_card_children_insert_delete ON items;
DROP FUNCTION IF EXISTS items_formula_card_children();
