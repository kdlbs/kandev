package worktree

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
	"github.com/kandev/kandev/internal/task/recoveryartifact"
	"github.com/kandev/kandev/internal/task/recoveryclaim"
	"github.com/kandev/kandev/internal/task/repositoryfence"
)

// SQLiteStore implements Store interface using SQLite.
//
// Physical worktrees are owned by task environments: every record is a row in
// task_environment_repos, and sessions reach them only through
// task_sessions.task_environment_id. The store resolves session-keyed lookups
// through that link; there is no session-to-worktree table.
type SQLiteStore struct {
	db *sqlx.DB // writer
	ro *sqlx.DB // reader
}

// NewSQLiteStore creates a new SQLite-backed worktree store.
// It uses the provided writer and reader connections. The
// task_environment_repos schema is owned by the task repository's
// initializer; the store adds nothing on its own.
func NewSQLiteStore(writer, reader *sqlx.DB) (*SQLiteStore, error) {
	return &SQLiteStore{db: writer, ro: reader}, nil
}

// AcquireTaskEnvironmentRecoveryClaim exposes the shared durable authority
// through the worktree store used by the orchestrator's recovery manager.
func (s *SQLiteStore) AcquireTaskEnvironmentRecoveryClaim(
	ctx context.Context,
	req models.TaskEnvironmentRecoveryClaimRequest,
) (*models.TaskEnvironmentRecoveryClaim, error) {
	return recoveryclaim.Acquire(ctx, s.db, req)
}

// GetTaskEnvironmentRecoveryClaim reads the durable authority held by an
// interrupted recovery operation.
func (s *SQLiteStore) GetTaskEnvironmentRecoveryClaim(
	ctx context.Context,
	environmentID string,
) (*models.TaskEnvironmentRecoveryClaim, error) {
	return recoveryclaim.Get(ctx, s.db, environmentID)
}

// ReleaseTaskEnvironmentRecoveryClaim releases the exact recovery authority
// previously acquired for an environment.
func (s *SQLiteStore) ReleaseTaskEnvironmentRecoveryClaim(
	ctx context.Context,
	claim *models.TaskEnvironmentRecoveryClaim,
) error {
	return recoveryclaim.Release(ctx, s.db, claim)
}

// RegisterTaskEnvironmentRecoveryArtifacts publishes exact operation-owned
// paths while the recovery claim and selected inventory slot remain current.
func (s *SQLiteStore) RegisterTaskEnvironmentRecoveryArtifacts(
	ctx context.Context,
	registration recoveryartifact.Registration,
) error {
	return recoveryartifact.Register(ctx, s.db, registration)
}

// ListTaskEnvironmentRecoveryArtifacts reads only artifact rows whose owner
// generation and selected inventory identity remain current.
func (s *SQLiteStore) ListTaskEnvironmentRecoveryArtifacts(
	ctx context.Context,
	environmentID string,
) ([]recoveryartifact.Registered, error) {
	return recoveryartifact.ListForEnvironment(ctx, s.db, environmentID)
}

// worktreeSelectCols is the SELECT projection shared by every worktree query.
// The session column is the ID of the session that resolved the environment
// (callers keyed on a session see their own session), and base_branch comes
// from that session's launch snapshot.
const worktreeSelectCols = `
	ter.worktree_id,
	COALESCE(s.id, '') AS session_id,
	te.task_id,
	COALESCE(te.task_dir_name, '') AS task_dir_name,
	ter.repository_id,
	r.local_path,
	ter.worktree_path,
	ter.worktree_branch,
	COALESCE(ter.branch_slug, ''),
	COALESCE(ter.workspace_relative_path, ''),
	ter.position,
	COALESCE(s.base_branch, ''),
	COALESCE(ter.worktree_branch_owner, 'unknown'),
	COALESCE(ter.worktree_integration_ref, ''),
	COALESCE(ter.worktree_recovery_head_sha, ''),
	COALESCE(ter.worktree_source_clone_path, ''),
	COALESCE(ter.worktree_source_common_dir, ''),
	ter.worktree_branch_compacted_at,
	ter.status,
	ter.created_at,
	ter.updated_at,
	ter.merged_at,
	ter.deleted_at,
	ter.task_environment_id,
	` + physicalClaimCount

// Physical claims are counted before session joins. Deleted history cannot
// compete with a live owner, but multiple historical owners remain ambiguous.
const physicalClaimCount = `CASE WHEN COALESCE(ter.worktree_id, '') = '' THEN 0
 WHEN EXISTS (SELECT 1 FROM task_environment_repos claims
  WHERE claims.worktree_id = ter.worktree_id AND claims.deleted_at IS NULL AND claims.status <> 'deleted')
 THEN (SELECT COUNT(*) FROM task_environment_repos claims
  WHERE claims.worktree_id = ter.worktree_id AND claims.deleted_at IS NULL AND claims.status <> 'deleted')
 ELSE (SELECT COUNT(*) FROM task_environment_repos claims WHERE claims.worktree_id = ter.worktree_id)
 END`

// rowScanner abstracts *sql.Row and *sql.Rows so worktree rows scan through
// one helper.
type rowScanner interface {
	Scan(dest ...interface{}) error
}

// scanWorktreeRow scans one environment-repository row into a Worktree value.
func scanWorktreeRow(row rowScanner) (*Worktree, error) {
	wt := &Worktree{}
	var claimCount int
	var compactedAt, mergedAt, deletedAt sql.NullTime
	var repositoryPath, baseBranch sql.NullString

	err := row.Scan(
		&wt.ID,
		&wt.SessionID,
		&wt.TaskID,
		&wt.TaskDirName,
		&wt.RepositoryID,
		&repositoryPath,
		&wt.Path,
		&wt.Branch,
		&wt.BranchSlug,
		&wt.WorkspaceRelativePath,
		&wt.Position,
		&baseBranch,
		&wt.BranchOwner,
		&wt.IntegrationRef,
		&wt.RecoveryHeadSHA,
		&wt.SourceClonePath,
		&wt.SourceCommonDir,
		&compactedAt,
		&wt.Status,
		&wt.CreatedAt,
		&wt.UpdatedAt,
		&mergedAt,
		&deletedAt,
		&wt.TaskEnvironmentID,
		&claimCount,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if claimCount > 1 {
		return nil, &models.WorktreeIdentityAmbiguousError{WorktreeID: wt.ID}
	}

	if repositoryPath.Valid {
		wt.RepositoryPath = repositoryPath.String
	}
	if baseBranch.Valid {
		wt.BaseBranch = baseBranch.String
	}
	if mergedAt.Valid {
		wt.MergedAt = &mergedAt.Time
	}
	if compactedAt.Valid {
		t := compactedAt.Time
		wt.BranchCompactedAt = &t
	}
	if deletedAt.Valid {
		wt.DeletedAt = &deletedAt.Time
	}

	return wt, nil
}

// resolveEnvironmentIDTx maps and locks a session's task environment inside
// the inventory write transaction. Returns "" when the session has no
// environment yet (initial materialization happens before the row exists).
func (s *SQLiteStore) resolveEnvironmentIDTx(ctx context.Context, tx *sqlx.Tx, sessionID string) (string, error) {
	if sessionID == "" {
		return "", nil
	}
	query := `
		SELECT COALESCE(task_environment_id, '')
		FROM task_sessions WHERE id = ?`
	if dialect.IsPostgres(s.db.DriverName()) {
		query += ` FOR UPDATE`
	}
	var envID string
	err := tx.QueryRowContext(ctx, tx.Rebind(query), sessionID).Scan(&envID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return envID, nil
}

// lockWorktreeTask takes the task row before the session row, as every writer of
// both does. The caller resolves the owner again under the session lock.
func lockWorktreeTask(ctx context.Context, tx *sqlx.Tx, sessionID string) error {
	var taskID string
	err := tx.QueryRowContext(ctx, tx.Rebind(`
		SELECT te.task_id FROM task_sessions s
		INNER JOIN task_environments te ON te.id = s.task_environment_id
		WHERE s.id = ?`), sessionID).Scan(&taskID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("resolve worktree owner of session %s: %w", sessionID, err)
	}
	return repositoryfence.LockTaskTx(ctx, tx, taskID)
}

// CreateWorktree persists a worktree record under the session's task
// environment. The environment-repository row is the only physical-worktree
// record; multiple sessions sharing the environment observe the same rows.
//
// The insert serializes against the task cleanup barrier: PostgreSQL locks
// the owning task row and SQLite serializes the writer transaction, so a
// worktree admitted after archive/delete inventory capture is rejected with
// ErrTaskCleanupInProgress and the caller compensates the physical directory.
func (s *SQLiteStore) CreateWorktree(ctx context.Context, wt *Worktree) error {
	if wt.ID == "" {
		wt.ID = uuid.New().String()
	}
	if wt.SessionID == "" {
		return fmt.Errorf("session ID is required to persist worktree")
	}
	if wt.Status == "" {
		wt.Status = StatusActive
	}
	now := time.Now().UTC()
	// A materialized worktree means the local branch is present again. Clear
	// the prior compaction completion marker so a later archive can be
	// evaluated independently after new commits.
	wt.BranchCompactedAt = nil
	if wt.CreatedAt.IsZero() {
		wt.CreatedAt = now
	}
	if wt.UpdatedAt.IsZero() {
		wt.UpdatedAt = now
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockWorktreeTask(ctx, tx, wt.SessionID); err != nil {
		return err
	}
	envID, err := s.resolveEnvironmentIDTx(ctx, tx, wt.SessionID)
	if err != nil {
		return fmt.Errorf("resolve environment for worktree %s: %w", wt.ID, err)
	}
	if envID == "" {
		return fmt.Errorf("%w: session %s", ErrEnvironmentNotResolved, wt.SessionID)
	}
	if wt.TaskEnvironmentID != "" && wt.TaskEnvironmentID != envID {
		return fmt.Errorf(
			"%w: session %s moved from task environment %s to %s",
			models.ErrWorkspaceReuseUnsafe,
			wt.SessionID,
			wt.TaskEnvironmentID,
			envID,
		)
	}
	wt.TaskEnvironmentID = envID

	var taskID string
	if err := tx.QueryRowContext(ctx, s.db.Rebind(`
		SELECT task_id FROM task_environments WHERE id = ?`), envID).Scan(&taskID); err != nil {
		return fmt.Errorf("resolve worktree owner %s: %w", envID, err)
	}
	if err := s.checkTaskCleanupBarrierLocked(ctx, tx, taskID); err != nil {
		return err
	}
	if err := repositoryfence.EnsureRepositoryTx(ctx, tx, taskID, wt.RepositoryID); err != nil {
		return err
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, s.db, tx, envID); err != nil {
		return err
	}
	if err := s.checkWorktreePreparationAdmission(ctx, tx, wt); err != nil {
		return err
	}

	if err := checkCreateIdentity(ctx, tx, wt); err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, s.db.Rebind(`
		INSERT INTO task_environment_repos (
			id, task_environment_id, repository_id, branch_slug, workspace_relative_path,
			worktree_id, worktree_path, worktree_branch,
			worktree_branch_owner, worktree_integration_ref, worktree_recovery_head_sha,
			worktree_source_clone_path, worktree_source_common_dir,
			worktree_branch_compacted_at, position,
			error_message, status, created_at, updated_at, merged_at, deleted_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(task_environment_id, repository_id, branch_slug) DO UPDATE SET
			workspace_relative_path = CASE
				WHEN task_environment_repos.status = 'deleted' AND task_environment_repos.deleted_at IS NOT NULL
					AND excluded.status = 'active' AND excluded.deleted_at IS NULL
				THEN excluded.workspace_relative_path ELSE task_environment_repos.workspace_relative_path END,
			position = CASE
				WHEN task_environment_repos.status = 'deleted' AND task_environment_repos.deleted_at IS NOT NULL
					AND excluded.status = 'active' AND excluded.deleted_at IS NULL
				THEN excluded.position ELSE task_environment_repos.position END,
			worktree_id = excluded.worktree_id,
			worktree_path = excluded.worktree_path,
			worktree_branch = excluded.worktree_branch,
			worktree_branch_owner = excluded.worktree_branch_owner,
			worktree_integration_ref = excluded.worktree_integration_ref,
			worktree_recovery_head_sha = excluded.worktree_recovery_head_sha,
			worktree_source_clone_path = CASE WHEN excluded.worktree_source_clone_path <> '' THEN excluded.worktree_source_clone_path ELSE task_environment_repos.worktree_source_clone_path END,
			worktree_source_common_dir = CASE WHEN excluded.worktree_source_common_dir <> '' THEN excluded.worktree_source_common_dir ELSE task_environment_repos.worktree_source_common_dir END,
			worktree_branch_compacted_at = excluded.worktree_branch_compacted_at,
			status = excluded.status,
			updated_at = excluded.updated_at,
			merged_at = excluded.merged_at,
			deleted_at = excluded.deleted_at
	`), uuid.New().String(), envID, wt.RepositoryID, wt.BranchSlug, wt.WorkspaceRelativePath,
		wt.ID, wt.Path, wt.Branch, wt.BranchOwner, wt.IntegrationRef, wt.RecoveryHeadSHA,
		wt.SourceClonePath, wt.SourceCommonDir,
		wt.BranchCompactedAt, wt.Position,
		"", wt.Status,
		wt.CreatedAt, wt.UpdatedAt, wt.MergedAt, wt.DeletedAt)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) checkWorktreePreparationAdmission(ctx context.Context, tx *sqlx.Tx, wt *Worktree) error {
	var permitted bool
	err := tx.QueryRowContext(ctx, s.db.Rebind(`
		SELECT retired_at IS NULL AND (worktree_preparation_root IS NULL
		  OR (status = 'creating' AND COALESCE(materialization_session_id, '') = ?))
		FROM task_environments WHERE id = ?
	`), wt.SessionID, wt.TaskEnvironmentID).Scan(&permitted)
	if err != nil {
		return err
	}
	if !permitted {
		return fmt.Errorf("%w: %w", models.ErrWorkspaceReuseUnsafe, errWorktreePreparationRetained)
	}
	return nil
}

// CompareAndSwapWorktree atomically retargets the exact environment/repository
// row. A changed path, branch, or ownership tuple rejects the replacement.
func (s *SQLiteStore) CompareAndSwapWorktree(ctx context.Context, expected, replacement *Worktree) (bool, error) {
	if expected == nil || replacement == nil || expected.TaskEnvironmentID == "" || expected.RepositoryID == "" {
		return false, fmt.Errorf("invalid worktree compare-and-swap identity")
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := checkReplacementIdentity(ctx, tx, expected, replacement); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, s.db.Rebind(`
		UPDATE task_environment_repos
		SET worktree_id = ?, worktree_path = ?, worktree_branch = ?,
		    worktree_source_clone_path = ?, worktree_source_common_dir = ?, updated_at = ?
		WHERE task_environment_id = ? AND repository_id = ? AND branch_slug = ?
		  AND worktree_id = ? AND worktree_path = ? AND worktree_branch = ?
		  AND status = ? AND deleted_at IS NULL
	`), replacement.ID, replacement.Path, replacement.Branch,
		replacement.SourceClonePath, replacement.SourceCommonDir, replacement.UpdatedAt,
		expected.TaskEnvironmentID, expected.RepositoryID, expected.BranchSlug,
		expected.ID, expected.Path, expected.Branch, StatusActive)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return rows == 1, tx.Commit()
}

// CompareAndSwapWorktreeWithRecoveryClaim publishes a recovery replacement
// only while the environment owner, generation, and durable claim are still
// current. The claim validation and pointer update share one transaction.
func (s *SQLiteStore) CompareAndSwapWorktreeWithRecoveryClaim(
	ctx context.Context,
	expected, replacement *Worktree,
	claim *models.TaskEnvironmentRecoveryClaim,
) (bool, error) {
	if expected == nil || replacement == nil || claim == nil || expected.TaskEnvironmentID == "" || expected.RepositoryID == "" {
		return false, fmt.Errorf("invalid guarded worktree compare-and-swap identity")
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := recoveryclaim.ValidateTx(ctx, s.db, tx, claim); err != nil {
		return false, err
	}
	if err := checkReplacementIdentity(ctx, tx, expected, replacement); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, s.db.Rebind(`
		UPDATE task_environment_repos
		SET worktree_id = ?, worktree_path = ?, worktree_branch = ?,
		    worktree_source_clone_path = ?, worktree_source_common_dir = ?, updated_at = ?
		WHERE task_environment_id = ? AND repository_id = ? AND branch_slug = ?
		  AND worktree_id = ? AND worktree_path = ? AND worktree_branch = ?
		  AND status = ? AND deleted_at IS NULL
	`), replacement.ID, replacement.Path, replacement.Branch,
		replacement.SourceClonePath, replacement.SourceCommonDir, replacement.UpdatedAt,
		expected.TaskEnvironmentID, expected.RepositoryID, expected.BranchSlug,
		expected.ID, expected.Path, expected.Branch, StatusActive)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return rows == 1, nil
}

// checkTaskCleanupBarrierLocked rejects the persistence when a task lifecycle
// cleanup barrier is active for the owning task. PostgreSQL serializes through
// a row lock on the task; SQLite's single-writer transaction is the lock.
func (s *SQLiteStore) checkTaskCleanupBarrierLocked(ctx context.Context, tx *sqlx.Tx, taskID string) error {
	if dialect.IsPostgres(s.db.DriverName()) {
		var lockedTaskID string
		if err := tx.QueryRowContext(ctx, s.db.Rebind(
			`SELECT id FROM tasks WHERE id = ? FOR UPDATE`,
		), taskID).Scan(&lockedTaskID); err != nil {
			return fmt.Errorf("lock task for creation barrier: %w", err)
		}
	}
	var active bool
	if err := tx.QueryRowContext(ctx, s.db.Rebind(`
		SELECT EXISTS (
			SELECT 1 FROM task_resource_cleanup_jobs
			WHERE task_id = ? AND state IN (?, ?, ?, ?, ?)
		)
	`), taskID,
		models.TaskResourceCleanupStatePrepared,
		models.TaskResourceCleanupStatePending,
		models.TaskResourceCleanupStateRunning,
		models.TaskResourceCleanupStateRetryWait,
		models.TaskResourceCleanupStateWaitingForClean,
	).Scan(&active); err != nil {
		return fmt.Errorf("check task cleanup barrier: %w", err)
	}
	if active {
		return fmt.Errorf("%w: %s", ErrTaskCleanupInProgress, taskID)
	}
	return nil
}

// GetWorktreeByID retrieves a worktree by its unique ID.
func (s *SQLiteStore) GetWorktreeByID(ctx context.Context, id string) (*Worktree, error) {
	row := s.ro.QueryRowContext(ctx, s.ro.Rebind(`
		SELECT `+worktreeSelectCols+`
		FROM task_environment_repos ter
		INNER JOIN task_environments te ON ter.task_environment_id = te.id
		LEFT JOIN task_sessions s ON s.task_environment_id = ter.task_environment_id
		LEFT JOIN repositories r ON ter.repository_id = r.id
		WHERE ter.worktree_id = ?
        ORDER BY CASE WHEN ter.deleted_at IS NULL AND ter.status <> 'deleted' THEN 0 ELSE 1 END
		LIMIT 1
	`), id)
	return scanWorktreeRow(row)
}

// ReadRecoverySelectionSnapshot reads the selected session, environment, and
// complete active repository inventory in one statement snapshot. An absent
// prospective session retains the expected task identity, which can differ
// from the environment owner for an inherited workspace.
func (s *SQLiteStore) ReadRecoverySelectionSnapshot(
	ctx context.Context,
	expected models.WorkspaceRecoverySelectionSnapshot,
) (models.WorkspaceRecoverySelectionSnapshot, error) {
	rows, err := s.ro.QueryContext(ctx, s.ro.Rebind(`
		SELECT
			COALESCE(s.task_id, ?), COALESCE(s.id, ?),
			CASE WHEN s.id IS NULL THEN ? ELSE COALESCE(s.task_environment_id, '') END,
			CASE WHEN s.id IS NULL THEN 0 ELSE 1 END,
			te.id, te.task_id, te.ownership_generation,
			COALESCE(te.executor_type, ''), COALESCE(te.executor_id, ''),
			COALESCE(te.executor_profile_id, ''), COALESCE(te.status, ''),
			COALESCE(te.task_dir_name, ''), COALESCE(te.workspace_path, ''),
			COALESCE(ter.id, ''), COALESCE(ter.repository_id, ''),
			COALESCE(ter.branch_slug, ''), COALESCE(ter.worktree_id, ''),
			COALESCE(ter.worktree_path, ''), COALESCE(ter.worktree_branch, ''),
			COALESCE(ter.worktree_branch_owner, 'unknown'),
			COALESCE(ter.worktree_integration_ref, ''),
			COALESCE(ter.worktree_recovery_head_sha, ''),
			COALESCE(ter.worktree_source_clone_path, ''),
			COALESCE(ter.worktree_source_common_dir, ''),
			COALESCE(ter.position, 0), COALESCE(ter.status, ''),
			CASE WHEN r.id IS NULL THEN 0 ELSE 1 END,
			CASE WHEN r.deleted_at IS NULL THEN 0 ELSE 1 END,
			COALESCE(r.workspace_id, ''), COALESCE(r.name, ''), COALESCE(r.source_type, ''),
			COALESCE(r.local_path, ''), COALESCE(r.provider, ''),
			COALESCE(r.provider_repo_id, ''), COALESCE(r.provider_host, ''),
			COALESCE(r.provider_scope, ''), COALESCE(r.provider_owner, ''),
			COALESCE(r.provider_name, ''), COALESCE(r.remote_url, ''),
            `+physicalClaimCount+`
		FROM task_environments te
		LEFT JOIN task_sessions s ON s.id = ?
		LEFT JOIN task_environment_repos ter
			ON ter.task_environment_id = te.id AND (COALESCE(ter.status, '') = '' OR ter.status = ?) AND ter.deleted_at IS NULL
		LEFT JOIN repositories r ON r.id = ter.repository_id
		WHERE te.id = ?
		ORDER BY COALESCE(ter.id, '')
	`), expected.TaskID, expected.SessionID, expected.SessionTaskEnvironmentID, expected.SessionID, StatusActive, expected.TaskEnvironmentID)
	if err != nil {
		return models.WorkspaceRecoverySelectionSnapshot{}, err
	}
	defer func() { _ = rows.Close() }()
	return readRecoverySelectionSnapshotRows(rows)
}

func readRecoverySelectionSnapshotRows(rows *sql.Rows) (models.WorkspaceRecoverySelectionSnapshot, error) {
	var snapshot models.WorkspaceRecoverySelectionSnapshot
	var found bool
	for rows.Next() {
		found = true
		var slotID string
		var sessionPersisted, repositoryPresent, repositoryDeleted, claimCount int
		var slot models.WorkspaceRecoveryInventorySlot
		if err := rows.Scan(
			&snapshot.TaskID, &snapshot.SessionID, &snapshot.SessionTaskEnvironmentID,
			&sessionPersisted,
			&snapshot.TaskEnvironmentID, &snapshot.EnvironmentOwnerTaskID, &snapshot.OwnershipGeneration,
			&snapshot.ExecutorType, &snapshot.ExecutorID, &snapshot.ExecutorProfileID,
			&snapshot.EnvironmentStatus, &snapshot.TaskDirName, &snapshot.WorkspacePath,
			&slotID, &slot.RepositoryID, &slot.BranchSlug, &slot.WorktreeID,
			&slot.WorktreePath, &slot.WorktreeBranch, &slot.WorktreeBranchOwner,
			&slot.WorktreeIntegrationRef, &slot.WorktreeRecoveryHeadSHA,
			&slot.WorktreeSourceClonePath, &slot.WorktreeSourceCommonDir,
			&slot.Position, &slot.Status, &repositoryPresent, &repositoryDeleted,
			&slot.RepositoryWorkspaceID, &slot.RepositoryName, &slot.RepositorySourceType, &slot.RepositoryLocalPath,
			&slot.RepositoryProvider, &slot.RepositoryProviderRepoID, &slot.RepositoryProviderHost,
			&slot.RepositoryProviderScope, &slot.RepositoryProviderOwner,
			&slot.RepositoryProviderName, &slot.RepositoryRemoteURL, &claimCount,
		); err != nil {
			return models.WorkspaceRecoverySelectionSnapshot{}, err
		}
		if claimCount > 1 {
			return models.WorkspaceRecoverySelectionSnapshot{}, &models.WorktreeIdentityAmbiguousError{WorktreeID: slot.WorktreeID}
		}
		snapshot.SessionPersisted = sessionPersisted == 1
		if slotID != "" {
			slot.EnvironmentRepoID = slotID
			if slot.Status == "" {
				slot.Status = StatusActive
			}
			slot.RepositoryPresent = repositoryPresent == 1
			slot.RepositoryDeleted = repositoryDeleted == 1
			snapshot.Slots = append(snapshot.Slots, slot)
		}
	}
	if err := rows.Err(); err != nil {
		return models.WorkspaceRecoverySelectionSnapshot{}, err
	}
	if !found {
		return models.WorkspaceRecoverySelectionSnapshot{}, fmt.Errorf("selected environment not found")
	}
	return snapshot.Canonical(), nil
}

// GetWorktreeBySessionID retrieves the worktree by session ID.
func (s *SQLiteStore) GetWorktreeBySessionID(ctx context.Context, sessionID string) (*Worktree, error) {
	row := s.ro.QueryRowContext(ctx, s.ro.Rebind(`
		SELECT `+worktreeSelectCols+`
		FROM task_environment_repos ter
		INNER JOIN task_environments te ON ter.task_environment_id = te.id
		INNER JOIN task_sessions s ON s.task_environment_id = ter.task_environment_id
		LEFT JOIN repositories r ON ter.repository_id = r.id
		WHERE s.id = ? AND ter.status = ?
		  AND ter.deleted_at IS NULL
		  AND COALESCE(ter.worktree_id, '') <> ''
		ORDER BY ter.position ASC, ter.created_at ASC
		LIMIT 1
	`), sessionID, StatusActive)
	return scanWorktreeRow(row)
}

// GetWorktreeByTaskID retrieves the most recent active worktree by task ID.
// Since multiple worktrees can exist per task, this returns the most recently created active one.
func (s *SQLiteStore) GetWorktreeByTaskID(ctx context.Context, taskID string) (*Worktree, error) {
	row := s.ro.QueryRowContext(ctx, s.ro.Rebind(`
		SELECT `+worktreeSelectCols+`
		FROM task_environment_repos ter
		INNER JOIN task_environments te ON ter.task_environment_id = te.id
		LEFT JOIN task_sessions s ON s.task_environment_id = ter.task_environment_id
		LEFT JOIN repositories r ON ter.repository_id = r.id
		WHERE te.task_id = ? AND ter.status = ?
		  AND ter.deleted_at IS NULL
		  AND COALESCE(ter.worktree_id, '') <> ''
		ORDER BY ter.created_at DESC LIMIT 1
	`), taskID, StatusActive)
	return scanWorktreeRow(row)
}

// GetWorktreesByTaskID retrieves all worktrees for a task.
func (s *SQLiteStore) GetWorktreesByTaskID(ctx context.Context, taskID string) ([]*Worktree, error) {
	rows, err := s.ro.QueryContext(ctx, s.ro.Rebind(`
		SELECT `+worktreeSelectCols+`
		FROM task_environment_repos ter
		INNER JOIN task_environments te ON ter.task_environment_id = te.id
		LEFT JOIN task_sessions s
		  ON s.task_environment_id = ter.task_environment_id
		 AND s.task_id = te.task_id
		LEFT JOIN repositories r ON ter.repository_id = r.id
		WHERE te.task_id = ?
		  AND ter.deleted_at IS NULL
		  AND ter.status <> ?
		  AND COALESCE(ter.worktree_id, '') <> ''
		ORDER BY ter.created_at DESC
	`), taskID, StatusDeleted)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	return s.scanWorktrees(rows)
}

// GetWorktreesByRepositoryID retrieves all worktrees for a repository.
func (s *SQLiteStore) GetWorktreesByRepositoryID(ctx context.Context, repoID string) ([]*Worktree, error) {
	rows, err := s.ro.QueryContext(ctx, s.ro.Rebind(`
		SELECT `+worktreeSelectCols+`
		FROM task_environment_repos ter
		INNER JOIN task_environments te ON ter.task_environment_id = te.id
		LEFT JOIN task_sessions s ON s.task_environment_id = ter.task_environment_id
		LEFT JOIN repositories r ON ter.repository_id = r.id
		WHERE ter.repository_id = ?
		  AND ter.deleted_at IS NULL
		  AND ter.status <> ?
		  AND COALESCE(ter.worktree_id, '') <> ''
	`), repoID, StatusDeleted)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	return s.scanWorktrees(rows)
}

// UpdateWorktree updates an existing worktree record.
func (s *SQLiteStore) UpdateWorktree(ctx context.Context, wt *Worktree) error {
	if wt == nil || wt.ID == "" {
		return fmt.Errorf("worktree is required")
	}
	wt.UpdatedAt = time.Now().UTC()
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	slot, err := s.lockRecoveryWorktreeSlot(ctx, tx, wt.ID)
	if err != nil {
		return err
	}
	if slot == nil {
		return fmt.Errorf("%w: %s", ErrWorktreeNotFound, wt.ID)
	}
	environmentID := slot.EnvironmentID

	if wt.TaskEnvironmentID != "" && wt.TaskEnvironmentID != environmentID {
		return fmt.Errorf("%w: %s", ErrWorktreeNotFound, wt.ID)
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, s.db, tx, environmentID); err != nil {
		return err
	}

	query := `
		UPDATE task_environment_repos SET
			worktree_path = ?, worktree_branch = ?,
			worktree_branch_owner = ?, worktree_integration_ref = ?, worktree_recovery_head_sha = ?,
			worktree_branch_compacted_at = ?,
			status = ?, updated_at = ?, merged_at = ?, deleted_at = ?
		WHERE id = ?
	`
	args := []interface{}{
		wt.Path,
		wt.Branch,
		wt.BranchOwner,
		wt.IntegrationRef,
		wt.RecoveryHeadSHA,
		wt.BranchCompactedAt,
		wt.Status,
		wt.UpdatedAt,
		wt.MergedAt,
		wt.DeletedAt,
		slot.ID,
	}
	if wt.TaskEnvironmentID != "" {
		query += " AND task_environment_id = ?"
		args = append(args, wt.TaskEnvironmentID)
	}

	result, err := tx.ExecContext(ctx, s.db.Rebind(query), args...)
	if err != nil {
		return err
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("%w: %s", ErrWorktreeNotFound, wt.ID)
	}
	return tx.Commit()
}

// DeleteWorktree removes a worktree record.
func (s *SQLiteStore) DeleteWorktree(ctx context.Context, id string) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	slot, err := s.lockRecoveryWorktreeSlot(ctx, tx, id)
	if err != nil {
		return err
	}
	if slot == nil {
		return fmt.Errorf("%w: %s", ErrWorktreeNotFound, id)
	}
	environmentID := slot.EnvironmentID

	if err := recoveryclaim.EnsureAvailableTx(ctx, s.db, tx, environmentID); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, s.db.Rebind(`DELETE FROM task_environment_repos WHERE id = ?`), slot.ID)
	if err != nil {
		return err
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("worktree not found: %s", id)
	}
	return tx.Commit()
}

// ListActiveWorktrees returns all worktrees with status 'active'.
func (s *SQLiteStore) ListActiveWorktrees(ctx context.Context) ([]*Worktree, error) {
	rows, err := s.ro.QueryContext(ctx, s.ro.Rebind(`
		SELECT `+worktreeSelectCols+`
		FROM task_environment_repos ter
		INNER JOIN task_environments te ON ter.task_environment_id = te.id
		LEFT JOIN task_sessions s ON s.task_environment_id = ter.task_environment_id
		LEFT JOIN repositories r ON ter.repository_id = r.id
		WHERE ter.status = ? AND ter.deleted_at IS NULL
		  AND COALESCE(ter.worktree_id, '') <> ''
	`), StatusActive)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	return s.scanWorktrees(rows)
}

// ListActiveWorktreePaths returns the worktree_path of every active,
// non-deleted environment-repository row that has a non-empty path.
func (s *SQLiteStore) ListActiveWorktreePaths(ctx context.Context) ([]string, error) {
	rows, err := s.ro.QueryContext(ctx, s.ro.Rebind(`
		SELECT worktree_path
		FROM task_environment_repos
		WHERE status = ?
		  AND deleted_at IS NULL
		  AND worktree_path <> ''
		  AND COALESCE(worktree_id, '') <> ''
	`), StatusActive)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var paths []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	return paths, rows.Err()
}

// CountActiveWorktreeReferences counts non-deleted session associations from
// OTHER tasks for the environment that owns the worktree. The worktree is
// task-owned: sessions of the owning task (which share the environment) never
// count against cleanup, while a borrower task's session protects the
// workspace until ownership transfers or the borrower can no longer use it.
// A borrower stops holding the workspace only once its task is archived, its
// session reached a terminal state, and no runtime row remains; every other
// borrower session still counts, including one whose task row cannot be joined.
func (s *SQLiteStore) CountActiveWorktreeReferences(
	ctx context.Context,
	worktreeID string,
	excludeSessionIDs []string,
) (int, error) {
	query := `
		SELECT COUNT(*)
		FROM task_sessions s
		INNER JOIN task_environment_repos ter
			ON ter.task_environment_id = s.task_environment_id
		INNER JOIN task_environments te
			ON te.id = ter.task_environment_id
		LEFT JOIN tasks bt
			ON bt.id = s.task_id
		WHERE ter.worktree_id = ?
		  AND ter.status <> ?
		  AND ter.deleted_at IS NULL
		  AND te.task_id != s.task_id
		  AND NOT (
			bt.archived_at IS NOT NULL
			AND s.state IN (?, ?, ?)
			AND NOT EXISTS (
				SELECT 1 FROM executors_running er WHERE er.session_id = s.id
			)
		  )
	`
	args := []interface{}{
		worktreeID,
		StatusDeleted,
		string(models.TaskSessionStateCompleted),
		string(models.TaskSessionStateFailed),
		string(models.TaskSessionStateCancelled),
	}
	if len(excludeSessionIDs) > 0 {
		query += ` AND s.id NOT IN (?)`
		args = append(args, excludeSessionIDs)
	}
	query, args, err := sqlx.In(query, args...)
	if err != nil {
		return 0, err
	}
	var count int
	err = s.ro.QueryRowContext(ctx, s.ro.Rebind(query), args...).Scan(&count)
	return count, err
}

func (s *SQLiteStore) CountWorktreeBranchOwners(
	ctx context.Context, repositoryPath, branch string,
) (int, error) {
	// Count every durable claimant, including soft-deleted rows. A deleted row
	// may still retain the local ref, so ambiguity must fail closed.
	var count int
	err := s.ro.QueryRowContext(ctx, s.ro.Rebind(`
		SELECT COUNT(*)
		FROM task_environment_repos ter
		LEFT JOIN repositories r ON r.id = ter.repository_id
		WHERE (r.local_path = ? OR (r.local_path IS NULL AND NOT EXISTS (
			SELECT 1 FROM repositories r2 WHERE r2.local_path = ? AND r2.local_path <> ''
		))) AND ter.worktree_branch = ?
		  AND COALESCE(worktree_id, '') <> ''
	`), repositoryPath, repositoryPath, branch).Scan(&count)
	return count, err
}

func (s *SQLiteStore) PersistBranchRecoveryHead(
	ctx context.Context, worktreeID, expected, recoveryHead string,
) (bool, error) {
	result, err := s.execWorktreeSlot(ctx, worktreeID, `
		UPDATE task_environment_repos
		SET worktree_recovery_head_sha = ?, updated_at = ?
		WHERE worktree_id = ?
		  AND (COALESCE(worktree_recovery_head_sha, '') = ? OR worktree_recovery_head_sha = ?)
	`, recoveryHead, time.Now().UTC(), worktreeID, expected, recoveryHead)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}

func (s *SQLiteStore) PersistBranchCompactionComplete(
	ctx context.Context, worktreeID, expectedRecoveryHead string,
) (bool, error) {
	now := time.Now().UTC()
	result, err := s.execWorktreeSlot(ctx, worktreeID, `
		UPDATE task_environment_repos
		SET worktree_branch_compacted_at = ?, updated_at = ?
		WHERE worktree_id = ?
		  AND worktree_recovery_head_sha = ?
		  AND worktree_branch_compacted_at IS NULL
	`, now, now, worktreeID, expectedRecoveryHead)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}

// PersistBranchRecoveryRestored clears the exact recovery state after the local
// branch is confirmed at its recorded head and the recovery ref is removed.
// It also finalizes an interrupted compaction that never recorded completion.
func (s *SQLiteStore) PersistBranchRecoveryRestored(
	ctx context.Context, worktreeID, expectedRecoveryHead string,
) (bool, error) {
	result, err := s.execWorktreeSlot(ctx, worktreeID, `
		UPDATE task_environment_repos
		SET worktree_recovery_head_sha = '', worktree_branch_compacted_at = NULL, updated_at = ?
		WHERE worktree_id = ?
		  AND worktree_recovery_head_sha = ?
	`, time.Now().UTC(), worktreeID, expectedRecoveryHead)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}

func (s *SQLiteStore) ListArchivedBranchCandidates(
	ctx context.Context, limit int,
) ([]*Worktree, error) {
	rows, err := s.ro.QueryContext(ctx, s.ro.Rebind(`
		SELECT `+worktreeSelectCols+`
		FROM task_environment_repos ter
		INNER JOIN task_environments te ON ter.task_environment_id = te.id
		INNER JOIN tasks t ON te.task_id = t.id
		LEFT JOIN task_sessions s ON s.task_environment_id = ter.task_environment_id
		LEFT JOIN repositories r ON ter.repository_id = r.id
		WHERE t.archived_at IS NOT NULL
          AND NOT EXISTS (SELECT 1 FROM task_environment_repos live_claim
            WHERE live_claim.worktree_id=ter.worktree_id AND live_claim.deleted_at IS NULL AND live_claim.status <> 'deleted')
		  AND ter.status = ?
		  AND ter.deleted_at IS NOT NULL
		  AND ter.worktree_branch_owner = ?
		  AND ter.worktree_branch_compacted_at IS NULL
		  AND COALESCE(ter.worktree_id, '') <> ''
		  AND NOT EXISTS (
			SELECT 1 FROM task_sessions active_session
			WHERE active_session.task_id = t.id
			  AND active_session.state IN (?, ?, ?, ?)
		  )
		ORDER BY ter.updated_at ASC, ter.worktree_id ASC
		LIMIT ?
	`), StatusDeleted, BranchOwnerManaged,
		models.TaskSessionStateCreated, models.TaskSessionStateStarting,
		models.TaskSessionStateRunning, models.TaskSessionStateWaitingForInput,
		limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return s.scanWorktrees(rows)
}

func (s *SQLiteStore) IsArchivedBranchCandidate(ctx context.Context, worktreeID string) (bool, error) {
	owner, err := s.GetWorktreeByID(ctx, worktreeID)
	if err != nil {
		return false, err
	}
	if owner == nil || owner.DeletedAt == nil || owner.Status != StatusDeleted {
		return false, nil
	}

	var eligible bool
	err = s.ro.QueryRowContext(ctx, s.ro.Rebind(`
		SELECT EXISTS (
			SELECT 1
			FROM task_environment_repos ter
			INNER JOIN task_environments te ON ter.task_environment_id = te.id
			INNER JOIN tasks t ON te.task_id = t.id
			WHERE ter.worktree_id = ?
			  AND t.archived_at IS NOT NULL
			  AND ter.status = ?
			  AND ter.deleted_at IS NOT NULL
			  AND ter.worktree_branch_owner = ?
			  AND ter.worktree_branch_compacted_at IS NULL
			  AND NOT EXISTS (
				SELECT 1 FROM task_sessions active_session
				WHERE active_session.task_id = t.id
				  AND active_session.state IN (?, ?, ?, ?)
			  )
		)
	`), worktreeID, StatusDeleted, BranchOwnerManaged,
		models.TaskSessionStateCreated, models.TaskSessionStateStarting,
		models.TaskSessionStateRunning, models.TaskSessionStateWaitingForInput).Scan(&eligible)
	return eligible, err
}

func (s *SQLiteStore) PersistArchivedBranchRecoveryHead(
	ctx context.Context, worktreeID, expected, recoveryHead string,
) (bool, error) {
	result, err := s.execWorktreeSlot(ctx, worktreeID, `
		UPDATE task_environment_repos
		SET worktree_recovery_head_sha = ?, updated_at = ?
		WHERE worktree_id = ?
		  AND status = ?
		  AND deleted_at IS NOT NULL
		  AND worktree_branch_owner = ?
		  AND worktree_branch_compacted_at IS NULL
		  AND (COALESCE(worktree_recovery_head_sha, '') = ? OR worktree_recovery_head_sha = ?)
		  AND EXISTS (
			SELECT 1
			FROM task_environments te
			INNER JOIN tasks t ON te.task_id = t.id
			WHERE te.id = task_environment_repos.task_environment_id
			  AND t.archived_at IS NOT NULL
			  AND NOT EXISTS (
				SELECT 1 FROM task_sessions active_session
				WHERE active_session.task_id = t.id
				  AND active_session.state IN (?, ?, ?, ?)
			  )
		  )
	`, recoveryHead, time.Now().UTC(), worktreeID, StatusDeleted, BranchOwnerManaged,
		expected, recoveryHead,
		models.TaskSessionStateCreated, models.TaskSessionStateStarting,
		models.TaskSessionStateRunning, models.TaskSessionStateWaitingForInput)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}

func (s *SQLiteStore) PersistArchivedBranchCompactionComplete(
	ctx context.Context, worktreeID, expectedRecoveryHead string,
) (bool, error) {
	now := time.Now().UTC()
	result, err := s.execWorktreeSlot(ctx, worktreeID, `
		UPDATE task_environment_repos
		SET worktree_branch_compacted_at = ?, updated_at = ?
		WHERE worktree_id = ?
		  AND status = ?
		  AND deleted_at IS NOT NULL
		  AND worktree_branch_owner = ?
		  AND worktree_recovery_head_sha = ?
		  AND worktree_branch_compacted_at IS NULL
		  AND EXISTS (
			SELECT 1
			FROM task_environments te
			INNER JOIN tasks t ON te.task_id = t.id
			WHERE te.id = task_environment_repos.task_environment_id
			  AND t.archived_at IS NOT NULL
			  AND NOT EXISTS (
				SELECT 1 FROM task_sessions active_session
				WHERE active_session.task_id = t.id
				  AND active_session.state IN (?, ?, ?, ?)
			  )
		  )
	`, now, now, worktreeID, StatusDeleted, BranchOwnerManaged, expectedRecoveryHead,
		models.TaskSessionStateCreated, models.TaskSessionStateStarting,
		models.TaskSessionStateRunning, models.TaskSessionStateWaitingForInput)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}

func (s *SQLiteStore) TouchArchivedBranchCandidate(ctx context.Context, worktreeID string) error {
	_, err := s.execWorktreeSlot(ctx, worktreeID, `
		UPDATE task_environment_repos
		SET updated_at = ?
		WHERE worktree_id = ?
	`, time.Now().UTC(), worktreeID)
	return err
}

// scanWorktrees is a helper to scan multiple worktree rows. Task-keyed and
// repository-keyed queries LEFT JOIN sessions (a worktree belongs to the task
// environment, and a task may have zero or many sessions), so rows are
// deduplicated by worktree identity.
func (s *SQLiteStore) scanWorktrees(rows *sql.Rows) ([]*Worktree, error) {
	var result []*Worktree
	seen := make(map[string]bool)
	for rows.Next() {
		wt, err := scanWorktreeRow(rows)
		if err != nil {
			return nil, err
		}

		if seen[wt.ID] {
			continue
		}
		seen[wt.ID] = true
		result = append(result, wt)
	}
	return result, rows.Err()
}

// GetWorktreesBySessionID returns all active worktrees for the session.
// Implements MultiRepoStore.
func (s *SQLiteStore) GetWorktreesBySessionID(ctx context.Context, sessionID string) ([]*Worktree, error) {
	rows, err := s.ro.QueryContext(ctx, s.ro.Rebind(`
		SELECT `+worktreeSelectCols+`
		FROM task_environment_repos ter
		INNER JOIN task_environments te ON ter.task_environment_id = te.id
		INNER JOIN task_sessions s ON s.task_environment_id = ter.task_environment_id
		LEFT JOIN repositories r ON ter.repository_id = r.id
		WHERE s.id = ? AND ter.status = ?
		  AND ter.deleted_at IS NULL
		  AND COALESCE(ter.worktree_id, '') <> ''
		ORDER BY ter.position ASC, ter.created_at ASC
	`), sessionID, StatusActive)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	return s.scanWorktrees(rows)
}

// GetWorktreeBySessionAndRepository returns the active worktree for the
// given (session, repository, branchSlug) triple, or nil if none exists.
// branchSlug scopes the lookup so multi-branch tasks (same repo, multiple
// branches) don't collapse — an empty slug matches the legacy
// single-branch persistence shape, so single-branch callers remain
// unchanged. Implements MultiRepoStore.
func (s *SQLiteStore) GetWorktreeBySessionAndRepository(ctx context.Context, sessionID, repositoryID, branchSlug string) (*Worktree, error) {
	row := s.ro.QueryRowContext(ctx, s.ro.Rebind(`
		SELECT `+worktreeSelectCols+`
		FROM task_environment_repos ter
		INNER JOIN task_environments te ON ter.task_environment_id = te.id
		INNER JOIN task_sessions s ON s.task_environment_id = ter.task_environment_id
		LEFT JOIN repositories r ON ter.repository_id = r.id
		WHERE s.id = ? AND ter.repository_id = ?
		  AND COALESCE(ter.branch_slug, '') = ?
		  AND ter.status = ?
		  AND ter.deleted_at IS NULL
		  AND COALESCE(ter.worktree_id, '') <> ''
		LIMIT 1
	`), sessionID, repositoryID, branchSlug, StatusActive)
	return scanWorktreeRow(row)
}

// Ensure SQLiteStore implements both Store and MultiRepoStore.
var (
	_ Store                          = (*SQLiteStore)(nil)
	_ MultiRepoStore                 = (*SQLiteStore)(nil)
	_ BranchMetadataStore            = (*SQLiteStore)(nil)
	_ ArchivedBranchMaintenanceStore = (*SQLiteStore)(nil)
)
