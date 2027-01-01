package service

import (
	"context"
	"errors"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

type SSHWorkspaceRepository interface {
	ListSSHWorkspaceCleanupJobs(context.Context) ([]*models.TaskResourceCleanupJob, error)
	ListSSHWorkspaceRemovals(context.Context, models.SSHWorkspaceRemovalHost) ([]*models.SSHWorkspaceRemoval, error)
	ListExecutorsRunning(context.Context) ([]*models.ExecutorRunning, error)
	ListTaskSessionsByTaskEnvironment(context.Context, string) ([]*models.TaskSession, error)
}

func (s *Service) SetSSHWorkspaceRepository(store SSHWorkspaceRepository) {
	s.sshWorkspaceRepository = store
}

func (s *Service) AnnotateSSHWorkspaces(ctx context.Context, host models.SSHWorkspaceRemovalHost, report *models.SSHWorkspaceScan) error {
	if s.sshWorkspaceRepository == nil {
		return errors.New("SSH workspace repository unavailable")
	}
	running, err := s.sshWorkspaceRepository.ListExecutorsRunning(ctx)
	if err != nil {
		return err
	}
	jobs, err := s.sshWorkspaceRepository.ListSSHWorkspaceCleanupJobs(ctx)
	if err != nil {
		return err
	}
	removals, err := s.sshWorkspaceRepository.ListSSHWorkspaceRemovals(ctx, host)
	if err != nil {
		return err
	}
	return attributeSSHWorkspaces(ctx, report, host, running, jobs, removals, s.readSSHWorkspaceTask)
}

func (s *Service) ListSSHWorkspaceProfiles(ctx context.Context, id string) ([]*models.ExecutorProfile, error) {
	if _, err := s.GetExecutor(ctx, id); err != nil {
		return nil, err
	}
	return s.executors.ListExecutorProfiles(ctx, id)
}

func (s *Service) readSSHWorkspaceTask(ctx context.Context, id string) (*models.Task, bool, error) {
	task, err := s.tasks.GetTask(ctx, id)
	if err != nil {
		return nil, false, err
	}
	if err = s.authorizeTaskID(ctx, id); err != nil {
		if errors.Is(err, repoerrors.ErrTaskNotFound) || errors.Is(err, ErrForbidden) {
			return task, false, nil
		}
		return nil, false, err
	}
	return task, true, nil
}
