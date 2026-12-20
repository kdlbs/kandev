package store

import (
	"context"
	"errors"

	"github.com/jmoiron/sqlx"
)

// WithAuthMutation serializes durable account and credential changes across
// every process sharing the auth database. Adapter I/O must happen outside it.
func (s *Store) WithAuthMutation(ctx context.Context, apply func(*sqlx.Tx) error) error {
	return WithAuthMutation(ctx, s.db, apply)
}

// WithAuthMutation also supports offline maintenance against an initialized
// database without running startup migrations.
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

// LockAuthMutation acquires the shared account-mutation row in an existing
// transaction.
func LockAuthMutation(ctx context.Context, tx *sqlx.Tx) error {
	result, err := tx.ExecContext(ctx, `UPDATE auth_mutation_guard SET id = id WHERE id = 1`)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return errors.New("auth mutation guard row missing")
	}
	return nil
}
