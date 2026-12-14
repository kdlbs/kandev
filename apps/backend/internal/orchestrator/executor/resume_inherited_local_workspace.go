package executor

import (
	"context"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

// A verified parent workspace remains reusable after its sole historical local
// repository inventory was deleted. Recovery preserves the child's attachment
// and session history without rematerializing that source in the shared folder.
func (e *Executor) inheritedLocalResumeUsesTaskWorkspace(
	ctx context.Context, task *v1.Task, session *models.TaskSession,
	req *LaunchAgentRequest, env *models.TaskEnvironment,
) (bool, error) {
	if !inheritedLocalResumeIdentityMatches(task, session, req, env) {
		return false, nil
	}
	taskRepositories, err := e.repo.ListTaskRepositories(ctx, task.ID)
	if err != nil {
		return false, err
	}
	if len(taskRepositories) != 1 || taskRepositories[0] == nil || taskRepositories[0].RepositoryID != session.RepositoryID {
		return false, nil
	}
	source, err := e.repo.GetRepository(ctx, session.RepositoryID)
	if err != nil {
		return false, err
	}
	if !models.IsDeletedHistoricalLocalWorkspaceSource(session, env, source) {
		return false, nil
	}
	owner, err := e.repo.GetTask(ctx, env.TaskID)
	if err != nil {
		return false, err
	}
	if owner == nil || owner.ArchivedAt != nil || owner.WorkspaceID == "" || owner.WorkspaceID != task.WorkspaceID {
		return false, nil
	}
	attached, err := e.repo.ListTaskRepositories(ctx, owner.ID)
	if err != nil {
		return false, err
	}
	return len(attached) == 0, nil
}

func inheritedLocalResumeIdentityMatches(task *v1.Task, session *models.TaskSession, req *LaunchAgentRequest, env *models.TaskEnvironment) bool {
	if !localExistingWorkspaceResume(req, env) || task == nil || session == nil {
		return false
	}
	return taskUsesDeferredEnvironmentInheritance(task.Metadata) && task.ParentID != "" &&
		env.TaskID == task.ParentID && session.TaskID == task.ID && session.TaskEnvironmentID == env.ID
}
