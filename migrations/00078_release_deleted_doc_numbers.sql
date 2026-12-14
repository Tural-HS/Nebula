-- A deleted document gives its number back (ADR-0121). Documents deleted
-- before this release still hold theirs, which blocks the number for the
-- template (document_issues_doc_number_idx): a register restarted at 102
-- skipped to 103 because a deleted test document kept 102.

-- +goose Up
UPDATE document_issues d SET doc_number = NULL
FROM items i
WHERE i.id = d.item_id AND i.deleted_at IS NOT NULL AND d.doc_number IS NOT NULL;

-- +goose Down
-- Released numbers are not restored: they may have been given again.
SELECT 1;
