package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
)

func (r *Repository) CreateEnvironmentSetupProposal(
	ctx context.Context,
	revision *models.EnvironmentSetupRevision,
	expectedActiveRevisionID string,
) error {
	if revision == nil || revision.SourceTaskID == "" || revision.SourceSessionID == "" {
		return errors.New("environment setup proposal owner is required")
	}
	normalizeEnvironmentSetupRevision(revision)
	if revision.ID == "" {
		revision.ID = newEnvironmentSetupID()
	}
	if revision.Status == "" {
		revision.Status = models.EnvironmentSetupRevisionProposed
	}
	if revision.Source == "" {
		revision.Source = authorKindAgent
	}
	revision.RefreshDigest()
	revision.CreatedAt = time.Now().UTC()
	revision.UpdatedAt = revision.CreatedAt

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, _, _, err := lockEnvironmentSetupProfileTx(ctx, tx, revision.ExecutorProfileID); err != nil {
		return err
	}
	if err := requireActiveEnvironmentSetupRevisionTx(ctx, tx, revision.ExecutorProfileID, expectedActiveRevisionID); err != nil {
		return err
	}
	if err := requireNoOtherEnvironmentSetupRunTx(ctx, tx, revision); err != nil {
		return err
	}
	if err := requireNoRunningEnvironmentSetupCheckTx(ctx, tx, revision.ExecutorProfileID); err != nil {
		return err
	}
	if err := replaceOwnedOpenEnvironmentSetupProposalTx(ctx, tx, revision); err != nil {
		return err
	}
	if err := insertEnvironmentSetupRevisionTx(ctx, tx, revision); err != nil {
		return environmentSetupConflictError(err)
	}
	if err := trimEnvironmentSetupRevisionsTx(ctx, tx, revision.ExecutorProfileID); err != nil {
		return err
	}
	return tx.Commit()
}

func requireActiveEnvironmentSetupRevisionTx(ctx context.Context, tx *sqlx.Tx, profileID, expectedID string) error {
	var activeID string
	err := tx.QueryRowContext(ctx, tx.Rebind(`
		SELECT id FROM executor_environment_setup_revisions
		WHERE executor_profile_id = ? AND status = 'active' LIMIT 1
	`), profileID).Scan(&activeID)
	if errors.Is(err, sql.ErrNoRows) {
		activeID = ""
	} else if err != nil {
		return err
	}
	if activeID != expectedID {
		return models.ErrEnvironmentSetupActiveRevisionChanged
	}
	return nil
}

func requireNoOtherEnvironmentSetupRunTx(ctx context.Context, tx *sqlx.Tx, revision *models.EnvironmentSetupRevision) error {
	var activeID string
	err := tx.QueryRowContext(ctx, tx.Rebind(`
		SELECT id FROM executor_environment_setup_runs
		WHERE executor_profile_id = ? AND status IN ('starting', 'active') LIMIT 1
	`), revision.ExecutorProfileID).Scan(&activeID)
	if errors.Is(err, sql.ErrNoRows) {
		if revision.RunID != "" {
			return models.ErrEnvironmentSetupRunInactive
		}
		return nil
	}
	if err != nil {
		return err
	}
	if revision.RunID == "" || revision.RunID != activeID {
		return models.ErrEnvironmentSetupRunActive
	}
	return nil
}

func requireNoRunningEnvironmentSetupCheckTx(ctx context.Context, tx *sqlx.Tx, profileID string) error {
	var checkID string
	err := tx.QueryRowContext(ctx, tx.Rebind(`
		SELECT id FROM executor_environment_setup_checks
		WHERE executor_profile_id = ? AND status = 'running' LIMIT 1
	`), profileID).Scan(&checkID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return models.ErrEnvironmentSetupCheckRunning
}

func replaceOwnedOpenEnvironmentSetupProposalTx(
	ctx context.Context,
	tx *sqlx.Tx,
	revision *models.EnvironmentSetupRevision,
) error {
	var id, runID, taskID, sessionID, status string
	err := tx.QueryRowContext(ctx, tx.Rebind(`
		SELECT id, run_id, source_task_id, source_session_id, status
		FROM executor_environment_setup_revisions
		WHERE executor_profile_id = ? AND status IN ('proposed', 'checking', 'failed') LIMIT 1
	`), revision.ExecutorProfileID).Scan(&id, &runID, &taskID, &sessionID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if status == string(models.EnvironmentSetupRevisionChecking) {
		return models.ErrEnvironmentSetupCheckRunning
	}
	owned := revision.RunID != "" ||
		revision.SourceTaskID == taskID && revision.SourceSessionID == sessionID
	if !owned {
		return models.ErrEnvironmentSetupProposalOpen
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`
		UPDATE executor_environment_setup_revisions SET status = 'discarded', updated_at = ? WHERE id = ?
	`), time.Now().UTC(), id)
	return err
}

func insertEnvironmentSetupRevisionTx(ctx context.Context, tx *sqlx.Tx, revision *models.EnvironmentSetupRevision) error {
	repositoriesJSON, err := json.Marshal(revision.Repositories)
	if err != nil {
		return err
	}
	requiredJSON, err := json.Marshal(revision.RequiredSecrets)
	if err != nil {
		return err
	}
	bindingsJSON, err := json.Marshal(revision.SecretBindings)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO executor_environment_setup_revisions (`+environmentSetupRevisionColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), revision.ID, revision.ExecutorProfileID, revision.RunID, revision.SourceTaskID, revision.SourceSessionID,
		stringPointerValue(revision.PrepareScript), stringPointerValue(revision.BasePrepareScript),
		revision.Source, revision.Status, revision.SharedScript, string(repositoriesJSON), string(requiredJSON),
		string(bindingsJSON), revision.Summary, revision.Digest, revision.ApprovedBy, revision.ApprovedAt,
		revision.CreatedAt, revision.UpdatedAt)
	return err
}
