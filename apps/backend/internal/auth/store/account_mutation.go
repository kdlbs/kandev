package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// InsertIdentityInAuthTransaction stores a credential with its owning account
// while the shared auth mutation guard is held.
func InsertIdentityInAuthTransaction(ctx context.Context, tx *sqlx.Tx, identity *LoginIdentity) error {
	if identity.ID == "" {
		identity.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	identity.CreatedAt = now
	identity.UpdatedAt = now
	_, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_identities
		(id, user_id, provider, subject, password_hash, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`), identity.ID, identity.UserID, identity.Provider,
		identity.Subject, identity.PasswordHash, identity.CreatedAt, identity.UpdatedAt)
	return err
}

// InsertInviteInAuthTransaction stores a privileged invitation under the same
// serialized boundary used for account authority changes.
func InsertInviteInAuthTransaction(ctx context.Context, tx *sqlx.Tx, invite *Invite) error {
	if invite.ID == "" {
		invite.ID = uuid.NewString()
	}
	invite.CreatedAt = time.Now().UTC()
	_, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_invites
		(id, token_sha256, email, role, org_id, created_by, created_at, expires_at, used_by, used_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`), invite.ID, invite.TokenHash, invite.Email,
		invite.Role, invite.OrgID, invite.CreatedBy, invite.CreatedAt, invite.ExpiresAt,
		invite.UsedBy, invite.UsedAt)
	return err
}

// DeleteAccountCredentialsInTransaction revokes every browser session and
// token grant owned by an account in the same writer transaction as the
// account status change.
func DeleteAccountCredentialsInTransaction(ctx context.Context, tx *sqlx.Tx, userID string) error {
	if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM auth_sessions WHERE user_id = ?`), userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM auth_external_agent_grants WHERE token_id IN
		(SELECT id FROM auth_api_tokens WHERE user_id = ?)`), userID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM auth_api_tokens WHERE user_id = ?`), userID)
	return err
}
