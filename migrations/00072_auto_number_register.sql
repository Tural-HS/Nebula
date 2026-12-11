-- Auto-numbered fields and document registers (ADR-0107).
--
-- field_definitions.next_number: NULL = an ordinary field. Set (number fields
-- only) = the field is numbered by the server: every new item whose type
-- uses it gets the next value, taken with UPDATE ... RETURNING in the
-- creating transaction, so the row lock serializes concurrent creates. It
-- only goes up; people and rules cannot write the value.
-- document_templates.register: NULL = no register. Set = every document the
-- template issues also creates a register entry in the same transaction,
-- and the document number shares the register's counter (ETL-132 = G№ 132).
--
-- Locking: ADD COLUMN without a default is metadata-only; the CHECKs
-- validate a handful of rows. The ACCESS EXCLUSIVE locks are held for
-- milliseconds.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE field_definitions
    ADD COLUMN next_number bigint CHECK (next_number >= 1),
    ADD CONSTRAINT field_definitions_next_number_type CHECK (next_number IS NULL OR field_type = 'number');
ALTER TABLE document_templates
    ADD COLUMN register jsonb CHECK (register IS NULL OR jsonb_typeof(register) = 'object');

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE document_templates DROP COLUMN IF EXISTS register;
ALTER TABLE field_definitions
    DROP CONSTRAINT IF EXISTS field_definitions_next_number_type,
    DROP COLUMN IF EXISTS next_number;
