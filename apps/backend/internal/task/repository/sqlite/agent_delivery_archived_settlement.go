package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/task/models"
)

type archivedDeliveryRecoveryBlock struct {
	id, reason, streamID string
}

func (r *Repository) resolveArchivedBoundDeliveryBlocksTx(
	ctx context.Context,
	tx *sqlx.Tx,
	effect *models.AgentDeliveryEffect,
	settledAt time.Time,
) (bool, error) {
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(`
		SELECT id, reason, delivery_stream_id FROM session_recovery_blocks
		WHERE session_id = ? AND incarnation_id = ? AND expected_generation = ?
		  AND consumer_reference = 'agent_delivery' AND delivery_submission_id = ?
		  AND (delivery_stream_id = '' OR delivery_stream_id = ?)
		  AND state = ? AND authorized_action = ?`),
		effect.SessionID, effect.IncarnationID, effect.HarnessGeneration,
		effect.SubmissionID, effect.StreamID, models.RecoveryBlockResolved,
		models.RecoveryBlockActionTaskArchived)
	if err != nil {
		return false, err
	}
	var blocks []archivedDeliveryRecoveryBlock
	for rows.Next() {
		var block archivedDeliveryRecoveryBlock
		if err := rows.Scan(&block.id, &block.reason, &block.streamID); err != nil {
			_ = rows.Close()
			return false, err
		}
		blocks = append(blocks, block)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return false, err
	}
	if err := rows.Close(); err != nil {
		return false, err
	}
	if len(blocks) == 0 {
		return false, nil
	}
	if err := r.advanceRecoverySessionRevisionTx(ctx, tx, effect.SessionID); err != nil {
		return false, err
	}
	for _, block := range blocks {
		result, err := tx.ExecContext(ctx, r.db.Rebind(`
			UPDATE session_recovery_blocks
			SET state = ?, delivery_stream_id = ?, delivery_sequence = ?, delivery_turn_id = ?,
			    delivery_outcome = ?, authorized_action = ?, updated_at = ?, resolved_at = ?
			WHERE id = ? AND reason = ? AND session_id = ? AND incarnation_id = ?
			  AND expected_generation = ? AND consumer_reference = 'agent_delivery'
			  AND delivery_submission_id = ? AND delivery_stream_id = ?
			  AND state = ? AND authorized_action = ?`),
			models.RecoveryBlockResolved, effect.StreamID, effect.Sequence, effect.TurnID,
			effect.Outcome, "durable_delivery_"+effect.Outcome, settledAt, settledAt,
			block.id, block.reason, effect.SessionID, effect.IncarnationID,
			effect.HarnessGeneration, effect.SubmissionID, block.streamID,
			models.RecoveryBlockResolved, models.RecoveryBlockActionTaskArchived)
		if err != nil {
			return false, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return false, err
		}
		if count != 1 {
			return false, fmt.Errorf("update archived delivery recovery block %q: affected %d rows", block.id, count)
		}
	}
	return true, nil
}
