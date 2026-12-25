package sqlite

import (
	"context"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/task/models"
)

// ClaimWorkflowWaitDispatch writes the durable relay intent before queue
// admission. A restarted worker reuses the same queue_message_id.
func (r *Repository) ClaimWorkflowWaitDispatch(
	ctx context.Context,
	waitID string,
	now time.Time,
) (*models.WorkflowWait, bool, error) {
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
	updated, acquired, err := r.claimWorkflowWaitDispatchTx(ctx, tx, current, now)
	if err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return updated, acquired, nil
}

func (r *Repository) claimWorkflowWaitDispatchTx(
	ctx context.Context,
	tx *sqlx.Tx,
	current *models.WorkflowWait,
	now time.Time,
) (*models.WorkflowWait, bool, error) {
	if !workflowWaitDispatchClaimable(current, now) {
		return current, false, nil
	}
	queueID := current.QueueMessageID
	if queueID == "" {
		queueID = "wfwait_wake_" + current.WaitID
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_waits
		SET state = ?, queue_message_id = ?, lease_expires_at = ?, version = version + 1, updated_at = ?
		WHERE wait_id = ? AND version = ? AND state IN (?, ?, ?, ?)
		  AND next_attempt_at <= ? AND (lease_expires_at IS NULL OR lease_expires_at <= ?)`),
		models.WorkflowWaitStateDispatching, queueID, now.UTC().Add(workflowWaitEvaluationLease), now.UTC(),
		current.WaitID, current.Version, models.WorkflowWaitStateReady, models.WorkflowWaitStateExpired,
		models.WorkflowWaitStateSuperseded, models.WorkflowWaitStateDispatching, now.UTC(), now.UTC())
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

func workflowWaitDispatchClaimable(wait *models.WorkflowWait, now time.Time) bool {
	if wait.State == models.WorkflowWaitStateDispatching && wait.LeaseExpiresAt.After(now) {
		return false
	}
	if wait.NextAttemptAt.After(now) {
		return false
	}
	return wait.State == models.WorkflowWaitStateDispatching || workflowWaitNeedsDispatch(wait.State)
}

func (r *Repository) ReleaseWorkflowWaitDispatch(
	ctx context.Context,
	waitID string,
	version int64,
	retryAt, now time.Time,
) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_waits SET lease_expires_at = NULL,
		next_attempt_at = ?, updated_at = ? WHERE wait_id = ? AND version = ? AND state = ?`),
		retryAt.UTC(), now.UTC(), waitID, version, models.WorkflowWaitStateDispatching)
	return err
}

func (r *Repository) MarkWorkflowWaitDispatched(ctx context.Context, waitID string, version int64, now time.Time) (bool, error) {
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_waits SET state = ?, lease_expires_at = NULL,
		version = version + 1, updated_at = ? WHERE wait_id = ? AND version = ? AND state = ?`),
		models.WorkflowWaitStateDispatched, now.UTC(), waitID, version, models.WorkflowWaitStateDispatching)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed == 1, err
}

func (r *Repository) AbandonWorkflowWaitDispatch(ctx context.Context, waitID string, version int64, now time.Time) (bool, error) {
	current, err := r.findWorkflowWaitByID(ctx, waitID)
	if err != nil || current == nil {
		return false, err
	}
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskRowInTx(ctx, tx, current.TaskID); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE workflow_waits SET state = ?, lease_expires_at = NULL,
		version = version + 1, updated_at = ? WHERE wait_id = ? AND version = ?
		AND state IN (?, ?, ?, ?) AND (lease_expires_at IS NULL OR lease_expires_at <= ?)`),
		models.WorkflowWaitStateAbandoned, now.UTC(), waitID, version,
		models.WorkflowWaitStateReady, models.WorkflowWaitStateExpired, models.WorkflowWaitStateSuperseded,
		models.WorkflowWaitStateDispatching, now.UTC())
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return changed == 1, nil
}
