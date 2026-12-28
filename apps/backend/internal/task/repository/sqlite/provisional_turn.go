package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

// ReleaseProvisionalTurn removes or closes a turn that a refused message opened.
// A prompt claim commits its session state before it looks up a turn, so the
// session row lock orders this decision against every claim: the claim either
// protects the turn or finds that the turn is gone.
func (r *Repository) ReleaseProvisionalTurn(
	ctx context.Context,
	sessionID, turnID string,
) (models.ProvisionalTurnRelease, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin provisional turn release: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), sessionID); err != nil {
		return "", err
	}
	inUse, err := r.lockSessionPromptState(ctx, tx, sessionID)
	if err != nil {
		return "", err
	}
	if inUse {
		return models.ProvisionalTurnKept, nil
	}
	outcome, err := r.releaseProvisionalTurnTx(ctx, tx, sessionID, turnID)
	if err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit provisional turn release: %w", err)
	}
	return outcome, nil
}

// MarkTurnLifecycleOnlyAndComplete atomically removes a refused workflow turn
// from completion authority while retaining its transcript message.
func (r *Repository) MarkTurnLifecycleOnlyAndComplete(
	ctx context.Context,
	sessionID, turnID, reason string,
) (bool, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin held workflow turn close: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), sessionID); err != nil {
		return false, err
	}
	var rawMetadata string
	query := `SELECT metadata FROM task_session_turns WHERE id = ? AND task_session_id = ?`
	err = tx.GetContext(ctx, &rawMetadata, r.db.Rebind(query), turnID, sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read held workflow turn: %w", err)
	}
	metadata := make(map[string]interface{})
	if rawMetadata != "" && rawMetadata != "{}" {
		if err := json.Unmarshal([]byte(rawMetadata), &metadata); err != nil {
			return false, fmt.Errorf("decode held workflow turn metadata: %w", err)
		}
	}
	metadata[models.TurnMetaKeyLifecycleOnly] = true
	if reason != "" {
		metadata[models.TurnMetaKeyWorkflowEndpointUnattachedReason] = reason
	}
	encoded, err := serializeTurnMetadata(metadata)
	if err != nil {
		return false, fmt.Errorf("encode held workflow turn metadata: %w", err)
	}
	_, err = tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_session_turns
		SET metadata = ?, completed_at = COALESCE(completed_at, started_at), updated_at = ?
		WHERE id = ? AND task_session_id = ?
	`), encoded, time.Now().UTC(), turnID, sessionID)
	if err != nil {
		return false, fmt.Errorf("close held workflow turn: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit held workflow turn close: %w", err)
	}
	return true, nil
}

func (r *Repository) lockSessionPromptState(ctx context.Context, tx *sqlx.Tx, sessionID string) (bool, error) {
	query := `SELECT state FROM task_sessions WHERE id = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += ` FOR UPDATE`
	}
	var state models.TaskSessionState
	err := tx.GetContext(ctx, &state, r.db.Rebind(query), sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("lock session for provisional turn release: %w", err)
	}
	return state == models.TaskSessionStateStarting || state == models.TaskSessionStateRunning, nil
}

func (r *Repository) releaseProvisionalTurnTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, turnID string,
) (models.ProvisionalTurnRelease, error) {
	removed, err := execChangedRow(ctx, tx, r.db.Rebind(`
		DELETE FROM task_session_turns
		WHERE id = ? AND task_session_id = ? AND completed_at IS NULL
		  AND NOT EXISTS (
			SELECT 1 FROM task_session_messages WHERE turn_id = task_session_turns.id
		  )
	`), turnID, sessionID)
	if err != nil {
		return "", fmt.Errorf("remove provisional turn: %w", err)
	}
	if removed {
		return models.ProvisionalTurnRemoved, nil
	}
	closed, err := execChangedRow(ctx, tx, r.db.Rebind(`
		UPDATE task_session_turns SET completed_at = started_at, updated_at = ?
		WHERE id = ? AND task_session_id = ? AND completed_at IS NULL
	`), time.Now().UTC(), turnID, sessionID)
	if err != nil {
		return "", fmt.Errorf("close provisional turn: %w", err)
	}
	if closed {
		return models.ProvisionalTurnClosed, nil
	}
	return models.ProvisionalTurnKept, nil
}

func execChangedRow(ctx context.Context, tx *sqlx.Tx, query string, args ...any) (bool, error) {
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}
