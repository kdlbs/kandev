package sqlite

import (
	"context"
	"strings"
)

// CompareAndSetSSHCloneBranchIdentity changes only an inventory-only SSH
// clone slot whose recorded identity still matches the remote inspection.
func (r *Repository) CompareAndSetSSHCloneBranchIdentity(
	ctx context.Context,
	environmentID, environmentRepoID, repositoryID, workspaceRelativePath, expectedBranchSlug, branchSlug string,
) (bool, error) {
	if strings.TrimSpace(environmentID) == "" || strings.TrimSpace(environmentRepoID) == "" ||
		strings.TrimSpace(repositoryID) == "" || strings.TrimSpace(expectedBranchSlug) == "" ||
		strings.TrimSpace(branchSlug) == "" || expectedBranchSlug == branchSlug {
		return false, nil
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_environment_repos
		SET branch_slug = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ? AND task_environment_id = ? AND repository_id = ?
		  AND COALESCE(workspace_relative_path, '') = ? AND branch_slug = ?
		  AND status = 'active' AND deleted_at IS NULL
		  AND worktree_origin = 'kandev'
		  AND COALESCE(worktree_id, '') = '' AND COALESCE(worktree_path, '') = ''
	`), branchSlug, environmentRepoID, environmentID, repositoryID, workspaceRelativePath, expectedBranchSlug)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected == 1, nil
}
