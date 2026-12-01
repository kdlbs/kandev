package store

import (
	"context"
	"errors"

	"github.com/jmoiron/sqlx"
)

// WithAuthMutation serializes durable account and credential mutations across
// every process sharing the auth database. No external I/O belongs inside it.
func (s *Store) WithAuthMutation(ctx context.Context, apply func(*sqlx.Tx) error) error {
	return WithAuthMutation(ctx, s.db, apply)
}

// WithAuthMutation also supports offline maintenance against an existing
// schema without initializing it or creating an auth service.
func WithAuthMutation(ctx context.Context, writer *sqlx.DB, apply func(*sqlx.Tx) error) error {
	tx, err := writer.BeginTxx(ctx, nil)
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

// CommitLegacyCredential commits a non-bound credential and its account
// writes together when no canonical browser transport is configured.
func (s *Store) CommitLegacyCredential(ctx context.Context, session *Session, apply func(context.Context, *sqlx.Tx) error) error {
	return s.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		if err := apply(ctx, tx); err != nil {
			return err
		}
		return insertSession(ctx, tx, session)
	})
}

func InsertLocalPasswordInTransaction(ctx context.Context, tx *sqlx.Tx, userID, email, passwordHash string) error {
	identity := LoginIdentity{UserID: userID, Provider: ProviderLocal, Subject: email, PasswordHash: passwordHash}
	return insertIdentity(ctx, tx, &identity)
}

// RevokeUserSessionsInTransaction retires the user's browser ownership with
// each revoked session. It does not touch personal access tokens.
func RevokeUserSessionsInTransaction(ctx context.Context, tx *sqlx.Tx, userID, keepSessionID string) error {
	if keepSessionID == "" {
		return revokeSessionsMatching(ctx, tx, `user_id = ?`, userID)
	}
	return revokeSessionsMatching(ctx, tx, `user_id = ? AND id <> ?`, userID, keepSessionID)
}

// RevokeAccountCredentials invalidates sessions and PATs as part of the same
// transaction that disables the account. Browser delivery reservations remain.
func RevokeAccountCredentials(ctx context.Context, tx *sqlx.Tx, userID string) error {
	if err := revokeSessionsMatching(ctx, tx, `user_id = ?`, userID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM auth_api_tokens WHERE user_id = ?`), userID)
	return err
}

func (s *Store) revokeSessions(ctx context.Context, condition string, args ...any) error {
	return s.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		return revokeSessionsMatching(ctx, tx, condition, args...)
	})
}

// The caller holds the auth mutation guard. Retire current owners in the
// same transaction, but keep the delayed-delivery reservations intact.
func revokeSessionsMatching(ctx context.Context, tx *sqlx.Tx, condition string, args ...any) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_browser_owners
		SET session_id = '', revision = CASE WHEN revision < 9223372036854775807 THEN revision + 1 ELSE revision END
		WHERE session_id IN (SELECT id FROM auth_sessions WHERE `+condition+`)`), args...)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`DELETE FROM auth_sessions WHERE `+condition), args...)
	return err
}
