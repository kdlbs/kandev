package org

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
)

// WithTx runs one transaction against the organization writer.
func (s *Store) WithTx(ctx context.Context, apply func(*sqlx.Tx) error) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := apply(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// LockTenantMutation serializes tenant deletion with managed-reference
// writers under the shared auth mutation guard when the auth owner exists.
func LockTenantMutation(ctx context.Context, tx *sqlx.Tx) error {
	exists, err := db.TableExistsContext(ctx, tx, "auth_mutation_guard")
	if err != nil || !exists {
		return err
	}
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

func (s *Store) GetTx(ctx context.Context, tx *sqlx.Tx, id string) (*Org, error) {
	row := tx.QueryRowxContext(ctx, tx.Rebind(`SELECT `+orgColumns+` FROM orgs WHERE id = ?`), id)
	o, err := scanOrg(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrOrgNotFound
	}
	return o, err
}

func (s *Store) CountTx(ctx context.Context, tx *sqlx.Tx) (int, error) {
	var n int
	err := tx.GetContext(ctx, &n, `SELECT COUNT(*) FROM orgs`)
	return n, err
}

// CountActiveTx counts tenants that are not already marked for deletion.
// Already-marked tenants count as deleting for the last-tenant guard.
func (s *Store) CountActiveTx(ctx context.Context, tx *sqlx.Tx) (int, error) {
	var n int
	err := tx.GetContext(ctx, &n, `SELECT COUNT(*) FROM orgs o
		WHERE NOT EXISTS (SELECT 1 FROM org_deletions d WHERE d.org_id = o.id)`)
	return n, err
}

func (s *Store) HasDeletionIntentTx(ctx context.Context, tx *sqlx.Tx, orgID string) (bool, error) {
	var exists bool
	err := tx.GetContext(ctx, &exists, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM org_deletions WHERE org_id = ?
	)`), orgID)
	return exists, err
}

func (s *Store) InsertDeletionIntentTx(ctx context.Context, tx *sqlx.Tx, orgID string, now time.Time) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO org_deletions (org_id, started_at, updated_at)
		VALUES (?, ?, ?) ON CONFLICT (org_id) DO UPDATE SET updated_at = EXCLUDED.updated_at`),
		orgID, now.UTC(), now.UTC())
	return err
}

func (s *Store) DeleteDeletionIntentTx(ctx context.Context, tx *sqlx.Tx, orgID string) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM org_deletions WHERE org_id = ?`), orgID)
	return err
}

func (s *Store) DeleteTx(ctx context.Context, tx *sqlx.Tx, id string) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM orgs WHERE id = ?`), id)
	return err
}

// HasDeletionIntent reports whether a durable tenant deletion marker exists.
func (s *Store) HasDeletionIntent(ctx context.Context, orgID string) (bool, error) {
	var exists bool
	err := db.QueryerFor(ctx, s.ro).QueryRowContext(ctx, s.ro.Rebind(`SELECT EXISTS (
		SELECT 1 FROM org_deletions WHERE org_id = ?
	)`), orgID).Scan(&exists)
	return exists, err
}
