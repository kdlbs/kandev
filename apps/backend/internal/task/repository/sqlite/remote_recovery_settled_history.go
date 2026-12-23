package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
)

// VerifySettledRemoteHistoricalOwner proves that one historical settled
// recovery record still matches the retained live owner, has a durable
// terminal submission, contiguous projected delivery coverage through the
// authenticated high-water, and no outstanding turn, block or newer work.
// It is read-only and never repairs metadata, receipts or cursors.
func (r *Repository) VerifySettledRemoteHistoricalOwner(
	ctx context.Context,
	request models.RemoteSettledOwnerRequest,
) (bool, error) {
	if !validSettledRemoteHistoricalRequest(request) {
		return false, nil
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), request.SessionID); err != nil {
		return false, err
	}
	if err := lockAgentDeliveryWrites(ctx, tx, r.db.DriverName(),
		[]string{request.SessionID}, []string{request.StreamID}); err != nil {
		return false, err
	}
	valid, err := r.settledRemoteHistoricalOwnerTx(ctx, tx, request)
	if err != nil || !valid {
		return false, err
	}
	return true, tx.Commit()
}

func validSettledRemoteHistoricalRequest(request models.RemoteSettledOwnerRequest) bool {
	return request.TaskID != "" && request.SessionID != "" && request.ExecutionID != "" &&
		request.IncarnationID != "" && request.HarnessGeneration > 0 &&
		request.SubmissionID != "" && request.StreamID != "" &&
		request.RecoveryRevision > 0 && request.StreamHighWater > 0
}

func (r *Repository) settledRemoteHistoricalOwnerTx(
	ctx context.Context,
	tx *sqlx.Tx,
	request models.RemoteSettledOwnerRequest,
) (bool, error) {
	if valid, err := r.settledRemoteHistoricalSessionTx(ctx, tx, request); err != nil || !valid {
		return false, err
	}
	if valid, err := r.settledRemoteHistoricalGenerationTx(ctx, tx, request); err != nil || !valid {
		return false, err
	}
	if valid, err := r.settledRemoteHistoricalSubmissionTx(ctx, tx, request); err != nil || !valid {
		return false, err
	}
	if valid, err := r.settledRemoteHistoricalCursorTx(ctx, tx, request); err != nil || !valid {
		return false, err
	}
	if valid, err := r.settledRemoteHistoricalNoOtherWorkTx(ctx, tx, request); err != nil || !valid {
		return false, err
	}
	return r.settledRemoteHistoricalNoOpenTurnTx(ctx, tx, request)
}

func (r *Repository) settledRemoteHistoricalSessionTx(
	ctx context.Context,
	tx *sqlx.Tx,
	request models.RemoteSettledOwnerRequest,
) (bool, error) {
	var taskID, incarnationID, executionID string
	var state models.TaskSessionState
	var metadata sql.NullString
	var archivedAt sql.NullTime
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT ts.task_id, ts.queue_incarnation_id, COALESCE(er.agent_execution_id, ''),
		       ts.state, ts.metadata, t.archived_at
		FROM task_sessions ts
		LEFT JOIN executors_running er ON er.session_id = ts.id
		JOIN tasks t ON t.id = ts.task_id
		WHERE ts.id = ?`), request.SessionID).Scan(
		&taskID, &incarnationID, &executionID, &state, &metadata, &archivedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if taskID != request.TaskID || incarnationID != request.IncarnationID ||
		executionID != request.ExecutionID || archivedAt.Valid ||
		!settledRemoteHistoricalSessionStateAllowed(state) {
		return false, nil
	}
	values, err := decodeAgentDeliveryMetadata(metadata)
	if err != nil {
		return false, err
	}
	recovery, exists, err := agentDeliveryRecoveryFromMetadata(values)
	if err != nil || !exists {
		return false, err
	}
	if recovery.Phase != models.AgentDeliveryRecoverySettled ||
		recovery.Revision != request.RecoveryRevision ||
		recovery.SessionID != request.SessionID || recovery.AgentExecutionID != request.ExecutionID ||
		recovery.SubmissionID != request.SubmissionID || recovery.StreamID != request.StreamID ||
		recovery.IncarnationID != request.IncarnationID ||
		recovery.HarnessGeneration != request.HarnessGeneration ||
		recovery.PromptGeneration == 0 || recovery.HistoryGap != nil {
		return false, nil
	}
	return true, nil
}

func settledRemoteHistoricalSessionStateAllowed(state models.TaskSessionState) bool {
	switch state {
	case models.TaskSessionStateStarting, models.TaskSessionStateRunning,
		models.TaskSessionStateWaitingForInput, models.TaskSessionStateIdle:
		return true
	default:
		return false
	}
}

func (r *Repository) settledRemoteHistoricalGenerationTx(
	ctx context.Context,
	tx *sqlx.Tx,
	request models.RemoteSettledOwnerRequest,
) (bool, error) {
	var current models.HarnessSessionGeneration
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT generation, native_session_id
		FROM harness_session_generations
		WHERE session_id = ? AND incarnation_id = ?
		ORDER BY generation DESC LIMIT 1`),
		request.SessionID, request.IncarnationID).Scan(
		&current.Generation, &current.NativeSessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return current.Generation == request.HarnessGeneration && current.NativeSessionID != "", nil
}

func (r *Repository) settledRemoteHistoricalSubmissionTx(
	ctx context.Context,
	tx *sqlx.Tx,
	request models.RemoteSettledOwnerRequest,
) (bool, error) {
	var sessionID, incarnationID, payloadHash string
	var generation int64
	var state models.DeliverySubmissionState
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT session_id, incarnation_id, harness_generation, state, payload_hash
		FROM agent_delivery_submissions WHERE id = ?`), request.SubmissionID).Scan(
		&sessionID, &incarnationID, &generation, &state, &payloadHash)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return sessionID == request.SessionID && incarnationID == request.IncarnationID &&
		generation == request.HarnessGeneration && payloadHash != "" &&
		isTerminalAgentDeliverySubmission(state), nil
}

func (r *Repository) settledRemoteHistoricalCursorTx(
	ctx context.Context,
	tx *sqlx.Tx,
	request models.RemoteSettledOwnerRequest,
) (bool, error) {
	var sessionID, incarnationID, streamID string
	var generation, received, projected int64
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT session_id, incarnation_id, harness_generation, stream_id,
		       received_sequence, projected_sequence
		FROM agent_delivery_cursors WHERE stream_id = ?`), request.StreamID).Scan(
		&sessionID, &incarnationID, &generation, &streamID, &received, &projected)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if sessionID != request.SessionID || incarnationID != request.IncarnationID ||
		generation != request.HarnessGeneration || streamID != request.StreamID {
		return false, nil
	}
	return projected == received && projected == request.StreamHighWater, nil
}

func (r *Repository) settledRemoteHistoricalNoOtherWorkTx(
	ctx context.Context,
	tx *sqlx.Tx,
	request models.RemoteSettledOwnerRequest,
) (bool, error) {
	var unresolved int
	if err := tx.GetContext(ctx, &unresolved, r.db.Rebind(`
		SELECT COUNT(*) FROM agent_delivery_submissions
		WHERE session_id = ? AND incarnation_id = ? AND harness_generation <= ?
		  AND id <> ? AND state IN (?, ?, ?, ?)`),
		request.SessionID, request.IncarnationID, request.HarnessGeneration,
		request.SubmissionID,
		models.DeliverySubmissionPrepared, models.DeliverySubmissionAccepted,
		models.DeliverySubmissionDispatching, models.DeliverySubmissionInterruptedUnknown,
	); err != nil {
		return false, err
	}
	if unresolved > 0 {
		return false, nil
	}
	var blocks int
	if err := tx.GetContext(ctx, &blocks, r.db.Rebind(`
		SELECT COUNT(*) FROM session_recovery_blocks
		WHERE session_id = ? AND incarnation_id = ? AND expected_generation = ?
		  AND state = ?`),
		request.SessionID, request.IncarnationID, request.HarnessGeneration,
		models.RecoveryBlockOpen,
	); err != nil {
		return false, err
	}
	return blocks == 0, nil
}

func (r *Repository) settledRemoteHistoricalNoOpenTurnTx(
	ctx context.Context,
	tx *sqlx.Tx,
	request models.RemoteSettledOwnerRequest,
) (bool, error) {
	predicate, _ := currentTurnAuthority(r.db.DriverName(), "turn_row")
	var open int
	query := `SELECT COUNT(*) FROM task_session_turns turn_row
		WHERE turn_row.task_session_id = ? AND turn_row.completed_at IS NULL AND ` + predicate
	if err := tx.GetContext(ctx, &open, r.db.Rebind(query), request.SessionID); err != nil {
		return false, err
	}
	return open == 0, nil
}
