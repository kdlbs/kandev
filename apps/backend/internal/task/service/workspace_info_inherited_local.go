package service

import (
	"context"
	"fmt"

	agentruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// Cold workspace reconstruction uses the same persisted direct-parent proof as
// native resume before treating the child's deleted local source as historical.
func (s *Service) projectInheritedLocalTaskWorkspace(ctx context.Context, session *models.TaskSession, env *models.TaskEnvironment, info *agentruntime.WorkspaceInfo) error {
	if !inheritedLocalWorkspaceContextMatches(session, env, info) || s.taskRepos == nil || s.repoEntities == nil {
		return nil
	}
	task, err := s.tasks.GetTask(ctx, session.TaskID)
	if err != nil {
		return fmt.Errorf("get inherited workspace task: %w", err)
	}
	if !directParentWorkspaceTaskMatches(task, session, env) {
		return nil
	}
	source, err := s.inheritedLocalWorkspaceSource(ctx, task, session)
	if err != nil {
		return err
	}
	if !models.IsDeletedHistoricalLocalWorkspaceSource(session, env, source) {
		return nil
	}
	ownerMatches, err := s.inheritedLocalWorkspaceOwnerMatches(ctx, task, env)
	if err != nil {
		return err
	}
	if ownerMatches {
		info.WorkspacePath = env.WorkspacePath
		info.WorkspaceRepositories = nil
	}
	return nil
}

func (s *Service) inheritedLocalWorkspaceSource(ctx context.Context, task *models.Task, session *models.TaskSession) (*models.Repository, error) {
	attached, err := s.taskRepos.ListTaskRepositories(ctx, task.ID)
	if err != nil {
		return nil, fmt.Errorf("list inherited workspace task repositories: %w", err)
	}
	if len(attached) != 1 || attached[0] == nil || attached[0].RepositoryID != session.RepositoryID {
		return nil, nil
	}
	source, err := s.repoEntities.GetRepository(ctx, session.RepositoryID)
	if err != nil {
		return nil, fmt.Errorf("get inherited workspace source: %w", err)
	}
	if source == nil || source.ID != session.RepositoryID || source.SourceType != models.RepositorySourceTypeLocal {
		return nil, nil
	}
	return source, nil
}

func (s *Service) inheritedLocalWorkspaceOwnerMatches(ctx context.Context, task *models.Task, env *models.TaskEnvironment) (bool, error) {
	owner, err := s.tasks.GetTask(ctx, env.TaskID)
	if err != nil {
		return false, fmt.Errorf("get inherited workspace owner: %w", err)
	}
	if owner == nil || owner.ArchivedAt != nil || owner.WorkspaceID == "" || owner.WorkspaceID != task.WorkspaceID {
		return false, nil
	}
	ownerRepositories, err := s.taskRepos.ListTaskRepositories(ctx, owner.ID)
	if err != nil {
		return false, fmt.Errorf("list inherited workspace owner repositories: %w", err)
	}
	return len(ownerRepositories) == 0, nil
}

func inheritedLocalWorkspaceContextMatches(session *models.TaskSession, env *models.TaskEnvironment, info *agentruntime.WorkspaceInfo) bool {
	if session == nil || env == nil || info == nil || info.TaskID != session.TaskID || info.TaskEnvironmentID != env.ID ||
		!models.IsLocalWorkspaceExecutorType(info.ExecutorType) {
		return false
	}
	return env.ID != "" && env.WorkspacePath != "" && session.TaskEnvironmentID == env.ID &&
		(env.ExecutorType == "" || env.ExecutorType == info.ExecutorType) &&
		(env.Status == models.TaskEnvironmentStatusReady || env.Status == models.TaskEnvironmentStatusStopped) &&
		inheritedWorkspaceEnvironmentValidationMatches(env, info)
}

func inheritedWorkspaceEnvironmentValidationMatches(env *models.TaskEnvironment, info *agentruntime.WorkspaceInfo) bool {
	return info.ValidatedTaskEnvironmentID == env.ID && info.EnvironmentOwnerTaskID == env.TaskID &&
		info.ValidatedTaskEnvironmentGeneration == env.OwnershipGeneration && info.ValidatedExecutorType == env.ExecutorType
}

func directParentWorkspaceTaskMatches(task *models.Task, session *models.TaskSession, env *models.TaskEnvironment) bool {
	if task == nil || task.ArchivedAt != nil || task.ID != session.TaskID || task.ParentID == "" || env.TaskID != task.ParentID {
		return false
	}
	workspace, _ := task.Metadata["workspace"].(map[string]interface{})
	return workspace["mode"] == workspaceModeInheritParent
}
