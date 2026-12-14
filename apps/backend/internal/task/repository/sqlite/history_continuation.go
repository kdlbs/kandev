package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// FindHistoryContinuationSnapshot binds an authorized snapshot to the committed
// successor. Multiple candidates cannot establish which snapshot owns it.
func (r *Repository) FindHistoryContinuationSnapshot(
	ctx context.Context, generation *models.HarnessSessionGeneration,
) (*models.ContinuationSnapshot, error) {
	var ids []string
	err := r.ro.SelectContext(ctx, &ids, r.ro.Rebind(`
		SELECT s.id FROM session_continuation_snapshots s
		JOIN session_restore_attempts a ON a.id = s.attempt_id AND a.session_id = s.session_id
		WHERE s.session_id = ? AND a.incarnation_id = ? AND s.target_generation = ?
		  AND a.expected_generation = ? AND a.action = 'continue_from_history' AND a.authorized = 1
		  AND (s.id = ? OR (? = '' AND s.authorized_blocks_json = 'null'
		       AND (a.completed_at IS NULL OR a.completed_at >= ?)))
		LIMIT 2`), generation.SessionID, generation.IncarnationID,
		generation.Generation, generation.PredecessorGeneration,
		generation.HistoryContinuationSnapshotID, generation.HistoryContinuationSnapshotID, generation.CommittedAt)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	if len(ids) != 1 {
		return nil, errors.New("multiple authorized continuation snapshots match the generation")
	}
	return r.GetContinuationSnapshot(ctx, ids[0])
}

func (r *Repository) persistHistoryContinuationTokenTx(
	ctx context.Context, tx *sql.Tx, generation *models.HarnessSessionGeneration, taskID, executionID string,
) (bool, error) {
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE executors_running SET resume_token = ?
		WHERE session_id = ? AND task_id = ? AND agent_execution_id = ? AND agent_execution_id <> ''
		  AND COALESCE(resume_token, '') IN ('', ?)
		  AND EXISTS (
		      SELECT 1 FROM task_sessions ts
		      JOIN session_restore_attempts a ON a.session_id = ts.id AND a.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)
		      JOIN session_continuation_snapshots s ON s.attempt_id = a.id AND s.session_id = ts.id
		      WHERE ts.id = executors_running.session_id AND ts.task_id = executors_running.task_id
		        AND a.incarnation_id = ? AND a.expected_generation = ? AND a.authorized = 1 AND a.action = 'continue_from_history'
		        AND a.completed_at IS NULL AND a.target_workspace = ? AND COALESCE(ts.workspace_path, '') = a.target_workspace
		        AND s.id = ? AND s.target_generation = ? AND s.status = 'prepared' AND s.authorized_blocks_json <> 'null'
		  )`), generation.NativeSessionID, generation.SessionID, taskID, executionID, generation.NativeSessionID,
		generation.IncarnationID, generation.PredecessorGeneration, generation.CurrentWorkspace,
		generation.HistoryContinuationSnapshotID, generation.Generation)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// The session-created event can commit the first generation before the
// operator's request binds its checkpoint to the same native conversation.
func (r *Repository) bindInitialHistoryContinuationTx(
	ctx context.Context, tx *sql.Tx, generation *models.HarnessSessionGeneration,
) (bool, error) {
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE harness_session_generations SET history_continuation_snapshot_id = ?
		WHERE session_id = ? AND incarnation_id = ? AND generation = 1 AND predecessor_generation = 0
		  AND native_session_id = ? AND current_workspace = ? AND history_continuation_snapshot_id = ''`),
		generation.HistoryContinuationSnapshotID, generation.SessionID, generation.IncarnationID,
		generation.NativeSessionID, generation.CurrentWorkspace)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		return false, err
	}
	if err := r.moveOpenRecoveryBlocksWithGenerationTx(ctx, tx, generation, 0); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// ResolveHistoryContinuationBlock compares the carried incident under the same
// writer locks used for generation commits and delivery block updates.
func (r *Repository) ResolveHistoryContinuationBlock(
	ctx context.Context, expected *models.SessionRecoveryBlock, nativeID, snapshotID string, at time.Time,
) (bool, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), expected.SessionID); err != nil {
		return false, err
	}
	if err := lockAgentDeliveryWrites(ctx, tx, r.db.DriverName(), []string{expected.SessionID}, []string{expected.DeliveryStreamID}); err != nil {
		return false, err
	}
	if err := r.advanceRecoverySessionRevisionTx(ctx, tx, expected.SessionID); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE session_recovery_blocks
		SET state = ?, authorized_action = 'continue_from_history', updated_at = ?, resolved_at = ?
		WHERE id = ? AND session_id = ? AND incarnation_id = ? AND expected_generation = ?
		  AND created_at = ? AND reason = ? AND consumer_reference = ? AND delivery_submission_id = ?
		  AND delivery_stream_id = ? AND delivery_sequence = ? AND delivery_turn_id = ? AND delivery_outcome = ?
		  AND state = 'open' AND EXISTS (
		   SELECT 1 FROM task_sessions ts
		   JOIN harness_session_generations g ON g.session_id = ts.id AND g.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)
		   JOIN session_restore_attempts a ON a.session_id = g.session_id AND a.incarnation_id = g.incarnation_id
		   JOIN session_continuation_snapshots s ON s.attempt_id = a.id AND s.session_id = a.session_id
		   WHERE g.session_id = session_recovery_blocks.session_id AND g.incarnation_id = session_recovery_blocks.incarnation_id
		    AND g.generation = session_recovery_blocks.expected_generation AND g.native_session_id = ?
		    AND a.expected_generation = g.predecessor_generation AND a.authorized = 1 AND a.action = 'continue_from_history'
		    AND s.id = ? AND s.target_generation = g.generation AND s.status = 'consumed'
		    AND (g.history_continuation_snapshot_id = s.id OR (g.history_continuation_snapshot_id = '' AND s.authorized_blocks_json = 'null'))
		    AND NOT EXISTS (SELECT 1 FROM harness_session_generations newer WHERE newer.session_id = g.session_id
		     AND newer.incarnation_id = g.incarnation_id AND newer.generation > g.generation)
		  )`), models.RecoveryBlockResolved, at, at,
		expected.ID, expected.SessionID, expected.IncarnationID, expected.ExpectedGeneration,
		expected.CreatedAt, expected.Reason, expected.ConsumerReference, expected.DeliverySubmissionID,
		expected.DeliveryStreamID, expected.DeliverySequence, expected.DeliveryTurnID, expected.DeliveryOutcome,
		nativeID, snapshotID)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		return false, err
	}
	return true, tx.Commit()
}
