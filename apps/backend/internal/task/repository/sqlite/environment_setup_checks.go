package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

const environmentSetupCheckColumns = `id, executor_profile_id, revision_id, kind, status, task_id,
	agent_profile_ids, steps, cleanup_error, error_message, created_at, updated_at, started_at, finished_at`

func scanEnvironmentSetupCheck(scanner interface{ Scan(...any) error }) (*models.EnvironmentSetupCheck, error) {
	var check models.EnvironmentSetupCheck
	var agentIDsJSON, stepsJSON string
	var startedAt, finishedAt sql.NullTime
	if err := scanner.Scan(
		&check.ID, &check.ExecutorProfileID, &check.RevisionID, &check.Kind, &check.Status, &check.TaskID,
		&agentIDsJSON, &stepsJSON, &check.CleanupError, &check.ErrorMessage, &check.CreatedAt, &check.UpdatedAt,
		&startedAt, &finishedAt,
	); err != nil {
		return nil, err
	}
	if startedAt.Valid {
		value := startedAt.Time
		check.StartedAt = &value
	}
	if finishedAt.Valid {
		value := finishedAt.Time
		check.FinishedAt = &value
	}
	if err := decodeEnvironmentSetupJSON(agentIDsJSON, &check.AgentProfileIDs); err != nil {
		return nil, err
	}
	if err := decodeEnvironmentSetupJSON(stepsJSON, &check.Steps); err != nil {
		return nil, err
	}
	if check.AgentProfileIDs == nil {
		check.AgentProfileIDs = []string{}
	}
	if check.Steps == nil {
		check.Steps = []models.EnvironmentSetupCheckStep{}
	}
	return &check, nil
}

func (r *Repository) CreateEnvironmentSetupCheck(ctx context.Context, check *models.EnvironmentSetupCheck) error {
	if check == nil {
		return errors.New("environment setup check is required")
	}
	if check.ID == "" {
		check.ID = newEnvironmentSetupID()
	}
	now := time.Now().UTC()
	if check.Status == "" {
		check.Status = models.EnvironmentSetupCheckRunning
	}
	check.CreatedAt = now
	check.UpdatedAt = now
	if check.StartedAt == nil {
		check.StartedAt = &now
	}
	agentIDsJSON, err := json.Marshal(check.AgentProfileIDs)
	if err != nil {
		return err
	}
	if check.Steps == nil {
		check.Steps = []models.EnvironmentSetupCheckStep{}
	}
	stepsJSON, err := json.Marshal(check.Steps)
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, _, _, err := lockEnvironmentSetupProfileTx(ctx, tx, check.ExecutorProfileID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO executor_environment_setup_checks (`+environmentSetupCheckColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), check.ID, check.ExecutorProfileID, check.RevisionID, check.Kind, check.Status, check.TaskID,
		string(agentIDsJSON), string(stepsJSON), check.CleanupError, check.ErrorMessage,
		check.CreatedAt, check.UpdatedAt, check.StartedAt, check.FinishedAt)
	if err != nil {
		return environmentSetupConflictError(err)
	}
	return tx.Commit()
}

func (r *Repository) GetEnvironmentSetupCheck(ctx context.Context, id string) (*models.EnvironmentSetupCheck, error) {
	check, err := scanEnvironmentSetupCheck(r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+environmentSetupCheckColumns+` FROM executor_environment_setup_checks WHERE id = ?`), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, models.ErrEnvironmentSetupCheckNotFound
	}
	return check, err
}

func (r *Repository) GetLatestEnvironmentSetupCheck(ctx context.Context, profileID string) (*models.EnvironmentSetupCheck, error) {
	check, err := scanEnvironmentSetupCheck(r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+environmentSetupCheckColumns+` FROM executor_environment_setup_checks
		 WHERE executor_profile_id = ? ORDER BY created_at DESC, id DESC LIMIT 1`), profileID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return check, err
}

func (r *Repository) ListRunningEnvironmentSetupChecks(ctx context.Context) ([]*models.EnvironmentSetupCheck, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(
		`SELECT `+environmentSetupCheckColumns+` FROM executor_environment_setup_checks
		 WHERE status = 'running' ORDER BY created_at ASC`))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	checks := make([]*models.EnvironmentSetupCheck, 0)
	for rows.Next() {
		check, scanErr := scanEnvironmentSetupCheck(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		checks = append(checks, check)
	}
	return checks, rows.Err()
}

// GetEnvironmentSetupCheckByTask returns the latest check that owns taskID.
func (r *Repository) GetEnvironmentSetupCheckByTask(ctx context.Context, taskID string) (*models.EnvironmentSetupCheck, error) {
	check, err := scanEnvironmentSetupCheck(r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+environmentSetupCheckColumns+` FROM executor_environment_setup_checks
		 WHERE task_id = ? ORDER BY created_at DESC, id DESC LIMIT 1`), taskID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return check, err
}

func (r *Repository) GetRunningEnvironmentSetupCheck(ctx context.Context, profileID string) (*models.EnvironmentSetupCheck, error) {
	check, err := scanEnvironmentSetupCheck(r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+environmentSetupCheckColumns+` FROM executor_environment_setup_checks
		 WHERE executor_profile_id = ? AND status = 'running' LIMIT 1`), profileID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return check, err
}

// UpdateEnvironmentSetupCheck persists mutable check fields.
func (r *Repository) UpdateEnvironmentSetupCheck(ctx context.Context, check *models.EnvironmentSetupCheck) error {
	if check == nil || check.ID == "" {
		return models.ErrEnvironmentSetupCheckNotFound
	}
	if check.AgentProfileIDs == nil {
		check.AgentProfileIDs = []string{}
	}
	if check.Steps == nil {
		check.Steps = []models.EnvironmentSetupCheckStep{}
	}
	agentIDsJSON, err := json.Marshal(check.AgentProfileIDs)
	if err != nil {
		return err
	}
	stepsJSON, err := json.Marshal(check.Steps)
	if err != nil {
		return err
	}
	check.UpdatedAt = time.Now().UTC()
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE executor_environment_setup_checks
		SET status = ?, task_id = ?, agent_profile_ids = ?, steps = ?, cleanup_error = ?,
		    error_message = ?, updated_at = ?, finished_at = ?
		WHERE id = ?
	`), check.Status, check.TaskID, string(agentIDsJSON), string(stepsJSON), check.CleanupError,
		check.ErrorMessage, check.UpdatedAt, check.FinishedAt, check.ID)
	if err != nil {
		return environmentSetupConflictError(err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return models.ErrEnvironmentSetupCheckNotFound
	}
	return nil
}

func (r *Repository) SetEnvironmentSetupCheckCleanupError(ctx context.Context, id, cleanupError string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE executor_environment_setup_checks SET cleanup_error = ?, updated_at = ? WHERE id = ?
	`), cleanupError, time.Now().UTC(), id)
	return err
}

// Agent results.

func (r *Repository) UpsertEnvironmentSetupAgentResult(ctx context.Context, result *models.EnvironmentSetupAgentResult) error {
	if result == nil {
		return errors.New("agent result is required")
	}
	now := time.Now().UTC()
	if result.CheckedAt.IsZero() {
		result.CheckedAt = now
	}
	unsupported := 0
	if result.Unsupported {
		unsupported = 1
	}
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO executor_environment_agent_results
			(executor_profile_id, agent_profile_id, installed, signed_in, prompted, unsupported, message, config_fingerprint, checked_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (executor_profile_id, agent_profile_id) DO UPDATE SET
			installed = excluded.installed,
			signed_in = excluded.signed_in,
			prompted = excluded.prompted,
			unsupported = excluded.unsupported,
			message = excluded.message,
			config_fingerprint = excluded.config_fingerprint,
			checked_at = excluded.checked_at
	`), result.ExecutorProfileID, result.AgentProfileID, result.Installed, result.SignedIn,
		result.Prompted, unsupported, result.Message, result.ConfigFingerprint, result.CheckedAt)
	return err
}

func (r *Repository) ListEnvironmentSetupAgentResults(ctx context.Context, profileID string) ([]*models.EnvironmentSetupAgentResult, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT executor_profile_id, agent_profile_id, installed, signed_in, prompted, unsupported,
		       message, config_fingerprint, checked_at
		FROM executor_environment_agent_results WHERE executor_profile_id = ?
		ORDER BY agent_profile_id
	`), profileID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	results := make([]*models.EnvironmentSetupAgentResult, 0)
	for rows.Next() {
		var result models.EnvironmentSetupAgentResult
		var unsupported int
		if err := rows.Scan(&result.ExecutorProfileID, &result.AgentProfileID, &result.Installed,
			&result.SignedIn, &result.Prompted, &unsupported, &result.Message,
			&result.ConfigFingerprint, &result.CheckedAt); err != nil {
			return nil, err
		}
		result.Unsupported = unsupported != 0
		results = append(results, &result)
	}
	return results, rows.Err()
}

func (r *Repository) DeleteEnvironmentSetupAgentResultsByAgentProfile(ctx context.Context, agentProfileID string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(
		`DELETE FROM executor_environment_agent_results WHERE agent_profile_id = ?`), agentProfileID)
	return err
}

func (r *Repository) TrimEnvironmentSetupChecks(ctx context.Context, profileID string) error {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT id FROM executor_environment_setup_checks
		WHERE executor_profile_id = ? AND status != 'running'
		ORDER BY created_at DESC, id DESC
	`), profileID)
	if err != nil {
		return err
	}
	var remove []string
	kept := 0
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		kept++
		if kept > 20 {
			remove = append(remove, id)
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, id := range remove {
		if _, err := r.db.ExecContext(ctx, r.db.Rebind(
			`DELETE FROM executor_environment_setup_checks WHERE id = ? AND status != 'running'`), id); err != nil {
			return err
		}
	}
	return nil
}
