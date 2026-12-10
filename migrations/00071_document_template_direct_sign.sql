-- Templates whose documents are signed without an approval (ADR-0103):
-- issued straight into a signed status that requires no approval, and
-- rendered with the signature there. direct_sign_by is the admin who turned
-- it on, for the audit trail.
--
-- Locking: ADD COLUMN with a constant default is metadata-only; the CHECK
-- validates a handful of rows. The ACCESS EXCLUSIVE lock on
-- document_templates is held for milliseconds.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE document_templates
    ADD COLUMN direct_sign boolean NOT NULL DEFAULT false,
    ADD COLUMN direct_sign_by uuid REFERENCES users (id),
    ADD CONSTRAINT document_templates_direct_signer CHECK (NOT direct_sign OR direct_sign_by IS NOT NULL);

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE document_templates
    DROP CONSTRAINT document_templates_direct_signer,
    DROP COLUMN direct_sign_by,
    DROP COLUMN direct_sign;
