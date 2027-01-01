package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

const environmentSetupRunColumns = `id, executor_profile_id, workspace_id, task_id, session_id,
	agent_profile_ids, extra_instructions, created_by, status, launch_error, cleanup_error, created_at, updated_at`

func scanEnvironmentSetupRun(scanner interface{ Scan(...any) error }) (*models.EnvironmentSetupRun, error) {
	var run models.EnvironmentSetupRun
	var agentIDsJSON string
	if err := scanner.Scan(
		&run.ID, &run.ExecutorProfileID, &run.WorkspaceID, &run.TaskID, &run.SessionID,
		&agentIDsJSON, &run.ExtraInstructions, &run.CreatedBy, &run.Status, &run.LaunchError,
		&run.CleanupError, &run.CreatedAt, &run.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if err := decodeEnvironmentSetupJSON(agentIDsJSON, &run.AgentProfileIDs); err != nil {
		return nil, err
	}
	if run.AgentProfileIDs == nil {
		run.AgentProfileIDs = []string{}
	}
	return &run, nil
}

func (r *Repository) CreateEnvironmentSetupRun(ctx context.Context, run *models.EnvironmentSetupRun) error {
	if run == nil {
		return errors.New("environment setup run is required")
	}
	if run.ID == "" {
		run.ID = newEnvironmentSetupID()
	}
	if run.Status == "" {
		run.Status = models.EnvironmentSetupRunStarting
	}
	now := time.Now().UTC()
	run.CreatedAt = now
	run.UpdatedAt = now
	agentIDsJSON, err := json.Marshal(run.AgentProfileIDs)
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, _, _, err := lockEnvironmentSetupProfileTx(ctx, tx, run.ExecutorProfileID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO executor_environment_setup_runs (`+environmentSetupRunColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), run.ID, run.ExecutorProfileID, run.WorkspaceID, run.TaskID, run.SessionID,
		string(agentIDsJSON), run.ExtraInstructions, run.CreatedBy, run.Status, run.LaunchError,
		run.CleanupError, run.CreatedAt, run.UpdatedAt)
	if err != nil {
		return environmentSetupConflictError(err)
	}
	return tx.Commit()
}

func (r *Repository) GetEnvironmentSetupRun(ctx context.Context, id string) (*models.EnvironmentSetupRun, error) {
	run, err := scanEnvironmentSetupRun(r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+environmentSetupRunColumns+` FROM executor_environment_setup_runs WHERE id = ?`), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, models.ErrEnvironmentSetupRunNotFound
	}
	return run, err
}

func (r *Repository) GetActiveEnvironmentSetupRun(ctx context.Context, profileID string) (*models.EnvironmentSetupRun, error) {
	run, err := scanEnvironmentSetupRun(r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+environmentSetupRunColumns+` FROM executor_environment_setup_runs
			 WHERE executor_profile_id = ? AND status IN ('starting', 'active') LIMIT 1`), profileID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return run, err
}

func (r *Repository) ListStartingEnvironmentSetupRuns(ctx context.Context) ([]*models.EnvironmentSetupRun, error) {
	return r.listEnvironmentSetupRuns(ctx, `status = 'starting'`)
}

// ListActiveEnvironmentSetupRuns returns the workspace's starting and active
// setup runs, oldest first.
func (r *Repository) ListActiveEnvironmentSetupRuns(ctx context.Context, workspaceID string) ([]*models.EnvironmentSetupRun, error) {
	return r.listEnvironmentSetupRuns(ctx, `workspace_id = ? AND status IN ('starting', 'active')`, workspaceID)
}

func (r *Repository) listEnvironmentSetupRuns(ctx context.Context, where string, args ...any) ([]*models.EnvironmentSetupRun, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(
		`SELECT `+environmentSetupRunColumns+` FROM executor_environment_setup_runs
			 WHERE `+where+` ORDER BY created_at, id`), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var runs []*models.EnvironmentSetupRun
	for rows.Next() {
		run, scanErr := scanEnvironmentSetupRun(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

func (r *Repository) GetLatestEnvironmentSetupRun(ctx context.Context, profileID string) (*models.EnvironmentSetupRun, error) {
	run, err := scanEnvironmentSetupRun(r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+environmentSetupRunColumns+` FROM executor_environment_setup_runs
		 WHERE executor_profile_id = ? ORDER BY created_at DESC, id DESC LIMIT 1`), profileID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return run, err
}

// GetStartingOrActiveEnvironmentSetupRunForSession returns the setup run that
// owns this task while its session is starting or active.
func (r *Repository) GetStartingOrActiveEnvironmentSetupRunForSession(ctx context.Context, taskID, sessionID string) (*models.EnvironmentSetupRun, error) {
	run, err := scanEnvironmentSetupRun(r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+environmentSetupRunColumns+` FROM executor_environment_setup_runs
		 WHERE task_id = ? AND status IN ('starting', 'active')
		   AND (session_id = ? OR session_id = '') LIMIT 1`), taskID, sessionID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return run, err
}

func (r *Repository) GetActiveEnvironmentSetupRunByTask(ctx context.Context, taskID string) (*models.EnvironmentSetupRun, error) {
	run, err := scanEnvironmentSetupRun(r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+environmentSetupRunColumns+` FROM executor_environment_setup_runs
		 WHERE task_id = ? AND status = 'active' LIMIT 1`), taskID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return run, err
}

func (r *Repository) SetEnvironmentSetupRunSession(ctx context.Context, runID, sessionID string) error {
	result, err := r.db.ExecContext(ctx, r.db.Rebind(
		`UPDATE executor_environment_setup_runs
			 SET session_id = ?, status = 'active', updated_at = ?
			 WHERE id = ? AND status = 'starting'`), sessionID, time.Now().UTC(), runID)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return models.ErrEnvironmentSetupRunNotStarting
	}
	return nil
}

func (r *Repository) UpdateEnvironmentSetupRunStatus(ctx context.Context, id string, status models.EnvironmentSetupRunStatus) error {
	result, err := r.db.ExecContext(ctx, r.db.Rebind(
		`UPDATE executor_environment_setup_runs SET status = ?, updated_at = ? WHERE id = ?`),
		status, time.Now().UTC(), id)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return models.ErrEnvironmentSetupRunNotFound
	}
	return nil
}

func (r *Repository) SetEnvironmentSetupRunLaunchError(ctx context.Context, id, message string) error {
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE executor_environment_setup_runs
		SET status = 'failed', launch_error = ?, updated_at = ?
		WHERE id = ? AND status = 'starting'
	`), message, time.Now().UTC(), id)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return models.ErrEnvironmentSetupRunNotStarting
	}
	return nil
}

func (r *Repository) SetEnvironmentSetupRunCleanupError(ctx context.Context, id, message string) error {
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE executor_environment_setup_runs SET cleanup_error = ?, updated_at = ? WHERE id = ?
	`), message, time.Now().UTC(), id)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return models.ErrEnvironmentSetupRunNotFound
	}
	return nil
}

func (r *Repository) CancelEnvironmentSetupRunsForTask(ctx context.Context, taskID string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE executor_environment_setup_runs SET status = 'cancelled', updated_at = ?
		WHERE task_id = ? AND status IN ('starting', 'active')
	`), time.Now().UTC(), taskID)
	return err
}
