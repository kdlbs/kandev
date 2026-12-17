package service

import (
	"context"
	"errors"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
)

// ProjectWorkerArchiveWorkspace describes one owned checkout that must pass the
// project archive safety preflight before automatic cleanup.
type ProjectWorkerArchiveWorkspace struct {
	RepositoryID   string
	SourcePath     string
	RemoteURL      string
	CheckoutPath   string
	CheckoutBranch string
	BaseBranch     string
	Owned          bool
}

// ProjectWorkerArchiveWorkspaces returns the durable checkout inventory for a
// project worker. It is read-only and never mutates worktrees.
func (s *Service) ProjectWorkerArchiveWorkspaces(ctx context.Context, taskID string) ([]ProjectWorkerArchiveWorkspace, error) {
	links, err := s.taskRepos.ListTaskRepositories(ctx, taskID)
	if err != nil {
		return nil, err
	}
	env, err := s.taskEnvironments.GetTaskEnvironmentByTaskID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	worktrees, err := projectWorkerWorktreeInventory(env)
	if err != nil {
		return nil, err
	}
	result := make([]ProjectWorkerArchiveWorkspace, 0, len(links))
	for _, link := range links {
		workspace, err := s.projectWorkerArchiveWorkspace(ctx, taskID, env, worktrees, link)
		if err != nil {
			return nil, err
		}
		result = append(result, workspace)
	}
	if len(worktrees) != 0 {
		return nil, errors.New("worker checkout has no matching repository link")
	}
	return result, nil
}

func projectWorkerWorktreeInventory(env *models.TaskEnvironment) (map[string]*models.TaskEnvironmentRepo, error) {
	worktrees := make(map[string]*models.TaskEnvironmentRepo)
	if env == nil {
		return worktrees, nil
	}
	for _, repository := range env.Repos {
		if repository == nil || repository.RepositoryID == "" || repository.WorktreePath == "" {
			continue
		}
		if _, exists := worktrees[repository.RepositoryID]; exists {
			return nil, errors.New("worker repository has multiple checkouts")
		}
		worktrees[repository.RepositoryID] = repository
	}
	return worktrees, nil
}

func (s *Service) projectWorkerArchiveWorkspace(
	ctx context.Context,
	taskID string,
	env *models.TaskEnvironment,
	worktrees map[string]*models.TaskEnvironmentRepo,
	link *models.TaskRepository,
) (ProjectWorkerArchiveWorkspace, error) {
	if link == nil || link.RepositoryID == "" {
		return ProjectWorkerArchiveWorkspace{}, errors.New("worker repository inventory contains an incomplete link")
	}
	repository, err := s.repoEntities.GetRepository(ctx, link.RepositoryID)
	if err != nil {
		return ProjectWorkerArchiveWorkspace{}, err
	}
	if repository == nil {
		return ProjectWorkerArchiveWorkspace{}, errors.New("worker repository inventory references a missing repository")
	}
	workspace := ProjectWorkerArchiveWorkspace{
		RepositoryID: link.RepositoryID, SourcePath: repository.LocalPath,
		RemoteURL:      strings.TrimSpace(repository.RemoteURL),
		CheckoutBranch: link.CheckoutBranch, BaseBranch: link.BaseBranch,
	}
	if worktree := worktrees[link.RepositoryID]; worktree != nil {
		delete(worktrees, link.RepositoryID)
		workspace.CheckoutPath = worktree.WorktreePath
		workspace.Owned = env != nil && env.TaskID == taskID && worktree.WorktreeOrigin == models.WorktreeOriginKandev
	}
	return workspace, nil
}
