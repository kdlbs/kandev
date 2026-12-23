package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/recoveryclaim"
	managed "github.com/kandev/kandev/internal/task/repository/managedconversation"
)

const taskEnvironmentOwnershipQuery = `SELECT task_id, ownership_generation FROM task_environments WHERE id = ?`

// CreateTaskEnvironment creates a new task environment record.
// If env.Repos is non-empty, the per-repo rows are inserted in the same transaction.
func (r *Repository) CreateTaskEnvironment(ctx context.Context, env *models.TaskEnvironment) error {
	if env.ID == "" {
		env.ID = uuid.New().String()
	}
	// A creating worktree environment has no path until its elected owner
	// materializes it. Ready/stopped environments still require one.
	// Without it,
	// GetOrEnsureExecutionForEnvironment returns ErrSessionWorkspaceNotReady
	// forever and the env terminal handler 503s. Reject at the boundary
	// instead of letting a corrupt row land.
	if env.ExecutorType == string(models.ExecutorTypeWorktree) && env.WorkspacePath == "" && env.Status != models.TaskEnvironmentStatusCreating {
		return fmt.Errorf("create task environment: worktree-mode env requires workspace_path (task=%s)", env.TaskID)
	}
	now := time.Now().UTC()
	env.CreatedAt = now
	env.UpdatedAt = now
	if env.OwnershipGeneration == 0 {
		env.OwnershipGeneration = 1
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// Serialize environment creation against the task cleanup barrier so a
	// worktree admitted after inventory capture cannot be missed.
	if err := r.taskCleanupBarrierLocked(ctx, tx, env.TaskID); err != nil {
		return err
	}
	// A new environment for a task must not be created while one of that task's
	// existing environments is under recovery. Otherwise a concurrent launch
	// could escape the selected-environment authority by creating a fresh row.
	if err := recoveryclaim.EnsureTaskAvailableTx(ctx, r.db, tx, env.TaskID); err != nil {
		return err
	}

	// A ready environment with zero repo rows is indistinguishable from "the
	// canonical inventory was never captured" and permanently bricks reuse
	// (validateReuseEnvironmentInventory refuses every later launch). Reject
	// at the boundary instead of trusting the caller: only a task with no
	// repositories configured at all may legitimately have none.
	if env.Status == models.TaskEnvironmentStatusReady && len(env.Repos) == 0 {
		hasRepos, err := r.taskHasRepositoriesTx(ctx, tx, env.TaskID)
		if err != nil {
			return err
		}
		if hasRepos {
			return fmt.Errorf("create task environment: ready status requires repository inventory for repo-backed task (task=%s)", env.TaskID)
		}
	}

	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_environments (
			id, task_id, ownership_generation, executor_type, executor_id, executor_profile_id,
			control_port, status, materialization_session_id,
			workspace_path, workspace_layout,
			container_id, container_bootstrap_nonce_secret_id, container_control_auth_token_secret_id, sandbox_id, task_dir_name,
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`),
		env.ID, env.TaskID, env.OwnershipGeneration, env.ExecutorType, env.ExecutorID, env.ExecutorProfileID,
		env.ControlPort, string(env.Status), env.MaterializationSessionID,
		env.WorkspacePath, env.WorkspaceLayout,
		env.ContainerID, env.ContainerBootstrapNonceSecretID, env.ContainerControlAuthTokenSecretID, env.SandboxID, env.TaskDirName,
		env.CreatedAt, env.UpdatedAt,
	); err != nil {
		return err
	}

	if err := lockEnvironmentPhysicalClaims(ctx, tx, nil, env.Repos); err != nil {
		return err
	}

	for _, repo := range env.Repos {
		repo.TaskEnvironmentID = env.ID
		if err := r.insertTaskEnvironmentRepoTx(ctx, tx, repo); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// GetTaskEnvironment retrieves a task environment by ID, including per-repo rows.
func (r *Repository) GetTaskEnvironment(ctx context.Context, id string) (*models.TaskEnvironment, error) {
	env := &models.TaskEnvironment{}
	var status string
	var retiredAt sql.NullTime

	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT id, task_id, ownership_generation, executor_type, executor_id, executor_profile_id,
			control_port, status, materialization_session_id,
			workspace_path, workspace_layout,
			container_id, COALESCE(container_bootstrap_nonce_secret_id, ''), COALESCE(container_control_auth_token_secret_id, ''), sandbox_id, COALESCE(task_dir_name, ''),
			retired_at, created_at, updated_at, COALESCE(worktree_preparation_root, '')
		FROM task_environments WHERE id = ?
	`), id).Scan(
		&env.ID, &env.TaskID, &env.OwnershipGeneration, &env.ExecutorType, &env.ExecutorID, &env.ExecutorProfileID,
		&env.ControlPort, &status, &env.MaterializationSessionID,
		&env.WorkspacePath, &env.WorkspaceLayout,
		&env.ContainerID, &env.ContainerBootstrapNonceSecretID, &env.ContainerControlAuthTokenSecretID, &env.SandboxID, &env.TaskDirName,
		&retiredAt, &env.CreatedAt, &env.UpdatedAt, &env.WorktreePreparationRoot,
	)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: %s", ErrTaskEnvironmentNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	env.Status = models.TaskEnvironmentStatus(status)
	if retiredAt.Valid {
		env.RetiredAt = &retiredAt.Time
	}

	repos, err := r.ListTaskEnvironmentRepos(ctx, env.ID)
	if err != nil {
		return nil, err
	}
	env.Repos = repos
	return env, nil
}

// GetTaskEnvironmentByTaskID retrieves the active task environment for a task,
// including per-repo rows.
func (r *Repository) GetTaskEnvironmentByTaskID(ctx context.Context, taskID string) (*models.TaskEnvironment, error) {
	env := &models.TaskEnvironment{}
	var status string
	var retiredAt sql.NullTime

	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT id, task_id, ownership_generation, executor_type, executor_id, executor_profile_id,
			control_port, status, materialization_session_id,
			workspace_path, workspace_layout,
			container_id, COALESCE(container_bootstrap_nonce_secret_id, ''), COALESCE(container_control_auth_token_secret_id, ''), sandbox_id, COALESCE(task_dir_name, ''),
			retired_at, created_at, updated_at, COALESCE(worktree_preparation_root, '')
		FROM task_environments WHERE task_id = ? AND retired_at IS NULL ORDER BY created_at DESC LIMIT 1
	`), taskID).Scan(
		&env.ID, &env.TaskID, &env.OwnershipGeneration, &env.ExecutorType, &env.ExecutorID, &env.ExecutorProfileID,
		&env.ControlPort, &status, &env.MaterializationSessionID,
		&env.WorkspacePath, &env.WorkspaceLayout,
		&env.ContainerID, &env.ContainerBootstrapNonceSecretID, &env.ContainerControlAuthTokenSecretID, &env.SandboxID, &env.TaskDirName,
		&retiredAt, &env.CreatedAt, &env.UpdatedAt, &env.WorktreePreparationRoot,
	)
	if err == sql.ErrNoRows {
		return nil, nil // No environment yet — not an error
	}
	if err != nil {
		return nil, err
	}
	env.Status = models.TaskEnvironmentStatus(status)
	if retiredAt.Valid {
		env.RetiredAt = &retiredAt.Time
	}

	repos, err := r.ListTaskEnvironmentRepos(ctx, env.ID)
	if err != nil {
		return nil, err
	}
	env.Repos = repos
	return env, nil
}

// GetTaskEnvironmentExistenceByTaskIDs reports, for each of taskIDs, whether
// any task_environments row exists — the same unconditional presence check
// runnerHasEnvironment makes for one task, batched behind a single IN-clause
// query for a projection covering many.
func (r *Repository) GetTaskEnvironmentExistenceByTaskIDs(ctx context.Context, taskIDs []string) (map[string]bool, error) {
	return r.batchedTaskIDExistence(ctx, "task_environments", taskIDs)
}

// UpdateTaskEnvironment updates an existing task environment.
// Per-repo rows are not touched; use the TaskEnvironmentRepo CRUD methods.
func (r *Repository) UpdateTaskEnvironment(ctx context.Context, env *models.TaskEnvironment) error {
	// Creating and failed worktree environments can lack a path because
	// materialization can fail before one exists. Reusable states require it.
	if env.ExecutorType == string(models.ExecutorTypeWorktree) && env.WorkspacePath == "" &&
		env.Status != models.TaskEnvironmentStatusCreating && env.Status != models.TaskEnvironmentStatusFailed {
		return fmt.Errorf("update task environment: worktree-mode env requires workspace_path (id=%s)", env.ID)
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, env.ID); err != nil {
		return err
	}
	if env.Status == models.TaskEnvironmentStatusReady {
		if err := r.validateReadyTaskEnvironment(ctx, tx, env.ID); err != nil {
			return err
		}
	}
	env.UpdatedAt = time.Now().UTC()

	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_environments SET
			executor_type = ?, executor_id = ?, executor_profile_id = ?,
			control_port = ?, status = ?, materialization_session_id = ?,
			workspace_path = ?, workspace_layout = COALESCE(NULLIF(?, ''), workspace_layout),
			container_id = ?, container_bootstrap_nonce_secret_id = ?, container_control_auth_token_secret_id = ?, sandbox_id = ?,
			task_dir_name = COALESCE(NULLIF(task_dir_name, ''), NULLIF(?, ''), task_dir_name),
			updated_at = ?
		WHERE id = ? AND retired_at IS NULL
	`),
		env.ExecutorType, env.ExecutorID, env.ExecutorProfileID,
		env.ControlPort, string(env.Status), env.MaterializationSessionID,
		env.WorkspacePath, env.WorkspaceLayout,
		env.ContainerID, env.ContainerBootstrapNonceSecretID, env.ContainerControlAuthTokenSecretID, env.SandboxID, env.TaskDirName,
		env.UpdatedAt,
		env.ID,
	)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("%w: %s", ErrTaskEnvironmentNotFound, env.ID)
	}
	return tx.Commit()
}

// SetTaskEnvironmentTaskDirNameIfEmpty claims the stable task-root identity
// without rewriting the rest of an environment row. The compare-and-set keeps
// concurrent inherited launches from choosing different physical roots.
func (r *Repository) SetTaskEnvironmentTaskDirNameIfEmpty(ctx context.Context, environmentID, taskDirName string) (bool, error) {
	if environmentID == "" || taskDirName == "" {
		return false, fmt.Errorf("set task environment task directory name: environment and task directory name are required")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	taskID, _, err := r.taskEnvironmentStateTx(ctx, tx, environmentID)
	if err != nil {
		return false, err
	}
	if err := r.taskCleanupBarrierLocked(ctx, tx, taskID); err != nil {
		return false, err
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, environmentID); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_environments
		SET task_dir_name = ?, updated_at = ?
		WHERE id = ? AND COALESCE(task_dir_name, '') = ''
	`), taskDirName, time.Now().UTC(), environmentID)
	if err != nil {
		return false, err
	}
	claimed, _ := result.RowsAffected()
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return claimed == 1, nil
}

func (r *Repository) validateReadyTaskEnvironment(ctx context.Context, tx *sqlx.Tx, environmentID string) error {
	taskID, currentStatus, err := r.taskEnvironmentStateTx(ctx, tx, environmentID)
	if err != nil {
		return err
	}
	if err := r.taskCleanupBarrierLocked(ctx, tx, taskID); err != nil {
		return err
	}
	// Workspace-source materialization updates an already-ready environment
	// after it adds a folder or repository. That update does not publish a new
	// ready state, so it must remain compatible with legacy environments whose
	// canonical inventory is still empty. Launch persistence separately rejects
	// that state before it calls this repository method.
	if currentStatus == models.TaskEnvironmentStatusReady {
		return nil
	}
	hasRepos, err := r.taskHasRepositoriesTx(ctx, tx, taskID)
	if err != nil || !hasRepos {
		return err
	}
	var inventoryCount int
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT COUNT(1) FROM task_environment_repos WHERE task_environment_id = ?`), environmentID).Scan(&inventoryCount); err != nil {
		return err
	}
	if inventoryCount == 0 {
		return fmt.Errorf("update task environment: ready status requires repository inventory for repo-backed task (id=%s)", environmentID)
	}
	return nil
}

func (r *Repository) taskEnvironmentStateTx(ctx context.Context, tx *sqlx.Tx, environmentID string) (string, models.TaskEnvironmentStatus, error) {
	var taskID string
	var status string
	err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT task_id, status FROM task_environments WHERE id = ? AND retired_at IS NULL`), environmentID).Scan(&taskID, &status)
	if err == sql.ErrNoRows {
		return "", "", fmt.Errorf("%w: %s", ErrTaskEnvironmentNotFound, environmentID)
	}
	return taskID, models.TaskEnvironmentStatus(status), err
}

// FinalizeTaskEnvironmentMaterialization writes the complete canonical
// repository inventory and transitions the elected creating environment to
// ready in one transaction. The materializer ID prevents a sibling session
// from publishing another session's workspace.
func (r *Repository) FinalizeTaskEnvironmentMaterialization(
	ctx context.Context,
	env *models.TaskEnvironment,
	repos []*models.TaskEnvironmentRepo,
	materializationSessionID string,
) error {
	if env == nil || env.ID == "" || materializationSessionID == "" {
		return fmt.Errorf("finalize task environment: environment and materializer are required")
	}
	if env.ExecutorType == string(models.ExecutorTypeWorktree) && env.WorkspacePath == "" {
		return fmt.Errorf("finalize task environment: worktree-mode env requires workspace_path (id=%s)", env.ID)
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var taskID string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT task_id FROM task_environments WHERE id = ?`), env.ID).Scan(&taskID); err != nil {
		return fmt.Errorf("finalize task environment: resolve owner: %w", err)
	}
	if err := r.taskCleanupBarrierLocked(ctx, tx, taskID); err != nil {
		return err
	}
	if err := r.lockTaskEnvironmentMaterializationTx(ctx, tx, env.ID); err != nil {
		return err
	}
	if err := r.validateWorktreePreparationPublication(ctx, tx, env, repos, materializationSessionID); err != nil {
		return err
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, env.ID); err != nil {
		return err
	}
	// See the matching guard in CreateTaskEnvironment: a materializer that
	// publishes ready with an empty inventory (e.g. because its prepare step
	// failed and produced no repos) must not be allowed to land, or the
	// environment becomes permanently unreusable.
	if len(repos) == 0 {
		hasRepos, err := r.taskHasRepositoriesTx(ctx, tx, taskID)
		if err != nil {
			return err
		}
		if hasRepos {
			return fmt.Errorf("finalize task environment: ready status requires repository inventory for repo-backed task (id=%s)", env.ID)
		}
	}
	existing, err := listTaskEnvironmentReposTx(ctx, r, tx, env.ID)
	if err != nil {
		return err
	}
	if err := lockEnvironmentPhysicalClaims(ctx, tx, existing, repos); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM task_environment_repos WHERE task_environment_id = ?`), env.ID); err != nil {
		return err
	}
	for _, repo := range repos {
		repo.TaskEnvironmentID = env.ID
		if err := r.insertTaskEnvironmentRepoTx(ctx, tx, repo); err != nil {
			return err
		}
	}
	env.UpdatedAt = time.Now().UTC()
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_environments SET
			executor_type = ?, executor_id = ?, executor_profile_id = ?,
			control_port = ?, status = ?, materialization_session_id = '', worktree_preparation_root = NULL,
			workspace_path = ?, workspace_layout = COALESCE(NULLIF(?, ''), workspace_layout), container_id = ?,
			container_bootstrap_nonce_secret_id = ?, container_control_auth_token_secret_id = ?,
			sandbox_id = ?, task_dir_name = COALESCE(NULLIF(task_dir_name, ''), NULLIF(?, ''), task_dir_name), updated_at = ?
		WHERE id = ? AND status = ? AND materialization_session_id = ?
	`),
		env.ExecutorType, env.ExecutorID, env.ExecutorProfileID,
		env.ControlPort, string(models.TaskEnvironmentStatusReady),
		env.WorkspacePath, env.WorkspaceLayout, env.ContainerID,
		env.ContainerBootstrapNonceSecretID, env.ContainerControlAuthTokenSecretID,
		env.SandboxID, env.TaskDirName, env.UpdatedAt,
		env.ID, string(models.TaskEnvironmentStatusCreating), materializationSessionID,
	)
	if err != nil {
		return err
	}
	if rows, _ := result.RowsAffected(); rows != 1 {
		return fmt.Errorf("finalize task environment: materialization claim was not current")
	}
	return tx.Commit()
}

// reelectTaskEnvironmentMaterializationSQL hands an environment to a new
// materialization owner. The WHERE clause is the guard: the row must still be
// in the state and claim the caller read, and must hold no workspace path,
// container, sandbox, or live repository inventory, so no physical workspace
// changes hands. A Kubernetes inventory row that recorded runtime metadata
// (PVC, Pod, executor identity) is retained physical evidence too, including
// when its control credentials were never saved; only a bare claim row with
// empty metadata stays re-electable. Stale container handles and secret
// references are cleared so the new owner provisions fresh ones.
const reelectTaskEnvironmentMaterializationSQL = `
	UPDATE task_environments
	SET status = ?, materialization_session_id = ?,
		container_id = '', container_bootstrap_nonce_secret_id = '',
		container_control_auth_token_secret_id = '', sandbox_id = '',
		updated_at = ?
	WHERE id = ? AND retired_at IS NULL AND status = ? AND COALESCE(materialization_session_id, '') = ?
	  AND COALESCE(workspace_path, '') = ''
	  AND COALESCE(worktree_preparation_root, '') = ''
	  AND COALESCE(container_id, '') = ''
	  AND COALESCE(sandbox_id, '') = ''
	  AND NOT EXISTS (
		SELECT 1 FROM task_environment_repos
		WHERE task_environment_id = task_environments.id AND deleted_at IS NULL
	  )
	  AND NOT EXISTS (
		SELECT 1 FROM task_environment_kubernetes k
		WHERE k.environment_id = task_environments.id
		  AND COALESCE(k.metadata, '') NOT IN ('', '{}')
	  )
`

// reelectTaskEnvironmentMaterializationTx makes sessionID the creating owner of
// environmentID inside the caller's transaction. The caller holds the task
// cleanup barrier and has passed the recovery-claim admission. It reports
// false when the row changed since the caller read it or holds physical
// workspace evidence.
func (r *Repository) reelectTaskEnvironmentMaterializationTx(
	ctx context.Context,
	tx *sqlx.Tx,
	environmentID string,
	expectedStatus models.TaskEnvironmentStatus,
	expectedOwnerID, sessionID string,
) (bool, error) {
	result, err := tx.ExecContext(ctx, r.db.Rebind(reelectTaskEnvironmentMaterializationSQL),
		string(models.TaskEnvironmentStatusCreating), sessionID, r.nowUTC(),
		environmentID, string(expectedStatus), expectedOwnerID)
	if err != nil {
		return false, fmt.Errorf("re-elect task environment materialization: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return changed > 0, nil
}

// reelectFailedWorkspaceMaterializationTx makes sessionID the owner of a failed
// environment that never created anything physical, inside a binding
// transaction that holds the task cleanup barrier. A concurrent binding that
// re-elected it first yields workspace_preparing; a failed environment that
// holds workspace resources requires a reset.
func (r *Repository) reelectFailedWorkspaceMaterializationTx(
	ctx context.Context,
	tx *sqlx.Tx,
	environmentID, sessionID string,
) error {
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, environmentID); err != nil {
		return err
	}
	reelected, err := r.reelectTaskEnvironmentMaterializationTx(
		ctx, tx, environmentID, models.TaskEnvironmentStatusFailed, "", sessionID,
	)
	if err != nil || reelected {
		return err
	}
	var status string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT status FROM task_environments WHERE id = ?`), environmentID).Scan(&status); err != nil {
		return fmt.Errorf("reload failed workspace materialization: %w", err)
	}
	switch models.TaskEnvironmentStatus(status) {
	case models.TaskEnvironmentStatusCreating:
		return &models.WorkspacePreparingError{EnvironmentID: environmentID, Reason: "retry after the workspace materialization completes"}
	case models.TaskEnvironmentStatusFailed:
		return models.ErrTaskEnvironmentResetRequired
	default:
		return fmt.Errorf("%w: existing task environment is not attachable", models.ErrWorkspaceReuseUnsafe)
	}
}

// ReelectFailedTaskEnvironmentMaterialization makes sessionID the owner of a
// failed environment that never created anything physical, so the launch of a
// session already bound to it runs full preparation. It reports false when the
// row is no longer failed, has an owner, or holds workspace resources.
func (r *Repository) ReelectFailedTaskEnvironmentMaterialization(
	ctx context.Context,
	environmentID, sessionID string,
) (bool, error) {
	if environmentID == "" || sessionID == "" {
		return false, nil
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var taskID string
	err = tx.QueryRowContext(ctx, r.db.Rebind(`SELECT task_id FROM task_environments WHERE id = ?`), environmentID).Scan(&taskID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("load failed task environment owner: %w", err)
	}
	if err := r.taskCleanupBarrierLocked(ctx, tx, taskID); err != nil {
		return false, err
	}
	if err := r.lockTaskEnvironmentMaterializationTx(ctx, tx, environmentID); err != nil {
		return false, err
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, environmentID); err != nil {
		return false, err
	}
	reelected, err := r.reelectTaskEnvironmentMaterializationTx(
		ctx, tx, environmentID, models.TaskEnvironmentStatusFailed, "", sessionID,
	)
	if err != nil || !reelected {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// FailTaskEnvironmentMaterialization stores failed for the creating
// environment that sessionID still owns and clears its claim. It reports false
// when the session owns no creating environment, including when another
// session took the claim over, so a former owner cannot change the row.
func (r *Repository) FailTaskEnvironmentMaterialization(ctx context.Context, sessionID string) (bool, error) {
	return r.failTaskEnvironmentMaterialization(ctx, sessionID, "", 0)
}

// FailScopedTaskEnvironmentMaterialization is FailTaskEnvironmentMaterialization
// limited to one environment at one ownership generation. A session that has
// since been re-pointed to another environment, or an environment whose
// generation moved on, is left untouched and reports false.
func (r *Repository) FailScopedTaskEnvironmentMaterialization(ctx context.Context, sessionID, environmentID string, generation int64) (bool, error) {
	if environmentID == "" || generation <= 0 {
		return false, nil
	}
	return r.failTaskEnvironmentMaterialization(ctx, sessionID, environmentID, generation)
}

func (r *Repository) failTaskEnvironmentMaterialization(ctx context.Context, sessionID, onlyEnvironmentID string, onlyGeneration int64) (bool, error) {
	if sessionID == "" {
		return false, nil
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var environmentID string
	err = tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT COALESCE(task_environment_id, '') FROM task_sessions WHERE id = ?
	`), sessionID).Scan(&environmentID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && environmentID == "") {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("load owned task environment materialization: %w", err)
	}
	if onlyEnvironmentID != "" && environmentID != onlyEnvironmentID {
		return false, nil
	}
	if err := r.lockTaskEnvironmentMaterializationTx(ctx, tx, environmentID); err != nil {
		return false, err
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, environmentID); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_environments
		SET status = ?, materialization_session_id = '', updated_at = ?
		WHERE id = ? AND status = ? AND materialization_session_id = ?
		  AND (? = 0 OR ownership_generation = ?)
	`), string(models.TaskEnvironmentStatusFailed), r.nowUTC(),
		environmentID, string(models.TaskEnvironmentStatusCreating), sessionID, onlyGeneration, onlyGeneration)
	if err != nil {
		return false, fmt.Errorf("fail owned task environment materialization: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if changed == 0 {
		return false, nil
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// PersistTaskEnvironmentTransition atomically updates an existing environment
// and reconciles its repository inventory. A transition must not leave the old
// executor attached to a partially replaced inventory when any write fails.
// When replacePhysical is true, active rows absent from repos become deleted
// tombstones so old worktree paths cannot re-enter a later launch.
func (r *Repository) PersistTaskEnvironmentTransition(
	ctx context.Context,
	env *models.TaskEnvironment,
	repos []*models.TaskEnvironmentRepo,
	replacePhysical bool,
) error {
	if env == nil || env.ID == "" {
		return fmt.Errorf("persist task environment transition: environment is required")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	taskID, _, err := r.taskEnvironmentStateTx(ctx, tx, env.ID)
	if err != nil {
		return err
	}
	if err := r.taskCleanupBarrierLocked(ctx, tx, taskID); err != nil {
		return err
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, env.ID); err != nil {
		return err
	}
	existing, err := listTaskEnvironmentReposTx(ctx, r, tx, env.ID)
	if err != nil {
		return err
	}
	if err := r.validateTaskEnvironmentTransitionWorkspace(ctx, tx, taskID, env, existing); err != nil {
		return err
	}
	if err := r.reconcileTaskEnvironmentReposTx(ctx, tx, env.ID, existing, repos, replacePhysical); err != nil {
		return err
	}
	if err := r.validateTaskEnvironmentTransitionReady(ctx, tx, env.ID, env.Status); err != nil {
		return err
	}
	if err := r.updateTaskEnvironmentTransitionTx(ctx, tx, env); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) validateTaskEnvironmentTransitionWorkspace(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID string,
	env *models.TaskEnvironment,
	existing []*models.TaskEnvironmentRepo,
) error {
	if env.ExecutorType != string(models.ExecutorTypeWorktree) || env.WorkspacePath != "" {
		return nil
	}
	hasRepos, err := r.taskHasRepositoriesTx(ctx, tx, taskID)
	if err != nil {
		return err
	}
	if hasRepos || len(existing) > 0 {
		return fmt.Errorf("persist task environment transition: worktree-mode env requires workspace_path (id=%s)", env.ID)
	}
	return nil
}

func (r *Repository) validateTaskEnvironmentTransitionReady(
	ctx context.Context,
	tx *sqlx.Tx,
	environmentID string,
	status models.TaskEnvironmentStatus,
) error {
	if status != models.TaskEnvironmentStatusReady {
		return nil
	}
	return r.validateReadyTaskEnvironment(ctx, tx, environmentID)
}

func (r *Repository) updateTaskEnvironmentTransitionTx(
	ctx context.Context,
	tx *sqlx.Tx,
	env *models.TaskEnvironment,
) error {
	env.UpdatedAt = time.Now().UTC()
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_environments SET
			executor_type = ?, executor_id = ?, executor_profile_id = ?,
			control_port = ?, status = ?, materialization_session_id = ?,
			workspace_path = ?, workspace_layout = COALESCE(NULLIF(?, ''), workspace_layout),
			container_id = ?, container_bootstrap_nonce_secret_id = ?, container_control_auth_token_secret_id = ?, sandbox_id = ?,
			task_dir_name = COALESCE(NULLIF(task_dir_name, ''), NULLIF(?, ''), task_dir_name),
			updated_at = ?
		WHERE id = ?
	`),
		env.ExecutorType, env.ExecutorID, env.ExecutorProfileID,
		env.ControlPort, string(env.Status), env.MaterializationSessionID,
		env.WorkspacePath, env.WorkspaceLayout,
		env.ContainerID, env.ContainerBootstrapNonceSecretID, env.ContainerControlAuthTokenSecretID, env.SandboxID, env.TaskDirName,
		env.UpdatedAt,
		env.ID,
	)
	if err != nil {
		return err
	}
	if rows, _ := result.RowsAffected(); rows != 1 {
		return fmt.Errorf("%w: %s", ErrTaskEnvironmentNotFound, env.ID)
	}
	return nil
}

func listTaskEnvironmentReposTx(ctx context.Context, r *Repository, tx *sqlx.Tx, envID string) ([]*models.TaskEnvironmentRepo, error) {
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(`
		SELECT `+envRepoSelectCols+`
		FROM task_environment_repos ter
		WHERE ter.task_environment_id = ?
		ORDER BY ter.position ASC, ter.created_at ASC
	`), envID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var result []*models.TaskEnvironmentRepo
	for rows.Next() {
		row, err := scanEnvRepoRow(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func (r *Repository) reconcileTaskEnvironmentReposTx(
	ctx context.Context,
	tx *sqlx.Tx,
	envID string,
	existing, repos []*models.TaskEnvironmentRepo,
	replacePhysical bool,
) error {
	if err := lockEnvironmentPhysicalClaims(ctx, tx, existing, repos); err != nil {
		return err
	}

	byKey, legacyFlatByRepo, soleByPlacement := indexTaskEnvironmentReposTx(existing)
	matched := make(map[string]struct{}, len(repos))
	for position, incoming := range repos {
		// An untracked incoming slot selects its eligible repository and
		// placement before branch-key matching, so a prior untracked slot in
		// this transition cannot claim it through the shared empty-branch key.
		var row *models.TaskEnvironmentRepo
		if !replacePhysical {
			row = takeSoleUntrackedTaskEnvironmentRepo(byKey, soleByPlacement, incoming)
		}
		if row == nil {
			row = findTaskEnvironmentRepoTransition(byKey, legacyFlatByRepo, incoming)
			// A row already claimed by an earlier incoming slot in this
			// transition cannot satisfy another slot. In particular, the
			// empty-branch key that takeSoleUntrackedTaskEnvironmentRepo adds
			// must not make a consumed row reachable again.
			if row != nil {
				if _, consumed := matched[row.ID]; consumed {
					row = nil
				}
			}
		}
		if row == nil {
			if incoming == nil || incoming.RepositoryID == "" {
				continue
			}
			incoming.TaskEnvironmentID = envID
			incoming.Position = position
			if err := r.insertTaskEnvironmentRepoTx(ctx, tx, incoming); err != nil {
				return err
			}
			continue
		}
		matched[row.ID] = struct{}{}
		if err := r.updateTaskEnvironmentRepoTransitionTx(ctx, tx, row, incoming, position, replacePhysical); err != nil {
			return err
		}
	}
	if !replacePhysical {
		return nil
	}
	return r.tombstoneOmittedTaskEnvironmentReposTx(ctx, tx, existing, matched)
}

type taskEnvironmentRepoPlacementKey struct {
	repositoryID          string
	workspaceRelativePath string
}

func indexTaskEnvironmentReposTx(rows []*models.TaskEnvironmentRepo) (
	map[string]*models.TaskEnvironmentRepo,
	map[string]*models.TaskEnvironmentRepo,
	map[taskEnvironmentRepoPlacementKey]*models.TaskEnvironmentRepo,
) {
	byKey := make(map[string]*models.TaskEnvironmentRepo, len(rows))
	legacyFlatByRepo := make(map[string]*models.TaskEnvironmentRepo)
	soleByPlacement := make(map[taskEnvironmentRepoPlacementKey]*models.TaskEnvironmentRepo)
	ambiguousPlacement := make(map[taskEnvironmentRepoPlacementKey]struct{})
	for _, row := range rows {
		if row == nil {
			continue
		}
		byKey[row.RepositoryID+"\x00"+row.BranchSlug] = row
		if row.RepositoryID == "" {
			continue
		}
		if row.BranchSlug == "" {
			legacyFlatByRepo[row.RepositoryID] = row
		}
		if row.DeletedAt != nil || row.Status == "failed" ||
			row.Status == models.TaskEnvironmentRepoStatusDetached ||
			row.Status == worktreeRepoStatusDeleted {
			continue
		}
		key := taskEnvironmentRepoPlacementKey{
			repositoryID:          row.RepositoryID,
			workspaceRelativePath: row.WorkspaceRelativePath,
		}
		if _, ambiguous := ambiguousPlacement[key]; ambiguous {
			continue
		}
		if _, seen := soleByPlacement[key]; seen {
			delete(soleByPlacement, key)
			ambiguousPlacement[key] = struct{}{}
			continue
		}
		soleByPlacement[key] = row
	}
	return byKey, legacyFlatByRepo, soleByPlacement
}

func findTaskEnvironmentRepoTransition(
	byKey map[string]*models.TaskEnvironmentRepo,
	legacyFlatByRepo map[string]*models.TaskEnvironmentRepo,
	incoming *models.TaskEnvironmentRepo,
) *models.TaskEnvironmentRepo {
	if incoming == nil || incoming.RepositoryID == "" {
		return nil
	}
	key := incoming.RepositoryID + "\x00" + incoming.BranchSlug
	row := byKey[key]
	if row == nil && incoming.BranchSlug != "" {
		row = legacyFlatByRepo[incoming.RepositoryID]
		if row != nil {
			delete(legacyFlatByRepo, incoming.RepositoryID)
			byKey[key] = row
		}
	}
	return row
}

// takeSoleUntrackedTaskEnvironmentRepo reuses the only eligible inventory row
// for a repository and placement when a non-replacement transition has no
// branch identity. Local resumes intentionally do not select or switch
// branches, so the existing canonical row is the only safe branch identity to
// retain. Detached siblings are historical like failed and deleted rows and
// must not make the eligible slot ambiguous.
func takeSoleUntrackedTaskEnvironmentRepo(
	byKey map[string]*models.TaskEnvironmentRepo,
	soleByPlacement map[taskEnvironmentRepoPlacementKey]*models.TaskEnvironmentRepo,
	incoming *models.TaskEnvironmentRepo,
) *models.TaskEnvironmentRepo {
	if incoming == nil || incoming.RepositoryID == "" || incoming.BranchSlug != "" {
		return nil
	}
	key := taskEnvironmentRepoPlacementKey{
		repositoryID:          incoming.RepositoryID,
		workspaceRelativePath: incoming.WorkspaceRelativePath,
	}
	row := soleByPlacement[key]
	if row != nil {
		delete(soleByPlacement, key)
		delete(byKey, row.RepositoryID+"\x00"+row.BranchSlug)
		byKey[incoming.RepositoryID+"\x00"] = row
	}
	return row
}

func (r *Repository) updateTaskEnvironmentRepoTransitionTx(
	ctx context.Context,
	tx *sqlx.Tx,
	row, incoming *models.TaskEnvironmentRepo,
	position int,
	replacePhysical bool,
) error {
	// An incoming transition with untracked branch identity (a non-worktree
	// local/local_pc resume never stamps req.BaseBranch) must not overwrite
	// a row's already-known real branch with an empty one; preserve it.
	if replacePhysical || incoming.BranchSlug != "" || row.BranchSlug == "" {
		row.BranchSlug = incoming.BranchSlug
	}
	if replacePhysical || incoming.WorktreeID != "" {
		row.WorktreeID = incoming.WorktreeID
		row.WorktreePath = incoming.WorktreePath
		row.WorktreeBranch = incoming.WorktreeBranch
	}
	if incoming.WorktreeBranchOwner != "" || incoming.WorktreeID == "" {
		row.WorktreeBranchOwner = incoming.WorktreeBranchOwner
	}
	if incoming.WorktreeIntegrationRef != "" || incoming.WorktreeID == "" || replacePhysical {
		row.WorktreeIntegrationRef = incoming.WorktreeIntegrationRef
	}
	if replacePhysical || incoming.WorkspaceRelativePath != "" {
		row.WorkspaceRelativePath = incoming.WorkspaceRelativePath
	}
	if incoming.WorktreeSourceClonePath != "" {
		row.WorktreeSourceClonePath = incoming.WorktreeSourceClonePath
		row.WorktreeSourceCommonDir = incoming.WorktreeSourceCommonDir
	}
	if replacePhysical || incoming.WorktreeOrigin != "" {
		row.WorktreeOrigin = normalizeWorktreeOrigin(incoming.WorktreeOrigin)
	}
	row.Position = position
	row.ErrorMessage = incoming.ErrorMessage
	// A later successful transition can recreate a slot that an earlier
	// replace-mode transition tombstoned. Rebind the existing row to the
	// active inventory instead of leaving the matching key permanently
	// excluded from reuse.
	if replacePhysical {
		row.Status = worktreeRepoStatusActive
		row.DeletedAt = nil
		row.WorktreeRecoveryHeadSHA = ""
		row.WorktreeBranchCompactedAt = nil
	}
	row.UpdatedAt = time.Now().UTC()
	if err := guardTaskEnvironmentRepoTx(ctx, tx, row); err != nil {
		return err
	}

	_, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_environment_repos SET
			branch_slug = ?, workspace_relative_path = ?, worktree_id = ?, worktree_path = ?, worktree_branch = ?,
			worktree_branch_owner = ?, worktree_integration_ref = ?,
			worktree_recovery_head_sha = ?, worktree_source_clone_path = ?, worktree_source_common_dir = ?,
			worktree_branch_compacted_at = ?, worktree_origin = ?,
			position = ?, error_message = ?, status = ?, deleted_at = ?, updated_at = ?
		WHERE id = ?
	`), row.BranchSlug, row.WorkspaceRelativePath, row.WorktreeID, row.WorktreePath, row.WorktreeBranch,
		row.WorktreeBranchOwner, row.WorktreeIntegrationRef,
		row.WorktreeRecoveryHeadSHA, row.WorktreeSourceClonePath, row.WorktreeSourceCommonDir, row.WorktreeBranchCompactedAt,
		normalizeWorktreeOrigin(row.WorktreeOrigin),
		row.Position, row.ErrorMessage, row.Status, row.DeletedAt, row.UpdatedAt, row.ID)
	return err
}

func (r *Repository) tombstoneOmittedTaskEnvironmentReposTx(
	ctx context.Context,
	tx *sqlx.Tx,
	existing []*models.TaskEnvironmentRepo,
	matched map[string]struct{},
) error {
	deletedAt := time.Now().UTC()
	for _, row := range existing {
		if row == nil || row.DeletedAt != nil || row.Status == worktreeRepoStatusDeleted {
			continue
		}
		if _, ok := matched[row.ID]; ok {
			continue
		}
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`
			UPDATE task_environment_repos
			SET status = ?, deleted_at = ?, updated_at = ?
			WHERE id = ?
		`), worktreeRepoStatusDeleted, deletedAt, deletedAt, row.ID); err != nil {
			return err
		}
	}
	return nil
}

// taskHasRepositoriesTx reports whether a task has any task_repositories
// rows, i.e. whether it is repo-backed and therefore expected to carry a
// non-empty canonical inventory whenever its environment is ready.
func (r *Repository) taskHasRepositoriesTx(ctx context.Context, tx *sqlx.Tx, taskID string) (bool, error) {
	var count int
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT COUNT(1) FROM task_repositories WHERE task_id = ?`), taskID).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

// TransferTaskEnvironmentOwnership moves an environment only when the
// caller's owner-generation snapshot is still current.
func (r *Repository) TransferTaskEnvironmentOwnership(
	ctx context.Context,
	envID, expectedTaskID string,
	expectedGeneration int64,
	taskID string,
) error {
	return r.transferTaskEnvironmentOwnershipWithDeletion(ctx, envID, expectedTaskID, expectedGeneration, taskID, nil)
}

func (r *Repository) TransferManagedDeletionEnvironment(ctx context.Context, claim managed.DeleteClaim, envID, expectedTaskID string, expectedGeneration int64, taskID string) error {
	if claim.TaskID != expectedTaskID {
		return managed.ErrDeletionOwned
	}
	return r.transferTaskEnvironmentOwnershipWithDeletion(ctx, envID, expectedTaskID, expectedGeneration, taskID, &claim)
}

func (r *Repository) transferTaskEnvironmentOwnershipWithDeletion(ctx context.Context, envID, expectedTaskID string, expectedGeneration int64, taskID string, claim *managed.DeleteClaim) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if expectedTaskID != "" {
		if err := r.lockTaskRowInTx(ctx, tx, expectedTaskID); err != nil {
			return err
		}
	}
	query := taskEnvironmentOwnershipQuery
	if dialect.IsPostgres(r.db.DriverName()) {
		query += ` FOR UPDATE`
	}
	var currentTaskID string
	var currentGeneration int64
	if err := tx.QueryRowContext(ctx, r.db.Rebind(query), envID).Scan(&currentTaskID, &currentGeneration); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: %s", ErrTaskEnvironmentNotFound, envID)
		}
		return err
	}
	if currentTaskID != expectedTaskID || currentGeneration != expectedGeneration {
		return fmt.Errorf("%w: environment %s is owned by %s at generation %d",
			ErrTaskEnvironmentOwnershipChanged, envID, currentTaskID, currentGeneration)
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, envID); err != nil {
		return err
	}
	if currentTaskID == taskID {
		return tx.Commit()
	}
	if err := r.ensureNoUnrecordedPluginExecutorsTx(ctx, tx, envID); err != nil {
		return err
	}
	if err := r.validateEnvironmentTransferCleanupTx(ctx, tx, currentTaskID, claim); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_environments SET
			task_id = ?,
			ownership_generation = ownership_generation + 1,
			updated_at = ?
		WHERE id = ?
	`), taskID, time.Now().UTC(), envID)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("%w: %s", ErrTaskEnvironmentNotFound, envID)
	}
	return tx.Commit()
}

func (r *Repository) validateEnvironmentTransferCleanupTx(ctx context.Context, tx *sqlx.Tx, taskID string, claim *managed.DeleteClaim) error {
	if claim == nil {
		return r.taskCleanupBarrierLocked(ctx, tx, taskID)
	}
	if _, _, err := r.validateDeletionOwnerTx(ctx, tx, *claim); err != nil {
		return err
	}
	return r.rejectOtherCleanupJobsTx(ctx, tx, taskID, claim.JobID)
}

// ClaimTaskEnvironmentReset reserves destructive environment reset behind the
// same task cleanup barrier used by lifecycle cleanup. The prepared barrier
// remains in place while external resources are torn down, so ownership
// transfers cannot race the reset's snapshot.
func (r *Repository) ClaimTaskEnvironmentReset(
	ctx context.Context,
	taskID, environmentID string,
	expectedGeneration int64,
	operationID string,
) (string, error) {
	if taskID == "" || environmentID == "" || operationID == "" {
		return "", errors.New("task environment reset claim: task, environment, and operation ids are required")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskRowInTx(ctx, tx, taskID); err != nil {
		return "", err
	}
	if err := r.taskCleanupBarrierLocked(ctx, tx, taskID); err != nil {
		return "", err
	}
	now := time.Now().UTC()
	jobID := uuid.NewString()
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_resource_cleanup_jobs (
			id, operation_id, task_id, trigger, state, resource_snapshot, attempts,
			next_attempt_at, last_error, created_at, updated_at, completed_at, workspace_protection
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), jobID, operationID, taskID, models.TaskResourceCleanupTriggerReconcile,
		models.TaskResourceCleanupStatePrepared, `{}`, 0, nil, "", now, now, nil, ""); err != nil {
		return "", err
	}
	query := taskEnvironmentOwnershipQuery
	if dialect.IsPostgres(r.db.DriverName()) {
		query += ` FOR UPDATE`
	}
	var ownerTaskID string
	var generation int64
	if err := tx.QueryRowContext(ctx, r.db.Rebind(query), environmentID).Scan(&ownerTaskID, &generation); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("%w: %s", ErrTaskEnvironmentNotFound, environmentID)
		}
		return "", err
	}
	if ownerTaskID != taskID || generation != expectedGeneration {
		return "", fmt.Errorf("%w: environment %s is owned by %s at generation %d",
			ErrTaskEnvironmentOwnershipChanged, environmentID, ownerTaskID, generation)
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, environmentID); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return jobID, nil
}

// ReleaseTaskEnvironmentReset removes a reset's durable cleanup barrier.
func (r *Repository) ReleaseTaskEnvironmentReset(
	ctx context.Context,
	jobID string,
	state models.TaskResourceCleanupState,
	errStr string,
) error {
	return r.CompleteTaskResourceCleanupJob(ctx, jobID, state, errStr, nil)
}

// DeleteTaskEnvironment deletes a task environment by ID.
// Per-repo rows are removed via ON DELETE CASCADE.
func (r *Repository) DeleteTaskEnvironment(ctx context.Context, id string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var existingID string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT id FROM task_environments WHERE id = ?`), id).Scan(&existingID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: %s", ErrTaskEnvironmentNotFound, id)
		}
		return err
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, id); err != nil {
		return err
	}
	if err := r.ensureKubernetesInventoryAbsent(ctx, tx, id); err != nil {
		return err
	}
	if err := r.ensureNoUnrecordedPluginExecutorsTx(ctx, tx, id); err != nil {
		return err
	}
	if err := r.guardEnvironmentPhysicalClaims(ctx, tx, id); err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM task_environments WHERE id = ?`), id)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("%w: %s", ErrTaskEnvironmentNotFound, id)
	}
	return tx.Commit()
}

// DeleteTaskEnvironmentsByTask deletes all task environments for a given task.
func (r *Repository) DeleteTaskEnvironmentsByTask(ctx context.Context, taskID string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := recoveryclaim.EnsureTaskAvailableTx(ctx, r.db, tx, taskID); err != nil {
		return err
	}
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(`SELECT id FROM task_environments WHERE task_id = ?`), taskID)
	if err != nil {
		return err
	}
	var environmentIDs []string
	for rows.Next() {
		var environmentID string
		if err := rows.Scan(&environmentID); err != nil {
			_ = rows.Close()
			return err
		}
		environmentIDs = append(environmentIDs, environmentID)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, environmentID := range environmentIDs {
		if err := r.ensureKubernetesInventoryAbsent(ctx, tx, environmentID); err != nil {
			return err
		}
		if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, environmentID); err != nil {
			return err
		}
	}
	if err := r.ensureNoUnrecordedPluginExecutorsTx(ctx, tx, environmentIDs...); err != nil {
		return err
	}
	if err := r.guardEnvironmentPhysicalClaims(ctx, tx, environmentIDs...); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM task_environments WHERE task_id = ?`), taskID); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateTaskEnvironmentRepo inserts a single per-repo environment row. The
// owning task is resolved through the environment and serialized against the
// task cleanup barrier before the insert commits.
func (r *Repository) CreateTaskEnvironmentRepo(ctx context.Context, repo *models.TaskEnvironmentRepo) error {
	if repo.TaskEnvironmentID == "" {
		return fmt.Errorf("task_environment_id is required")
	}
	if repo.RepositoryID == "" {
		return fmt.Errorf("repository_id is required")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var taskID string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT task_id FROM task_environments WHERE id = ?`), repo.TaskEnvironmentID).Scan(&taskID); err != nil {
		return fmt.Errorf("resolve environment owner %s: %w", repo.TaskEnvironmentID, err)
	}
	if err := r.taskCleanupBarrierLocked(ctx, tx, taskID); err != nil {
		return err
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, repo.TaskEnvironmentID); err != nil {
		return err
	}

	if repo.ID == "" {
		repo.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	repo.CreatedAt = now
	repo.UpdatedAt = now
	if repo.Status == "" {
		repo.Status = worktreeRepoStatusActive
	}

	if err := guardTaskEnvironmentRepoTx(ctx, tx, repo); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_environment_repos (
			id, task_environment_id, repository_id, workspace_relative_path, branch_slug,
			worktree_id, worktree_path, worktree_branch,
			worktree_branch_owner, worktree_integration_ref, worktree_recovery_head_sha,
			worktree_source_clone_path, worktree_source_common_dir,
			worktree_branch_compacted_at, worktree_origin,
			position, error_message, status, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`),
		repo.ID, repo.TaskEnvironmentID, repo.RepositoryID, repo.WorkspaceRelativePath, repo.BranchSlug,
		repo.WorktreeID, repo.WorktreePath, repo.WorktreeBranch,
		repo.WorktreeBranchOwner, repo.WorktreeIntegrationRef, repo.WorktreeRecoveryHeadSHA,
		repo.WorktreeSourceClonePath, repo.WorktreeSourceCommonDir,
		repo.WorktreeBranchCompactedAt, normalizeWorktreeOrigin(repo.WorktreeOrigin),
		repo.Position, repo.ErrorMessage, repo.Status, repo.CreatedAt, repo.UpdatedAt,
	); err != nil {
		return err
	}
	return tx.Commit()
}

// insertTaskEnvironmentRepoTx is the in-transaction variant of CreateTaskEnvironmentRepo.
func (r *Repository) insertTaskEnvironmentRepoTx(ctx context.Context, tx *sqlx.Tx, repo *models.TaskEnvironmentRepo) error {
	if repo.RepositoryID == "" {
		return fmt.Errorf("repository_id is required")
	}
	if repo.ID == "" {
		repo.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	repo.CreatedAt = now
	repo.UpdatedAt = now
	if repo.Status == "" {
		repo.Status = worktreeRepoStatusActive
	}

	if err := guardTaskEnvironmentRepoTx(ctx, tx, repo); err != nil {
		return err
	}

	_, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_environment_repos (
			id, task_environment_id, repository_id, workspace_relative_path, branch_slug,
			worktree_id, worktree_path, worktree_branch,
			worktree_branch_owner, worktree_integration_ref, worktree_recovery_head_sha,
			worktree_source_clone_path, worktree_source_common_dir,
			worktree_branch_compacted_at, worktree_origin,
			position, error_message, status, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`),
		repo.ID, repo.TaskEnvironmentID, repo.RepositoryID, repo.WorkspaceRelativePath, repo.BranchSlug,
		repo.WorktreeID, repo.WorktreePath, repo.WorktreeBranch,
		repo.WorktreeBranchOwner, repo.WorktreeIntegrationRef, repo.WorktreeRecoveryHeadSHA,
		repo.WorktreeSourceClonePath, repo.WorktreeSourceCommonDir,
		repo.WorktreeBranchCompactedAt, normalizeWorktreeOrigin(repo.WorktreeOrigin),
		repo.Position, repo.ErrorMessage, repo.Status, repo.CreatedAt, repo.UpdatedAt,
	)
	return err
}

func normalizeWorktreeOrigin(origin string) string {
	if origin == models.WorktreeOriginAdopted {
		return origin
	}
	return models.WorktreeOriginKandev
}

// ListTaskEnvironmentRepos returns all per-repo rows for an environment, ordered by position.
func (r *Repository) ListTaskEnvironmentRepos(ctx context.Context, envID string) ([]*models.TaskEnvironmentRepo, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT id, task_environment_id, repository_id,
			COALESCE(workspace_relative_path, ''), COALESCE(branch_slug, ''),
			worktree_id, worktree_path, worktree_branch,
			COALESCE(worktree_branch_owner, 'unknown'),
			COALESCE(worktree_integration_ref, ''),
			COALESCE(worktree_recovery_head_sha, ''),
			COALESCE(worktree_source_clone_path, ''),
			COALESCE(worktree_source_common_dir, ''),
			worktree_branch_compacted_at,
			COALESCE(worktree_origin, 'kandev'),
			position, error_message, COALESCE(status, ''),
			created_at, updated_at, merged_at, deleted_at
		FROM task_environment_repos
		WHERE task_environment_id = ?
		ORDER BY position ASC, created_at ASC
	`), envID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []*models.TaskEnvironmentRepo
	for rows.Next() {
		repo := &models.TaskEnvironmentRepo{}
		var compactedAt, mergedAt, deletedAt sql.NullTime
		if err := rows.Scan(
			&repo.ID, &repo.TaskEnvironmentID, &repo.RepositoryID,
			&repo.WorkspaceRelativePath, &repo.BranchSlug,
			&repo.WorktreeID, &repo.WorktreePath, &repo.WorktreeBranch,
			&repo.WorktreeBranchOwner, &repo.WorktreeIntegrationRef, &repo.WorktreeRecoveryHeadSHA,
			&repo.WorktreeSourceClonePath, &repo.WorktreeSourceCommonDir,
			&compactedAt,
			&repo.WorktreeOrigin,
			&repo.Position, &repo.ErrorMessage, &repo.Status,
			&repo.CreatedAt, &repo.UpdatedAt, &mergedAt, &deletedAt,
		); err != nil {
			return nil, err
		}
		if mergedAt.Valid {
			t := mergedAt.Time
			repo.MergedAt = &t
		}
		if compactedAt.Valid {
			t := compactedAt.Time
			repo.WorktreeBranchCompactedAt = &t
		}
		if deletedAt.Valid {
			t := deletedAt.Time
			repo.DeletedAt = &t
		}
		out = append(out, repo)
	}
	return out, rows.Err()
}

// UpdateTaskEnvironmentRepo updates an existing per-repo row.
func (r *Repository) UpdateTaskEnvironmentRepo(ctx context.Context, repo *models.TaskEnvironmentRepo) error {
	repo.UpdatedAt = time.Now().UTC()

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var environmentID string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT task_environment_id FROM task_environment_repos WHERE id = ?`), repo.ID).Scan(&environmentID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("task environment repo not found: %s", repo.ID)
		}
		return err
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, environmentID); err != nil {
		return err
	}
	if err := guardTaskEnvironmentRepoTx(ctx, tx, repo); err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_environment_repos SET
			branch_slug = ?, workspace_relative_path = ?,
			worktree_id = ?, worktree_path = ?, worktree_branch = ?,
			worktree_branch_owner = ?, worktree_integration_ref = ?, worktree_recovery_head_sha = ?,
			worktree_source_clone_path = ?, worktree_source_common_dir = ?,
			worktree_branch_compacted_at = ?, worktree_origin = ?,
			position = ?, error_message = ?, status = ?,
			merged_at = ?, deleted_at = ?, updated_at = ?
		WHERE id = ?
	`),
		repo.BranchSlug, repo.WorkspaceRelativePath, repo.WorktreeID, repo.WorktreePath, repo.WorktreeBranch,
		repo.WorktreeBranchOwner, repo.WorktreeIntegrationRef, repo.WorktreeRecoveryHeadSHA,
		repo.WorktreeSourceClonePath, repo.WorktreeSourceCommonDir,
		repo.WorktreeBranchCompactedAt, normalizeWorktreeOrigin(repo.WorktreeOrigin),
		repo.Position, repo.ErrorMessage, repo.Status,
		repo.MergedAt, repo.DeletedAt, repo.UpdatedAt,
		repo.ID,
	)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("task environment repo not found: %s", repo.ID)
	}
	return tx.Commit()
}

// CompareAndSwapTaskEnvironmentRepoBranch records a branch rename only while
// the observed branch snapshot still owns the repository row.
func (r *Repository) CompareAndSwapTaskEnvironmentRepoBranch(
	ctx context.Context,
	id string,
	expectedBranch string,
	expectedUpdatedAt time.Time,
	branch string,
) (bool, error) {
	if id == "" || expectedUpdatedAt.IsZero() || branch == "" {
		return false, nil
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var environmentID string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT task_environment_id FROM task_environment_repos WHERE id = ?`), id).Scan(&environmentID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, environmentID); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_environment_repos
		SET worktree_branch = ?, updated_at = ?
		WHERE id = ? AND task_environment_id = ? AND COALESCE(worktree_branch, '') = ?
		  AND updated_at = ? AND status = 'active' AND deleted_at IS NULL
	`), branch, time.Now().UTC(), id, environmentID, expectedBranch, expectedUpdatedAt)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil || rows != 1 {
		return false, err
	}
	return true, tx.Commit()
}

// DeleteTaskEnvironmentRepo removes a single per-repo row.
func (r *Repository) DeleteTaskEnvironmentRepo(ctx context.Context, id string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var environmentID string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT task_environment_id FROM task_environment_repos WHERE id = ?`), id).Scan(&environmentID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("task environment repo not found: %s", id)
		}
		return err
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, environmentID); err != nil {
		return err
	}
	if err := guardTaskEnvironmentRepoTx(ctx, tx, &models.TaskEnvironmentRepo{ID: id}); err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM task_environment_repos WHERE id = ?`), id)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("task environment repo not found: %s", id)
	}
	return tx.Commit()
}

// DeleteTaskEnvironmentReposByEnv removes all per-repo rows for an environment.
func (r *Repository) DeleteTaskEnvironmentReposByEnv(ctx context.Context, envID string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, envID); err != nil {
		return err
	}
	if err := r.guardEnvironmentPhysicalClaims(ctx, tx, envID); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM task_environment_repos WHERE task_environment_id = ?`), envID); err != nil {
		return err
	}
	return tx.Commit()
}
