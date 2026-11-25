package store

import (
	"context"
	"errors"
	"regexp"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Keycloak accounts for invitations (ADR-0046). The Keycloak calls happen in
// the server package after the invitation is committed; the store keeps
// their outcome and the audit trail.

const invitationAccountAction = "invitation.account_provisioned"

// Account statuses as stored and shown to workspace admins. Whether the
// address already had an account is deliberately not among them (it would
// let any workspace owner probe the realm): AccountEnsured covers both, and
// only the operator log tells them apart.
const (
	AccountEnsured     = "account_ensured" // the address has an account; Nebula's new one got its email
	AccountEmailFailed = "email_failed"    // Nebula's account exists, Keycloak could not send the email
	AccountFailed      = "failed"          // no account was made
)

// AccountOutcome is the result of one account attempt, as recorded.
type AccountOutcome struct {
	Status string // AccountEnsured, AccountEmailFailed, AccountFailed
	Code   string // error code, "" on success
}

var accountStatuses = map[string]bool{AccountEnsured: true, AccountEmailFailed: true, AccountFailed: true}

var accountCode = regexp.MustCompile(`^[a-z_]{1,40}$`)

// InvitationAccount returns a pending invitation's email and the Keycloak
// account Nebula created for it earlier ("" if none).
func (s *Store) InvitationAccount(ctx context.Context, wsID, id uuid.UUID) (email, ownedUserID string, err error) {
	var owned *uuid.UUID
	err = s.pool.QueryRow(ctx, `SELECT email, account_user_id FROM workspace_invitations
		WHERE workspace_id = $1 AND id = $2 AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now()`,
		wsID, id).Scan(&email, &owned)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	if owned != nil {
		ownedUserID = owned.String()
	}
	return email, ownedUserID, nil
}

// SetInvitationAccountUser records that Nebula created this Keycloak account
// for the invitation, before any email is sent to it.
func (s *Store) SetInvitationAccountUser(ctx context.Context, wsID, id uuid.UUID, keycloakUserID string) error {
	uid, err := uuid.Parse(keycloakUserID)
	if err != nil {
		return invalid("account_user_id", "must be a UUID")
	}
	tag, err := s.pool.Exec(ctx, `UPDATE workspace_invitations SET account_user_id = $3, account_updated_at = now()
		WHERE workspace_id = $1 AND id = $2`, wsID, id, uid)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// RecordInvitationAccount stores an attempt's outcome and appends the audit
// event invitation.account_provisioned (email, outcome, code: no token,
// secret or Keycloak response, and not whether the account existed).
func (s *Store) RecordInvitationAccount(ctx context.Context, wsID, actorID, id uuid.UUID, o AccountOutcome) error {
	if !accountStatuses[o.Status] || (o.Code != "" && !accountCode.MatchString(o.Code)) {
		return errors.New("invalid account outcome")
	}
	return s.inTx(ctx, func(tx pgx.Tx) error {
		var email string
		var code *string
		if o.Code != "" {
			code = &o.Code
		}
		err := tx.QueryRow(ctx, `UPDATE workspace_invitations
			SET account_status = $3, account_error = $4, account_updated_at = now()
			WHERE workspace_id = $1 AND id = $2 RETURNING email`, wsID, id, o.Status, code).Scan(&email)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		payload := map[string]any{"email": email, "outcome": o.Status}
		if o.Code != "" {
			payload["code"] = o.Code
		}
		return appendEvent(ctx, tx, wsID, actorID, "invitation", id, invitationAccountAction, payload)
	})
}

// WorkspaceIDsBySlug resolves workspace slugs to IDs; unknown slugs are
// missing from the result.
func (s *Store) WorkspaceIDsBySlug(ctx context.Context, slugs []string) (map[string]uuid.UUID, error) {
	rows, err := s.pool.Query(ctx, `SELECT slug, id FROM workspaces WHERE slug = ANY($1)`, slugs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]uuid.UUID{}
	for rows.Next() {
		var slug string
		var id uuid.UUID
		if err := rows.Scan(&slug, &id); err != nil {
			return nil, err
		}
		out[slug] = id
	}
	return out, rows.Err()
}
