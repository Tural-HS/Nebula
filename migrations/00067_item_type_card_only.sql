-- +goose Up
-- Card-only item types (ADR-0099): their sub-items (a lease's drivers) are
-- shown only on the parent's card, never in lists, counters or home.
ALTER TABLE item_types ADD COLUMN card_only boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE item_types DROP COLUMN card_only;
