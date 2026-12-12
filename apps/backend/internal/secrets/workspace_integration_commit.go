package secrets

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
)

// CommitWorkspaceIntegrationCredential pairs a reserved credential with its
// owning configuration on the same writer. The callback must use the supplied
// transaction; an error rolls both changes back without compensating writes.
func (s *sqliteStore) CommitWorkspaceIntegrationCredential(ctx context.Context, writer *sqlx.DB, id, name, value string, apply func(*sqlx.Tx) error) error {
	if writer != s.db || !IsWorkspaceIntegrationID(id) || apply == nil {
		return fmt.Errorf("workspace integration credential requires a shared writer and configuration mutation")
	}
	ciphertext, nonce, err := Encrypt([]byte(value), s.crypto.Key())
	if err != nil {
		return fmt.Errorf("encrypt integration credential: %w", err)
	}
	tx, err := writer.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().UTC()
	owner := scopeOwnerForSecret(ctx, id)
	result, err := tx.ExecContext(ctx, writer.Rebind(`
  INSERT INTO secrets (id,name,user_id,scope,owner_kind,use_policy,encrypted_value,nonce,created_at,updated_at)
  VALUES (?,?,?,?,?,?,?,?,?,?)
  ON CONFLICT(id) DO UPDATE SET encrypted_value=excluded.encrypted_value,nonce=excluded.nonce,updated_at=excluded.updated_at
  WHERE secrets.owner_kind=? AND secrets.scope=? AND (secrets.user_id='' OR ?='' OR secrets.user_id=?)`),
		id, name, owner, ScopeGlobal, OwnerKindUser, UsePolicyOwner, ciphertext, nonce, now, now, OwnerKindUser, ScopeGlobal, owner, owner)
	if err != nil {
		return fmt.Errorf("store integration credential: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return ErrNotFound
	}
	if err := apply(tx); err != nil {
		return err
	}
	return tx.Commit()
}
