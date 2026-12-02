package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	agentusage "github.com/kandev/kandev/internal/agent/usage"
)

// initProviderLimitsSchema creates the provider limit settings. Both tables
// are new, so CREATE ... IF NOT EXISTS is complete.
func (r *Repository) initProviderLimitsSchema() error {
	_, err := r.db.ExecContext(r.migrationContext(), `
		CREATE TABLE IF NOT EXISTS dynamic_provider_limits (
			provider TEXT PRIMARY KEY,
			monthly_reset_at TIMESTAMP,
			monthly_reset_timezone TEXT NOT NULL DEFAULT '',
			block_until TIMESTAMP,
			updated_at TIMESTAMP NOT NULL
		);

		CREATE TABLE IF NOT EXISTS provider_account_limits (
			account_key TEXT PRIMARY KEY,
			config_json TEXT NOT NULL DEFAULT '{}',
			learned_json TEXT NOT NULL DEFAULT '{}',
			updated_at TIMESTAMP NOT NULL
		);
	`)
	if err != nil {
		return fmt.Errorf("create provider limits: %w", err)
	}
	return nil
}

// ListProviderLimits returns every operator-entered provider limit setting.
func (r *Repository) ListProviderLimits(ctx context.Context) ([]dynamicruntime.ProviderLimit, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT provider, monthly_reset_at, monthly_reset_timezone, block_until, updated_at
		FROM dynamic_provider_limits ORDER BY provider
	`))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	limits := make([]dynamicruntime.ProviderLimit, 0)
	for rows.Next() {
		var limit dynamicruntime.ProviderLimit
		var monthly, block sql.NullTime
		if err := rows.Scan(&limit.Provider, &monthly, &limit.MonthlyResetTimezone, &block, &limit.UpdatedAt); err != nil {
			return nil, err
		}
		if monthly.Valid {
			value := monthly.Time
			limit.MonthlyResetAt = &value
		}
		if block.Valid {
			value := block.Time
			limit.BlockUntil = &value
		}
		limits = append(limits, limit)
	}
	return limits, rows.Err()
}

// SaveProviderLimit stores one provider's limit setting, replacing the
// previous value.
func (r *Repository) SaveProviderLimit(ctx context.Context, limit dynamicruntime.ProviderLimit) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO dynamic_provider_limits
			(provider, monthly_reset_at, monthly_reset_timezone, block_until, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(provider) DO UPDATE SET
			monthly_reset_at = excluded.monthly_reset_at,
			monthly_reset_timezone = excluded.monthly_reset_timezone,
			block_until = excluded.block_until,
			updated_at = excluded.updated_at
	`), limit.Provider, optionalProviderLimitTime(limit.MonthlyResetAt), limit.MonthlyResetTimezone,
		optionalProviderLimitTime(limit.BlockUntil), time.Now().UTC())
	return err
}

func optionalProviderLimitTime(value *time.Time) interface{} {
	if value == nil || value.IsZero() {
		return nil
	}
	return value.UTC()
}

// LoadAccountTierConfig returns the owner and learned limits of one provider
// account. A missing row is an empty configuration.
func (r *Repository) LoadAccountTierConfig(ctx context.Context, key string) (agentusage.AccountTierConfig, agentusage.AccountTierConfig, error) {
	var owner, learned agentusage.AccountTierConfig
	var rawOwner, rawLearned string
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`SELECT config_json, learned_json FROM provider_account_limits WHERE account_key = ?`), key).Scan(&rawOwner, &rawLearned)
	if errors.Is(err, sql.ErrNoRows) {
		return owner, learned, nil
	}
	if err != nil {
		return owner, learned, err
	}
	if err = json.Unmarshal([]byte(rawOwner), &owner); err != nil {
		return owner, learned, err
	}
	err = json.Unmarshal([]byte(rawLearned), &learned)
	return owner, learned, err
}

// SaveAccountTierOverrides replaces the owner limits and keeps learned values.
func (r *Repository) SaveAccountTierOverrides(ctx context.Context, key string, config agentusage.AccountTierConfig) error {
	encoded, err := json.Marshal(config)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO provider_account_limits (account_key, config_json, learned_json, updated_at)
		VALUES (?, ?, '{}', ?)
		ON CONFLICT(account_key) DO UPDATE SET config_json = excluded.config_json, updated_at = excluded.updated_at
	`), key, string(encoded), time.Now().UTC())
	return err
}

// SaveAccountTierLearned replaces the learned limits and keeps owner values.
func (r *Repository) SaveAccountTierLearned(ctx context.Context, key string, config agentusage.AccountTierConfig) error {
	encoded, err := json.Marshal(config)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO provider_account_limits (account_key, config_json, learned_json, updated_at)
		VALUES (?, '{}', ?, ?)
		ON CONFLICT(account_key) DO UPDATE SET learned_json = excluded.learned_json, updated_at = excluded.updated_at
	`), key, string(encoded), time.Now().UTC())
	return err
}
