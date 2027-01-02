package executor

import (
	"context"
	"fmt"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
)

type sshCloneCheckoutIdentityVerifier interface {
	VerifySSHCloneCheckoutIdentity(
		context.Context, string, string, string, string, string, string,
	) error
}

type sshCloneBranchIdentityRepository interface {
	CompareAndSetSSHCloneBranchIdentity(
		context.Context,
		string, string, string, string, string, string,
	) (bool, error)
}

func (e *Executor) repairSSHCloneBranchIdentity(
	ctx context.Context,
	req *LaunchAgentRequest,
	env *models.TaskEnvironment,
	spec *RepoSpec,
	rows []*models.TaskEnvironmentRepo,
) (bool, error) {
	if !sshCloneBranchIdentityRepairEligible(req, env, spec) {
		return false, nil
	}
	candidate, ok := sshCloneBranchIdentityCandidateFor(req, spec, rows)
	if !ok {
		return false, nil
	}
	if err := e.verifySSHCloneBranchIdentity(ctx, req, env, spec); err != nil {
		return false, err
	}
	return e.applySSHCloneBranchIdentity(ctx, req, env, spec, candidate)
}

type sshCloneBranchIdentityCandidate struct {
	row          *models.TaskEnvironmentRepo
	expectedSlug string
	targetSlug   string
}

func sshCloneBranchIdentityCandidateFor(
	req *LaunchAgentRequest,
	spec *RepoSpec,
	rows []*models.TaskEnvironmentRepo,
) (sshCloneBranchIdentityCandidate, bool) {
	expectedSlug := worktree.SanitizeBranchSlug(spec.BaseBranch)
	if expectedSlug == "" {
		expectedSlug = worktree.SanitizeBranchSlug(req.BaseBranch)
	}
	targetSlug := worktree.SanitizeBranchSlug(spec.CheckoutBranch)
	if expectedSlug == "" || targetSlug == "" || expectedSlug == targetSlug {
		return sshCloneBranchIdentityCandidate{}, false
	}
	row := uniqueStaleSSHCloneRow(rows, spec, expectedSlug)
	if row == nil {
		return sshCloneBranchIdentityCandidate{}, false
	}
	return sshCloneBranchIdentityCandidate{row: row, expectedSlug: expectedSlug, targetSlug: targetSlug}, true
}

func (e *Executor) verifySSHCloneBranchIdentity(
	ctx context.Context,
	req *LaunchAgentRequest,
	env *models.TaskEnvironment,
	spec *RepoSpec,
) error {
	repository, err := e.repo.GetRepository(ctx, spec.RepositoryID)
	if err != nil || repository == nil {
		return sshCloneBranchIdentityRefusal("repository")
	}
	repositoryURL := repositoryCloneURL(repository)
	if repositoryURL == "" {
		return sshCloneBranchIdentityRefusal("origin")
	}
	session, err := e.sshCloneIdentityProbeSession(ctx, req, env)
	if err != nil {
		return err
	}
	verifier, ok := e.agentManager.(sshCloneCheckoutIdentityVerifier)
	if !ok {
		return sshCloneBranchIdentityRefusal("probe unavailable")
	}
	if err := verifier.VerifySSHCloneCheckoutIdentity(
		ctx, session.ID, req.TaskID, env.ID, spec.WorkspaceRelativePath, repositoryURL, spec.CheckoutBranch,
	); err != nil {
		return fmt.Errorf("%w: SSH checkout %v", models.ErrWorkspaceReuseUnsafe, err)
	}
	return nil
}

func (e *Executor) applySSHCloneBranchIdentity(
	ctx context.Context,
	req *LaunchAgentRequest,
	env *models.TaskEnvironment,
	spec *RepoSpec,
	candidate sshCloneBranchIdentityCandidate,
) (bool, error) {
	records, ok := e.repo.(sshCloneBranchIdentityRepository)
	if !ok {
		return false, sshCloneBranchIdentityRefusal("record update unavailable")
	}
	updated, err := records.CompareAndSetSSHCloneBranchIdentity(
		ctx, env.ID, candidate.row.ID, spec.RepositoryID, spec.WorkspaceRelativePath, candidate.expectedSlug, candidate.targetSlug,
	)
	if err != nil {
		return false, sshCloneBranchIdentityRefusal("record update")
	}
	if updated {
		candidate.row.BranchSlug = candidate.targetSlug
		spec.BranchIdentitySlug = candidate.targetSlug
		if len(req.Repositories) == 0 {
			req.BranchIdentitySlug = candidate.targetSlug
		}
		return true, nil
	}
	refreshed, err := e.repo.ListTaskEnvironmentRepos(ctx, env.ID)
	if err != nil {
		return false, sshCloneBranchIdentityRefusal("record reload")
	}
	corrected := uniqueCorrectedSSHCloneRow(refreshed, candidate.row, spec, candidate.targetSlug)
	if corrected == nil {
		return false, sshCloneBranchIdentityRefusal("record changed during update")
	}
	env.Repos = refreshed
	spec.BranchIdentitySlug = candidate.targetSlug
	if len(req.Repositories) == 0 {
		req.BranchIdentitySlug = candidate.targetSlug
	}
	return true, nil
}

func sshCloneBranchIdentityRepairEligible(req *LaunchAgentRequest, env *models.TaskEnvironment, spec *RepoSpec) bool {
	return req != nil && env != nil && spec != nil && req.WorkspaceReuseRequired &&
		!req.UseWorktree && req.ExecutorType == string(models.ExecutorTypeSSH) &&
		env.TaskID == req.TaskID && env.ExecutorType == req.ExecutorType &&
		(len(req.Repositories) == 0 || len(req.Repositories) == 1) &&
		spec.RepositoryID != "" && spec.CheckoutBranch != "" && !env.IsRetired()
}

func uniqueStaleSSHCloneRow(
	rows []*models.TaskEnvironmentRepo,
	spec *RepoSpec,
	expectedSlug string,
) *models.TaskEnvironmentRepo {
	var match *models.TaskEnvironmentRepo
	activeSlots := 0
	for _, row := range rows {
		if row == nil || row.RepositoryID != spec.RepositoryID ||
			row.WorkspaceRelativePath != spec.WorkspaceRelativePath ||
			!canonicalEnvironmentRepoRowEligible(row, false) {
			continue
		}
		activeSlots++
		if row.BranchSlug == expectedSlug && row.WorktreeID == "" && row.WorktreePath == "" &&
			row.WorktreeOrigin == models.WorktreeOriginKandev {
			match = row
		}
	}
	if activeSlots != 1 {
		return nil
	}
	return match
}

func (e *Executor) sshCloneIdentityProbeSession(
	ctx context.Context,
	req *LaunchAgentRequest,
	env *models.TaskEnvironment,
) (*models.TaskSession, error) {
	sessions, err := e.repo.ListActiveTaskSessionsByTaskID(ctx, req.TaskID)
	if err != nil {
		return nil, sshCloneBranchIdentityRefusal("session inventory")
	}
	for _, session := range sessions {
		if session == nil || session.ID == req.SessionID || session.TaskID != req.TaskID ||
			session.TaskEnvironmentID != env.ID || session.ExecutionRuntime != "ssh" || session.AgentExecutionID == "" {
			continue
		}
		executionID, err := e.agentManager.GetExecutionIDForSession(ctx, session.ID)
		if err == nil && executionID == session.AgentExecutionID {
			return session, nil
		}
	}
	return nil, sshCloneBranchIdentityRefusal("session")
}

func uniqueCorrectedSSHCloneRow(
	rows []*models.TaskEnvironmentRepo,
	prior *models.TaskEnvironmentRepo,
	spec *RepoSpec,
	targetSlug string,
) *models.TaskEnvironmentRepo {
	var match *models.TaskEnvironmentRepo
	for _, row := range rows {
		if row == nil || row.ID != prior.ID || row.TaskEnvironmentID != prior.TaskEnvironmentID ||
			row.RepositoryID != spec.RepositoryID || row.WorkspaceRelativePath != spec.WorkspaceRelativePath ||
			row.BranchSlug != targetSlug || row.Status != taskEnvironmentRepoStatusActive ||
			row.DeletedAt != nil || row.WorktreeOrigin != models.WorktreeOriginKandev ||
			row.WorktreeID != "" || row.WorktreePath != "" {
			continue
		}
		if match != nil {
			return nil
		}
		match = row
	}
	return match
}

func sshCloneBranchIdentityRefusal(check string) error {
	return fmt.Errorf("%w: SSH clone checkout %s check failed", models.ErrWorkspaceReuseUnsafe, check)
}
