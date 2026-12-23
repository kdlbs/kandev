package executor

import (
	"context"
	"time"

	runtimeagent "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/common/securityutil"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

type sshCloneStore interface {
	SeedSSHCloneBranch(context.Context, *models.TaskSession, string) (bool, error)
}

func (e *Executor) sshCloneCandidate(ctx context.Context, s *models.TaskSession) bool {
	if s == nil || s.ExecutionRuntime != "ssh" || s.TaskEnvironmentID == "" || s.AgentExecutionID == "" || len(s.Worktrees) != 1 {
		return false
	}
	row := s.Worktrees[0]
	if row == nil || row.TaskEnvironmentID != s.TaskEnvironmentID || row.WorktreeID != "" || row.WorktreePath != "" || row.WorktreeBranch != "" {
		return false
	}
	id, err := e.agentManager.GetExecutionIDForSession(ctx, s.ID)
	return err == nil && id == s.AgentExecutionID
}

func validCloneStatus(status *runtimeagent.GitStatusResult) bool {
	if status == nil || !status.Success || status.IsSubmodule || status.HeadCommit == "" ||
		!securityutil.IsValidExpectedBranchName(status.Branch) || status.ErrorCode != "" {
		return false
	}
	legacy := status.StatusState == "" && status.DetailState == "" && !status.FilesComplete
	return legacy || (status.StatusState == "ready" && status.FilesComplete)
}

func (e *Executor) seedSSHCloneBranch(ctx context.Context, s *models.TaskSession, status *runtimeagent.GitStatusResult) bool {
	if s == nil || !validCloneStatus(status) || !e.sshCloneCandidate(ctx, s) {
		return false
	}
	row := s.Worktrees[0]
	if status.RepositoryName != "" && status.RepositoryName != row.WorkspaceRelativePath {
		return false
	}
	store, ok := e.repo.(sshCloneStore)
	if !ok {
		return false
	}
	_, err := store.SeedSSHCloneBranch(ctx, s, status.Branch)
	if err != nil {
		e.logger.Warn("failed to record SSH clone branch", zap.String("session_id", s.ID), zap.Error(err))
		return false
	}
	// A concurrent switch or initial capture may already have populated the slot.
	return true
}

// RecoverSSHClone returns only a canonical readback of the original binding.
func (e *Executor) RecoverSSHClone(ctx context.Context, s *models.TaskSession) *models.TaskSession {
	current, _ := e.RecoverSSHCloneWithReason(ctx, s)
	return current
}

func (e *Executor) RecoverSSHCloneWithReason(ctx context.Context, s *models.TaskSession) (*models.TaskSession, string) {
	if e == nil || !e.sshCloneCandidate(ctx, s) {
		return nil, models.SSHCloneRecoveryCodeUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	status, err := e.agentManager.GetGitStatusFresh(ctx, s.ID)
	if err != nil && status != nil && status.ErrorCode == "repository_unavailable" {
		status, err = getGitStatusWithDetails(ctx, e.agentManager, s.ID)
	}
	if err != nil {
		return nil, sshCloneRecoveryCode(status)
	}
	if !validCloneStatus(status) {
		return nil, sshCloneRecoveryCode(status)
	}
	if !e.seedSSHCloneBranch(ctx, s, status) {
		return nil, models.SSHCloneRecoveryCodeChanged
	}
	current := e.readSSHClone(ctx, s)
	if current == nil {
		return nil, models.SSHCloneRecoveryCodeChanged
	}
	return current, ""
}

func sshCloneRecoveryCode(status *runtimeagent.GitStatusResult) string {
	if status == nil || status.ErrorCode == "repository_unavailable" || status.ErrorCode == "timeout" {
		return models.SSHCloneRecoveryCodeUnavailable
	}
	if status.ErrorCode == "detached_head" || status.ErrorCode == "detached" || status.Branch == "" {
		return models.SSHCloneRecoveryCodeDetached
	}
	if !status.Success || status.IsSubmodule {
		return models.SSHCloneRecoveryCodeUnavailable
	}
	if !securityutil.IsValidExpectedBranchName(status.Branch) {
		return models.SSHCloneRecoveryCodeUnverified
	}
	return models.SSHCloneRecoveryCodeUnready
}

func (e *Executor) readSSHClone(ctx context.Context, s *models.TaskSession) *models.TaskSession {
	current, err := e.repo.GetTaskSession(ctx, s.ID)
	if err != nil || current == nil || current.TaskID != s.TaskID || current.TaskEnvironmentID != s.TaskEnvironmentID ||
		current.AgentExecutionID != s.AgentExecutionID || len(current.Worktrees) != 1 {
		return nil
	}
	row := current.Worktrees[0]
	if row == nil || row.ID != s.Worktrees[0].ID || row.RepositoryID != s.Worktrees[0].RepositoryID || row.WorktreeBranch == "" || row.WorktreeID != "" || row.WorktreePath != "" {
		return nil
	}
	return current
}

func (e *Executor) launchSSHClone(ctx context.Context, sessionID, executionID, envID string) *models.TaskSession {
	if executionID == "" || envID == "" {
		return nil
	}
	session, err := e.repo.GetTaskSession(ctx, sessionID)
	if err != nil || !e.sshCloneCandidate(ctx, session) || session.AgentExecutionID != executionID || session.TaskEnvironmentID != envID {
		return nil
	}
	return session
}
