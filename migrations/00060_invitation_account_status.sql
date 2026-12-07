-- One account status for "the address has an account now" (ADR-0046, M1):
-- 'existing' and 'email_sent' told a workspace admin which addresses already
-- had a Keycloak account. Both become 'account_ensured'; only the operator
-- log keeps the difference.
--
-- Locking: goose runs this file in one transaction, so the ACCESS EXCLUSIVE
-- lock taken by DROP CONSTRAINT is held until commit (UPDATE and VALIDATE
-- included). Acceptable: workspace_invitations is small (pending invitations)
-- and the UPDATE touches only rows with an account attempt; lock_timeout 5s.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE workspace_invitations DROP CONSTRAINT IF EXISTS workspace_invitations_account_status_check;
UPDATE workspace_invitations SET account_status = 'account_ensured'
    WHERE account_status IN ('existing', 'email_sent');
ALTER TABLE workspace_invitations ADD CONSTRAINT workspace_invitations_account_status_check
    CHECK (account_status IN ('account_ensured', 'email_failed', 'failed')) NOT VALID;
ALTER TABLE workspace_invitations VALIDATE CONSTRAINT workspace_invitations_account_status_check;

-- +goose Down
-- The old statuses cannot be told apart again; 'existing' is the one older
-- code treats as "nothing to retry".
SET LOCAL lock_timeout = '5s';
ALTER TABLE workspace_invitations DROP CONSTRAINT IF EXISTS workspace_invitations_account_status_check;
UPDATE workspace_invitations SET account_status = 'existing' WHERE account_status = 'account_ensured';
ALTER TABLE workspace_invitations ADD CONSTRAINT workspace_invitations_account_status_check
    CHECK (account_status IN ('existing', 'email_sent', 'email_failed', 'failed')) NOT VALID;
ALTER TABLE workspace_invitations VALIDATE CONSTRAINT workspace_invitations_account_status_check;
