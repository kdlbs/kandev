package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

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
	return matchesHistoricalRecovery(recovery, request), nil
}

func matchesHistoricalRecovery(recovery models.AgentDeliveryRecovery, request models.RemoteSettledOwnerRequest) bool {
	if recovery.Phase != models.AgentDeliveryRecoverySettled ||
		recovery.Revision != request.RecoveryRevision ||
		recovery.SessionID != request.SessionID || recovery.AgentExecutionID != request.ExecutionID ||
		recovery.SubmissionID != request.SubmissionID || recovery.StreamID != request.StreamID ||
		recovery.IncarnationID != request.IncarnationID ||
		recovery.HarnessGeneration != request.HarnessGeneration ||
		recovery.PromptGeneration == 0 || recovery.HistoryGap != nil {
		return false
	}
	return true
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
	return received == projected && projected == request.StreamHighWater, nil
}

// FilterResolvedHistoricalAgentDeliverySubmissions removes older
// interrupted_unknown rows that carry one exact explicit resume resolution
// before the session's pinned settled prompt. Every other submission stays in
// the active recovery set so unresolved, ambiguous, newer or unrelated
// evidence continues to block attachment.
func (r *Repository) FilterResolvedHistoricalAgentDeliverySubmissions(
	ctx context.Context,
	sessionID string,
	submissions []*models.AgentDeliverySubmission,
) ([]*models.AgentDeliverySubmission, error) {
	return r.filterResolvedHistoricalAgentDeliverySubmissions(ctx, sessionID, submissions, false)
}

func (r *Repository) FilterResolvedLiveHistoricalAgentDeliverySubmissions(ctx context.Context, sessionID string, submissions []*models.AgentDeliverySubmission) ([]*models.AgentDeliverySubmission, error) {
	return r.filterResolvedHistoricalAgentDeliverySubmissions(ctx, sessionID, submissions, true)
}

func (r *Repository) filterResolvedHistoricalAgentDeliverySubmissions(ctx context.Context, sessionID string, submissions []*models.AgentDeliverySubmission, allowPair bool) ([]*models.AgentDeliverySubmission, error) {
	if sessionID == "" || len(submissions) == 0 {
		return submissions, nil
	}
	tx, err := r.ro.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	return r.filterResolvedHistoricalSubmissionsTx(ctx, tx, sessionID, submissions, allowPair)
}

func (r *Repository) filterResolvedHistoricalSubmissionsTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID string,
	submissions []*models.AgentDeliverySubmission,
	allowPair bool,
) ([]*models.AgentDeliverySubmission, error) {
	pinnedCreatedAt, streamID, err := r.settledHistoricalPinTimeTx(ctx, tx, sessionID)
	if err != nil {
		return nil, err
	}
	if pinnedCreatedAt.IsZero() {
		return submissions, nil
	}
	filtered := make([]*models.AgentDeliverySubmission, 0, len(submissions))
	for _, submission := range submissions {
		if submission == nil || submission.State != models.DeliverySubmissionInterruptedUnknown ||
			submission.CreatedAt.IsZero() || !submission.CreatedAt.Before(pinnedCreatedAt) {
			filtered = append(filtered, submission)
			continue
		}
		resolved, err := r.settledHistoricalInterruptedSubmissionResolvedTx(
			ctx, tx,
			models.RemoteSettledOwnerRequest{StreamID: streamID, SessionID: submission.SessionID, IncarnationID: submission.IncarnationID},
			settledHistoricalSubmissionRow{
				ID: submission.ID, State: submission.State,
				HarnessGeneration: submission.HarnessGeneration, CreatedAt: submission.CreatedAt,
			},
			pinnedCreatedAt, allowPair,
		)
		if err != nil {
			return nil, err
		}
		if !resolved {
			filtered = append(filtered, submission)
		}
	}
	return filtered, nil
}

type settledHistoricalSubmissionRow struct {
	ID                string                         `db:"id"`
	State             models.DeliverySubmissionState `db:"state"`
	HarnessGeneration int64                          `db:"harness_generation"`
	CreatedAt         time.Time                      `db:"created_at"`
}

type settledHistoricalBlockRow struct {
	Reason            string       `db:"reason"`
	StreamID          string       `db:"delivery_stream_id"`
	CreatedAt         time.Time    `db:"created_at"`
	State             string       `db:"state"`
	AuthorizedAction  string       `db:"authorized_action"`
	ConsumerReference string       `db:"consumer_reference"`
	ResolvedAt        sql.NullTime `db:"resolved_at"`
}

func (r *Repository) settledRemoteHistoricalNoOtherWorkTx(
	ctx context.Context,
	tx *sqlx.Tx,
	request models.RemoteSettledOwnerRequest,
) (bool, error) {
	var pinnedCreatedAt time.Time
	if err := tx.GetContext(ctx, &pinnedCreatedAt, r.db.Rebind(`
		SELECT created_at FROM agent_delivery_submissions
		WHERE id = ? AND session_id = ? AND incarnation_id = ?`),
		request.SubmissionID, request.SessionID, request.IncarnationID); err != nil {
		return false, err
	}
	var submissions []settledHistoricalSubmissionRow
	if err := tx.SelectContext(ctx, &submissions, r.db.Rebind(`
		SELECT id, state, harness_generation, created_at
		FROM agent_delivery_submissions
		WHERE session_id = ? AND incarnation_id = ? AND harness_generation <= ?
		  AND id <> ?`),
		request.SessionID, request.IncarnationID, request.HarnessGeneration,
		request.SubmissionID,
	); err != nil {
		return false, err
	}
	for _, submission := range submissions {
		switch submission.State {
		case models.DeliverySubmissionPrepared, models.DeliverySubmissionAccepted,
			models.DeliverySubmissionDispatching:
			return false, nil
		case models.DeliverySubmissionInterruptedUnknown:
			if !submission.CreatedAt.Before(pinnedCreatedAt) {
				return false, nil
			}
			resolved, err := r.settledHistoricalInterruptedSubmissionResolvedTx(
				ctx, tx, request, submission, pinnedCreatedAt, true,
			)
			if err != nil || !resolved {
				return false, err
			}
		}
	}
	var blocks int
	if err := tx.GetContext(ctx, &blocks, r.db.Rebind(`
		SELECT COUNT(*) FROM session_recovery_blocks
		WHERE session_id = ? AND incarnation_id = ? AND expected_generation <= ?
		  AND state = ?`),
		request.SessionID, request.IncarnationID, request.HarnessGeneration,
		models.RecoveryBlockOpen,
	); err != nil {
		return false, err
	}
	return blocks == 0, nil
}

// A restored connection may precede an explicit resume of the same interruption.
// Neither record alone proves this sequence.
func verifiedReconnectThenResume(first, last settledHistoricalBlockRow, streamID string, submitted, pinned time.Time) bool {
	if last.AuthorizedAction == "durable_delivery_reconnected" {
		first, last = last, first
	}
	if streamID == "" || first.AuthorizedAction != "durable_delivery_reconnected" ||
		first.Reason != "unknown_prompt_outcome" || last.AuthorizedAction != nativeResumeRecoveryAction ||
		last.Reason != "unresolved_durable_work" {
		return false
	}
	for _, block := range []settledHistoricalBlockRow{first, last} {
		if !blockResolvedForStream(block, streamID) {
			return false
		}
	}
	return !first.CreatedAt.Before(submitted) && first.ResolvedAt.Time.Before(last.CreatedAt) && last.ResolvedAt.Time.Before(pinned)
}

func blockResolvedForStream(block settledHistoricalBlockRow, streamID string) bool {
	return block.State == models.RecoveryBlockResolved && block.StreamID == streamID && block.ConsumerReference == "agent_delivery" && block.ResolvedAt.Valid && !block.CreatedAt.IsZero() && !block.ResolvedAt.Time.Before(block.CreatedAt)
}

func (r *Repository) settledHistoricalInterruptedSubmissionResolvedTx(
	ctx context.Context,
	tx *sqlx.Tx,
	request models.RemoteSettledOwnerRequest,
	submission settledHistoricalSubmissionRow,
	pinnedCreatedAt time.Time,
	allowPair bool,
) (bool, error) {
	var blocks []settledHistoricalBlockRow
	if err := tx.SelectContext(ctx, &blocks, r.db.Rebind(`
		SELECT state, authorized_action, consumer_reference, resolved_at,
               reason, COALESCE(delivery_stream_id, '') AS delivery_stream_id, created_at
		FROM session_recovery_blocks
		WHERE session_id = ? AND incarnation_id = ? AND expected_generation = ?
		  AND delivery_submission_id = ?`),
		request.SessionID, request.IncarnationID, submission.HarnessGeneration,
		submission.ID,
	); err != nil {
		return false, err
	}
	if allowPair && len(blocks) == 2 {
		return verifiedReconnectThenResume(blocks[0], blocks[1], request.StreamID, submission.CreatedAt, pinnedCreatedAt), nil
	}
	if len(blocks) != 1 {
		return false, nil
	}
	block := blocks[0]
	consumerAllowed := block.ConsumerReference == "" ||
		block.ConsumerReference == "agent_delivery"
	if block.State != models.RecoveryBlockResolved ||
		block.AuthorizedAction != nativeResumeRecoveryAction || !consumerAllowed ||
		!block.ResolvedAt.Valid || block.ResolvedAt.Time.IsZero() {
		return false, nil
	}
	resolvedAt := block.ResolvedAt.Time
	if resolvedAt.Before(submission.CreatedAt) || !resolvedAt.Before(pinnedCreatedAt) {
		return false, nil
	}
	return true, nil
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

func (r *Repository) settledHistoricalPinTimeTx(ctx context.Context, tx *sqlx.Tx, sessionID string) (time.Time, string, error) {
	var metadata sql.NullString
	err := tx.GetContext(ctx, &metadata, r.db.Rebind(`
		SELECT metadata FROM task_sessions WHERE id = ?`), sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, "", nil
	}
	if err != nil {
		return time.Time{}, "", err
	}
	decoded, err := decodeAgentDeliveryMetadata(metadata)
	if err != nil {
		return time.Time{}, "", err
	}
	recovery, exists, err := agentDeliveryRecoveryFromMetadata(decoded)
	if err != nil {
		return time.Time{}, "", err
	}
	if !exists || recovery.Phase != models.AgentDeliveryRecoverySettled ||
		recovery.SessionID != sessionID || recovery.SubmissionID == "" {
		return time.Time{}, "", nil
	}

	at, err := r.terminalSubmissionTimeTx(ctx, tx, recovery)
	return at, recovery.StreamID, err
}

func (r *Repository) terminalSubmissionTimeTx(ctx context.Context, tx *sqlx.Tx, recovery models.AgentDeliveryRecovery) (time.Time, error) {
	var pinnedSessionID, pinnedIncarnationID string
	var pinnedGeneration int64
	var pinnedState models.DeliverySubmissionState
	var pinnedCreatedAt time.Time
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT session_id, incarnation_id, harness_generation, state, created_at
		FROM agent_delivery_submissions WHERE id = ?`), recovery.SubmissionID).Scan(
		&pinnedSessionID, &pinnedIncarnationID, &pinnedGeneration, &pinnedState, &pinnedCreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	if pinnedSessionID != recovery.SessionID || pinnedIncarnationID != recovery.IncarnationID ||
		pinnedGeneration != recovery.HarnessGeneration || !isTerminalAgentDeliverySubmission(pinnedState) ||
		pinnedCreatedAt.IsZero() {
		return time.Time{}, nil
	}

	return pinnedCreatedAt, nil
}
