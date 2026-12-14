package sqlite

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/recoveryclaim"
)

const worktreePreparationRootUniqueIndexSQL = `
		CREATE UNIQUE INDEX IF NOT EXISTS uniq_task_environments_worktree_preparation_root
		ON task_environments (LOWER(worktree_preparation_root))
		WHERE worktree_preparation_root IS NOT NULL`

func (r *Repository) ReserveWorktreePreparationRoot(
	ctx context.Context, expected *models.TaskEnvironment, sessionID, dirName, root string,
) error {
	if expected == nil || sessionID == "" || expected.MaterializationSessionID != sessionID ||
		!filepath.IsAbs(root) || filepath.Clean(root) != root || dirName == "" || filepath.Base(root) != dirName {
		return models.ErrWorkspaceReuseUnsafe
	}
	return r.withWorktreePreparationClaim(ctx, expected, func(tx *sqlx.Tx) error {
		result, err := tx.ExecContext(ctx, r.db.Rebind(`
			UPDATE task_environments SET worktree_preparation_root = ?, task_dir_name = ?
			WHERE id = ? AND (COALESCE(task_dir_name, '') = '' OR task_dir_name = ?)
			  AND (COALESCE(worktree_preparation_root, '') = '' OR worktree_preparation_root = ?)
			  AND NOT EXISTS (SELECT 1 FROM task_environments other
			    WHERE other.id <> task_environments.id AND LOWER(other.worktree_preparation_root) = LOWER(?))
		`), root, dirName, expected.ID, dirName, root, root)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return fmt.Errorf("%w: preparation root conflicts with saved allocation", models.ErrWorkspaceReuseUnsafe)
		}
		return nil
	})
}

func (r *Repository) ClearWorktreePreparationRoot(ctx context.Context, expected *models.TaskEnvironment, root string) error {
	if expected == nil || root == "" {
		return models.ErrWorkspaceReuseUnsafe
	}
	return r.withWorktreePreparationClaim(ctx, expected, func(tx *sqlx.Tx) error {
		_, err := tx.ExecContext(ctx, r.db.Rebind(`
			UPDATE task_environments SET worktree_preparation_root = NULL
			WHERE id = ? AND worktree_preparation_root = ?
		`), expected.ID, root)
		return err
	})
}

func (r *Repository) withWorktreePreparationClaim(
	ctx context.Context, expected *models.TaskEnvironment, update func(*sqlx.Tx) error,
) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.taskCleanupBarrierLocked(ctx, tx, expected.TaskID); err != nil {
		return err
	}
	if err := r.lockTaskEnvironmentMaterializationTx(ctx, tx, expected.ID); err != nil {
		return err
	}
	if err := recoveryclaim.EnsureAvailableTx(ctx, r.db, tx, expected.ID); err != nil {
		return err
	}
	current, err := r.replacementEnvironmentIdentityTx(ctx, tx, expected.ID)
	if err != nil {
		return err
	}
	if current.IsRetired() || current.TaskID != expected.TaskID || current.OwnershipGeneration != expected.OwnershipGeneration ||
		current.Status != models.TaskEnvironmentStatusCreating || current.ExecutorType != string(models.ExecutorTypeWorktree) ||
		current.MaterializationSessionID == "" || current.MaterializationSessionID != expected.MaterializationSessionID ||
		!current.UpdatedAt.Equal(expected.UpdatedAt) {
		return fmt.Errorf("%w: worktree materialization claim changed", models.ErrWorkspaceReuseUnsafe)
	}
	if err := update(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) validateWorktreePreparationPublication(
	ctx context.Context, tx *sqlx.Tx, env *models.TaskEnvironment, repos []*models.TaskEnvironmentRepo, sessionID string,
) error {
	current, err := r.replacementEnvironmentIdentityTx(ctx, tx, env.ID)
	if err != nil {
		return err
	}
	root := current.WorktreePreparationRoot
	if root == "" {
		return nil
	}
	if current.IsRetired() || current.TaskID != env.TaskID || current.OwnershipGeneration != env.OwnershipGeneration ||
		current.MaterializationSessionID != sessionID || !containedWorktreePreparationPath(root, env.WorkspacePath) {
		return fmt.Errorf("%w: workspace publication does not match the reserved preparation root", models.ErrWorkspaceReuseUnsafe)
	}
	for _, repo := range repos {
		if repo == nil || !containedWorktreePreparationPath(root, repo.WorktreePath) {
			return fmt.Errorf("%w: checkout is outside the reserved preparation root", models.ErrWorkspaceReuseUnsafe)
		}
	}
	return nil
}

func containedWorktreePreparationPath(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(relative)
}
