package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/task/models"
)

const workflowWaitSourceColumns = `source_ref, task_id, workspace_id, session_id, session_incarnation_id,
	kind, candidate_ref, source_generation, label, cursor, expires_at, created_at, updated_at`

func scanWorkflowWaitSource(row workflowWaitScanner) (*models.WorkflowWaitSource, error) {
	var source models.WorkflowWaitSource
	err := row.Scan(
		&source.SourceRef, &source.TaskID, &source.WorkspaceID, &source.SessionID,
		&source.SessionIncarnationID, &source.Kind, &source.CandidateRef, &source.SourceGeneration,
		&source.Label, &source.Cursor, &source.ExpiresAt, &source.CreatedAt, &source.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &source, nil
}

func (r *Repository) UpsertWorkflowWaitSource(
	ctx context.Context,
	source *models.WorkflowWaitSource,
	now time.Time,
) (*models.WorkflowWaitSource, error) {
	if err := validateWorkflowWaitSource(source, now); err != nil {
		return nil, err
	}
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskRowInTx(ctx, tx, source.TaskID); err != nil {
		return nil, err
	}
	if err := validateWorkflowWaitSourceOwnerTx(ctx, tx, r.db, source); err != nil {
		return nil, err
	}
	existing, err := findWorkflowWaitSourceTx(ctx, tx, r.db, source)
	if err != nil {
		return nil, err
	}
	updated, err := upsertWorkflowWaitSourceTx(ctx, tx, r.db, source, existing, now)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return updated, nil
}

func upsertWorkflowWaitSourceTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	source, existing *models.WorkflowWaitSource,
	now time.Time,
) (*models.WorkflowWaitSource, error) {
	if existing != nil {
		return updateWorkflowWaitSourceTx(ctx, tx, db, existing, source, now)
	}
	source.SourceRef = "waitsrc_" + uuid.NewString()
	source.CreatedAt = now.UTC()
	source.UpdatedAt = source.CreatedAt
	_, err := tx.ExecContext(ctx, db.Rebind(`INSERT INTO workflow_wait_sources (
		source_ref, task_id, workspace_id, session_id, session_incarnation_id, kind, candidate_ref,
		source_generation, label, cursor, expires_at, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`),
		source.SourceRef, source.TaskID, source.WorkspaceID, source.SessionID, source.SessionIncarnationID,
		source.Kind, source.CandidateRef, source.SourceGeneration, source.Label, source.Cursor,
		source.ExpiresAt.UTC(), source.CreatedAt, source.UpdatedAt)
	if err != nil {
		return nil, err
	}
	stored, err := findWorkflowWaitSourceTx(ctx, tx, db, source)
	if err != nil {
		return nil, err
	}
	if stored == nil {
		return nil, errors.New("workflow wait source could not be stored")
	}
	return stored, nil
}

func updateWorkflowWaitSourceTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	existing, source *models.WorkflowWaitSource,
	now time.Time,
) (*models.WorkflowWaitSource, error) {
	if existing.ExpiresAt.After(now) {
		return updateLiveWorkflowWaitSourceTx(ctx, tx, db, existing, source, now)
	}
	newSourceRef := "waitsrc_" + uuid.NewString()
	_, err := tx.ExecContext(ctx, db.Rebind(`UPDATE workflow_wait_sources
		SET source_ref = ?, label = ?, cursor = ?, expires_at = ?, created_at = ?, updated_at = ? WHERE source_ref = ?`),
		newSourceRef, source.Label, source.Cursor, source.ExpiresAt.UTC(), now.UTC(), now.UTC(), existing.SourceRef)
	if err != nil {
		return nil, err
	}
	existing.SourceRef = newSourceRef
	existing.Label = source.Label
	existing.Cursor = source.Cursor
	existing.ExpiresAt = source.ExpiresAt.UTC()
	existing.CreatedAt = now.UTC()
	existing.UpdatedAt = now.UTC()
	return existing, nil
}

func updateLiveWorkflowWaitSourceTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	existing, source *models.WorkflowWaitSource,
	now time.Time,
) (*models.WorkflowWaitSource, error) {
	if existing.Cursor == source.Cursor {
		return existing, nil
	}
	_, err := tx.ExecContext(ctx, db.Rebind(`UPDATE workflow_wait_sources
		SET cursor = ?, updated_at = ? WHERE source_ref = ?`), source.Cursor, now.UTC(), existing.SourceRef)
	if err != nil {
		return nil, err
	}
	existing.Cursor = source.Cursor
	existing.UpdatedAt = now.UTC()
	return existing, nil
}

func validateWorkflowWaitSource(source *models.WorkflowWaitSource, now time.Time) error {
	if source == nil || strings.TrimSpace(source.TaskID) == "" || strings.TrimSpace(source.WorkspaceID) == "" ||
		strings.TrimSpace(source.SessionID) == "" || strings.TrimSpace(source.SessionIncarnationID) == "" ||
		strings.TrimSpace(source.Kind) == "" || strings.TrimSpace(source.CandidateRef) == "" ||
		source.ExpiresAt.IsZero() || now.IsZero() || !source.ExpiresAt.After(now) {
		return errors.New("workflow wait source identity is incomplete")
	}
	return nil
}

func validateWorkflowWaitSourceOwnerTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	source *models.WorkflowWaitSource,
) error {
	var workspaceID string
	if err := tx.QueryRowContext(ctx, db.Rebind(`SELECT workspace_id FROM tasks WHERE id = ?`),
		source.TaskID).Scan(&workspaceID); err != nil {
		return err
	}
	var incarnation string
	if err := tx.QueryRowContext(ctx, db.Rebind(`SELECT queue_incarnation_id FROM task_sessions
		WHERE id = ? AND task_id = ?`), source.SessionID, source.TaskID).Scan(&incarnation); err != nil {
		return err
	}
	if workspaceID != source.WorkspaceID || incarnation != source.SessionIncarnationID {
		return ErrWorkflowWaitSourceStale
	}
	return nil
}

func findWorkflowWaitSourceTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	source *models.WorkflowWaitSource,
) (*models.WorkflowWaitSource, error) {
	row := tx.QueryRowxContext(ctx, db.Rebind(`SELECT `+workflowWaitSourceColumns+`
		FROM workflow_wait_sources WHERE task_id = ? AND session_id = ? AND session_incarnation_id = ?
		AND kind = ? AND candidate_ref = ? AND source_generation = ?`), source.TaskID, source.SessionID,
		source.SessionIncarnationID, source.Kind, source.CandidateRef, source.SourceGeneration)
	return scanOptionalWorkflowWaitSource(row)
}

func workflowWaitSourceByRefTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	taskID, sessionID, incarnationID, sourceRef string,
) (*models.WorkflowWaitSource, error) {
	row := tx.QueryRowxContext(ctx, db.Rebind(`SELECT `+workflowWaitSourceColumns+`
		FROM workflow_wait_sources WHERE task_id = ? AND session_id = ? AND session_incarnation_id = ? AND source_ref = ?`),
		taskID, sessionID, incarnationID, sourceRef)
	return scanOptionalWorkflowWaitSource(row)
}

type optionalWorkflowWaitSourceScanner interface {
	Scan(...any) error
}

func scanOptionalWorkflowWaitSource(row optionalWorkflowWaitSourceScanner) (*models.WorkflowWaitSource, error) {
	source, err := scanWorkflowWaitSource(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return source, err
}

func (r *Repository) GetWorkflowWaitSource(
	ctx context.Context,
	taskID, sessionID, incarnationID, sourceRef string,
	now time.Time,
) (*models.WorkflowWaitSource, error) {
	if taskID == "" || sessionID == "" || incarnationID == "" || sourceRef == "" || now.IsZero() {
		return nil, ErrWorkflowWaitSourceStale
	}
	row := r.db.QueryRowxContext(ctx, r.db.Rebind(`SELECT `+workflowWaitSourceColumns+`
		FROM workflow_wait_sources WHERE task_id = ? AND session_id = ? AND session_incarnation_id = ? AND source_ref = ?`),
		taskID, sessionID, incarnationID, sourceRef)
	source, err := scanWorkflowWaitSource(row)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !source.ExpiresAt.After(now)) {
		return nil, ErrWorkflowWaitSourceStale
	}
	return source, err
}

func (r *Repository) ListWorkflowWaitSources(
	ctx context.Context,
	taskID, sessionID, incarnationID, kind string,
	now time.Time,
) ([]*models.WorkflowWaitSource, error) {
	if taskID == "" || sessionID == "" || incarnationID == "" || now.IsZero() {
		return nil, ErrWorkflowWaitSourceStale
	}
	query := `SELECT ` + workflowWaitSourceColumns + ` FROM workflow_wait_sources
		WHERE task_id = ? AND session_id = ? AND session_incarnation_id = ? AND expires_at > ?`
	args := []any{taskID, sessionID, incarnationID, now.UTC()}
	if kind != "" {
		query += ` AND kind = ?`
		args = append(args, kind)
	}
	query += ` ORDER BY kind, label, source_ref LIMIT 32`
	rows, err := r.db.QueryxContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var sources []*models.WorkflowWaitSource
	for rows.Next() {
		source, scanErr := scanWorkflowWaitSource(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		sources = append(sources, source)
	}
	return sources, rows.Err()
}

func (r *Repository) ListWorkflowWaitsForSession(
	ctx context.Context,
	taskID, sessionID, incarnationID string,
) ([]*models.WorkflowWait, error) {
	rows, err := r.db.QueryxContext(ctx, r.db.Rebind(`SELECT `+workflowWaitColumns+` FROM workflow_waits
		WHERE task_id = ? AND session_id = ? AND session_incarnation_id = ? AND state IN (?, ?, ?, ?, ?, ?)
		ORDER BY created_at DESC LIMIT 32`), taskID, sessionID, incarnationID,
		models.WorkflowWaitStateRegistered, models.WorkflowWaitStateWaiting, models.WorkflowWaitStateReady,
		models.WorkflowWaitStateExpired, models.WorkflowWaitStateSuperseded, models.WorkflowWaitStateDispatching)
	if err != nil {
		return nil, fmt.Errorf("list workflow waits for session: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var waits []*models.WorkflowWait
	for rows.Next() {
		wait, scanErr := scanWorkflowWait(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		waits = append(waits, wait)
	}
	return waits, rows.Err()
}
