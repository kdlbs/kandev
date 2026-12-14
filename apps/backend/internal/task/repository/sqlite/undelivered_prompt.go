package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// FailUnsentAgentDeliverySubmission settles only the observed dispatch reservation.
// The caller must prove that no transport write was attempted.
func (r *Repository) FailUnsentAgentDeliverySubmission(ctx context.Context, expected *models.AgentDeliverySubmission, at time.Time) (bool, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), expected.SessionID); err != nil {
		return false, err
	}
	if err := lockAgentDeliveryWrites(ctx, tx, r.db.DriverName(), []string{expected.SessionID}, nil); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE agent_delivery_submissions
 SET state = ?, outcome = ?, fully_settled_at = ?, updated_at = ?
 WHERE id = ? AND session_id = ? AND incarnation_id = ? AND harness_generation = ?
 AND owner_generation = ? AND payload_hash = ? AND state = ?
 AND terminal_stream_id = '' AND terminal_sequence = 0 AND terminal_turn_id = ''`),
		models.DeliverySubmissionFailed, "failed", at, at, expected.ID, expected.SessionID,
		expected.IncarnationID, expected.HarnessGeneration, expected.OwnerGeneration, expected.PayloadHash, models.DeliverySubmissionDispatching)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	settled := count == 1
	if !settled {
		settled, err = unsentReceiptReplay(ctx, tx, expected)
		if err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return settled, nil
}

// unsentReceiptReplay accepts a repeated settlement of the same reservation
// after the first non-delivery receipt committed. Conflicting identity or any
// terminal outcome stays rejected.
func unsentReceiptReplay(ctx context.Context, tx *sqlx.Tx, expected *models.AgentDeliverySubmission) (bool, error) {
	var stored struct {
		State            string       `db:"state"`
		Outcome          string       `db:"outcome"`
		FullySettledAt   sql.NullTime `db:"fully_settled_at"`
		TerminalStreamID string       `db:"terminal_stream_id"`
		TerminalSequence int64        `db:"terminal_sequence"`
		TerminalTurnID   string       `db:"terminal_turn_id"`
	}
	err := tx.GetContext(ctx, &stored, tx.Rebind(`SELECT state, outcome, fully_settled_at,
 terminal_stream_id, terminal_sequence, terminal_turn_id
 FROM agent_delivery_submissions
 WHERE id = ? AND session_id = ? AND incarnation_id = ? AND harness_generation = ?
 AND owner_generation = ? AND payload_hash = ?`),
		expected.ID, expected.SessionID, expected.IncarnationID,
		expected.HarnessGeneration, expected.OwnerGeneration, expected.PayloadHash)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return stored.State == string(models.DeliverySubmissionFailed) &&
		stored.Outcome == "failed" &&
		stored.FullySettledAt.Valid &&
		stored.TerminalStreamID == "" &&
		stored.TerminalSequence == 0 &&
		stored.TerminalTurnID == "", nil
}
