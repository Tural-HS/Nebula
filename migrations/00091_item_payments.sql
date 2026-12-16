-- Payment journal (ADR-0135): an accidental "paid" tick is undone as one
-- operation, from a record of what that payment changed, not from diffs.
--
-- item_payments: one row per tick of a project's cycle paid field (ADR-0055)
-- from not true to true, keyed by the item.updated event of the tick. It
-- keeps the item's late history for the paid due date as it was right
-- before the tick (late_before: the late period row, the open late mark,
-- the paid mark), because the items_record_late_period trigger changes it.
--
-- item_payment_effects: what the payment caused afterwards, each written in
-- the transaction that caused it: item edits of the rules and of the monthly
-- cycle's roll ("item_update", with the event's from/to changes), linked
-- items deleted by delete_linked ("linked_deleted", with the link) and
-- documents issued by issue_document ("document_issued").
--
-- Locking: both tables are new objects; nothing existing is rewritten or
-- locked.

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE item_payments (
    event_id        bigint PRIMARY KEY,
    workspace_id    uuid NOT NULL,
    item_id         uuid NOT NULL,
    due_date        date,
    paid_on         date NOT NULL,
    actor_id        uuid,
    late_before     jsonb NOT NULL DEFAULT '{}',
    created_at      timestamptz NOT NULL DEFAULT now(),
    reverted_at     timestamptz,
    reverted_by     uuid,
    revert_event_id bigint,
    FOREIGN KEY (workspace_id, item_id) REFERENCES items (workspace_id, id) ON DELETE CASCADE,
    CHECK ((reverted_at IS NULL) = (revert_event_id IS NULL))
);

CREATE INDEX item_payments_item_idx ON item_payments (item_id, event_id DESC);

CREATE TABLE item_payment_effects (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    payment_event_id bigint NOT NULL REFERENCES item_payments (event_id) ON DELETE CASCADE,
    kind             text NOT NULL CHECK (kind IN ('item_update', 'linked_deleted', 'document_issued')),
    item_id          uuid NOT NULL,
    data             jsonb NOT NULL DEFAULT '{}',
    created_at       timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX item_payment_effects_payment_idx ON item_payment_effects (payment_event_id, id);

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP TABLE IF EXISTS item_payment_effects;
DROP TABLE IF EXISTS item_payments;
