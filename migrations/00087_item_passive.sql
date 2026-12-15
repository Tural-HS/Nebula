-- Active / passive items (ADR-0131). A customer who finished or left is made
-- passive: the item drops out of the working lists (an "Arxiv (passiv)"
-- filter shows it) and out of every scheduled step (monthly close, due date
-- step, reminders, overdue/late events, digests, automatic documents), but
-- stays findable and opens by its link. It is not a deletion (ADR-0121) and
-- not a workflow status, so it works for every item type.
--
-- items.passive_at: when the item was made passive; NULL = active. Who did
-- it is in the audit log (item.deactivated / item.reactivated events).
--
-- Locking: ADD COLUMN without a default is a metadata-only change; it takes
-- ACCESS EXCLUSIVE on items for milliseconds (lock_timeout guards a long
-- queue behind a running transaction). No index: lists already narrow by
-- project, and a passive-only scan of one project's rows is cheap at the
-- sizes involved (thousands of items).

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE items ADD COLUMN passive_at timestamptz;

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE items DROP COLUMN IF EXISTS passive_at;
