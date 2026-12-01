package runtimeflags

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
)

func (s *SQLiteStore) initAuthOverrideSchema(timestampType string) error {
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS runtime_auth_override_guard (id INTEGER PRIMARY KEY CHECK (id = 1))`,
		`INSERT INTO runtime_auth_override_guard (id) VALUES (1) ON CONFLICT (id) DO NOTHING`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS runtime_auth_override_provenance (
			key TEXT PRIMARY KEY, value INTEGER NOT NULL CHECK (value IN (0, 1)), updated_at %s NOT NULL
		)`, timestampType),
	} {
		if _, err := s.writer.Exec(stmt); err != nil {
			return fmt.Errorf("create authentication override provenance: %w", err)
		}
	}
	return nil
}

func (s *SQLiteStore) updateAuthOverrides(ctx context.Context, plan func(map[string]authOverride) ([]authOverrideChange, error)) error {
	tx, err := s.writer.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockAuthOverrides(ctx, tx); err != nil {
		return err
	}
	existing, err := loadAuthOverrides(ctx, tx)
	if err != nil {
		return err
	}
	changes, err := plan(existing)
	if err != nil {
		return err
	}
	for _, change := range changes {
		if err := applyAuthOverride(ctx, tx, change); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func lockAuthOverrides(ctx context.Context, tx *sqlx.Tx) error {
	result, err := tx.ExecContext(ctx, `UPDATE runtime_auth_override_guard SET id = id WHERE id = 1`)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("runtime authentication override guard missing")
	}
	return nil
}

func loadAuthOverrides(ctx context.Context, tx sqlx.ExtContext) (map[string]authOverride, error) {
	rows, err := tx.QueryxContext(ctx, tx.Rebind(`SELECT flags.key, flags.value, trusted.key IS NOT NULL
		FROM runtime_flag_overrides AS flags LEFT JOIN runtime_auth_override_provenance AS trusted
		ON trusted.key = flags.key AND trusted.value = flags.value AND trusted.updated_at = flags.updated_at
		WHERE flags.key IN (?, ?)`), keyAuth, keyMultiTenancy)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	overrides := make(map[string]authOverride, 2)
	for rows.Next() {
		var key string
		var value int
		var proven bool
		if err := rows.Scan(&key, &value, &proven); err != nil {
			return nil, err
		}
		overrides[key] = authOverride{value: value != 0, proven: proven}
	}
	return overrides, rows.Err()
}

func applyAuthOverride(ctx context.Context, tx *sqlx.Tx, change authOverrideChange) error {
	if change.value == nil {
		if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM runtime_flag_overrides WHERE key = ?`), change.key); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM runtime_auth_override_provenance WHERE key = ?`), change.key)
		return err
	}
	value := 0
	if *change.value {
		value = 1
	}
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO runtime_flag_overrides (key, value, created_at, updated_at)
		VALUES (?, ?, ?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`),
		change.key, value, now, now); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO runtime_auth_override_provenance (key, value, updated_at)
		VALUES (?, ?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`),
		change.key, value, now)
	return err
}
