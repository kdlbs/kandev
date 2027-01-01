package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/kandev/kandev/internal/steptelemetry"
	"time"

	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

// usageEventTransientBackoffs is AC-32's fixed exponential backoff between
// transient-error retry attempts: 50 ms then 100 ms, base 50 ms, factor 2, no
// jitter. A single serial writer (AC-34) has no fleet of peers to
// desynchronize from, so jitter would only add variance.
var usageEventTransientBackoffs = [2]time.Duration{50 * time.Millisecond, 100 * time.Millisecond}

// maxUsageEventTransientAttempts is AC-32's cap on transient-classified
// insert attempts (the whole AC-11 transaction, not the INSERT statement
// alone) before giving up.
const maxUsageEventTransientAttempts = 3

// CreateTaskUsageEvent inserts one task_usage_events row and atomically
// increments the owning session's task_sessions rollup columns in the same
// transaction (AC-11), classifying and reacting to insert failures per
// AC-32:
//
//   - a unique violation on usage_event_id is reported as
//     ErrDuplicateUsageEvent, with no retry and no rollup increment (AC-14,
//     AC-32) - this is the one insert failure that is an expected outcome,
//     not a fault;
//   - a foreign-key violation is retried exactly once with session_id
//     forced to "" (no rollup increment on that retry, since
//     IncrementTaskSessionUsageTx no-ops on an empty session id); a second
//     failure of any kind is returned as-is;
//   - a transient failure (serialization failure, deadlock, SQLITE_BUSY /
//     SQLITE_LOCKED) is retried in a fresh transaction, waiting per
//     usageEventTransientBackoffs between attempts, up to
//     maxUsageEventTransientAttempts total attempts;
//   - anything else is returned as-is, uncounted against either retry
//     budget.
//
// Before the first attempt, if event.SessionID is set, CreateTaskUsageEvent
// verifies the session actually belongs to event.TaskID (AC-33): a
// same-task session proceeds unchanged; a session belonging to a different
// task is recorded under event.TaskID with session_id cleared and no rollup
// increment - deliberately the same end state as the foreign-key retry
// above, so the two share one reaction even though only the FK case is a
// genuine driver-level retry. A session lookup that fails for any reason
// other than "no such session" is returned immediately, uncounted against
// either retry budget: it means the writer could not determine ownership at
// all, not that a mismatch was found.
func (r *Repository) CreateTaskUsageEvent(ctx context.Context, event *models.TaskUsageEvent) error {
	acceptance, err := r.AcceptTaskUsageEvent(ctx, event)
	if err != nil {
		return err
	}
	if acceptance != nil && acceptance.Status == models.UsageAcceptanceDuplicate {
		return ErrDuplicateUsageEvent
	}
	return nil
}

// clearMismatchedUsageEventSession implements AC-33's pre-insert ownership
// check. Legacy events keep the historical clear-and-record behavior; scoped
// events report the mismatch so the acceptance boundary records a gap receipt
// instead of detaching provider work into task-only spend.
func (r *Repository) clearMismatchedUsageEventSession(ctx context.Context, event *models.TaskUsageEvent, scoped bool) (bool, error) {
	if event.SessionID == "" {
		return false, nil
	}
	ownerTaskID, err := r.taskIDForSession(ctx, event.SessionID)
	switch {
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return false, fmt.Errorf("verify usage event session ownership: %w", err)
	case err == nil && ownerTaskID != event.TaskID:
		if scoped {
			return true, nil
		}
		if r.log != nil {
			r.log.Warn("usage event session does not belong to its task; recording without session attribution",
				zap.String("usage_event_id", event.UsageEventID),
				zap.String("task_id", event.TaskID),
				zap.String("session_id", event.SessionID),
				zap.String("session_owner_task_id", ownerTaskID))
		}
		event.SessionID = ""
		return true, nil
	}
	return false, nil
}

// sleepOrDone waits d, returning ctx.Err() early if ctx is cancelled first.
func sleepOrDone(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// taskIDForSession returns the task_id owning sessionID, or sql.ErrNoRows if
// no such session exists.
func (r *Repository) taskIDForSession(ctx context.Context, sessionID string) (string, error) {
	var taskID string
	err := r.db.QueryRowxContext(ctx, r.db.Rebind(
		`SELECT task_id FROM task_sessions WHERE id = ?`), sessionID).Scan(&taskID)
	return taskID, err
}

// insertUsageEventAndRollup preserves the legacy internal helper for package
// tests; the production acceptance boundary calls insertUsageEventAndRollupResult
// directly.
func (r *Repository) insertUsageEventAndRollup(ctx context.Context, event *models.TaskUsageEvent) error {
	result, err := r.insertUsageEventAndRollupResult(ctx, event, false)
	if err != nil {
		return err
	}
	if result != nil && result.Status == models.UsageAcceptanceDuplicate {
		return ErrDuplicateUsageEvent
	}
	return nil
}

// coalesceInt64 treats a nil *int64 as zero (AC-12): a not-recorded token
// count contributes zero to the rollup rather than nulling out the whole
// sum.
func coalesceInt64(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

func (r *Repository) insertUsageEventRowTx(ctx context.Context, tx *sqlx.Tx, event *models.TaskUsageEvent) error {
	stamp := r.usageStepStampTx(ctx, tx, event)
	if !stamp.stepID.Valid {
		steptelemetry.RecordUsageWithoutStepStamp(r.log, event.TurnID != "")
	}
	_, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_usage_events (
			usage_event_id, task_id, session_id, turn_id, usage_binding_id,
			agent_profile_id, agent_type, model, provider,
			provider_account_id, provider_epoch,
			provider_thread_id, provider_turn_id, provider_response_id,
			native_scope, measurement_source, usage_completeness, usage_schema_version,
			tokens_in, tokens_cached_read, tokens_cached_write, tokens_out, tokens_thought,
			reasoning_output_tokens, reported_cache_write_tokens, reported_total_tokens,
			tokens_total, cost_subcents, cost_source, estimated,
			rate_input_per_million, rate_cached_read_per_million,
			rate_cached_write_per_million, rate_output_per_million,
			pricing_catalog_version, contract_version, occurred_at, created_at,
			workflow_step_id, workflow_transition_id
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), event.UsageEventID, event.TaskID, nullableString(event.SessionID), nullableString(event.TurnID),
		event.UsageBindingID,
		event.AgentProfileID, event.AgentType, event.Model, event.Provider,
		event.ProviderAccountID, event.ProviderEpoch,
		event.ProviderThreadID, event.ProviderTurnID, event.ProviderResponseID,
		event.NativeScope, event.MeasurementSource, event.UsageCompleteness, event.UsageSchemaVersion,
		event.TokensIn, event.TokensCachedRead, event.TokensCachedWrite, event.TokensOut, event.TokensThought,
		event.ReasoningOutputTokens, event.ReportedCacheWriteTokens, event.ReportedTotalTokens,
		event.TokensTotal, event.CostSubcents, event.CostSource, dialect.BoolToInt(event.Estimated),
		event.RateInputPerMillion, event.RateCachedReadPerMillion,
		event.RateCachedWritePerMillion, event.RateOutputPerMillion,
		nullableString(event.PricingCatalogVersion), event.ContractVersion, event.OccurredAt, event.CreatedAt,
		stamp.stepID, stamp.transitionID)
	return err
}

// usageStepStampTx reads the owning turn's step stamp by primary key. A
// missing turn or stamp, or a failed read, leaves the event unattributed and
// never rejects the usage.
func (r *Repository) usageStepStampTx(ctx context.Context, tx *sqlx.Tx, event *models.TaskUsageEvent) turnStepStamp {
	if event.TurnID == "" {
		return turnStepStamp{}
	}
	var metadata sql.NullString
	err := tx.QueryRowxContext(ctx, r.db.Rebind(
		`SELECT metadata FROM task_session_turns WHERE id = ? AND task_id = ?`,
	), event.TurnID, event.TaskID).Scan(&metadata)
	if err != nil {
		return turnStepStamp{}
	}
	return decodeTurnStepStamp(metadata.String)
}

const listTaskUsageEventsQuery = `
		SELECT id, usage_event_id, task_id, session_id, turn_id, usage_binding_id,
		       agent_profile_id, agent_type, model, provider,
		       provider_account_id, provider_epoch,
		       provider_thread_id, provider_turn_id, provider_response_id,
		       native_scope, measurement_source, usage_completeness, usage_schema_version,
		       tokens_in, tokens_cached_read, tokens_cached_write, tokens_out, tokens_thought,
		       reasoning_output_tokens, reported_cache_write_tokens, reported_total_tokens,
		       tokens_total, cost_subcents, cost_source, estimated,
		       rate_input_per_million, rate_cached_read_per_million,
		       rate_cached_write_per_million, rate_output_per_million,
		       pricing_catalog_version, contract_version, occurred_at, created_at
		  FROM task_usage_events
		 WHERE task_id = ?
		 ORDER BY occurred_at ASC, id ASC
	`

// ListTaskUsageEvents returns taskID's ledger rows ordered by
// (occurred_at, id) ascending (AC-16), which is a total order over the
// table: no two rows compare equal, so repeated reads return an identical
// sequence. limit <= 0 means no limit. An unknown task and a task with no
// rows both return an empty, non-nil slice and a nil error.
func (r *Repository) ListTaskUsageEvents(ctx context.Context, taskID string, limit int) ([]*models.TaskUsageEvent, error) {
	query := listTaskUsageEventsQuery
	args := []interface{}{taskID}
	if limit > 0 {
		query += ` LIMIT ?`
		args = append(args, limit)
	}

	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	events := make([]*models.TaskUsageEvent, 0)
	for rows.Next() {
		event, err := scanTaskUsageEventRow(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	entries, err := r.activeCorrectionEntriesForTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	effective := applyUsageCorrectionOverlay(events, entries, taskID, "")
	sortOverlayUsageEvents(effective)
	return effective, nil
}

func (r *Repository) ListSessionUsageTurnCursors(ctx context.Context, sessionID string, afterID int64, limit int) ([]models.TaskUsageTurnCursor, error) {
	if limit <= 0 {
		limit = 50
	}
	var turns []models.TaskUsageTurnCursor
	if afterID >= 0 {
		var err error
		turns, err = r.listRawSessionUsageTurnCursors(ctx, sessionID, afterID, limit)
		if err != nil || len(turns) == limit {
			return turns, err
		}
	}
	repaired, err := r.listRepairedUsageTurnCursors(ctx, sessionID, afterID, limit-len(turns))
	return append(turns, repaired...), err
}

func (r *Repository) listRawSessionUsageTurnCursors(ctx context.Context, sessionID string, afterID int64, limit int) ([]models.TaskUsageTurnCursor, error) {
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(`
		SELECT turn_id, MIN(id) AS cursor_id
		  FROM task_usage_events
		 WHERE session_id = ? AND turn_id IS NOT NULL AND turn_id <> ''
	 GROUP BY turn_id
		HAVING (? = 0 OR MIN(id) < ?)
	 ORDER BY MIN(id) DESC
	 LIMIT ?
	`), sessionID, afterID, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	turns := make([]models.TaskUsageTurnCursor, 0, limit)
	for rows.Next() {
		var turn models.TaskUsageTurnCursor
		if err := rows.Scan(&turn.TurnID, &turn.Cursor); err != nil {
			return nil, err
		}
		turns = append(turns, turn)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return turns, nil
}

func (r *Repository) ListSessionUsageEventsByTurn(ctx context.Context, sessionID, turnID string) ([]*models.TaskUsageEvent, error) {
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(`
		SELECT id, usage_event_id, task_id, session_id, turn_id, usage_binding_id,
		       agent_profile_id, agent_type, model, provider,
		       provider_account_id, provider_epoch,
		       provider_thread_id, provider_turn_id, provider_response_id,
		       native_scope, measurement_source, usage_completeness, usage_schema_version,
		       tokens_in, tokens_cached_read, tokens_cached_write, tokens_out, tokens_thought,
		       reasoning_output_tokens, reported_cache_write_tokens, reported_total_tokens,
		       tokens_total, cost_subcents, cost_source, estimated,
		       rate_input_per_million, rate_cached_read_per_million,
		       rate_cached_write_per_million, rate_output_per_million,
		       pricing_catalog_version, contract_version, occurred_at, created_at
		  FROM task_usage_events
		 WHERE session_id = ? AND turn_id = ?
		 ORDER BY id ASC
	`), sessionID, turnID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	events := make([]*models.TaskUsageEvent, 0)
	for rows.Next() {
		event, err := scanTaskUsageEventRow(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	entries, err := r.activeCorrectionEntriesForSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	events = applyUsageCorrectionOverlay(events, entries, "", sessionID)
	filtered := events[:0]
	for _, event := range events {
		if event.SessionID == sessionID && event.TurnID == turnID {
			filtered = append(filtered, event)
		}
	}
	return filtered, nil
}

func scanTaskUsageEventRow(row *sqlx.Rows) (*models.TaskUsageEvent, error) {
	var (
		event                                                                models.TaskUsageEvent
		sessionID, turnID, usageBindingID, pricingCatalogVersion             sql.NullString
		tokensCachedRead, tokensCachedWrite, tokensOut, tokensThought        sql.NullInt64
		reasoningOutputTokens, reportedCacheWriteTokens, reportedTotalTokens sql.NullInt64
		rateInput, rateCachedRead, rateCachedWrite, rateOutput               sql.NullInt64
	)
	if err := row.Scan(
		&event.ID, &event.UsageEventID, &event.TaskID, &sessionID, &turnID, &usageBindingID,
		&event.AgentProfileID, &event.AgentType, &event.Model, &event.Provider,
		&event.ProviderAccountID, &event.ProviderEpoch,
		&event.ProviderThreadID, &event.ProviderTurnID, &event.ProviderResponseID,
		&event.NativeScope, &event.MeasurementSource, &event.UsageCompleteness, &event.UsageSchemaVersion,
		&event.TokensIn, &tokensCachedRead, &tokensCachedWrite, &tokensOut, &tokensThought,
		&reasoningOutputTokens, &reportedCacheWriteTokens, &reportedTotalTokens,
		&event.TokensTotal, &event.CostSubcents, &event.CostSource, &event.Estimated,
		&rateInput, &rateCachedRead, &rateCachedWrite, &rateOutput,
		&pricingCatalogVersion, &event.ContractVersion, &event.OccurredAt, &event.CreatedAt,
	); err != nil {
		return nil, err
	}

	event.SessionID = sessionID.String
	event.TurnID = turnID.String
	event.UsageBindingID = usageBindingID.String
	event.PricingCatalogVersion = pricingCatalogVersion.String
	event.TokensCachedRead = nullInt64ToPtr(tokensCachedRead)
	event.TokensCachedWrite = nullInt64ToPtr(tokensCachedWrite)
	event.TokensOut = nullInt64ToPtr(tokensOut)
	event.TokensThought = nullInt64ToPtr(tokensThought)
	event.ReasoningOutputTokens = nullInt64ToPtr(reasoningOutputTokens)
	event.ReportedCacheWriteTokens = nullInt64ToPtr(reportedCacheWriteTokens)
	event.ReportedTotalTokens = nullInt64ToPtr(reportedTotalTokens)
	event.RateInputPerMillion = nullInt64ToPtr(rateInput)
	event.RateCachedReadPerMillion = nullInt64ToPtr(rateCachedRead)
	event.RateCachedWritePerMillion = nullInt64ToPtr(rateCachedWrite)
	event.RateOutputPerMillion = nullInt64ToPtr(rateOutput)

	return &event, nil
}

func nullInt64ToPtr(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	value := v.Int64
	return &value
}
