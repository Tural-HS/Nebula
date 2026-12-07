-- Keycloak accounts created for invitations (ADR-0046). The outcome of the
-- last attempt is kept on the invitation so admins see it and can retry.
-- account_user_id is set only for an account Nebula itself created: a retry
-- may resend the set-password email to that account (while it has no
-- password) and never to anyone else's.
--
-- Locking: ADD COLUMN without a default is metadata-only (ACCESS EXCLUSIVE on
-- workspace_invitations for milliseconds); no rewrite, no backfill.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE workspace_invitations
    ADD COLUMN account_status text
        CONSTRAINT workspace_invitations_account_status_check
        CHECK (account_status IN ('existing', 'email_sent', 'email_failed', 'failed')),
    ADD COLUMN account_error text
        CONSTRAINT workspace_invitations_account_error_check CHECK (account_error ~ '^[a-z_]{1,40}$'),
    ADD COLUMN account_user_id uuid,
    ADD COLUMN account_updated_at timestamptz;

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE workspace_invitations
    DROP COLUMN IF EXISTS account_updated_at,
    DROP COLUMN IF EXISTS account_user_id,
    DROP COLUMN IF EXISTS account_error,
    DROP COLUMN IF EXISTS account_status;
