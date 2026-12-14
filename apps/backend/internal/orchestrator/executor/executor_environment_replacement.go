package executor

import (
	"context"
	"errors"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"github.com/kdlbs/kandev/apps/backend/internal/worktree"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

type taskEnvironmentReplacementReserver interface {
	ReserveTaskEnvironmentReplacement(context.Context, *models.TaskEnvironment, *models.TaskSession, *models.TaskEnvironment) (*models.TaskEnvironment, error)
}

// Replacement precedes STARTING and every physical preparation. The repository
// validates the persisted terminal session and owns retirement and binding in
// one transaction; inherited owners never enter this path.
func (e *Executor) replaceFailedEnvironmentForResume(ctx context.Context, task *v1.Task, session *models.TaskSession, executorType string) (*models.TaskEnvironment, error) {
	reserver, ok := e.repo.(taskEnvironmentReplacementReserver)
	if !ok || !shouldUseWorktree(executorType) || taskUsesInheritedWorkspace(task) {
		return nil, nil
	}
	expected, err := e.loadExpectedEnvironmentForResume(ctx, task.ID, session)
	if err != nil {
		return nil, err
	}
	if expected == nil || expected.TaskID != task.ID {
		return nil, nil
	}
	if !expected.IsRetired() && expected.Status == models.TaskEnvironmentStatusCreating &&
		expected.MaterializationSessionID == session.ID && expected.WorktreePreparationRoot == "" {
		bindSessionToTaskEnvironment(session, expected)
		session.Worktrees = expected.Repos
		return expected, nil
	}
	interrupted := expected.Status == models.TaskEnvironmentStatusCreating && expected.WorktreePreparationRoot != ""
	failed := expected.Status == models.TaskEnvironmentStatusFailed && taskEnvironmentHasWorkspaceResources(expected)
	if !expected.IsRetired() && !interrupted && !failed {
		return nil, nil
	}
	candidate := &models.TaskEnvironment{
		TaskID: task.ID, ExecutorType: executorType, ExecutorID: session.ExecutorID,
		ExecutorProfileID: session.ExecutorProfileID,
		TaskDirName:       worktree.SemanticWorktreeName(task.Title, worktree.TaskDirSuffix(task.ID)),
	}
	selected, err := reserver.ReserveTaskEnvironmentReplacement(ctx, expected, session, candidate)
	if err != nil {
		return nil, fmt.Errorf("reserve replacement environment: %w", err)
	}
	bindSessionToTaskEnvironment(session, selected)
	session.Worktrees = selected.Repos
	return selected, nil
}

func (e *Executor) loadExpectedEnvironmentForResume(ctx context.Context, taskID string, session *models.TaskSession) (*models.TaskEnvironment, error) {
	var expected *models.TaskEnvironment
	var err error
	if session.TaskEnvironmentID != "" {
		expected, err = e.repo.GetTaskEnvironment(ctx, session.TaskEnvironmentID)
	} else {
		expected, err = e.repo.GetTaskEnvironmentByTaskID(ctx, taskID)
	}
	if errors.Is(err, repoerrors.ErrTaskEnvironmentNotFound) {
		return nil, nil
	}
	return expected, err
}
