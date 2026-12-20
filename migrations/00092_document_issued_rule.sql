-- Who issued a document (ADR-0147): the name of the rule that issued it,
-- kept as text so it survives the rule being renamed or deleted. NULL for a
-- document issued by hand and for those issued before this migration (the
-- card then says "automatic" without a rule name).
--
-- Locking: ADD COLUMN without a default is metadata-only (ACCESS EXCLUSIVE
-- for milliseconds); lock_timeout guards a long queue.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE document_issues ADD COLUMN issued_rule text CHECK (issued_rule IS NULL OR length(issued_rule) <= 200);

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE document_issues DROP COLUMN IF EXISTS issued_rule;
