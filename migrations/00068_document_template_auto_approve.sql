-- +goose Up
-- Templates whose documents are approved as they are issued, on behalf of
-- the admin who turned it on (ADR-0100).
ALTER TABLE document_templates
    ADD COLUMN auto_approve boolean NOT NULL DEFAULT false,
    ADD COLUMN auto_approved_by uuid REFERENCES users (id),
    ADD CONSTRAINT document_templates_auto_approver CHECK (NOT auto_approve OR auto_approved_by IS NOT NULL);

-- +goose Down
ALTER TABLE document_templates
    DROP CONSTRAINT document_templates_auto_approver,
    DROP COLUMN auto_approved_by,
    DROP COLUMN auto_approve;
