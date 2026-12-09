-- +goose Up
-- The file name of rendered documents, with placeholders (ADR-0098); '' keeps
-- the default "<template> <key> (<kind>)".
ALTER TABLE document_templates
    ADD COLUMN output_name text NOT NULL DEFAULT '' CHECK (char_length(output_name) <= 200);

-- +goose Down
ALTER TABLE document_templates DROP COLUMN output_name;
