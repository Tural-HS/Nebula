-- Letter blanks (ADR-0111).
--
-- document_templates.letter: a template with this setting is not a document
-- issued from a source item but the letterhead of a register's outgoing
-- letters: {"number_field", "date_field", "values"}. The letter is an item of
-- the template's project and type; its text is the item's description.
-- One live blank per project and item type.
--
-- Locking: ADD COLUMN without a default is metadata-only. The unique index is
-- built on a table of a few rows (one per template); the SHARE lock it takes
-- is held for milliseconds, so it is not built CONCURRENTLY.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE document_templates ADD COLUMN letter jsonb;
CREATE UNIQUE INDEX document_templates_letter_idx ON document_templates (project_id, type_key)
    WHERE letter IS NOT NULL AND archived_at IS NULL;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP INDEX IF EXISTS document_templates_letter_idx;
ALTER TABLE document_templates DROP COLUMN IF EXISTS letter;
