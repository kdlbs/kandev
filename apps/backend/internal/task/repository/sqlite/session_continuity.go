package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

const nativeReplacementCreationReason = "native_replaced"

const sessionContinuitySchema = `
		CREATE TABLE IF NOT EXISTS harness_session_generations (
			session_id TEXT NOT NULL,
			incarnation_id TEXT NOT NULL,
			generation BIGINT NOT NULL,
			predecessor_generation BIGINT NOT NULL DEFAULT 0,
			native_session_id TEXT NOT NULL,
			agent_type TEXT NOT NULL DEFAULT '',
			adapter_version TEXT NOT NULL DEFAULT '',
			original_workspace TEXT NOT NULL DEFAULT '',
			current_workspace TEXT NOT NULL DEFAULT '',
			native_state_reference TEXT NOT NULL DEFAULT '',
			history_continuation_snapshot_id TEXT NOT NULL DEFAULT '',
			creation_reason TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			committed_at TIMESTAMP NOT NULL,
			PRIMARY KEY (session_id, incarnation_id, generation),
			FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
		);
		CREATE INDEX IF NOT EXISTS idx_harness_generations_current
			ON harness_session_generations(session_id, incarnation_id, generation DESC);

		CREATE TABLE IF NOT EXISTS harness_native_session_rebinds (
			id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL,
			incarnation_id TEXT NOT NULL,
			generation BIGINT NOT NULL,
			previous_native_session_id TEXT NOT NULL,
			native_session_id TEXT NOT NULL,
			execution_id TEXT NOT NULL,
			rebound_at TIMESTAMP NOT NULL,
			FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
		);
		CREATE INDEX IF NOT EXISTS idx_harness_native_rebinds_session
			ON harness_native_session_rebinds(session_id, incarnation_id, generation);

		CREATE TABLE IF NOT EXISTS session_restore_attempts (
			id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL,
			incarnation_id TEXT NOT NULL,
			expected_generation BIGINT NOT NULL,
			action TEXT NOT NULL,
			outcome TEXT NOT NULL,
			reason TEXT NOT NULL DEFAULT '',
			target_workspace TEXT NOT NULL DEFAULT '',
			authorized INTEGER NOT NULL DEFAULT 0,
			checkpoint_json TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			completed_at TIMESTAMP,
			FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
		);
		CREATE INDEX IF NOT EXISTS idx_restore_attempts_session
			ON session_restore_attempts(session_id, incarnation_id, created_at DESC);

		CREATE TABLE IF NOT EXISTS session_continuation_snapshots (
			id TEXT PRIMARY KEY,
			attempt_id TEXT NOT NULL,
			session_id TEXT NOT NULL,
			target_generation BIGINT NOT NULL DEFAULT 0,
			submission_id TEXT NOT NULL DEFAULT '',
			authorized_blocks_json TEXT NOT NULL DEFAULT 'null',
			source_message_id TEXT NOT NULL DEFAULT '',
			content TEXT NOT NULL,
			byte_count INTEGER NOT NULL,
			omitted_messages INTEGER NOT NULL DEFAULT 0,
			truncated INTEGER NOT NULL DEFAULT 0,
			content_hash TEXT NOT NULL,
			status TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL,
			resolved_at TIMESTAMP,
			UNIQUE (attempt_id),
			FOREIGN KEY (attempt_id) REFERENCES session_restore_attempts(id) ON DELETE CASCADE,
			FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
		);
		CREATE INDEX IF NOT EXISTS idx_continuation_snapshots_session
			ON session_continuation_snapshots(session_id, created_at DESC);

		CREATE TABLE IF NOT EXISTS session_recovery_blocks (
			id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL,
			incarnation_id TEXT NOT NULL,
			expected_generation BIGINT NOT NULL,
			reason TEXT NOT NULL,
			state TEXT NOT NULL,
			consumer_reference TEXT NOT NULL DEFAULT '',
			delivery_submission_id TEXT NOT NULL DEFAULT '',
			delivery_stream_id TEXT NOT NULL DEFAULT '',
			delivery_sequence BIGINT NOT NULL DEFAULT 0,
			delivery_turn_id TEXT NOT NULL DEFAULT '',
			delivery_outcome TEXT NOT NULL DEFAULT '',
			authorized_action TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			resolved_at TIMESTAMP,
			FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
		);
		CREATE INDEX IF NOT EXISTS idx_session_recovery_blocks_open
			ON session_recovery_blocks(session_id, incarnation_id, state);
		CREATE UNIQUE INDEX IF NOT EXISTS idx_session_recovery_blocks_open_reason
			ON session_recovery_blocks(session_id, incarnation_id, expected_generation, reason)
			WHERE state = 'open';
	`

func (r *Repository) initSessionContinuitySchema() error {
	_, err := r.db.Exec(sessionContinuitySchema)
	return err
}

func (r *Repository) CreateHarnessSessionGeneration(ctx context.Context, generation *models.HarnessSessionGeneration) error {
	if generation == nil {
		return fmt.Errorf("harness generation is required")
	}
	if generation.CreatedAt.IsZero() {
		generation.CreatedAt = time.Now().UTC()
	}
	if generation.CommittedAt.IsZero() {
		generation.CommittedAt = generation.CreatedAt
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), generation.SessionID); err != nil {
		return err
	}
	if err := lockAgentDeliveryWrites(ctx, tx, r.db.DriverName(), []string{generation.SessionID}, nil); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO harness_session_generations
		(session_id, incarnation_id, generation, predecessor_generation, native_session_id,
		 agent_type, adapter_version, original_workspace, current_workspace,
		 native_state_reference, creation_reason, created_at, committed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		generation.SessionID, generation.IncarnationID, generation.Generation,
		generation.PredecessorGeneration, generation.NativeSessionID, generation.AgentType,
		generation.AdapterVersion, generation.OriginalWorkspace, generation.CurrentWorkspace,
		generation.NativeStateReference, generation.CreationReason, generation.CreatedAt,
		generation.CommittedAt); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) GetCurrentHarnessSessionGeneration(ctx context.Context, sessionID, incarnationID string) (*models.HarnessSessionGeneration, error) {
	row := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT session_id, incarnation_id, generation, predecessor_generation, native_session_id,
		       agent_type, adapter_version, original_workspace, current_workspace,
		       native_state_reference, creation_reason, created_at, committed_at, history_continuation_snapshot_id
		FROM harness_session_generations
		WHERE session_id = ? AND incarnation_id = ?
		ORDER BY generation DESC LIMIT 1`), sessionID, incarnationID)
	var generation models.HarnessSessionGeneration
	if err := row.Scan(
		&generation.SessionID, &generation.IncarnationID, &generation.Generation,
		&generation.PredecessorGeneration, &generation.NativeSessionID, &generation.AgentType,
		&generation.AdapterVersion, &generation.OriginalWorkspace, &generation.CurrentWorkspace,
		&generation.NativeStateReference, &generation.CreationReason, &generation.CreatedAt,
		&generation.CommittedAt, &generation.HistoryContinuationSnapshotID); err != nil {
		if err == sql.ErrNoRows {
			return nil, models.ErrTaskSessionNotFound
		}
		return nil, err
	}
	return &generation, nil
}

func (r *Repository) CommitHarnessSessionGeneration(ctx context.Context, generation *models.HarnessSessionGeneration, expectedGeneration int64) (bool, error) {
	return r.commitHarnessSessionGeneration(ctx, generation, expectedGeneration, "", "")
}

// CommitHarnessSessionGenerationForExecution commits only while the event's
// task, incarnation, execution and native token still own the session. The
// ownership check and predecessor CAS share the executor writer's SQL locks.
func (r *Repository) CommitHarnessSessionGenerationForExecution(
	ctx context.Context, generation *models.HarnessSessionGeneration, expectedGeneration int64,
	taskID, executionID string,
) (bool, error) {
	if generation == nil || taskID == "" || executionID == "" ||
		generation.Generation != expectedGeneration+1 || generation.PredecessorGeneration != expectedGeneration {
		return false, fmt.Errorf("adjacent generation and execution identity are required")
	}
	return r.commitHarnessSessionGeneration(ctx, generation, expectedGeneration, taskID, executionID)
}

func (r *Repository) commitHarnessSessionGeneration(
	ctx context.Context, generation *models.HarnessSessionGeneration, expectedGeneration int64,
	taskID, executionID string,
) (bool, error) {
	if generation == nil {
		return false, fmt.Errorf("harness generation is required")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), generation.SessionID); err != nil {
		return false, err
	}
	if err := lockAgentDeliveryWrites(ctx, tx, r.db.DriverName(), []string{generation.SessionID}, nil); err != nil {
		return false, err
	}
	var current int64
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT COALESCE(MAX(generation), 0) FROM harness_session_generations
		WHERE session_id = ? AND incarnation_id = ?`), generation.SessionID, generation.IncarnationID).Scan(&current); err != nil {
		return false, err
	}
	bindInitial := generation.HistoryContinuationSnapshotID != "" && expectedGeneration == 0 && current == 1
	if current != expectedGeneration && !bindInitial {
		return false, nil
	}
	if owns, err := r.authorizeGenerationExecutionTx(ctx, tx, generation, taskID, executionID); err != nil || !owns {
		return false, err
	}
	if bindInitial {
		return r.bindInitialHistoryContinuationTx(ctx, tx, generation)
	}
	if err := insertGenerationTx(ctx, tx, r.db.Rebind, generation); err != nil {
		return false, err
	}
	if err := r.retireContextContinuationNoticeTx(ctx, tx, generation, expectedGeneration); err != nil {
		return false, err
	}
	if err := r.moveOpenRecoveryBlocksWithGenerationTx(ctx, tx, generation, expectedGeneration); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (r *Repository) authorizeGenerationExecutionTx(
	ctx context.Context, tx *sql.Tx, generation *models.HarnessSessionGeneration, taskID, executionID string,
) (bool, error) {
	if generation.HistoryContinuationSnapshotID != "" {
		return r.persistHistoryContinuationTokenTx(ctx, tx, generation, taskID, executionID)
	}
	if executionID == "" {
		return true, nil
	}
	return r.harnessGenerationExecutionOwnsTx(ctx, tx, generation, taskID, executionID)
}

func (r *Repository) moveOpenRecoveryBlocksWithGenerationTx(
	ctx context.Context, tx *sql.Tx, generation *models.HarnessSessionGeneration, expectedGeneration int64,
) error {
	// A context continuation publishes a replacement generation while the
	// operator's recovery block is still the admission fence. Move that fence
	// with the generation in the same transaction so a successful commit cannot
	// leave an open block stranded on the predecessor generation.
	if generation.Generation == expectedGeneration+1 && generation.CreationReason != nativeReplacementCreationReason {
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`
			UPDATE session_recovery_blocks
			SET expected_generation = ?, updated_at = ?
			WHERE session_id = ? AND incarnation_id = ?
			  AND expected_generation = ? AND state = ?`),
			generation.Generation, generation.CommittedAt,
			generation.SessionID, generation.IncarnationID,
			expectedGeneration, models.RecoveryBlockOpen); err != nil {
			return fmt.Errorf("move open recovery blocks with generation: %w", err)
		}
	}
	return nil
}

func (r *Repository) harnessGenerationExecutionOwnsTx(
	ctx context.Context, tx *sql.Tx, generation *models.HarnessSessionGeneration, taskID, executionID string,
) (bool, error) {
	var owns bool
	err := tx.QueryRowContext(ctx, r.db.Rebind(`
  SELECT EXISTS (
   SELECT 1 FROM task_sessions ts
   JOIN executors_running er ON er.session_id = ts.id AND er.task_id = ts.task_id
   WHERE ts.id = ? AND ts.task_id = ?
    AND COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id) = ?
    AND er.agent_execution_id = ? AND er.resume_token = ?
  )`), generation.SessionID, taskID, generation.IncarnationID, executionID, generation.NativeSessionID).Scan(&owns)
	return owns, err
}

func insertGenerationTx(ctx context.Context, tx *sql.Tx, rebind func(string) string, generation *models.HarnessSessionGeneration) error {
	if generation.CreatedAt.IsZero() {
		generation.CreatedAt = time.Now().UTC()
	}
	if generation.CommittedAt.IsZero() {
		generation.CommittedAt = generation.CreatedAt
	}
	_, err := tx.ExecContext(ctx, rebind(`
		INSERT INTO harness_session_generations
		(session_id, incarnation_id, generation, predecessor_generation, native_session_id,
		 agent_type, adapter_version, original_workspace, current_workspace,
		 native_state_reference, creation_reason, created_at, committed_at, history_continuation_snapshot_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		generation.SessionID, generation.IncarnationID, generation.Generation,
		generation.PredecessorGeneration, generation.NativeSessionID, generation.AgentType,
		generation.AdapterVersion, generation.OriginalWorkspace, generation.CurrentWorkspace,
		generation.NativeStateReference, generation.CreationReason, generation.CreatedAt,
		generation.CommittedAt, generation.HistoryContinuationSnapshotID)
	return err
}

func (r *Repository) CreateRestoreAttempt(ctx context.Context, attempt *models.RestoreAttempt) error {
	if attempt == nil {
		return fmt.Errorf("restore attempt is required")
	}
	if attempt.ID == "" {
		attempt.ID = uuid.NewString()
	}
	if attempt.CreatedAt.IsZero() {
		attempt.CreatedAt = time.Now().UTC()
	}
	checkpointJSON, err := marshalSilentRestoreCheckpoint(attempt.Checkpoint)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO session_restore_attempts
		(id, session_id, incarnation_id, expected_generation, action, outcome, reason,
		 target_workspace, authorized, checkpoint_json, created_at, completed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		attempt.ID, attempt.SessionID, attempt.IncarnationID, attempt.ExpectedGeneration,
		attempt.Action, attempt.Outcome, attempt.Reason, attempt.TargetWorkspace,
		boolToInt(attempt.Authorized), checkpointJSON, attempt.CreatedAt, attempt.CompletedAt)
	return err
}

func (r *Repository) CompleteRestoreAttempt(ctx context.Context, id, outcome string, completedAt time.Time) error {
	if outcome == contextContinuationOutcome {
		return r.completeContextContinuationAttempt(ctx, id, completedAt)
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE session_restore_attempts SET outcome = ?, completed_at = ? WHERE id = ?`), outcome, completedAt, id)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil {
		return err
	} else if count != 1 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) CreateContinuationSnapshot(ctx context.Context, snapshot *models.ContinuationSnapshot) error {
	if snapshot == nil {
		return fmt.Errorf("continuation snapshot is required")
	}
	if snapshot.ID == "" {
		snapshot.ID = uuid.NewString()
	}
	if snapshot.CreatedAt.IsZero() {
		snapshot.CreatedAt = time.Now().UTC()
	}
	if snapshot.ByteCount == 0 {
		snapshot.ByteCount = len([]byte(snapshot.Content))
	}
	authorizedBlocks, err := json.Marshal(snapshot.AuthorizedBlocks)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO session_continuation_snapshots
		(id, attempt_id, session_id, target_generation, submission_id, source_message_id, content, byte_count,
		 omitted_messages, truncated, content_hash, status, created_at, resolved_at, authorized_blocks_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		snapshot.ID, snapshot.AttemptID, snapshot.SessionID, snapshot.TargetGeneration, snapshot.SubmissionID, snapshot.SourceMessageID,
		snapshot.Content, snapshot.ByteCount, snapshot.OmittedMessages, boolToInt(snapshot.Truncated),
		snapshot.ContentHash, snapshot.Status, snapshot.CreatedAt, snapshot.ResolvedAt, string(authorizedBlocks))
	return err
}

func (r *Repository) GetContinuationSnapshot(ctx context.Context, id string) (*models.ContinuationSnapshot, error) {
	row := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT id, attempt_id, session_id, target_generation, submission_id, source_message_id, content, byte_count,
		       omitted_messages, truncated, content_hash, status, created_at, resolved_at, authorized_blocks_json
		FROM session_continuation_snapshots WHERE id = ?`), id)
	var snapshot models.ContinuationSnapshot
	var truncated int
	var authorizedBlocks string
	if err := row.Scan(&snapshot.ID, &snapshot.AttemptID, &snapshot.SessionID,
		&snapshot.TargetGeneration, &snapshot.SubmissionID, &snapshot.SourceMessageID, &snapshot.Content, &snapshot.ByteCount,
		&snapshot.OmittedMessages, &truncated, &snapshot.ContentHash, &snapshot.Status,
		&snapshot.CreatedAt, &snapshot.ResolvedAt, &authorizedBlocks); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(authorizedBlocks), &snapshot.AuthorizedBlocks); err != nil {
		return nil, err
	}
	snapshot.Truncated = truncated != 0
	return &snapshot, nil
}

func (r *Repository) CompleteContinuationSnapshot(ctx context.Context, id, status string, resolvedAt time.Time) error {
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE session_continuation_snapshots
		SET status = CASE WHEN status = 'consumed' THEN status ELSE ? END,
		    resolved_at = CASE WHEN status = 'consumed' THEN resolved_at ELSE ? END
		WHERE id = ?`), status, resolvedAt, id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) UpsertSessionRecoveryBlock(ctx context.Context, block *models.SessionRecoveryBlock) error {
	if block == nil {
		return fmt.Errorf("session recovery block is required")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if block.ConsumerReference == "agent_delivery" {
		if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), block.SessionID); err != nil {
			return err
		}
		if err := lockAgentDeliveryWrites(ctx, tx, r.db.DriverName(), []string{block.SessionID}, []string{block.DeliveryStreamID}); err != nil {
			return err
		}
	}
	if err := r.advanceRecoverySessionRevisionTx(ctx, tx, block.SessionID); err != nil {
		return err
	}
	if err := r.upsertSessionRecoveryBlockTx(ctx, tx, block); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) upsertSessionRecoveryBlockTx(
	ctx context.Context,
	tx *sqlx.Tx,
	block *models.SessionRecoveryBlock,
) error {
	if err := prepareSessionRecoveryBlock(block); err != nil {
		return err
	}
	if err := r.bindProjectedTerminalToRecoveryBlock(ctx, tx, block); err != nil {
		return err
	}
	if block.State == models.RecoveryBlockOpen {
		handled, err := r.upsertArchivedSessionRecoveryBlockTx(ctx, tx, block)
		if err != nil {
			return err
		}
		if handled {
			return nil
		}
	}
	if block.State == models.RecoveryBlockResolved {
		handled, err := r.upsertResolvedSessionRecoveryBlockTx(ctx, tx, block)
		if err != nil {
			return err
		}
		if handled {
			return nil
		}
	}
	query := `
		INSERT INTO session_recovery_blocks
		(id, session_id, incarnation_id, expected_generation, reason, state,
		 consumer_reference, delivery_submission_id, delivery_stream_id, delivery_sequence,
		 delivery_turn_id, delivery_outcome, authorized_action, created_at, updated_at, resolved_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (session_id, incarnation_id, expected_generation, reason) WHERE state = 'open' DO UPDATE SET
		 state = CASE WHEN session_recovery_blocks.state = ?
		   AND session_recovery_blocks.consumer_reference = 'agent_delivery'
		   AND session_recovery_blocks.delivery_submission_id != ''
		   AND (excluded.consumer_reference != 'agent_delivery'
		        OR session_recovery_blocks.delivery_submission_id != excluded.delivery_submission_id)
		   THEN session_recovery_blocks.state ELSE excluded.state END,
		 consumer_reference = CASE WHEN session_recovery_blocks.state = ?
		   AND session_recovery_blocks.consumer_reference = 'agent_delivery'
		   AND session_recovery_blocks.delivery_submission_id != ''
		   AND (excluded.consumer_reference != 'agent_delivery'
		        OR session_recovery_blocks.delivery_submission_id != excluded.delivery_submission_id)
		   THEN session_recovery_blocks.consumer_reference ELSE excluded.consumer_reference END,
		 delivery_submission_id = CASE WHEN session_recovery_blocks.state = ?
		   AND session_recovery_blocks.consumer_reference = 'agent_delivery'
		   AND session_recovery_blocks.delivery_submission_id != ''
		   AND (excluded.consumer_reference != 'agent_delivery'
		        OR session_recovery_blocks.delivery_submission_id != excluded.delivery_submission_id)
		   THEN session_recovery_blocks.delivery_submission_id ELSE excluded.delivery_submission_id END,
		 delivery_stream_id = CASE WHEN session_recovery_blocks.state = ?
		   AND session_recovery_blocks.consumer_reference = 'agent_delivery'
		   AND session_recovery_blocks.delivery_submission_id != ''
		   AND (excluded.consumer_reference != 'agent_delivery'
		        OR session_recovery_blocks.delivery_submission_id != excluded.delivery_submission_id)
		   THEN session_recovery_blocks.delivery_stream_id
           WHEN session_recovery_blocks.consumer_reference = 'agent_delivery'
           AND excluded.consumer_reference = 'agent_delivery'
           AND session_recovery_blocks.delivery_submission_id = excluded.delivery_submission_id
           AND excluded.delivery_stream_id = '' THEN session_recovery_blocks.delivery_stream_id
           ELSE excluded.delivery_stream_id END,
		 delivery_sequence = CASE WHEN session_recovery_blocks.state = ?
		   AND session_recovery_blocks.consumer_reference = 'agent_delivery'
		   AND session_recovery_blocks.delivery_submission_id != ''
		   AND (excluded.consumer_reference != 'agent_delivery'
		        OR session_recovery_blocks.delivery_submission_id != excluded.delivery_submission_id)
		   THEN session_recovery_blocks.delivery_sequence ELSE excluded.delivery_sequence END,
		 delivery_turn_id = CASE WHEN session_recovery_blocks.state = ?
		   AND session_recovery_blocks.consumer_reference = 'agent_delivery'
		   AND session_recovery_blocks.delivery_submission_id != ''
		   AND (excluded.consumer_reference != 'agent_delivery'
		        OR session_recovery_blocks.delivery_submission_id != excluded.delivery_submission_id)
		   THEN session_recovery_blocks.delivery_turn_id ELSE excluded.delivery_turn_id END,
		 delivery_outcome = CASE WHEN session_recovery_blocks.state = ?
		   AND session_recovery_blocks.consumer_reference = 'agent_delivery'
		   AND session_recovery_blocks.delivery_submission_id != ''
		   AND (excluded.consumer_reference != 'agent_delivery'
		        OR session_recovery_blocks.delivery_submission_id != excluded.delivery_submission_id)
		   THEN session_recovery_blocks.delivery_outcome ELSE excluded.delivery_outcome END,
		 authorized_action = CASE WHEN session_recovery_blocks.state = ?
		   AND session_recovery_blocks.consumer_reference = 'agent_delivery'
		   AND session_recovery_blocks.delivery_submission_id != ''
		   AND (excluded.consumer_reference != 'agent_delivery'
		        OR session_recovery_blocks.delivery_submission_id != excluded.delivery_submission_id)
		   THEN session_recovery_blocks.authorized_action ELSE excluded.authorized_action END,
		 updated_at = excluded.updated_at,
		 resolved_at = CASE WHEN session_recovery_blocks.state = ?
		   AND session_recovery_blocks.consumer_reference = 'agent_delivery'
		   AND session_recovery_blocks.delivery_submission_id != ''
		   AND (excluded.consumer_reference != 'agent_delivery'
		        OR session_recovery_blocks.delivery_submission_id != excluded.delivery_submission_id)
		   THEN session_recovery_blocks.resolved_at ELSE excluded.resolved_at END
		RETURNING id`
	var canonicalID string
	err := tx.QueryRowxContext(ctx, r.db.Rebind(query), block.ID, block.SessionID,
		block.IncarnationID, block.ExpectedGeneration, block.Reason, block.State,
		block.ConsumerReference, block.DeliverySubmissionID, block.DeliveryStreamID, block.DeliverySequence,
		block.DeliveryTurnID, block.DeliveryOutcome, block.AuthorizedAction, block.CreatedAt, block.UpdatedAt,
		block.ResolvedAt, models.RecoveryBlockOpen, models.RecoveryBlockOpen, models.RecoveryBlockOpen,
		models.RecoveryBlockOpen,
		models.RecoveryBlockOpen, models.RecoveryBlockOpen, models.RecoveryBlockOpen, models.RecoveryBlockOpen,
		models.RecoveryBlockOpen).Scan(&canonicalID)
	if err == nil {
		block.ID = canonicalID
	}
	if err != nil {
		return err
	}
	return nil
}

func (r *Repository) upsertArchivedSessionRecoveryBlockTx(
	ctx context.Context,
	tx *sqlx.Tx,
	block *models.SessionRecoveryBlock,
) (bool, error) {
	stored, err := r.findRecoveryBlockBindingTx(ctx, tx, `session_id = ? AND incarnation_id = ?
		AND expected_generation = ? AND reason = ? AND state = ? AND authorized_action = ?
		ORDER BY created_at, id LIMIT 1`, block.SessionID, block.IncarnationID,
		block.ExpectedGeneration, block.Reason, models.RecoveryBlockResolved,
		models.RecoveryBlockActionTaskArchived)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	block.ID = stored.ID
	submissionDiffers := stored.ConsumerReference == reconstructionDeliveryConsumer &&
		block.ConsumerReference == reconstructionDeliveryConsumer &&
		stored.DeliverySubmissionID != block.DeliverySubmissionID
	if submissionDiffers {
		_, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE session_recovery_blocks SET updated_at = ? WHERE id = ?`),
			block.UpdatedAt, stored.ID)
		return true, err
	}
	streamID := block.DeliveryStreamID
	if stored.ConsumerReference == reconstructionDeliveryConsumer &&
		block.ConsumerReference == reconstructionDeliveryConsumer &&
		stored.DeliverySubmissionID == block.DeliverySubmissionID && streamID == "" {
		streamID = stored.DeliveryStreamID
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE session_recovery_blocks SET
		consumer_reference = ?, delivery_submission_id = ?, delivery_stream_id = ?, delivery_sequence = ?,
		delivery_turn_id = ?, delivery_outcome = ?, updated_at = ?
		WHERE id = ? AND state = ? AND authorized_action = ?`),
		block.ConsumerReference, block.DeliverySubmissionID, streamID, block.DeliverySequence,
		block.DeliveryTurnID, block.DeliveryOutcome, block.UpdatedAt, stored.ID,
		models.RecoveryBlockResolved, models.RecoveryBlockActionTaskArchived)
	if err != nil {
		return false, err
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if updated != 1 {
		return false, fmt.Errorf("update archived session recovery block %q: affected %d rows", stored.ID, updated)
	}
	return true, nil
}

func prepareSessionRecoveryBlock(block *models.SessionRecoveryBlock) error {
	if block == nil {
		return fmt.Errorf("session recovery block is required")
	}
	if block.ID == "" {
		block.ID = uuid.NewString()
	}
	if block.CreatedAt.IsZero() {
		block.CreatedAt = time.Now().UTC()
	}
	block.UpdatedAt = time.Now().UTC()
	return nil
}

func (r *Repository) GetOpenSessionRecoveryBlock(ctx context.Context, sessionID, incarnationID string, expectedGeneration int64) (*models.SessionRecoveryBlock, error) {
	row := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT id, session_id, incarnation_id, expected_generation, reason, state,
		       consumer_reference, delivery_submission_id, delivery_stream_id, delivery_sequence,
		       delivery_turn_id, delivery_outcome, authorized_action, created_at, updated_at, resolved_at
		FROM session_recovery_blocks
		WHERE session_id = ? AND incarnation_id = ? AND expected_generation = ? AND state = ?
		ORDER BY created_at LIMIT 1`), sessionID, incarnationID, expectedGeneration, models.RecoveryBlockOpen)
	var block models.SessionRecoveryBlock
	if err := row.Scan(&block.ID, &block.SessionID, &block.IncarnationID, &block.ExpectedGeneration,
		&block.Reason, &block.State, &block.ConsumerReference, &block.DeliverySubmissionID,
		&block.DeliveryStreamID, &block.DeliverySequence, &block.DeliveryTurnID, &block.DeliveryOutcome,
		&block.AuthorizedAction,
		&block.CreatedAt, &block.UpdatedAt, &block.ResolvedAt); err != nil {
		return nil, err
	}
	return &block, nil
}

// ListOpenSessionRecoveryBlocks returns all live causes for one observed owner.
// Recovery consumers must not treat the earliest cause as the only one.
func (r *Repository) ListOpenSessionRecoveryBlocks(
	ctx context.Context,
	sessionID, incarnationID string,
	expectedGeneration int64,
) ([]*models.SessionRecoveryBlock, error) {
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(`
		SELECT id, session_id, incarnation_id, expected_generation, reason, state,
		       consumer_reference, delivery_submission_id, delivery_stream_id, delivery_sequence,
		       delivery_turn_id, delivery_outcome, authorized_action, created_at, updated_at, resolved_at
		FROM session_recovery_blocks
		WHERE session_id = ? AND incarnation_id = ? AND expected_generation = ? AND state = ?
		ORDER BY created_at, id`), sessionID, incarnationID, expectedGeneration, models.RecoveryBlockOpen)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	blocks := make([]*models.SessionRecoveryBlock, 0)
	for rows.Next() {
		block := new(models.SessionRecoveryBlock)
		if err := rows.Scan(&block.ID, &block.SessionID, &block.IncarnationID,
			&block.ExpectedGeneration, &block.Reason, &block.State, &block.ConsumerReference,
			&block.DeliverySubmissionID, &block.DeliveryStreamID, &block.DeliverySequence,
			&block.DeliveryTurnID, &block.DeliveryOutcome, &block.AuthorizedAction,
			&block.CreatedAt, &block.UpdatedAt, &block.ResolvedAt); err != nil {
			return nil, err
		}
		blocks = append(blocks, block)
	}
	return blocks, rows.Err()
}

// ListOpenRecoveryBlocksForArchivedTasks returns open blocks whose owning task
// is archived and whose session is terminal. Those owners cannot be resumed or
// restored while archived, so the blocked causes are bookkeeping only.
func (r *Repository) ListOpenRecoveryBlocksForArchivedTasks(
	ctx context.Context,
	limit int,
) ([]string, error) {
	if limit <= 0 {
		return []string{}, nil
	}
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(`
		SELECT b.id
		FROM session_recovery_blocks b
		JOIN task_sessions ts ON ts.id = b.session_id
		JOIN tasks t ON t.id = ts.task_id
		WHERE b.state = ?
		  AND t.archived_at IS NOT NULL
		  AND ts.state IN (?, ?, ?)
		ORDER BY b.created_at, b.id
		LIMIT ?`), models.RecoveryBlockOpen,
		models.TaskSessionStateCompleted, models.TaskSessionStateFailed, models.TaskSessionStateCancelled,
		limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// GetSessionRecoveryBlock returns a block by stable identity, including
// resolved blocks that autonomous consumers use to release their parked work.
func (r *Repository) GetSessionRecoveryBlock(ctx context.Context, id string) (*models.SessionRecoveryBlock, error) {
	row := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT id, session_id, incarnation_id, expected_generation, reason, state,
		       consumer_reference, delivery_submission_id, delivery_stream_id, delivery_sequence,
		       delivery_turn_id, delivery_outcome, authorized_action, created_at, updated_at, resolved_at
		FROM session_recovery_blocks WHERE id = ?`), id)
	var block models.SessionRecoveryBlock
	if err := row.Scan(&block.ID, &block.SessionID, &block.IncarnationID, &block.ExpectedGeneration,
		&block.Reason, &block.State, &block.ConsumerReference, &block.DeliverySubmissionID,
		&block.DeliveryStreamID, &block.DeliverySequence, &block.DeliveryTurnID, &block.DeliveryOutcome,
		&block.AuthorizedAction,
		&block.CreatedAt, &block.UpdatedAt, &block.ResolvedAt); err != nil {
		return nil, err
	}
	return &block, nil
}

func (r *Repository) ResolveSessionRecoveryBlock(ctx context.Context, id, action string, resolvedAt time.Time) (bool, error) {
	return r.resolveSessionRecoveryBlock(ctx, id, action, resolvedAt, false)
}

// ResolveSessionRecoveryBlockForArchivedTask resolves an open block only while
// its owning task is still archived and its session is terminal. The task row
// lock and the re-check inside the transaction prevent a sweep racing an
// unarchive from closing a fence that has become live again.
func (r *Repository) ResolveSessionRecoveryBlockForArchivedTask(
	ctx context.Context,
	id, action string,
	resolvedAt time.Time,
) (bool, error) {
	return r.resolveSessionRecoveryBlock(ctx, id, action, resolvedAt, true)
}

func (r *Repository) resolveSessionRecoveryBlock(
	ctx context.Context,
	id, action string,
	resolvedAt time.Time,
	requireArchivedOwner bool,
) (bool, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if requireArchivedOwner {
		eligible, err := r.archivedTaskRecoveryBlockEligibleTx(ctx, tx, id)
		if err != nil {
			return false, err
		}
		if !eligible {
			return false, tx.Commit()
		}
	}
	return r.resolveSessionRecoveryBlockRecord(ctx, tx, id, action, resolvedAt)
}

func (r *Repository) resolveSessionRecoveryBlockRecord(
	ctx context.Context,
	tx *sqlx.Tx,
	id, action string,
	resolvedAt time.Time,
) (bool, error) {
	var sessionID, streamID, consumerReference string
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT session_id, delivery_stream_id, consumer_reference
		FROM session_recovery_blocks WHERE id = ?`), id).Scan(&sessionID, &streamID, &consumerReference)
	if err == sql.ErrNoRows {
		return false, tx.Commit()
	}
	if err != nil {
		return false, err
	}
	if consumerReference == "agent_delivery" {
		if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), sessionID); err != nil {
			return false, err
		}
		if err := lockAgentDeliveryWrites(ctx, tx, r.db.DriverName(), []string{sessionID}, []string{streamID}); err != nil {
			return false, err
		}
	}
	if consumerReference == "agent_delivery" && action == nativeResumeRecoveryAction {
		if valid, err := r.restoreNativeResumeMetadataTx(ctx, tx, id, resolvedAt); err != nil || !valid {
			return false, err
		}
	}
	if err := r.advanceRecoverySessionRevisionTx(ctx, tx, sessionID); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE session_recovery_blocks SET state = ?, authorized_action = ?, updated_at = ?, resolved_at = ?
		WHERE id = ? AND state = ?`), models.RecoveryBlockResolved, action, resolvedAt, resolvedAt, id, models.RecoveryBlockOpen)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		return false, err
	}
	return true, tx.Commit()
}

func (r *Repository) archivedTaskRecoveryBlockEligibleTx(
	ctx context.Context,
	tx *sqlx.Tx,
	blockID string,
) (bool, error) {
	var taskID string
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT ts.task_id
		FROM session_recovery_blocks b
		JOIN task_sessions ts ON ts.id = b.session_id
		WHERE b.id = ?`), blockID).Scan(&taskID)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if dialect.IsPostgres(r.db.DriverName()) {
		var locked string
		err := tx.QueryRowxContext(ctx, r.db.Rebind(`
			SELECT id FROM tasks WHERE id = ? FOR UPDATE`), taskID).Scan(&locked)
		if err == sql.ErrNoRows {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}
	var eligible bool
	err = tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT EXISTS(
			SELECT 1
			FROM session_recovery_blocks b
			JOIN task_sessions ts ON ts.id = b.session_id
			JOIN tasks t ON t.id = ts.task_id
			WHERE b.id = ? AND b.state = ?
			  AND t.archived_at IS NOT NULL
			  AND ts.state IN (?, ?, ?)
		)`), blockID, models.RecoveryBlockOpen,
		models.TaskSessionStateCompleted, models.TaskSessionStateFailed, models.TaskSessionStateCancelled).Scan(&eligible)
	return eligible, err
}

// reopenTaskArchivedRecoveryBlocksTx restores fences closed for an archived
// owner. It runs in the unarchive transaction so recovery eligibility cannot
// observe the task as active while its old fence is still closed.
func (r *Repository) reopenTaskArchivedRecoveryBlocksTx(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID string,
) error {
	now := time.Now().UTC()
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(`
		SELECT DISTINCT b.session_id
		FROM session_recovery_blocks b
		JOIN task_sessions ts ON ts.id = b.session_id
		WHERE ts.task_id = ? AND b.state = ? AND b.authorized_action = ?
		ORDER BY b.session_id`),
		taskID, models.RecoveryBlockResolved, models.RecoveryBlockActionTaskArchived)
	if err != nil {
		return err
	}
	sessionIDs := make([]string, 0)
	for rows.Next() {
		var sessionID string
		if err := rows.Scan(&sessionID); err != nil {
			_ = rows.Close()
			return err
		}
		sessionIDs = append(sessionIDs, sessionID)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(sessionIDs) == 0 {
		return nil
	}
	for _, sessionID := range sessionIDs {
		if err := r.advanceRecoverySessionRevisionTx(ctx, tx, sessionID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE session_recovery_blocks
		SET state = ?, authorized_action = '', resolved_at = NULL, updated_at = ?
		WHERE state = ? AND authorized_action = ?
		  AND session_id IN (SELECT id FROM task_sessions WHERE task_id = ?)`),
		models.RecoveryBlockOpen, now, models.RecoveryBlockResolved,
		models.RecoveryBlockActionTaskArchived, taskID); err != nil {
		return err
	}
	return nil
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
