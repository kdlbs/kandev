package service

import (
	"context"

	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

// AuthorizeTaskWorkspaceScope verifies that a task still belongs to the
// workspace named by a workspace-qualified operation and that the caller has
// the requested native workspace scope.
func (s *Service) AuthorizeTaskWorkspaceScope(
	ctx context.Context,
	taskID string,
	expectedWorkspaceID string,
	scope authz.Scope,
) error {
	if taskID == "" || expectedWorkspaceID == "" {
		return repoerrors.ErrTaskNotFound
	}
	workspaceID, err := s.authorizeTaskScopeActionWorkspace(
		ctx, taskID, scope, collaborationAction(scope),
	)
	if err != nil {
		return err
	}
	if workspaceID == "" {
		task, err := s.tasks.GetTask(ctx, taskID)
		if err != nil {
			return err
		}
		if task == nil {
			return repoerrors.ErrTaskNotFound
		}
		workspaceID = task.WorkspaceID
	}
	if workspaceID != expectedWorkspaceID {
		return repoerrors.ErrTaskNotFound
	}
	return nil
}
