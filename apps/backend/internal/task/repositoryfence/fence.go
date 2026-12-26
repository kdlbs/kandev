// Package repositoryfence refuses writes that were prepared for a workspace the
// task has since left. Every writer of a repository reference calls it inside
// the transaction that persists the reference.
package repositoryfence

import (
	"context"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"

	kandevdb "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// EnsureRepositoryTx locks the task row and refuses a repository registration of
// another workspace. A registration the task still has attached is accepted: a
// transfer rebinds every attachment, so only a task moved before transfers
// rebound repositories can hold one, and its owner must stay able to use it.
// Deleting the source workspace removes its registrations, so an unknown
// registration is refused as well once the task has known ones.
func EnsureRepositoryTx(ctx context.Context, tx *sqlx.Tx, taskID, repositoryID string) error {
	if taskID == "" || repositoryID == "" {
		return nil
	}
	if err := LockTaskTx(ctx, tx, taskID); err != nil {
		return err
	}
	var foreign bool
	if err := tx.QueryRowContext(ctx, tx.Rebind(`
		SELECT EXISTS (
			SELECT 1 FROM tasks t LEFT JOIN repositories r ON r.id = ?
			WHERE t.id = ? AND t.workspace_id <> ''
			  AND ((r.workspace_id <> '' AND r.workspace_id <> t.workspace_id)
				OR (r.id IS NULL AND EXISTS (SELECT 1 FROM task_repositories other
					JOIN repositories registered ON registered.id = other.repository_id WHERE other.task_id = t.id)))
			  AND NOT EXISTS (SELECT 1 FROM task_repositories tr WHERE tr.task_id = t.id AND tr.repository_id = ?)
		)`), repositoryID, taskID, repositoryID).Scan(&foreign); err != nil {
		return fmt.Errorf("check task repository placement: %w", err)
	}
	if foreign {
		return fmt.Errorf("%w: repository %s is not in the workspace of task %s",
			repoerrors.ErrTaskRepositoryPlacementChanged, repositoryID, taskID)
	}
	return nil
}

// EnsureWorkspaceTx locks the task row and refuses a row that names a workspace
// the task has left. Callers that read the workspace and the repository
// separately need it: a move between the two reads leaves a valid repository.
func EnsureWorkspaceTx(ctx context.Context, tx *sqlx.Tx, taskID, workspaceID string) error {
	if taskID == "" || workspaceID == "" {
		return nil
	}
	if err := LockTaskTx(ctx, tx, taskID); err != nil {
		return err
	}
	var moved bool
	if err := tx.QueryRowContext(ctx, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM tasks WHERE id = ? AND workspace_id <> '' AND workspace_id <> ?)`), taskID, workspaceID).Scan(&moved); err != nil {
		return fmt.Errorf("check task workspace: %w", err)
	}
	if moved {
		return fmt.Errorf("%w: task %s is no longer in workspace %s", repoerrors.ErrTaskRepositoryPlacementChanged, taskID, workspaceID)
	}
	return nil
}

// EnsureExecutionTx refuses to register a new execution prepared for another
// workspace. An execution that is already registered may keep reporting, and a
// task without repositories holds no repository authority to fence. A detached
// repository still counts while a session or checkout is bound to it.
func EnsureExecutionTx(ctx context.Context, tx *sqlx.Tx, taskID, sessionID, executionID, expectedWorkspaceID string) error {
	if taskID == "" || expectedWorkspaceID == "" {
		return nil
	}
	if err := LockTaskTx(ctx, tx, taskID); err != nil {
		return err
	}
	var stale bool
	if err := tx.QueryRowContext(ctx, tx.Rebind(`
		SELECT EXISTS (
			SELECT 1 FROM tasks t WHERE t.id = ? AND t.workspace_id <> '' AND t.workspace_id <> ?
			  AND (EXISTS (SELECT 1 FROM task_repositories tr WHERE tr.task_id = t.id)
				OR EXISTS (SELECT 1 FROM task_sessions s WHERE s.task_id = t.id AND COALESCE(s.repository_id, '') <> '')
				OR EXISTS (SELECT 1 FROM task_environment_repos ter
					JOIN task_environments te ON te.id = ter.task_environment_id
					WHERE te.task_id = t.id OR te.id IN (SELECT s.task_environment_id FROM task_sessions s WHERE s.task_id = t.id)))
			  AND NOT EXISTS (SELECT 1 FROM executors_running er WHERE er.session_id = ? AND er.agent_execution_id = ?)
		)`), taskID, expectedWorkspaceID, sessionID, executionID).Scan(&stale); err != nil {
		return fmt.Errorf("check task execution placement: %w", err)
	}
	if stale {
		return fmt.Errorf("%w: execution %s was prepared for another workspace",
			repoerrors.ErrTaskRepositoryPlacementChanged, executionID)
	}
	return nil
}

// LockTaskTx holds off a transfer of the task until tx ends, so that rows read
// afterwards stay bound to the same workspace. A missing task is not an error.
func LockTaskTx(ctx context.Context, tx *sqlx.Tx, taskID string) error {
	err := kandevdb.LockTaskRowInTx(ctx, tx, tx.DriverName(), taskID)
	if errors.Is(err, kandevdb.ErrTaskRowNotFound) {
		return nil
	}
	return err
}
