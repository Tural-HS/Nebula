-- Renewal on Done (ADR-0073): a reminder rule with renew_from creates the
-- next period's item when the renewal status is set to Done. One row per
-- item and date field records that it was renewed, so it happens once,
-- whatever the status does later.
--
-- Locking: a new, empty table.

-- +goose Up
CREATE TABLE date_renewals (
    item_id     uuid        NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    field_key   text        NOT NULL,
    new_item_id uuid        REFERENCES items (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (item_id, field_key)
);

-- +goose Down
DROP TABLE IF EXISTS date_renewals;
