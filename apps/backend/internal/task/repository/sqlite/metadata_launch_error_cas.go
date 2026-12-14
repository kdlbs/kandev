package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type metadataCASMode uint8

const (
	metadataCASExpected metadataCASMode = iota
	metadataCASDifferent
)

const (
	postgresMetadataObject = "CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END"
	sqliteMetadataObject   = "CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END"
)

// SetSessionMetadataKeyIfStamp replaces one session metadata value only when
// the current value still has expectedStamp. The row lock and write share one
// transaction, so a recovery request cannot replace a newer error.
func (r *Repository) SetSessionMetadataKeyIfStamp(
	ctx context.Context,
	sessionID, key, expectedStamp string,
	value interface{},
) (bool, error) {
	stored, _, err := r.setMetadataKeyIfStamp(ctx, "task_sessions", "agent session", sessionID, key, expectedStamp, value, metadataCASExpected)
	return stored, err
}

// SetTaskMetadataKeyIfStamp replaces one task metadata value only when the
// current value still has expectedStamp.
func (r *Repository) SetTaskMetadataKeyIfStamp(
	ctx context.Context,
	taskID, key, expectedStamp string,
	value interface{},
) (bool, error) {
	stored, _, err := r.setMetadataKeyIfStamp(ctx, "tasks", "task", taskID, key, expectedStamp, value, metadataCASExpected)
	return stored, err
}

// SetTaskMetadataKeyIfDifferentStamp stores a task metadata value unless the
// current value already has newStamp. It is the atomic idempotency operation
// for repeated PR launch-gate callbacks.
func (r *Repository) SetTaskMetadataKeyIfDifferentStamp(
	ctx context.Context,
	taskID, key, newStamp string,
	value interface{},
) (stored bool, noOp bool, err error) {
	return r.setMetadataKeyIfStamp(ctx, "tasks", "task", taskID, key, newStamp, value, metadataCASDifferent)
}

// RecordSessionRecoveryResolution atomically appends one bounded, exact-stamp
// successful recovery record while serializing metadata updates for the row.
func (r *Repository) RecordSessionRecoveryResolution(
	ctx context.Context,
	sessionID string,
	resolution models.SessionRecoveryResolution,
) (bool, error) {
	items := models.NormalizeSessionRecoveryResolutions([]models.SessionRecoveryResolution{resolution})
	if len(items) != 1 {
		return false, nil
	}
	resolution = items[0]
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	raw, err := r.lockSessionRecoveryResolutionMetadata(ctx, tx, sessionID)
	if err != nil {
		return false, err
	}
	var metadata map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &metadata); err != nil {
		return false, fmt.Errorf("failed to parse session metadata: %w", err)
	}
	var existing []models.SessionRecoveryResolution
	if encoded := metadata[models.SessionMetaKeyRecoveryResolutions]; len(encoded) > 0 {
		if err := json.Unmarshal(encoded, &existing); err != nil {
			existing = nil
		}
	}
	for _, item := range models.NormalizeSessionRecoveryResolutions(existing) {
		if item.ErrorStamp == resolution.ErrorStamp {
			if err := tx.Commit(); err != nil {
				return false, err
			}
			return true, nil
		}
	}
	merged := models.NormalizeSessionRecoveryResolutions(append(existing, resolution))
	payload, err := json.Marshal(merged)
	if err != nil {
		return false, fmt.Errorf("failed to serialize recovery resolutions: %w", err)
	}
	result, err := tx.ExecContext(
		ctx,
		r.db.Rebind(metadataKeyUpdateQuery("task_sessions", r.db.DriverName())),
		metadataKeyUpdateArgs(
			r.db.DriverName(),
			models.SessionMetaKeyRecoveryResolutions,
			string(payload),
			r.nowUTC(),
			sessionID,
		)...,
	)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if rows == 0 {
		return false, fmt.Errorf("agent session not found: %s", sessionID)
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (r *Repository) lockSessionRecoveryResolutionMetadata(ctx context.Context, tx *sqlx.Tx, sessionID string) (string, error) {
	if dialect.IsPostgres(r.db.DriverName()) {
		lockKey := "session-recovery-resolution:" + sessionID
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, lockKey); err != nil {
			return "", fmt.Errorf("lock session recovery resolution: %w", err)
		}
	}
	return r.lockMetadataRow(ctx, tx, "task_sessions", "agent session", sessionID)
}

func (r *Repository) setMetadataKeyIfStamp(
	ctx context.Context,
	table, entityName, entityID, key, expectedStamp string,
	value interface{},
	mode metadataCASMode,
) (bool, bool, error) {
	if strings.TrimSpace(expectedStamp) == "" {
		return false, false, nil
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return false, false, fmt.Errorf("failed to serialize metadata value: %w", err)
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, false, err
	}
	defer func() { _ = tx.Rollback() }()

	metadata, err := r.lockMetadataRow(ctx, tx, table, entityName, entityID)
	if err != nil {
		return false, false, err
	}
	currentStamp, err := metadataRecordStamp(metadata, key)
	if err != nil {
		return false, false, err
	}
	shouldWrite := currentStamp == expectedStamp
	if mode == metadataCASDifferent {
		shouldWrite = currentStamp != expectedStamp
	}
	if !shouldWrite {
		if err := tx.Commit(); err != nil {
			return false, false, err
		}
		return false, true, nil
	}

	result, err := tx.ExecContext(ctx, r.db.Rebind(metadataKeyUpdateQuery(table, r.db.DriverName())), metadataKeyUpdateArgs(r.db.DriverName(), key, string(payload), r.nowUTC(), entityID)...)
	if err != nil {
		return false, false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, false, err
	}
	if rows == 0 {
		return false, false, fmt.Errorf("%s not found: %s", entityName, entityID)
	}
	if err := tx.Commit(); err != nil {
		return false, false, err
	}
	return true, false, nil
}

func (r *Repository) lockMetadataRow(
	ctx context.Context,
	tx *sqlx.Tx,
	table, entityName, entityID string,
) (string, error) {
	query := "SELECT metadata FROM " + table + " WHERE id = ?"
	if dialect.IsPostgres(r.db.DriverName()) {
		query += " FOR UPDATE"
	}
	var raw sql.NullString
	if err := tx.QueryRowxContext(ctx, r.db.Rebind(query), entityID).Scan(&raw); err != nil {
		if err == sql.ErrNoRows {
			return "", fmt.Errorf("%s not found: %s", entityName, entityID)
		}
		return "", err
	}
	if !raw.Valid {
		return "{}", nil
	}
	return raw.String, nil
}

func metadataRecordStamp(metadataJSON, key string) (string, error) {
	if strings.TrimSpace(metadataJSON) == "" || strings.TrimSpace(metadataJSON) == jsonNull {
		return "", nil
	}
	var metadata map[string]json.RawMessage
	if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
		return "", fmt.Errorf("failed to parse metadata: %w", err)
	}
	raw, ok := metadata[key]
	if !ok || string(raw) == "null" {
		return "", nil
	}
	var value struct {
		Message    string    `json:"message"`
		OccurredAt time.Time `json:"occurred_at"`
		StampValue string    `json:"stamp"`
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", fmt.Errorf("failed to parse metadata key %q: %w", key, err)
	}
	if stamp := strings.TrimSpace(value.StampValue); stamp != "" {
		return stamp, nil
	}
	if value.Message == "" {
		return "", nil
	}
	return value.OccurredAt.UTC().Format(time.RFC3339Nano) + ":" + value.Message, nil
}

func metadataKeyUpdateQuery(table, driver string) string {
	if dialect.IsPostgres(driver) {
		return "UPDATE " + table + " SET metadata = jsonb_set(" + postgresMetadataObject + ", ARRAY[?]::text[], ?::jsonb, true)::text, updated_at = ? WHERE id = ?"
	}
	return "UPDATE " + table + " SET metadata = json_set(" + sqliteMetadataObject + ", ?, json(?)), updated_at = ? WHERE id = ?"
}

func metadataKeyUpdateArgs(driver, key, payload string, updatedAt time.Time, entityID string) []interface{} {
	path := key
	if !dialect.IsPostgres(driver) {
		path = jsonPath(key)
	}
	return []interface{}{path, payload, updatedAt, entityID}
}

// CommitBootstrapFailureIfCurrentExecution atomically stores the correlated
// bootstrap error and transitions the session to FAILED. The session state,
// execution-row identity, and absent-or-stamped metadata condition are all
// predicates of the same write, so a successor cannot be installed between
// an ownership read and the failure mutation.
func (r *Repository) CommitBootstrapFailureIfCurrentExecution(
	ctx context.Context,
	taskID, sessionID, agentExecutionID string,
	expectedState models.TaskSessionState,
	expectedStamp string,
	errorValue models.LastAgentError,
) (bool, time.Time, error) {
	return r.commitBootstrapFailureIfCurrentExecution(
		ctx, taskID, sessionID, agentExecutionID, expectedState, expectedStamp, nil, errorValue,
	)
}

// CommitBootstrapFailureIfCurrentAttempt adds the persisted start-attempt ID to
// the execution and error-stamp predicates. Session activity can advance the
// row revision during startup, and a retry can reuse an execution ID.
func (r *Repository) CommitBootstrapFailureIfCurrentAttempt(
	ctx context.Context,
	taskID, sessionID, agentExecutionID string,
	expectedState models.TaskSessionState,
	expectedStamp string,
	expectedStartAttemptID string,
	errorValue models.LastAgentError,
) (bool, time.Time, error) {
	if expectedStartAttemptID == "" {
		return false, time.Time{}, nil
	}
	return r.commitBootstrapFailureIfCurrentExecution(
		ctx, taskID, sessionID, agentExecutionID, expectedState, expectedStamp, &expectedStartAttemptID, errorValue,
	)
}

func (r *Repository) CommitQuickChatStartFailureIfCurrentAttempt(
	ctx context.Context,
	taskID, sessionID, quickChatAttemptID, agentAttemptID string,
	expectedState models.TaskSessionState,
	errorValue models.LastAgentError,
) (bool, time.Time, error) {
	if quickChatAttemptID == "" {
		return false, time.Time{}, nil
	}
	payload, err := json.Marshal(errorValue)
	if err != nil {
		return false, time.Time{}, fmt.Errorf("failed to serialize Quick Chat launch failure: %w", err)
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, time.Time{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := lockTaskSessionRow(ctx, tx, sessionID); err != nil {
		return false, time.Time{}, err
	}
	now := r.nowUTC()
	query, args := quickChatStartFailureCommitQuery(
		r.db.DriverName(), string(payload), errorValue.Message, now,
		taskID, sessionID, string(expectedState), quickChatAttemptID, agentAttemptID,
	)
	result, err := tx.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, time.Time{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, time.Time{}, err
	}
	if err := tx.Commit(); err != nil {
		return false, time.Time{}, err
	}
	return rows > 0, now, nil
}

// CommitWorkflowReplacementAttachFailure settles a workspace-only workflow
// replacement that could not attach its retained environment. The session, its
// queue incarnation, its resolved route generation, and the absence of any
// start attempt, execution owner, parking handoff, or prior error are all
// predicates of the same write, so a successor cannot be failed by a stale
// attach refusal.
func (r *Repository) CommitWorkflowReplacementAttachFailure(
	ctx context.Context,
	taskID, sessionID, queueIncarnationID string,
	routeGeneration int64,
	errorValue models.LastAgentError,
) (bool, time.Time, error) {
	if taskID == "" || sessionID == "" || queueIncarnationID == "" {
		return false, time.Time{}, nil
	}
	payload, err := json.Marshal(errorValue)
	if err != nil {
		return false, time.Time{}, fmt.Errorf("failed to serialize workflow replacement attach failure: %w", err)
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, time.Time{}, err
	}
	defer func() { _ = tx.Rollback() }()
	owned, err := lockTaskSessionRow(ctx, tx, sessionID)
	if err != nil {
		return false, time.Time{}, err
	}
	if !owned {
		return false, time.Time{}, nil
	}
	now := r.nowUTC()
	query, args := workflowReplacementAttachFailureCommitQuery(
		r.db.DriverName(), string(payload), errorValue.Message, now,
		taskID, sessionID, queueIncarnationID, routeGeneration,
	)
	result, err := tx.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, time.Time{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, time.Time{}, err
	}
	if err := tx.Commit(); err != nil {
		return false, time.Time{}, err
	}
	return rows > 0, now, nil
}

func workflowReplacementAttachFailureCommitQuery(
	driver, payload, errorMessage string,
	now time.Time,
	taskID, sessionID, queueIncarnationID string,
	routeGeneration int64,
) (string, []interface{}) {
	if dialect.IsPostgres(driver) {
		return postgresWorkflowReplacementAttachFailureQuery(
			payload, errorMessage, now, taskID, sessionID, queueIncarnationID, routeGeneration,
		)
	}
	base := sqliteMetadataObject
	query := `
		UPDATE task_sessions
		SET metadata = json_set(` + base + `, '$.last_agent_error', json(?)),
			state = ?, error_message = ?, completed_at = ?, updated_at = ?
		WHERE id = ? AND task_id = ? AND queue_incarnation_id = ?
			AND route_generation = ? AND state = ? AND is_primary = 0
			AND COALESCE(error_message, '') = ''
			AND COALESCE(json_extract(` + base + `, '$.agent_start_attempt_id'), '') = ''
			AND (json_type(` + base + `, '$.workflow_parking') IS NULL
				OR json_type(` + base + `, '$.workflow_parking') = 'null')
			AND (json_type(` + base + `, '$.last_agent_error') IS NULL
				OR json_type(` + base + `, '$.last_agent_error') = 'null')
			AND NOT EXISTS (SELECT 1 FROM executors_running WHERE session_id = ?)
	`
	return query, []interface{}{payload, models.TaskSessionStateFailed, errorMessage, now, now,
		sessionID, taskID, queueIncarnationID, routeGeneration, models.TaskSessionStateCreated,
		sessionID}
}

func postgresWorkflowReplacementAttachFailureQuery(
	payload, errorMessage string,
	now time.Time,
	taskID, sessionID, queueIncarnationID string,
	routeGeneration int64,
) (string, []interface{}) {
	base := postgresMetadataObject
	query := `
		UPDATE task_sessions
		SET metadata = jsonb_set(` + base + `, '{last_agent_error}', ?::jsonb, true)::text,
			state = ?, error_message = ?, completed_at = ?, updated_at = ?
		WHERE id = ? AND task_id = ? AND queue_incarnation_id = ?
			AND route_generation = ? AND state = ? AND is_primary = 0
			AND COALESCE(error_message, '') = ''
			AND COALESCE(jsonb_extract_path_text(` + base + `, 'agent_start_attempt_id'), '') = ''
			AND (jsonb_extract_path(` + base + `, 'workflow_parking') IS NULL
				OR jsonb_extract_path(` + base + `, 'workflow_parking') = 'null'::jsonb)
			AND (jsonb_extract_path(` + base + `, 'last_agent_error') IS NULL
				OR jsonb_extract_path(` + base + `, 'last_agent_error') = 'null'::jsonb)
			AND NOT EXISTS (SELECT 1 FROM executors_running WHERE session_id = ?)
	`
	return query, []interface{}{payload, models.TaskSessionStateFailed, errorMessage, now, now,
		sessionID, taskID, queueIncarnationID, routeGeneration, models.TaskSessionStateCreated,
		sessionID}
}

func quickChatStartFailureCommitQuery(
	driver, payload, errorMessage string,
	now time.Time,
	taskID, sessionID, expectedState, quickChatAttemptID, agentAttemptID string,
) (string, []interface{}) {
	if dialect.IsPostgres(driver) {
		base := postgresMetadataObject
		return `
			UPDATE task_sessions
			SET metadata = jsonb_set(` + base + `, '{last_agent_error}', ?::jsonb, true)::text,
				state = ?, error_message = ?, completed_at = ?, updated_at = ?
			WHERE id = ? AND task_id = ? AND state = ?
				AND jsonb_extract_path_text(` + base + `, 'quick_chat_start_attempt_id') = ?
				AND COALESCE(jsonb_extract_path_text(` + base + `, 'agent_start_attempt_id'), '') = ?
		`, []interface{}{payload, models.TaskSessionStateFailed, errorMessage, now, now,
				sessionID, taskID, expectedState, quickChatAttemptID, agentAttemptID}
	}
	base := sqliteMetadataObject
	return `
		UPDATE task_sessions
		SET metadata = json_set(` + base + `, '$.last_agent_error', json(?)),
			state = ?, error_message = ?, completed_at = ?, updated_at = ?
		WHERE id = ? AND task_id = ? AND state = ?
			AND json_extract(` + base + `, '$.quick_chat_start_attempt_id') = ?
			AND COALESCE(json_extract(` + base + `, '$.agent_start_attempt_id'), '') = ?
	`, []interface{}{payload, models.TaskSessionStateFailed, errorMessage, now, now,
			sessionID, taskID, expectedState, quickChatAttemptID, agentAttemptID}
}

func (r *Repository) commitBootstrapFailureIfCurrentExecution(
	ctx context.Context,
	taskID, sessionID, agentExecutionID string,
	expectedState models.TaskSessionState,
	expectedStamp string,
	expectedStartAttemptID *string,
	errorValue models.LastAgentError,
) (bool, time.Time, error) {
	payload, err := json.Marshal(errorValue)
	if err != nil {
		return false, time.Time{}, fmt.Errorf("failed to serialize bootstrap failure: %w", err)
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, time.Time{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := lockTaskSessionRow(ctx, tx, sessionID); err != nil {
		return false, time.Time{}, err
	}
	now := r.nowUTC()
	completedAt := now
	query, args := bootstrapFailureCommitQuery(r.db.DriverName(), string(payload), errorValue.Message, now, completedAt,
		taskID, sessionID, agentExecutionID, string(expectedState), expectedStamp, expectedStartAttemptID)
	result, err := tx.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, time.Time{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, time.Time{}, err
	}
	if err := tx.Commit(); err != nil {
		return false, time.Time{}, err
	}
	return rows > 0, now, nil
}

// lockTaskSessionRow serializes executor ownership changes with session
// lifecycle mutations. PostgreSQL can hold a row lock without changing data;
// SQLite needs a no-op UPDATE to acquire the transaction write lock.
func lockTaskSessionRow(ctx context.Context, tx *sqlx.Tx, sessionID string) (bool, error) {
	if dialect.IsPostgres(tx.DriverName()) {
		var id string
		err := tx.QueryRowxContext(ctx, tx.Rebind(`SELECT id FROM task_sessions WHERE id = ? FOR UPDATE`), sessionID).Scan(&id)
		if err == sql.ErrNoRows {
			return false, nil
		}
		return err == nil, err
	}
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE task_sessions SET updated_at = updated_at WHERE id = ?`), sessionID)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

func bootstrapFailureCommitQuery(
	driver, payload, errorMessage string, now, completedAt time.Time,
	taskID, sessionID, agentExecutionID, expectedState, expectedStamp string,
	expectedStartAttemptID *string,
) (string, []interface{}) {
	startAttemptPredicate := ""
	if expectedStartAttemptID != nil {
		startAttemptPredicate = " AND " + startAttemptIDPredicate(driver)
	}
	if dialect.IsPostgres(driver) {
		base := postgresMetadataObject
		stamp := "COALESCE(NULLIF(jsonb_extract_path_text(" + base + ", 'last_agent_error', 'stamp'), ''), jsonb_extract_path_text(" + base + ", 'last_agent_error', 'occurred_at') || ':' || jsonb_extract_path_text(" + base + ", 'last_agent_error', 'message'))"
		query := `
			UPDATE task_sessions
			SET metadata = jsonb_set(` + base + `, '{last_agent_error}', ?::jsonb, true)::text,
				state = ?, error_message = ?, completed_at = ?, updated_at = ?
			WHERE id = ? AND task_id = ? AND state = ?` + startAttemptPredicate + `
				AND EXISTS (
					SELECT 1 FROM executors_running
					WHERE session_id = ? AND agent_execution_id = ?
				)
				AND (
					(? = '' AND (jsonb_extract_path(` + base + `, 'last_agent_error') IS NULL OR jsonb_extract_path(` + base + `, 'last_agent_error') = 'null'::jsonb))
					OR (? <> '' AND ` + stamp + ` = ?)
				)
		`
		args := []interface{}{payload, models.TaskSessionStateFailed, errorMessage, completedAt, now,
			sessionID, taskID, expectedState}
		if expectedStartAttemptID != nil {
			args = append(args, *expectedStartAttemptID)
		}
		args = append(args, sessionID, agentExecutionID,
			expectedStamp, expectedStamp, expectedStamp)
		return query, args
	}

	base := sqliteMetadataObject
	stamp := "COALESCE(NULLIF(json_extract(" + base + ", '$.last_agent_error.stamp'), ''), json_extract(" + base + ", '$.last_agent_error.occurred_at') || ':' || json_extract(" + base + ", '$.last_agent_error.message'))"
	query := `
		UPDATE task_sessions
		SET metadata = json_set(` + base + `, '$.last_agent_error', json(?)),
			state = ?, error_message = ?, completed_at = ?, updated_at = ?
		WHERE id = ? AND task_id = ? AND state = ?` + startAttemptPredicate + `
			AND EXISTS (
				SELECT 1 FROM executors_running
				WHERE session_id = ? AND agent_execution_id = ?
			)
			AND (
				(? = '' AND (json_type(` + base + `, '$.last_agent_error') IS NULL OR json_type(` + base + `, '$.last_agent_error') = 'null'))
				OR (? <> '' AND ` + stamp + ` = ?)
			)
	`
	args := []interface{}{payload, models.TaskSessionStateFailed, errorMessage, completedAt, now,
		sessionID, taskID, expectedState}
	if expectedStartAttemptID != nil {
		args = append(args, *expectedStartAttemptID)
	}
	args = append(args, sessionID, agentExecutionID,
		expectedStamp, expectedStamp, expectedStamp)
	return query, args
}

func startAttemptIDPredicate(driver string) string {
	if dialect.IsPostgres(driver) {
		return "jsonb_extract_path_text(" + postgresMetadataObject + ", 'agent_start_attempt_id') = ?"
	}
	return "json_extract(" + sqliteMetadataObject + ", '$.agent_start_attempt_id') = ?"
}
