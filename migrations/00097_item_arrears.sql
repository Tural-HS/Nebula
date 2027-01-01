-- What is left of a late customer's closed months (ADR-0159).
--
-- One row per item and payment day of a closed month. The item's own balance
-- field is always the current month's, so the month's totals start equal to
-- the plan. Rows before items.due_date (the first unpaid month) are history.
--
-- Locking: a new table; nothing existing is rewritten or locked.

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE item_arrears (
    workspace_id uuid NOT NULL,
    item_id      uuid NOT NULL,
    due_date     date NOT NULL,
    amount       numeric NOT NULL CHECK (amount >= 0),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (item_id, due_date),
    FOREIGN KEY (workspace_id, item_id) REFERENCES items (workspace_id, id) ON DELETE CASCADE
);

-- +goose Down
-- The closed months' amounts are lost; the previous image counts them again
-- from the balance and the monthly payment.
SET LOCAL lock_timeout = '5s';
DROP TABLE IF EXISTS item_arrears;
