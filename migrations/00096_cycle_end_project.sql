-- The project whose closed items end a customer's payments (ADR-0157).
--
-- period_cycles.end_project_id: e.g. the lease register; NULL turns it off.
-- period_cycles.end_match: the field both items share (the car's number);
-- the titles must be equal too, since a car can go to another customer.
--
-- Locking: ADD COLUMN without a default is metadata-only; the foreign key and
-- the CHECK scan period_cycles, a handful of rows.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE period_cycles
	ADD COLUMN end_project_id uuid,
	ADD COLUMN end_match text,
	ADD CONSTRAINT period_cycles_end_check CHECK (end_project_id IS NULL OR end_match ~ '^[a-z][a-z0-9_]{0,62}$'),
	ADD CONSTRAINT period_cycles_end_project_fkey FOREIGN KEY (workspace_id, end_project_id) REFERENCES projects (workspace_id, id)
		ON DELETE SET NULL (end_project_id);

-- +goose Down
-- Only the setting is lost; the previous image does not read the columns.
SET LOCAL lock_timeout = '5s';
ALTER TABLE period_cycles DROP COLUMN IF EXISTS end_match, DROP COLUMN IF EXISTS end_project_id;
