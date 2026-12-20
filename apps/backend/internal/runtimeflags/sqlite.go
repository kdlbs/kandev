package runtimeflags

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db/dialect"
)

// runtimeFlagWriteLockID is the Postgres advisory-lock key that serializes
// override transactions across processes. SQLite's writer connection already
// serializes transactions (txlock=immediate).
const runtimeFlagWriteLockID int64 = 0x5254464C4147

type SQLiteStore struct {
	writer *sqlx.DB
	reader *sqlx.DB
}

// Override is one persisted runtime flag override, including its database
// timestamps. It is useful to callers that need to distinguish an upserted
// row from a value reconstructed from the effective flag registry.
type Override struct {
	Key       string
	Value     bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

func NewSQLiteStore(writer, reader *sqlx.DB) (*SQLiteStore, error) {
	store := &SQLiteStore{writer: writer, reader: reader}
	if err := store.initSchema(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *SQLiteStore) initSchema() error {
	timestampType := "DATETIME"
	if dialect.IsPostgres(s.writer.DriverName()) {
		timestampType = "TIMESTAMPTZ"
	}
	_, err := s.writer.Exec(fmt.Sprintf(`CREATE TABLE IF NOT EXISTS runtime_flag_overrides (
		key TEXT PRIMARY KEY,
		value INTEGER NOT NULL CHECK (value IN (0, 1)),
		created_at %s NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at %s NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`, timestampType, timestampType))
	if err != nil {
		return fmt.Errorf("create runtime_flag_overrides: %w", err)
	}
	return nil
}

func (s *SQLiteStore) ListOverrides(ctx context.Context) (map[string]bool, error) {
	rows, err := s.reader.QueryxContext(ctx, `SELECT key, value FROM runtime_flag_overrides`)
	if err != nil {
		return nil, fmt.Errorf("list runtime flag overrides: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := map[string]bool{}
	for rows.Next() {
		var key string
		var value int
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("scan runtime flag override: %w", err)
		}
		out[key] = value != 0
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate runtime flag overrides: %w", err)
	}
	return out, nil
}

// GetOverride reads one override and its persisted timestamps.
func (s *SQLiteStore) GetOverride(ctx context.Context, key string) (Override, error) {
	var row struct {
		Key       string    `db:"key"`
		Value     int       `db:"value"`
		CreatedAt time.Time `db:"created_at"`
		UpdatedAt time.Time `db:"updated_at"`
	}
	if err := s.reader.GetContext(ctx, &row, s.reader.Rebind(`
		SELECT key, value, created_at, updated_at FROM runtime_flag_overrides WHERE key = ?
	`), key); err != nil {
		return Override{}, err
	}
	return Override{Key: row.Key, Value: row.Value != 0, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}, nil
}

func (s *SQLiteStore) SetOverride(ctx context.Context, key string, value bool) error {
	now := time.Now().UTC()
	intValue := 0
	if value {
		intValue = 1
	}
	_, err := s.writer.ExecContext(ctx, s.writer.Rebind(`INSERT INTO runtime_flag_overrides (key, value, created_at, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`),
		key, intValue, now, now)
	if err != nil {
		return fmt.Errorf("set runtime flag override %q: %w", key, err)
	}
	return nil
}

func (s *SQLiteStore) DeleteOverride(ctx context.Context, key string) error {
	if _, err := s.writer.ExecContext(ctx, s.writer.Rebind(`DELETE FROM runtime_flag_overrides WHERE key = ?`), key); err != nil {
		return fmt.Errorf("delete runtime flag override %q: %w", key, err)
	}
	return nil
}

// SetOverrideValidated validates the complete override set and writes the
// proposed change in one transaction. Postgres takes an advisory lock so two
// concurrent writers cannot each observe the old set and commit an invalid
// pair; SQLite's writer connection already serializes transactions.
func (s *SQLiteStore) SetOverrideValidated(
	ctx context.Context, key string, value *bool, validate func(map[string]bool) error,
) error {
	return s.SetOverrideValidatedTx(ctx, key, value, func(_ *sqlx.Tx, overrides map[string]bool) error {
		if validate == nil {
			return nil
		}
		return validate(overrides)
	})
}

// SetOverrideValidatedTx runs validate with the active writer transaction
// before committing the proposed runtime flag change.
func (s *SQLiteStore) SetOverrideValidatedTx(
	ctx context.Context, key string, value *bool, validate func(*sqlx.Tx, map[string]bool) error,
) error {
	tx, err := s.writer.BeginTxx(ctx, runtimeFlagTxOptions(s.writer.DriverName()))
	if err != nil {
		return fmt.Errorf("begin runtime flag override transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := lockRuntimeFlagOverrides(ctx, tx, s.writer.DriverName()); err != nil {
		return err
	}

	overrides, err := listOverridesTx(ctx, tx)
	if err != nil {
		return err
	}
	if value == nil {
		delete(overrides, key)
	} else {
		overrides[key] = *value
	}
	if validate != nil {
		if err := validate(tx, overrides); err != nil {
			return err
		}
	}
	if value == nil {
		if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM runtime_flag_overrides WHERE key = ?`), key); err != nil {
			return fmt.Errorf("delete runtime flag override %q: %w", key, err)
		}
	} else {
		now := time.Now().UTC()
		intValue := 0
		if *value {
			intValue = 1
		}
		if _, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO runtime_flag_overrides (key, value, created_at, updated_at)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`),
			key, intValue, now, now); err != nil {
			return fmt.Errorf("set runtime flag override %q: %w", key, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit runtime flag override: %w", err)
	}
	return nil
}

// ApplyOverrides applies several override writes in one transaction, so a
// coordinator-level update never leaves a partial compatibility encoding.
func (s *SQLiteStore) ApplyOverrides(ctx context.Context, set map[string]bool, remove []string) error {
	tx, err := s.writer.BeginTxx(ctx, runtimeFlagTxOptions(s.writer.DriverName()))
	if err != nil {
		return fmt.Errorf("begin runtime flag override transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockRuntimeFlagOverrides(ctx, tx, s.writer.DriverName()); err != nil {
		return err
	}
	now := time.Now().UTC()
	for key, value := range set {
		intValue := 0
		if value {
			intValue = 1
		}
		if _, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO runtime_flag_overrides (key, value, created_at, updated_at)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`),
			key, intValue, now, now); err != nil {
			return fmt.Errorf("set runtime flag override %q: %w", key, err)
		}
	}
	for _, key := range remove {
		if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM runtime_flag_overrides WHERE key = ?`), key); err != nil {
			return fmt.Errorf("delete runtime flag override %q: %w", key, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit runtime flag override transaction: %w", err)
	}
	return nil
}

func lockRuntimeFlagOverrides(ctx context.Context, tx *sqlx.Tx, driverName string) error {
	if !dialect.IsPostgres(driverName) {
		return nil
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`SELECT pg_advisory_xact_lock(?)`), runtimeFlagWriteLockID); err != nil {
		return fmt.Errorf("lock runtime flag overrides: %w", err)
	}
	return nil
}

func runtimeFlagTxOptions(driverName string) *sql.TxOptions {
	if dialect.IsPostgres(driverName) {
		// Advisory-lock waits do not refresh a REPEATABLE READ snapshot; read
		// committed re-evaluates after the lock so the validator sees the
		// winner's committed overrides.
		return &sql.TxOptions{Isolation: sql.LevelReadCommitted}
	}
	return nil
}

func listOverridesTx(ctx context.Context, tx *sqlx.Tx) (map[string]bool, error) {
	rows, err := tx.QueryxContext(ctx, `SELECT key, value FROM runtime_flag_overrides`)
	if err != nil {
		return nil, fmt.Errorf("list runtime flag overrides: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := map[string]bool{}
	for rows.Next() {
		var key string
		var value int
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("scan runtime flag override: %w", err)
		}
		out[key] = value != 0
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate runtime flag overrides: %w", err)
	}
	return out, nil
}
