package store

import (
	"context"
	"errors"

	"github.com/jmoiron/sqlx"
)

// WithAuthMutation serializes durable account and credential mutations across
// every process sharing the auth database. No external I/O belongs inside it.
func (s *Store) WithAuthMutation(ctx context.Context, apply func(*sqlx.Tx) error) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := LockAuthMutation(ctx, tx); err != nil {
		return err
	}
	if err := apply(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// LockAuthMutation acquires the same guard for an existing transaction.
func LockAuthMutation(ctx context.Context, tx *sqlx.Tx) error {
	locked, err := tx.ExecContext(ctx, `UPDATE auth_mutation_guard SET id = id WHERE id = 1`)
	if err != nil {
		return err
	}
	count, err := locked.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("auth mutation guard row missing")
	}
	return nil
}

// RevokeAccountCredentials invalidates sessions and PATs as part of the same
// transaction that disables the account. Browser delivery reservations remain.
func RevokeAccountCredentials(ctx context.Context, tx *sqlx.Tx, userID string) error {
	if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM auth_sessions WHERE user_id = ?`), userID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM auth_api_tokens WHERE user_id = ?`), userID)
	return err
}
