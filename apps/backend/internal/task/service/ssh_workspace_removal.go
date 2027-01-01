package service

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

const (
	sshWorkspaceReasonActiveTask = "active_task"
	sshWorkspaceStateUnknown     = "unknown"
	sshWorkspaceStateArchived    = "archived"
)

// CheckSSHWorkspaceRemoval consumes a server-attributed row while the caller
// holds the exclusive workspace lock. Task state and borrowers are read afresh.
func (s *Service) CheckSSHWorkspaceRemoval(ctx context.Context, host models.SSHWorkspaceRemovalHost, roots []models.SSHWorkspaceRoot, row models.SSHWorkspace, acknowledgeUnknown bool) (string, error) {
	if s.sshWorkspaceRepository == nil {
		return "", errors.New("SSH workspace repository unavailable")
	}
	active, err := s.sshWorkspaceTaskActive(ctx, row.OwnerTaskID)
	if err != nil {
		return "", err
	}
	if active {
		return sshWorkspaceReasonActiveTask, nil
	}
	running, err := s.sshWorkspaceRepository.ListExecutorsRunning(ctx)
	if err != nil {
		return "", err
	}
	source := sshWorkspaceAttribution{host: host, roots: roots}
	environments, err := s.sshWorkspaceRemovalEnvironments(ctx, source, row)
	if err != nil {
		return "", err
	}
	active, err = s.sshWorkspaceClaimsActive(ctx, source, row, running, environments)
	if err != nil {
		return "", err
	}
	if active {
		return sshWorkspaceReasonActiveTask, nil
	}
	for id := range environments {
		active, err = s.sshWorkspaceHasIdleBorrower(ctx, id)
		if err != nil {
			return "", err
		}
		if active {
			return sshWorkspaceReasonActiveTask, nil
		}
	}
	if row.State == sshWorkspaceStateUnknown && !acknowledgeUnknown {
		return "acknowledgement_required", nil
	}
	return "", nil
}

func (s *Service) sshWorkspaceTaskActive(ctx context.Context, id string) (bool, error) {
	if id == "" {
		return false, nil
	}
	task, err := s.tasks.GetTask(ctx, id)
	if errors.Is(err, repoerrors.ErrTaskNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if task == nil {
		return false, errors.New("SSH workspace task lookup returned no task")
	}
	return task.ArchivedAt == nil, nil
}

func (s *Service) sshWorkspaceHasIdleBorrower(ctx context.Context, environmentID string) (bool, error) {
	env, err := s.taskEnvironments.GetTaskEnvironment(ctx, environmentID)
	if err != nil && !errors.Is(err, repoerrors.ErrTaskEnvironmentNotFound) {
		return false, err
	}
	if env != nil {
		active, err := s.sshWorkspaceTaskActive(ctx, env.TaskID)
		if err != nil || active {
			return active, err
		}
	}
	sessions, err := s.sshWorkspaceRepository.ListTaskSessionsByTaskEnvironment(ctx, environmentID)
	if err != nil {
		return false, err
	}
	for _, session := range sessions {
		if session == nil {
			continue
		}
		active, err := s.sshWorkspaceTaskActive(ctx, session.TaskID)
		if err != nil || active {
			return active, err
		}
	}
	return false, nil
}
