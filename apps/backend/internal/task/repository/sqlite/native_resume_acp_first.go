package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

const (
	acpFirstSettlementReason       = "acp_first_settlement"
	agentDeliveryConsumerReference = "agent_delivery"
)

// resolveACPFirstSessionRecoveryBlock settles incomplete or legacy delivery
// bookkeeping after the native conversation loaded into an idle execution.
// The transaction preserves immutable payloads, resolves only agent_delivery
// fences, and publishes one deduplicated interruption notice.
//
//nolint:cyclop // The settlement transaction keeps identity verification and each ordered mutation in one commit.
func (r *Repository) resolveACPFirstSessionRecoveryBlock(
	ctx context.Context,
	id string,
	proof *models.NativeResumeDeliveryEvidence,
	completedAt time.Time,
) (bool, error) {
	if completedAt.IsZero() {
		completedAt = r.nowUTC()
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), proof.SessionID); err != nil {
		return false, err
	}
	if err := lockAgentDeliveryWrites(ctx, tx, r.db.DriverName(), []string{proof.SessionID}, []string{proof.StreamID}); err != nil {
		return false, err
	}
	valid, err := r.verifyACPFirstSnapshotTx(ctx, tx, proof)
	if err != nil || !valid {
		if err == nil {
			r.logNativeResumeResolutionRefusal(proof, id, nativeResumeResolutionSnapshot)
		}
		return false, err
	}
	block, err := r.readACPFirstBlockTx(ctx, tx, id, proof)
	if err != nil || block == nil {
		if err == nil {
			r.logNativeResumeResolutionRefusal(proof, id, nativeResumeResolutionIncidentBlock)
		}
		return false, err
	}
	if err := r.transitionACPFirstSubmissionsTx(ctx, tx, proof, completedAt); err != nil {
		return false, err
	}
	if err := r.closeACPFirstRestoreAttemptsTx(ctx, tx, proof, completedAt); err != nil {
		return false, err
	}
	if err := r.restoreACPFirstRecoveryTx(ctx, tx, proof, *block, completedAt); err != nil {
		return false, err
	}
	if err := r.advanceRecoverySessionRevisionTx(ctx, tx, proof.SessionID); err != nil {
		return false, err
	}
	resolved, err := r.resolveACPFirstBlocksTx(ctx, tx, proof, completedAt)
	if err != nil {
		return false, err
	}
	if !resolved {
		r.logNativeResumeResolutionRefusal(proof, id, nativeResumeResolutionBlockUpdate)
		return false, nil
	}
	if err := r.restoreFailedNativeSessionStateTx(ctx, tx, proof, completedAt); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func (r *Repository) verifyACPFirstSnapshotTx(ctx context.Context, tx *sqlx.Tx, proof *models.NativeResumeDeliveryEvidence) (bool, error) {
	var valid bool
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT EXISTS (
  SELECT 1 FROM task_sessions ts JOIN harness_session_generations g ON g.session_id = ts.id AND g.incarnation_id = ts.queue_incarnation_id
  JOIN executors_running e ON e.session_id = ts.id
  WHERE ts.id = ? AND ts.queue_incarnation_id = ? AND ts.state <> 'CANCELLED'
  AND g.generation = ? AND g.native_session_id = ? AND e.agent_execution_id = ?
  AND NOT EXISTS (SELECT 1 FROM harness_session_generations newer WHERE newer.session_id = ts.id AND newer.incarnation_id = g.incarnation_id AND newer.generation > g.generation)
  )`), proof.SessionID, proof.IncarnationID, proof.HarnessGeneration, proof.NativeSessionID, proof.ExecutionID).Scan(&valid)
	return valid, err
}

func (r *Repository) readACPFirstBlockTx(
	ctx context.Context,
	tx *sqlx.Tx,
	id string,
	proof *models.NativeResumeDeliveryEvidence,
) (*models.SessionRecoveryBlock, error) {
	var block models.SessionRecoveryBlock
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT id, session_id, incarnation_id, expected_generation, reason,
		consumer_reference, delivery_submission_id, delivery_stream_id, state
		FROM session_recovery_blocks WHERE id = ?`), id).Scan(
		&block.ID, &block.SessionID, &block.IncarnationID, &block.ExpectedGeneration, &block.Reason,
		&block.ConsumerReference, &block.DeliverySubmissionID, &block.DeliveryStreamID, &block.State)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if block.State != models.RecoveryBlockOpen || block.SessionID != proof.SessionID ||
		block.IncarnationID != proof.IncarnationID || block.ExpectedGeneration != proof.HarnessGeneration ||
		block.ConsumerReference != agentDeliveryConsumerReference {
		return nil, nil
	}
	return &block, nil
}

func (r *Repository) transitionACPFirstSubmissionsTx(
	ctx context.Context,
	tx *sqlx.Tx,
	proof *models.NativeResumeDeliveryEvidence,
	completedAt time.Time,
) error {
	_, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE agent_delivery_submissions
		SET state = ?, outcome = ?, updated_at = ?
		WHERE session_id = ? AND incarnation_id = ? AND harness_generation = ?
		  AND state IN (?, ?, ?)`),
		models.DeliverySubmissionInterruptedUnknown, deliveryUnknownPromptReason, completedAt,
		proof.SessionID, proof.IncarnationID, proof.HarnessGeneration,
		models.DeliverySubmissionPrepared, models.DeliverySubmissionAccepted, models.DeliverySubmissionDispatching)
	return err
}

func (r *Repository) closeACPFirstRestoreAttemptsTx(
	ctx context.Context,
	tx *sqlx.Tx,
	proof *models.NativeResumeDeliveryEvidence,
	completedAt time.Time,
) error {
	type attempt struct {
		ID         string `db:"id"`
		Generation int64  `db:"expected_generation"`
	}
	var attempts []attempt
	if err := tx.SelectContext(ctx, &attempts, r.db.Rebind(`SELECT id, expected_generation
		FROM session_restore_attempts WHERE session_id = ? AND completed_at IS NULL`), proof.SessionID); err != nil {
		return err
	}
	for _, current := range attempts {
		outcome, reason := models.SilentRestoreOutcomeBlocked, acpFirstSettlementReason
		if current.Generation == proof.HarnessGeneration {
			outcome, reason = models.SilentRestoreOutcomeRestored, ""
		}
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE session_restore_attempts
			SET outcome = ?, reason = ?, completed_at = ? WHERE id = ? AND completed_at IS NULL`),
			outcome, reason, completedAt, current.ID); err != nil {
			return err
		}
	}
	return nil
}

//nolint:cyclop,funlen // One transaction preserves the existing snapshot while filling only unknown identity fields.
func (r *Repository) restoreACPFirstRecoveryTx(
	ctx context.Context,
	tx *sqlx.Tx,
	proof *models.NativeResumeDeliveryEvidence,
	block models.SessionRecoveryBlock,
	completedAt time.Time,
) error {
	query := `SELECT task_id, state, metadata FROM task_sessions WHERE id = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += " FOR UPDATE"
	}
	var taskID string
	var state models.TaskSessionState
	var metadataRaw sql.NullString
	if err := tx.QueryRowxContext(ctx, r.db.Rebind(query), proof.SessionID).Scan(&taskID, &state, &metadataRaw); err != nil {
		return err
	}
	metadata, err := decodeAgentDeliveryMetadata(metadataRaw)
	if err != nil {
		return err
	}
	recovery, exists, err := agentDeliveryRecoveryFromMetadata(metadata)
	if err != nil {
		return err
	}
	if !exists || recovery.SessionID != proof.SessionID || recovery.IncarnationID != proof.IncarnationID {
		recovery = models.AgentDeliveryRecovery{SessionID: proof.SessionID, IncarnationID: proof.IncarnationID}
	}
	if recovery.SubmissionID != "" {
		var generation int64
		err := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT harness_generation FROM agent_delivery_submissions WHERE id = ?`),
			recovery.SubmissionID).Scan(&generation)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && generation != proof.HarnessGeneration) {
			recovery.SubmissionID, recovery.StreamID = "", ""
		} else if err != nil {
			return err
		}
	}
	if recovery.SubmissionID == "" {
		recovery.SubmissionID, recovery.StreamID, err = r.acpFirstRecoverySubmissionTx(ctx, tx, proof, block)
		if err != nil {
			return err
		}
	}
	if recovery.StreamID == "" {
		recovery.StreamID = proof.StreamID
	}
	if recovery.AgentExecutionID == "" {
		recovery.AgentExecutionID = proof.ExecutionID
	}
	recovery.Phase = models.AgentDeliveryRecoveryRestored
	recovery.Revision++
	recovery.HarnessGeneration = proof.HarnessGeneration
	recovery.UpdatedAt = completedAt
	if err := retainDeliveryHistoryGap(metadata, recovery, proof.NativeSessionID); err != nil {
		return err
	}
	clearSilentRestoreUncertainError(metadata, recovery)
	encodedRecovery, err := json.Marshal(recovery)
	if err != nil {
		return err
	}
	metadata[models.SessionMetaKeyAgentDeliveryRecovery] = encodedRecovery
	encodedNotice, err := json.Marshal(models.RecoveryNoticeSourceIdentity(recovery))
	if err != nil {
		return err
	}
	metadata[models.SessionMetaKeyRecoveryNoticePending] = encodedNotice
	encodedMetadata, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE task_sessions SET metadata = ?, updated_at = ? WHERE id = ?`),
		string(encodedMetadata), completedAt, proof.SessionID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return errors.New("ACP-first settlement session changed")
	}
	return nil
}

func (r *Repository) acpFirstRecoverySubmissionTx(
	ctx context.Context,
	tx *sqlx.Tx,
	proof *models.NativeResumeDeliveryEvidence,
	block models.SessionRecoveryBlock,
) (string, string, error) {
	if block.DeliverySubmissionID != "" {
		streamID := block.DeliveryStreamID
		if streamID == "" {
			streamID = proof.StreamID
		}
		return block.DeliverySubmissionID, streamID, nil
	}
	var submissionID, streamID string
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT id, COALESCE(terminal_stream_id, '')
		FROM agent_delivery_submissions WHERE session_id = ? AND incarnation_id = ? AND harness_generation = ?
		ORDER BY created_at DESC LIMIT 1`), proof.SessionID, proof.IncarnationID, proof.HarnessGeneration).
		Scan(&submissionID, &streamID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && submissionID == "") {
		// No canonical prompt remains. Use the recovery fence's stable identity
		// so the restored snapshot and notice can still settle this incident.
		if block.ID == "" {
			return "", "", errors.New("ACP-first settlement has no recoverable delivery identity")
		}
		return block.ID, proof.StreamID, nil
	}
	if err != nil {
		return "", "", err
	}
	if streamID == "" {
		streamID = proof.StreamID
	}
	return submissionID, streamID, nil
}

func (r *Repository) resolveACPFirstBlocksTx(
	ctx context.Context,
	tx *sqlx.Tx,
	proof *models.NativeResumeDeliveryEvidence,
	completedAt time.Time,
) (bool, error) {
	result, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE session_recovery_blocks
		SET state = ?, authorized_action = ?, updated_at = ?, resolved_at = ?
		WHERE session_id = ? AND incarnation_id = ? AND expected_generation = ?
		  AND consumer_reference = ? AND state = ?`),
		models.RecoveryBlockResolved, nativeResumeRecoveryAction, completedAt, completedAt,
		proof.SessionID, proof.IncarnationID, proof.HarnessGeneration, agentDeliveryConsumerReference, models.RecoveryBlockOpen)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

func (r *Repository) nativeResumeACPFirstIncidentAlreadyResolvedTx(
	ctx context.Context,
	tx *sqlx.Tx,
	id string,
	proof *models.NativeResumeDeliveryEvidence,
) (bool, error) {
	var resolved bool
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT EXISTS (
  SELECT 1 FROM session_recovery_blocks b
  WHERE b.id = ? AND b.session_id = ? AND b.incarnation_id = ? AND b.expected_generation = ?
  AND b.consumer_reference = 'agent_delivery' AND b.state = 'resolved' AND b.authorized_action = 'resume'
  AND NOT EXISTS (SELECT 1 FROM session_recovery_blocks open_block
    WHERE open_block.session_id = b.session_id AND open_block.state = 'open'
    AND open_block.consumer_reference = 'agent_delivery')
  )`), id, proof.SessionID, proof.IncarnationID, proof.HarnessGeneration).Scan(&resolved)
	return resolved, err
}
