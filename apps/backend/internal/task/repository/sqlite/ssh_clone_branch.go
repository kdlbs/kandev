package sqlite

import (
	"context"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

// SeedSSHCloneBranch fills a single inventory-only slot from a live Git
// observation. A switch, relaunch or slot edit invalidates the observation.
func (r *Repository) SeedSSHCloneBranch(ctx context.Context, session *models.TaskSession, branch string) (bool, error) {
	if session == nil || len(session.Worktrees) != 1 || session.Worktrees[0] == nil || session.AgentExecutionID == "" || branch == "" {
		return false, nil
	}
	row := session.Worktrees[0]
	if row.TaskEnvironmentID != session.TaskEnvironmentID || row.WorktreeBranch != "" {
		return false, nil
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.ensureTaskSessionEnvironmentAvailableTx(ctx, tx, session.ID, ""); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
 UPDATE task_environment_repos SET worktree_branch=?, updated_at=?
 WHERE id=? AND task_environment_id=? AND repository_id=? AND updated_at=?
   AND status='active' AND deleted_at IS NULL AND worktree_origin='kandev'
   AND COALESCE(worktree_id,'')='' AND COALESCE(worktree_path,'')='' AND COALESCE(worktree_branch,'')=''
   AND (SELECT COUNT(*) FROM task_environment_repos WHERE task_environment_id=? AND status='active' AND deleted_at IS NULL)=1
   AND (SELECT COUNT(*) FROM task_repositories WHERE task_id=?)=1
   AND EXISTS (
     SELECT 1 FROM task_sessions s
     JOIN task_environments e ON e.id=s.task_environment_id AND e.task_id=s.task_id
     JOIN executors_running x ON x.session_id=s.id AND x.task_id=s.task_id
     JOIN task_repositories tr ON tr.task_id=s.task_id
     WHERE s.id=? AND s.task_id=? AND e.id=? AND tr.repository_id=?
       AND e.executor_type='ssh' AND e.status='ready' AND e.retired_at IS NULL
       AND x.agent_execution_id=? AND x.runtime='ssh' AND x.status IN ('starting','running','ready','prepared')
   )`), branch, time.Now().UTC(), row.ID, row.TaskEnvironmentID, row.RepositoryID, row.UpdatedAt,
		row.TaskEnvironmentID, session.TaskID, session.ID, session.TaskID, row.TaskEnvironmentID, row.RepositoryID, session.AgentExecutionID)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		return false, err
	}
	return true, tx.Commit()
}
