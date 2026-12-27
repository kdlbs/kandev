package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

type workflowWaitEvaluationMode int

const (
	workflowWaitEvaluationScheduled workflowWaitEvaluationMode = iota
	workflowWaitEvaluationEvent
	workflowWaitEvaluationRegistration
	workflowWaitEvaluationRestart
	workflowWaitEvaluationProbe
)

// ClaimWorkflowWaitEvaluation persists the budget charge and lease before a
// source read. Event refreshes have their own five-minute coalescing window;
// scheduled fallback reads use next_attempt_at.
func (r *Repository) ClaimWorkflowWaitEvaluation(
	ctx context.Context,
	waitID string,
	now time.Time,
	event bool,
) (*models.WorkflowWait, bool, bool, error) {
	mode := workflowWaitEvaluationScheduled
	if event {
		mode = workflowWaitEvaluationEvent
	}
	return r.claimWorkflowWaitEvaluation(ctx, waitID, now, mode)
}

// ClaimWorkflowWaitRegistrationEvaluation performs the one bounded read at
// registration. It charges the evaluation budget and schedules the first
// fallback observation, but it does not consume the interval's separate event
// refresh slot.
func (r *Repository) ClaimWorkflowWaitRegistrationEvaluation(
	ctx context.Context,
	waitID string,
	now time.Time,
) (*models.WorkflowWait, bool, bool, error) {
	return r.claimWorkflowWaitEvaluation(ctx, waitID, now, workflowWaitEvaluationRegistration)
}

// ClaimWorkflowWaitRestartEvaluation performs one immediate restart read,
// coalescing repeated restarts inside the observation interval while leaving
// the final evaluation reserved for a terminal event refresh.
func (r *Repository) ClaimWorkflowWaitRestartEvaluation(
	ctx context.Context,
	waitID string,
	now time.Time,
) (*models.WorkflowWait, bool, bool, error) {
	return r.claimWorkflowWaitEvaluation(ctx, waitID, now, workflowWaitEvaluationRestart)
}

// ClaimWorkflowWaitProbeEvaluation performs a nonterminal hint probe without
// consuming the terminal event-refresh slot.
func (r *Repository) ClaimWorkflowWaitProbeEvaluation(
	ctx context.Context,
	waitID string,
	now time.Time,
) (*models.WorkflowWait, bool, bool, error) {
	return r.claimWorkflowWaitEvaluation(ctx, waitID, now, workflowWaitEvaluationProbe)
}

// MarkWorkflowWaitEventPending makes an active wait due so its next event
// refresh re-reads the authority, including when the competing evaluation lease
// releases before the hint is recorded.
func (r *Repository) MarkWorkflowWaitEventPending(
	ctx context.Context,
	waitID string,
	now time.Time,
) (bool, error) {
	if waitID == "" || now.IsZero() {
		return false, errors.New("workflow wait event request is incomplete")
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_waits
		SET next_attempt_at = CASE WHEN next_attempt_at > ? THEN ? ELSE next_attempt_at END,
		    pending_terminal_refresh = 1, updated_at = ?
		WHERE wait_id = ? AND state IN (?, ?) AND deadline > ?
		  AND (next_attempt_at > ? OR pending_terminal_refresh = 0)`),
		now.UTC(), now.UTC(), now.UTC(), waitID, models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting,
		now.UTC(), now.UTC())
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed == 1, err
}

// ClaimWorkflowWaitHintObservation coalesces duplicate hint deliveries and
// bounds actual precheck I/O before it happens. A successful claim carries a
// short evaluation lease and records the hint identity plus a bounded attempt
// counter; duplicate observations of an already checked hint coalesce without
// scheduling a refresh, while fallback exhaustion and in-flight collisions mark
// a pending refresh instead of performing more I/O.
func (r *Repository) ClaimWorkflowWaitHintObservation(
	ctx context.Context,
	waitID string,
	now time.Time,
	hintKey string,
	keyAttempts int,
	totalAttempts int,
) (*models.WorkflowWait, bool, error) {
	if waitID == "" || now.IsZero() || hintKey == "" {
		return nil, false, errors.New("workflow wait hint identity is incomplete")
	}
	if keyAttempts <= 0 {
		keyAttempts = 1
	}
	if totalAttempts <= 0 {
		totalAttempts = 1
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
	current, err = workflowWaitByIDTx(ctx, tx, r.db, current.TaskID, current.SessionID, current.SessionIncarnationID, waitID)
	if err != nil {
		return nil, false, err
	}
	updated, acquired, err := r.claimWorkflowWaitHintObservationTx(
		ctx, tx, current, now, hintKey, keyAttempts, totalAttempts)
	if err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return updated, acquired, nil
}

func workflowWaitHintAttemptState(current *models.WorkflowWait, now time.Time) (int, string) {
	if !current.HintAt.IsZero() && now.Sub(current.HintAt) >= models.WorkflowWaitObservationInterval {
		return 0, ""
	}
	return current.HintAttempts, current.HintKey
}

func (r *Repository) claimWorkflowWaitHintObservationTx(
	ctx context.Context,
	tx *sqlx.Tx,
	current *models.WorkflowWait,
	now time.Time,
	hintKey string,
	keyAttempts, totalAttempts int,
) (*models.WorkflowWait, bool, error) {
	if !workflowWaitIsObservable(current.State) || !current.Deadline.After(now) {
		return current, false, nil
	}
	attempts, key := workflowWaitHintAttemptState(current, now)
	if key == hintKey && attempts >= keyAttempts && attempts < totalAttempts {
		return current, false, nil
	}
	if current.LeaseExpiresAt.After(now) || attempts >= totalAttempts {
		return r.markWorkflowWaitHintPendingTx(ctx, tx, current, key, attempts, now)
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_waits
		SET hint_key = ?, hint_attempts = ?, hint_at = ?, pending_terminal_refresh = 0,
		    lease_expires_at = ?, version = version + 1, updated_at = ?
		WHERE wait_id = ? AND version = ? AND state IN (?, ?)`),
		hintKey, attempts+1, now.UTC(), now.UTC().Add(workflowWaitEvaluationLease), now.UTC(),
		current.WaitID, current.Version, models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting); err != nil {
		return nil, false, err
	}
	updated, err := workflowWaitByIDTx(ctx, tx, r.db, current.TaskID, current.SessionID, current.SessionIncarnationID, current.WaitID)
	return updated, err == nil, err
}

func (r *Repository) markWorkflowWaitHintPendingTx(
	ctx context.Context,
	tx *sqlx.Tx,
	current *models.WorkflowWait,
	key string,
	attempts int,
	now time.Time,
) (*models.WorkflowWait, bool, error) {
	nextAttempt := current.NextAttemptAt
	if nextAttempt.After(now) {
		nextAttempt = now
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_waits
		SET hint_key = ?, hint_attempts = ?, next_attempt_at = ?, pending_terminal_refresh = 1, updated_at = ?
		WHERE wait_id = ? AND version = ? AND state IN (?, ?)`),
		key, attempts, nextAttempt, now.UTC(), current.WaitID, current.Version,
		models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting); err != nil {
		return nil, false, err
	}
	updated, err := workflowWaitByIDTx(ctx, tx, r.db, current.TaskID, current.SessionID, current.SessionIncarnationID, current.WaitID)
	return updated, false, err
}

func (r *Repository) claimWorkflowWaitEvaluation(
	ctx context.Context,
	waitID string,
	now time.Time,
	mode workflowWaitEvaluationMode,
) (*models.WorkflowWait, bool, bool, error) {
	if waitID == "" || now.IsZero() {
		return nil, false, false, errors.New("workflow wait evaluation identity is incomplete")
	}
	current, err := r.findWorkflowWaitByID(ctx, waitID)
	if err != nil || current == nil {
		return current, false, false, err
	}
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return nil, false, false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskRowInTx(ctx, tx, current.TaskID); err != nil {
		return nil, false, false, err
	}
	current, err = workflowWaitByIDTx(ctx, tx, r.db, current.TaskID, current.SessionID, current.SessionIncarnationID, waitID)
	if err != nil {
		return nil, false, false, err
	}
	updated, acquired, exhausted, err := r.claimWorkflowWaitEvaluationTx(ctx, tx, current, now, mode)
	if err != nil {
		return nil, false, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, false, err
	}
	return updated, acquired, exhausted, nil
}

func (r *Repository) claimWorkflowWaitEvaluationTx(
	ctx context.Context,
	tx *sqlx.Tx,
	current *models.WorkflowWait,
	now time.Time,
	mode workflowWaitEvaluationMode,
) (*models.WorkflowWait, bool, bool, error) {
	if !workflowWaitEvaluationDue(current, now, mode) {
		return current, false, false, nil
	}
	used := current.Evaluations + current.RestartEvaluations
	budget := current.EvaluationBudget()
	if used >= budget {
		return current, false, true, nil
	}
	if mode != workflowWaitEvaluationEvent && used+1 >= budget {
		return current, false, false, nil
	}
	updated, acquired, err := r.recordWorkflowWaitEvaluationTx(ctx, tx, current, now, mode)
	return updated, acquired, false, err
}

func workflowWaitEvaluationDue(wait *models.WorkflowWait, now time.Time, mode workflowWaitEvaluationMode) bool {
	if !workflowWaitIsObservable(wait.State) || !wait.Deadline.After(now) || wait.LeaseExpiresAt.After(now) {
		return false
	}
	switch mode {
	case workflowWaitEvaluationScheduled:
		return !wait.NextAttemptAt.After(now)
	case workflowWaitEvaluationEvent:
		return wait.LastEventAt.IsZero() || now.Sub(wait.LastEventAt) >= models.WorkflowWaitObservationInterval
	case workflowWaitEvaluationRegistration:
		return true
	default:
		return wait.LastProbeAt.IsZero() || now.Sub(wait.LastProbeAt) >= models.WorkflowWaitObservationInterval
	}
}

func (r *Repository) recordWorkflowWaitEvaluationTx(
	ctx context.Context,
	tx *sqlx.Tx,
	current *models.WorkflowWait,
	now time.Time,
	mode workflowWaitEvaluationMode,
) (*models.WorkflowWait, bool, error) {
	lastEvent := current.LastEventAt
	lastProbe := current.LastProbeAt
	nextAttempt := current.NextAttemptAt
	if mode == workflowWaitEvaluationEvent {
		lastEvent = now.UTC()
	}
	if mode != workflowWaitEvaluationRegistration {
		lastProbe = now.UTC()
	}
	// A small positive offset avoids synchronized catch-up reads after restart.
	// Event refreshes also advance next_attempt_at so an extra hint cannot keep
	// the wait permanently due for scheduled fallback observations.
	scheduled := now.UTC().Add(models.WorkflowWaitObservationInterval + 15*time.Second)
	if mode == workflowWaitEvaluationScheduled || mode == workflowWaitEvaluationRegistration ||
		scheduled.After(nextAttempt) {
		nextAttempt = scheduled
	}
	evaluationIncrement, restartIncrement := 1, 0
	if mode == workflowWaitEvaluationRestart {
		evaluationIncrement, restartIncrement = 0, 1
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_waits
		SET evaluations = evaluations + ?, restart_evaluations = restart_evaluations + ?,
		    last_event_at = ?, last_probe_at = ?, pending_terminal_refresh = 0,
		    next_attempt_at = ?, lease_expires_at = ?, version = version + 1, updated_at = ?
		WHERE wait_id = ? AND version = ? AND state IN (?, ?)`),
		evaluationIncrement, restartIncrement, nullWorkflowWaitTime(lastEvent), nullWorkflowWaitTime(lastProbe),
		nextAttempt, now.UTC().Add(workflowWaitEvaluationLease), now.UTC(),
		current.WaitID, current.Version, models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting)
	if err != nil {
		return nil, false, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return nil, false, err
	}
	updated, err := workflowWaitByIDTx(ctx, tx, r.db, current.TaskID, current.SessionID, current.SessionIncarnationID, current.WaitID)
	if err != nil {
		return nil, false, err
	}
	return updated, changed == 1, nil
}

func nullWorkflowWaitTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value.UTC()
}

func (r *Repository) ReleaseWorkflowWaitEvaluation(ctx context.Context, waitID string, version int64) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_waits SET lease_expires_at = NULL
		WHERE wait_id = ? AND version = ? AND state IN (?, ?)`), waitID, version,
		models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting)
	return err
}

// ReleaseWorkflowWaitEventEvaluation releases an event evaluation that did not
// produce a terminal change, restoring the reserved terminal event slot.
func (r *Repository) ReleaseWorkflowWaitEventEvaluation(ctx context.Context, waitID string, version int64) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_waits
		SET lease_expires_at = NULL, last_event_at = NULL
		WHERE wait_id = ? AND version = ? AND state IN (?, ?)`), waitID, version,
		models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting)
	return err
}

// SettleWorkflowWait wins once for a registered source. Every successful
// settlement has one stable id that survives queue admission retries.
func (r *Repository) SettleWorkflowWait(
	ctx context.Context,
	waitID string,
	expectedVersion int64,
	state, resultRef string,
	now time.Time,
) (*models.WorkflowWait, bool, error) {
	if waitID == "" || expectedVersion <= 0 || now.IsZero() ||
		(state != models.WorkflowWaitStateReady && state != models.WorkflowWaitStateExpired && state != models.WorkflowWaitStateSuperseded) {
		return nil, false, errors.New("workflow wait settlement is invalid")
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
		SET state = ?, result_ref = ?, settlement_id = ?, lease_expires_at = NULL, pending_terminal_refresh = 0,
		    next_attempt_at = ?, version = version + 1, updated_at = ?
		WHERE wait_id = ? AND version = ? AND state IN (?, ?)`),
		state, resultRef, "settle_"+waitID, now.UTC(), now.UTC(), waitID, expectedVersion,
		models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting)
	if err != nil {
		return nil, false, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return nil, false, err
	}
	updated, err := workflowWaitByIDTx(ctx, tx, r.db, current.TaskID, current.SessionID, current.SessionIncarnationID, waitID)
	if err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return updated, changed == 1, nil
}

func (r *Repository) findWorkflowWaitByID(ctx context.Context, waitID string) (*models.WorkflowWait, error) {
	row := r.db.QueryRowxContext(ctx, r.db.Rebind(`SELECT `+workflowWaitColumns+` FROM workflow_waits WHERE wait_id = ?`), waitID)
	wait, err := scanWorkflowWait(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWorkflowWaitNotFound
	}
	return wait, err
}

func workflowWaitIsObservable(state string) bool {
	return state == models.WorkflowWaitStateRegistered || state == models.WorkflowWaitStateWaiting
}

func workflowWaitNeedsDispatch(state string) bool {
	return state == models.WorkflowWaitStateReady || state == models.WorkflowWaitStateExpired ||
		state == models.WorkflowWaitStateSuperseded
}

func (r *Repository) HasWorkflowWaitForTurn(ctx context.Context, taskID, sessionID, incarnationID, turnID string) (bool, error) {
	var found bool
	err := r.db.GetContext(ctx, &found, r.db.Rebind(`SELECT EXISTS (
		SELECT 1 FROM workflow_waits
		WHERE task_id = ? AND session_id = ? AND session_incarnation_id = ? AND yield_turn_id = ?
		  AND state IN (?, ?, ?, ?, ?, ?, ?, ?, ?)
	)`), taskID, sessionID, incarnationID, turnID,
		models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting, models.WorkflowWaitStateReady,
		models.WorkflowWaitStateExpired, models.WorkflowWaitStateSuperseded, models.WorkflowWaitStateDispatching,
		models.WorkflowWaitStateDelivered, models.WorkflowWaitStateDispatched, models.WorkflowWaitStateCancelled)
	return found, err
}

// YieldWorkflowWaitForTurn records the workflow-specific turn disposition.
// Settled waits still suppress completion until their wake is admitted.
func (r *Repository) YieldWorkflowWaitForTurn(
	ctx context.Context,
	taskID, sessionID, incarnationID, turnID string,
	now time.Time,
) (bool, error) {
	if taskID == "" || sessionID == "" || incarnationID == "" || turnID == "" {
		return false, nil
	}
	var waitID string
	if err := r.db.GetContext(ctx, &waitID, r.db.Rebind(`SELECT wait_id FROM workflow_waits
		WHERE task_id = ? AND session_id = ? AND session_incarnation_id = ? AND yield_turn_id = ?
		  AND state IN (?, ?, ?, ?, ?, ?, ?, ?, ?) ORDER BY created_at DESC LIMIT 1`),
		taskID, sessionID, incarnationID, turnID,
		models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting, models.WorkflowWaitStateReady,
		models.WorkflowWaitStateExpired, models.WorkflowWaitStateSuperseded, models.WorkflowWaitStateDispatching,
		models.WorkflowWaitStateDelivered, models.WorkflowWaitStateDispatched, models.WorkflowWaitStateCancelled); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskRowInTx(ctx, tx, taskID); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_waits SET state = ?, version = version + 1, updated_at = ?
		WHERE wait_id = ? AND state = ?`), models.WorkflowWaitStateWaiting, now.UTC(), waitID,
		models.WorkflowWaitStateRegistered)
	if err != nil {
		return false, err
	}
	if _, err := result.RowsAffected(); err != nil {
		return false, err
	}
	var found bool
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT EXISTS (SELECT 1 FROM workflow_waits
		WHERE task_id = ? AND session_id = ? AND session_incarnation_id = ? AND yield_turn_id = ?
		  AND state IN (?, ?, ?, ?, ?, ?, ?, ?))`), taskID, sessionID, incarnationID, turnID,
		models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting, models.WorkflowWaitStateReady,
		models.WorkflowWaitStateExpired, models.WorkflowWaitStateSuperseded, models.WorkflowWaitStateDispatching,
		models.WorkflowWaitStateDelivered, models.WorkflowWaitStateDispatched).Scan(&found); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return found, nil
}

func (r *Repository) CancelWorkflowWait(
	ctx context.Context,
	taskID, sessionID, incarnationID, waitID, operationID, payloadDigest string,
	now time.Time,
) (*models.WorkflowWait, bool, error) {
	if err := validateWorkflowWaitCancellationIdentity(taskID, sessionID, incarnationID, waitID, operationID, payloadDigest); err != nil {
		return nil, false, err
	}
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskRowInTx(ctx, tx, taskID); err != nil {
		return nil, false, err
	}
	wait, err := workflowWaitByIDTx(ctx, tx, r.db, taskID, sessionID, incarnationID, waitID)
	if err != nil {
		return nil, false, err
	}
	if wait.CancelOperationID != "" {
		return replayWorkflowWaitCancellationTx(tx, wait, operationID, payloadDigest)
	}
	if !workflowWaitCancelable(wait.State) {
		if err := tx.Commit(); err != nil {
			return nil, false, err
		}
		return wait, false, nil
	}
	changed, err := cancelWorkflowWaitTx(ctx, tx, r.db, wait, operationID, payloadDigest, now)
	if err != nil {
		return nil, false, err
	}
	wait, err = workflowWaitByIDTx(ctx, tx, r.db, taskID, sessionID, incarnationID, waitID)
	if err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return wait, changed, nil
}

func validateWorkflowWaitCancellationIdentity(taskID, sessionID, incarnationID, waitID, operationID, payloadDigest string) error {
	if taskID == "" || sessionID == "" || incarnationID == "" || waitID == "" || operationID == "" || payloadDigest == "" {
		return errors.New("workflow wait cancellation identity is incomplete")
	}
	return nil
}

func replayWorkflowWaitCancellationTx(
	tx *sqlx.Tx,
	wait *models.WorkflowWait,
	operationID, payloadDigest string,
) (*models.WorkflowWait, bool, error) {
	if wait.CancelOperationID != operationID || wait.CancelPayloadDigest != payloadDigest {
		return nil, false, repoerrors.ErrTaskOperationConflict
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return wait, false, nil
}

func cancelWorkflowWaitTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	wait *models.WorkflowWait,
	operationID, payloadDigest string,
	now time.Time,
) (bool, error) {
	result, err := tx.ExecContext(ctx, db.Rebind(`UPDATE workflow_waits
		SET state = ?, cancel_operation_id = ?, cancel_payload_digest = ?, version = version + 1,
		    lease_expires_at = NULL, updated_at = ?
		WHERE task_id = ? AND session_id = ? AND session_incarnation_id = ? AND wait_id = ? AND version = ?
		  AND state IN (?, ?, ?, ?, ?)`),
		models.WorkflowWaitStateCancelled, operationID, payloadDigest, now.UTC(),
		wait.TaskID, wait.SessionID, wait.SessionIncarnationID, wait.WaitID,
		wait.Version, models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting, models.WorkflowWaitStateReady,
		models.WorkflowWaitStateExpired, models.WorkflowWaitStateSuperseded)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return changed == 1, nil
}

func workflowWaitByIDTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	taskID, sessionID, incarnationID, waitID string,
) (*models.WorkflowWait, error) {
	row := tx.QueryRowxContext(ctx, db.Rebind(`SELECT `+workflowWaitColumns+`
		FROM workflow_waits WHERE task_id = ? AND session_id = ? AND session_incarnation_id = ? AND wait_id = ?`),
		taskID, sessionID, incarnationID, waitID)
	wait, err := scanWorkflowWait(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWorkflowWaitNotFound
	}
	return wait, err
}

func workflowWaitCancelable(state string) bool {
	return state == models.WorkflowWaitStateRegistered || state == models.WorkflowWaitStateWaiting ||
		state == models.WorkflowWaitStateReady || state == models.WorkflowWaitStateExpired ||
		state == models.WorkflowWaitStateSuperseded
}

// RebaseWorkflowWaitCI releases the current evaluation without resetting
// its observation budget, deadline or registration receipt.
func (r *Repository) RebaseWorkflowWaitCI(ctx context.Context, waitID string, version int64, cursor string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_waits
 SET source_cursor = ?, lease_expires_at = NULL, version = version + 1
 WHERE wait_id = ? AND version = ? AND kind = ? AND state IN (?, ?)`),
		cursor, waitID, version, models.WorkflowWaitKindCI, models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting)
	return err
}
