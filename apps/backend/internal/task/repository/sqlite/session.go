// Package sqlite provides SQLite-based repository implementations.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	agentdto "github.com/kandev/kandev/internal/agent/dto"
	"github.com/kandev/kandev/internal/agentctl/tracing"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/recoveryclaim"
	"github.com/kandev/kandev/internal/task/repositoryfence"
)

type taskSessionExecutor interface {
	ExecContext(context.Context, string, ...interface{}) (sql.Result, error)
	QueryRowContext(context.Context, string, ...interface{}) *sql.Row
}

const workflowSessionRoutePhaseCommitted = "committed"

// Turn operations

// CreateTurn creates a new turn
func (r *Repository) CreateTurn(ctx context.Context, turn *models.Turn) error {
	stampTurnDefaults(turn)
	return r.insertTurnWithSessionLock(ctx, turn)
}

// CreateTurnWithStepStamp is documented on the TurnRepository interface. It
// reads the task's current step and entry inside a transaction taking the same
// readTaskStepInTx lock a step move takes, so the read and the turn insert
// are serialized against concurrent movers of the same task row rather than
// racing a plain unlocked GetTask against a later, separate insert. A
// failure to open a transaction or read the step degrades to a plain,
// unstamped insert — see the spec's failure-modes table: turn creation must
// never fail because telemetry could not be resolved.
func (r *Repository) CreateTurnWithStepStamp(ctx context.Context, turn *models.Turn) (bool, error) {
	stampTurnDefaults(turn)

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, r.insertTurnWithSessionLock(ctx, turn)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), turn.TaskSessionID); err != nil {
		return false, err
	}
	_, stepID, found, stepErr := r.readTaskStepInTx(ctx, tx, turn.TaskID)
	if stepErr != nil {
		_ = tx.Rollback()
		committed = true
		return false, r.insertTurnWithSessionLock(ctx, turn)
	}

	stamped := false
	if found && stepID != "" {
		if err := r.stampTurnWorkflowEntryTx(ctx, tx, turn, stepID); err != nil {
			_ = tx.Rollback()
			committed = true
			return false, r.insertTurnWithSessionLock(ctx, turn)
		}
		stamped = true
	}

	if err := r.insertTurnRow(ctx, tx, turn); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	committed = true
	return stamped, nil
}

// stampTurnWorkflowEntryTx runs after the task row is locked, so the entry
// read observes the same committed arrival as the workflow-step stamp.
func (r *Repository) stampTurnWorkflowEntryTx(ctx context.Context, tx stepTransitionTx, turn *models.Turn, stepID string) error {
	entryID, err := r.getLatestTaskStepTransitionIDTx(ctx, tx, turn.TaskID)
	if err != nil {
		return err
	}
	if turn.Metadata == nil {
		turn.Metadata = map[string]interface{}{}
	}
	delete(turn.Metadata, models.TurnMetaKeyWorkflowSessionOwnerEpochAtStart)
	delete(turn.Metadata, models.TurnMetaKeyWorkflowInvocationTurnID)
	turn.Metadata[models.TurnMetaKeyWorkflowStepIDAtStart] = stepID
	if entryID > 0 {
		turn.Metadata[models.TurnMetaKeyWorkflowStepTransitionIDAtStart] = entryID
	}
	if err := r.stampTurnWorkflowOwnerEpochTx(ctx, tx, turn, stepID, entryID); err != nil {
		return err
	}
	if models.StringFromAny(turn.Metadata[models.TurnMetaKeyDeliveryStreamIDAtStart]) == "" {
		return nil
	}
	return r.stampTurnWorkflowInvocationTx(ctx, tx, turn)
}

func (r *Repository) stampTurnWorkflowOwnerEpochTx(
	ctx context.Context,
	tx stepTransitionTx,
	turn *models.Turn,
	stepID string,
	entryID int64,
) error {
	var metadataRaw string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(
		`SELECT COALESCE(metadata, '{}') FROM tasks WHERE id = ?`), turn.TaskID).Scan(&metadataRaw); err != nil {
		return err
	}
	metadata, err := decodeStepCompletionMetadata(metadataRaw)
	if err != nil {
		return err
	}
	route, valid := models.LoadWorkflowSessionRoute(metadata)
	if !valid || route.Phase != workflowSessionRoutePhaseCommitted || route.OwnerEpoch == 0 || route.DestinationStepID != stepID ||
		!route.OwnerEntryIDSet || route.OwnerEntryID != entryID || route.DestinationID != turn.TaskSessionID {
		return nil
	}
	turn.Metadata[models.TurnMetaKeyWorkflowSessionOwnerEpochAtStart] = route.OwnerEpoch
	return nil
}

// stampTurnDefaults fills in the ID/timestamp defaults CreateTurn and
// CreateTurnWithStepStamp both need before inserting.
func stampTurnDefaults(turn *models.Turn) {
	if turn.ID == "" {
		turn.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	if turn.StartedAt.IsZero() {
		turn.StartedAt = now
	}
	if turn.CreatedAt.IsZero() {
		turn.CreatedAt = now
	}
	turn.UpdatedAt = now
}

// insertTurnRow inserts the turn in the caller's transaction. With retention
// enabled, execer must be a *sqlx.Tx so the usage binding and turn commit or
// roll back together. A new turn is session activity, so the same statement batch
// also refreshes task_sessions.updated_at: the session reconciliation sweep
// measures event silence from that row (and the newest message), and a turn
// dispatched without a user message (auto-start, workflow on_enter) must
// reset the clock even though no message row exists yet.
func (r *Repository) insertTurnRow(ctx context.Context, execer taskSessionExecutor, turn *models.Turn) error {
	if err := r.authorizeManualCreation(ctx, execer, "turn", turn.ID, turn.TaskID); err != nil {
		return err
	}
	if r.usageHistoryRetainer != nil && r.usageHistoryIsEnabled() {
		tx, ok := execer.(*sqlx.Tx)
		if !ok {
			return fmt.Errorf("retained turn binding requires the turn transaction")
		}
		if err := r.bindTurnUsageTx(ctx, tx, turn); err != nil {
			return err
		}
	}
	metadataJSON := "{}"
	if turn.Metadata != nil {
		metadataBytes, err := json.Marshal(turn.Metadata)
		if err != nil {
			return fmt.Errorf("failed to serialize turn metadata: %w", err)
		}
		metadataJSON = string(metadataBytes)
	}

	if _, err := execer.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_session_turns (id, task_session_id, task_id, execution_profile_id, route_generation, usage_binding_id, started_at, completed_at, metadata, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), turn.ID, turn.TaskSessionID, turn.TaskID, turn.ExecutionProfileID, turn.RouteGeneration, turn.UsageBindingID, turn.StartedAt, turn.CompletedAt, metadataJSON, turn.CreatedAt, turn.UpdatedAt); err != nil {
		return err
	}
	if err := r.clearManualCreation(ctx, execer, "turn", turn.ID, turn.TaskID); err != nil {
		return err
	}
	_, err := execer.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_sessions SET updated_at = ? WHERE id = ?
	`), turn.UpdatedAt, turn.TaskSessionID)
	return err
}

// insertTurnWithSessionLock serializes successor-turn creation with every
// current-turn clarification decision on every database. The transaction is
// also required for SQLite: inserting a turn and refreshing its parent
// session's activity clock must commit or roll back as one unit.
func (r *Repository) insertTurnWithSessionLock(ctx context.Context, turn *models.Turn) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin turn creation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), turn.TaskSessionID); err != nil {
		return err
	}
	if err := r.insertTurnRow(ctx, tx, turn); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit turn creation: %w", err)
	}
	return nil
}

// DeleteTurnIfUnreferenced removes a rejected pre-dispatch turn only while it
// has no messages. The message guard preserves an ambiguously accepted prompt.
func (r *Repository) DeleteTurnIfUnreferenced(
	ctx context.Context,
	sessionID, turnID string,
) (bool, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin turn rollback: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), sessionID); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM task_session_turns
		WHERE id = ?
		  AND task_session_id = ?
		  AND NOT EXISTS (
			SELECT 1
			FROM task_session_messages
			WHERE turn_id = task_session_turns.id
		  )
	`), turnID, sessionID)
	if err != nil {
		return false, fmt.Errorf("delete unreferenced turn: %w", err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("inspect unreferenced turn deletion: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit turn rollback: %w", err)
	}
	return deleted == 1, nil
}

type turnScanner interface {
	Scan(dest ...interface{}) error
}

func scanTurn(scanner turnScanner) (*models.Turn, error) {
	turn := &models.Turn{}
	var metadataJSON string
	var completedAt sql.NullTime
	err := scanner.Scan(&turn.ID, &turn.TaskSessionID, &turn.TaskID, &turn.ExecutionProfileID, &turn.RouteGeneration, &turn.UsageBindingID, &turn.StartedAt, &completedAt, &metadataJSON, &turn.CreatedAt, &turn.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if completedAt.Valid {
		turn.CompletedAt = &completedAt.Time
	}
	if metadataJSON != "" && metadataJSON != "{}" {
		if err := json.Unmarshal([]byte(metadataJSON), &turn.Metadata); err != nil {
			return nil, fmt.Errorf("failed to deserialize turn metadata: %w", err)
		}
	}
	return turn, nil
}

func scanTurnRow(row *sql.Row) (*models.Turn, error) {
	return scanTurn(row)
}

// GetTurn retrieves a turn by ID
func (r *Repository) GetTurn(ctx context.Context, id string) (*models.Turn, error) {
	row := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT id, task_session_id, task_id, execution_profile_id, route_generation, usage_binding_id, started_at, completed_at, metadata, created_at, updated_at
		FROM task_session_turns WHERE id = ?
	`), id)
	return scanTurnRow(row)
}

// GetActiveTurnBySessionID gets the currently active (non-completed) turn for
// a session. This is not the same query as "current turn": it keeps its own
// completed_at IS NULL filter alongside currentTurnAuthority's predicate and
// ordering (D10) so AbandonOpenTurns' re-bury loop keeps working.
func (r *Repository) GetActiveTurnBySessionID(ctx context.Context, sessionID string) (*models.Turn, error) {
	predicate, orderBy := currentTurnAuthority(r.ro.DriverName(), "turn_row")
	query := fmt.Sprintf(`
		SELECT id, task_session_id, task_id, execution_profile_id, route_generation, usage_binding_id, started_at, completed_at, metadata, created_at, updated_at
		FROM task_session_turns turn_row
		WHERE turn_row.task_session_id = ?
		  AND turn_row.completed_at IS NULL
		  AND %s
		ORDER BY %s
		LIMIT 1
	`, predicate, orderBy)
	row := r.ro.QueryRowContext(ctx, r.ro.Rebind(query), sessionID)
	return scanTurnRow(row)
}

// UpdateTurn updates an existing turn
func (r *Repository) UpdateTurn(ctx context.Context, turn *models.Turn) error {
	metadataJSON, err := serializeTurnMetadata(turn.Metadata)
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin turn update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), turn.TaskSessionID); err != nil {
		return err
	}
	updatedAt := r.nowUTC()
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_session_turns
		SET completed_at = ?, metadata = ?, execution_profile_id = ?, route_generation = ?, updated_at = ?
		WHERE id = ? AND task_session_id = ? AND updated_at = ?
	`), turn.CompletedAt, metadataJSON, turn.ExecutionProfileID, turn.RouteGeneration, updatedAt, turn.ID, turn.TaskSessionID, turn.UpdatedAt)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("inspect turn update: %w", err)
	}
	if affected != 1 {
		return fmt.Errorf("update turn %s: stale metadata snapshot", turn.ID)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit turn update: %w", err)
	}
	turn.UpdatedAt = updatedAt
	return nil
}

// UpdateActiveTurnMetadata applies a narrow metadata patch without copying a
// caller's stale snapshot over unrelated fields or a concurrently completed turn.
func (r *Repository) UpdateActiveTurnMetadata(
	ctx context.Context,
	sessionID, turnID string,
	updates map[string]interface{},
	removeKeys []string,
) (bool, map[string]interface{}, time.Time, error) {
	return r.patchTurnMetadata(ctx, sessionID, turnID, updates, removeKeys, true)
}

// PatchTurnMetadata merges metadata into an active or completed turn.
func (r *Repository) PatchTurnMetadata(
	ctx context.Context,
	sessionID, turnID string,
	updates map[string]interface{},
) (bool, time.Time, error) {
	updated, _, updatedAt, err := r.patchTurnMetadata(ctx, sessionID, turnID, updates, nil, false)
	return updated, updatedAt, err
}

// ClearTurnPromptDispatchMetadata removes durable recovery state only after
// turn.started publication succeeds. It intentionally accepts a completed
// turn because provider output can settle a fast turn while publication is in
// progress; clearing metadata must never reopen or otherwise alter completion.
func (r *Repository) ClearTurnPromptDispatchMetadata(
	ctx context.Context,
	sessionID, turnID string,
) (bool, map[string]interface{}, time.Time, error) {
	return r.patchTurnMetadata(ctx, sessionID, turnID, nil, []string{
		models.TurnMetaKeyPromptDispatchPending,
		models.TurnMetaKeyPromptDispatchAttempted,
		models.TurnMetaKeyPromptDispatchClarificationPendingID,
		models.TurnMetaKeyPromptDispatchClarificationTurnID,
		models.TurnMetaKeyPromptDispatchClarificationMessageIDs,
		models.TurnMetaKeyPromptDispatchStartEventPending,
	}, false)
}

func (r *Repository) patchTurnMetadata(
	ctx context.Context,
	sessionID, turnID string,
	updates map[string]interface{},
	removeKeys []string,
	activeOnly bool,
) (bool, map[string]interface{}, time.Time, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, nil, time.Time{}, fmt.Errorf("begin active turn metadata update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), sessionID); err != nil {
		return false, nil, time.Time{}, err
	}
	activeClause := ""
	if activeOnly {
		activeClause = " AND completed_at IS NULL"
	}
	selectQuery := fmt.Sprintf(`
		SELECT metadata
		FROM task_session_turns
		WHERE id = ? AND task_session_id = ?%s
	`, activeClause)
	var metadataJSON string
	err = tx.QueryRowContext(ctx, r.db.Rebind(selectQuery), turnID, sessionID).Scan(&metadataJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil, time.Time{}, nil
	}
	if err != nil {
		return false, nil, time.Time{}, fmt.Errorf("read active turn metadata: %w", err)
	}
	metadata, metadataJSON, err := applyTurnMetadataPatch(metadataJSON, updates, removeKeys)
	if err != nil {
		return false, nil, time.Time{}, err
	}
	updatedAt := r.nowUTC()
	updateQuery := fmt.Sprintf(`
		UPDATE task_session_turns
		SET metadata = ?, updated_at = ?
		WHERE id = ? AND task_session_id = ?%s
	`, activeClause)
	result, err := tx.ExecContext(ctx, r.db.Rebind(updateQuery), metadataJSON, updatedAt, turnID, sessionID)
	if err != nil {
		return false, nil, time.Time{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, nil, time.Time{}, fmt.Errorf("inspect active turn metadata update: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, nil, time.Time{}, fmt.Errorf("commit active turn metadata update: %w", err)
	}
	if affected != 1 {
		return false, nil, time.Time{}, nil
	}
	return true, metadata, updatedAt, nil
}

func applyTurnMetadataPatch(
	metadataJSON string,
	updates map[string]interface{},
	removeKeys []string,
) (map[string]interface{}, string, error) {
	metadata := make(map[string]interface{})
	if metadataJSON != "" && metadataJSON != "{}" {
		if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
			return nil, "", fmt.Errorf("deserialize turn metadata patch: %w", err)
		}
	}
	for key, value := range updates {
		metadata[key] = value
	}
	for _, key := range removeKeys {
		delete(metadata, key)
	}
	serialized, err := serializeTurnMetadata(metadata)
	return metadata, serialized, err
}

func serializeTurnMetadata(metadata map[string]interface{}) (string, error) {
	if metadata == nil {
		return "{}", nil
	}
	metadataBytes, err := json.Marshal(metadata)
	if err != nil {
		return "", fmt.Errorf("failed to serialize turn metadata: %w", err)
	}
	return string(metadataBytes), nil
}

// CompleteTurn marks a turn as completed with the current time
func (r *Repository) CompleteTurn(ctx context.Context, id string) error {
	return r.completeWorkflowWaitTurn(ctx, id, false)
}

// AbandonTurn marks a turn as completed with completed_at = started_at, giving it
// zero duration. Used when a turn was orphaned by an interruption (backend
// restart, agent crash) and the previous "running" window was not real work —
// recording `now` would inflate analytics and the UI's last-turn duration with
// hours of dead time.
func (r *Repository) AbandonTurn(ctx context.Context, id string) error {
	return r.completeWorkflowWaitTurn(ctx, id, true)
}

// GetLatestTurnBySessionID returns the last turn ListTurnsBySession would list
// for the session, or nil when the session has no turns.
func (r *Repository) GetLatestTurnBySessionID(ctx context.Context, sessionID string) (*models.Turn, error) {
	query := fmt.Sprintf(`
		SELECT id, task_session_id, task_id, execution_profile_id, route_generation, usage_binding_id, started_at, completed_at, metadata, created_at, updated_at
		FROM task_session_turns turn_row
		WHERE turn_row.task_session_id = ? AND %s
		ORDER BY turn_row.started_at DESC, turn_row.created_at DESC, turn_row.id DESC
		LIMIT 1
	`, turnHistoryPredicate(r.ro.DriverName(), "turn_row"))
	turn, err := scanTurnRow(r.ro.QueryRowContext(ctx, r.ro.Rebind(query), sessionID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return turn, err
}

// CurrentClarificationTurnID returns the canonical current conversational turn
// for a session using the same authority predicate and ordering as the
// clarification claim and finalization transactions.
func (r *Repository) CurrentClarificationTurnID(ctx context.Context, sessionID string) (string, error) {
	predicate, orderBy := currentTurnAuthority(r.ro.DriverName(), "turn_row")
	query := fmt.Sprintf(`
		SELECT turn_row.id
		FROM task_session_turns turn_row
		WHERE turn_row.task_session_id = ? AND %s
		ORDER BY %s
		LIMIT 1
	`, predicate, orderBy)
	var turnID string
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(query), sessionID).Scan(&turnID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("resolve current clarification turn: %w", err)
	}
	return turnID, nil
}

// ListTurnsBySession returns all turns for a session ordered by start time
func (r *Repository) ListTurnsBySession(ctx context.Context, sessionID string) ([]*models.Turn, error) {
	ctx, span := tracing.Tracer("kandev-db").Start(ctx, "db.ListTurnsBySession")
	defer span.End()
	query := fmt.Sprintf(`
		SELECT id, task_session_id, task_id, execution_profile_id, route_generation, usage_binding_id, started_at, completed_at, metadata, created_at, updated_at
		FROM task_session_turns turn_row
		WHERE turn_row.task_session_id = ? AND %s
		ORDER BY turn_row.started_at ASC, turn_row.created_at ASC, turn_row.id ASC
	`, turnHistoryPredicate(r.ro.DriverName(), "turn_row"))
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query), sessionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var result []*models.Turn
	for rows.Next() {
		turn, err := scanTurn(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, turn)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// taskSessionAgentWorkspaceSelect projects the confirmed native workspace from
// the current incarnation's latest committed harness generation. The raw
// task_sessions.workspace_path column is mutable and can be overwritten with
// the effective environment root, so it is not durable evidence of the
// agent's checkout. The correlated subquery reuses the existing
// (session_id, incarnation_id, generation DESC) index and stays portable
// across SQLite and PostgreSQL.
const taskSessionAgentWorkspaceSelect = `COALESCE((
		SELECT NULLIF(hg.current_workspace, '')
		FROM harness_session_generations hg
		WHERE hg.session_id = ts.id
		  AND hg.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)
		ORDER BY hg.generation DESC
		LIMIT 1
	), '')`

// taskSessionSelectCols is the column list used by every SELECT that scans
// into a *models.TaskSession via scanTaskSession / scanTaskSessionRow. Centralised
// so columns can be added in one place. Order MUST match the scan helpers.
//
// agent_execution_id and container_id come from executors_running (the single
// source of truth for active execution state) via LEFT JOIN. The effective
// workspace_path comes from the linked task environment when available so a
// promoted multi-repo task is correct after a session refresh; all other
// columns come from task_sessions (aliased ts).
//
// ADR 0005: agent_profile_id is the single column for both kanban (FK to a
// shallow profile) and office (FK to a per-workspace rich profile) sessions —
// the two column names that used to live here have collapsed into one.
const taskSessionSelectCols = `ts.id, ts.task_id, ts.queue_incarnation_id,
	COALESCE(er.agent_execution_id, ''), COALESCE(er.container_id, ''), COALESCE(er.runtime, ''),
	ts.agent_profile_id, ts.execution_profile_id, ts.route_generation, ts.route_state, ts.route_reason, ts.downstream_acp_session_id, ts.state_layout,
	ts.executor_id, ts.executor_profile_id, COALESCE(ep.name, ''), ts.environment_id,
	ts.repository_id, ts.base_branch, ts.base_commit_sha,
	COALESCE(NULLIF(te.workspace_path, ''), ts.workspace_path),
	` + taskSessionAgentWorkspaceSelect + `,
	ts.agent_profile_snapshot, ts.executor_snapshot, ts.environment_snapshot, ts.repository_snapshot,
	ts.state, ts.error_message, ts.metadata, ts.started_at, ts.completed_at, ts.updated_at,
	ts.is_primary, ts.review_status, ts.is_passthrough, ts.task_environment_id, ts.name, ts.last_read_message_id,
	ts.copilot_managed_plugins_warning_at,
	ts.cost_subcents, ts.tokens_in, ts.tokens_cached_in, ts.tokens_out, ts.executor_actor_user_id, ts.admitted_execution_grade, ts.admitted_execution_grade_known`

// taskSessionFromClause is the FROM clause that pairs with taskSessionSelectCols.
// Always reference task_sessions as `ts` and executors_running as `er` in WHERE/ORDER.
const taskSessionFromClause = `FROM task_sessions ts
	LEFT JOIN executors_running er ON er.session_id = ts.id
	LEFT JOIN task_environments te ON te.id = ts.task_environment_id
	LEFT JOIN executor_profiles ep ON ep.id = ts.executor_profile_id`

// Task Session operations

// CreateTaskSession creates a new agent session
func (r *Repository) CreateTaskSession(ctx context.Context, session *models.TaskSession) error {
	// The task cleanup barrier serializes session creation against archive/
	// delete preparation (ADR-2026-08-08): PostgreSQL takes a row lock on the
	// task, SQLite serializes the writer transaction. A creation admitted
	// after cleanup inventory was captured would be missed by the snapshot.
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.taskCleanupBarrierLocked(ctx, tx, session.TaskID); err != nil {
		return err
	}
	if err := r.createTaskSession(ctx, tx, session); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateTaskSessionWithInitialRuntimeSeed claims the task's launch-only
// runtime seed while creating the session. The task lock / SQLite writer
// transaction makes the session count, seed read, session insert, and seed
// removal one serialized operation, so a concurrent launch or replacement
// session cannot inherit the seed a second time.
func (r *Repository) CreateTaskSessionWithInitialRuntimeSeed(ctx context.Context, session *models.TaskSession) error {
	return r.createTaskSessionWithInitialRuntimeSeed(ctx, session, nil)
}

// CreateTaskSessionWithInitialRuntimeSeedAndWorkflowRoute atomically claims
// the launch-only runtime seed, inserts the session, and records a prepared
// workflow route. The route destination is therefore durable before any
// external lifecycle work can promote or launch the session.
func (r *Repository) CreateTaskSessionWithInitialRuntimeSeedAndWorkflowRoute(
	ctx context.Context,
	session *models.TaskSession,
	route *models.WorkflowSessionRoute,
) error {
	return r.createTaskSessionWithInitialRuntimeSeed(ctx, session, route)
}

func (r *Repository) createTaskSessionWithInitialRuntimeSeed(
	ctx context.Context,
	session *models.TaskSession,
	route *models.WorkflowSessionRoute,
) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if err := r.admitWorkflowAllocationTx(ctx, tx, session.TaskID, route); err != nil {
		return err
	}
	if err := r.taskCleanupBarrierLocked(ctx, tx, session.TaskID); err != nil {
		return err
	}

	if err := r.applyInitialRuntimeSeedTx(ctx, tx, session); err != nil {
		return err
	}
	if err := r.createTaskSession(ctx, tx, session); err != nil {
		return err
	}
	if err := r.persistWorkflowSessionRouteTx(ctx, tx, session.TaskID, session.ID, route); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateTaskSessionWithWorkflowSessionRoute inserts a session and its
// prepared route in one transaction for repositories that do not need a
// launch-only seed or workspace election.
func (r *Repository) CreateTaskSessionWithWorkflowSessionRoute(
	ctx context.Context,
	session *models.TaskSession,
	route *models.WorkflowSessionRoute,
) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.admitWorkflowAllocationTx(ctx, tx, session.TaskID, route); err != nil {
		return err
	}
	if err := r.taskCleanupBarrierLocked(ctx, tx, session.TaskID); err != nil {
		return err
	}
	if err := r.createTaskSession(ctx, tx, session); err != nil {
		return err
	}
	if err := r.persistWorkflowSessionRouteTx(ctx, tx, session.TaskID, session.ID, route); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateTaskSessionWithWorkspaceBinding atomically elects the first session
// allowed to materialize a task workspace, or attaches a later session to its
// ready canonical environment. The transaction deliberately happens before a
// session row is committed: a preparing or unsafe workspace therefore leaves
// no orphan session for a caller to clean up.
//
// The candidate is persisted only when this call wins the election. It may be
// a worktree environment without a workspace path because that path is not
// known until the elected launch has completed preparation.
//
//nolint:cyclop // The state cases are the durable workspace binding state machine.
func (r *Repository) CreateTaskSessionWithWorkspaceBinding(
	ctx context.Context,
	session *models.TaskSession,
	candidate *models.TaskEnvironment,
) error {
	return r.createTaskSessionWithWorkspaceBinding(ctx, session, candidate, nil)
}

// CreateTaskSessionWithWorkspaceBindingAndWorkflowRoute is the route-aware
// variant used by explicit workflow starts. It keeps workspace election,
// session insertion, and prepared-route recording in one transaction.
func (r *Repository) CreateTaskSessionWithWorkspaceBindingAndWorkflowRoute(
	ctx context.Context,
	session *models.TaskSession,
	candidate *models.TaskEnvironment,
	route *models.WorkflowSessionRoute,
) error {
	return r.createTaskSessionWithWorkspaceBinding(ctx, session, candidate, route)
}

//nolint:cyclop // The state cases are the durable workspace binding state machine.
func (r *Repository) createTaskSessionWithWorkspaceBinding(
	ctx context.Context,
	session *models.TaskSession,
	candidate *models.TaskEnvironment,
	route *models.WorkflowSessionRoute,
) error {
	if candidate == nil {
		return fmt.Errorf("workspace binding candidate is required")
	}
	if candidate.TaskID != session.TaskID {
		return fmt.Errorf("workspace binding task mismatch")
	}
	if session.ID == "" {
		session.ID = uuid.New().String()
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.admitWorkflowAllocationTx(ctx, tx, session.TaskID, route); err != nil {
		return err
	}
	if err := r.taskCleanupBarrierLocked(ctx, tx, session.TaskID); err != nil {
		return err
	}

	var envID, status, materializationSessionID, preparationRoot string
	var claimUpdatedAt time.Time
	if err := r.lockTaskMaterializationForBindingTx(ctx, tx, session.TaskID); err != nil {
		return err
	}
	err = tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT id, status, materialization_session_id, updated_at, COALESCE(worktree_preparation_root, '') FROM task_environments WHERE task_id = ? AND retired_at IS NULL
	`), session.TaskID).Scan(&envID, &status, &materializationSessionID, &claimUpdatedAt, &preparationRoot)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if err := r.reserveInitialWorkspaceEnvironmentTx(ctx, tx, candidate, session.ID); err != nil {
			return err
		}
		session.TaskEnvironmentID = candidate.ID
	case err != nil:
		return fmt.Errorf("load workspace binding: %w", err)
	case models.TaskEnvironmentStatus(status) == models.TaskEnvironmentStatusCreating:
		outcome, err := r.settleWorkspaceMaterializationClaim(ctx, tx, envID, materializationSessionID, claimUpdatedAt, session.ID)
		if err != nil {
			return err
		}
		selected, err := r.selectSettledInitialWorkspaceTx(ctx, tx, outcome, preparationRoot, envID, session.ID, candidate)
		if err != nil {
			return err
		}
		session.TaskEnvironmentID = selected
	case models.TaskEnvironmentStatus(status) == models.TaskEnvironmentStatusReady || models.TaskEnvironmentStatus(status) == models.TaskEnvironmentStatusStopped:
		session.TaskEnvironmentID = envID
	case models.TaskEnvironmentStatus(status) == models.TaskEnvironmentStatusFailed:
		selected, err := r.bindFailedWorkspaceEnvironmentTx(ctx, tx, envID, session.ID, candidate)
		if err != nil {
			return err
		}
		session.TaskEnvironmentID = selected
	default:
		return fmt.Errorf("%w: existing task environment is not attachable", models.ErrWorkspaceReuseUnsafe)
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, session.TaskEnvironmentID); err != nil {
		return err
	}

	if err := r.applyInitialRuntimeSeedTx(ctx, tx, session); err != nil {
		return err
	}
	if err := r.createTaskSession(ctx, tx, session); err != nil {
		return err
	}
	if err := r.persistWorkflowSessionRouteTx(ctx, tx, session.TaskID, session.ID, route); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateTaskSessionWithSharedGroupWorkspaceBinding atomically elects the
// shared group's first materializer. The elected environment is published to
// the group while it is still creating, so another member can never create a
// second physical workspace: it receives workspace_preparing until the elected
// owner finalizes the canonical environment.
func (r *Repository) CreateTaskSessionWithSharedGroupWorkspaceBinding(
	ctx context.Context,
	session *models.TaskSession,
	candidate *models.TaskEnvironment,
	groupID string,
) error {
	return r.createTaskSessionWithSharedGroupWorkspaceBinding(ctx, session, candidate, groupID, nil)
}

// CreateTaskSessionWithSharedGroupWorkspaceBindingAndWorkflowRoute is the
// route-aware shared-workspace variant used by explicit workflow starts.
func (r *Repository) CreateTaskSessionWithSharedGroupWorkspaceBindingAndWorkflowRoute(
	ctx context.Context,
	session *models.TaskSession,
	candidate *models.TaskEnvironment,
	groupID string,
	route *models.WorkflowSessionRoute,
) error {
	return r.createTaskSessionWithSharedGroupWorkspaceBinding(ctx, session, candidate, groupID, route)
}

func (r *Repository) createTaskSessionWithSharedGroupWorkspaceBinding(
	ctx context.Context,
	session *models.TaskSession,
	candidate *models.TaskEnvironment,
	groupID string,
	route *models.WorkflowSessionRoute,
) error {
	if candidate == nil || groupID == "" {
		return fmt.Errorf("shared workspace binding requires a candidate and group")
	}
	if candidate.TaskID != session.TaskID {
		return fmt.Errorf("shared workspace binding task mismatch")
	}
	if session.ID == "" {
		session.ID = uuid.New().String()
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockSharedMaterializationTasksTx(ctx, tx, groupID, session.TaskID); err != nil {
		return err
	}
	if err := r.admitWorkflowAllocationTx(ctx, tx, session.TaskID, route); err != nil {
		return err
	}
	if err := r.taskCleanupBarrierLocked(ctx, tx, session.TaskID); err != nil {
		return err
	}
	if bound, err := r.bindExistingTaskWorkspaceForSessionTx(ctx, tx, session, candidate.ExecutorType, route); err != nil {
		return err
	} else if bound {
		return nil
	}

	if candidate.ID == "" {
		candidate.ID = uuid.New().String()
	}
	candidate.Status = models.TaskEnvironmentStatusCreating
	candidate.MaterializationSessionID = session.ID
	candidate.CreatedAt = r.nowUTC()
	candidate.UpdatedAt = candidate.CreatedAt

	res, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_workspace_groups
		SET materialized_environment_id = ?, updated_at = ?
		WHERE id = ?
		  AND materialized_environment_id = ''
		  AND EXISTS (
			SELECT 1 FROM task_workspace_group_members
			WHERE workspace_group_id = ? AND task_id = ? AND released_at IS NULL
		  )
	`), candidate.ID, candidate.UpdatedAt, groupID, groupID, session.TaskID)
	if err != nil {
		return fmt.Errorf("elect shared workspace materializer: %w", err)
	}
	won, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("inspect shared workspace election: %w", err)
	}
	if won == 0 {
		return r.bindReadySharedGroupEnvironment(ctx, tx, session, candidate.ExecutorType, groupID, route)
	}

	if err := r.insertCreatingWorkspaceEnvironment(ctx, tx, candidate); err != nil {
		return err
	}
	session.TaskEnvironmentID = candidate.ID
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, session.TaskEnvironmentID); err != nil {
		return err
	}
	if err := r.applyInitialRuntimeSeedTx(ctx, tx, session); err != nil {
		return err
	}
	if err := r.createTaskSession(ctx, tx, session); err != nil {
		return err
	}
	if err := r.persistWorkflowSessionRouteTx(ctx, tx, session.TaskID, session.ID, route); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) bindReadySharedGroupEnvironment(
	ctx context.Context,
	tx *sqlx.Tx,
	session *models.TaskSession,
	requestedExecutorType string,
	groupID string,
	route *models.WorkflowSessionRoute,
) error {
	var environmentID, status, materializationSessionID, ownerID string
	var environment models.TaskEnvironment
	var claimUpdatedAt sql.NullTime
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT materialized_environment_id FROM task_workspace_groups WHERE id = ?
	`), groupID).Scan(&environmentID); err != nil {
		return fmt.Errorf("load shared workspace identity: %w", err)
	}
	if err := r.lockTaskEnvironmentMaterializationTx(ctx, tx, environmentID); err != nil {
		return err
	}
	err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT COALESCE(e.id, ''), COALESCE(e.status, ''), COALESCE(e.materialization_session_id, ''), e.updated_at,
	       COALESCE(e.task_id, ''), COALESCE(e.executor_type, ''), COALESCE(e.executor_id, ''),
	       COALESCE(e.executor_profile_id, ''), COALESCE(e.container_id, ''),
	       COALESCE(e.container_bootstrap_nonce_secret_id, ''),
	       COALESCE(e.container_control_auth_token_secret_id, ''), COALESCE(e.sprites_token_secret_id, ''), COALESCE(e.sandbox_id, '')
		FROM task_workspace_groups g
		JOIN task_workspace_group_members m
		  ON m.workspace_group_id = g.id AND m.task_id = ? AND m.released_at IS NULL
		LEFT JOIN task_environments e ON e.id = g.materialized_environment_id AND e.retired_at IS NULL
		WHERE g.id = ?
	`), session.TaskID, groupID).Scan(
		&environmentID, &status, &materializationSessionID, &claimUpdatedAt, &ownerID,
		&environment.ExecutorType, &environment.ExecutorID, &environment.ExecutorProfileID,
		&environment.ContainerID, &environment.ContainerBootstrapNonceSecretID,
		&environment.ContainerControlAuthTokenSecretID, &environment.SpritesTokenSecretID, &environment.SandboxID,
	)
	if errors.Is(err, sql.ErrNoRows) || environmentID == "" {
		return fmt.Errorf("%w: shared workspace group is unavailable", models.ErrWorkspaceReuseUnsafe)
	}
	if err != nil {
		return fmt.Errorf("load shared workspace environment: %w", err)
	}
	executorType, known := environment.EffectiveExecutorType()
	if !known {
		return fmt.Errorf("%w: shared workspace executor could not be verified", models.ErrWorkspaceReuseUnsafe)
	}
	if eligibleSharedGroupExecutorTransition(session.TaskID, ownerID, string(executorType), requestedExecutorType) {
		if err := r.validateSharedGroupTransitionOwnerTx(ctx, tx, ownerID); err != nil {
			return err
		}
		session.TaskEnvironmentID = environmentID
		if err := r.applyInitialRuntimeSeedTx(ctx, tx, session); err != nil {
			return err
		}
		if err := r.createTaskSession(ctx, tx, session); err != nil {
			return err
		}
		if err := r.persistWorkflowSessionRouteTx(ctx, tx, session.TaskID, session.ID, route); err != nil {
			return err
		}
		return tx.Commit()
	}
	if err := validateSharedWorkspaceExecutor(session.TaskID, ownerID, string(executorType), requestedExecutorType); err != nil {
		return err
	}
	switch models.TaskEnvironmentStatus(status) {
	case models.TaskEnvironmentStatusReady, models.TaskEnvironmentStatusStopped:
		session.TaskEnvironmentID = environmentID
	case models.TaskEnvironmentStatusCreating:
		outcome, err := r.settleWorkspaceMaterializationClaim(ctx, tx, environmentID, materializationSessionID, claimUpdatedAt.Time, session.ID)
		if err != nil {
			return err
		}
		if outcome == materializationClaimFailed {
			if err := tx.Commit(); err != nil {
				return fmt.Errorf("persist abandoned shared workspace materialization failure: %w", err)
			}
			return fmt.Errorf("%w: the shared workspace materialization did not complete", models.ErrWorkspaceReuseUnsafe)
		}
		if outcome != materializationClaimTakenOver {
			return &models.WorkspacePreparingError{EnvironmentID: environmentID, Reason: "retry after the shared workspace launch completes"}
		}
		session.TaskEnvironmentID = environmentID
	case models.TaskEnvironmentStatusFailed:
		if err := r.reelectFailedWorkspaceMaterializationTx(ctx, tx, environmentID, session.ID); err != nil {
			return err
		}
		session.TaskEnvironmentID = environmentID
	default:
		return fmt.Errorf("%w: shared workspace is not attachable", models.ErrWorkspaceReuseUnsafe)
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, session.TaskEnvironmentID); err != nil {
		return err
	}
	if err := r.applyInitialRuntimeSeedTx(ctx, tx, session); err != nil {
		return err
	}
	if err := r.createTaskSession(ctx, tx, session); err != nil {
		return err
	}
	if err := r.persistWorkflowSessionRouteTx(ctx, tx, session.TaskID, session.ID, route); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) bindExistingTaskWorkspaceForSessionTx(
	ctx context.Context,
	tx *sqlx.Tx,
	session *models.TaskSession,
	requestedExecutorType string,
	route *models.WorkflowSessionRoute,
) (bool, error) {
	workspace, err := r.loadCanonicalTaskWorkspaceForSessionTx(ctx, tx, session.TaskID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	workspaceExecutorType, known := workspace.effectiveExecutorType()
	if !known {
		return false, fmt.Errorf("%w: canonical task environment executor could not be verified", models.ErrWorkspaceReuseUnsafe)
	}
	if requestedExecutorType != "" && string(workspaceExecutorType) != requestedExecutorType {
		return false, fmt.Errorf("%w: canonical task environment uses executor %q; selected executor is %q",
			models.ErrWorkspaceExecutorMismatch, workspaceExecutorType, requestedExecutorType)
	}
	if err := r.prepareCanonicalTaskWorkspaceForSessionTx(ctx, tx, workspace, session.ID); err != nil {
		return false, err
	}
	session.TaskEnvironmentID = workspace.ID
	if err := r.persistCanonicalTaskWorkspaceSessionTx(ctx, tx, session, route); err != nil {
		return false, err
	}
	return true, nil
}

type canonicalTaskWorkspace struct {
	ID                                string
	ExecutorType                      string
	ExecutorID                        string
	ExecutorProfileID                 string
	ContainerID                       string
	ContainerBootstrapNonceSecretID   string
	ContainerControlAuthTokenSecretID string
	SpritesTokenSecretID              string
	SandboxID                         string
	Status                            string
	MaterializerID                    string
	ClaimUpdatedAt                    sql.NullTime
}

func (workspace *canonicalTaskWorkspace) effectiveExecutorType() (models.ExecutorType, bool) {
	return (&models.TaskEnvironment{
		ExecutorType: workspace.ExecutorType, ExecutorID: workspace.ExecutorID,
		ExecutorProfileID: workspace.ExecutorProfileID, ContainerID: workspace.ContainerID,
		ContainerBootstrapNonceSecretID:   workspace.ContainerBootstrapNonceSecretID,
		ContainerControlAuthTokenSecretID: workspace.ContainerControlAuthTokenSecretID,
		SpritesTokenSecretID:              workspace.SpritesTokenSecretID,
		SandboxID:                         workspace.SandboxID,
	}).EffectiveExecutorType()
}

func (r *Repository) loadCanonicalTaskWorkspaceForSessionTx(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID string,
) (*canonicalTaskWorkspace, error) {
	workspace := &canonicalTaskWorkspace{}
	err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT id, executor_type, executor_id, executor_profile_id,
			container_id, COALESCE(container_bootstrap_nonce_secret_id, ''),
			COALESCE(container_control_auth_token_secret_id, ''), COALESCE(sprites_token_secret_id, ''), sandbox_id,
			status, COALESCE(materialization_session_id, ''), updated_at
		FROM task_environments WHERE task_id = ? AND retired_at IS NULL
	`), taskID).Scan(
		&workspace.ID, &workspace.ExecutorType, &workspace.ExecutorID, &workspace.ExecutorProfileID,
		&workspace.ContainerID, &workspace.ContainerBootstrapNonceSecretID,
		&workspace.ContainerControlAuthTokenSecretID, &workspace.SpritesTokenSecretID, &workspace.SandboxID,
		&workspace.Status, &workspace.MaterializerID, &workspace.ClaimUpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if err := r.lockTaskEnvironmentMaterializationTx(ctx, tx, workspace.ID); err != nil {
		return nil, err
	}
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT executor_type, executor_id, executor_profile_id,
			container_id, COALESCE(container_bootstrap_nonce_secret_id, ''),
			COALESCE(container_control_auth_token_secret_id, ''), COALESCE(sprites_token_secret_id, ''), sandbox_id,
			status, COALESCE(materialization_session_id, ''), updated_at
		FROM task_environments WHERE id = ? AND retired_at IS NULL
	`), workspace.ID).Scan(
		&workspace.ExecutorType, &workspace.ExecutorID, &workspace.ExecutorProfileID,
		&workspace.ContainerID, &workspace.ContainerBootstrapNonceSecretID,
		&workspace.ContainerControlAuthTokenSecretID, &workspace.SpritesTokenSecretID, &workspace.SandboxID,
		&workspace.Status, &workspace.MaterializerID, &workspace.ClaimUpdatedAt,
	); err != nil {
		return nil, fmt.Errorf("reload canonical task workspace: %w", err)
	}
	return workspace, nil
}

func (r *Repository) prepareCanonicalTaskWorkspaceForSessionTx(
	ctx context.Context,
	tx *sqlx.Tx,
	workspace *canonicalTaskWorkspace,
	sessionID string,
) error {
	switch models.TaskEnvironmentStatus(workspace.Status) {
	case models.TaskEnvironmentStatusCreating:
		if workspace.MaterializerID == sessionID {
			return nil
		}
		return r.takeOverCanonicalTaskWorkspaceClaimTx(ctx, tx, workspace, sessionID)
	case models.TaskEnvironmentStatusFailed:
		return r.reelectFailedWorkspaceMaterializationTx(ctx, tx, workspace.ID, sessionID)
	case models.TaskEnvironmentStatusReady, models.TaskEnvironmentStatusStopped:
		return nil
	default:
		return fmt.Errorf("%w: canonical task workspace is not attachable", models.ErrWorkspaceReuseUnsafe)
	}
}

func (r *Repository) takeOverCanonicalTaskWorkspaceClaimTx(
	ctx context.Context,
	tx *sqlx.Tx,
	workspace *canonicalTaskWorkspace,
	sessionID string,
) error {
	outcome, err := r.settleWorkspaceMaterializationClaim(
		ctx, tx, workspace.ID, workspace.MaterializerID, workspace.ClaimUpdatedAt.Time, sessionID,
	)
	if err != nil {
		return err
	}
	switch outcome {
	case materializationClaimFailed:
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("persist abandoned task workspace failure: %w", err)
		}
		return fmt.Errorf("%w: abandoned task workspace materialization had physical resources", models.ErrWorkspaceReuseUnsafe)
	case materializationClaimTakenOver:
		return nil
	default:
		return &models.WorkspacePreparingError{EnvironmentID: workspace.ID, Reason: "retry after the task workspace launch completes"}
	}
}

func (r *Repository) persistCanonicalTaskWorkspaceSessionTx(
	ctx context.Context,
	tx *sqlx.Tx,
	session *models.TaskSession,
	route *models.WorkflowSessionRoute,
) error {
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, session.TaskEnvironmentID); err != nil {
		return err
	}
	if err := r.applyInitialRuntimeSeedTx(ctx, tx, session); err != nil {
		return err
	}
	if err := r.createTaskSession(ctx, tx, session); err != nil {
		return err
	}
	if err := r.persistWorkflowSessionRouteTx(ctx, tx, session.TaskID, session.ID, route); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

func eligibleSharedGroupExecutorTransition(taskID, ownerID, currentExecutorType, requestedExecutorType string) bool {
	return taskID != "" && ownerID != "" && ownerID != taskID && currentExecutorType != "" &&
		requestedExecutorType != "" && currentExecutorType != string(models.ExecutorTypeKubernetes) &&
		requestedExecutorType != string(models.ExecutorTypeKubernetes) &&
		currentExecutorType != requestedExecutorType
}

func (r *Repository) validateSharedGroupTransitionOwnerTx(ctx context.Context, tx *sqlx.Tx, ownerID string) error {
	var archivedAt sql.NullTime
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT archived_at FROM tasks WHERE id = ?`), ownerID).Scan(&archivedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: shared workspace owner %s could not be verified", models.ErrWorkspaceReuseUnsafe, ownerID)
		}
		return fmt.Errorf("load shared workspace owner: %w", err)
	}
	if archivedAt.Valid {
		return fmt.Errorf("%w: shared workspace owner %s is archived", models.ErrWorkspaceReuseUnsafe, ownerID)
	}
	return nil
}

// The elected environment can change after preflight. Ownership and executor
// compatibility must hold before binding or electing a replacement materializer.
func validateSharedWorkspaceExecutor(taskID, ownerID, executorType, requestedExecutorType string) error {
	if ownerID == "" || executorType == "" {
		return fmt.Errorf("%w: shared workspace owner or executor could not be verified", models.ErrWorkspaceReuseUnsafe)
	}
	if executorType != requestedExecutorType {
		return fmt.Errorf("%w: shared workspace executor does not match the selected executor", models.ErrWorkspaceReuseUnsafe)
	}
	if requestedExecutorType == string(models.ExecutorTypeKubernetes) && ownerID != taskID {
		if ownerID == "" {
			return fmt.Errorf("%w: shared workspace executor ownership is inconsistent", models.ErrWorkspaceReuseUnsafe)
		}
		return fmt.Errorf("%w: %s", models.ErrWorkspaceReuseUnsupported, models.WorkspaceReuseUnsupportedMessage)
	}
	return nil
}

func (r *Repository) insertCreatingWorkspaceEnvironment(ctx context.Context, tx *sqlx.Tx, candidate *models.TaskEnvironment) error {
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_environments (
			id, task_id, executor_type, executor_id, executor_profile_id,
			control_port, status, materialization_session_id, workspace_path, workspace_layout,
			container_id, sandbox_id, task_dir_name, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), candidate.ID, candidate.TaskID, candidate.ExecutorType, candidate.ExecutorID,
		candidate.ExecutorProfileID, candidate.ControlPort, string(candidate.Status),
		candidate.MaterializationSessionID, candidate.WorkspacePath, candidate.WorkspaceLayout, candidate.ContainerID,
		candidate.SandboxID, candidate.TaskDirName, candidate.CreatedAt, candidate.UpdatedAt); err != nil {
		return fmt.Errorf("create workspace binding: %w", err)
	}
	return nil
}

// materializationClaimOutcome is a binding's decision about a creating
// environment that another session claimed.
type materializationClaimOutcome int

const (
	// materializationClaimActive leaves the claim with its owner.
	materializationClaimActive materializationClaimOutcome = iota
	// materializationClaimTakenOver made the binding session the new owner.
	materializationClaimTakenOver
	// materializationClaimFailed stored failed for an abandoned claim whose
	// environment already holds physical workspace evidence.
	materializationClaimFailed
)

// workspaceMaterializationAbandonAllowance matches the orphaned-session
// reconciliation allowance on top of the preparation and launch budgets.
const workspaceMaterializationAbandonAllowance = 5 * time.Minute

// workspaceMaterializationAbandonAfter is how long a claim can go without an
// update before an owner without a running execution counts as gone.
// Preparation and each launch phase have separate bounds, so both count.
func workspaceMaterializationAbandonAfter() time.Duration {
	const maximum = time.Duration(math.MaxInt64)
	budget := constants.SetupScriptTimeout
	for _, phase := range []time.Duration{constants.AgentLaunchTimeout, workspaceMaterializationAbandonAllowance} {
		if phase > maximum-budget {
			return maximum
		}
		budget += phase
	}
	return budget
}

// settleWorkspaceMaterializationClaim decides a creating claim found by a
// binding. A live or recent owner keeps it. An abandoned claim on an
// environment without physical evidence passes to sessionID; one with evidence
// is failed. Both writes require the owner the caller read, so a concurrent
// binding that already took the claim over is left alone.
func (r *Repository) settleWorkspaceMaterializationClaim(
	ctx context.Context,
	tx *sqlx.Tx,
	environmentID, ownerID string,
	claimUpdatedAt time.Time,
	sessionID string,
) (materializationClaimOutcome, error) {
	abandoned, err := r.workspaceMaterializationAbandonedTx(ctx, tx, ownerID, claimUpdatedAt)
	if err != nil || !abandoned {
		return materializationClaimActive, err
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, environmentID); err != nil {
		return materializationClaimActive, err
	}
	takenOver, err := r.reelectTaskEnvironmentMaterializationTx(
		ctx, tx, environmentID, models.TaskEnvironmentStatusCreating, ownerID, sessionID,
	)
	if err != nil {
		return materializationClaimActive, err
	}
	if takenOver {
		return materializationClaimTakenOver, nil
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_environments
		SET status = ?, materialization_session_id = '', updated_at = ?
		WHERE id = ? AND status = ? AND COALESCE(materialization_session_id, '') = ?
	`), string(models.TaskEnvironmentStatusFailed), r.nowUTC(), environmentID,
		string(models.TaskEnvironmentStatusCreating), ownerID)
	if err != nil {
		return materializationClaimActive, fmt.Errorf("fail abandoned workspace materialization: %w", err)
	}
	failed, err := result.RowsAffected()
	if err != nil {
		return materializationClaimActive, err
	}
	if failed == 0 {
		return materializationClaimActive, nil
	}
	return materializationClaimFailed, nil
}

// workspaceMaterializationAbandonedTx reports whether a creating claim's owner
// is gone: missing, terminal, or silent past the launch budget without a
// running execution.
func (r *Repository) workspaceMaterializationAbandonedTx(
	ctx context.Context,
	tx *sqlx.Tx,
	ownerID string,
	claimUpdatedAt time.Time,
) (bool, error) {
	if ownerID == "" {
		return true, nil
	}
	var ownerState models.TaskSessionState
	err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT state FROM task_sessions WHERE id = ?`), ownerID).Scan(&ownerState)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("load workspace materialization owner: %w", err)
	}
	if isTerminalWorkspaceMaterializerState(ownerState) {
		return true, nil
	}
	if claimUpdatedAt.After(r.nowUTC().Add(-workspaceMaterializationAbandonAfter())) {
		return false, nil
	}
	if ownerState != models.TaskSessionStateStarting && ownerState != models.TaskSessionStateRunning {
		return true, nil
	}
	var running bool
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT EXISTS (SELECT 1 FROM executors_running WHERE session_id = ?)
	`), ownerID).Scan(&running); err != nil {
		return false, fmt.Errorf("load workspace materialization owner execution: %w", err)
	}
	return !running, nil
}

func isTerminalWorkspaceMaterializerState(state models.TaskSessionState) bool {
	switch state {
	case models.TaskSessionStateCompleted, models.TaskSessionStateFailed, models.TaskSessionStateCancelled:
		return true
	default:
		return false
	}
}

// applyInitialRuntimeSeedTx preserves CreateTaskSessionWithInitialRuntimeSeed's
// one-time seed semantics for the workspace-binding creation path.
func (r *Repository) applyInitialRuntimeSeedTx(ctx context.Context, tx *sqlx.Tx, session *models.TaskSession) error {
	if session.IsAdHoc() {
		return nil
	}
	initialRuntimeConfig, hasInitialRuntimeConfig, initialRuntimeConfigProfileID, hasInitialRuntimeSeedKey, err := r.loadInitialSessionRuntimeSeedTx(ctx, tx, session.TaskID)
	if err != nil {
		return err
	}
	sessionCount, err := r.workflowSessionCountTx(ctx, tx, session.TaskID)
	if err != nil {
		return fmt.Errorf("check task sessions before workspace binding: %w", err)
	}
	if sessionCount == 0 {
		if session.Metadata == nil {
			session.Metadata = make(map[string]interface{})
		}
		session.Metadata[models.SessionMetaKeyOrigin] = models.SessionOriginTaskInitial
		if hasInitialRuntimeConfig && initialRuntimeConfigProfileID == session.AgentProfileID {
			session.Metadata[models.SessionMetaKeyRuntimeConfigOverrides] = initialRuntimeConfig
			session.Metadata[models.SessionMetaKeyStartingConfigSeed] = initialRuntimeConfig
		}
	} else if models.IsOriginalTaskSession(session.Metadata) {
		delete(session.Metadata, models.SessionMetaKeyOrigin)
	}
	if hasInitialRuntimeSeedKey {
		if _, err := r.removeTaskMetadataKeyWithExecutor(ctx, tx, session.TaskID, models.MetaKeyInitialSessionRuntimeConfig); err != nil {
			return fmt.Errorf("consume initial runtime seed: %w", err)
		}
		if _, err := r.removeTaskMetadataKeyWithExecutor(ctx, tx, session.TaskID, models.MetaKeyInitialSessionRuntimeConfigProfileID); err != nil {
			return fmt.Errorf("consume initial runtime seed profile: %w", err)
		}
	}
	return nil
}

func (r *Repository) loadInitialSessionRuntimeSeedTx(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID string,
) (models.SessionRuntimeConfig, bool, string, bool, error) {
	var metadataJSON sql.NullString
	err := tx.QueryRowContext(ctx, r.db.Rebind(
		`SELECT metadata FROM tasks WHERE id = ?`,
	), taskID).Scan(&metadataJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return models.SessionRuntimeConfig{}, false, "", false, fmt.Errorf("task not found: %s", taskID)
	}
	if err != nil {
		return models.SessionRuntimeConfig{}, false, "", false, fmt.Errorf("load task metadata for initial runtime seed: %w", err)
	}

	metadata := make(map[string]interface{})
	raw := strings.TrimSpace(metadataJSON.String)
	if metadataJSON.Valid && raw != "" && raw != "null" && raw != "{}" {
		if err := json.Unmarshal([]byte(raw), &metadata); err != nil {
			return models.SessionRuntimeConfig{}, false, "", false, fmt.Errorf("decode task metadata for initial runtime seed: %w", err)
		}
	}
	seed, ok := models.LoadInitialSessionRuntimeConfig(metadata)
	profileID := models.LoadInitialSessionRuntimeConfigProfileID(metadata)
	_, hasSeedKey := metadata[models.MetaKeyInitialSessionRuntimeConfig]
	return seed, ok, profileID, hasSeedKey, nil
}

// CreateOfficeTaskSession creates an Office session and atomically marks it as
// the task's initial session when no earlier session exists. The task row lock
// serializes callers across PostgreSQL connections; SQLite's single writer
// connection serializes the transaction. Within that same transaction it also
// enforces office-session uniqueness for the (task_id, agent_profile_id) pair:
// if a live row already exists for the pair, the insert is refused with
// ErrOfficeSessionRaceConflict rather than creating a second live session.
func (r *Repository) CreateOfficeTaskSession(ctx context.Context, session *models.TaskSession) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if dialect.IsPostgres(r.db.DriverName()) {
		var lockedTaskID string
		if err := tx.QueryRowContext(ctx, r.db.Rebind(
			`SELECT id FROM tasks WHERE id = ? FOR UPDATE`,
		), session.TaskID).Scan(&lockedTaskID); err != nil {
			return fmt.Errorf("lock task for office session: %w", err)
		}
	}

	var sessionCount int
	if err := tx.QueryRowContext(ctx, r.db.Rebind(
		`SELECT COUNT(*) FROM task_sessions WHERE task_id = ?`,
	), session.TaskID).Scan(&sessionCount); err != nil {
		return fmt.Errorf("check task sessions before office session: %w", err)
	}
	if sessionCount == 0 {
		if session.Metadata == nil {
			session.Metadata = make(map[string]interface{})
		}
		session.Metadata[models.SessionMetaKeyOrigin] = models.SessionOriginTaskInitial
	}

	if session.AgentProfileID != "" {
		var liveCount int
		if err := tx.QueryRowContext(ctx, r.db.Rebind(`
			SELECT COUNT(*) FROM task_sessions
			WHERE task_id = ? AND agent_profile_id = ?
			  AND state NOT IN ('COMPLETED', 'FAILED', 'CANCELLED')
		`), session.TaskID, session.AgentProfileID).Scan(&liveCount); err != nil {
			return fmt.Errorf("check live office session for pair: %w", err)
		}
		if liveCount > 0 {
			return ErrOfficeSessionRaceConflict
		}
	}

	if err := r.createTaskSession(ctx, tx, session); err != nil {
		return err
	}
	return tx.Commit()
}

// createTaskSession inserts a task session through the supplied database handle.
func (r *Repository) createTaskSession(ctx context.Context, exec taskSessionExecutor, session *models.TaskSession) error {
	if actor, bound := models.ExecutorActorFromContext(ctx); bound {
		session.ExecutorActorUserID = actor
	} else if identity, ok := authn.IdentityFromContext(ctx); ok && !identity.Synthetic {
		session.ExecutorActorUserID = identity.UserID
	}
	if session.ID == "" {
		session.ID = uuid.New().String()
	}
	if tx, ok := exec.(*sqlx.Tx); ok {
		if err := lockAgentDeliveryWrites(ctx, tx, r.db.DriverName(), []string{session.ID}, nil); err != nil {
			return fmt.Errorf("lock agent delivery identity before session creation: %w", err)
		}
	}
	queryer, ok := exec.(taskSessionQueryRowExecutor)
	if !ok {
		return fmt.Errorf("task session executor cannot check delivery retirement")
	}
	if err := r.ensureAgentDeliveryIdentityAvailable(ctx, queryer, session.ID); err != nil {
		return err
	}
	if session.QueueIncarnationID == "" {
		session.QueueIncarnationID = uuid.New().String()
	}
	now := time.Now().UTC()
	// Only default StartedAt / UpdatedAt when the caller hasn't supplied
	// one. The test harness backdates StartedAt so completed sessions
	// have a non-zero duration (e.g. "Agent worked for 30s"); blowing
	// those values away here defeats that.
	if session.StartedAt.IsZero() {
		session.StartedAt = now
	}
	if session.UpdatedAt.IsZero() {
		session.UpdatedAt = now
	}
	if session.State == "" {
		session.State = models.TaskSessionStateCreated
	}
	if session.Metadata == nil {
		session.Metadata = make(map[string]interface{})
	}
	terminal := session.State == models.TaskSessionStateCompleted ||
		session.State == models.TaskSessionStateFailed ||
		session.State == models.TaskSessionStateCancelled
	if !session.IsPassthrough && !terminal {
		if _, exists := session.Metadata[models.SessionMetaKeyStartingConfigCapturePending]; !exists {
			session.Metadata[models.SessionMetaKeyStartingConfigCapturePending] = true
		}
		if _, recorded := session.Metadata[models.SessionMetaKeyStartingConfigCaptureStepID]; !recorded && session.TaskID != "" && !session.IsAdHoc() {
			var workflowStepID string
			if err := exec.QueryRowContext(ctx, r.db.Rebind(
				`SELECT COALESCE(workflow_step_id, '') FROM tasks WHERE id = ?`,
			), session.TaskID).Scan(&workflowStepID); err == nil && workflowStepID != "" {
				session.Metadata[models.SessionMetaKeyStartingConfigCaptureStepID] = workflowStepID
			}
		}
	}
	// A new row always carries an explicit layout value, even when it is empty.
	// SQL NULL is reserved for historical rows that predate the column.
	session.StateLayoutKnown = true
	if tx, ok := exec.(*sqlx.Tx); ok {
		if err := r.verifyTaskRunnerResolutionTx(ctx, tx, session); err != nil {
			return err
		}
		if err := repositoryfence.EnsureRepositoryTx(ctx, tx, session.TaskID, session.RepositoryID); err != nil {
			return err
		}
		if session.TaskEnvironmentID != "" {
			if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, session.TaskEnvironmentID); err != nil {
				return err
			}
		}
		if err := r.prepareWorkflowInitialSessionTx(ctx, tx, session); err != nil {
			return err
		}
		if err := r.electInitialSessionPrimaryTx(ctx, tx, session); err != nil {
			return err
		}
	}

	if err := r.authorizeManualCreation(ctx, exec, "session", session.ID, session.TaskID); err != nil {
		return err
	}
	metadataJSON, err := json.Marshal(session.Metadata)
	if err != nil {
		return fmt.Errorf("failed to serialize agent session metadata: %w", err)
	}
	agentProfileSnapshotJSON, err := json.Marshal(session.AgentProfileSnapshot)
	if err != nil {
		return fmt.Errorf("failed to serialize agent profile snapshot: %w", err)
	}
	executorSnapshotJSON, err := json.Marshal(session.ExecutorSnapshot)
	if err != nil {
		return fmt.Errorf("failed to serialize executor snapshot: %w", err)
	}
	environmentSnapshotJSON, err := json.Marshal(session.EnvironmentSnapshot)
	if err != nil {
		return fmt.Errorf("failed to serialize environment snapshot: %w", err)
	}
	repositorySnapshotJSON, err := json.Marshal(session.RepositorySnapshot)
	if err != nil {
		return fmt.Errorf("failed to serialize repository snapshot: %w", err)
	}
	// agent_profile_id is NULL-able and stored as NULL when empty. No unique
	// index currently constrains (task_id, agent_profile_id) — see
	// ErrOfficeSessionRaceConflict's doc comment (errors.go). Per ADR 0005,
	// kanban and office share this column, and every row (kanban included)
	// carries a non-NULL value in practice — nothing here scopes NULL to
	// kanban specifically.
	var agentProfileID interface{}
	if session.AgentProfileID != "" {
		agentProfileID = session.AgentProfileID
	}
	_, err = exec.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_sessions (
			id, task_id, queue_incarnation_id, agent_profile_id, execution_profile_id, route_generation, route_state, route_reason, downstream_acp_session_id,
			executor_id, executor_profile_id, environment_id,
			repository_id, base_branch, base_commit_sha, workspace_path,
			agent_profile_snapshot, executor_snapshot, environment_snapshot, repository_snapshot,
			state, error_message, metadata, started_at, completed_at, updated_at,
			is_primary, review_status, is_passthrough, task_environment_id, name, executor_actor_user_id, admitted_execution_grade, admitted_execution_grade_known,
			state_layout
		) VALUES (
			?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?
		)
	`), session.ID, session.TaskID, session.QueueIncarnationID, agentProfileID,
		session.ExecutionProfileID, session.RouteGeneration, session.RouteState, session.RouteReason, session.DownstreamACPSessionID,
		session.ExecutorID, session.ExecutorProfileID, session.EnvironmentID, session.RepositoryID, session.BaseBranch, session.BaseCommitSHA, session.WorkspacePath,
		string(agentProfileSnapshotJSON), string(executorSnapshotJSON), string(environmentSnapshotJSON), string(repositorySnapshotJSON),
		string(session.State), session.ErrorMessage, string(metadataJSON),
		session.StartedAt, session.CompletedAt, session.UpdatedAt,
		dialect.BoolToInt(session.IsPrimary), session.ReviewStatus,
		dialect.BoolToInt(session.IsPassthrough), session.TaskEnvironmentID, session.Name, session.ExecutorActorUserID, session.AdmittedExecutionGrade, dialect.BoolToInt(session.AdmittedExecutionGradeKnown),
		stateLayoutInsertValue(session))

	if err != nil {
		return err
	}
	if err := r.captureUsageCollectionSessionTx(ctx, exec, session.TaskID, session.ID); err != nil {
		return err
	}
	return r.clearManualCreation(ctx, exec, "session", session.ID, session.TaskID)
}

// stateLayoutInsertValue writes an explicit empty value for every newly
// created session. SQL NULL is reserved for rows that predate the column and
// is produced only by migrations, never by the insert path.
func stateLayoutInsertValue(session *models.TaskSession) interface{} {
	if session == nil {
		return ""
	}
	return string(session.StateLayout)
}

// electInitialSessionPrimaryTx resolves an election-if-missing request under
// the caller's task lock and records the committed ownership on session. The
// insert therefore carries the final flag, and a caller never needs a second
// transaction to promote the row.
func (r *Repository) electInitialSessionPrimaryTx(ctx context.Context, tx *sqlx.Tx, session *models.TaskSession) error {
	if session == nil || !session.IsPrimary {
		return nil
	}
	var primaryCount int
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT COUNT(*) FROM task_sessions WHERE task_id = ? AND is_primary = 1
	`), session.TaskID).Scan(&primaryCount); err != nil {
		return fmt.Errorf("check task primary session before insertion: %w", err)
	}
	session.IsPrimary = primaryCount == 0
	return nil
}

// verifyTaskRunnerResolutionTx rejects a session built from a task snapshot
// that is older than the task-row lock it now holds. A runner switch and
// session creation therefore have one total order: the switch commits first
// and this check asks the caller to retry with the new runner, or this
// transaction inserts the session first and the switch is rejected by its
// mutability gate.
func (r *Repository) verifyTaskRunnerResolutionTx(ctx context.Context, tx *sqlx.Tx, session *models.TaskSession) error {
	if session == nil || !session.TaskRunnerResolvedFromTask {
		return nil
	}
	var metadataJSON string
	err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT metadata FROM tasks WHERE id = ?`), session.TaskID).Scan(&metadataJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: task %s no longer exists", models.ErrTaskRunnerChanged, session.TaskID)
	}
	if err != nil {
		return fmt.Errorf("verify task runner resolution: %w", err)
	}
	metadata := make(map[string]interface{})
	if strings.TrimSpace(metadataJSON) != "" && strings.TrimSpace(metadataJSON) != "{}" {
		if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
			return fmt.Errorf("verify task runner resolution metadata: %w", err)
		}
	}
	currentProfileID, _ := metadata[models.MetaKeyExecutorProfileID].(string)
	if currentProfileID != session.TaskRunnerProfileAtResolution || currentProfileID != session.ExecutorProfileID {
		return models.ErrTaskRunnerChanged
	}
	return nil
}

func (r *Repository) persistWorkflowSessionRouteTx(
	ctx context.Context,
	exec taskSessionExecutor,
	taskID, destinationID string,
	route *models.WorkflowSessionRoute,
) error {
	if route == nil {
		return nil
	}
	prepared := *route
	if prepared.DestinationID == "" {
		prepared.DestinationID = destinationID
	}
	if prepared.DestinationID != destinationID {
		return fmt.Errorf("workflow route destination does not match session")
	}
	if prepared.Phase == "" {
		prepared.Phase = "prepared"
	}
	var metadataJSON sql.NullString
	if err := exec.QueryRowContext(ctx, r.db.Rebind(`SELECT metadata FROM tasks WHERE id = ?`), taskID).Scan(&metadataJSON); err != nil {
		return err
	}
	if metadataJSON.Valid && metadataJSON.String != "" && metadataJSON.String != "null" {
		metadata := make(map[string]interface{})
		if err := json.Unmarshal([]byte(metadataJSON.String), &metadata); err != nil {
			return fmt.Errorf("decode previous workflow session route: %w", err)
		}
		if previous, ok := models.LoadWorkflowSessionRoute(metadata); ok {
			prepared.OwnerEpoch = previous.OwnerEpoch
		}
	}
	return r.setTaskMetadataKeyWithExecutor(ctx, exec, taskID, models.MetaKeyWorkflowSessionRoute, prepared, time.Now().UTC())
}

// setTaskMetadataKeyWithExecutor is SetTaskMetadataKey's tx-capable sibling,
// following the same shape as removeTaskMetadataKeyWithExecutor: every
// existing single-key metadata writer executes on the shared handle and
// none accepts a transaction, but a caller inside a serialized transaction
// (workflow session route persistence, the runner switch) needs its write to
// land only if that transaction commits. updatedAt is supplied by the
// caller, rather than sampled here, so the value written to the row and the
// value the caller carries forward (into a returned task or event) are the
// same instant rather than two independent clock reads either side of the
// write.
func (r *Repository) setTaskMetadataKeyWithExecutor(
	ctx context.Context,
	exec taskSessionExecutor,
	taskID, key string,
	value interface{},
	updatedAt time.Time,
) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}
	var query string
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `UPDATE tasks SET metadata = jsonb_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ARRAY[?]::text[], ?::jsonb, true)::text, updated_at = ? WHERE id = ?`
	} else {
		query = `UPDATE tasks SET metadata = json_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?, json(?)), updated_at = ? WHERE id = ?`
	}
	path := key
	if !dialect.IsPostgres(r.db.DriverName()) {
		path = jsonPath(key)
	}
	result, err := exec.ExecContext(ctx, r.db.Rebind(query), path, string(payload), updatedAt, taskID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("task not found: %s", taskID)
	}
	return nil
}

func (r *Repository) commitWorkflowSessionRouteTx(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID, sessionID string,
	route *models.WorkflowSessionRoute,
	now time.Time,
) error {
	if route == nil {
		return nil
	}
	var metadataJSON sql.NullString
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT metadata FROM tasks WHERE id = ?`), taskID).Scan(&metadataJSON); err != nil {
		return err
	}
	metadata := make(map[string]interface{})
	if metadataJSON.Valid && metadataJSON.String != "" && metadataJSON.String != "null" {
		if err := json.Unmarshal([]byte(metadataJSON.String), &metadata); err != nil {
			return fmt.Errorf("decode workflow session route: %w", err)
		}
	}
	recorded, ok := models.LoadWorkflowSessionRoute(metadata)
	if !ok || recorded.OperationID != route.OperationID || recorded.DestinationID != sessionID {
		return fmt.Errorf("workflow session route was superseded before promotion")
	}
	entryID, err := r.getLatestTaskStepTransitionIDTx(ctx, tx, taskID)
	if err != nil {
		return err
	}
	currentEntryIdentity := fmt.Sprintf("entry:%020d", entryID)
	if recorded.EntryIdentity == "" ||
		(entryID > 0 && recorded.EntryIdentity != currentEntryIdentity) ||
		(entryID == 0 && strings.HasPrefix(recorded.EntryIdentity, "entry:") && recorded.EntryIdentity != currentEntryIdentity) {
		return fmt.Errorf("workflow session route entry was superseded before promotion")
	}
	if recorded.OwnerEntryIDSet && recorded.OwnerEntryID != entryID {
		return fmt.Errorf("workflow session route owner entry was superseded before promotion")
	}
	committed := *route
	committed.DestinationID = sessionID
	committed.Phase = workflowSessionRoutePhaseCommitted
	committed.OwnerEntryID = entryID
	committed.OwnerEntryIDSet = true
	if recorded.Phase == workflowSessionRoutePhaseCommitted && recorded.OwnerEpoch > 0 {
		committed.OwnerEpoch = recorded.OwnerEpoch
		committed.OwnerEntryID = recorded.OwnerEntryID
		committed.OwnerEntryIDSet = recorded.OwnerEntryIDSet
	} else {
		committed.OwnerEpoch = recorded.OwnerEpoch + 1
		if committed.OwnerEpoch == 0 {
			return fmt.Errorf("workflow session owner epoch overflowed")
		}
	}
	return r.setTaskMetadataKeyWithExecutor(ctx, tx, taskID, models.MetaKeyWorkflowSessionRoute, committed, now)
}

// A separately opened tab does not consume the task's initial profile or runtime seed.
func (r *Repository) workflowSessionCountTx(ctx context.Context, tx *sqlx.Tx, taskID string) (int, error) {
	marker := dialect.JSONExtract(r.db.DriverName(), "metadata", models.SessionMetaKeyAdHoc)
	query := "SELECT COUNT(*) FROM task_sessions WHERE task_id = ? AND COALESCE(CAST(" + marker + " AS TEXT),'') NOT IN ('1','true')"
	var count int
	err := tx.QueryRowContext(ctx, r.db.Rebind(query), taskID).Scan(&count)
	return count, err
}

// prepareWorkflowInitialSessionTx elects the first task session and records
// its immutable workflow-routing snapshot in the same transaction as the
// session insert. Later callers cannot replace the snapshot or leave a stale
// origin marker on a session created after the first one.
func (r *Repository) prepareWorkflowInitialSessionTx(ctx context.Context, tx *sqlx.Tx, session *models.TaskSession) error {
	if session.IsAdHoc() {
		delete(session.Metadata, models.SessionMetaKeyOrigin)
		return nil
	}
	sessionCount, err := r.workflowSessionCountTx(ctx, tx, session.TaskID)
	if err != nil {
		return fmt.Errorf("check task sessions before workflow snapshot: %w", err)
	}
	if sessionCount == 0 {
		if session.Metadata == nil {
			session.Metadata = make(map[string]interface{})
		}
		session.Metadata[models.SessionMetaKeyOrigin] = models.SessionOriginTaskInitial
		created, err := r.setTaskMetadataKeyIfAbsentWithoutTimestampWithExecutor(ctx, tx, session.TaskID, models.MetaKeyWorkflowInitialSession, models.WorkflowInitialSessionSnapshot{
			SessionID:      session.ID,
			AgentProfileID: session.AgentProfileID,
		})
		if err != nil || !created {
			return err
		}
		return r.awaitWorkflowInitialAgentTx(ctx, tx, session.TaskID)
	}
	if models.IsOriginalTaskSession(session.Metadata) {
		delete(session.Metadata, models.SessionMetaKeyOrigin)
	}
	return nil
}

func (r *Repository) setTaskMetadataKeyIfAbsentWithoutTimestampWithExecutor(ctx context.Context, exec taskSessionExecutor, taskID, key string, value interface{}) (bool, error) {
	return r.setTaskMetadataKeyIfAbsentWithExecutorOptions(ctx, exec, taskID, key, value, false)
}

func (r *Repository) setTaskMetadataKeyIfAbsentWithExecutorOptions(ctx context.Context, exec taskSessionExecutor, taskID, key string, value interface{}, updateTaskTimestamp bool) (bool, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	args := []interface{}{}
	var query string
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `UPDATE tasks
			SET metadata = jsonb_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ARRAY[?]::text[], ?::jsonb, true)::text`
		if updateTaskTimestamp {
			query += `, updated_at = ?`
		}
		query += ` WHERE id = ? AND jsonb_extract_path(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ?) IS NULL`
	} else {
		query = `UPDATE tasks
			SET metadata = json_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?, json(?))`
		if updateTaskTimestamp {
			query += `, updated_at = ?`
		}
		query += ` WHERE id = ? AND json_type(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) IS NULL`
	}
	path := key
	if !dialect.IsPostgres(r.db.DriverName()) {
		path = jsonPath(key)
	}
	args = append(args, path, string(payload))
	if updateTaskTimestamp {
		args = append(args, time.Now().UTC())
	}
	args = append(args, taskID, path)
	result, err := exec.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

// unmarshalSessionJSON deserializes a JSON string into dest, skipping empty/placeholder values.
func unmarshalSessionJSON(jsonStr string, dest interface{}, fieldDesc string) error {
	if jsonStr == "" || jsonStr == "{}" {
		return nil
	}
	if err := json.Unmarshal([]byte(jsonStr), dest); err != nil {
		return fmt.Errorf("failed to deserialize %s: %w", fieldDesc, err)
	}
	return nil
}

func (r *Repository) scanTaskSession(ctx context.Context, row *sql.Row, noRowsErr string) (*models.TaskSession, error) {
	session := &models.TaskSession{}
	var state string
	var metadataJSON string
	var agentProfileSnapshotJSON string
	var executorSnapshotJSON string
	var environmentSnapshotJSON string
	var repositorySnapshotJSON string
	var completedAt sql.NullTime
	var isPrimary int
	var isPassthrough int
	var reviewStatus sql.NullString
	// agent_profile_id is nullable (kanban / quick-chat rows store NULL); decode
	// via NullString so the empty case maps to "" on the model.
	var agentProfileID sql.NullString
	var name sql.NullString
	var lastReadMessageID sql.NullString
	var copilotManagedPluginsWarningAt sql.NullTime
	var stateLayout sql.NullString
	var executorProfileName string

	err := row.Scan(
		&session.ID, &session.TaskID, &session.QueueIncarnationID,
		&session.AgentExecutionID, &session.ContainerID, &session.ExecutionRuntime, &agentProfileID,
		&session.ExecutionProfileID, &session.RouteGeneration, &session.RouteState, &session.RouteReason, &session.DownstreamACPSessionID, &stateLayout,
		&session.ExecutorID, &session.ExecutorProfileID, &executorProfileName, &session.EnvironmentID,
		&session.RepositoryID, &session.BaseBranch, &session.BaseCommitSHA, &session.WorkspacePath,
		&session.AgentWorkspacePath,
		&agentProfileSnapshotJSON, &executorSnapshotJSON, &environmentSnapshotJSON, &repositorySnapshotJSON,
		&state, &session.ErrorMessage, &metadataJSON, &session.StartedAt, &completedAt, &session.UpdatedAt,
		&isPrimary, &reviewStatus, &isPassthrough, &session.TaskEnvironmentID, &name, &lastReadMessageID,
		&copilotManagedPluginsWarningAt,
		&session.CostSubcents, &session.TokensIn, &session.TokensCachedIn, &session.TokensOut, &session.ExecutorActorUserID, &session.AdmittedExecutionGrade, &session.AdmittedExecutionGradeKnown,
	)

	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: %s", models.ErrTaskSessionNotFound, noRowsErr)
	}
	if err != nil {
		return nil, err
	}

	session.State = models.TaskSessionState(state)
	session.IsPrimary = isPrimary == 1
	session.IsPassthrough = isPassthrough == 1
	if stateLayout.Valid {
		session.StateLayout = models.TaskSessionStateLayout(stateLayout.String)
		session.StateLayoutKnown = true
	}
	if reviewStatus.Valid {
		session.ReviewStatus = models.ReviewStatus(reviewStatus.String)
	}
	if agentProfileID.Valid {
		session.AgentProfileID = agentProfileID.String
	}
	if name.Valid {
		session.Name = name.String
	}
	if lastReadMessageID.Valid {
		session.LastReadMessageID = lastReadMessageID.String
	}
	if copilotManagedPluginsWarningAt.Valid {
		session.CopilotManagedPluginsWarningAt = &copilotManagedPluginsWarningAt.Time
	}
	if completedAt.Valid {
		session.CompletedAt = &completedAt.Time
	}
	if err := unmarshalSessionJSON(metadataJSON, &session.Metadata, "agent session metadata"); err != nil {
		return nil, err
	}
	if err := unmarshalSessionJSON(agentProfileSnapshotJSON, &session.AgentProfileSnapshot, "agent profile snapshot"); err != nil {
		return nil, err
	}
	if err := unmarshalSessionJSON(executorSnapshotJSON, &session.ExecutorSnapshot, "executor snapshot"); err != nil {
		return nil, err
	}
	if err := unmarshalSessionJSON(environmentSnapshotJSON, &session.EnvironmentSnapshot, "environment snapshot"); err != nil {
		return nil, err
	}
	if err := unmarshalSessionJSON(repositorySnapshotJSON, &session.RepositorySnapshot, "repository snapshot"); err != nil {
		return nil, err
	}
	setSessionExecutorProfileName(session, executorProfileName)

	worktrees, err := r.ListTaskSessionWorktrees(ctx, session.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to load session worktrees: %w", err)
	}
	session.Worktrees = worktrees
	if err := r.hydrateDynamicRoutePolicy(ctx, session); err != nil {
		return nil, err
	}

	return session, nil
}

// hydrateDynamicRoutePolicy projects the durable route decision into session
// responses. The route row remains the source of truth, so this projection
// survives a backend restart without adding a second mutable policy store to
// task_sessions.
func (r *Repository) hydrateDynamicRoutePolicy(ctx context.Context, session *models.TaskSession) error {
	if session == nil || session.RouteGeneration <= 0 {
		return nil
	}
	var policyStateJSON string
	err := r.ro.QueryRowxContext(ctx, r.ro.Rebind(
		`SELECT policy_state_json FROM dynamic_route_states WHERE session_id = ?`,
	), session.ID).Scan(&policyStateJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to load dynamic route policy projection: %w", err)
	}
	var projection struct {
		FailureCode      string     `json:"failure_code"`
		FailureClass     string     `json:"failure_class"`
		CatalogueVersion string     `json:"catalogue_version"`
		RetryOrdinal     int64      `json:"retry_ordinal"`
		Deadline         *time.Time `json:"deadline"`
		PendingOutcome   string     `json:"pending_outcome"`
	}
	if policyStateJSON == "" {
		return nil
	}
	if err := json.Unmarshal([]byte(policyStateJSON), &projection); err != nil {
		return fmt.Errorf("failed to decode dynamic route policy projection: %w", err)
	}
	session.RouteErrorCode = projection.FailureCode
	session.RouteErrorClass = projection.FailureClass
	session.RouteCatalogueVersion = projection.CatalogueVersion
	session.RouteRetryOrdinal = projection.RetryOrdinal
	session.RouteDeadline = projection.Deadline
	session.RoutePendingOutcome = projection.PendingOutcome
	return nil
}

// GetTaskSession retrieves an agent session by ID
func (r *Repository) GetTaskSession(ctx context.Context, id string) (*models.TaskSession, error) {
	row := r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+taskSessionSelectCols+` `+taskSessionFromClause+` WHERE ts.id = ?`,
	), id)
	return r.scanTaskSession(ctx, row, fmt.Sprintf("agent session not found: %s", id))
}

// ClaimPromptableTaskSessionIfActive atomically claims a ready session for a
// prompt while its task is still active. It intentionally performs no agent
// I/O; callers dispatch only after this bounded database claim commits.
func (r *Repository) ClaimPromptableTaskSessionIfActive(ctx context.Context, id string) (models.PromptableTaskSessionClaim, error) {
	return r.claimPromptableTaskSessionIfActive(ctx, id, "", "")
}

func (r *Repository) ClaimPromptableTaskSessionIfActiveForIdentity(
	ctx context.Context,
	taskID, id, incarnationID string,
) (models.PromptableTaskSessionClaim, error) {
	if taskID == "" || id == "" || incarnationID == "" {
		return models.PromptableTaskSessionClaim{Status: models.PromptableTaskSessionInactive}, nil
	}
	return r.claimPromptableTaskSessionIfActive(ctx, id, taskID, incarnationID)
}

func (r *Repository) claimPromptableTaskSessionIfActive(
	ctx context.Context,
	id, taskID, incarnationID string,
) (models.PromptableTaskSessionClaim, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return models.PromptableTaskSessionClaim{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockSessionTaskTx(ctx, tx, id); err != nil {
		return models.PromptableTaskSessionClaim{}, err
	}

	var state models.TaskSessionState
	var active bool
	err = tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT ts.state, t.archived_at IS NULL
		FROM task_sessions ts JOIN tasks t ON t.id = ts.task_id
		WHERE ts.id = ?
		  AND (? = '' OR ts.task_id = ?)
		  AND (? = '' OR ts.queue_incarnation_id = ?)
	`), id, taskID, taskID, incarnationID, incarnationID).Scan(&state, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return models.PromptableTaskSessionClaim{Status: models.PromptableTaskSessionInactive}, nil
	}
	if err != nil {
		return models.PromptableTaskSessionClaim{}, err
	}
	if !active {
		return models.PromptableTaskSessionClaim{Status: models.PromptableTaskSessionInactive}, nil
	}
	if !isPromptableSessionState(state) {
		return models.PromptableTaskSessionClaim{Status: models.PromptableTaskSessionBusy}, nil
	}

	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_sessions SET state = ?, completed_at = NULL, updated_at = ?
		WHERE id = ? AND state = ?
		  AND (? = '' OR task_id = ?)
		  AND (? = '' OR queue_incarnation_id = ?)
		  AND EXISTS (SELECT 1 FROM tasks WHERE tasks.id = task_sessions.task_id AND tasks.archived_at IS NULL)
	`), models.TaskSessionStateRunning, time.Now().UTC(), id, state,
		taskID, taskID, incarnationID, incarnationID)
	if err != nil {
		return models.PromptableTaskSessionClaim{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return models.PromptableTaskSessionClaim{}, err
	}
	if changed == 0 {
		claim, err := r.classifyPromptableTaskSessionClaimForIdentity(ctx, tx, id, taskID, incarnationID)
		if err != nil {
			return models.PromptableTaskSessionClaim{}, err
		}
		if err := tx.Commit(); err != nil {
			return models.PromptableTaskSessionClaim{}, err
		}
		return claim, nil
	}
	if err := r.recordWorkflowInitialAgentTx(ctx, tx, id); err != nil {
		return models.PromptableTaskSessionClaim{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.PromptableTaskSessionClaim{}, err
	}
	return models.PromptableTaskSessionClaim{
		Status: models.PromptableTaskSessionClaimed, PreviousState: state,
	}, nil
}

// classifyPromptableTaskSessionClaim distinguishes a concurrent session-state
// transition from task/session removal after a guarded claim updates no rows.
// It must run in the claim transaction so the result describes the same
// ownership window as the failed UPDATE.
func (r *Repository) classifyPromptableTaskSessionClaim(
	ctx context.Context,
	tx *sqlx.Tx,
	id string,
) (models.PromptableTaskSessionClaim, error) {
	return r.classifyPromptableTaskSessionClaimForIdentity(ctx, tx, id, "", "")
}

func (r *Repository) classifyPromptableTaskSessionClaimForIdentity(
	ctx context.Context,
	tx *sqlx.Tx,
	id, taskID, incarnationID string,
) (models.PromptableTaskSessionClaim, error) {
	var state models.TaskSessionState
	var active bool
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT ts.state, t.archived_at IS NULL
		FROM task_sessions ts JOIN tasks t ON t.id = ts.task_id
		WHERE ts.id = ?
		  AND (? = '' OR ts.task_id = ?)
		  AND (? = '' OR ts.queue_incarnation_id = ?)
	`), id, taskID, taskID, incarnationID, incarnationID).Scan(&state, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return models.PromptableTaskSessionClaim{Status: models.PromptableTaskSessionInactive}, nil
	}
	if err != nil {
		return models.PromptableTaskSessionClaim{}, err
	}
	if !active {
		return models.PromptableTaskSessionClaim{Status: models.PromptableTaskSessionInactive}, nil
	}
	return models.PromptableTaskSessionClaim{Status: models.PromptableTaskSessionBusy}, nil
}

func isPromptableSessionState(state models.TaskSessionState) bool {
	return state == models.TaskSessionStateWaitingForInput ||
		state == models.TaskSessionStateIdle ||
		state == models.TaskSessionStateCompleted
}

// GetTaskSessionByTaskID retrieves the most recent agent session for a task
func (r *Repository) GetTaskSessionByTaskID(ctx context.Context, taskID string) (*models.TaskSession, error) {
	row := r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+taskSessionSelectCols+` `+taskSessionFromClause+` WHERE ts.task_id = ? ORDER BY ts.started_at DESC LIMIT 1`,
	), taskID)
	return r.scanTaskSession(ctx, row, fmt.Sprintf("agent session not found for task: %s", taskID))
}

// GetActiveTaskSessionByTaskID retrieves the active (running/waiting) agent session for a task
func (r *Repository) GetActiveTaskSessionByTaskID(ctx context.Context, taskID string) (*models.TaskSession, error) {
	row := r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+taskSessionSelectCols+` `+taskSessionFromClause+`
		 WHERE ts.task_id = ? AND ts.state IN ('CREATED', 'STARTING', 'RUNNING', 'WAITING_FOR_INPUT')
		 ORDER BY ts.started_at DESC LIMIT 1`,
	), taskID)
	return r.scanTaskSession(ctx, row, fmt.Sprintf("no active agent session for task: %s", taskID))
}

// GetTaskSessionByTaskAndAgent retrieves the office task session for the given
// (task_id, agent_profile_id) pair. This pair is NOT unique at the schema
// level — the office creation guard (CreateOfficeTaskSession) constrains it
// only at the moment of insert, so legacy duplicate-pair data and rows
// created outside that guard can still leave multiple rows for the same
// pair. The ORDER BY therefore prefers a live row over a terminal one
// regardless of which is newer — a terminal row created after a live row
// (e.g. a stale duplicate resolving while the real session is still running)
// must not shadow the live one — then falls back to started_at DESC, then id
// DESC as a total tiebreak. Returns nil, nil when no session exists for the
// pair.
func (r *Repository) GetTaskSessionByTaskAndAgent(ctx context.Context, taskID, agentInstanceID string) (*models.TaskSession, error) {
	if taskID == "" || agentInstanceID == "" {
		return nil, nil
	}
	row := r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+taskSessionSelectCols+` `+taskSessionFromClause+`
		 WHERE ts.task_id = ? AND ts.agent_profile_id = ?
		 ORDER BY
		   CASE WHEN ts.state IN ('COMPLETED', 'FAILED', 'CANCELLED') THEN 1 ELSE 0 END,
		   ts.started_at DESC,
		   ts.id DESC
		 LIMIT 1`,
	), taskID, agentInstanceID)
	session, err := r.scanTaskSession(ctx, row, "task_sessions: no matching row")
	if errors.Is(err, models.ErrTaskSessionNotFound) {
		return nil, nil
	}
	return session, err
}

// ListNonTerminalSessionsByAgentInstance returns every office task_session row
// for the given agent_profile_id whose state is NOT terminal
// (CREATED / STARTING / RUNNING / IDLE / WAITING_FOR_INPUT). Used by the
// agent-instance deletion cascade in office, which must terminate all of an
// agent's live sessions across every task.
func (r *Repository) ListNonTerminalSessionsByAgentInstance(ctx context.Context, agentInstanceID string) ([]*models.TaskSession, error) {
	if agentInstanceID == "" {
		return nil, nil
	}
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(
		`SELECT `+taskSessionSelectCols+` `+taskSessionFromClause+`
		 WHERE ts.agent_profile_id = ?
		   AND ts.state IN ('CREATED', 'STARTING', 'RUNNING', 'IDLE', 'WAITING_FOR_INPUT')`,
	), agentInstanceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return r.scanTaskSessions(ctx, rows)
}

// UpdateTaskSession updates an existing agent session.
// Note: metadata is NOT updated here to prevent clobbering concurrent writes
// from UpdateSessionMetadata callers (e.g. setSessionPlanMode, persistPrepareResult).
// Use UpdateSessionMetadata for metadata changes.
func (r *Repository) UpdateTaskSession(ctx context.Context, session *models.TaskSession) error {
	session.UpdatedAt = time.Now().UTC()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.updateTaskSession(ctx, tx, session); err != nil {
		return err
	}
	return tx.Commit()
}

// UpdateTaskSessionIfCurrentState persists a full session row only while the
// stored state still matches expected. Runtime launch/resume paths use this to
// retain their non-state fields without reviving a concurrently cancelled
// session from a stale snapshot.
func (r *Repository) UpdateTaskSessionIfCurrentState(
	ctx context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
) (bool, error) {
	session.UpdatedAt = time.Now().UTC()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	changed, err := r.updateTaskSessionWithStateGuard(ctx, tx, session, &expected)
	if err != nil || !changed {
		return changed, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// UpdateTaskSessionWorkspaceBindingIfCurrentAttempt writes only the effective
// environment binding while the resume lifecycle state and, when present, the
// agent startup attempt still belong to the caller.
func (r *Repository) UpdateTaskSessionWorkspaceBindingIfCurrentAttempt(
	ctx context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
	attemptID string,
) (bool, time.Time, error) {
	if session == nil || session.ID == "" || session.TaskID == "" {
		return false, time.Time{}, nil
	}
	updatedAt := r.nowUTC()
	query := `UPDATE task_sessions
		SET task_environment_id = ?, workspace_path = ?, updated_at = ?
		WHERE id = ? AND task_id = ? AND state = ?`
	args := []interface{}{
		session.TaskEnvironmentID,
		session.WorkspacePath,
		updatedAt,
		session.ID,
		session.TaskID,
		expected,
	}
	if attemptID != "" {
		query += " AND " + startAttemptIDPredicate(r.db.DriverName())
		args = append(args, attemptID)
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, time.Time{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.ensureTaskSessionEnvironmentAvailableTx(ctx, tx, session.ID, session.TaskEnvironmentID); err != nil {
		return false, time.Time{}, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, time.Time{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, time.Time{}, err
	}
	if rows != 1 {
		return false, time.Time{}, nil
	}
	if err := tx.Commit(); err != nil {
		return false, time.Time{}, err
	}
	session.UpdatedAt = updatedAt
	return true, updatedAt, nil
}

// UpdateTaskSessionResumeStateIfCurrentAttempt changes resume state and the
// optional credential snapshot only while the captured startup attempt owns
// STARTING. It preserves unrelated metadata in the same guarded statement.
func (r *Repository) UpdateTaskSessionResumeStateIfCurrentAttempt(
	ctx context.Context,
	taskID, sessionID, attemptID string,
	expected, next models.TaskSessionState,
	errorMessage string,
	updateState bool,
	restoreCredentialSnapshot, credentialSnapshotPresent bool,
	credentialSnapshot interface{},
) (bool, time.Time, error) {
	if taskID == "" || sessionID == "" || attemptID == "" {
		return false, time.Time{}, nil
	}
	var snapshotJSON string
	if restoreCredentialSnapshot && credentialSnapshotPresent {
		payload, err := json.Marshal(credentialSnapshot)
		if err != nil {
			return false, time.Time{}, fmt.Errorf("serialize Git credential snapshot: %w", err)
		}
		snapshotJSON = string(payload)
	}

	guardState := models.TaskSessionStateCreated
	if updateState {
		guardState = next
	}
	writer, runtimeTx, guardErr := r.managedSessionStateWriter(ctx, sessionID, guardState)
	if guardErr != nil {
		return false, time.Time{}, guardErr
	}
	if runtimeTx != nil {
		defer func() { _ = runtimeTx.Rollback() }()
	}
	now := r.nowUTC()
	updates := make([]string, 0, 5)
	args := make([]interface{}, 0, 10)
	if updateState {
		updates = append(updates, `state = ?`, `error_message = ?`, `completed_at = ?`)
		args = append(args, string(next), errorMessage, completedAtForTaskSessionState(next, now))
	}
	if restoreCredentialSnapshot {
		update, updateArgs := resumeCredentialSnapshotRestoreUpdate(
			r.db.DriverName(), credentialSnapshotPresent, snapshotJSON,
		)
		updates = append(updates, update)
		args = append(args, updateArgs...)
	}
	updates = append(updates, `updated_at = ?`)
	args = append(args, now, sessionID, taskID, string(expected), attemptID)
	query := `UPDATE task_sessions SET ` + strings.Join(updates, `, `) +
		` WHERE id = ? AND task_id = ? AND state = ? AND ` + startAttemptIDPredicate(r.db.DriverName())
	result, err := writer.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, time.Time{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, time.Time{}, err
	}
	if err := r.commitSessionStateWrite(ctx, runtimeTx, sessionID, guardState, rows > 0); err != nil {
		return false, time.Time{}, err
	}
	return rows == 1, now, nil
}

func resumeCredentialSnapshotRestoreUpdate(
	driverName string,
	present bool,
	snapshotJSON string,
) (string, []interface{}) {
	switch {
	case dialect.IsPostgres(driverName) && present:
		return `metadata = jsonb_set(` + postgresMetadataObject + `, ARRAY[?]::text[], ?::jsonb, true)::text`,
			[]interface{}{models.SessionMetaKeyGitCredentialSnapshot, snapshotJSON}
	case dialect.IsPostgres(driverName):
		return `metadata = (` + postgresMetadataObject + ` #- ARRAY[?]::text[])::text`,
			[]interface{}{models.SessionMetaKeyGitCredentialSnapshot}
	case present:
		return `metadata = json_set(` + sqliteMetadataObject + `, ?, json(?))`,
			[]interface{}{"$." + models.SessionMetaKeyGitCredentialSnapshot, snapshotJSON}
	default:
		return `metadata = json_remove(` + sqliteMetadataObject + `, ?)`,
			[]interface{}{"$." + models.SessionMetaKeyGitCredentialSnapshot}
	}
}

// UpdateTaskSessionIfCurrentStateWithStartAttempt persists STARTING and its
// process-attempt identity atomically. A later turn may advance updated_at
// before asynchronous startup reports a failure, so bootstrap ownership must
// not depend on that activity timestamp.
func (r *Repository) UpdateTaskSessionIfCurrentStateWithStartAttempt(
	ctx context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
	attemptID string,
) (bool, error) {
	return r.UpdateTaskSessionIfCurrentStateForLaunch(ctx, session, expected, attemptID)
}

// UpdateTaskSessionIfCurrentStateForLaunch atomically persists launch state,
// its optional startup attempt, and the parking stamp observed by the launch.
// A newer park for this session prevents the stale launch from committing.
func (r *Repository) UpdateTaskSessionIfCurrentStateForLaunch(
	ctx context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
	attemptID string,
) (bool, error) {
	if session == nil {
		return false, fmt.Errorf("session is required for launch state update")
	}
	var payload string
	if attemptID != "" {
		encoded, err := json.Marshal(attemptID)
		if err != nil {
			return false, fmt.Errorf("serialize start attempt identity: %w", err)
		}
		payload = string(encoded)
	}
	session.UpdatedAt = r.nowUTC()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	expectedParkingStamp := models.WorkflowParkingSourceStamp(session)
	changed, err := r.updateTaskSessionWithSnapshotGuard(
		ctx, tx, session, &expected, nil, &expectedParkingStamp,
	)
	if err != nil || !changed {
		return changed, err
	}
	if attemptID != "" {
		result, err := tx.ExecContext(
			ctx,
			r.db.Rebind(metadataKeyUpdateQuery("task_sessions", r.db.DriverName())),
			metadataKeyUpdateArgs(
				r.db.DriverName(),
				models.SessionMetaKeyAgentStartAttemptID,
				payload,
				session.UpdatedAt,
				session.ID,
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
			return false, fmt.Errorf("agent session not found: %s", session.ID)
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	if attemptID != "" {
		if session.Metadata == nil {
			session.Metadata = make(map[string]interface{})
		}
		session.Metadata[models.SessionMetaKeyAgentStartAttemptID] = attemptID
	}
	return true, nil
}

// UpdateTaskSessionAgentStartAttemptIfCurrentStateForLaunch stores only the
// process-attempt identity while the session state and parking stamp still
// match the launch snapshot. The launch request can carry a newly allocated
// environment ID before its task_environments row exists, so this ownership
// claim must not persist the rest of the in-memory session.
func (r *Repository) UpdateTaskSessionAgentStartAttemptIfCurrentStateForLaunch(
	ctx context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
	attemptID string,
) (bool, error) {
	if session == nil {
		return false, fmt.Errorf("session is required for start attempt claim")
	}
	if attemptID == "" {
		return false, fmt.Errorf("start attempt identity is required")
	}
	payload, err := json.Marshal(attemptID)
	if err != nil {
		return false, fmt.Errorf("serialize start attempt identity: %w", err)
	}

	sourceSessionID := "COALESCE(json_extract(" + sqliteMetadataObject + ", '$.workflow_parking.source_session_id'), '')"
	parkingStamp := "COALESCE(json_extract(" + sqliteMetadataObject + ", '$.workflow_parking.stamp'), '')"
	if dialect.IsPostgres(r.db.DriverName()) {
		sourceSessionID = "COALESCE(jsonb_extract_path_text(" + postgresMetadataObject + ", 'workflow_parking', 'source_session_id'), '')"
		parkingStamp = "COALESCE(jsonb_extract_path_text(" + postgresMetadataObject + ", 'workflow_parking', 'stamp'), '')"
	}
	query := metadataKeyUpdateQuery("task_sessions", r.db.DriverName()) +
		" AND state = ? AND NOT (" + sourceSessionID + " = ? AND " + parkingStamp + " != ?)"
	now := r.nowUTC()
	args := metadataKeyUpdateArgs(
		r.db.DriverName(), models.SessionMetaKeyAgentStartAttemptID, string(payload), now, session.ID,
	)
	args = append(args, string(expected), session.ID, models.WorkflowParkingSourceStamp(session))
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if rows == 0 {
		return false, nil
	}
	if session.Metadata == nil {
		session.Metadata = make(map[string]interface{})
	}
	session.Metadata[models.SessionMetaKeyAgentStartAttemptID] = attemptID
	session.UpdatedAt = now
	return true, nil
}

// PinTaskSessionStateLayoutIfCurrentAttempt records the native state layout
// before the process may create that state. The write is fenced on the launch
// state, start attempt, session incarnation, and environment binding so a
// replacement launch or a deleted session cannot overwrite the pin from a
// stale snapshot. Repeating the same pin is success.
func (r *Repository) PinTaskSessionStateLayoutIfCurrentAttempt(
	ctx context.Context,
	pin models.TaskSessionStateLayoutPin,
) (bool, error) {
	if pin.SessionID == "" {
		return false, fmt.Errorf("session is required for state layout pin")
	}
	if !pin.Layout.Valid() {
		return false, fmt.Errorf("invalid state layout %q", pin.Layout)
	}
	query, args := r.stateLayoutPinStatement(pin, r.nowUTC())
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, fmt.Errorf("pin task session state layout: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if rows == 1 {
		return true, nil
	}
	return r.stateLayoutPinAfterMiss(ctx, pin)
}

func (r *Repository) stateLayoutPinStatement(
	pin models.TaskSessionStateLayoutPin,
	now time.Time,
) (string, []interface{}) {
	query := `UPDATE task_sessions
		SET state_layout = ?, updated_at = ?
		WHERE id = ?
		  AND (state_layout IS NULL OR state_layout = '' OR state_layout = ?)
		  AND state = ?`
	args := []interface{}{string(pin.Layout), now, pin.SessionID, string(pin.Layout), string(pin.ExpectedState)}
	if pin.EnvironmentID != "" {
		query += " AND task_environment_id = ?"
		args = append(args, pin.EnvironmentID)
	}
	if pin.IncarnationID != "" {
		query += " AND queue_incarnation_id = ?"
		args = append(args, pin.IncarnationID)
	}
	if pin.StartAttemptID != "" {
		query += " AND COALESCE(" + sessionMetadataText(r.db.DriverName(), models.SessionMetaKeyAgentStartAttemptID) + ", '') = ?"
		args = append(args, pin.StartAttemptID)
	}
	return query, args
}

func (r *Repository) stateLayoutPinAfterMiss(
	ctx context.Context,
	pin models.TaskSessionStateLayoutPin,
) (bool, error) {
	var stored sql.NullString
	var state, environmentID, incarnationID, attemptID string
	attemptExpr := "COALESCE(" + sessionMetadataText(r.db.DriverName(), models.SessionMetaKeyAgentStartAttemptID) + ", '')"
	err := r.db.QueryRowContext(ctx, r.db.Rebind(`
		SELECT state_layout, state, COALESCE(task_environment_id, ''), queue_incarnation_id, `+attemptExpr+`
		FROM task_sessions WHERE id = ?
	`), pin.SessionID).Scan(&stored, &state, &environmentID, &incarnationID, &attemptID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("%w: %s", models.ErrTaskSessionNotFound, pin.SessionID)
	}
	if err != nil {
		return false, fmt.Errorf("read task session state layout: %w", err)
	}
	if stored.Valid && stored.String != "" && stored.String != string(pin.Layout) {
		return false, fmt.Errorf("%w: session %s already pinned %q", models.ErrTaskSessionStateLayoutConflict, pin.SessionID, stored.String)
	}
	if state != string(pin.ExpectedState) ||
		(pin.EnvironmentID != "" && environmentID != pin.EnvironmentID) ||
		(pin.IncarnationID != "" && incarnationID != pin.IncarnationID) ||
		(pin.StartAttemptID != "" && attemptID != pin.StartAttemptID) {
		return false, fmt.Errorf("%w: session %s pin no longer owns its launch", models.ErrTaskSessionStateLayoutStale, pin.SessionID)
	}
	return true, nil
}

// sessionMetadataText returns the dialect expression that extracts a metadata
// string value. Callers compare it against an expected launch identity.
func sessionMetadataText(driver, key string) string {
	if dialect.IsPostgres(driver) {
		return "jsonb_extract_path_text(" + postgresMetadataObject + ", '" + key + "')"
	}
	return "json_extract(" + sqliteMetadataObject + ", '$." + key + "')"
}

// UpdateTaskSessionIfCurrentSnapshot restores a full session snapshot only
// while both its lifecycle state and row revision still match the captured
// owner. The metadata write shares the same transaction as the row CAS.
func (r *Repository) UpdateTaskSessionIfCurrentSnapshot(
	ctx context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
	expectedUpdatedAt time.Time,
	metadata map[string]interface{},
) (bool, error) {
	if expectedUpdatedAt.IsZero() {
		return false, nil
	}
	metadataJSON, err := marshalSessionMetadata(metadata)
	if err != nil {
		return false, err
	}
	session.UpdatedAt = time.Now().UTC()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	changed, err := r.updateTaskSessionWithRevisionGuard(ctx, tx, session, expected, expectedUpdatedAt)
	if err != nil || !changed {
		return changed, err
	}
	if err := r.updateSessionMetadataJSON(ctx, tx, session.ID, metadataJSON, session.UpdatedAt); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// UpdateTaskSessionIfCurrentStateRemovingMetadataKeys persists a full session
// row and removes provider-owned metadata atomically while the stored state
// still matches expected. JSON removal preserves unrelated concurrent keys.
func (r *Repository) UpdateTaskSessionIfCurrentStateRemovingMetadataKeys(
	ctx context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
	keys []string,
) (bool, error) {
	session.UpdatedAt = time.Now().UTC()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	changed, err := r.updateTaskSessionWithStateGuard(ctx, tx, session, &expected)
	if err != nil || !changed {
		return changed, err
	}
	if err := r.removeSessionMetadataKeys(ctx, tx, session.ID, keys, session.UpdatedAt); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (r *Repository) removeSessionMetadataKeys(
	ctx context.Context,
	exec taskSessionExecutor,
	sessionID string,
	keys []string,
	updatedAt time.Time,
) error {
	if len(keys) == 0 {
		return nil
	}
	driver := r.db.DriverName()
	var query string
	args := make([]interface{}, 0, len(keys)+2)
	if dialect.IsPostgres(driver) {
		expr := "(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END)"
		for range keys {
			expr = fmt.Sprintf("(%s #- ARRAY[?]::text[])", expr)
		}
		for _, key := range keys {
			args = append(args, key)
		}
		query = fmt.Sprintf("UPDATE task_sessions SET metadata = %s::text, updated_at = ? WHERE id = ?", expr)
	} else {
		paths := make([]string, len(keys))
		for i, key := range keys {
			paths[i] = "?"
			args = append(args, "$."+key)
		}
		query = fmt.Sprintf(
			"UPDATE task_sessions SET metadata = json_remove(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, %s), updated_at = ? WHERE id = ?",
			strings.Join(paths, ", "),
		)
	}
	args = append(args, updatedAt, sessionID)
	result, err := exec.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("agent session not found: %s", sessionID)
	}
	return nil
}

// UpdateTaskSessionWithMetadata updates the session row and metadata column in
// one transaction so callers cannot observe a partially-applied update.
func (r *Repository) UpdateTaskSessionWithMetadata(
	ctx context.Context,
	session *models.TaskSession,
	metadata map[string]interface{},
) error {
	session.UpdatedAt = time.Now().UTC()
	metadataJSON, err := marshalSessionMetadata(metadata)
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.updateTaskSession(ctx, tx, session); err != nil {
		return err
	}
	if err := r.updateSessionMetadataJSON(ctx, tx, session.ID, metadataJSON, session.UpdatedAt); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) updateTaskSession(
	ctx context.Context,
	exec taskSessionExecutor,
	session *models.TaskSession,
) error {
	changed, err := r.updateTaskSessionWithStateGuard(ctx, exec, session, nil)
	if err != nil {
		return err
	}
	if !changed {
		return fmt.Errorf("%w: agent session not found: %s", models.ErrTaskSessionNotFound, session.ID)
	}
	return nil
}

// updateTaskSessionWithStateGuard writes a full session row while an optional
// expected state guard still matches the stored row.
func (r *Repository) updateTaskSessionWithStateGuard(
	ctx context.Context,
	exec taskSessionExecutor,
	session *models.TaskSession,
	expected *models.TaskSessionState,
) (bool, error) {
	return r.updateTaskSessionWithSnapshotGuard(ctx, exec, session, expected, nil, nil)
}

func (r *Repository) updateTaskSessionWithRevisionGuard(
	ctx context.Context,
	exec taskSessionExecutor,
	session *models.TaskSession,
	expected models.TaskSessionState,
	expectedUpdatedAt time.Time,
) (bool, error) {
	return r.updateTaskSessionWithSnapshotGuard(ctx, exec, session, &expected, &expectedUpdatedAt, nil)
}

func (r *Repository) updateTaskSessionWithSnapshotGuard(
	ctx context.Context,
	exec taskSessionExecutor,
	session *models.TaskSession,
	expected *models.TaskSessionState,
	expectedUpdatedAt *time.Time,
	expectedWorkflowParkingStamp *string,
) (bool, error) {
	if tx, ok := exec.(*sqlx.Tx); ok {
		if err := repositoryfence.EnsureRepositoryTx(ctx, tx, session.TaskID, session.RepositoryID); err != nil {
			return false, err
		}
		if err := r.ensureTaskSessionEnvironmentAvailableTx(ctx, tx, session.ID, session.TaskEnvironmentID); err != nil {
			return false, err
		}
	}
	agentProfileSnapshotJSON, err := json.Marshal(session.AgentProfileSnapshot)
	if err != nil {
		return false, fmt.Errorf("failed to serialize agent profile snapshot: %w", err)
	}
	executorSnapshotJSON, err := json.Marshal(session.ExecutorSnapshot)
	if err != nil {
		return false, fmt.Errorf("failed to serialize executor snapshot: %w", err)
	}
	environmentSnapshotJSON, err := json.Marshal(session.EnvironmentSnapshot)
	if err != nil {
		return false, fmt.Errorf("failed to serialize environment snapshot: %w", err)
	}
	repositorySnapshotJSON, err := json.Marshal(session.RepositorySnapshot)
	if err != nil {
		return false, fmt.Errorf("failed to serialize repository snapshot: %w", err)
	}

	// metadata is NOT written here — callers wanting to change it must use
	// UpdateSessionMetadata or SetSessionMetadataKey. A full-row write here
	// would clobber metadata set via those side-channel paths since the
	// caller's in-memory copy may be stale.

	// is_primary is never promoted here: the conditional write only releases
	// an owned flag for a snapshot-guarded write whose copy says non-primary
	// and keeps the stored selection otherwise, so a full-row write carrying a
	// copy read before a promotion cannot make the demoted session primary
	// again and leave the task with two primaries. Promotion and demotion
	// still belong to the task-scoped SetSessionPrimary transactions. No
	// unique index backs the column, so that single-writer guard is load
	// bearing.

	// agent_profile_id is stored as NULL when empty. No unique index
	// constrains (task_id, agent_profile_id) at this UPDATE path — office
	// session-uniqueness enforcement lives only in CreateOfficeTaskSession's
	// in-transaction guard (see ErrOfficeSessionRaceConflict's doc comment).
	var agentProfileID interface{}
	if session.AgentProfileID != "" {
		agentProfileID = session.AgentProfileID
	}
	// state_layout is deliberately absent: after insertion, only
	// PinTaskSessionStateLayoutIfCurrentAttempt may write the pin. A full-row
	// write can carry a stale known-empty snapshot and must never clear a
	// newer durable pin.
	query := `
		UPDATE task_sessions SET
			agent_profile_id = ?, execution_profile_id = ?, route_generation = ?, route_state = ?, route_reason = ?, downstream_acp_session_id = ?,
			executor_id = ?, executor_profile_id = ?, environment_id = ?,
			repository_id = ?, base_branch = ?, base_commit_sha = ?, workspace_path = ?,
			agent_profile_snapshot = ?, executor_snapshot = ?, environment_snapshot = ?, repository_snapshot = ?,
			state = ?, error_message = ?, completed_at = ?, updated_at = ?,
			review_status = ?, is_passthrough = ?, task_environment_id = ?,
			is_primary = CASE WHEN ? = 1 THEN 0 ELSE is_primary END
		WHERE id = ?`
	args := []interface{}{agentProfileID, session.ExecutionProfileID, session.RouteGeneration, session.RouteState, session.RouteReason, session.DownstreamACPSessionID,
		session.ExecutorID, session.ExecutorProfileID, session.EnvironmentID,
		session.RepositoryID, session.BaseBranch, session.BaseCommitSHA, session.WorkspacePath,
		string(agentProfileSnapshotJSON), string(executorSnapshotJSON), string(environmentSnapshotJSON), string(repositorySnapshotJSON),
		string(session.State), session.ErrorMessage, session.CompletedAt, session.UpdatedAt,
		session.ReviewStatus,
		dialect.BoolToInt(session.IsPassthrough), session.TaskEnvironmentID,
		dialect.BoolToInt(expectedUpdatedAt != nil && !session.IsPrimary),
		session.ID}
	if expected != nil {
		query += " AND state = ?"
		args = append(args, string(*expected))
	}
	if expectedUpdatedAt != nil {
		query += optimisticUpdatedAtPredicate
		args = append(args, *expectedUpdatedAt)
	}
	if expectedWorkflowParkingStamp != nil {
		sourceSessionID := "COALESCE(json_extract(" + sqliteMetadataObject + ", '$.workflow_parking.source_session_id'), '')"
		parkingStamp := "COALESCE(json_extract(" + sqliteMetadataObject + ", '$.workflow_parking.stamp'), '')"
		if dialect.IsPostgres(r.db.DriverName()) {
			sourceSessionID = "COALESCE(jsonb_extract_path_text(" + postgresMetadataObject + ", 'workflow_parking', 'source_session_id'), '')"
			parkingStamp = "COALESCE(jsonb_extract_path_text(" + postgresMetadataObject + ", 'workflow_parking', 'stamp'), '')"
		}
		query += " AND NOT (" + sourceSessionID + " = ? AND " + parkingStamp + " != ?)"
		args = append(args, session.ID, *expectedWorkflowParkingStamp)
	}
	// Primary selection belongs to the task-scoped SetSessionPrimary transaction.
	// Lifecycle writes return that stored selection without reclaiming it;
	// snapshot-guarded rollback may release its owned primary flag. Promotion
	// still goes through SetSessionPrimary so it clears the other primary rows.
	query += " RETURNING is_primary"
	var primary int
	err = exec.QueryRowContext(ctx, r.db.Rebind(query), args...).Scan(&primary)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	session.IsPrimary = primary == 1
	return true, nil
}

// ensureTaskSessionEnvironmentAvailableTx protects full-row session updates
// that can attach a session to an environment. The current environment and a
// newly supplied environment are both checked because a stale session object
// can otherwise move an environment pointer through an active recovery claim.
func (r *Repository) ensureTaskSessionEnvironmentAvailableTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, nextEnvironmentID string,
) error {
	if err := r.managedSessionDeletionBarrierTx(ctx, tx, sessionID); err != nil {
		return err
	}
	var current sql.NullString
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT task_environment_id FROM task_sessions WHERE id = ?
	`), sessionID).Scan(&current); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	if current.Valid && current.String != "" {
		if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, current.String); err != nil {
			return err
		}
	}
	if nextEnvironmentID != "" && (!current.Valid || current.String != nextEnvironmentID) {
		if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, nextEnvironmentID); err != nil {
			return err
		}
	}
	return nil
}

// RenameTaskSession updates just the user-supplied name of an agent session.
// name is deliberately excluded from the full-row updateTaskSession write (like
// metadata) so concurrent session updates can't clobber a rename.
func (r *Repository) RenameTaskSession(ctx context.Context, id, name string) error {
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_sessions SET name = ?, updated_at = ? WHERE id = ?
	`), name, time.Now().UTC(), id)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("%w: agent session not found: %s", models.ErrTaskSessionNotFound, id)
	}
	return nil
}

// UpdateTaskSessionAgentProfileSnapshot updates only the profile snapshot.
// Runtime capability events may carry a stale full session row, so keeping
// this write narrow prevents them from overwriting terminal state.
func (r *Repository) UpdateTaskSessionAgentProfileSnapshot(
	ctx context.Context,
	id string,
	snapshot map[string]interface{},
) error {
	snapshotJSON, err := json.Marshal(snapshot)
	if err != nil {
		return fmt.Errorf("failed to serialize agent profile snapshot: %w", err)
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_sessions
		SET agent_profile_snapshot = ?, updated_at = ?
		WHERE id = ?
	`), string(snapshotJSON), time.Now().UTC(), id)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("%w: agent session not found: %s", models.ErrTaskSessionNotFound, id)
	}
	return nil
}

// UpdateTaskSessionState updates just the state and error message of an agent session
func (r *Repository) UpdateTaskSessionState(ctx context.Context, id string, status models.TaskSessionState, errorMessage string) error {
	writer, runtimeTx, guardErr := r.managedSessionStateWriter(ctx, id, status)
	if guardErr != nil {
		return guardErr
	}
	if runtimeTx != nil {
		defer func() { _ = runtimeTx.Rollback() }()
	}
	now := time.Now().UTC()
	completedAt := completedAtForTaskSessionState(status, now)

	result, err := writer.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_sessions SET state = ?, error_message = ?, completed_at = ?, updated_at = ? WHERE id = ?
	`), string(status), errorMessage, completedAt, now, id)
	if err != nil {
		return err
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("%w: agent session not found: %s", models.ErrTaskSessionNotFound, id)
	}
	return r.commitSessionStateWrite(ctx, runtimeTx, id, status, rows > 0)
}

// UpdateTaskSessionStateIfCurrent transitions a session only when its state
// still matches the caller's observation. The returned timestamp belongs to
// the committed write and remains authoritative even if a later read fails.
func (r *Repository) UpdateTaskSessionStateIfCurrent(
	ctx context.Context,
	id string,
	expected, status models.TaskSessionState,
	errorMessage string,
) (bool, time.Time, error) {
	writer, runtimeTx, guardErr := r.managedSessionStateWriter(ctx, id, status)
	if guardErr != nil {
		return false, time.Time{}, guardErr
	}
	if runtimeTx != nil {
		defer func() { _ = runtimeTx.Rollback() }()
	}
	now := time.Now().UTC()
	completedAt := completedAtForTaskSessionState(status, now)
	result, err := writer.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_sessions
		SET state = ?, error_message = ?, completed_at = ?, updated_at = ?
		WHERE id = ? AND state = ?
	`), string(status), errorMessage, completedAt, now, id, string(expected))
	if err != nil {
		return false, time.Time{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, time.Time{}, err
	}
	if err := r.commitSessionStateWrite(ctx, runtimeTx, id, status, rows > 0); err != nil {
		return false, time.Time{}, err
	}
	return rows > 0, now, nil
}

// UpdateTaskSessionStateIfCurrentStartAttempt changes session state only while
// the captured agent start attempt still owns the row.
func (r *Repository) UpdateTaskSessionStateIfCurrentStartAttempt(
	ctx context.Context,
	taskID, sessionID, attemptID string,
	expected, status models.TaskSessionState,
	errorMessage string,
) (bool, time.Time, error) {
	if taskID == "" || sessionID == "" || attemptID == "" {
		return false, time.Time{}, nil
	}
	writer, runtimeTx, guardErr := r.managedSessionStateWriter(ctx, sessionID, status)
	if guardErr != nil {
		return false, time.Time{}, guardErr
	}
	if runtimeTx != nil {
		defer func() { _ = runtimeTx.Rollback() }()
	}
	now := r.nowUTC()
	completedAt := completedAtForTaskSessionState(status, now)
	query := `
		UPDATE task_sessions
		SET state = ?, error_message = ?, completed_at = ?, updated_at = ?
		WHERE id = ? AND task_id = ? AND state = ? AND ` + startAttemptIDPredicate(r.db.DriverName())
	result, err := writer.ExecContext(ctx, r.db.Rebind(query),
		string(status), errorMessage, completedAt, now,
		sessionID, taskID, string(expected), attemptID,
	)
	if err != nil {
		return false, time.Time{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, time.Time{}, err
	}
	if err := r.commitSessionStateWrite(ctx, runtimeTx, sessionID, status, rows > 0); err != nil {
		return false, time.Time{}, err
	}
	return rows == 1, now, nil
}

func (r *Repository) UpdateTaskSessionStateIfCurrentIdentity(
	ctx context.Context,
	taskID, id, incarnationID string,
	expected, status models.TaskSessionState,
	errorMessage string,
) (bool, time.Time, error) {
	writer, runtimeTx, guardErr := r.managedSessionStateWriter(ctx, id, status)
	if guardErr != nil {
		return false, time.Time{}, guardErr
	}
	if runtimeTx != nil {
		defer func() { _ = runtimeTx.Rollback() }()
	}
	now := time.Now().UTC()
	completedAt := completedAtForTaskSessionState(status, now)
	result, err := writer.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_sessions
		SET state = ?, error_message = ?, completed_at = ?, updated_at = ?
		WHERE id = ? AND task_id = ? AND queue_incarnation_id = ? AND state = ?
	`), string(status), errorMessage, completedAt, now,
		id, taskID, incarnationID, string(expected))
	if err != nil {
		return false, time.Time{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, time.Time{}, err
	}
	if err := r.commitSessionStateWrite(ctx, runtimeTx, id, status, rows > 0); err != nil {
		return false, time.Time{}, err
	}
	return rows > 0, now, nil
}

// UpdateTaskSessionDynamicRouteIfCurrent changes only the route projection
// while the session generation and projected route state still match the
// caller's observation. It avoids writing a stale full session row after an
// asynchronous launch or recovery callback.
func (r *Repository) UpdateTaskSessionDynamicRouteIfCurrent(
	ctx context.Context,
	id string,
	expectedGeneration int64,
	expectedRouteState, routeState, routeReason string,
) (bool, time.Time, error) {
	now := time.Now().UTC()
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_sessions
		SET route_state = ?, route_reason = ?, updated_at = ?
		WHERE id = ? AND route_generation = ? AND route_state = ?
	`), routeState, routeReason, now, id, expectedGeneration, expectedRouteState)
	if err != nil {
		return false, time.Time{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, time.Time{}, err
	}
	return rows > 0, now, nil
}

// CancelActiveTaskSession atomically transitions one active session, including
// a parked IDLE session, to CANCELLED. A false result means the row exists in
// a non-active state, or it was concurrently changed before this conditional
// write; callers re-read to distinguish those cases from a missing row. The
// returned timestamp belongs
// to the committed cancellation, so accepting callers never need a fallible
// post-write read before scheduling teardown.
func (r *Repository) CancelActiveTaskSession(ctx context.Context, id, reason string) (bool, time.Time, error) {
	now := time.Now().UTC()
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_sessions
		SET state = ?, error_message = ?, completed_at = ?, updated_at = ?
		WHERE id = ?
			AND state IN ('CREATED', 'STARTING', 'RUNNING', 'WAITING_FOR_INPUT', 'IDLE')
	`), string(models.TaskSessionStateCancelled), reason, now, now, id)
	if err != nil {
		return false, time.Time{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, time.Time{}, err
	}
	return rows > 0, now, nil
}

func completedAtForTaskSessionState(status models.TaskSessionState, now time.Time) *time.Time {
	if status == models.TaskSessionStateCompleted ||
		status == models.TaskSessionStateFailed ||
		status == models.TaskSessionStateCancelled {
		return &now
	}
	return nil
}

// CancelActiveTaskSessionsByTaskID transitions every active session of a task
// (CREATED/STARTING/RUNNING/WAITING_FOR_INPUT) to CANCELLED, returning the
// full row of each session actually transitioned. The transition is a pure
// DB state change and does not require a live agent execution, making it
// the authoritative way to finalize a task's sessions independent of
// agent-process teardown.
//
// The UPDATE and the row selection happen in a single atomic statement via
// RETURNING, so the returned rows are exactly what this call changed — a
// session created or transitioned to active state concurrently, after this
// statement starts, is simply outside its snapshot; the task_id + state
// predicate is evaluated once per row as it commits, so no session matching
// it at commit time is missed by a separate pre-update snapshot. Callers use
// the returned sessions to publish a matching session.state_changed event
// per session — without this, clients that cache session state
// independently of the task (e.g. an Office task list's "is running"
// indicator) never learn the session left its active state and spin
// forever after the owning task is archived.
//
// The RETURNING clause carries every field publishSessionsCancelled needs
// to build its event payload directly, so callers never fall back to a
// separate post-commit read (e.g. GetTaskSession) to assemble the event —
// closing the read-after-write gap where a session could commit CANCELLED
// but its event never gets published because that follow-up read failed or
// timed out. Returned sessions therefore carry only the fields the
// RETURNING clause selects (ID, QueueIncarnationID, TaskID, AgentProfileID,
// AgentProfileSnapshot, IsPassthrough, Name, ReviewStatus, Metadata,
// TaskEnvironmentID, State, UpdatedAt, IsPrimary) — every other models.TaskSession
// field is left at its zero value, and callers must not rely on fields
// outside this list being populated.
func (r *Repository) CancelActiveTaskSessionsByTaskID(ctx context.Context, taskID, reason string) ([]*models.TaskSession, error) {
	now := time.Now().UTC()
	// Detach from ctx via WithoutCancel: this write must survive a client
	// disconnect (see the doc comment above) so the CANCELLED transition and
	// its returned rows are never lost to a caller that hung up mid-request.
	// Bound it with a timeout so a locked SQLite UPDATE can't block forever
	// on a request-independent DB stall just because the deadline was
	// dropped.
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	rows, err := r.db.QueryContext(writeCtx, r.db.Rebind(`
		UPDATE task_sessions
		SET state = ?, error_message = ?, completed_at = ?, updated_at = ?
		WHERE task_id = ?
			AND state IN ('CREATED', 'STARTING', 'RUNNING', 'WAITING_FOR_INPUT')
		RETURNING id, queue_incarnation_id, agent_profile_id, agent_profile_snapshot, is_passthrough, name,
			review_status, metadata, task_environment_id, state, updated_at, is_primary
	`), string(models.TaskSessionStateCancelled), reason, now, now, taskID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var sessions []*models.TaskSession
	for rows.Next() {
		session, err := scanCancelledTaskSessionRow(rows, taskID)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, session)
	}
	return sessions, rows.Err()
}

// ListStaleRunningSessionsOnUnarchivedTasks returns every STARTING/RUNNING
// session of an unarchived task whose updated_at is older than staleBefore.
// It is the candidate list for the orphan-session reconciliation sweep (see
// service.runOrphanedSessionReconciliation): a session still holding one of
// those states past the launch grace window, with no live in-memory execution
// backing it, can never reach a terminal state on its own — its actor died
// with the process. The staleBefore cutoff is applied in SQL so the sweep
// never even loads fresh rows that may belong to an in-flight launch.
//
// Not part of the SessionRepository interface: it exists for that one sweep,
// which reaches it through the narrow orphanedSessionRepository capability —
// widening the interface would force every test double in the tree to grow
// methods this sweep never exercises through them.
func (r *Repository) ListStaleRunningSessionsOnUnarchivedTasks(ctx context.Context, staleBefore time.Time) ([]*models.TaskSession, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+taskSessionSelectCols+` `+taskSessionFromClause+`
		JOIN tasks t ON t.id = ts.task_id
		WHERE ts.state IN ('STARTING', 'RUNNING')
			AND ts.updated_at < ?
			AND t.archived_at IS NULL
		ORDER BY ts.updated_at ASC
	`), staleBefore)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	sessions, err := r.scanTaskSessions(ctx, rows)
	if err != nil {
		return nil, err
	}
	return r.loadWorktreesBatch(ctx, sessions)
}

// CancelRunningTaskSessionByID transitions a single stale STARTING/RUNNING
// session to CANCELLED, returning the transitioned row, or nil when the
// session no longer matches (already terminal, raced to another state, or
// refreshed since the sweep read it). Like CancelActiveTaskSessionsByTaskID
// it is a pure DB state change that requires no live agent execution, and it
// is session-scoped so the orphan sweep can terminalize one session without
// cancelling healthy sibling sessions of the same task.
//
// staleBefore re-asserts the sweep's staleness cutoff at write time, closing
// the read-then-write race against an in-flight launch: a launch CAS-writes
// its session to STARTING (bumping updated_at) before it registers an
// execution in the in-memory store, so between the sweep's liveness check and
// this UPDATE the row can pass from "no live execution" to "launch in
// progress". A row refreshed since the candidate read no longer satisfies
// updated_at < staleBefore, the UPDATE matches nothing, and the next tick
// re-evaluates a fresh row that the grace window protects until its
// execution registers.
//
// The UPDATE and the row selection happen in one atomic RETURNING statement;
// the returned row carries only the fields that clause selects (same set as
// CancelActiveTaskSessionsByTaskID, minus TaskID — callers pass the task ID
// they already know). The write detaches from ctx like
// CancelActiveTaskSessionsByTaskID: once the sweep has decided this session
// is orphaned, the terminal transition must not be lost to a caller-context
// cancellation, and the 10s bound keeps a locked SQLite writer from stalling
// the sweep pass. A failed write simply retries on the next sweep tick.
func (r *Repository) CancelRunningTaskSessionByID(ctx context.Context, sessionID, reason string, staleBefore time.Time) (*models.TaskSession, error) {
	now := time.Now().UTC()
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	rows, err := r.db.QueryContext(writeCtx, r.db.Rebind(`
		UPDATE task_sessions
		SET state = ?, error_message = ?, completed_at = ?, updated_at = ?
		WHERE id = ?
			AND state IN ('STARTING', 'RUNNING')
			AND updated_at < ?
		RETURNING id, queue_incarnation_id, agent_profile_id, agent_profile_snapshot, is_passthrough, name,
			review_status, metadata, task_environment_id, state, updated_at, is_primary
	`), string(models.TaskSessionStateCancelled), reason, now, now, sessionID, staleBefore)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	if !rows.Next() {
		return nil, rows.Err()
	}
	// The scanner backfills TaskID from the parameter because RETURNING
	// does not carry it; sessionID is not the task ID, so set it from the
	// candidate row the sweep already read instead.
	session, err := scanCancelledTaskSessionRow(rows, "")
	if err != nil {
		return nil, err
	}
	return session, rows.Err()
}

// RecoverTaskSessionByCandidate returns one execution-less session to
// WAITING_FOR_INPUT when its state, activity clock, and current turn still
// match the reconciliation snapshot. The optional staleBefore cutoff is used
// by the restart pass to preserve its launch grace window; a zero cutoff is
// used by the active-task stall pass.
//
// The write is session-scoped and compare-and-set guarded. A newer message,
// state transition, successor turn, or refreshed launch causes the UPDATE to
// match no row, leaving the current owner untouched for the next sweep.
//
//nolint:cyclop,funlen // The SQL predicate mirrors the complete recovery CAS contract.
func (r *Repository) RecoverTaskSessionByCandidate(
	ctx context.Context,
	candidate models.ActiveSessionRecoveryCandidate,
	staleBefore time.Time,
) (*models.TaskSession, error) {
	if candidate.SessionID == "" || candidate.TaskID == "" {
		return nil, nil
	}
	switch candidate.ExpectedState {
	case models.TaskSessionStateCreated,
		models.TaskSessionStateStarting,
		models.TaskSessionStateRunning,
		models.TaskSessionStateWaitingForInput:
	default:
		return nil, nil
	}
	// PostgreSQL timestamp columns retain microsecond precision. Use the same
	// precision in the JSON settlement snapshot so a retry compares the
	// stored generation exactly on both database dialects.
	now := time.Now().UTC().Truncate(time.Microsecond)
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()

	// Preserve a durable recovery token and immutable effect snapshot in the
	// same compare-and-set write as the WAITING_FOR_INPUT transition. A later
	// focus request can therefore distinguish this recovered conversation from
	// an ordinary idle session even when executors_running has no row, and a
	// partial post-commit settlement can retry without inspecting a successor.
	settlementPending := candidate.ExpectedTurnID != "" ||
		candidate.ExpectedState == models.TaskSessionStateCreated ||
		candidate.ExpectedState == models.TaskSessionStateStarting ||
		candidate.ExpectedState == models.TaskSessionStateRunning
	setClause := "state = ?, error_message = ?, completed_at = ?, updated_at = ?"
	query := `
		UPDATE task_sessions
		SET `
	args := make([]interface{}, 0, 16)
	if settlementPending {
		token := interruptedRecoveryToken(candidate)
		settlement := models.InterruptedRecoverySettlement{
			Token:                            token,
			ExpectedState:                    candidate.ExpectedState,
			RecoveredUpdatedAt:               now,
			ExpectedTurnID:                   candidate.ExpectedTurnID,
			ExpectedExecutorID:               candidate.ExpectedExecutorID,
			ExpectedExecutorAgentExecutionID: candidate.ExpectedExecutorAgentExecutionID,
			ExpectedExecutorUpdatedAt:        candidate.ExpectedExecutorUpdatedAt,
		}
		pendingJSON, err := json.Marshal(token)
		if err != nil {
			return nil, err
		}
		settlementJSON, err := json.Marshal(settlement)
		if err != nil {
			return nil, err
		}
		if dialect.IsPostgres(r.db.DriverName()) {
			base := postgresMetadataObject
			setClause = "metadata = jsonb_set(jsonb_set(" + base + ", ARRAY[?]::text[], ?::jsonb, true), ARRAY[?]::text[], ?::jsonb, true)::text, " + setClause
			args = append(args,
				models.SessionMetaKeyInterruptedRecoveryPending, string(pendingJSON),
				models.SessionMetaKeyRecoverySettlementPending, string(settlementJSON),
			)
		} else {
			base := sqliteMetadataObject
			setClause = "metadata = json_set(json_set(" + base + ", ?, json(?)), ?, json(?)), " + setClause
			args = append(args,
				jsonPath(models.SessionMetaKeyInterruptedRecoveryPending), string(pendingJSON),
				jsonPath(models.SessionMetaKeyRecoverySettlementPending), string(settlementJSON),
			)
		}
	}
	query += setClause + `
		WHERE id = ?
		  AND task_id = ?
		  AND EXISTS (
			SELECT 1 FROM tasks recoverable_task
			WHERE recoverable_task.id = task_sessions.task_id
			  AND recoverable_task.archived_at IS NULL
		  )
		  AND state = ?
		  AND updated_at = ?
	`
	args = append(args,
		string(models.TaskSessionStateWaitingForInput), "", nil, now,
		candidate.SessionID, candidate.TaskID, string(candidate.ExpectedState), candidate.ExpectedUpdatedAt,
	)
	if !staleBefore.IsZero() {
		query += " AND updated_at < ?\n"
		args = append(args, staleBefore)
	}
	if !candidate.ExpectedLastEventAt.IsZero() {
		query += `
		  AND NOT EXISTS (
			SELECT 1 FROM task_session_messages newer_message
			WHERE newer_message.task_session_id = task_sessions.id
			  AND newer_message.updated_at > ?
		  )
		`
		args = append(args, candidate.ExpectedLastEventAt)
	}
	if candidate.ExpectedTurnID == "" {
		query += `
		  AND NOT EXISTS (
			SELECT 1 FROM task_session_turns active_turn
			WHERE active_turn.task_session_id = task_sessions.id
			  AND active_turn.completed_at IS NULL
		  )
		`
	} else {
		query += `
		  AND EXISTS (
			SELECT 1 FROM task_session_turns active_turn
			WHERE active_turn.id = ?
			  AND active_turn.task_session_id = task_sessions.id
			  AND active_turn.completed_at IS NULL
		  )
		`
		args = append(args, candidate.ExpectedTurnID)
	}
	query += `
		RETURNING id, queue_incarnation_id, agent_profile_id, agent_profile_snapshot, is_passthrough, name,
			review_status, metadata, task_environment_id, state, updated_at, is_primary
	`
	rows, err := r.db.QueryContext(writeCtx, r.db.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return nil, rows.Err()
	}
	session, err := scanCancelledTaskSessionRow(rows, candidate.TaskID)
	if err != nil {
		return nil, err
	}
	return session, rows.Err()
}

func interruptedRecoveryToken(candidate models.ActiveSessionRecoveryCandidate) string {
	return fmt.Sprintf("%s:%s:%s:%s", candidate.SessionID,
		candidate.ExpectedState,
		candidate.ExpectedUpdatedAt.UTC().Format(time.RFC3339Nano),
		candidate.ExpectedTurnID)
}

// CancelActiveTaskSessionsByIDs is documented on the SessionRepository
// interface. It shares CancelActiveTaskSessionsByTaskID's atomic
// UPDATE ... RETURNING shape and detached-but-bounded write context, so the
// returned rows are exactly the sessions this call transitioned, and a
// client disconnect mid-write cannot lose the committed cancellation.
// Chunking keeps the placeholder count below the host-parameter limit; the
// active set of one task is far below it, so multi-chunk calls are a
// correctness backstop, not an expected path.
func (r *Repository) CancelActiveTaskSessionsByIDs(ctx context.Context, taskID string, sessionIDs []string, reason string) ([]*models.TaskSession, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	now := time.Now().UTC()
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	var sessions []*models.TaskSession
	for _, chunk := range chunkIDs(sessionIDs, sqliteMaxHostParams) {
		placeholders, args := buildInPlaceholders(chunk)
		args = append([]interface{}{string(models.TaskSessionStateCancelled), reason, now, now, taskID}, args...)
		rows, err := r.db.QueryContext(writeCtx, r.db.Rebind(`
			UPDATE task_sessions
			SET state = ?, error_message = ?, completed_at = ?, updated_at = ?
			WHERE task_id = ?
				AND id IN (`+placeholders+`)
				AND state IN ('CREATED', 'STARTING', 'RUNNING', 'WAITING_FOR_INPUT')
			RETURNING id, queue_incarnation_id, agent_profile_id, agent_profile_snapshot, is_passthrough, name,
				review_status, metadata, task_environment_id, state, updated_at, is_primary
		`), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			session, err := scanCancelledTaskSessionRow(rows, taskID)
			if err != nil {
				_ = rows.Close()
				return nil, err
			}
			sessions = append(sessions, session)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}
	return sessions, nil
}

// CancelActiveTaskSessionsByCandidates cancels only candidates whose session
// activity and current-turn identity are unchanged since classification. The
// compare-and-set predicates run in the same UPDATE that transitions the row,
// so a resumed session, a newer message, or a successor turn wins the race and
// remains active for the next reconciliation pass.
func (r *Repository) CancelActiveTaskSessionsByCandidates(
	ctx context.Context,
	taskID string,
	candidates []models.ActiveSessionCancellationCandidate,
	reason string,
) ([]*models.TaskSession, error) {
	if len(candidates) == 0 {
		return nil, nil
	}
	now := time.Now().UTC()
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	// Each candidate contributes at most five bind parameters. Keep a margin
	// below SQLite's host-parameter limit and use the same bounded-chunk shape
	// as the ID-scoped cancellation path.
	chunkSize := sqliteMaxHostParams / 5
	if chunkSize < 1 {
		chunkSize = 1
	}
	var sessions []*models.TaskSession
	for start := 0; start < len(candidates); start += chunkSize {
		end := start + chunkSize
		if end > len(candidates) {
			end = len(candidates)
		}
		chunk := candidates[start:end]
		predicates := make([]string, 0, len(chunk))
		predicateArgs := make([]interface{}, 0, len(chunk)*5)
		for _, candidate := range chunk {
			predicate, args := activeSessionCancellationCandidatePredicate(candidate)
			predicates = append(predicates, predicate)
			predicateArgs = append(predicateArgs, args...)
		}
		args := []interface{}{string(models.TaskSessionStateCancelled), reason, now, now, taskID}
		args = append(args, predicateArgs...)
		rows, err := r.db.QueryContext(writeCtx, r.db.Rebind(`
			UPDATE task_sessions
			SET state = ?, error_message = ?, completed_at = ?, updated_at = ?
			WHERE task_id = ?
			  AND state IN ('CREATED', 'STARTING', 'RUNNING', 'WAITING_FOR_INPUT')
			AND (`+strings.Join(predicates, " OR ")+`)
			RETURNING id, queue_incarnation_id, agent_profile_id, agent_profile_snapshot, is_passthrough, name,
				review_status, metadata, task_environment_id, state, updated_at, is_primary
		`), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			session, err := scanCancelledTaskSessionRow(rows, taskID)
			if err != nil {
				_ = rows.Close()
				return nil, err
			}
			sessions = append(sessions, session)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}
	return sessions, nil
}

func activeSessionCancellationCandidatePredicate(
	candidate models.ActiveSessionCancellationCandidate,
) (string, []interface{}) {
	predicate := "(id = ? AND updated_at = ?"
	args := []interface{}{candidate.SessionID, candidate.ExpectedUpdatedAt}
	if !candidate.ExpectedLastEventAt.IsZero() {
		predicate += `
		AND NOT EXISTS (
			SELECT 1 FROM task_session_messages newer_message
			WHERE newer_message.task_session_id = task_sessions.id
			  AND newer_message.updated_at > ?
		)`
		args = append(args, candidate.ExpectedLastEventAt)
	}
	if candidate.ExpectedTurnID == "" {
		predicate += `
		AND NOT EXISTS (
			SELECT 1 FROM task_session_turns active_turn
			WHERE active_turn.task_session_id = task_sessions.id
			  AND active_turn.completed_at IS NULL
		)`
	} else {
		predicate += `
		AND EXISTS (
			SELECT 1 FROM task_session_turns active_turn
			WHERE active_turn.id = ?
			  AND active_turn.task_session_id = task_sessions.id
			  AND active_turn.completed_at IS NULL
		)`
		args = append(args, candidate.ExpectedTurnID)
	}
	return predicate + ")", args
}

// scanCancelledTaskSessionRow scans one row produced by
// CancelActiveTaskSessionsByTaskID's UPDATE ... RETURNING into a
// *models.TaskSession, mirroring scanTaskSessionRow's JSON-unmarshal and
// int-to-bool/nullable-string conventions but for the narrower RETURNING
// column set (id, queue_incarnation_id, agent_profile_id, agent_profile_snapshot, is_passthrough,
// name, review_status, metadata, task_environment_id, state, updated_at,
// is_primary). taskID backfills TaskID, which RETURNING cannot supply since
// it's a query parameter, not a returned column.
func scanCancelledTaskSessionRow(rows *sql.Rows, taskID string) (*models.TaskSession, error) {
	session := &models.TaskSession{TaskID: taskID}
	var state string
	var metadataJSON string
	var agentProfileSnapshotJSON string
	var isPassthrough int
	var isPrimary int
	var reviewStatus sql.NullString
	var agentProfileID sql.NullString
	var name sql.NullString

	if err := rows.Scan(
		&session.ID, &session.QueueIncarnationID, &agentProfileID, &agentProfileSnapshotJSON, &isPassthrough, &name,
		&reviewStatus, &metadataJSON, &session.TaskEnvironmentID, &state, &session.UpdatedAt,
		&isPrimary,
	); err != nil {
		return nil, err
	}

	session.State = models.TaskSessionState(state)
	session.IsPassthrough = isPassthrough == 1
	session.IsPrimary = isPrimary == 1
	if reviewStatus.Valid {
		session.ReviewStatus = models.ReviewStatus(reviewStatus.String)
	}
	if agentProfileID.Valid {
		session.AgentProfileID = agentProfileID.String
	}
	if name.Valid {
		session.Name = name.String
	}
	if err := unmarshalSessionJSON(metadataJSON, &session.Metadata, "agent session metadata"); err != nil {
		return nil, err
	}
	if err := unmarshalSessionJSON(agentProfileSnapshotJSON, &session.AgentProfileSnapshot, "agent profile snapshot"); err != nil {
		return nil, err
	}

	return session, nil
}

// UpdateSessionMetadata updates only the metadata column of a session,
// avoiding a full-row overwrite that could clobber concurrent field updates.
func (r *Repository) UpdateSessionMetadata(ctx context.Context, sessionID string, metadata map[string]interface{}) error {
	metadataJSON, err := marshalSessionMetadata(metadata)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	return r.updateSessionMetadataJSON(ctx, r.db, sessionID, metadataJSON, now)
}

func marshalSessionMetadata(metadata map[string]interface{}) (string, error) {
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return "", fmt.Errorf("failed to serialize metadata: %w", err)
	}
	return string(metadataJSON), nil
}

func (r *Repository) updateSessionMetadataJSON(
	ctx context.Context,
	exec taskSessionExecutor,
	sessionID string,
	metadataJSON string,
	updatedAt time.Time,
) error {
	result, err := exec.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_sessions SET metadata = ?, updated_at = ? WHERE id = ?
	`), metadataJSON, updatedAt, sessionID)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("agent session not found: %s", sessionID)
	}
	return nil
}

// SetSessionMetadataKey atomically sets a single key in the session's metadata
// using the active database dialect. Unlike UpdateSessionMetadata (which does
// a full replacement), this preserves all other metadata keys.
func (r *Repository) SetSessionMetadataKey(ctx context.Context, sessionID, key string, value interface{}) error {
	valueJSON, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("failed to serialize metadata value: %w", err)
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(metadataKeyUpdateQuery("task_sessions", r.db.DriverName())), metadataKeyUpdateArgs(r.db.DriverName(), key, string(valueJSON), r.nowUTC(), sessionID)...)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("agent session not found: %s", sessionID)
	}
	return nil
}

// UpdateTaskSessionRuntimeConfigIfCurrentRoute updates the current session
// metadata while the profile and route generation match the request owner.
func (r *Repository) UpdateTaskSessionRuntimeConfigIfCurrentRoute(
	ctx context.Context,
	sessionID string,
	owner models.SessionRuntimeConfigOwner,
	update func(map[string]interface{}),
) (bool, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), sessionID); err != nil {
		return false, err
	}
	if err := lockAgentDeliveryWrites(ctx, tx, r.db.DriverName(), []string{sessionID}, nil); err != nil {
		return false, err
	}

	query := `SELECT COALESCE(metadata, '{}'), updated_at FROM task_sessions
		WHERE id = ? AND COALESCE(execution_profile_id, '') = ? AND route_generation = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += ` FOR UPDATE`
	}
	var metadataJSON string
	var previousUpdatedAt time.Time
	err = tx.QueryRowContext(ctx, r.db.Rebind(query), sessionID, owner.ExecutionProfileID, owner.RouteGeneration).
		Scan(&metadataJSON, &previousUpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	metadata := make(map[string]interface{})
	if err := unmarshalSessionJSON(metadataJSON, &metadata, "agent session metadata"); err != nil {
		return false, err
	}
	if metadata == nil {
		metadata = make(map[string]interface{})
	}
	update(metadata)
	metadataJSON, err = marshalSessionMetadata(metadata)
	if err != nil {
		return false, err
	}
	updatedAt := r.nowUTC()
	if updatedAt.Sub(previousUpdatedAt) < time.Microsecond {
		updatedAt = previousUpdatedAt.Add(time.Microsecond)
	}
	if err := r.updateSessionMetadataJSON(ctx, tx, sessionID, metadataJSON, updatedAt); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// SetSessionMetadataKeyIfJSONValue replaces one metadata value only when its
// complete JSON value still equals expectedValue. The update keeps unrelated
// session metadata and is atomic across concurrent writers.
func (r *Repository) SetSessionMetadataKeyIfJSONValue(
	ctx context.Context,
	sessionID, key string,
	expectedValue, value interface{},
) (bool, error) {
	expectedJSON, err := json.Marshal(expectedValue)
	if err != nil {
		return false, fmt.Errorf("failed to serialize expected session metadata: %w", err)
	}
	valueJSON, err := json.Marshal(value)
	if err != nil {
		return false, fmt.Errorf("failed to serialize session metadata value: %w", err)
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), sessionID); err != nil {
		return false, err
	}
	if err := lockAgentDeliveryWrites(ctx, tx, r.db.DriverName(), []string{sessionID}, nil); err != nil {
		return false, err
	}
	updated, err := r.setSessionMetadataKeyIfJSONValueTx(
		ctx, tx, sessionID, key, expectedJSON, valueJSON, r.nowUTC(),
	)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return updated, nil
}

func (r *Repository) setSessionMetadataKeyIfJSONValueTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, key string,
	expectedJSON, valueJSON []byte,
	updatedAt time.Time,
) (bool, error) {
	var query string
	var args []interface{}
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `
			UPDATE task_sessions
			SET metadata = jsonb_set(
				CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END,
				ARRAY[?]::text[], ?::jsonb, true
			)::text, updated_at = ?
			WHERE id = ?
			  AND (CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END -> ?) = ?::jsonb
		`
		args = []interface{}{key, string(valueJSON), updatedAt, sessionID, key, string(expectedJSON)}
	} else {
		path := jsonPath(key)
		query = `
			UPDATE task_sessions
			SET metadata = json_set(
				CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END,
				?, json(?)
			), updated_at = ?
			WHERE id = ?
			  AND json_type(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) = json_type(?)
			  AND NOT EXISTS (
				SELECT fullkey, type, atom FROM json_tree(COALESCE(json_extract(
					CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?
				), 'null'))
				EXCEPT SELECT fullkey, type, atom FROM json_tree(json(?))
			  )
			  AND NOT EXISTS (
				SELECT fullkey, type, atom FROM json_tree(json(?))
				EXCEPT SELECT fullkey, type, atom FROM json_tree(COALESCE(json_extract(
					CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?
				), 'null'))
			  )
		`
		args = []interface{}{
			path, string(valueJSON), updatedAt, sessionID,
			path, string(expectedJSON), path, string(expectedJSON), string(expectedJSON), path,
		}
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

// ClearSessionMetadataKeyIfStringValue removes a string-valued metadata key
// only when its complete value still matches expectedValue.
func (r *Repository) ClearSessionMetadataKeyIfStringValue(
	ctx context.Context,
	sessionID, key, expectedValue string,
) (bool, error) {
	path := jsonPath(key)
	query := `UPDATE task_sessions SET metadata = json_remove(
		CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END,
		?), updated_at = ?
		WHERE id = ? AND json_type(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) = 'text'
		AND json_extract(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) = ?`
	args := []interface{}{path, r.nowUTC(), sessionID, path, path, expectedValue}
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `UPDATE task_sessions SET metadata = (
			CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END - ?
		)::text, updated_at = ?
		WHERE id = ? AND (CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END ->> ?) = ?`
		args = []interface{}{key, r.nowUTC(), sessionID, key, expectedValue}
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), sessionID); err != nil {
		return false, err
	}
	if err := lockAgentDeliveryWrites(ctx, tx, r.db.DriverName(), []string{sessionID}, nil); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return rows > 0, nil
}

// SetSessionMetadataKeyIfState atomically sets one metadata key only while the
// session remains in expectedState. Runtime recovery uses this to keep a
// follow-up marker from being attached to a session that was stopped between
// its guarded state transition and metadata persistence.
func (r *Repository) SetSessionMetadataKeyIfState(
	ctx context.Context,
	sessionID, key string,
	value interface{},
	expectedState models.TaskSessionState,
) (bool, error) {
	valueJSON, err := json.Marshal(value)
	if err != nil {
		return false, fmt.Errorf("failed to serialize metadata value: %w", err)
	}
	query := metadataKeyUpdateQuery("task_sessions", r.db.DriverName()) + " AND state = ?"
	args := metadataKeyUpdateArgs(r.db.DriverName(), key, string(valueJSON), r.nowUTC(), sessionID)
	args = append(args, string(expectedState))
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

// UpdateSessionContextWindow stores a context-window sample and atomically
// advances inferred compaction state. Plugin observations and unknown readings
// update the visible window without changing the native compaction baseline or inferred count.
func (r *Repository) UpdateSessionContextWindow(
	ctx context.Context,
	sessionID string,
	contextWindow map[string]interface{},
) (int64, error) {
	windowJSON, err := json.Marshal(contextWindow)
	if err != nil {
		return 0, fmt.Errorf("failed to serialize context window: %w", err)
	}
	unknown := contextWindowUsedUnknown(contextWindow)
	var used int64
	if !unknown {
		if used, err = contextWindowUsed(contextWindow); err != nil {
			return 0, err
		}
	}
	disabled := contextWindowCompactionInferenceDisabled(contextWindow)
	keepBaseline := unknown || contextWindowPluginObservation(contextWindow)
	now := time.Now().UTC()
	query, args := contextWindowUpdateStatement(
		r.db.DriverName(), string(windowJSON), disabled, keepBaseline, used, now, sessionID,
	)
	var count int64
	row := r.db.QueryRowxContext(ctx, r.db.Rebind(query), args...)
	if err := row.Scan(&count); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("agent session not found: %s", sessionID)
		}
		return 0, err
	}
	return count, nil
}

// SetSessionMetadataKeyIfAbsent atomically writes a metadata key only when it
// does not already exist. The returned bool reports whether this call stored
// the value.
func (r *Repository) SetSessionMetadataKeyIfAbsent(
	ctx context.Context,
	sessionID string,
	key string,
	value interface{},
) (bool, error) {
	valueJSON, err := json.Marshal(value)
	if err != nil {
		return false, fmt.Errorf("failed to serialize metadata value: %w", err)
	}
	now := time.Now().UTC()
	driver := r.db.DriverName()
	path := key
	if !dialect.IsPostgres(driver) {
		path = "$." + key
	}
	query := setSessionMetadataKeyIfAbsentQuery(driver)
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), path, string(valueJSON), now, sessionID, path)
	if err != nil {
		return false, err
	}
	rows, _ := result.RowsAffected()
	return rows > 0, nil
}

// SetSessionMetadataKeyIfAbsentOrDifferentStep atomically writes a metadata
// key when it is absent or its stored value has a different step_id. The
// returned bool reports whether this call stored the value.
func (r *Repository) SetSessionMetadataKeyIfAbsentOrDifferentStep(
	ctx context.Context,
	sessionID, key, stepID string,
	value interface{},
) (bool, error) {
	valueJSON, err := json.Marshal(value)
	if err != nil {
		return false, fmt.Errorf("failed to serialize metadata value: %w", err)
	}
	now := time.Now().UTC()
	driver := r.db.DriverName()
	path := key
	stepPath := key
	if !dialect.IsPostgres(driver) {
		path = "$." + key
		stepPath = path + ".step_id"
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(setSessionMetadataKeyIfAbsentOrDifferentStepQuery(driver)),
		path, string(valueJSON), now, sessionID, stepPath, stepID)
	if err != nil {
		return false, err
	}
	rows, _ := result.RowsAffected()
	return rows > 0, nil
}

// SetSessionMetadataKeyIfAbsentOrDifferentStepIfTaskAtStep claims a pending
// completion signal only while the session's task remains on the turn's
// launch step. The task row is locked before the session metadata write so a
// concurrent workflow move cannot turn a stale signal into a valid successor
// signal.
func (r *Repository) SetSessionMetadataKeyIfAbsentOrDifferentStepIfTaskAtStep(
	ctx context.Context,
	taskID, sessionID, key, stepID string,
	value interface{},
) (bool, error) {
	valueJSON, err := json.Marshal(value)
	if err != nil {
		return false, fmt.Errorf("failed to serialize metadata value: %w", err)
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	_, currentStepID, found, err := r.readTaskStepInTx(ctx, tx, taskID)
	if err != nil {
		return false, err
	}
	if !found || currentStepID != stepID {
		return false, nil
	}

	var sessionTaskID string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(
		`SELECT task_id FROM task_sessions WHERE id = ?`,
	), sessionID).Scan(&sessionTaskID); err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	if sessionTaskID != taskID {
		return false, nil
	}

	now := time.Now().UTC()
	driver := r.db.DriverName()
	path := key
	stepPath := key
	if !dialect.IsPostgres(driver) {
		path = "$." + key
		stepPath = path + ".step_id"
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(setSessionMetadataKeyIfAbsentOrDifferentStepQuery(driver)),
		path, string(valueJSON), now, sessionID, stepPath, stepID)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	committed = true
	return rows > 0, nil
}

// SetSessionMetadataKeyIfAbsentIfState atomically claims a metadata key only
// while the session remains in expectedState. It is used when a terminal
// transition owns a one-time side effect that must not be emitted by a stale
// launch callback.
func (r *Repository) SetSessionMetadataKeyIfAbsentIfState(
	ctx context.Context,
	sessionID, key string,
	value interface{},
	expectedState models.TaskSessionState,
) (bool, error) {
	valueJSON, err := json.Marshal(value)
	if err != nil {
		return false, fmt.Errorf("failed to serialize metadata value: %w", err)
	}
	now := time.Now().UTC()
	driver := r.db.DriverName()
	path := key
	if !dialect.IsPostgres(driver) {
		path = "$." + key
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(setSessionMetadataKeyIfAbsentIfStateQuery(driver)), path, string(valueJSON), now, sessionID, path, expectedState)
	if err != nil {
		return false, err
	}
	rows, _ := result.RowsAffected()
	return rows > 0, nil
}

// RemoveSessionMetadataKeyIfState removes a claimed metadata key only while
// the session remains in expectedState. It releases one-time side-effect
// claims when their downstream write fails, allowing a later retry.
func (r *Repository) RemoveSessionMetadataKeyIfState(
	ctx context.Context,
	sessionID, key string,
	expectedState models.TaskSessionState,
) (bool, error) {
	now := time.Now().UTC()
	driver := r.db.DriverName()
	path := key
	if !dialect.IsPostgres(driver) {
		path = "$." + key
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(removeSessionMetadataKeyIfStateQuery(driver)), path, now, sessionID, path, expectedState)
	if err != nil {
		return false, err
	}
	rows, _ := result.RowsAffected()
	return rows > 0, nil
}

// RemoveSessionMetadataKeyIfStamp removes a metadata object only when its
// nested stamp still equals expectedStamp. The comparison and key removal are
// one statement so a successful recovery cannot erase a newer session error.
func (r *Repository) RemoveSessionMetadataKeyIfStamp(
	ctx context.Context,
	sessionID, key, expectedStamp string,
) (bool, error) {
	if strings.TrimSpace(expectedStamp) == "" {
		return false, nil
	}
	now := time.Now().UTC()
	driver := r.db.DriverName()
	var query string
	var args []interface{}
	if dialect.IsPostgres(driver) {
		query = `
			UPDATE task_sessions
			SET metadata = (CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END #- ARRAY[?]::text[])::text,
				updated_at = ?
			WHERE id = ?
				AND jsonb_extract_path_text(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ?, 'stamp') = ?
		`
		args = []interface{}{key, now, sessionID, key, expectedStamp}
	} else {
		path := "$" + "." + key
		query = `
			UPDATE task_sessions
			SET metadata = json_remove(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?),
				updated_at = ?
			WHERE id = ?
				AND json_extract(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) = ?
		`
		args = []interface{}{path, now, sessionID, path + ".stamp", expectedStamp}
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

// RemoveSessionMetadataKey removes one metadata key without replacing
// concurrent metadata written to the session row.
func (r *Repository) RemoveSessionMetadataKey(ctx context.Context, sessionID, key string) (bool, error) {
	now := time.Now().UTC()
	driver := r.db.DriverName()
	var args []interface{}
	var query string
	if dialect.IsPostgres(driver) {
		query = `
			UPDATE task_sessions
			SET metadata = (CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END - ?)::text,
				updated_at = ?
			WHERE id = ?
				AND jsonb_exists(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ?)`
		args = []interface{}{key, now, sessionID, key}
	} else {
		path := "$." + key
		query = `
			UPDATE task_sessions
			SET metadata = json_remove(` + sqliteMetadataObject + `, ?),
				updated_at = ?
			WHERE id = ?
				AND json_type(` + sqliteMetadataObject + `, ?) IS NOT NULL`
		args = []interface{}{path, now, sessionID, path}
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

// RemoveSessionMetadataKeyIfJSONValue removes one metadata key only when its
// complete JSON value still equals expectedValue. Recovery settlement uses
// this compare-and-set boundary so a delayed effect cannot erase a newer
// recovery snapshot written after a successor launch.
func (r *Repository) RemoveSessionMetadataKeyIfJSONValue(
	ctx context.Context,
	sessionID, key string,
	expectedValue interface{},
) (bool, error) {
	payload, err := json.Marshal(expectedValue)
	if err != nil {
		return false, fmt.Errorf("failed to serialize expected session metadata: %w", err)
	}
	now := time.Now().UTC()
	driver := r.db.DriverName()
	var query string
	var args []interface{}
	if dialect.IsPostgres(driver) {
		query = `
			UPDATE task_sessions
			SET metadata = (
				CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END
				#- ARRAY[?]::text[]
			)::text, updated_at = ?
			WHERE id = ?
			  AND (CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END -> ?) = ?::jsonb
		`
		args = []interface{}{key, now, sessionID, key, string(payload)}
	} else {
		path := jsonPath(key)
		query = `
			UPDATE task_sessions
			SET metadata = json_remove(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?), updated_at = ?
			WHERE id = ?
			  AND json_type(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) = json_type(json(?))
			  AND NOT EXISTS (
				SELECT fullkey, type, atom FROM json_tree(
					(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END) -> ?
				)
				EXCEPT SELECT fullkey, type, atom FROM json_tree(json(?))
			  )
			  AND NOT EXISTS (
				SELECT fullkey, type, atom FROM json_tree(json(?))
				EXCEPT SELECT fullkey, type, atom FROM json_tree(
					(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END) -> ?
				)
			  )
		`
		args = []interface{}{
			path, now, sessionID, path, string(payload), path, string(payload), string(payload), path,
		}
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

func setSessionMetadataKeyIfAbsentQuery(driver string) string {
	if dialect.IsPostgres(driver) {
		return `
			UPDATE task_sessions
			SET metadata = jsonb_set(
				CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END,
				ARRAY[?]::text[],
				?::jsonb,
				true
			)::text,
				updated_at = ?
			WHERE id = ?
				AND jsonb_extract_path(
					CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END,
					?
				) IS NULL
		`
	}
	return `
		UPDATE task_sessions
		SET metadata = json_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?, json(?)),
			updated_at = ?
		WHERE id = ?
			AND json_type(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) IS NULL
	`
}

func setSessionMetadataKeyIfAbsentOrDifferentStepQuery(driver string) string {
	if dialect.IsPostgres(driver) {
		base := "CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END"
		return `
			UPDATE task_sessions
			SET metadata = jsonb_set(
				` + base + `,
				ARRAY[?]::text[],
				?::jsonb,
				true
			)::text,
				updated_at = ?
			WHERE id = ?
				AND jsonb_extract_path_text(` + base + `, ?, 'step_id') IS DISTINCT FROM ?
		`
	}
	base := "CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END"
	return `
		UPDATE task_sessions
		SET metadata = json_set(` + base + `, ?, json(?)),
			updated_at = ?
		WHERE id = ?
			AND (
				json_extract(` + base + `, ?) IS NOT ?
			)
	`
}

func setSessionMetadataKeyIfAbsentIfStateQuery(driver string) string {
	return setSessionMetadataKeyIfAbsentQuery(driver) + " AND state = ?"
}

func removeSessionMetadataKeyIfStateQuery(driver string) string {
	if dialect.IsPostgres(driver) {
		return `
			UPDATE task_sessions
			SET metadata = (
				CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END
				#- ARRAY[?]::text[]
			)::text,
				updated_at = ?
			WHERE id = ?
				AND jsonb_extract_path(
					CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END,
					?
				) IS NOT NULL
				AND state = ?
		`
	}
	return `
		UPDATE task_sessions
		SET metadata = json_remove(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?),
			updated_at = ?
		WHERE id = ?
			AND json_type(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) IS NOT NULL
			AND state = ?
	`
}

// SetSessionACPSessionID mirrors the agent's ACP session id into the session's
// "acp" metadata map as a single atomic UPDATE. Each dialect merges the sub-key,
// so keys session_info already wrote (title, ...) survive without a
// read-modify-write round trip. The write only happens while the session's
// executors_running row still holds acpSessionID as its resume token — i.e.
// the CAS that stored the token hasn't been superseded by a rotated execution
// — and is skipped when the stored id is already current, so a no-op never
// touches updated_at. Returns whether a row was written.
func (r *Repository) SetSessionACPSessionID(ctx context.Context, sessionID, acpSessionID string) (bool, error) {
	patch, err := json.Marshal(map[string]interface{}{"acp": map[string]string{"session_id": acpSessionID}})
	if err != nil {
		return false, fmt.Errorf("failed to serialize metadata patch: %w", err)
	}
	now := time.Now().UTC()
	query := `
		UPDATE task_sessions
		SET metadata = json_patch(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, json(?)),
		    updated_at = ?
		WHERE id = ?
		  AND json_extract(` + sqliteMetadataObject + `, '$.acp.session_id') IS NOT ?
		  AND EXISTS (
			SELECT 1 FROM executors_running er
			WHERE er.session_id = task_sessions.id AND er.resume_token = ?
		  )
	`
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `
			UPDATE task_sessions
			SET metadata = jsonb_set(` + postgresMetadataObject + `, '{acp}',
				(CASE WHEN jsonb_typeof((` + postgresMetadataObject + `)->'acp') = 'object'
					THEN (` + postgresMetadataObject + `)->'acp' ELSE '{}'::jsonb END)
				|| (?::jsonb->'acp'), true)::text,
				updated_at = ?
			WHERE id = ?
			  AND (` + postgresMetadataObject + `)#>>'{acp,session_id}' IS DISTINCT FROM ?
			  AND EXISTS (
				SELECT 1 FROM executors_running er
				WHERE er.session_id = task_sessions.id AND er.resume_token = ?
			  )
		`
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), string(patch), now, sessionID, acpSessionID, acpSessionID)
	if err != nil {
		return false, err
	}
	rows, _ := result.RowsAffected()
	return rows > 0, nil
}

func (r *Repository) DismissLastAgentError(ctx context.Context, sessionID string, expected models.LastAgentError, dismissedAt time.Time) (bool, error) {
	next := expected
	next.DismissedAt = &dismissedAt
	valueJSON, err := json.Marshal(next)
	if err != nil {
		return false, fmt.Errorf("failed to serialize metadata value: %w", err)
	}
	now := time.Now().UTC()
	driver := r.db.DriverName()
	message := dialect.JSONExtractPath(driver, "metadata", models.SessionMetaKeyLastAgentError, "message")
	occurredAt := dialect.JSONExtractPath(driver, "metadata", models.SessionMetaKeyLastAgentError, "occurred_at")
	equivalentTime := "julianday(" + occurredAt + ") = julianday(?)"
	if dialect.IsPostgres(driver) {
		equivalentTime = "(" + occurredAt + ")::timestamptz = ?::timestamptz"
	}
	query := metadataKeyUpdateQuery("task_sessions", driver) +
		" AND " + message + " = ? AND (" + occurredAt + " = ? OR " + equivalentTime + ")"
	args := metadataKeyUpdateArgs(driver, models.SessionMetaKeyLastAgentError, string(valueJSON), now, sessionID)
	expectedTime := expected.OccurredAt.UTC().Format(time.RFC3339Nano)
	args = append(args, expected.Message, expectedTime, expectedTime)
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, err
	}
	rows, _ := result.RowsAffected()
	return rows > 0, nil
}

// GetLastAgentMessage returns the content of the most recent agent message in a session.
func (r *Repository) GetLastAgentMessage(ctx context.Context, sessionID string) (string, error) {
	var content string
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT content FROM task_session_messages
		WHERE task_session_id = ? AND author_type = 'agent' AND type = 'message'
		ORDER BY created_at DESC LIMIT 1
	`), sessionID).Scan(&content)
	if err != nil {
		return "", err
	}
	return content, nil
}

// IncrementTaskSessionUsageTx adds the given deltas to the cumulative
// tokens / cost columns on task_sessions, including cached input tokens
// (tokens_cached_in mirrors office_cost_events.tokens_cached_in and is kept
// separate from tokens_in because it is priced differently). Surfaced on
// models.TaskSession and dto.TaskSessionDTO. internal/task/usage's writer is
// the sole production caller (docs/specs/task-cost-ledger/spec.md AC-10,
// AC-21) — it inserts a task_usage_events row and increments this rollup in
// one transaction (insertUsageEventAndRollup in this package), so this
// method is executed against tx when non-nil (falling back to r.db, the
// shared writer connection, when tx is nil).
func (r *Repository) IncrementTaskSessionUsageTx(
	ctx context.Context, tx *sqlx.Tx, sessionID string, tokensIn, tokensCachedIn, tokensOut, costSubcents int64,
) error {
	if sessionID == "" {
		return nil
	}
	var exec interface {
		ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
		Rebind(query string) string
	}
	if tx != nil {
		exec = tx
	} else {
		exec = r.db
	}
	_, err := exec.ExecContext(ctx, exec.Rebind(`
		UPDATE task_sessions
		   SET tokens_in        = COALESCE(tokens_in, 0)        + ?,
		       tokens_cached_in = COALESCE(tokens_cached_in, 0) + ?,
		       tokens_out       = COALESCE(tokens_out, 0)       + ?,
		       cost_subcents    = COALESCE(cost_subcents, 0)    + ?
		 WHERE id = ?
	`), tokensIn, tokensCachedIn, tokensOut, costSubcents, sessionID)
	return err
}

// UpdateTaskSessionBaseCommit updates the base_commit_sha for a session.
// This is called after agent launch to capture the HEAD commit at session start.
func (r *Repository) UpdateTaskSessionBaseCommit(ctx context.Context, id string, baseCommitSHA string) error {
	now := time.Now().UTC()
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_sessions SET base_commit_sha = ?, updated_at = ? WHERE id = ?
	`), baseCommitSHA, now, id)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("%w: agent session not found: %s", models.ErrTaskSessionNotFound, id)
	}
	return nil
}

// UpdateTaskSessionLastReadMessageID persists messageID as the session's
// read cursor — deliberately a narrow single-column write (like
// RenameTaskSession/UpdateTaskSessionBaseCommit) so it never collides with a
// concurrent metadata or full-row write, and vice versa.
//
// The write is monotonic: it only advances the cursor when messageID is not
// older than the currently persisted one, comparing each message's
// (created_at, id), with created_at compared at microsecond precision through
// dialect.NormalizedMicrosecond. This is the same key the unread derivation uses
// (statussummary.UnreadRank), so the cursor never sits on a different side of a
// message than the unread walk. Messages sharing a microsecond are ordered by id.
// The guard compares through dialect.NormalizedMicrosecond on both drivers, so
// it holds on SQLite and Postgres alike. It does not depend on rowid ordering.
// This guards against out-of-order delivery — e.g. two overlapping mark-read requests
// where the response for an older message is processed after a newer one —
// silently regressing last_read_message_id and resurrecting the "New"
// divider over transcript the user already read. A cursor referencing a
// message that no longer exists (deleted) is treated as having no rank, so
// the guard never wedges: NOT EXISTS is satisfied and the update proceeds.
func (r *Repository) UpdateTaskSessionLastReadMessageID(ctx context.Context, id, messageID string) error {
	now := time.Now().UTC()
	driver := r.db.DriverName()
	nmCur := dialect.NormalizedMicrosecond(driver, "cur.created_at")
	nmIncoming := dialect.NormalizedMicrosecond(driver, "incoming.created_at")
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_sessions
		   SET last_read_message_id = ?, updated_at = ?
		 WHERE id = ?
		   AND (
		         last_read_message_id IS NULL OR last_read_message_id = ''
		         OR NOT EXISTS (
		              SELECT 1 FROM task_session_messages cur, task_session_messages incoming
		               WHERE cur.id = task_sessions.last_read_message_id
		                 AND incoming.id = ?
		                 AND (
		                       `+nmCur+` > `+nmIncoming+`
		                       OR (`+nmCur+` = `+nmIncoming+` AND cur.id > incoming.id)
		                     )
		            )
		       )
	`), messageID, now, id, messageID)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows > 0 {
		return nil
	}
	// No row was updated — either the session doesn't exist, or the guard
	// above correctly rejected a stale/out-of-order cursor (messageID is not
	// newer than what's already persisted). Distinguish the two so a stale
	// update is a silent no-op rather than a spurious not-found error.
	var exists int
	err = r.db.QueryRowContext(ctx, r.db.Rebind(`SELECT 1 FROM task_sessions WHERE id = ?`), id).Scan(&exists)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: agent session not found: %s", models.ErrTaskSessionNotFound, id)
		}
		return err
	}
	return nil
}

// ResetTaskSessionBasesForRepository rewrites base_branch and clears
// base_commit_sha on every task_session belonging to (taskID, repositoryID).
// Used by service.UpdateRepositoryBaseBranch after the changes-panel
// "Compare against" picker changes the recorded base.
//
// Clearing base_commit_sha matters because git_handlers.computeGitCommits and
// computeCumulativeDiff read it first and only fall back to the live
// agentctl GetGitStatus().BaseCommit (which now resolves against the new
// base_branch via Phase 1) when the column is empty. Without this reset the
// task-card stat counts would refresh against the new base while the
// commits panel + cumulative diff would keep filtering against the OLD
// commit snapshot — visible to users as "Commits section disappeared
// after I changed the base".
//
// Returns the number of sessions touched so callers can log / no-op when
// the task has no sessions yet.
func (r *Repository) ResetTaskSessionBasesForRepository(ctx context.Context, taskID, repositoryID, baseBranch string) (int64, error) {
	if taskID == "" {
		return 0, fmt.Errorf("task_id is required")
	}
	if repositoryID == "" {
		return 0, fmt.Errorf("repository_id is required")
	}
	return resetTaskSessionBases(ctx, r.db, taskID, repositoryID, baseBranch)
}

func resetTaskSessionBases(ctx context.Context, exec sqlx.ExtContext, taskID, repositoryID, baseBranch string) (int64, error) {
	result, err := exec.ExecContext(ctx, exec.Rebind(`
		UPDATE task_sessions
		SET base_branch = ?, base_commit_sha = '', updated_at = ?
		WHERE task_id = ? AND repository_id = ?
	`), baseBranch, time.Now().UTC(), taskID, repositoryID)
	if err != nil {
		return 0, err
	}
	rows, _ := result.RowsAffected()
	return rows, nil
}

// ListTaskSessions returns all agent sessions for a task
func (r *Repository) ListTaskSessions(ctx context.Context, taskID string) ([]*models.TaskSession, error) {
	ctx, span := tracing.Tracer("kandev-db").Start(ctx, "db.ListTaskSessions")
	defer span.End()
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(
		`SELECT `+taskSessionSelectCols+` `+taskSessionFromClause+` WHERE ts.task_id = ? ORDER BY ts.started_at DESC`,
	), taskID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	sessions, err := r.scanTaskSessions(ctx, rows)
	if err != nil {
		return nil, err
	}
	return r.loadWorktreesBatch(ctx, sessions)
}

// ListTaskSessionsForPlugin applies the cross-task session filters in SQL.
// The plugin Host asks for one row past its page size; the extra row lets it
// report HasMore without loading every task's sessions into memory.
func (r *Repository) ListTaskSessionsForPlugin(ctx context.Context, filter models.PluginSessionFilter) ([]*models.TaskSession, error) {
	ctx, span := tracing.Tracer("kandev-db").Start(ctx, "db.ListTaskSessionsForPlugin")
	defer span.End()

	limit := filter.Limit
	if limit <= 0 {
		limit = 200
	}
	if limit > sqliteMaxHostParams-8 {
		limit = sqliteMaxHostParams - 8
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	query := `SELECT ` + taskSessionSelectCols + ` ` + taskSessionFromClause + `
		JOIN tasks t ON t.id = ts.task_id
		WHERE 1 = 1`
	args := make([]interface{}, 0, len(filter.WorkspaceIDs)+len(filter.TaskIDs)+len(filter.SessionIDs)+len(filter.States)+3)
	appendIn := func(column string, values []string) {
		placeholders, inArgs := buildInPlaceholders(values)
		query += " AND " + column + " IN (" + placeholders + ")"
		args = append(args, inArgs...)
	}
	if len(filter.WorkspaceIDs) > 0 {
		appendIn("t.workspace_id", filter.WorkspaceIDs)
	}
	if len(filter.TaskIDs) > 0 {
		appendIn("ts.task_id", filter.TaskIDs)
	}
	if len(filter.SessionIDs) > 0 {
		appendIn("ts.id", filter.SessionIDs)
	}
	if len(filter.States) > 0 {
		states := make([]string, len(filter.States))
		for i, state := range filter.States {
			states[i] = string(state)
		}
		appendIn("ts.state", states)
	}
	if filter.UpdatedSince != nil {
		query += " AND ts.updated_at >= ?"
		args = append(args, *filter.UpdatedSince)
	}
	if filter.ExcludeInternal {
		query += " AND " + excludeConfigModePredicate(r.ro.DriverName(), "t.metadata")
		query += andNotAutomationOriginT
	}
	query += " ORDER BY ts.started_at DESC, ts.id ASC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)

	if len(args) > sqliteMaxHostParams {
		return nil, fmt.Errorf("plugin session filter has too many values")
	}
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	sessions, err := r.scanTaskSessions(ctx, rows)
	if err != nil {
		return nil, err
	}
	return r.loadWorktreesBatch(ctx, sessions)
}

// ListTaskSessionsByTaskEnvironment returns every session bound to an
// environment, including inherited sessions whose task differs from the
// environment owner's task. The environment binding, rather than task row
// ownership, is the source-selection boundary for shared workspaces.
func (r *Repository) ListTaskSessionsByTaskEnvironment(ctx context.Context, environmentID string) ([]*models.TaskSession, error) {
	ctx, span := tracing.Tracer("kandev-db").Start(ctx, "db.ListTaskSessionsByTaskEnvironment")
	defer span.End()
	if environmentID == "" {
		return []*models.TaskSession{}, nil
	}
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(
		`SELECT `+taskSessionSelectCols+` `+taskSessionFromClause+` WHERE ts.task_environment_id = ? ORDER BY ts.started_at DESC`,
	), environmentID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	sessions, err := r.scanTaskSessions(ctx, rows)
	if err != nil {
		return nil, err
	}
	return r.loadWorktreesBatch(ctx, sessions)
}

// GetTaskSessionWorkspacePathsByTaskEnvironment returns only the raw workspace
// paths recorded on session rows bound to an environment. It deliberately does
// not use the effective environment projection because an empty or historical
// session path must remain distinguishable from the canonical path.
func (r *Repository) GetTaskSessionWorkspacePathsByTaskEnvironment(ctx context.Context, environmentID string) (map[string]string, error) {
	paths := make(map[string]string)
	if environmentID == "" {
		return paths, nil
	}
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT id, workspace_path
		FROM task_sessions
		WHERE task_environment_id = ?
	`), environmentID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var sessionID string
		var workspacePath sql.NullString
		if err := rows.Scan(&sessionID, &workspacePath); err != nil {
			return nil, err
		}
		paths[sessionID] = workspacePath.String
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return paths, nil
}

// HasWorkingTaskSession reports whether any session is starting or running.
func (r *Repository) HasWorkingTaskSession(ctx context.Context) (bool, error) {
	var exists bool
	err := r.ro.GetContext(ctx, &exists, `SELECT EXISTS (SELECT 1 FROM task_sessions WHERE state IN ('STARTING', 'RUNNING'))`)
	return exists, err
}

// ListActiveTaskSessions returns all active agent sessions across all tasks
func (r *Repository) ListActiveTaskSessions(ctx context.Context) ([]*models.TaskSession, error) {
	ctx, span := tracing.Tracer("kandev-db").Start(ctx, "db.ListActiveTaskSessions")
	defer span.End()
	rows, err := r.ro.QueryContext(ctx,
		`SELECT `+taskSessionSelectCols+` `+taskSessionFromClause+` WHERE ts.state IN ('CREATED', 'STARTING', 'RUNNING', 'WAITING_FOR_INPUT') ORDER BY ts.started_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	sessions, err := r.scanTaskSessions(ctx, rows)
	if err != nil {
		return nil, err
	}
	return r.loadWorktreesBatch(ctx, sessions)
}

// ListFixedProfileWaitSessions selects active sessions with a circuit wait marker.
func (r *Repository) ListFixedProfileWaitSessions(ctx context.Context) ([]*models.TaskSession, error) {
	wait := dialect.JSONExtractIsNotNull(r.ro.DriverName(), "ts.metadata", "fixed_profile_resource_wait")
	automation := dialect.JSONExtractIsNotNull(r.ro.DriverName(), "ts.metadata", "fixed_profile_automation_wait")
	attempt := dialect.JSONExtractIsNotNull(r.ro.DriverName(), "ts.metadata", "fixed_profile_attempt_wait")
	rows, err := r.ro.QueryContext(ctx, `SELECT `+taskSessionSelectCols+` `+taskSessionFromClause+
		` WHERE ts.state IN ('CREATED', 'STARTING', 'RUNNING', 'WAITING_FOR_INPUT') AND (`+
		wait+` OR `+automation+` OR `+attempt+`)`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return r.scanTaskSessions(ctx, rows)
}

// ListLiveWorkspaceSessions returns every session across all tasks whose
// state is one of the five live states (CREATED, STARTING, RUNNING, IDLE,
// WAITING_FOR_INPUT), with each session's effective workspace_path
// (taskSessionSelectCols already prefers the linked task environment's path
// over the possibly-stale session column).
// It exists only for the orphan-reap ownership check: ListActiveTaskSessions
// omits IDLE deliberately for its own unrelated callers, and does not batch
// worktrees, which this check does not need.
func (r *Repository) ListLiveWorkspaceSessions(ctx context.Context) ([]*models.TaskSession, error) {
	ctx, span := tracing.Tracer("kandev-db").Start(ctx, "db.ListLiveWorkspaceSessions")
	defer span.End()
	rows, err := r.ro.QueryContext(ctx,
		`SELECT `+taskSessionSelectCols+` `+taskSessionFromClause+
			` WHERE ts.state IN ('CREATED', 'STARTING', 'RUNNING', 'IDLE', 'WAITING_FOR_INPUT')`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return r.scanTaskSessions(ctx, rows)
}

// ListActiveTaskSessionsByTaskID returns all active agent sessions for a specific task
func (r *Repository) ListActiveTaskSessionsByTaskID(ctx context.Context, taskID string) ([]*models.TaskSession, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(
		`SELECT `+taskSessionSelectCols+` `+taskSessionFromClause+` WHERE ts.task_id = ? AND ts.state IN ('CREATED', 'STARTING', 'RUNNING', 'WAITING_FOR_INPUT') ORDER BY ts.started_at DESC`,
	), taskID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	sessions, err := r.scanTaskSessions(ctx, rows)
	if err != nil {
		return nil, err
	}
	return r.loadWorktreesBatch(ctx, sessions)
}

// loadWorktreesBatch loads worktrees for multiple sessions in a single query.
func (r *Repository) loadWorktreesBatch(ctx context.Context, sessions []*models.TaskSession) ([]*models.TaskSession, error) {
	if len(sessions) == 0 {
		return sessions, nil
	}
	sessionIDs := make([]string, len(sessions))
	for i, s := range sessions {
		sessionIDs[i] = s.ID
	}
	worktreeMap, err := r.ListWorktreesBySessionIDs(ctx, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to batch-load session worktrees: %w", err)
	}
	for _, session := range sessions {
		session.Worktrees = worktreeMap[session.ID]
	}
	return sessions, nil
}

// BatchGetSessionsByTaskIDs returns all task_sessions for the given task IDs,
// grouped by task ID and ordered by started_at DESC within each task. The
// returned sessions carry their associated worktrees (loaded in one extra
// query). Used by callers that need primary session, session count, and
// session info for many tasks in one round trip (e.g. the workspace
// task-list endpoint) to avoid issuing one GetSession per task.
//
// Returns an empty map for an empty input. Chunks input larger than
// sqliteMaxHostParams to stay well below SQLite's compile-time placeholder
// limit.
func (r *Repository) BatchGetSessionsByTaskIDs(ctx context.Context, taskIDs []string) (map[string][]*models.TaskSession, error) {
	result := make(map[string][]*models.TaskSession, len(taskIDs))
	if len(taskIDs) == 0 {
		return result, nil
	}

	for _, chunk := range chunkIDs(taskIDs, sqliteMaxHostParams) {
		placeholders, args := buildInPlaceholders(chunk)
		query := `SELECT ` + taskSessionSelectCols + ` ` + taskSessionFromClause +
			` WHERE ts.task_id IN (` + placeholders + `) ORDER BY ts.task_id, ts.started_at DESC`
		rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query), args...)
		if err != nil {
			return nil, err
		}
		sessions, scanErr := r.scanTaskSessions(ctx, rows)
		_ = rows.Close()
		if scanErr != nil {
			return nil, scanErr
		}
		sessions, err = r.loadWorktreesBatch(ctx, sessions)
		if err != nil {
			return nil, err
		}
		for _, s := range sessions {
			result[s.TaskID] = append(result[s.TaskID], s)
		}
	}
	return result, nil
}

func (r *Repository) HasActiveTaskSessionsByAgentProfile(ctx context.Context, agentProfileID string) (bool, error) {
	var exists int
	// Exclude ephemeral tasks (quick chat, config chat) - they shouldn't block profile deletion.
	// Automation runs are excluded only where they are parked: a finished run
	// rests in WAITING_FOR_INPUT so it stays answerable, and counting those would
	// let one nightly report block its agent profile from ever being deleted. A
	// run that is still working is using the profile now and blocks like any
	// other task — see GetActiveTaskInfoByAgentProfile for the same split.
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT 1 FROM task_sessions ts
		JOIN tasks t ON ts.task_id = t.id
		WHERE ts.agent_profile_id = ?
		  AND ts.state IN ('CREATED', 'STARTING', 'RUNNING', 'WAITING_FOR_INPUT')
		  AND t.is_ephemeral = 0
		  AND NOT (COALESCE(t.origin, '') = '`+models.TaskOriginAutomationRun+`'
		           AND ts.state = 'WAITING_FOR_INPUT')
		LIMIT 1
	`), agentProfileID).Scan(&exists)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

// HasTaskSessionsByAgentProfile reports whether a profile has any persisted
// session, including completed sessions used as evidence of prior agent use.
func (r *Repository) HasTaskSessionsByAgentProfile(ctx context.Context, agentProfileID string) (bool, error) {
	var exists int
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT 1 FROM task_sessions
		WHERE agent_profile_id = ? OR execution_profile_id = ?
		LIMIT 1
	`), agentProfileID, agentProfileID).Scan(&exists)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func (r *Repository) GetActiveTaskInfoByAgentProfile(ctx context.Context, agentProfileID string) ([]agentdto.ActiveTaskInfo, error) {
	// This list is "what is blocking this deletion", and automation runs sit on
	// both sides of that question.
	//
	// A run that is CREATED, STARTING or RUNNING is using the profile right now.
	// Deleting it out from under live work is the same failure as for any other
	// task, so it blocks — the row names a task the user cannot find on a board,
	// but the alternative is a silent kill.
	//
	// A run parked in WAITING_FOR_INPUT is different. That is where every
	// finished automation run comes to rest, by design, so counting those would
	// let one nightly report block its profile's deletion forever. Those are
	// excluded, which makes them non-resumable if the profile goes: replying to
	// an old run afterwards fails. That is the accepted trade — see
	// docs/specs/office/requirements/automations-settings.md.
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT t.id, t.title, t.is_ephemeral, t.workspace_id, COALESCE(w.name, ''), activity.state, activity.updated_at
		FROM tasks t
		JOIN task_sessions activity ON activity.task_id = t.id
		  AND activity.state IN ('CREATED', 'STARTING', 'RUNNING', 'WAITING_FOR_INPUT')
		LEFT JOIN workspaces w ON w.id = t.workspace_id
		WHERE EXISTS (
			SELECT 1
			FROM task_sessions blocker
			WHERE blocker.task_id = t.id
			  AND blocker.agent_profile_id = ?
			  AND blocker.state IN ('CREATED', 'STARTING', 'RUNNING', 'WAITING_FOR_INPUT')
			  AND NOT (COALESCE(t.origin, '') = '`+models.TaskOriginAutomationRun+`'
			           AND blocker.state = 'WAITING_FOR_INPUT')
		)
	`), agentProfileID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := make([]agentdto.ActiveTaskInfo, 0)
	indexByTaskID := make(map[string]int)
	for rows.Next() {
		var info agentdto.ActiveTaskInfo
		var sessionState string
		var lastActiveAt time.Time
		if err := rows.Scan(
			&info.TaskID,
			&info.TaskTitle,
			&info.IsEphemeral,
			&info.WorkspaceID,
			&info.WorkspaceName,
			&sessionState,
			&lastActiveAt,
		); err != nil {
			return nil, err
		}
		if index, ok := indexByTaskID[info.TaskID]; ok {
			current := &result[index]
			if agentProfileBlockerSessionStateRank(sessionState) > agentProfileBlockerSessionStateRank(current.SessionState) {
				current.SessionState = sessionState
			}
			if lastActiveAt.After(current.LastActiveAt) {
				current.LastActiveAt = lastActiveAt
			}
			continue
		}
		info.SessionState = sessionState
		info.LastActiveAt = lastActiveAt
		indexByTaskID[info.TaskID] = len(result)
		result = append(result, info)
	}
	return result, rows.Err()
}

func agentProfileBlockerSessionStateRank(state string) int {
	switch state {
	case string(models.TaskSessionStateRunning):
		return 4
	case string(models.TaskSessionStateStarting):
		return 3
	case string(models.TaskSessionStateWaitingForInput):
		return 2
	case string(models.TaskSessionStateCreated):
		return 1
	default:
		return 0
	}
}

func (r *Repository) HasActiveTaskSessionsByEnvironment(ctx context.Context, environmentID string) (bool, error) {
	var exists int
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT 1 FROM task_sessions
		WHERE environment_id = ? AND state IN ('CREATED', 'STARTING', 'RUNNING', 'WAITING_FOR_INPUT')
		LIMIT 1
	`), environmentID).Scan(&exists)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

// IDLE sessions are resumable and still use the environment, so they keep it
// shared. This matches HasActiveTaskSessionsByRepository.
func (r *Repository) HasActiveTaskSessionsByTaskEnvironmentExcludingTask(ctx context.Context, taskEnvironmentID, taskID string) (bool, error) {
	var exists int
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT 1 FROM task_sessions
		WHERE task_environment_id = ?
			AND task_id != ?
			AND state IN ('CREATED', 'STARTING', 'RUNNING', 'IDLE', 'WAITING_FOR_INPUT')
		LIMIT 1
	`), taskEnvironmentID, taskID).Scan(&exists)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func (r *Repository) FindActiveTaskSessionTaskIDByTaskEnvironmentExcludingTask(ctx context.Context, taskEnvironmentID, taskID string) (string, error) {
	var borrowerTaskID string
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT task_id FROM task_sessions
		WHERE task_environment_id = ?
			AND task_id != ?
			AND state IN ('CREATED', 'STARTING', 'RUNNING', 'WAITING_FOR_INPUT')
		ORDER BY updated_at DESC
		LIMIT 1
	`), taskEnvironmentID, taskID).Scan(&borrowerTaskID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return borrowerTaskID, err
}

func (r *Repository) HasActiveTaskSessionsByRepository(ctx context.Context, repositoryID string) (bool, error) {
	var exists int
	// Only sessions of live (non-archived) tasks count; archived tasks never
	// block repository deletion. IDLE sessions are resumable and must
	// preserve their repository rows.
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT 1
		FROM task_sessions s
		INNER JOIN task_repositories tr ON tr.task_id = s.task_id
		INNER JOIN tasks t ON t.id = s.task_id
		WHERE s.state IN ('CREATED', 'STARTING', 'RUNNING', 'IDLE', 'WAITING_FOR_INPUT')
			AND tr.repository_id = ?
			AND t.archived_at IS NULL
		LIMIT 1
	`), repositoryID).Scan(&exists)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func (r *Repository) CountActiveTaskSessionsByRepository(ctx context.Context, repositoryID string) (int, error) {
	var count int
	// Counts only sessions of live (non-archived) tasks, including resumable
	// IDLE sessions, matching HasActiveTaskSessionsByRepository.
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT COUNT(*)
		FROM task_sessions s
		INNER JOIN task_repositories tr ON tr.task_id = s.task_id
		INNER JOIN tasks t ON t.id = s.task_id
		WHERE s.state IN ('CREATED', 'STARTING', 'RUNNING', 'IDLE', 'WAITING_FOR_INPUT')
			AND tr.repository_id = ?
			AND t.archived_at IS NULL
	`), repositoryID).Scan(&count)
	if err != nil {
		return 0, err
	}
	return count, nil
}

// DeleteEphemeralTasksByAgentProfile deletes configuration chats (and their
// sessions) that use the specified agent profile. Ordinary Quick Chats remain
// available after profile deletion.
func (r *Repository) DeleteEphemeralTasksByAgentProfile(ctx context.Context, agentProfileID string) (int64, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	configChatPredicate := "NOT (" + excludeConfigModePredicate(r.db.DriverName(), "t.metadata") + ")"
	var taskIDs []string
	if err := tx.SelectContext(ctx, &taskIDs, r.db.Rebind(`
		SELECT DISTINCT t.id
		FROM tasks t
		INNER JOIN task_sessions s ON s.task_id = t.id
		WHERE t.is_ephemeral = 1
		  AND `+configChatPredicate+`
		  AND s.agent_profile_id = ?
		ORDER BY t.id
	`), agentProfileID); err != nil {
		return 0, err
	}

	type candidate struct {
		taskID     string
		sessionIDs []string
	}
	candidates := make([]candidate, 0, len(taskIDs))
	for _, taskID := range taskIDs {
		if err := r.managedDeletionBarrierTx(ctx, tx, taskID); err != nil {
			return 0, err
		}
		if err := r.lockTaskRowInTx(ctx, tx, taskID); err != nil {
			if errors.Is(err, ErrTaskNotFound) {
				continue
			}
			return 0, fmt.Errorf("guard ephemeral task %s: %w", taskID, err)
		}
		var stillEligible bool
		if err := tx.GetContext(ctx, &stillEligible, r.db.Rebind(`
			SELECT EXISTS (
				SELECT 1
				FROM tasks t
				INNER JOIN task_sessions s ON s.task_id = t.id
				WHERE t.id = ? AND t.is_ephemeral = 1 AND `+configChatPredicate+` AND s.agent_profile_id = ?
			)
		`), taskID, agentProfileID); err != nil {
			return 0, err
		}
		if !stillEligible {
			continue
		}
		sessions, err := r.taskQueueSessionsInTx(ctx, tx, taskID)
		if err != nil {
			return 0, err
		}
		if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), sessions...); err != nil {
			return 0, fmt.Errorf("lock ephemeral task sessions %s: %w", taskID, err)
		}
		candidates = append(candidates, candidate{taskID: taskID, sessionIDs: sessions})
	}

	var deleted int64
	for _, item := range candidates {
		removed, err := r.deleteEphemeralTaskForProfileTx(ctx, tx, item.taskID, agentProfileID)
		if err != nil {
			return 0, err
		}
		if !removed {
			continue
		}
		deleted++
		if err := r.purgePromptSequencesForSessionsTx(ctx, tx, item.sessionIDs); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return deleted, nil
}

func (r *Repository) deleteEphemeralTaskForProfileTx(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID, agentProfileID string,
) (bool, error) {
	identities, err := r.agentDeliverySessionIdentitiesInTx(ctx, tx, taskID)
	if err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM tasks
		WHERE id = ? AND is_ephemeral = 1 AND NOT (`+excludeConfigModePredicate(r.db.DriverName(), "metadata")+`)
		  AND EXISTS (
			SELECT 1 FROM task_sessions
			WHERE task_id = ? AND agent_profile_id = ?
		  )
	`), taskID, taskID, agentProfileID)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil || rows == 0 {
		return rows > 0, err
	}
	if err := r.lockAgentDeliverySessionIdentitiesTx(ctx, tx, identities); err != nil {
		return false, err
	}
	if err := r.insertAgentDeliveryRetirementJobsTx(ctx, tx, identities); err != nil {
		return false, err
	}
	return true, nil
}

// scanTaskSessions is a helper to scan multiple agent session rows
func (r *Repository) scanTaskSessions(ctx context.Context, rows *sql.Rows) ([]*models.TaskSession, error) {
	var result []*models.TaskSession
	for rows.Next() {
		session, err := scanTaskSessionRow(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, session)
	}
	return result, rows.Err()
}

// scanTaskSessionRow scans a single row into a TaskSession, applying all field mappings and JSON unmarshalling.
func scanTaskSessionRow(rows *sql.Rows) (*models.TaskSession, error) {
	session := &models.TaskSession{}
	var state string
	var metadataJSON string
	var agentProfileSnapshotJSON string
	var executorSnapshotJSON string
	var environmentSnapshotJSON string
	var repositorySnapshotJSON string
	var completedAt sql.NullTime
	var isPrimary int
	var isPassthrough int
	var reviewStatus sql.NullString
	var agentProfileID sql.NullString
	var name sql.NullString
	var lastReadMessageID sql.NullString
	var copilotManagedPluginsWarningAt sql.NullTime
	var stateLayout sql.NullString
	var executorProfileName string

	err := rows.Scan(
		&session.ID, &session.TaskID, &session.QueueIncarnationID,
		&session.AgentExecutionID, &session.ContainerID, &session.ExecutionRuntime, &agentProfileID,
		&session.ExecutionProfileID, &session.RouteGeneration, &session.RouteState, &session.RouteReason, &session.DownstreamACPSessionID, &stateLayout,
		&session.ExecutorID, &session.ExecutorProfileID, &executorProfileName, &session.EnvironmentID,
		&session.RepositoryID, &session.BaseBranch, &session.BaseCommitSHA, &session.WorkspacePath,
		&session.AgentWorkspacePath,
		&agentProfileSnapshotJSON, &executorSnapshotJSON, &environmentSnapshotJSON, &repositorySnapshotJSON,
		&state, &session.ErrorMessage, &metadataJSON, &session.StartedAt, &completedAt, &session.UpdatedAt,
		&isPrimary, &reviewStatus, &isPassthrough, &session.TaskEnvironmentID, &name, &lastReadMessageID,
		&copilotManagedPluginsWarningAt,
		&session.CostSubcents, &session.TokensIn, &session.TokensCachedIn, &session.TokensOut, &session.ExecutorActorUserID, &session.AdmittedExecutionGrade, &session.AdmittedExecutionGradeKnown,
	)
	if err != nil {
		return nil, err
	}

	session.State = models.TaskSessionState(state)
	session.IsPrimary = isPrimary == 1
	session.IsPassthrough = isPassthrough == 1
	if stateLayout.Valid {
		session.StateLayout = models.TaskSessionStateLayout(stateLayout.String)
		session.StateLayoutKnown = true
	}
	if reviewStatus.Valid {
		session.ReviewStatus = models.ReviewStatus(reviewStatus.String)
	}
	if agentProfileID.Valid {
		session.AgentProfileID = agentProfileID.String
	}
	if name.Valid {
		session.Name = name.String
	}
	if lastReadMessageID.Valid {
		session.LastReadMessageID = lastReadMessageID.String
	}
	if copilotManagedPluginsWarningAt.Valid {
		session.CopilotManagedPluginsWarningAt = &copilotManagedPluginsWarningAt.Time
	}
	if completedAt.Valid {
		session.CompletedAt = &completedAt.Time
	}

	if err := unmarshalSessionSnapshots(session, metadataJSON, agentProfileSnapshotJSON,
		executorSnapshotJSON, environmentSnapshotJSON, repositorySnapshotJSON); err != nil {
		return nil, err
	}
	setSessionExecutorProfileName(session, executorProfileName)

	return session, nil
}

func setSessionExecutorProfileName(session *models.TaskSession, name string) {
	if session == nil || name == "" {
		return
	}
	if session.ExecutorSnapshot == nil {
		session.ExecutorSnapshot = make(map[string]interface{})
	}
	session.ExecutorSnapshot["executor_profile_name"] = name
}

// unmarshalSessionSnapshots deserializes all JSON snapshot fields into the session struct.
func unmarshalSessionSnapshots(
	session *models.TaskSession,
	metadataJSON, agentProfileSnapshotJSON, executorSnapshotJSON, environmentSnapshotJSON, repositorySnapshotJSON string,
) error {
	if err := unmarshalSessionJSON(metadataJSON, &session.Metadata, "agent session metadata"); err != nil {
		return err
	}
	if err := unmarshalSessionJSON(agentProfileSnapshotJSON, &session.AgentProfileSnapshot, "agent profile snapshot"); err != nil {
		return err
	}
	if err := unmarshalSessionJSON(executorSnapshotJSON, &session.ExecutorSnapshot, "executor snapshot"); err != nil {
		return err
	}
	if err := unmarshalSessionJSON(environmentSnapshotJSON, &session.EnvironmentSnapshot, "environment snapshot"); err != nil {
		return err
	}
	return unmarshalSessionJSON(repositorySnapshotJSON, &session.RepositorySnapshot, "repository snapshot")
}

// queueSessionLockTablePresent reports whether queue mutations can participate
// in this task transaction. Some repository unit tests intentionally omit the
// message queue schema; production databases always include it.
func (r *Repository) queueSessionLockTablePresent(ctx context.Context) (bool, error) {
	return db.TableExistsContext(ctx, r.db, "queue_session_locks")
}

// DeleteTaskSession deletes the exact session incarnation and its pending queue
// rows. The session identity fences delayed deletion from removing a replacement
// that reuses the same textual session ID.
func (r *Repository) DeleteTaskSession(ctx context.Context, session *models.TaskSession) error {
	_, err := r.DeleteTaskSessionWithAttachments(ctx, session)
	return err
}

// DeleteTaskSessionWithAttachments also returns claimed attachment descriptors
// whose registry rows were removed, allowing the service layer to remove their
// private bytes after the transaction commits.
func (r *Repository) DeleteTaskSessionWithAttachments(
	ctx context.Context,
	session *models.TaskSession,
) ([]*models.TaskMessageAttachment, error) {
	if session == nil || session.ID == "" || session.TaskID == "" || session.QueueIncarnationID == "" {
		return nil, errors.New("task session identity is required")
	}
	usagePreserved := false
	usageDeleted := false
	if r.usageHistoryLifecycle != nil && r.usageHistoryIsEnabled() {
		if err := r.usageHistoryLifecycle.PreserveSessionUsage(ctx, session.TaskID, session.ID, session.QueueIncarnationID); err != nil {
			return nil, fmt.Errorf("preserve task session usage before pruning: %w", err)
		}
		usagePreserved = true
		defer func() {
			if usagePreserved && !usageDeleted {
				_ = r.usageHistoryLifecycle.ReleaseSessionUsage(context.Background(), session.TaskID, session.ID, session.QueueIncarnationID)
			}
		}()
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.confirmTaskSessionDeletionIdentityTx(ctx, tx, session); err != nil {
		return nil, err
	}
	// Malformed private warning data must not block session deletion.
	if _, err := r.removeTaskInterruptedSessionTx(
		ctx, tx, session.TaskID, session.ID, session.QueueIncarnationID,
	); err != nil && !errors.Is(err, errMalformedTaskInterruptionEntries) {
		return nil, fmt.Errorf("remove deleted session interruption marker: %w", err)
	}
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), session.ID); err != nil {
		return nil, err
	}
	if err := lockAgentDeliveryWrites(ctx, tx, r.db.DriverName(), []string{session.ID}, nil); err != nil {
		return nil, err
	}
	var environmentID string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT COALESCE(task_environment_id, '') FROM task_sessions WHERE id = ?`), session.ID).Scan(&environmentID); err != nil {
		return nil, fmt.Errorf("load deleted session environment: %w", err)
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, environmentID); err != nil {
		return nil, err
	}
	if err := r.StageTurnHistoryCleanupForSession(ctx, tx, session.ID); err != nil {
		return nil, err
	}
	if r.usageHistoryLifecycle != nil {
		if err := r.usageHistoryLifecycle.CompleteSessionUsageTx(ctx, tx, session.TaskID, session.ID, session.QueueIncarnationID); err != nil {
			return nil, fmt.Errorf("detach retained usage before session prune: %w", err)
		}
	}
	deletedAttachments, err := r.purgeTaskSessionStateTx(ctx, tx, session)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_workflow_session_bindings
		SET session_id = NULL, updated_at = ?
		WHERE session_id = ?
	`), r.nowUTC(), session.ID); err != nil {
		if !db.IsMissingTableError(err) {
			return nil, fmt.Errorf("clear workflow session binding: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	usageDeleted = true
	r.notifyTaskSessionQueuePurged(ctx, session.TaskID, session.ID)
	return deletedAttachments, nil
}

// Task Session Worktree operations
func (r *Repository) confirmTaskSessionDeletionIdentityTx(
	ctx context.Context,
	tx *sqlx.Tx,
	session *models.TaskSession,
) error {
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET updated_at = updated_at WHERE id = ?
	`), session.TaskID); err != nil {
		return fmt.Errorf("lock deleted session task: %w", err)
	}
	var found string
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT id
		FROM task_sessions
		WHERE id = ? AND task_id = ? AND queue_incarnation_id = ?
	`), session.ID, session.TaskID, session.QueueIncarnationID).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("agent session not found: %s", session.ID)
	}
	if err != nil {
		return fmt.Errorf("confirm deleted session identity: %w", err)
	}
	return nil
}

func (r *Repository) purgeTaskSessionStateTx(
	ctx context.Context,
	tx *sqlx.Tx,
	session *models.TaskSession,
) ([]*models.TaskMessageAttachment, error) {
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), session.ID); err != nil {
		return nil, err
	}
	if err := r.retireAgentDeliverySessionsTx(ctx, tx, []agentDeliverySessionIdentity{{
		sessionID: session.ID, incarnationID: session.QueueIncarnationID,
	}}); err != nil {
		return nil, err
	}

	if err := r.releaseRuntimeReferenceUnlessRunningIn(ctx, tx, session.ID); err != nil {
		return nil, err
	}
	identity := messagequeue.QueueSessionIdentity{
		TaskID:               session.TaskID,
		SessionID:            session.ID,
		SessionIncarnationID: session.QueueIncarnationID,
	}
	if err := messagequeue.DeleteSessionInTransaction(ctx, tx, r.db, identity); err != nil {
		if !db.IsMissingTableError(err) {
			return nil, fmt.Errorf("purge deleted session queue: %w", err)
		}
	}
	if err := r.retainDeletedSessionIntervalsTx(ctx, tx, session.TaskID, session.ID); err != nil {
		return nil, err
	}
	deletedAttachments, err := r.deleteUnreferencedSessionAttachmentClaimsTx(ctx, tx, session.TaskID, session.ID)
	if err != nil {
		return nil, fmt.Errorf("purge deleted session attachment claims: %w", err)
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM task_sessions
		WHERE id = ? AND task_id = ? AND queue_incarnation_id = ?
	`), session.ID, session.TaskID, session.QueueIncarnationID)
	if err != nil {
		return nil, err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return nil, fmt.Errorf("agent session not found: %s", session.ID)
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM task_session_prompt_seq WHERE task_session_id = ?`), session.ID); err != nil {
		if !db.IsMissingTableError(err) {
			return nil, fmt.Errorf("purge prompt history for session %s: %w", session.ID, err)
		}
	}
	_, _ = tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM task_session_background_action_receipts WHERE session_id = ?`), session.ID)
	_, _ = tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM task_session_background_runs WHERE session_id = ?`), session.ID)
	_, _ = tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM task_session_background_work WHERE session_id = ?`), session.ID)
	return deletedAttachments, nil
}

func (r *Repository) purgeTaskPromptSequenceTx(ctx context.Context, tx *sqlx.Tx, taskID string, sessions []string) error {
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), sessions...); err != nil {
		return fmt.Errorf("lock prompt sequence sessions for task %s: %w", taskID, err)
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM task_session_prompt_seq
		WHERE task_session_id IN (SELECT id FROM task_sessions WHERE task_id = ?)
	`), taskID); err != nil {
		return fmt.Errorf("purge prompt sequences for task %s: %w", taskID, err)
	}
	return nil
}

// purgePromptSequencesForSessionsTx assumes the caller holds the turn-write
// lock for each session through its owning task/session deletion.
func (r *Repository) purgePromptSequencesForSessionsTx(ctx context.Context, tx *sqlx.Tx, sessionIDs []string) error {
	if len(sessionIDs) == 0 {
		return nil
	}
	for _, chunk := range chunkIDs(sessionIDs, sqliteMaxHostParams) {
		placeholders, args := buildInPlaceholders(chunk)
		query := fmt.Sprintf(`DELETE FROM task_session_prompt_seq WHERE task_session_id IN (%s)`, placeholders)
		if _, err := tx.ExecContext(ctx, r.db.Rebind(query), args...); err != nil {
			return fmt.Errorf("purge prompt sequences for deleted sessions: %w", err)
		}
	}
	return nil
}

//
// Sessions reference worktrees only through task_sessions.task_environment_id;
// the physical worktree records live on task_environment_repos (owned by the
// task environment, not the session). All session-scoped queries below join
// through that link.

// envRepoSelectCols is the SELECT projection for a task_environment_repos row
// in session-scoped worktree queries.
const envRepoSelectCols = `
	ter.id, ter.task_environment_id, ter.repository_id,
	COALESCE(ter.workspace_relative_path, ''), COALESCE(ter.branch_slug, ''), COALESCE(ter.worktree_id, ''),
	COALESCE(ter.worktree_path, ''), COALESCE(ter.worktree_branch, ''),
	COALESCE(ter.worktree_branch_owner, 'unknown'), COALESCE(ter.worktree_integration_ref, ''),
	COALESCE(ter.worktree_recovery_head_sha, ''),
	COALESCE(ter.worktree_source_clone_path, ''), COALESCE(ter.worktree_source_common_dir, ''),
	ter.worktree_branch_compacted_at, COALESCE(ter.worktree_origin, 'kandev'),
	ter.position, COALESCE(ter.error_message, ''), ter.status,
	ter.created_at, ter.updated_at, ter.merged_at, ter.deleted_at`

// scanEnvRepoRow scans one task_environment_repos row into a
// models.TaskEnvironmentRepo.
func scanEnvRepoRow(scanner rowScanner) (*models.TaskEnvironmentRepo, error) {
	row := &models.TaskEnvironmentRepo{}
	var compactedAt, mergedAt, deletedAt sql.NullTime
	if err := scanner.Scan(
		&row.ID, &row.TaskEnvironmentID, &row.RepositoryID, &row.WorkspaceRelativePath, &row.BranchSlug,
		&row.WorktreeID, &row.WorktreePath, &row.WorktreeBranch,
		&row.WorktreeBranchOwner, &row.WorktreeIntegrationRef, &row.WorktreeRecoveryHeadSHA,
		&row.WorktreeSourceClonePath, &row.WorktreeSourceCommonDir, &compactedAt, &row.WorktreeOrigin, &row.Position,
		&row.ErrorMessage, &row.Status, &row.CreatedAt, &row.UpdatedAt,
		&mergedAt, &deletedAt,
	); err != nil {
		return nil, err
	}
	if compactedAt.Valid {
		t := compactedAt.Time
		row.WorktreeBranchCompactedAt = &t
	}
	if mergedAt.Valid {
		t := mergedAt.Time
		row.MergedAt = &t
	}
	if deletedAt.Valid {
		t := deletedAt.Time
		row.DeletedAt = &t
	}
	return row, nil
}

// rowScanner abstracts *sql.Row and *sql.Rows so env-repo rows scan through
// one helper.
type rowScanner interface {
	Scan(dest ...interface{}) error
}

// ListSessionWatchWorktrees returns ordered branch information for PR watches.
func (r *Repository) ListSessionWatchWorktrees(ctx context.Context, sessionID string) ([]models.SessionWatchWorktree, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT ter.repository_id, COALESCE(ter.worktree_branch, '')
		FROM task_environment_repos ter
		INNER JOIN task_sessions ts ON ts.task_environment_id = ter.task_environment_id
		WHERE ts.id = ? AND ter.deleted_at IS NULL AND ter.status = 'active'
		ORDER BY ter.position ASC, ter.created_at ASC
	`), sessionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var result []models.SessionWatchWorktree
	for rows.Next() {
		var row models.SessionWatchWorktree
		if err := rows.Scan(&row.RepositoryID, &row.WorktreeBranch); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

// ListTaskSessionWorktrees returns the active environment-repository rows of
// the session's task environment. Sessions sharing an environment observe the
// same worktrees.
func (r *Repository) ListTaskSessionWorktrees(ctx context.Context, sessionID string) ([]*models.TaskEnvironmentRepo, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+envRepoSelectCols+`
		FROM task_environment_repos ter
		INNER JOIN task_sessions ts ON ts.task_environment_id = ter.task_environment_id
		WHERE ts.id = ?
		  AND ter.deleted_at IS NULL
		  AND ter.status = 'active'
		ORDER BY ter.position ASC, ter.created_at ASC
	`), sessionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var repos []*models.TaskEnvironmentRepo
	for rows.Next() {
		row, err := scanEnvRepoRow(rows)
		if err != nil {
			return nil, err
		}
		repos = append(repos, row)
	}
	return repos, rows.Err()
}

// UpdateTaskSessionWorktreeBranch updates the cached worktree_branch for all
// repository rows of the session's task environment. Called when a branch
// switch or rename is detected in the live workspace so downstream consumers
// (PR watch reconciliation, branch listings) see the current branch rather
// than the value captured at worktree creation.
func (r *Repository) UpdateTaskSessionWorktreeBranch(ctx context.Context, sessionID, branch string) error {
	now := time.Now().UTC()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.ensureTaskSessionEnvironmentAvailableTx(ctx, tx, sessionID, ""); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_environment_repos SET worktree_branch = ?, updated_at = ?
		WHERE task_environment_id = (SELECT task_environment_id FROM task_sessions WHERE id = ?)
		  AND deleted_at IS NULL
		  AND status = 'active'
	`), branch, now, sessionID); err != nil {
		return err
	}
	return tx.Commit()
}

// UpdateTaskSessionWorktreeBranchByRepository updates the cached worktree_branch
// for one repository row in the session's environment. Use this for repo-scoped
// live git operations in multi-repo tasks so sibling repositories keep their
// branch snapshots.
func (r *Repository) UpdateTaskSessionWorktreeBranchByRepository(ctx context.Context, sessionID, repositoryID, branch string) error {
	now := time.Now().UTC()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.ensureTaskSessionEnvironmentAvailableTx(ctx, tx, sessionID, ""); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_environment_repos
		SET worktree_branch = ?, updated_at = ?
		WHERE task_environment_id = (SELECT task_environment_id FROM task_sessions WHERE id = ?)
		  AND repository_id = ?
		  AND deleted_at IS NULL
		  AND status = 'active'
	`), branch, now, sessionID, repositoryID); err != nil {
		return err
	}
	return tx.Commit()
}

// UpdateTaskSessionWorktreeBranchByWorktree updates exactly one worktree row.
// This is the repository-scoped variant needed when a task attaches multiple
// branches from the same repository.
func (r *Repository) UpdateTaskSessionWorktreeBranchByWorktree(ctx context.Context, sessionID, worktreeID, branch string) error {
	now := time.Now().UTC()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.ensureTaskSessionEnvironmentAvailableTx(ctx, tx, sessionID, ""); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_environment_repos
		SET worktree_branch = ?, updated_at = ?
		WHERE task_environment_id = (SELECT task_environment_id FROM task_sessions WHERE id = ?)
		  AND worktree_id = ?
		  AND deleted_at IS NULL
		  AND status = 'active'
	`), branch, now, sessionID, worktreeID); err != nil {
		return err
	}
	return tx.Commit()
}

// ListWorktreesBySessionIDs returns the active environment-repository rows for
// the given session IDs, grouped by session ID. This eliminates N+1 queries
// when loading worktrees for multiple sessions. Chunks input above
// sqliteMaxHostParams (500) because callers like loadWorktreesBatch — invoked
// from BatchGetSessionsByTaskIDs — can pass
// `chunk_size_tasks × avg_sessions_per_task` IDs, which crosses SQLite's
// SQLITE_MAX_VARIABLE_NUMBER (999 on older builds) at modest task volumes.
func (r *Repository) ListWorktreesBySessionIDs(ctx context.Context, sessionIDs []string) (map[string][]*models.TaskEnvironmentRepo, error) {
	result := make(map[string][]*models.TaskEnvironmentRepo, len(sessionIDs))
	if len(sessionIDs) == 0 {
		return result, nil
	}
	for _, chunk := range chunkIDs(sessionIDs, sqliteMaxHostParams) {
		if err := r.appendWorktreesForSessionChunk(ctx, chunk, result); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// appendWorktreesForSessionChunk runs the worktree SELECT for one chunk of
// session IDs and merges the rows into result. Extracted from
// ListWorktreesBySessionIDs so the public method stays inside the funlen cap
// after the chunking loop was added.
func (r *Repository) appendWorktreesForSessionChunk(
	ctx context.Context,
	sessionIDs []string,
	result map[string][]*models.TaskEnvironmentRepo,
) error {
	placeholders, args := buildInPlaceholders(sessionIDs)
	query := `SELECT ts.id AS session_id, ` + envRepoSelectCols + `
		FROM task_environment_repos ter
		INNER JOIN task_sessions ts ON ts.task_environment_id = ter.task_environment_id
		WHERE ts.id IN (` + placeholders + `)
		  AND ter.deleted_at IS NULL
		  AND ter.status = 'active'
		ORDER BY ter.position ASC, ter.created_at ASC`

	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var sessionID string
		var compactedAt, mergedAt, deletedAt sql.NullTime
		row := &models.TaskEnvironmentRepo{}
		if err := rows.Scan(&sessionID, &row.ID, &row.TaskEnvironmentID, &row.RepositoryID,
			&row.WorkspaceRelativePath, &row.BranchSlug, &row.WorktreeID, &row.WorktreePath, &row.WorktreeBranch,
			&row.WorktreeBranchOwner, &row.WorktreeIntegrationRef, &row.WorktreeRecoveryHeadSHA,
			&row.WorktreeSourceClonePath, &row.WorktreeSourceCommonDir, &compactedAt, &row.WorktreeOrigin,
			&row.Position, &row.ErrorMessage, &row.Status, &row.CreatedAt, &row.UpdatedAt,
			&mergedAt, &deletedAt); err != nil {
			return err
		}
		if compactedAt.Valid {
			t := compactedAt.Time
			row.WorktreeBranchCompactedAt = &t
		}
		if mergedAt.Valid {
			t := mergedAt.Time
			row.MergedAt = &t
		}
		if deletedAt.Valid {
			t := deletedAt.Time
			row.DeletedAt = &t
		}
		result[sessionID] = append(result[sessionID], row)
	}
	return rows.Err()
}

// GetPrimarySessionByTaskID retrieves the primary session for a task.
// Returns ErrNoPrimarySession (wrapped) when the task has no primary session
// row; callers should use errors.Is to distinguish this from real DB errors.
func (r *Repository) GetPrimarySessionByTaskID(ctx context.Context, taskID string) (*models.TaskSession, error) {
	row := r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+taskSessionSelectCols+` `+taskSessionFromClause+` WHERE ts.task_id = ? AND ts.is_primary = 1 LIMIT 1`,
	), taskID)
	session, err := r.scanTaskSession(ctx, row, "task_sessions: no primary session row")
	if errors.Is(err, models.ErrTaskSessionNotFound) {
		return nil, fmt.Errorf("%w: %s", ErrNoPrimarySession, taskID)
	}
	return session, err
}

// GetPrimarySessionIDsByTaskIDs returns a map of task ID to primary session ID for the given task IDs.
// Tasks without a primary session are not included in the result.
func (r *Repository) GetPrimarySessionIDsByTaskIDs(ctx context.Context, taskIDs []string) (map[string]string, error) {
	if len(taskIDs) == 0 {
		return make(map[string]string), nil
	}

	// Build placeholders for IN clause
	placeholders := make([]string, len(taskIDs))
	args := make([]interface{}, len(taskIDs))
	for i, id := range taskIDs {
		placeholders[i] = "?"
		args[i] = id
	}

	query := fmt.Sprintf(`
		SELECT id, task_id FROM task_sessions
		WHERE task_id IN (%s) AND is_primary = 1
	`, strings.Join(placeholders, ","))

	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	result := make(map[string]string)
	for rows.Next() {
		var sessionID, taskID string
		if err := rows.Scan(&sessionID, &taskID); err != nil {
			return nil, err
		}
		result[taskID] = sessionID
	}
	return result, rows.Err()
}

// GetSessionCountsByTaskIDs returns a map of task ID to session count for the given task IDs.
func (r *Repository) GetSessionCountsByTaskIDs(ctx context.Context, taskIDs []string) (map[string]int, error) {
	if len(taskIDs) == 0 {
		return make(map[string]int), nil
	}

	// Build placeholders for IN clause
	placeholders := make([]string, len(taskIDs))
	args := make([]interface{}, len(taskIDs))
	for i, id := range taskIDs {
		placeholders[i] = "?"
		args[i] = id
	}

	query := fmt.Sprintf(`
		SELECT task_id, COUNT(*) as count FROM task_sessions
		WHERE task_id IN (%s)
		GROUP BY task_id
	`, strings.Join(placeholders, ","))

	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	result := make(map[string]int)
	for rows.Next() {
		var taskID string
		var count int
		if err := rows.Scan(&taskID, &count); err != nil {
			return nil, err
		}
		result[taskID] = count
	}
	return result, rows.Err()
}

// GetPrimarySessionInfoByTaskIDs returns a map of task ID to primary session for the given task IDs.
// Returns review_status, executor info, agent profile snapshot, and repository snapshot.
func (r *Repository) GetPrimarySessionInfoByTaskIDs(ctx context.Context, taskIDs []string) (map[string]*models.TaskSession, error) {
	if len(taskIDs) == 0 {
		return make(map[string]*models.TaskSession), nil
	}

	// Build placeholders for IN clause
	placeholders := make([]string, len(taskIDs))
	args := make([]interface{}, len(taskIDs))
	for i, id := range taskIDs {
		placeholders[i] = "?"
		args[i] = id
	}

	query := fmt.Sprintf(`
		SELECT ts.id, ts.task_id, ts.review_status, ts.executor_id, ts.executor_profile_id, ts.state,
		       ts.agent_profile_snapshot, ts.repository_snapshot,
		       e.type, e.name, ep.name
		FROM task_sessions ts
		LEFT JOIN executors e ON e.id = ts.executor_id
		LEFT JOIN executor_profiles ep ON ep.id = ts.executor_profile_id
		WHERE ts.task_id IN (%s) AND ts.is_primary = 1
	`, strings.Join(placeholders, ","))

	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	result := make(map[string]*models.TaskSession)
	for rows.Next() {
		var sessionID string
		var taskID string
		var reviewStatus sql.NullString
		var executorID sql.NullString
		var executorProfileID sql.NullString
		var sessionState sql.NullString
		var agentProfileSnapshotJSON sql.NullString
		var repositorySnapshotJSON sql.NullString
		var executorType sql.NullString
		var executorName sql.NullString
		var executorProfileName sql.NullString
		if err := rows.Scan(&sessionID, &taskID, &reviewStatus, &executorID, &executorProfileID, &sessionState, &agentProfileSnapshotJSON, &repositorySnapshotJSON, &executorType, &executorName, &executorProfileName); err != nil {
			return nil, err
		}
		session := &models.TaskSession{
			ID:     sessionID,
			TaskID: taskID,
		}
		if sessionState.Valid {
			session.State = models.TaskSessionState(sessionState.String)
		}
		if reviewStatus.Valid {
			session.ReviewStatus = models.ReviewStatus(reviewStatus.String)
		}
		if executorID.Valid {
			session.ExecutorID = executorID.String
		}
		if executorProfileID.Valid {
			session.ExecutorProfileID = executorProfileID.String
		}
		if executorType.Valid || executorName.Valid || executorProfileName.Valid {
			session.ExecutorSnapshot = make(map[string]interface{}, 3)
			if executorType.Valid {
				session.ExecutorSnapshot["executor_type"] = executorType.String
			}
			if executorName.Valid {
				session.ExecutorSnapshot["executor_name"] = executorName.String
			}
			if executorProfileName.Valid {
				session.ExecutorSnapshot["executor_profile_name"] = executorProfileName.String
			}
		}
		if agentProfileSnapshotJSON.Valid && agentProfileSnapshotJSON.String != "" {
			if err := json.Unmarshal([]byte(agentProfileSnapshotJSON.String), &session.AgentProfileSnapshot); err != nil {
				return nil, fmt.Errorf("failed to unmarshal agent profile snapshot for task %s: %w", taskID, err)
			}
		}
		if repositorySnapshotJSON.Valid && repositorySnapshotJSON.String != "" {
			if err := json.Unmarshal([]byte(repositorySnapshotJSON.String), &session.RepositorySnapshot); err != nil {
				return nil, fmt.Errorf("failed to unmarshal repository snapshot for task %s: %w", taskID, err)
			}
		}
		result[taskID] = session
	}
	return result, rows.Err()
}

// ElectsPrimaryOnCreate reports that session insertion commits the initial
// primary election under the owning task lock.
func (r *Repository) ElectsPrimaryOnCreate() bool { return true }
