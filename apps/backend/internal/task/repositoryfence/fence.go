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
func EnsureRepositoryTx(ctx context.Context, tx *sqlx.Tx, taskID, repositoryID string) error {
	if taskID == "" || repositoryID == "" {
		return nil
	}
	if err := lockTask(ctx, tx, taskID); err != nil {
		return err
	}
	var foreign bool
	if err := tx.QueryRowContext(ctx, tx.Rebind(`
		SELECT EXISTS (
			SELECT 1 FROM tasks t JOIN repositories r ON r.id = ?
			WHERE t.id = ? AND t.workspace_id <> '' AND r.workspace_id <> '' AND r.workspace_id <> t.workspace_id
			  AND NOT EXISTS (SELECT 1 FROM task_repositories tr WHERE tr.task_id = t.id AND tr.repository_id = r.id)
		)`), repositoryID, taskID).Scan(&foreign); err != nil {
		return fmt.Errorf("check task repository placement: %w", err)
	}
	if foreign {
		return fmt.Errorf("%w: repository %s is not in the workspace of task %s",
			repoerrors.ErrTaskRepositoryPlacementChanged, repositoryID, taskID)
	}
	return nil
}

// EnsureExecutionTx refuses to register a new execution prepared for another
// workspace. An execution that is already registered may keep reporting, and a
// task without repositories holds no repository authority to fence.
func EnsureExecutionTx(ctx context.Context, tx *sqlx.Tx, taskID, sessionID, executionID, expectedWorkspaceID string) error {
	if taskID == "" || expectedWorkspaceID == "" {
		return nil
	}
	if err := lockTask(ctx, tx, taskID); err != nil {
		return err
	}
	var stale bool
	if err := tx.QueryRowContext(ctx, tx.Rebind(`
		SELECT EXISTS (
			SELECT 1 FROM tasks t WHERE t.id = ? AND t.workspace_id <> '' AND t.workspace_id <> ?
			  AND EXISTS (SELECT 1 FROM task_repositories tr WHERE tr.task_id = t.id)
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

func lockTask(ctx context.Context, tx *sqlx.Tx, taskID string) error {
	err := kandevdb.LockTaskRowInTx(ctx, tx, tx.DriverName(), taskID)
	if errors.Is(err, kandevdb.ErrTaskRowNotFound) {
		return nil
	}
	return err
}
