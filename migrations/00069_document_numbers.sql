-- Sequential document numbers (ADR-0101): a template with a number prefix
-- (e.g. "ETL-") gives every document it issues the next number of its own
-- counter ("ETL-1", "ETL-2", ...), shown by the {{doc_number}} placeholder.
--
-- document_templates.number_prefix: '' = the template does not number its
-- documents. document_templates.next_number: the counter, taken with
-- UPDATE ... RETURNING in the issuing transaction, so the row lock
-- serializes concurrent issues; it only goes up (a deleted document's number
-- is not given again).
-- document_issues.doc_number: the number given at issue, frozen (a
-- re-render or a prefix change does not touch it). Documents issued before
-- keep NULL.
--
-- Locking: ADD COLUMN with a constant default is metadata-only; the unique
-- index is built on a small table (a few rows per issued document) under
-- the short lock timeout.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE document_templates
    ADD COLUMN number_prefix text NOT NULL DEFAULT '' CHECK (char_length(number_prefix) <= 20),
    ADD COLUMN next_number bigint NOT NULL DEFAULT 1 CHECK (next_number >= 1);
ALTER TABLE document_issues ADD COLUMN doc_number text CHECK (char_length(doc_number) <= 40);
CREATE UNIQUE INDEX document_issues_doc_number_idx ON document_issues (template_id, doc_number) WHERE doc_number IS NOT NULL;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP INDEX IF EXISTS document_issues_doc_number_idx;
ALTER TABLE document_issues DROP COLUMN IF EXISTS doc_number;
ALTER TABLE document_templates DROP COLUMN IF EXISTS next_number, DROP COLUMN IF EXISTS number_prefix;
