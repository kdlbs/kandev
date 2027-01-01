package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/kandev/kandev/internal/db/dialect"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

var (
	ErrWorkflowWaitNotFound           = errors.New("workflow wait not found")
	ErrWorkflowWaitCompletionConflict = errors.New("workflow completion already owns this turn")
	ErrWorkflowWaitSourceStale        = errors.New("workflow wait source is stale")
	ErrWorkflowWaitTurnClosed         = errors.New("workflow wait turn is no longer active")
)

const workflowWaitSchemaDDL = `
	CREATE TABLE IF NOT EXISTS workflow_waits (
		wait_id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
		workspace_id TEXT NOT NULL,
		session_id TEXT NOT NULL REFERENCES task_sessions(id) ON DELETE CASCADE,
		session_incarnation_id TEXT NOT NULL,
		workflow_id TEXT NOT NULL DEFAULT '',
		step_id TEXT NOT NULL DEFAULT '',
		entry_id BIGINT NOT NULL DEFAULT 0,
		owner_epoch BIGINT NOT NULL DEFAULT 0,
		candidate_ref TEXT NOT NULL DEFAULT '',
		kind TEXT NOT NULL,
		source_ref TEXT NOT NULL,
		source_label TEXT NOT NULL DEFAULT '',
		source_generation TEXT NOT NULL DEFAULT '',
		source_cursor TEXT NOT NULL DEFAULT '',
		operation_id TEXT NOT NULL,
		payload_digest TEXT NOT NULL,
		yield_turn_id TEXT NOT NULL,
		state TEXT NOT NULL,
		result_ref TEXT NOT NULL DEFAULT '',
		settlement_id TEXT NOT NULL DEFAULT '',
		queue_message_id TEXT NOT NULL DEFAULT '',
		cancel_operation_id TEXT NOT NULL DEFAULT '',
		cancel_payload_digest TEXT NOT NULL DEFAULT '',
		version BIGINT NOT NULL DEFAULT 1,
		evaluations INTEGER NOT NULL DEFAULT 0,
		restart_evaluations INTEGER NOT NULL DEFAULT 0,
		last_event_at TIMESTAMP,
		last_probe_at TIMESTAMP,
		hint_key TEXT NOT NULL DEFAULT '',
		hint_attempts INTEGER NOT NULL DEFAULT 0,
		hint_at TIMESTAMP,
		pending_terminal_refresh INTEGER NOT NULL DEFAULT 0,
		deadline TIMESTAMP NOT NULL,
		next_attempt_at TIMESTAMP NOT NULL,
		lease_expires_at TIMESTAMP,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		UNIQUE(task_id, session_id, session_incarnation_id, operation_id)
	);
	CREATE INDEX IF NOT EXISTS idx_workflow_waits_due
		ON workflow_waits(state, next_attempt_at, lease_expires_at);
	CREATE INDEX IF NOT EXISTS idx_workflow_waits_turn
		ON workflow_waits(task_id, session_id, yield_turn_id);
	CREATE TABLE IF NOT EXISTS workflow_wait_sources (
		source_ref TEXT PRIMARY KEY,
		task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
		workspace_id TEXT NOT NULL,
		session_id TEXT NOT NULL REFERENCES task_sessions(id) ON DELETE CASCADE,
		session_incarnation_id TEXT NOT NULL,
		kind TEXT NOT NULL,
		candidate_ref TEXT NOT NULL,
		source_generation TEXT NOT NULL,
		label TEXT NOT NULL,
		cursor TEXT NOT NULL DEFAULT '',
		expires_at TIMESTAMP NOT NULL,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		UNIQUE(task_id, session_id, session_incarnation_id, kind, candidate_ref, source_generation)
	);
	CREATE INDEX IF NOT EXISTS idx_workflow_wait_sources_scope
		ON workflow_wait_sources(task_id, session_id, session_incarnation_id, expires_at);
`

func (r *Repository) initWorkflowWaitSchema() error {
	if _, err := r.db.ExecContext(r.migrationContext(), workflowWaitSchemaDDL); err != nil {
		return fmt.Errorf("create workflow waits schema: %w", err)
	}
	return nil
}

func (r *Repository) completeWorkflowWaitTurn(ctx context.Context, turnID string, abandon bool) error {
	var taskID string
	var startedAt time.Time
	if err := r.db.QueryRowContext(ctx, r.db.Rebind(
		`SELECT task_id, started_at FROM task_session_turns WHERE id = ?`), turnID).Scan(&taskID, &startedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskRowInTx(ctx, tx, taskID); errors.Is(err, ErrTaskNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	now := r.nowUTC()
	query := `UPDATE task_session_turns SET completed_at = ?, updated_at = ? WHERE id = ?`
	args := []any{turnCompletionTime(ctx, startedAt, now), now, turnID}
	if abandon {
		query = `UPDATE task_session_turns SET completed_at = started_at, updated_at = ?, metadata = ` +
			markTurnEndUnknownExpression(r.db.DriverName()) + ` WHERE id = ? AND completed_at IS NULL`
		args = []any{now, turnID}
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(query), args...); err != nil {
		return err
	}
	return tx.Commit()
}

// markTurnEndUnknownExpression sets turn_end_unknown in a turn's metadata.
func markTurnEndUnknownExpression(driver string) string {
	if dialect.IsPostgres(driver) {
		return `jsonb_set(CASE WHEN COALESCE(metadata, '') IN ('', 'null') THEN '{}'::jsonb ELSE metadata::jsonb END,
			ARRAY['` + models.TurnMetaKeyEndUnknown + `'], 'true'::jsonb, true)::text`
	}
	return `json_set(CASE WHEN json_valid(metadata) AND metadata != 'null' THEN metadata ELSE '{}' END,
		'$.` + models.TurnMetaKeyEndUnknown + `', json('true'))`
}

const workflowWaitColumns = `wait_id, task_id, workspace_id, session_id, session_incarnation_id,
	workflow_id, step_id, entry_id, owner_epoch, candidate_ref, kind, source_ref, source_label, source_generation, source_cursor,
	operation_id, payload_digest, yield_turn_id, state, result_ref, settlement_id, queue_message_id,
	cancel_operation_id, cancel_payload_digest, version, evaluations, restart_evaluations, last_event_at, last_probe_at,
	hint_key, hint_attempts, hint_at, pending_terminal_refresh, deadline, next_attempt_at,
	lease_expires_at, created_at, updated_at`

type workflowWaitScanner interface {
	Scan(...any) error
}

func scanWorkflowWait(row workflowWaitScanner) (*models.WorkflowWait, error) {
	var wait models.WorkflowWait
	var lease sql.NullTime
	var lastEvent sql.NullTime
	var lastProbe sql.NullTime
	var hintAt sql.NullTime
	err := row.Scan(
		&wait.WaitID, &wait.TaskID, &wait.WorkspaceID, &wait.SessionID, &wait.SessionIncarnationID,
		&wait.WorkflowID, &wait.StepID, &wait.EntryID, &wait.OwnerEpoch, &wait.CandidateRef, &wait.Kind,
		&wait.SourceRef, &wait.SourceLabel, &wait.SourceGeneration, &wait.SourceCursor, &wait.OperationID, &wait.PayloadDigest, &wait.YieldTurnID,
		&wait.State, &wait.ResultRef, &wait.SettlementID, &wait.QueueMessageID,
		&wait.CancelOperationID, &wait.CancelPayloadDigest, &wait.Version, &wait.Evaluations, &wait.RestartEvaluations, &lastEvent, &lastProbe,
		&wait.HintKey, &wait.HintAttempts, &hintAt, &wait.PendingTerminalRefresh,
		&wait.Deadline, &wait.NextAttemptAt, &lease, &wait.CreatedAt, &wait.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if lease.Valid {
		wait.LeaseExpiresAt = lease.Time
	}
	if lastEvent.Valid {
		wait.LastEventAt = lastEvent.Time
	}
	if lastProbe.Valid {
		wait.LastProbeAt = lastProbe.Time
	}
	if hintAt.Valid {
		wait.HintAt = hintAt.Time
	}
	return &wait, nil
}

func (r *Repository) RegisterWorkflowWait(ctx context.Context, wait *models.WorkflowWait) (*models.WorkflowWait, bool, error) {
	if err := validateWorkflowWait(wait); err != nil {
		return nil, false, err
	}
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskRowInTx(ctx, tx, wait.TaskID); err != nil {
		return nil, false, err
	}
	if err := r.validateWorkflowWaitOwnerTx(ctx, tx, wait); err != nil {
		return nil, false, err
	}
	stored, inserted, err := registerWorkflowWaitTx(ctx, tx, r.db, wait)
	if err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return stored, inserted, nil
}

func registerWorkflowWaitTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	wait *models.WorkflowWait,
) (*models.WorkflowWait, bool, error) {
	if existing, replay, err := replayWorkflowWaitRegistrationTx(ctx, tx, db, wait); err != nil {
		return nil, false, err
	} else if replay {
		return existing, false, nil
	}
	source, err := workflowWaitSourceByRefTx(ctx, tx, db, wait.TaskID, wait.SessionID,
		wait.SessionIncarnationID, wait.SourceRef)
	if err != nil {
		return nil, false, err
	}
	if !workflowWaitSourceMatches(source, wait, time.Now().UTC()) {
		return nil, false, ErrWorkflowWaitSourceStale
	}
	conflicts, err := workflowWaitHasCompletionIntentTx(ctx, tx, db, wait)
	if err != nil {
		return nil, false, err
	}
	if conflicts {
		return nil, false, ErrWorkflowWaitCompletionConflict
	}
	if err := insertWorkflowWaitTx(ctx, tx, db, wait); err != nil {
		return nil, false, err
	}
	stored, err := workflowWaitByOperationTx(ctx, tx, db, wait)
	if err != nil {
		return nil, false, err
	}
	if stored == nil || stored.WaitID != wait.WaitID {
		return nil, false, repoerrors.ErrTaskOperationConflict
	}
	return stored, true, nil
}

func workflowWaitSourceMatches(source *models.WorkflowWaitSource, wait *models.WorkflowWait, now time.Time) bool {
	return source != nil && source.ExpiresAt.After(now) && source.Kind == wait.Kind &&
		source.CandidateRef == wait.CandidateRef && source.SourceGeneration == wait.SourceGeneration &&
		source.Cursor == wait.SourceCursor
}

func workflowWaitHasCompletionIntentTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	wait *models.WorkflowWait,
) (bool, error) {
	var metadata string
	if err := tx.QueryRowContext(ctx, db.Rebind(`SELECT COALESCE(NULLIF(metadata, ''), '{}')
		FROM task_sessions WHERE id = ? AND task_id = ?`), wait.SessionID, wait.TaskID).Scan(&metadata); err != nil {
		return false, err
	}
	bag, err := decodeStepCompletionMetadata(metadata)
	if err != nil {
		return false, err
	}
	signal, ok := models.LoadPendingStepSignal(bag)
	return ok && signal.SourceTurnID == wait.YieldTurnID &&
		signal.MatchesWorkflowEntry(wait.StepID, wait.EntryID), nil
}

func validateWorkflowWait(wait *models.WorkflowWait) error {
	if err := validateWorkflowWaitIdentity(wait); err != nil {
		return err
	}
	if wait.State == "" {
		wait.State = models.WorkflowWaitStateRegistered
	}
	if wait.State != models.WorkflowWaitStateRegistered || wait.Deadline.Location() != time.UTC {
		return errors.New("workflow wait registration is invalid")
	}
	if wait.Version == 0 {
		wait.Version = 1
	}
	if wait.Version != 1 || wait.Evaluations < 0 || wait.RestartEvaluations < 0 {
		return errors.New("workflow wait initial version is invalid")
	}
	return nil
}

func validateWorkflowWaitIdentity(wait *models.WorkflowWait) error {
	if wait == nil {
		return errors.New("workflow wait identity is incomplete")
	}
	if !workflowWaitOwnerIdentityComplete(wait) || !workflowWaitRequestIdentityComplete(wait) ||
		wait.Deadline.IsZero() || wait.NextAttemptAt.IsZero() {
		return errors.New("workflow wait identity is incomplete")
	}
	return nil
}

func workflowWaitOwnerIdentityComplete(wait *models.WorkflowWait) bool {
	return strings.TrimSpace(wait.WaitID) != "" && strings.TrimSpace(wait.TaskID) != "" &&
		strings.TrimSpace(wait.WorkspaceID) != "" && strings.TrimSpace(wait.SessionID) != "" &&
		strings.TrimSpace(wait.SessionIncarnationID) != ""
}

func workflowWaitRequestIdentityComplete(wait *models.WorkflowWait) bool {
	return strings.TrimSpace(wait.Kind) != "" && strings.TrimSpace(wait.SourceRef) != "" &&
		strings.TrimSpace(wait.SourceGeneration) != "" &&
		strings.TrimSpace(wait.OperationID) != "" && strings.TrimSpace(wait.PayloadDigest) != "" &&
		strings.TrimSpace(wait.YieldTurnID) != ""
}

func replayWorkflowWaitRegistrationTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	wait *models.WorkflowWait,
) (*models.WorkflowWait, bool, error) {
	existing, err := workflowWaitByOperationTx(ctx, tx, db, wait)
	if err != nil || existing == nil {
		return existing, false, err
	}
	if existing.PayloadDigest != wait.PayloadDigest || existing.SourceRef != wait.SourceRef || existing.Kind != wait.Kind {
		return nil, false, repoerrors.ErrTaskOperationConflict
	}
	return existing, true, nil
}

func (r *Repository) validateWorkflowWaitOwnerTx(ctx context.Context, tx *sqlx.Tx, wait *models.WorkflowWait) error {
	stepID, err := validateWorkflowWaitTaskTx(ctx, tx, r.db, wait)
	if err != nil {
		return err
	}
	if err := validateWorkflowWaitSessionTx(ctx, tx, r.db, wait); err != nil {
		return err
	}
	if err := r.validateWorkflowWaitTurnTx(ctx, tx, wait); err != nil {
		return err
	}
	return r.validateWorkflowWaitRouteTx(ctx, tx, wait, stepID)
}

func validateWorkflowWaitTaskTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	wait *models.WorkflowWait,
) (string, error) {
	var workspaceID, workflowID, stepID string
	if err := tx.QueryRowContext(ctx, db.Rebind(`SELECT workspace_id, workflow_id, workflow_step_id FROM tasks WHERE id = ?`), wait.TaskID).
		Scan(&workspaceID, &workflowID, &stepID); err != nil {
		return "", err
	}
	if workspaceID != wait.WorkspaceID || workflowID != wait.WorkflowID || stepID != wait.StepID {
		return "", repoerrors.ErrStepChanged
	}
	return stepID, nil
}

func validateWorkflowWaitSessionTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	wait *models.WorkflowWait,
) error {
	var incarnation string
	if err := tx.QueryRowContext(ctx, db.Rebind(`SELECT queue_incarnation_id FROM task_sessions WHERE id = ? AND task_id = ?`),
		wait.SessionID, wait.TaskID).Scan(&incarnation); err != nil {
		return err
	}
	if incarnation != wait.SessionIncarnationID {
		return repoerrors.ErrStepChanged
	}
	return nil
}

func (r *Repository) validateWorkflowWaitTurnTx(ctx context.Context, tx *sqlx.Tx, wait *models.WorkflowWait) error {
	var turnPresent bool
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT EXISTS (
		SELECT 1 FROM task_session_turns WHERE id = ? AND task_id = ? AND task_session_id = ? AND completed_at IS NULL
	)`), wait.YieldTurnID, wait.TaskID, wait.SessionID).Scan(&turnPresent); err != nil {
		return err
	}
	if !turnPresent {
		return ErrWorkflowWaitTurnClosed
	}
	latestTurnID, found, err := r.latestTurnIDForClaimTx(ctx, tx.Tx, wait.SessionID)
	if err != nil {
		return err
	}
	if !found || latestTurnID != wait.YieldTurnID {
		return ErrWorkflowWaitTurnClosed
	}
	return nil
}

func (r *Repository) validateWorkflowWaitRouteTx(
	ctx context.Context,
	tx *sqlx.Tx,
	wait *models.WorkflowWait,
	stepID string,
) error {
	var taskMetadata string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT COALESCE(metadata, '{}') FROM tasks WHERE id = ?`),
		wait.TaskID).Scan(&taskMetadata); err != nil {
		return err
	}
	var metadata map[string]interface{}
	if err := json.Unmarshal([]byte(taskMetadata), &metadata); err != nil {
		return fmt.Errorf("decode workflow wait owner: %w", err)
	}
	if wait.OwnerEpoch < 0 {
		return ErrWorkflowWaitTurnClosed
	}
	if err := checkWorkflowSessionRouteOwner(
		stepID, metadata, wait.StepID, wait.EntryID, wait.SessionID, uint64(wait.OwnerEpoch),
	); err != nil {
		return err
	}
	return nil
}

func workflowWaitByOperationTx(ctx context.Context, tx *sqlx.Tx, db *sqlx.DB, wait *models.WorkflowWait) (*models.WorkflowWait, error) {
	row := tx.QueryRowxContext(ctx, db.Rebind(`SELECT `+workflowWaitColumns+`
		FROM workflow_waits WHERE task_id = ? AND session_id = ? AND session_incarnation_id = ? AND operation_id = ?`),
		wait.TaskID, wait.SessionID, wait.SessionIncarnationID, wait.OperationID)
	value, err := scanWorkflowWait(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return value, err
}

func insertWorkflowWaitTx(ctx context.Context, tx *sqlx.Tx, db *sqlx.DB, wait *models.WorkflowWait) error {
	_, err := tx.ExecContext(ctx, db.Rebind(`INSERT INTO workflow_waits (
		wait_id, task_id, workspace_id, session_id, session_incarnation_id, workflow_id, step_id, entry_id,
		owner_epoch, candidate_ref, kind, source_ref, source_label, source_generation, source_cursor, operation_id, payload_digest, yield_turn_id,
		state, version, evaluations, restart_evaluations, deadline, next_attempt_at, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT DO NOTHING`),
		wait.WaitID, wait.TaskID, wait.WorkspaceID, wait.SessionID, wait.SessionIncarnationID, wait.WorkflowID, wait.StepID,
		wait.EntryID, wait.OwnerEpoch, wait.CandidateRef, wait.Kind, wait.SourceRef, wait.SourceLabel, wait.SourceGeneration, wait.SourceCursor, wait.OperationID,
		wait.PayloadDigest, wait.YieldTurnID, wait.State, wait.Version, wait.Evaluations, wait.RestartEvaluations, wait.Deadline, wait.NextAttemptAt,
		wait.CreatedAt, wait.UpdatedAt)
	return err
}

// GetCurrentWorkflowWaitForTask returns the newest active wait owned by the
// task's current recipient session and visit. Status projection uses this to
// show only the wait the selected recipient can act on.
func (r *Repository) GetCurrentWorkflowWaitForTask(
	ctx context.Context,
	taskID string,
) (*models.WorkflowWait, error) {
	if strings.TrimSpace(taskID) == "" {
		return nil, nil
	}
	var waitID string
	err := r.ro.GetContext(ctx, &waitID, r.ro.Rebind(`
		SELECT w.wait_id
		FROM workflow_waits w
		JOIN tasks t ON t.id = w.task_id
		WHERE w.task_id = ? AND w.state IN (?, ?)
		  AND w.workflow_id = t.workflow_id AND w.step_id = t.workflow_step_id
		  AND w.session_id = (
		        SELECT id FROM task_sessions
		        WHERE task_id = ? AND is_primary = 1
		        ORDER BY updated_at DESC, id ASC LIMIT 1
		  )
		ORDER BY w.created_at DESC, w.wait_id DESC LIMIT 1
	`), taskID, models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting, taskID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r.GetWorkflowWait(ctx, taskID, waitID)
}

func (r *Repository) GetWorkflowWait(ctx context.Context, taskID, waitID string) (*models.WorkflowWait, error) {
	row := r.db.QueryRowxContext(ctx, r.db.Rebind(`SELECT `+workflowWaitColumns+`
		FROM workflow_waits WHERE task_id = ? AND wait_id = ?`), taskID, waitID)
	wait, err := scanWorkflowWait(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWorkflowWaitNotFound
	}
	return wait, err
}

const workflowWaitEvaluationLease = time.Minute

const (
	workflowWaitOrderCreated  = `ORDER BY created_at, wait_id LIMIT ?`
	workflowWaitOrderFair     = `ORDER BY next_attempt_at, deadline, created_at, wait_id LIMIT ?`
	workflowWaitOrderDeadline = `ORDER BY deadline, created_at, wait_id LIMIT ?`
)

// ListWorkflowWaitsForTaskCandidate returns live readers pinned to one source
// generation. It deliberately omits settled waits so duplicate provider hints
// cannot produce another wake.
func (r *Repository) ListWorkflowWaitsForTaskCandidate(
	ctx context.Context,
	taskID, candidateRef string,
) ([]*models.WorkflowWait, error) {
	return r.listWorkflowWaits(ctx,
		`task_id = ? AND candidate_ref = ? AND state IN (?, ?)`,
		workflowWaitOrderCreated, 128,
		taskID, candidateRef, models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting)
}

// ListDueWorkflowWaits returns fallback subscriptions for the kinds handled by
// the generic worker. Process and verification waits have dedicated readers,
// so filtering them before LIMIT keeps them from starving CI or review waits.
func (r *Repository) ListDueWorkflowWaits(ctx context.Context, now time.Time, limit int) ([]*models.WorkflowWait, error) {
	if now.IsZero() || limit <= 0 {
		return nil, nil
	}
	return r.listWorkflowWaits(ctx,
		`state IN (?, ?) AND kind NOT IN (?, ?) AND (deadline <= ? OR next_attempt_at <= ?)`,
		workflowWaitOrderDeadline, limit,
		models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting,
		models.WorkflowWaitKindProcess, models.WorkflowWaitKindVerification, now.UTC(), now.UTC())
}

// ListDueWorkflowWaitsByKind returns the bounded, fair page of due fallback
// observations for one kind. Claiming advances next_attempt_at so the next
// page drains remaining rows without starvation.
func (r *Repository) ListDueWorkflowWaitsByKind(
	ctx context.Context,
	kind string,
	now time.Time,
	limit int,
) ([]*models.WorkflowWait, error) {
	if kind == "" || now.IsZero() || limit <= 0 {
		return nil, nil
	}
	return r.listWorkflowWaits(ctx,
		`state IN (?, ?) AND kind = ? AND deadline > ? AND next_attempt_at <= ?`,
		workflowWaitOrderFair, limit,
		models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting,
		kind, now.UTC(), now.UTC())
}

// ListExpiredWorkflowWaits returns deadline-expired subscriptions independently
// of fallback due rows and source kinds so timeout settlement cannot starve.
func (r *Repository) ListExpiredWorkflowWaits(
	ctx context.Context,
	now time.Time,
	limit int,
) ([]*models.WorkflowWait, error) {
	if now.IsZero() || limit <= 0 {
		return nil, nil
	}
	return r.listWorkflowWaits(ctx,
		`state IN (?, ?) AND deadline <= ?`,
		workflowWaitOrderDeadline, limit,
		models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting, now.UTC())
}

type workflowWaitCancelTxRunner interface {
	ExecContext(context.Context, string, ...interface{}) (sql.Result, error)
}

// cancelWorkflowWaitsForSessionTx cancels every not-yet-delivered wait for a
// session so a material correction or cancellation is the only next delivery.
func (r *Repository) cancelWorkflowWaitsForSessionTx(
	ctx context.Context,
	execer workflowWaitCancelTxRunner,
	taskID, sessionID, resultRef string,
	now time.Time,
) (int64, error) {
	if strings.TrimSpace(taskID) == "" || strings.TrimSpace(sessionID) == "" {
		return 0, nil
	}
	result, err := execer.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_waits
		SET state = ?, result_ref = ?, lease_expires_at = NULL, next_attempt_at = ?,
		    version = version + 1, updated_at = ?
		WHERE task_id = ? AND session_id = ?
		  AND state IN (?, ?, ?, ?, ?, ?, ?)`),
		models.WorkflowWaitStateCancelled, resultRef, now.UTC(), now.UTC(),
		taskID, sessionID, models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting,
		models.WorkflowWaitStateReady, models.WorkflowWaitStateExpired, models.WorkflowWaitStateSuperseded,
		models.WorkflowWaitStateDispatching, models.WorkflowWaitStateDispatched)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// CancelWorkflowWaitsForSession cancels all undelivered waits for one task
// session. It is called when new user or peer input supersedes a wait, or when
// an explicit cancellation ends observation.
func (r *Repository) CancelWorkflowWaitsForSession(
	ctx context.Context,
	taskID, sessionID, resultRef string,
	now time.Time,
) (int64, error) {
	if strings.TrimSpace(taskID) == "" || strings.TrimSpace(sessionID) == "" || now.IsZero() {
		return 0, nil
	}
	if resultRef == "" {
		resultRef = "superseded"
	}
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskRowInTx(ctx, tx, taskID); err != nil {
		return 0, err
	}
	lastID, err := r.cancelWorkflowWaitsForSessionTx(ctx, tx, taskID, sessionID, resultRef, now)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return lastID, nil
}

// CancelWorkflowWaitsForDepartedStep cancels waits bound to a step the task
// has left so a completed move never leaves a wake for the departed visit.
func (r *Repository) CancelWorkflowWaitsForDepartedStep(
	ctx context.Context,
	taskID, stepID, resultRef string,
	now time.Time,
) (int64, error) {
	if strings.TrimSpace(taskID) == "" || strings.TrimSpace(stepID) == "" || now.IsZero() {
		return 0, nil
	}
	if resultRef == "" {
		resultRef = "moved"
	}
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskRowInTx(ctx, tx, taskID); err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_waits
		SET state = ?, result_ref = ?, lease_expires_at = NULL, next_attempt_at = ?,
		    version = version + 1, updated_at = ?
		WHERE task_id = ? AND step_id = ?
		  AND state IN (?, ?, ?, ?, ?, ?, ?)`),
		models.WorkflowWaitStateCancelled, resultRef, now.UTC(), now.UTC(),
		taskID, stepID, models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting,
		models.WorkflowWaitStateReady, models.WorkflowWaitStateExpired, models.WorkflowWaitStateSuperseded,
		models.WorkflowWaitStateDispatching, models.WorkflowWaitStateDispatched)
	if err != nil {
		return 0, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return changed, nil
}

// SupersedeWorkflowWait cancels one wait that can no longer dispatch, such as
// one whose task visit has already moved on.
func (r *Repository) SupersedeWorkflowWait(
	ctx context.Context,
	waitID, resultRef string,
	now time.Time,
) (*models.WorkflowWait, bool, error) {
	if strings.TrimSpace(waitID) == "" || now.IsZero() {
		return nil, false, nil
	}
	if resultRef == "" {
		resultRef = "superseded"
	}
	current, err := r.findWorkflowWaitByID(ctx, waitID)
	if err != nil || current == nil {
		return current, false, err
	}
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskRowInTx(ctx, tx, current.TaskID); err != nil {
		return nil, false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_waits
		SET state = ?, result_ref = ?, lease_expires_at = NULL, next_attempt_at = ?,
		    version = version + 1, updated_at = ?
		WHERE wait_id = ? AND state IN (?, ?, ?, ?, ?, ?, ?)`),
		models.WorkflowWaitStateCancelled, resultRef, now.UTC(), now.UTC(), waitID,
		models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting,
		models.WorkflowWaitStateReady, models.WorkflowWaitStateExpired, models.WorkflowWaitStateSuperseded,
		models.WorkflowWaitStateDispatching, models.WorkflowWaitStateDispatched)
	if err != nil {
		return nil, false, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return current, changed == 1, nil
}

// ListWorkflowWaitWakeQueueIDs returns synthetic wake queue IDs that may still
// be pending for a session. Callers remove these when new input supersedes the
// wait so correction delivery and wake never both dispatch.
func (r *Repository) ListWorkflowWaitWakeQueueIDs(
	ctx context.Context,
	taskID, sessionID string,
) ([]string, error) {
	if strings.TrimSpace(taskID) == "" || strings.TrimSpace(sessionID) == "" {
		return nil, nil
	}
	rows, err := r.db.QueryContext(ctx, r.db.Rebind(`SELECT DISTINCT queue_message_id FROM workflow_waits
		WHERE task_id = ? AND session_id = ? AND queue_message_id != ''
		  AND state IN (?, ?, ?, ?)`), taskID, sessionID,
		models.WorkflowWaitStateReady, models.WorkflowWaitStateDispatching,
		models.WorkflowWaitStateDispatched, models.WorkflowWaitStateExpired)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if id != "" {
			ids = append(ids, id)
		}
	}
	return ids, rows.Err()
}

// ListActiveWorkflowWaitsByKind returns a bounded fair page of live
// subscriptions for one source kind so restart recovery can reconcile them
// without waiting for the next scheduled poll interval.
func (r *Repository) ListActiveWorkflowWaitsByKind(ctx context.Context, kind string, limit int) ([]*models.WorkflowWait, error) {
	if kind == "" || limit <= 0 {
		return nil, nil
	}
	return r.listWorkflowWaits(ctx,
		`state IN (?, ?) AND kind = ?`,
		workflowWaitOrderFair, limit,
		models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting, kind)
}

// ListActiveWorkflowWaitsForTaskByKind scopes event invalidation to one task
// before LIMIT so unrelated tasks cannot hide the matching subscriptions.
func (r *Repository) ListActiveWorkflowWaitsForTaskByKind(
	ctx context.Context,
	taskID, kind string,
	limit int,
) ([]*models.WorkflowWait, error) {
	if taskID == "" || kind == "" || limit <= 0 {
		return nil, nil
	}
	return r.listWorkflowWaits(ctx,
		`task_id = ? AND kind = ? AND state IN (?, ?)`,
		workflowWaitOrderFair, limit,
		taskID, kind, models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting)
}

// ListActiveWorkflowWaitsForSessionCandidate returns live readers bound to the
// exact session candidate so process status hints do not depend on a global
// session page or post-filtering.
func (r *Repository) ListActiveWorkflowWaitsForSessionCandidate(
	ctx context.Context,
	taskID, sessionID, incarnationID, kind, candidateRef string,
) ([]*models.WorkflowWait, error) {
	if taskID == "" || sessionID == "" || incarnationID == "" || kind == "" || candidateRef == "" {
		return nil, nil
	}
	return r.listWorkflowWaits(ctx,
		`task_id = ? AND session_id = ? AND session_incarnation_id = ? AND kind = ? AND candidate_ref = ? AND state IN (?, ?)`,
		workflowWaitOrderCreated, 32,
		taskID, sessionID, incarnationID, kind, candidateRef,
		models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting)
}

// ListWorkflowWaitsToDispatch returns settled subscriptions whose queue receipt
// has not yet been confirmed, including a dispatch interrupted by restart.
func (r *Repository) ListWorkflowWaitsToDispatch(ctx context.Context, now time.Time, limit int) ([]*models.WorkflowWait, error) {
	if now.IsZero() || limit <= 0 {
		return nil, nil
	}
	return r.listWorkflowWaits(ctx,
		`state IN (?, ?, ?, ?) AND next_attempt_at <= ? AND (lease_expires_at IS NULL OR lease_expires_at <= ?)`,
		workflowWaitOrderFair, limit,
		models.WorkflowWaitStateReady, models.WorkflowWaitStateExpired, models.WorkflowWaitStateSuperseded,
		models.WorkflowWaitStateDispatching, now.UTC(), now.UTC())
}

func (r *Repository) listWorkflowWaits(
	ctx context.Context,
	predicate, order string,
	limit int,
	args ...any,
) ([]*models.WorkflowWait, error) {
	query := `SELECT ` + workflowWaitColumns + ` FROM workflow_waits WHERE ` + predicate + ` ` + order
	args = append(args, limit)
	rows, err := r.db.QueryxContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var waits []*models.WorkflowWait
	for rows.Next() {
		wait, scanErr := scanWorkflowWait(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		waits = append(waits, wait)
	}
	return waits, rows.Err()
}
