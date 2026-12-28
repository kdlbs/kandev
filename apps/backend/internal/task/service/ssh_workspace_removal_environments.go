package service

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

func (s *Service) sshWorkspaceRemovalEnvironments(ctx context.Context, source sshWorkspaceAttribution, row models.SSHWorkspace) (map[string]struct{}, error) {
	ids := map[string]struct{}{}
	if row.OwnerTaskID != "" {
		env, err := s.taskEnvironments.GetTaskEnvironmentByTaskID(ctx, row.OwnerTaskID)
		if err != nil && !errors.Is(err, repoerrors.ErrTaskEnvironmentNotFound) {
			return nil, err
		}
		if env != nil && env.ID != "" {
			ids[env.ID] = struct{}{}
		}
	}
	jobs, err := s.sshWorkspaceRepository.ListSSHWorkspaceCleanupJobs(ctx)
	if err != nil {
		return nil, err
	}
	for _, job := range jobs {
		if job == nil || job.ResourceSnapshot == "" {
			continue
		}
		var snapshot taskResourceCleanupSnapshot
		if err = json.Unmarshal([]byte(job.ResourceSnapshot), &snapshot); err != nil {
			return nil, err
		}
		if snapshot.TaskEnvironment == nil || snapshot.TaskEnvironment.ID == "" {
			continue
		}
		for _, target := range snapshot.SSHTaskDirs {
			if source.matches(row, target) {
				ids[snapshot.TaskEnvironment.ID] = struct{}{}
				break
			}
		}
	}
	return ids, nil
}

func (s *Service) sshWorkspaceClaimsActive(ctx context.Context, source sshWorkspaceAttribution, row models.SSHWorkspace, running []*models.ExecutorRunning, environments map[string]struct{}) (bool, error) {
	for _, claim := range running {
		if claim == nil || !source.matches(row, sshReclaimTargetFromMetadata(claim.Metadata)) {
			continue
		}
		active, err := s.sshWorkspaceTaskActive(ctx, claim.TaskID)
		if err != nil || active {
			return active, err
		}
		if claim.SessionID == "" {
			continue
		}
		session, err := s.sessions.GetTaskSession(ctx, claim.SessionID)
		if err != nil {
			return false, err
		}
		if session == nil {
			return false, errors.New("SSH workspace claim has no session")
		}
		if session.TaskEnvironmentID != "" {
			environments[session.TaskEnvironmentID] = struct{}{}
		}
	}
	return false, nil
}
