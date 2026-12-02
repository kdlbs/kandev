package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
)

// UsageLimitObservation is the recorded usage of a provider account at the
// moment one of its candidates hit a usage or rate limit. Kandev keeps it so
// the point where an undisclosed limit bites can be learned from its own
// ledger. Values are recorded-only lower bounds over trailing windows ending
// at the hit.
type UsageLimitObservation struct {
	WindowUsageJSON    string    `db:"window_usage_json"`
	Tier               string    `db:"tier"`
	Dimension          string    `db:"dimension"`
	RequestsMinute     float64   `db:"requests_minute"`
	RequestsDay        float64   `db:"requests_day"`
	ActiveTurns        int64     `db:"active_turns"`
	ID                 string    `db:"id"`
	ExecutionProfileID string    `db:"execution_profile_id"`
	ModelID            string    `db:"model_id"`
	AccountKey         string    `db:"account_key"`
	Code               string    `db:"code"`
	ObservedAt         time.Time `db:"observed_at"`
	Turns5h            int64     `db:"turns_5h"`
	Tokens5h           int64     `db:"tokens_5h"`
	TurnsDay           int64     `db:"turns_day"`
	TokensDay          int64     `db:"tokens_day"`
	CostSubcentsDay    int64     `db:"cost_subcents_day"`
	TurnsWeek          int64     `db:"turns_week"`
	TokensWeek         int64     `db:"tokens_week"`
}

// initUsageLimitObservationsSchema creates the limit observation log. The table
// is new, so CREATE ... IF NOT EXISTS is complete.
func (r *Repository) initUsageLimitObservationsSchema() error {
	_, err := r.db.ExecContext(r.migrationContext(), `
		CREATE TABLE IF NOT EXISTS usage_limit_observations (
			id TEXT PRIMARY KEY,
			execution_profile_id TEXT NOT NULL,
			account_key TEXT NOT NULL DEFAULT '',
			code TEXT NOT NULL DEFAULT '',
			observed_at TIMESTAMP NOT NULL,
			tier TEXT NOT NULL DEFAULT '',
			dimension TEXT NOT NULL DEFAULT '',
			model_id TEXT NOT NULL DEFAULT '',
			requests_minute REAL NOT NULL DEFAULT 0,
			requests_day REAL NOT NULL DEFAULT 0,
			active_turns BIGINT NOT NULL DEFAULT 0,
			window_usage_json TEXT NOT NULL DEFAULT '{}',
			turns_5h BIGINT NOT NULL DEFAULT 0,
			tokens_5h BIGINT NOT NULL DEFAULT 0,
			turns_day BIGINT NOT NULL DEFAULT 0,
			tokens_day BIGINT NOT NULL DEFAULT 0,
			cost_subcents_day BIGINT NOT NULL DEFAULT 0,
			turns_week BIGINT NOT NULL DEFAULT 0,
			tokens_week BIGINT NOT NULL DEFAULT 0
		);

		CREATE INDEX IF NOT EXISTS idx_usage_limit_observations_account
			ON usage_limit_observations(account_key, observed_at);
	`)
	if err != nil {
		return fmt.Errorf("create usage limit observations: %w", err)
	}
	return nil
}

// InsertUsageLimitObservation appends one observation.
func (r *Repository) InsertUsageLimitObservation(ctx context.Context, observation UsageLimitObservation) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO usage_limit_observations (
			id, execution_profile_id, account_key, code, observed_at,
			turns_5h, tokens_5h, turns_day, tokens_day, cost_subcents_day, turns_week, tokens_week,
			tier, dimension, model_id, requests_minute, requests_day, active_turns, window_usage_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`),
		observation.ID, observation.ExecutionProfileID, observation.AccountKey, observation.Code,
		observation.ObservedAt.UTC(),
		observation.Turns5h, observation.Tokens5h, observation.TurnsDay, observation.TokensDay,
		observation.CostSubcentsDay, observation.TurnsWeek, observation.TokensWeek,
		observation.Tier, observation.Dimension, observation.ModelID, observation.RequestsMinute,
		observation.RequestsDay, observation.ActiveTurns, observation.WindowUsageJSON,
	)
	return err
}

// ListUsageLimitObservationsSince returns observations at or after since,
// newest first.
func (r *Repository) ListUsageLimitObservationsSince(ctx context.Context, since time.Time) ([]UsageLimitObservation, error) {
	var observations []UsageLimitObservation
	err := r.ro.SelectContext(ctx, &observations, r.ro.Rebind(`
		SELECT id, execution_profile_id, account_key, code, observed_at,
		       turns_5h, tokens_5h, turns_day, tokens_day, cost_subcents_day, turns_week, tokens_week,
		       tier, dimension, model_id, requests_minute, requests_day, active_turns, window_usage_json
		  FROM usage_limit_observations
		 WHERE observed_at >= ?
		 ORDER BY observed_at DESC
	`), since.UTC())
	return observations, err
}

// CountLimitActiveTurns counts claimed starts and executing sessions of the
// given profiles once each. A retained idle session does not hold a turn slot.
// The excluded session is the one starting its next turn or changing its
// candidate.
func (r *Repository) CountLimitActiveTurns(ctx context.Context, ids []string, exclude string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	query, args, err := sqlx.In(`SELECT COUNT(DISTINCT s.id) FROM task_sessions s LEFT JOIN dynamic_route_states d ON d.session_id = s.id
		WHERE s.id <> ? AND ((s.state IN ('STARTING', 'RUNNING') AND COALESCE(NULLIF(s.execution_profile_id, ''), s.agent_profile_id) IN (?))
		OR (d.state = 'starting' AND d.execution_profile_id IN (?)))`, exclude, ids, ids)
	if err != nil {
		return 0, err
	}
	var count int64
	err = r.ro.QueryRowContext(ctx, r.ro.Rebind(query), args...).Scan(&count)
	return count, err
}
