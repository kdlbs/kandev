package service

import (
	"context"
	"path/filepath"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/task/models"
)

func (s *Service) projectDetachedLocalTaskWorkspace(
	ctx context.Context,
	session *models.TaskSession,
	env *models.TaskEnvironment,
	info *agentruntime.WorkspaceInfo,
	liveExecution bool,
) error {
	if !detachedLocalWorkspaceContextMatches(session, env, info) || s.tasks == nil || s.taskRepos == nil || s.repoEntities == nil {
		return nil
	}
	task, err := s.tasks.GetTask(ctx, session.TaskID)
	if err != nil {
		return err
	}
	if task == nil || task.ID != session.TaskID {
		return nil
	}
	attached, err := s.taskRepos.ListTaskRepositories(ctx, task.ID)
	if err != nil {
		return err
	}
	if len(attached) != 0 {
		return nil
	}
	source, err := s.repoEntities.GetRepository(ctx, session.RepositoryID)
	if err != nil {
		return err
	}
	if source == nil || source.ID != session.RepositoryID || source.SourceType != models.RepositorySourceTypeLocal ||
		!models.HasOnlyDeletedLocalWorkspaceInventory(env, source.ID) {
		return nil
	}
	if liveExecution {
		info.DetachedLocalWorkspacePath = env.WorkspacePath
		return nil
	}
	info.WorkspacePath = env.WorkspacePath
	return nil
}

func detachedLocalWorkspaceContextMatches(
	session *models.TaskSession,
	env *models.TaskEnvironment,
	info *agentruntime.WorkspaceInfo,
) bool {
	return detachedLocalWorkspaceBindingMatches(session, env, info) &&
		detachedLocalWorkspaceEnvironmentMatches(session, env, info) &&
		detachedLocalSnapshotPathMatches(session, info)
}

func detachedLocalWorkspaceBindingMatches(
	session *models.TaskSession,
	env *models.TaskEnvironment,
	info *agentruntime.WorkspaceInfo,
) bool {
	if session == nil || env == nil || info == nil || session.TaskID == "" || env.ID == "" {
		return false
	}
	return session.TaskID == env.TaskID && info.TaskID == session.TaskID &&
		session.TaskEnvironmentID == env.ID && info.TaskEnvironmentID == env.ID &&
		info.ValidatedTaskEnvironmentID == env.ID && info.EnvironmentOwnerTaskID == session.TaskID &&
		info.ValidatedTaskEnvironmentGeneration == env.OwnershipGeneration &&
		info.ValidatedExecutorType == env.ExecutorType
}

func detachedLocalWorkspaceEnvironmentMatches(
	session *models.TaskSession,
	env *models.TaskEnvironment,
	info *agentruntime.WorkspaceInfo,
) bool {
	if env.WorkspacePath == "" || !models.IsLocalWorkspaceExecutorType(info.ExecutorType) ||
		(env.ExecutorType != "" && env.ExecutorType != info.ExecutorType) ||
		(env.Status != models.TaskEnvironmentStatusReady && env.Status != models.TaskEnvironmentStatusStopped) ||
		env.WorkspaceLayout != "" || env.TaskDirName != "" || len(session.Worktrees) != 0 {
		return false
	}
	return true
}

func detachedLocalSnapshotPathMatches(session *models.TaskSession, info *agentruntime.WorkspaceInfo) bool {
	snapshotPath, ok := session.RepositorySnapshot["path"].(string)
	return ok && filepath.IsAbs(snapshotPath) && info.WorkspacePath == snapshotPath
}
