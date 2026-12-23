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

// ClaimWorkflowWaitEvaluation persists the budget charge and lease before a
// source read. Event refreshes have their own five-minute coalescing window;
// scheduled fallback reads use next_attempt_at.
func (r *Repository) ClaimWorkflowWaitEvaluation(
	ctx context.Context,
	waitID string,
	now time.Time,
	event bool,
) (*models.WorkflowWait, bool, bool, error) {
	return r.claimWorkflowWaitEvaluation(ctx, waitID, now, event, false, false)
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
	return r.claimWorkflowWaitEvaluation(ctx, waitID, now, false, true, false)
}

// ClaimWorkflowWaitRestartEvaluation performs the one immediate restart read
// without consuming the event-refresh slot, leaving that reserved capacity for
// terminal hints that arrive after startup reconciliation.
func (r *Repository) ClaimWorkflowWaitRestartEvaluation(
	ctx context.Context,
	waitID string,
	now time.Time,
) (*models.WorkflowWait, bool, bool, error) {
	return r.claimWorkflowWaitEvaluation(ctx, waitID, now, false, true, true)
}

// MarkWorkflowWaitEventPending records a terminal hint that arrived while an
// evaluation lease was held. Lowering next_attempt_at makes the lease owner
// re-read the authority with the reserved event refresh once it releases.
func (r *Repository) MarkWorkflowWaitEventPending(
	ctx context.Context,
	waitID string,
	now time.Time,
) (bool, error) {
	if waitID == "" || now.IsZero() {
		return false, errors.New("workflow wait event request is incomplete")
	}
	staleBefore := now.UTC().Add(-models.WorkflowWaitObservationInterval)
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_waits
		SET next_attempt_at = ?, updated_at = ?
		WHERE wait_id = ? AND state IN (?, ?) AND deadline > ?
		  AND lease_expires_at > ?
		  AND (last_event_at IS NULL OR last_event_at <= ?)
		  AND next_attempt_at > ?`),
		now.UTC(), now.UTC(), waitID, models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting,
		now.UTC(), now.UTC(), staleBefore, now.UTC())
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed == 1, err
}

func (r *Repository) claimWorkflowWaitEvaluation(
	ctx context.Context,
	waitID string,
	now time.Time,
	event, registration, restart bool,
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
	updated, acquired, exhausted, err := r.claimWorkflowWaitEvaluationTx(ctx, tx, current, now, event, registration, restart)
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
	event, registration, restart bool,
) (*models.WorkflowWait, bool, bool, error) {
	if registration {
		if !workflowWaitIsObservable(current.State) || !current.Deadline.After(now) || current.LeaseExpiresAt.After(now) {
			return current, false, false, nil
		}
	} else if !workflowWaitEvaluationDue(current, now, event) {
		return current, false, false, nil
	}
	if current.Evaluations+current.RestartEvaluations >= current.EvaluationBudget() {
		return current, false, true, nil
	}
	updated, acquired, err := r.recordWorkflowWaitEvaluationTx(ctx, tx, current, now, event, restart)
	return updated, acquired, false, err
}

func workflowWaitEvaluationDue(wait *models.WorkflowWait, now time.Time, event bool) bool {
	if !workflowWaitIsObservable(wait.State) || !wait.Deadline.After(now) || wait.LeaseExpiresAt.After(now) {
		return false
	}
	if event {
		return wait.LastEventAt.IsZero() || now.Sub(wait.LastEventAt) >= models.WorkflowWaitObservationInterval
	}
	return !wait.NextAttemptAt.After(now)
}

func (r *Repository) recordWorkflowWaitEvaluationTx(
	ctx context.Context,
	tx *sqlx.Tx,
	current *models.WorkflowWait,
	now time.Time,
	event, restart bool,
) (*models.WorkflowWait, bool, error) {
	nextAttempt := current.NextAttemptAt
	lastEvent := current.LastEventAt
	if event {
		lastEvent = now.UTC()
	}
	// A small positive offset avoids synchronized catch-up reads after restart.
	// Event refreshes also advance next_attempt_at so an extra hint cannot keep
	// the wait permanently due for scheduled fallback observations.
	scheduled := now.UTC().Add(models.WorkflowWaitObservationInterval + 15*time.Second)
	if !event || scheduled.After(nextAttempt) {
		nextAttempt = scheduled
	}
	evaluationIncrement, restartIncrement := 1, 0
	if restart {
		evaluationIncrement, restartIncrement = 0, 1
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_waits
		SET evaluations = evaluations + ?, restart_evaluations = restart_evaluations + ?,
		    last_event_at = ?, next_attempt_at = ?, lease_expires_at = ?, version = version + 1, updated_at = ?
		WHERE wait_id = ? AND version = ? AND state IN (?, ?)`),
		evaluationIncrement, restartIncrement, nullWorkflowWaitTime(lastEvent), nextAttempt,
		now.UTC().Add(workflowWaitEvaluationLease), now.UTC(),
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
		SET state = ?, result_ref = ?, settlement_id = ?, lease_expires_at = NULL, next_attempt_at = ?,
		    version = version + 1, updated_at = ?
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
		  AND state IN (?, ?, ?, ?, ?, ?, ?, ?)
	)`), taskID, sessionID, incarnationID, turnID,
		models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting, models.WorkflowWaitStateReady,
		models.WorkflowWaitStateExpired, models.WorkflowWaitStateSuperseded, models.WorkflowWaitStateDispatching,
		models.WorkflowWaitStateDispatched, models.WorkflowWaitStateCancelled)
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
		  AND state IN (?, ?, ?, ?, ?, ?, ?, ?) ORDER BY created_at DESC LIMIT 1`),
		taskID, sessionID, incarnationID, turnID,
		models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting, models.WorkflowWaitStateReady,
		models.WorkflowWaitStateExpired, models.WorkflowWaitStateSuperseded, models.WorkflowWaitStateDispatching,
		models.WorkflowWaitStateDispatched, models.WorkflowWaitStateCancelled); err != nil {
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
		  AND state IN (?, ?, ?, ?, ?, ?, ?))`), taskID, sessionID, incarnationID, turnID,
		models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting, models.WorkflowWaitStateReady,
		models.WorkflowWaitStateExpired, models.WorkflowWaitStateSuperseded, models.WorkflowWaitStateDispatching,
		models.WorkflowWaitStateDispatched).Scan(&found); err != nil {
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
