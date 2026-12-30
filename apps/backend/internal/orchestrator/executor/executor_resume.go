package executor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agent/devcontainer"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/githubhost"
	"github.com/kandev/kandev/internal/common/gitref"
	"github.com/kandev/kandev/internal/repoclone"
	"github.com/kandev/kandev/internal/sysprompt"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/worktree"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

// isLocalGitRepo reports whether path looks like a valid local git checkout,
// i.e. it has a ".git" entry that is either a directory (regular repo) or a
// regular file (worktree gitdir pointer). Mirrors worktree.Manager.isGitRepo
// in internal/worktree/manager_git.go; kept local since that method is
// unexported on a different package's type.
func isLocalGitRepo(path string) bool {
	info, err := os.Stat(filepath.Join(path, ".git"))
	if err != nil {
		return false
	}
	return info.IsDir() || info.Mode().IsRegular()
}

// sourceTypeLocal is the Repository.SourceType value for on-machine repos.
// Mirrors the constant of the same name in internal/task/service (unexported
// there too) — a repo can carry a ProviderOwner/ProviderName (the origin it
// was imported from) while still being SourceType "local", and such a repo's
// on-disk checkout is the user's, not a managed clone we're allowed to
// silently replace.
const sourceTypeLocal = "local"

// isAgentAlreadyRunningError checks whether LaunchAgent refused because the
// lifecycle manager's in-memory store already has an execution for this session.
// The error is ambiguous on its own — it fires both when the execution is live
// (a concurrent resume raced us) and when it is stale (PrepareTaskSession
// registered an execution but the agent was never started, or the agent exited
// without proper cleanup). Callers must probe IsAgentRunningForSession to
// distinguish live from stale before deciding to clean up.
func isAgentAlreadyRunningError(err error) bool {
	return err != nil && errors.Is(err, lifecycle.ErrAgentAlreadyRunning)
}

// isTerminalSessionState reports whether a session state implies the agent
// process is no longer running. Stale in-memory execution or agentctl status
// for these states should be cleaned up rather than trusted.
func isTerminalSessionState(state models.TaskSessionState) bool {
	return state == models.TaskSessionStateFailed ||
		state == models.TaskSessionStateCancelled
}

// repoInfo holds resolved repository details for agent launch.
type repoInfo struct {
	TaskRepositoryID                  string
	TaskRepositoryUpdatedAt           time.Time
	RepositoryID                      string
	RepositoryPath                    string
	BaseBranch                        string
	BaseBranchFallbackPolicy          models.BaseBranchFallbackPolicy
	IntegrationRef                    string
	CheckoutBranch                    string
	PRNumber                          int // GitHub PR number when CheckoutBranch is a PR head; sourced from task_repositories.metadata["pr_number"].
	RemoteContribution                *models.RemoteContribution
	CheckoutOptions                   *models.RepositoryCheckoutOptions
	ContributionDestination           *models.ContributionDestination
	ComparisonTarget                  *models.ComparisonTarget
	PRBase                            *models.PRBase
	QualifiedPRBase                   *models.PRBase
	Position                          int
	WorkspaceRelativePath             string
	InheritedCheckoutReuseOnly        bool
	MaterializationBranchPlanReady    bool
	MaterializationBranchIdentitySlug string
	MaterializationBranchPathSlug     string
	WorktreeBranchPrefix              string
	WorktreeBranchTemplate            string
	PullBeforeWorktree                bool
	RemoteSyncHandled                 bool
	RefreshRepository                 func(context.Context) error
	RefreshRepositoryWithState        func(context.Context) (repoclone.RemoteRefState, error)
	RefreshManagedClone               func(context.Context) error
	RemoteRefState                    repoclone.RemoteRefState
	Repository                        *models.Repository
}

// resumeCredentialSnapshotBackup holds the non-secret routing metadata that
// was persisted before a resume attempt. A failed launch must restore this
// value so the session never advertises credentials that did not successfully
// start an agent.
type resumeCredentialSnapshotBackup struct {
	value   interface{}
	present bool
}

func captureResumeCredentialSnapshot(session *models.TaskSession) resumeCredentialSnapshotBackup {
	if session == nil || session.Metadata == nil {
		return resumeCredentialSnapshotBackup{}
	}
	value, present := session.Metadata[models.SessionMetaKeyGitCredentialSnapshot]
	return resumeCredentialSnapshotBackup{value: value, present: present}
}

func resumeCredentialSnapshotChanged(session *models.TaskSession, backup resumeCredentialSnapshotBackup) bool {
	if session == nil || session.Metadata == nil {
		return backup.present
	}
	value, present := session.Metadata[models.SessionMetaKeyGitCredentialSnapshot]
	if present != backup.present {
		return true
	}
	if !present {
		return false
	}
	return !reflect.DeepEqual(value, backup.value)
}

func resumeCredentialSnapshotBackupIfPersisted(
	persisted bool,
	backup resumeCredentialSnapshotBackup,
) *resumeCredentialSnapshotBackup {
	if !persisted {
		return nil
	}
	return &backup
}

// resolveAllRepoInfo returns the resolved repository info for every repository
// linked to the task, ordered by Position. Returns a single-element slice for
// single-repo tasks and an empty slice for repo-less tasks (e.g. quick chat).
// Each entry has LocalPath populated, cloning provider-backed repos on demand.
func (e *Executor) resolveAllRepoInfo(ctx context.Context, taskID string) ([]*repoInfo, error) {
	return e.resolveAllRepoInfoForSession(ctx, taskID, "")
}

func (e *Executor) resolveAllRepoInfoForSession(
	ctx context.Context, taskID, sessionID string,
) ([]*repoInfo, error) {
	taskRepos, err := e.repo.ListTaskRepositories(ctx, taskID)
	if err != nil {
		e.logger.Error("failed to list task repositories",
			zap.String("task_id", taskID),
			zap.Error(err))
		return nil, err
	}
	if len(taskRepos) == 0 {
		return nil, nil
	}
	out := make([]*repoInfo, 0, len(taskRepos))
	for _, tr := range taskRepos {
		info, resolveErr := e.resolveTaskRepoInfoForSession(ctx, sessionID, tr)
		if resolveErr != nil {
			return nil, resolveErr
		}
		out = append(out, info)
	}
	return out, nil
}

// resolveTaskRepoInfo turns a TaskRepository row into a fully-resolved repoInfo
// (loads the Repository entity, clones if necessary, fills defaults).
func (e *Executor) resolveTaskRepoInfo(ctx context.Context, tr *models.TaskRepository) (*repoInfo, error) {
	return e.resolveTaskRepoInfoForSession(ctx, "", tr)
}

func (e *Executor) resolveTaskRepoInfoForSession(
	ctx context.Context, sessionID string, tr *models.TaskRepository,
) (*repoInfo, error) {
	options, err := models.GetRepositoryCheckoutOptions(tr.Metadata)
	if err != nil {
		return nil, err
	}
	info := &repoInfo{
		CheckoutOptions:            options,
		TaskRepositoryID:           tr.ID,
		TaskRepositoryUpdatedAt:    tr.UpdatedAt,
		RepositoryID:               tr.RepositoryID,
		BaseBranch:                 tr.BaseBranch,
		BaseBranchFallbackPolicy:   models.ResolveAttachmentBaseBranchFallbackPolicy(tr.Metadata, tr.BaseBranch),
		IntegrationRef:             tr.BranchPolicyPullRequestTarget,
		CheckoutBranch:             tr.CheckoutBranch,
		PRNumber:                   prNumberFromMetadata(tr.Metadata),
		Position:                   tr.Position,
		WorkspaceRelativePath:      tr.WorkspaceRelativePath,
		InheritedCheckoutReuseOnly: models.TaskRepositoryInheritedCheckoutReuseOnly(tr.Metadata),
	}
	if binding, found, err := models.LoadRemoteContribution(tr.Metadata); err != nil {
		return nil, fmt.Errorf("load remote contribution for task repository %q: %w", tr.ID, err)
	} else if found {
		if tr.BaseBranch != "" && tr.BaseBranch != binding.BaseBranch {
			e.logger.Debug("reconciling remote contribution base branch with task repository",
				zap.String("task_repository_id", tr.ID),
				zap.String("old_base_branch", binding.BaseBranch),
				zap.String("new_base_branch", tr.BaseBranch))
			binding.BaseBranch = tr.BaseBranch
		}
		if tr.CheckoutBranch != "" && tr.CheckoutBranch != binding.HeadBranch {
			return nil, fmt.Errorf("task repository %q checkout branch does not match remote contribution", tr.ID)
		}
		info.RemoteContribution = &binding
		info.BaseBranch = binding.BaseBranch
		info.BaseBranchFallbackPolicy = models.BaseBranchFallbackPolicyStrict
		info.CheckoutBranch = binding.HeadBranch
	}
	if destination, found, err := models.LoadContributionDestination(tr.Metadata); err != nil {
		return nil, fmt.Errorf("load contribution destination for task repository %q: %w", tr.ID, err)
	} else if found {
		info.ContributionDestination = &destination
	}
	if target, found, err := models.LoadComparisonTarget(tr.Metadata); err != nil {
		return nil, fmt.Errorf("load comparison target for task repository %q: %w", tr.ID, err)
	} else if found {
		info.ComparisonTarget = &target
	}
	if info.RepositoryID == "" {
		return info, nil
	}
	repo, err := e.repo.GetRepository(ctx, info.RepositoryID)
	if err != nil {
		e.logger.Error("failed to get repository",
			zap.String("repository_id", info.RepositoryID),
			zap.Error(err))
		return nil, err
	}
	if err := e.resolvePRBaseForLaunch(ctx, tr, repo, info); err != nil {
		return nil, err
	}

	// Task checkout modes select a separate cache without rewriting the repository record.
	repoCopy := *repo
	repo = &repoCopy
	remoteRefState, err := e.ensureTaskCheckoutPath(ctx, tr.TaskID, sessionID, repo, options)
	if err != nil {
		return nil, err
	}
	info.RemoteRefState = remoteRefState

	// Backfill default_branch from the local clone when missing. This fires for
	// two cases: (1) a freshly cloned provider-backed repo whose row was created
	// without an upstream-derived value (e.g. the MCP create_task path that
	// takes a bare github URL), and (2) an already-cloned row that escaped a
	// prior backfill (e.g. a launch that ran before this code existed). Without
	// this, the BaseBranch fallback below stays empty and surfaces to the user
	// as "base branch does not exist" from worktree.Manager.Create.
	e.backfillRepoDefaultBranch(ctx, repo, repo.LocalPath)

	info.Repository = repo
	info.RepositoryPath = repo.LocalPath
	info.WorktreeBranchPrefix = repo.WorktreeBranchPrefix
	info.WorktreeBranchTemplate = repo.WorktreeBranchTemplate
	if tr.BranchPolicyBranchTemplate != "" {
		info.WorktreeBranchTemplate = tr.BranchPolicyBranchTemplate
	}
	info.PullBeforeWorktree = repo.PullBeforeWorktree
	if info.BaseBranch == "" && repo.DefaultBranch != "" && info.PRNumber == 0 {
		// A PR-linked attachment may defer its base until the provider target
		// resolves. Falling back to the repository default here would launch on
		// the wrong integration target if that lookup failed.
		info.BaseBranch = repo.DefaultBranch
	}
	if info.IntegrationRef == "" {
		info.IntegrationRef = info.BaseBranch
	}
	if repo.SourceType != sourceTypeLocal {
		info.RefreshManagedClone = func(refreshCtx context.Context) error {
			return e.refreshManagedClone(refreshCtx, tr.TaskID, sessionID, repo, info, options)
		}
	}
	if info.PullBeforeWorktree {
		refreshRequired, refreshErr := e.shouldRefreshRepositoryForSession(ctx, repo)
		if refreshErr != nil {
			return nil, refreshErr
		}
		if !refreshRequired {
			return info, nil
		}
		info.RefreshRepository = func(refreshCtx context.Context) error {
			return e.refreshManagedRepositoryForSession(
				refreshCtx, tr.TaskID, sessionID, repo, info.PRNumber, info.CheckoutBranch, "", options,
			)
		}
		info.RefreshRepositoryWithState = func(refreshCtx context.Context) (repoclone.RemoteRefState, error) {
			return e.refreshManagedRepositoryForSessionWithState(
				refreshCtx, tr.TaskID, sessionID, repo, info.PRNumber, info.CheckoutBranch, "", options,
			)
		}
	}
	return info, nil
}

func (e *Executor) resolvePRBaseForLaunch(
	ctx context.Context, tr *models.TaskRepository, repo *models.Repository, info *repoInfo,
) error {
	if models.HasManualBaseBranchOverride(tr.Metadata) {
		return nil
	}
	expected, err := applyExpectedPRComparisonTarget(tr.ID, info)
	if err != nil {
		return err
	}
	if e.prBaseResolver == nil || info.PRNumber <= 0 || !isGitHubRepository(repo) {
		return nil
	}
	lookup := PRBaseLookup{
		TaskID: tr.TaskID, TaskRepositoryID: tr.ID, RepositoryID: tr.RepositoryID,
		Number: info.PRNumber, CheckoutBranch: info.CheckoutBranch,
		AttachedOwner: repo.ProviderOwner, AttachedRepository: repo.ProviderName,
		Target: expected,
	}
	resolved, err := e.prBaseResolver.ResolvePRBase(ctx, repo.WorkspaceID, lookup)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		if expected == nil && isUnusablePRBaseAssociation(err) {
			return fmt.Errorf("resolve PR base for task repository %q: %w", tr.ID, err)
		}
		e.logger.Debug("could not resolve live pull request base branch",
			zap.String("task_id", tr.TaskID),
			zap.Int("pr_number", info.PRNumber),
			zap.Error(err))
		return nil
	}
	if err := resolved.Validate(); err != nil {
		e.logger.Warn("live pull request base identity mismatch",
			zap.String("task_repository_id", tr.ID),
			zap.Int("pr_number", info.PRNumber),
			zap.String("mismatch_reason", string(prBaseMismatchInvalidResolvedBase)))
		if expected == nil {
			return NewPRBaseResolutionError(err, false, true)
		}
		return nil
	}
	attachedRepository, hasAttachedRepository := githubComparisonRepositoryFromRepository(repo)
	headRepository := attachedRepository
	hasHeadRepository := hasAttachedRepository
	if info.RemoteContribution != nil {
		headRepository, hasHeadRepository = normalizeGitHubComparisonRepository(info.RemoteContribution.SourceRepository)
	}
	validIdentity, mismatchReason := validPRBaseIdentity(resolved, info.PRNumber, info.CheckoutBranch, expected,
		attachedRepository, hasAttachedRepository, headRepository, hasHeadRepository, info.RemoteContribution != nil)
	if !validIdentity {
		e.logger.Warn("live pull request base identity mismatch",
			zap.String("task_repository_id", tr.ID),
			zap.Int("pr_number", info.PRNumber),
			zap.String("mismatch_reason", string(mismatchReason)))
		if expected == nil {
			return NewPRBaseResolutionError(errors.New("pull request identity did not match the task repository binding"), false, true)
		}
		return nil
	}
	if resolved.Target.TargetBranch != tr.BaseBranch {
		e.logger.Info("pull request base branch changed since task creation",
			zap.String("task_id", tr.TaskID),
			zap.Int("pr_number", info.PRNumber),
			zap.String("old_base_branch", tr.BaseBranch),
			zap.String("new_base_branch", resolved.Target.TargetBranch))
	}
	info.PRBase = &resolved
	info.BaseBranch = resolved.Target.TargetBranch
	if expected != nil || !models.ComparisonTargetRepositoriesEqual(attachedRepository, resolved.Target.TargetRepository) {
		info.QualifiedPRBase = &resolved
		info.ComparisonTarget = &resolved.Target
	}
	if info.RemoteContribution != nil {
		info.RemoteContribution.BaseBranch = resolved.Target.TargetBranch
	}
	return nil
}

func applyExpectedPRComparisonTarget(
	taskRepositoryID string, info *repoInfo,
) (*models.ComparisonTarget, error) {
	if info.ComparisonTarget == nil {
		return nil, nil
	}
	target := *info.ComparisonTarget
	if err := target.Validate(); err != nil {
		return nil, fmt.Errorf("invalid PR comparison target for task repository %q: %w", taskRepositoryID, err)
	}
	if info.PRNumber > 0 && target.Number != info.PRNumber {
		return nil, fmt.Errorf("PR comparison target number does not match task repository %q", taskRepositoryID)
	}
	if info.CheckoutBranch != "" && target.HeadBranch != info.CheckoutBranch {
		return nil, fmt.Errorf("PR comparison target head branch does not match task repository %q", taskRepositoryID)
	}
	if target.Provider != models.ComparisonTargetProviderGitHub || target.Kind != models.ComparisonTargetKindPullRequest {
		return nil, nil
	}
	if info.PRNumber == 0 {
		info.PRNumber = target.Number
	}
	base := models.PRBase{Target: target}
	info.PRBase = &base
	info.QualifiedPRBase = &base
	info.BaseBranch = target.TargetBranch
	if info.RemoteContribution != nil {
		info.RemoteContribution.BaseBranch = target.TargetBranch
	}
	return &target, nil
}

func isUnusablePRBaseAssociation(err error) bool {
	var knownCrossRepository interface{ KnownCrossRepository() bool }
	if errors.As(err, &knownCrossRepository) && knownCrossRepository.KnownCrossRepository() {
		return true
	}
	var invalidAssociation interface{ InvalidAssociation() bool }
	return errors.As(err, &invalidAssociation) && invalidAssociation.InvalidAssociation()
}

type prBaseIdentityMismatchReason string

const (
	prBaseMismatchPRNumber            prBaseIdentityMismatchReason = "pr_number_mismatch"
	prBaseMismatchProvider            prBaseIdentityMismatchReason = "provider_mismatch"
	prBaseMismatchKind                prBaseIdentityMismatchReason = "kind_mismatch"
	prBaseMismatchHeadBranch          prBaseIdentityMismatchReason = "head_branch_mismatch"
	prBaseMismatchRepositoryIdentity  prBaseIdentityMismatchReason = "repository_identity_missing"
	prBaseMismatchHeadRepository      prBaseIdentityMismatchReason = "head_repository_mismatch"
	prBaseMismatchTargetRepository    prBaseIdentityMismatchReason = "target_repository_mismatch"
	prBaseMismatchCheckoutBranch      prBaseIdentityMismatchReason = "checkout_branch_required"
	prBaseMismatchComparisonTarget    prBaseIdentityMismatchReason = "comparison_target_mismatch"
	prBaseMismatchInvalidResolvedBase prBaseIdentityMismatchReason = "invalid_resolved_pr_base"
)

func validPRBaseIdentity(
	base models.PRBase, number int, checkoutBranch string,
	expected *models.ComparisonTarget,
	attachedRepository models.ComparisonTargetRepository, hasAttachedRepository bool,
	headRepository models.ComparisonTargetRepository, hasHeadRepository bool,
	contribution bool,
) (bool, prBaseIdentityMismatchReason) {
	target := base.Target
	if target.Number != number {
		return false, prBaseMismatchPRNumber
	}
	if target.Provider != models.ComparisonTargetProviderGitHub {
		return false, prBaseMismatchProvider
	}
	if target.Kind != models.ComparisonTargetKindPullRequest {
		return false, prBaseMismatchKind
	}
	if checkoutBranch != "" && target.HeadBranch != checkoutBranch {
		return false, prBaseMismatchHeadBranch
	}
	attachedRepository = normalizePRBaseHeadAlias(base, attachedRepository)
	headRepository = normalizePRBaseHeadAlias(base, headRepository)
	if expected != nil {
		copy := *expected
		copy.HeadRepository = normalizePRBaseHeadAlias(base, copy.HeadRepository)
		expected = &copy
	}
	if expected != nil || contribution {
		return validBoundPRBaseIdentity(target, expected, attachedRepository, hasAttachedRepository,
			headRepository, hasHeadRepository, contribution)
	}
	return validUnboundPRBaseIdentity(target, checkoutBranch, attachedRepository, hasAttachedRepository,
		headRepository, hasHeadRepository)
}

// normalizePRBaseHeadAlias recognizes only the alias pair returned for this live
// head repository. Stored identities and unrelated repository IDs stay intact.
func normalizePRBaseHeadAlias(base models.PRBase, repository models.ComparisonTargetRepository) models.ComparisonTargetRepository {
	head := base.Target.HeadRepository
	if base.HeadRepositoryNodeID != "" && head.ProviderID != "" &&
		repository.ProviderID == base.HeadRepositoryNodeID &&
		strings.EqualFold(repository.Host, head.Host) && strings.EqualFold(repository.Path, head.Path) {
		repository.ProviderID = head.ProviderID
	}
	return repository
}

func validBoundPRBaseIdentity(
	target models.ComparisonTarget, expected *models.ComparisonTarget,
	attachedRepository models.ComparisonTargetRepository, hasAttachedRepository bool,
	headRepository models.ComparisonTargetRepository, hasHeadRepository, contribution bool,
) (bool, prBaseIdentityMismatchReason) {
	if !hasAttachedRepository || !hasHeadRepository ||
		!models.ComparisonTargetRepositoriesEqual(target.HeadRepository, headRepository) {
		if !hasAttachedRepository || !hasHeadRepository {
			return false, prBaseMismatchRepositoryIdentity
		}
		return false, prBaseMismatchHeadRepository
	}
	if contribution && !models.ComparisonTargetRepositoriesEqual(target.TargetRepository, attachedRepository) {
		return false, prBaseMismatchTargetRepository
	}
	if expected == nil {
		return true, ""
	}
	if !expected.ChangeIdentityEqual(target) || expected.HeadBranch != target.HeadBranch ||
		!models.ComparisonTargetRepositoriesEqual(expected.HeadRepository, target.HeadRepository) {
		return false, prBaseMismatchComparisonTarget
	}
	return true, ""
}

func validUnboundPRBaseIdentity(
	target models.ComparisonTarget, checkoutBranch string,
	attachedRepository models.ComparisonTargetRepository, hasAttachedRepository bool,
	headRepository models.ComparisonTargetRepository, hasHeadRepository bool,
) (bool, prBaseIdentityMismatchReason) {
	if !hasAttachedRepository || !hasHeadRepository {
		return false, prBaseMismatchRepositoryIdentity
	}
	if models.ComparisonTargetRepositoriesEqual(target.TargetRepository, attachedRepository) {
		if models.ComparisonTargetRepositoriesEqual(target.HeadRepository, attachedRepository) {
			return true, ""
		}
		if checkoutBranch != "" {
			return true, ""
		}
		return false, prBaseMismatchCheckoutBranch
	}
	// Fork-attached legacy tasks bind the attached repository to the PR head.
	if models.ComparisonTargetRepositoriesEqual(target.HeadRepository, headRepository) {
		return true, ""
	}
	return false, prBaseMismatchHeadRepository
}

func githubComparisonRepositoryFromRepository(repo *models.Repository) (models.ComparisonTargetRepository, bool) {
	if repo == nil {
		return models.ComparisonTargetRepository{}, false
	}
	owner := strings.TrimSpace(repo.ProviderOwner)
	if owner == "" {
		owner = strings.TrimSpace(repo.ProviderScope)
	}
	name := strings.TrimSpace(repo.ProviderName)
	if name == "" {
		name = strings.TrimSpace(repo.Name)
	}
	host := strings.TrimSpace(repo.ProviderHost)
	if host == "" {
		host = defaultGitHubHost
	}
	return normalizeGitHubComparisonRepository(models.ComparisonTargetRepository{
		Host: host, Path: owner + "/" + name, ProviderID: strings.TrimSpace(repo.ProviderRepoID),
	})
}

func normalizeGitHubComparisonRepository(repository models.ComparisonTargetRepository) (models.ComparisonTargetRepository, bool) {
	host, err := githubhost.Parse(strings.TrimSpace(repository.Host))
	if err != nil {
		return models.ComparisonTargetRepository{}, false
	}
	parts := strings.Split(strings.Trim(strings.TrimSpace(repository.Path), "/"), "/")
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return models.ComparisonTargetRepository{}, false
	}
	owner, name := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	repository.Host = host.String()
	repository.Path = owner + "/" + name
	repository.RemoteURL = fmt.Sprintf("%s/%s/%s.git", host.WebURL(), owner, name)
	return repository, true
}

func hasProviderRepositoryIdentity(repo *models.Repository) bool {
	if repo == nil {
		return false
	}
	return (strings.TrimSpace(repo.ProviderOwner) != "" && strings.TrimSpace(repo.ProviderName) != "") ||
		(strings.TrimSpace(repo.ProviderScope) != "" && strings.TrimSpace(repo.ProviderRepoID) != "")
}

func (e *Executor) shouldRefreshRepositoryForSession(
	ctx context.Context, repo *models.Repository,
) (bool, error) {
	if repo == nil || repo.SourceType == sourceTypeLocal {
		return false, nil
	}
	provider := strings.ToLower(strings.TrimSpace(repo.Provider))
	if provider == gitLabProviderID {
		return hasProviderRepositoryIdentity(repo), nil
	}
	if !isGitHubRepository(repo) {
		return isPluginManagedRepository(repo), nil
	}
	policy := TaskGitCredentialPolicy{Mode: taskGitCredentialsModeManaged}
	if e.githubCredentialPolicyResolver != nil {
		resolved, err := e.githubCredentialPolicyResolver.ResolveTaskGitCredentialPolicy(ctx, repo.WorkspaceID)
		if err != nil {
			return false, fmt.Errorf("resolve task Git credential policy: %w", err)
		}
		policy = resolved
	}
	return policy.Mode != taskGitCredentialsModeExecutor, nil
}

// refreshManagedClone updates a clone that Kandev created, including the files
// of the base branch, which are read without credentials afterwards. Where the
// workspace leaves Git credentials to the executor, the backend uses its own
// Git configuration, as it did for the clone.
func (e *Executor) refreshManagedClone(
	ctx context.Context, taskID, sessionID string, repo *models.Repository, info *repoInfo, options *models.RepositoryCheckoutOptions,
) error {
	withProvider, err := e.shouldRefreshRepositoryForSession(ctx, repo)
	if err != nil {
		return err
	}
	if withProvider {
		return e.refreshManagedRepositoryForSession(ctx, taskID, sessionID, repo, info.PRNumber, info.CheckoutBranch, info.BaseBranch, options)
	}
	return devcontainer.Fetch(ctx, repo.LocalPath, info.BaseBranch)
}

func isPluginManagedRepository(repo *models.Repository) bool {
	if repo == nil || repo.SourceType == sourceTypeLocal || !hasProviderRepositoryIdentity(repo) {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(repo.Provider)) {
	case "", gitHubProviderID, gitLabProviderID:
		return false
	default:
		return true
	}
}

func (e *Executor) refreshManagedRepositoryForSession(
	ctx context.Context, taskID, sessionID string, repo *models.Repository, prNumber int, checkoutBranch, filesOfBranch string, options ...*models.RepositoryCheckoutOptions,
) error {
	_, err := e.refreshManagedRepositoryForSessionWithState(
		ctx, taskID, sessionID, repo, prNumber, checkoutBranch, filesOfBranch, options...,
	)
	return err
}

func (e *Executor) refreshManagedRepositoryForSessionWithState(
	ctx context.Context, taskID, sessionID string, repo *models.Repository, prNumber int, checkoutBranch, filesOfBranch string, options ...*models.RepositoryCheckoutOptions,
) (repoclone.RemoteRefState, error) {
	if e.repoCloner == nil || repo.LocalPath == "" {
		return repoclone.RemoteRefStateUnknown, errors.New("managed repository refresh is unavailable")
	}
	cloneURL := repositoryCloneURL(repo)
	if cloneURL == "" {
		var err error
		cloneURL, err = e.repoCloner.BuildCloneURLWithHost(
			ctx, repo.Provider, repo.ProviderHost, repo.ProviderOwner, repo.ProviderName,
		)
		if err != nil || cloneURL == "" {
			return repoclone.RemoteRefStateUnknown, ErrNoCloneURL
		}
	}
	credentialOrigin, token := "", ""
	provider := strings.ToLower(strings.TrimSpace(repo.Provider))
	if provider == gitLabProviderID && e.gitlabCredentials != nil {
		var err error
		credentialOrigin, token, err = e.gitlabCredentials.ResolveGitLabExecutionCredentials(ctx, repo.WorkspaceID)
		if err != nil {
			return repoclone.RemoteRefStateUnknown, fmt.Errorf("resolve GitLab refresh credentials: %w", err)
		}
	}
	request := repositoryGitCredentialRequest(taskID, sessionID, repo, cloneURL)
	request.FilesOfBranch = filesOfBranch
	if len(options) > 0 {
		request.CheckoutOptions = options[0]
	}
	if isGitHubRepository(repo) {
		request.PRNumber = prNumber
		request.CheckoutBranch = checkoutBranch
	}
	if stateCloner, ok := e.repoCloner.(remoteStateRepoCloner); ok {
		state, err := stateCloner.RefreshWorkspaceRepositoryWithCredentialRequestAndState(
			ctx, request, repo.LocalPath, credentialOrigin, token,
		)
		if err != nil {
			return repoclone.RemoteRefStateUnknown, fmt.Errorf("refresh repository before worktree: %w", err)
		}
		return state, nil
	}
	if err := e.repoCloner.RefreshWorkspaceRepositoryWithCredentialRequest(
		ctx, request, repo.LocalPath, credentialOrigin, token,
	); err != nil {
		return repoclone.RemoteRefStateUnknown, fmt.Errorf("refresh repository before worktree: %w", err)
	}
	return repoclone.RemoteRefStateHasRefs, nil
}

// ensureRepoLocalPath re-clones a repo's local checkout in place when it's
// missing or has gone stale (moved, deleted, or never actually a git repo —
// e.g. a leftover placeholder directory), but ONLY for genuinely
// provider-backed repositories: SourceType must not be "local" and both
// ProviderOwner/ProviderName must be set. A repo can carry those provider
// fields (the origin it was imported from) while still being a local
// checkout the user manages themselves; re-cloning over such a repo would
// silently redirect future launches away from the user's saved path. Mutates
// repo.LocalPath only when the clone actually returns a path — never blanks
// an already-set one.
func (e *Executor) ensureRepoLocalPath(ctx context.Context, repo *models.Repository) error {
	return e.ensureRepoLocalPathForSession(ctx, "", "", repo)
}

func (e *Executor) ensureRepoLocalPathForSession(
	ctx context.Context, taskID, sessionID string, repo *models.Repository,
) error {
	_, err := e.ensureRepoLocalPathForSessionAndState(ctx, taskID, sessionID, repo)
	return err
}

func (e *Executor) ensureRepoLocalPathForSessionAndState(
	ctx context.Context, taskID, sessionID string, repo *models.Repository,
) (repoclone.RemoteRefState, error) {
	if repo.SourceType == sourceTypeLocal {
		if repo.LocalPath == "" || e.repoCloner == nil {
			return repoclone.RemoteRefStateUnknown, nil
		}
		stateCloner, ok := e.repoCloner.(localRemoteStateRepoCloner)
		if !ok {
			return repoclone.RemoteRefStateUnknown, nil
		}
		state, err := stateCloner.InspectLocalRepositoryRemoteRefState(ctx, repo.LocalPath)
		if err != nil {
			// Local repositories historically support offline launch. Preserve
			// that behavior when an origin is missing or temporarily
			// unreachable; unknown state never authorizes empty-remote bootstrap.
			e.logger.Debug("could not inspect local repository remote refs",
				zap.String("repository_id", repo.ID),
				zap.String("local_path", repo.LocalPath),
				zap.Error(err))
			return repoclone.RemoteRefStateUnknown, nil
		}
		return state, nil
	}
	if !hasProviderRepositoryIdentity(repo) {
		return repoclone.RemoteRefStateUnknown, nil
	}
	if repo.LocalPath != "" && isLocalGitRepo(repo.LocalPath) &&
		(e.repoCloner == nil || !e.repoCloner.ShouldRecloneForWorkspace(repo.WorkspaceID, repo.LocalPath)) {
		return repoclone.RemoteRefStateUnknown, e.reconcileGitHubCheckoutOrigin(ctx, repo, repo.LocalPath)
	}
	localPath, state, cloneErr := e.ensureRepoClonedForSessionAndState(ctx, taskID, sessionID, repo)
	if cloneErr != nil {
		return state, cloneErr
	}
	if localPath != "" {
		repo.LocalPath = localPath
	}
	return state, nil
}

// ensureRepoCloned clones a provider-backed repository to local disk and updates its local path in the database.
// Returns the local path on success, or empty string if no cloner is configured.
func (e *Executor) ensureRepoCloned(ctx context.Context, repo *models.Repository) (string, error) {
	return e.ensureRepoClonedForSession(ctx, "", "", repo)
}

func (e *Executor) ensureRepoClonedForSession(
	ctx context.Context, taskID, sessionID string, repo *models.Repository,
) (string, error) {
	path, _, err := e.ensureRepoClonedForSessionAndState(ctx, taskID, sessionID, repo)
	return path, err
}

func (e *Executor) ensureRepoClonedForSessionAndState(
	ctx context.Context, taskID, sessionID string, repo *models.Repository,
) (string, repoclone.RemoteRefState, error) {
	if e.repoCloner == nil {
		e.logger.Warn("repository has no local path and no cloner configured",
			zap.String("repository_id", repo.ID),
			zap.String("provider", repo.Provider),
			zap.String("owner", repo.ProviderOwner),
			zap.String("name", repo.ProviderName))
		return "", repoclone.RemoteRefStateUnknown, nil
	}

	// RemoteURL is the canonical provider-declared transport. In particular,
	// plugin providers may use a path shape that cannot be reconstructed from
	// owner/name. Only derive a URL for legacy rows that do not have one.
	cloneURL := strings.TrimSpace(repo.RemoteURL)
	if cloneURL == "" {
		var urlErr error
		cloneURL, urlErr = e.repoCloner.BuildCloneURLWithHost(
			ctx, repo.Provider, repo.ProviderHost, repo.ProviderOwner, repo.ProviderName,
		)
		if urlErr != nil || cloneURL == "" {
			return "", repoclone.RemoteRefStateUnknown, ErrNoCloneURL
		}
	}

	e.logger.Info("cloning provider-backed repository for local execution",
		zap.String("repository_id", repo.ID),
		zap.String("repo", repo.ProviderOwner+"/"+repo.ProviderName))

	localPath, state, err := e.ensureClonedWithWorkspaceAuthForSessionAndState(ctx, taskID, sessionID, repo, cloneURL)
	if err != nil {
		e.logger.Error("failed to clone repository",
			zap.String("repository_id", repo.ID),
			zap.String("repo", repo.ProviderOwner+"/"+repo.ProviderName),
			zap.Error(err))
		return "", state, err
	}

	// Persist the local path before reconciliation so a remote-update failure
	// does not discard a completed clone and force a re-clone on every retry.
	if e.repoUpdater != nil && localPath != "" {
		if updateErr := e.repoUpdater.UpdateRepositoryLocalPath(ctx, repo.ID, localPath); updateErr != nil {
			e.logger.Warn("failed to update repository local path after clone",
				zap.String("repository_id", repo.ID),
				zap.String("local_path", localPath),
				zap.Error(updateErr))
			// Non-fatal: the clone succeeded, we can use the path
		}
	}
	if err := e.reconcileGitHubCheckoutOrigin(ctx, repo, localPath); err != nil {
		return "", state, err
	}

	// Note: default_branch backfill is intentionally driven from
	// resolveTaskRepoInfo (the caller), not here. That way it also runs for
	// rows whose local_path was already populated by a prior launch but whose
	// default_branch was never persisted (e.g. rows created before the
	// backfill existed).

	return localPath, state, nil
}

func (e *Executor) reconcileGitHubCheckoutOrigin(
	ctx context.Context, repo *models.Repository, localPath string,
) error {
	if e.repoCloner == nil || localPath == "" || !isGitHubRepository(repo) {
		return nil
	}
	policy := TaskGitCredentialPolicy{Mode: taskGitCredentialsModeManaged}
	if e.githubCredentialPolicyResolver != nil {
		resolved, err := e.githubCredentialPolicyResolver.ResolveTaskGitCredentialPolicy(ctx, repo.WorkspaceID)
		if err != nil {
			return fmt.Errorf("resolve task Git credential policy: %w", err)
		}
		policy = resolved
	}
	originURL, err := gitHubCheckoutOriginURL(ctx, repo, policy, e.repoCloner)
	if err != nil {
		return err
	}
	if err := e.repoCloner.SetOriginURL(ctx, localPath, originURL); err != nil {
		return fmt.Errorf("set GitHub checkout origin: %w", err)
	}
	return nil
}

func isGitHubRepository(repo *models.Repository) bool {
	if repo == nil || repo.ProviderOwner == "" || repo.ProviderName == "" {
		return false
	}
	// Provider == "" is treated as GitHub for legacy rows imported before
	// provider tagging; this matches the clone URL fallback convention.
	return repo.Provider == "" || strings.EqualFold(repo.Provider, "github")
}

func gitHubCheckoutOriginURL(
	ctx context.Context, repo *models.Repository, policy TaskGitCredentialPolicy, cloner RepoCloner,
) (string, error) {
	if policy.Mode == taskGitCredentialsModeExecutor {
		originURL, err := cloner.BuildCloneURLWithHost(
			ctx, repo.Provider, repo.ProviderHost, repo.ProviderOwner, repo.ProviderName,
		)
		if err != nil {
			return "", fmt.Errorf("build executor GitHub checkout origin: %w", err)
		}
		if originURL == "" {
			return "", errors.New("build executor GitHub checkout origin: empty URL")
		}
		return originURL, nil
	}
	originURL, err := repoclone.CloneURLWithHost(
		repo.Provider, repo.ProviderHost, repo.ProviderOwner, repo.ProviderName, repoclone.ProtocolHTTPS,
	)
	if err != nil {
		return "", fmt.Errorf("build managed GitHub checkout origin: %w", err)
	}
	return originURL, nil
}

// EnsureRepositoryCloned is the host-materialization seam for provider-backed
// repositories. Authentication and clone-url construction deliberately remain
// inside Executor so callers never receive credentials or construct git calls.
func (e *Executor) EnsureRepositoryCloned(ctx context.Context, repo *models.Repository) (string, error) {
	if repo == nil {
		return "", errors.New("repository is required")
	}
	if repo.LocalPath != "" {
		return repo.LocalPath, nil
	}
	path, err := e.ensureRepoClonedForSession(ctx, "", "", repo)
	if err == nil && path != "" {
		repo.LocalPath = path
	}
	return path, err
}

// EnsureRepositoryClonedForSession materializes a provider repository with
// exact task/session scope for plugin credential resolution.
func (e *Executor) EnsureRepositoryClonedForSession(ctx context.Context, taskID, sessionID string, repo *models.Repository) (string, error) {
	if repo == nil {
		return "", errors.New("repository is required")
	}
	return e.materializeHostAttachment(ctx, taskID, sessionID, repo)
}

// backfillRepoDefaultBranch populates repo.DefaultBranch from the local clone
// (in memory + DB) when it's empty. Best-effort: on any failure we log and
// continue, since the launch still has the legacy worktree-manager fallback
// to fall back on if it can find a branch by another route.
func (e *Executor) backfillRepoDefaultBranch(ctx context.Context, repo *models.Repository, localPath string) {
	if repo.DefaultBranch != "" || localPath == "" {
		return
	}
	detected, err := gitref.DefaultBranchOrEmpty(localPath)
	if err != nil || detected == "" {
		e.logger.Debug("could not detect default branch from clone; leaving empty",
			zap.String("repository_id", repo.ID),
			zap.String("local_path", localPath),
			zap.Error(err))
		return
	}
	repo.DefaultBranch = detected
	if e.repoUpdater == nil {
		return
	}
	if updateErr := e.repoUpdater.UpdateRepositoryDefaultBranch(ctx, repo.ID, detected); updateErr != nil {
		e.logger.Warn("failed to persist detected default branch after clone",
			zap.String("repository_id", repo.ID),
			zap.String("default_branch", detected),
			zap.Error(updateErr))
	}
}

// persistLaunchState updates the session record after a successful agent launch.
// The executors_running row is now written by the lifecycle manager itself in
// lockstep with executionStore.Add (see lifecycle.persistExecutorRunning) — this
// function no longer touches it. The lifecycle manager also owns the columns
// that used to live on task_sessions (agent_execution_id, container_id); the
// orchestrator stops writing them so the only remaining source of truth is
// executors_running.
//
// What remains here: state transitions (e.g., STARTING) and prepare-result
// metadata merge, both of which are session-row concerns the lifecycle manager
// doesn't know about.
func (e *Executor) persistLaunchState(ctx context.Context, taskID, sessionID string, session *models.TaskSession, resp *LaunchAgentResponse, startAgent bool, expectedState models.TaskSessionState, now time.Time) error {
	if startAgent {
		session.State = models.TaskSessionStateStarting
		if models.StringFromAny(session.Metadata[models.SessionMetaKeyAgentStartAttemptID]) == "" {
			claimAgentStartAttempt(session)
		}
	}
	session.ErrorMessage = ""
	session.UpdatedAt = now

	// Merge prepare result into session metadata synchronously so it survives
	// the UpdateTaskSession write (which would otherwise clobber it if the async
	// handlePrepareCompleted event handler hasn't run yet).
	if resp.PrepareResult != nil && resp.PrepareResult.Success {
		if session.Metadata == nil {
			session.Metadata = make(map[string]interface{})
		}
		session.Metadata["prepare_result"] = buildPrepareResultMetadata(resp.PrepareResult)
	}

	var updateErr error
	if startAgent {
		updateErr = e.updateSessionStarting(ctx, taskID, session, expectedState, true)
	} else {
		updateErr = e.persistSessionFullRowIfCurrentState(ctx, session, expectedState)
	}
	if updateErr != nil {
		if startAgent && errors.Is(updateErr, errSessionAdvancedToRunning) {
			if resp.PrepareResult == nil || !resp.PrepareResult.Success {
				return nil
			}
			return e.repo.SetSessionMetadataKey(
				ctx,
				sessionID,
				"prepare_result",
				buildPrepareResultMetadata(resp.PrepareResult),
			)
		}
		if IsSessionStateSwitched(updateErr) {
			e.logger.Info("launch superseded by a concurrent workflow session switch",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(updateErr))
			return updateErr
		}
		e.logger.Error("failed to update agent session after launch",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(updateErr))
		return updateErr
	}
	return nil
}

// buildPrepareResultMetadata serializes a prepare result for storage in session metadata.
// Uses lifecycle.SerializePrepareResult which is shared with the event handler.
func buildPrepareResultMetadata(result *lifecycle.EnvPrepareResult) map[string]interface{} {
	return lifecycle.SerializePrepareResult(result)
}

// ResumeOptions controls explicit recovery behavior for a session resume.
// Branch replacement is intentionally opt-in; ordinary resume preserves the
// original worktree branch and reports when it is unrecoverable.
type ResumeSettingsPolicy string

const (
	// ResumeSettingsPolicyStrict is the zero-value policy used by every ordinary
	// and legacy resume caller.
	ResumeSettingsPolicyStrict ResumeSettingsPolicy = ""
	// ResumeSettingsPolicyProviderRestored keeps the provider's existing model
	// and mode for one explicitly admitted recovery attempt.
	ResumeSettingsPolicyProviderRestored ResumeSettingsPolicy = "provider_restored"
)

type ResumeOptions struct {
	// DeliveryJournalSetAsideID replaces a damaged delivery journal. It is set only by
	// an explicit user Resume and moves the conversation to a successor generation.
	DeliveryJournalSetAsideID    string
	RequiredNativeConversationID string
	InterruptedSubmissionID      string
	InterruptedStreamID          string
	InterruptedHarnessGeneration uint64
	// CandidateExecutionID pins a restart-only restore process to the durable
	// checkpoint allocated before lifecycle launch side effects.
	CandidateExecutionID string
	// OnExecutionAllocated is runtime-only and advances the exact restore
	// checkpoint before lifecycle can load the native conversation.
	OnExecutionAllocated func(context.Context, string) error

	SettingsPolicy                   ResumeSettingsPolicy
	AllowBranchReplacement           bool
	RepairWorkspaceInventory         bool
	WorkspaceInventoryIdempotencyKey string
	// AllowCompletedSessionResume is granted only by an explicit user recovery
	// or a pinned follow-up dispatch. It does not change the global terminal
	// session predicate or permit implicit resume paths.
	AllowCompletedSessionResume bool
	// RequireIdleSuspensionProvenance admits only a session parked by the
	// workspace idle policy. It protects focus recovery from reviving a manual
	// stop, cancellation, archive, or workflow-owned session.
	RequireIdleSuspensionProvenance bool
	// FocusedSpriteExecutionID pins automatic recovery to the observed retained runtime.
	FocusedSpriteExecutionID string
	// RequireExecutorActor fails the resume closed when executor admission
	// does not establish an identity to launch as. Internal callers that act
	// for the session's durable actor set it so a missing actor never becomes
	// an unscoped launch.
	RequireExecutorActor bool
	// NoInitialPrompt keeps the task description out of a fresh recovery boot;
	// the owning continuation delivers the captured submission after readiness.
	NoInitialPrompt bool
	// InitialPromptOverride replaces the task-description fallback for an
	// eligible text-only fresh-start recovery. The orchestrator supplies
	// already-composed content; the executor performs no workflow lookups.
	// Existing NoInitialPrompt and continuation suppression still take
	// precedence.
	InitialPromptOverride *string
	// AfterRuntimeAdmitted runs once the lifecycle has admitted this resume and
	// before the agent process can publish boot readiness. The orchestrator
	// settles predecessor turns here so a turn started by queued work after
	// readiness cannot be mistaken for an orphan.
	AfterRuntimeAdmitted func(context.Context)
	// BeforeInitialPromptDispatch validates legacy recovery prompt ownership
	// immediately before provider admission. It runs only when the lifecycle
	// is about to send the prepared initial prompt.
	BeforeInitialPromptDispatch func(context.Context) error
	// OnInitialPromptDispatched and OnInitialPromptFailed release the dispatch
	// fence installed by BeforeInitialPromptDispatch.
	OnInitialPromptDispatched func()
	OnInitialPromptFailed     func()
	// SuppressInitialMessageBackfill is used only by silent restart restore,
	// which must preserve the transcript exactly until an ordinary prompt arrives.
	SuppressInitialMessageBackfill bool
	// HoldForInitialPrompt keeps boot-ready queue draining behind an explicit
	// fresh-start submission until its provider admission resolves.
	HoldForInitialPrompt bool
	// InitialPromptSubmission supplies the exact user input used for the one
	// original-message backfill associated with fresh-start replay.
	InitialPromptSubmission *models.InitialPromptSubmission
	// Origin carries the session ceiling's explicit automatic/manual launch
	// classification ("automatic" or "manual") from the caller into
	// ResumeTaskSessionWithOptions's admission gate. A plain string rather
	// than the orchestrator package's own type, since this package must not
	// import orchestrator. Left empty, the gate classifies the resume as
	// automatic and logs the omission — it is never silently treated as a
	// manual override.
	Origin string
	// TransientRetry* binds a capacity-deferred automatic retry to the failure
	// that scheduled it. The orchestrator checks these values at replay admission.
	TransientRetryAttemptID  string
	TransientRetryErrorStamp string
	TransientRetryUpdatedAt  time.Time
	// ForceContextContinuation starts a new native conversation using the
	// explicit, bounded continuation prompt rather than the persisted native
	// session identity.
	ForceContextContinuation bool
	ContinuationPrompt       string
	// DeferInitialPrompt starts a context-continuation candidate without
	// dispatching its bounded prompt. The orchestrator commits the replacement
	// harness generation before it admits that prompt through the durable
	// submission path.
	DeferInitialPrompt bool
	// RecoveryAction carries the one explicit operator settlement through the
	// executor. Office continuations use this to retain scheduler admission;
	// ordinary resume paths leave it empty.
	RecoveryAction string
	// StartAgentSynchronously makes a candidate launch return only after the
	// native session is initialized and promptable. It is required before a
	// generation CAS can authorize context-continuation dispatch.
	StartAgentSynchronously bool
}

type resumePreflight struct {
	persistedEnvironmentID string
	selectedEnv            *models.TaskEnvironment
	admission              *worktree.RecoveryAdmission
	ctx                    context.Context
}

type cancellableResumeContextKey struct{}

// WithCancellableResumeContext marks a resume whose startup context is owned
// by the orchestrator's process-local recovery attempt. Ordinary executor
// callers retain the historical detached startup behavior.
func WithCancellableResumeContext(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, cancellableResumeContextKey{}, true)
}

// WithResumeAttemptID carries the immutable orchestrator recovery identity
// through executor and lifecycle callbacks.
func WithResumeAttemptID(ctx context.Context, attemptID string) context.Context {
	return lifecycle.WithResumeAttemptID(ctx, attemptID)
}

// ResumeAttemptIDFromContext returns the recovery identity carried by ctx.
func ResumeAttemptIDFromContext(ctx context.Context) string {
	return lifecycle.ResumeAttemptIDFromContext(ctx)
}

// IsCancellableResumeContext reports whether startup cancellation belongs to a
// process-local orchestrator resume attempt.
func IsCancellableResumeContext(ctx context.Context) bool {
	return isCancellableResumeContext(ctx)
}

func isCancellableResumeContext(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	marked, _ := ctx.Value(cancellableResumeContextKey{}).(bool)
	return marked
}

func resumeOwnedCleanupContext(ctx context.Context) context.Context {
	if isCancellableResumeContext(ctx) {
		return context.WithoutCancel(ctx)
	}
	return ctx
}

type resumeWorkspaceBindingUpdater interface {
	UpdateTaskSessionWorkspaceBindingIfCurrentAttempt(
		context.Context,
		*models.TaskSession,
		models.TaskSessionState,
		string,
	) (bool, time.Time, error)
}

type resumeStateAttemptUpdater interface {
	UpdateTaskSessionResumeStateIfCurrentAttempt(
		context.Context,
		string,
		string,
		string,
		models.TaskSessionState,
		models.TaskSessionState,
		string,
		bool,
		bool,
		bool,
		interface{},
	) (bool, time.Time, error)
}

func (e *Executor) persistResumeWorkspaceBinding(
	ctx context.Context,
	session *models.TaskSession,
	startAgent bool,
) error {
	updater, ok := e.repo.(resumeWorkspaceBindingUpdater)
	if !ok {
		return errors.New("session repository does not support guarded workspace binding writes")
	}
	attemptID := ""
	if startAgent {
		attemptID = models.StringFromAny(session.Metadata[models.SessionMetaKeyAgentStartAttemptID])
		if attemptID == "" {
			return errors.New("agent resume has no startup attempt identity")
		}
	}
	changed, updatedAt, err := updater.UpdateTaskSessionWorkspaceBindingIfCurrentAttempt(
		ctx, session, session.State, attemptID,
	)
	if err != nil {
		return fmt.Errorf("persist resumed session workspace binding: %w", err)
	}
	if !changed {
		return e.persistResumeWorkspaceBindingAfterNoChange(ctx, session, updater, startAgent, attemptID)
	}
	session.UpdatedAt = updatedAt
	return nil
}

func (e *Executor) persistResumeWorkspaceBindingAfterNoChange(
	ctx context.Context,
	session *models.TaskSession,
	updater resumeWorkspaceBindingUpdater,
	startAgent bool,
	attemptID string,
) error {
	current, err := e.repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		return errors.Join(
			&SessionStateSupersededError{SessionID: session.ID, State: session.State},
			fmt.Errorf("read session after workspace binding was superseded: %w", err),
		)
	}
	if current == nil {
		return errors.Join(
			&SessionStateSupersededError{SessionID: session.ID, State: session.State},
			fmt.Errorf("%w: agent session not found: %s", models.ErrTaskSessionNotFound, session.ID),
		)
	}
	if !isSameActiveResumeAttempt(current, session, startAgent, attemptID) {
		return &SessionStateSupersededError{SessionID: session.ID, State: current.State}
	}

	// A stream can advance this attempt while LaunchAgent is returning. Retry
	// against its observed state while retaining the attempt identity in the write.
	changed, updatedAt, err := updater.UpdateTaskSessionWorkspaceBindingIfCurrentAttempt(
		ctx, session, current.State, attemptID,
	)
	if err != nil {
		return fmt.Errorf("persist resumed session workspace binding: %w", err)
	}
	if !changed {
		return &SessionStateSupersededError{SessionID: session.ID, State: current.State}
	}
	session.UpdatedAt = updatedAt
	return nil
}

func isSameActiveResumeAttempt(
	current, session *models.TaskSession,
	startAgent bool,
	attemptID string,
) bool {
	return startAgent && current.TaskID == session.TaskID &&
		models.StringFromAny(current.Metadata[models.SessionMetaKeyAgentStartAttemptID]) == attemptID &&
		isResumeWorkspaceBindingActiveState(current.State)
}

func isResumeWorkspaceBindingActiveState(state models.TaskSessionState) bool {
	switch state {
	case models.TaskSessionStateStarting, models.TaskSessionStateRunning,
		models.TaskSessionStateWaitingForInput:
		return true
	default:
		return false
	}
}

// ResumeSession restarts an existing task session using its stored worktree.
// When startAgent is false, only the executor runtime is started (agent process is not launched).
func (e *Executor) ResumeSession(ctx context.Context, session *models.TaskSession, startAgent bool) (*TaskExecution, error) {
	return e.resumeSession(ctx, session, startAgent, ResumeOptions{})
}

// ResumeSessionWithOptions restarts an existing task session with an explicit
// recovery permission. It keeps the same session and provider resume identity.
func (e *Executor) ResumeSessionWithOptions(
	ctx context.Context,
	session *models.TaskSession,
	startAgent bool,
	options ResumeOptions,
) (*TaskExecution, error) {
	if session != nil && e.executorAdmission != nil {
		var err error
		ctx, err = e.executorAdmission(ctx, session.ID, session.ExecutorID, session.ExecutorProfileID)
		if err != nil {
			return nil, err
		}
	}
	if session != nil && options.RequireExecutorActor {
		if _, ok := authn.IdentityFromContext(ctx); !ok {
			return nil, ErrExecutorActorUnavailable
		}
	}
	if session != nil {
		e.auditCeilingBypass(ctx, "ResumeSessionWithOptions", session.ID, false)
	}
	return e.resumeSession(ctx, session, startAgent, options)
}

//nolint:cyclop,gocognit,funlen // Resume coordinates the established launch, rollback, and stale-execution recovery sequence.
func (e *Executor) resumeSession(
	ctx context.Context,
	session *models.TaskSession,
	startAgent bool,
	options ResumeOptions,
) (_ *TaskExecution, resumeErr error) {
	if session != nil {
		resumeSnapshot := *session
		resumeSnapshot.Metadata = cloneMetadata(session.Metadata)
		session = &resumeSnapshot
	}
	task, unlock, err := e.validateAndLockResume(ctx, session, options)
	if err != nil {
		return nil, err
	}
	defer unlock()
	resumeInitialState := session.State
	resumeInitialErrorMessage := session.ErrorMessage
	previousCredentialSnapshot := captureResumeCredentialSnapshot(session)
	completedResume := options.AllowCompletedSessionResume &&
		resumeInitialState == models.TaskSessionStateCompleted
	wasTerminalResume := isTerminalSessionState(resumeInitialState) || completedResume
	// Required-runtime admission runs before stale-runtime cleanup, credential
	// leases, and environment retirement. A runtime refusal must not destroy
	// retained evidence or unrelated work.
	requestedExecutorType, err := e.requestedResumeExecutorType(ctx, task, session, startAgent, options)
	if err != nil {
		return nil, err
	}
	if err := e.admitExecutorRuntime(requestedExecutorType); err != nil {
		return nil, err
	}
	if err := e.admitRetainedExecutionRuntime(ctx, session, requestedExecutorType); err != nil {
		return nil, err
	}
	// A terminal session may retain an unconfirmed runtime. Stop it before
	// selected-environment admission can claim the environment.
	if wasTerminalResume || retriesOwnStartup(ctx, resumeInitialState) {
		cleanupCtx := ctx
		if startAgent {
			cleanupCtx = lifecycle.WithTerminalResumeCleanup(ctx)
		}
		if cleanupErr := e.cleanupStaleExecutionBeforeResume(cleanupCtx, session.ID); cleanupErr != nil {
			e.logger.Warn("failed to force-cleanup stale execution before terminal-state resume",
				zap.String("session_id", session.ID),
				zap.Error(cleanupErr))
			return nil, newResumeCleanupFailure(cleanupErr, session)
		}
	}
	if err := e.admitWorktreeRecovery(ctx, task.ID); err != nil {
		return nil, err
	}
	replacement, err := e.replaceFailedEnvironmentForResume(ctx, task, session, requestedExecutorType)
	if err != nil {
		return nil, err
	}
	replacementPublished := false
	defer func() {
		if !replacementPublished {
			e.markTaskEnvironmentMaterializationFailed(context.WithoutCancel(ctx), replacement, session.ID)
		}
	}()
	ctx, finishPreparation := e.beginRepositoryPreparation(ctx, task.ID, session.ID)
	defer func() { finishPreparation(resumeErr) }()
	preflight := &resumePreflight{ctx: ctx, persistedEnvironmentID: session.TaskEnvironmentID}
	defer func() {
		_ = releaseSelectedWorktreeRecovery(resumeOwnedCleanupContext(ctx), &preflight.admission)
	}()
	if err := e.prepareResumePreflight(ctx, task, session, options, requestedExecutorType, preflight); err != nil {
		return nil, safeResumeInspectionDeferral(err)
	}
	resumeStatePersisted := false
	resumeAttemptID := ""
	var beforeCredentialLease func() error
	if startAgent {
		beforeCredentialLease = func() error {
			// The rollback path must remain armed if persistence fails after the
			// session has entered STARTING.
			resumeStatePersisted = true
			selectedEnvironmentID := session.TaskEnvironmentID
			session.TaskEnvironmentID = preflight.persistedEnvironmentID
			persistErr := e.persistResumeStateWithOptions(ctx, task.ID, session, true, options)
			session.TaskEnvironmentID = selectedEnvironmentID
			resumeAttemptID = models.StringFromAny(session.Metadata[models.SessionMetaKeyAgentStartAttemptID])
			if persistErr != nil {
				return persistErr
			}
			return nil
		}
	}
	taskScope, err := e.resolveTaskLaunchScope(ctx, task.ID)
	if err != nil {
		return nil, err
	}
	req, _, execCfg, existingEnv, _, err := e.buildResumeRequestAtCredentialBoundaryWithOptions(
		preflight.ctx, task, session, startAgent, beforeCredentialLease, options,
	)
	if err != nil {
		if resumeStatePersisted {
			e.rollbackResumeStateAfterFailure(ctx, task.ID, session.ID, resumeAttemptID, resumeInitialState, err, nil)
		}
		return nil, err
	}
	req.TaskScope = taskScope
	credentialSnapshotPersisted := false
	if startAgent {
		// Credential setup records the non-secret routing snapshot after the
		// lease issuer has observed STARTING. Persist that metadata with the
		// same expected-state guard before launching, so a concurrent terminal
		// transition cannot be overwritten by a stale resume.
		selectedEnvironmentID := session.TaskEnvironmentID
		session.TaskEnvironmentID = preflight.persistedEnvironmentID
		persistErr := e.persistSessionFullRowIfCurrentState(ctx, session, models.TaskSessionStateStarting)
		if persistErr != nil {
			session.TaskEnvironmentID = selectedEnvironmentID
			if resumeStatePersisted {
				e.rollbackResumeStateAfterFailure(ctx, task.ID, session.ID, resumeAttemptID, resumeInitialState, persistErr, nil)
			}
			return nil, persistErr
		}
		credentialSnapshotPersisted = resumeCredentialSnapshotChanged(session, previousCredentialSnapshot)
	}

	// The session snapshot passed to recovery admission must match its persisted
	// binding. Keep legacy empty bindings untouched until the admission succeeds.
	session.TaskEnvironmentID = preflight.persistedEnvironmentID
	recoveryAdmission, err := e.admitResumeSelectionAfterRequest(preflight, task.ID, session, existingEnv, req)
	if err != nil {
		if resumeStatePersisted {
			if worktree.IsRecoveryInspectionContentionOnly(err) {
				if rollbackErr := e.rollbackResumeStateForInspectionContention(
					ctx, task.ID, session.ID, resumeAttemptID, resumeInitialState,
					resumeInitialErrorMessage,
					resumeCredentialSnapshotBackupIfPersisted(credentialSnapshotPersisted, previousCredentialSnapshot),
				); rollbackErr != nil {
					return nil, errors.Join(err, rollbackErr)
				}
			} else {
				if rollbackErr := e.rollbackResumeStateAfterFailure(
					ctx, task.ID, session.ID, resumeAttemptID, resumeInitialState, err, nil,
				); rollbackErr != nil {
					return nil, errors.Join(err, rollbackErr)
				}
			}
		}
		return nil, safeResumeInspectionDeferral(err)
	}
	if existingEnv != nil {
		session.TaskEnvironmentID = existingEnv.ID
	}
	launchCtx := ctx
	if recoveryAdmission != nil {
		launchCtx = worktree.WithRecoveryAdmission(ctx, recoveryAdmission)
	}
	if options.FocusedSpriteExecutionID != "" {
		launchCtx = lifecycle.WithSpriteFocusExecution(launchCtx, options.FocusedSpriteExecutionID)
	}
	cleanupCtx := resumeOwnedCleanupContext(launchCtx)
	defer func() { _ = releaseSelectedWorktreeRecovery(cleanupCtx, &recoveryAdmission) }()

	e.logger.Debug("resuming agent session",
		zap.String("task_id", session.TaskID),
		zap.String("session_id", session.ID),
		zap.String("agent_profile_id", session.AgentProfileID),
		zap.String("executor_type", req.ExecutorType),
		zap.String("resume_token", req.ACPSessionID),
		zap.Bool("use_worktree", req.UseWorktree))

	req.Env = e.applyPreferredShellEnv(launchCtx, req.ExecutorType, req.Env)

	resp, err := e.launchAgentWithWorktreePreparation(launchCtx, task, existingEnv, req)
	if err != nil && isAgentAlreadyRunningError(err) && options.RequiredNativeConversationID == "" {
		// A registered execution may be live or stale. Only clean up a live-state
		// session after checking liveness; terminal sessions already passed cleanup.
		if !wasTerminalResume && e.agentManager.IsAgentRunningForSession(ctx, session.ID) {
			e.logger.Info("resume race: agent already running for session, returning ErrExecutionAlreadyRunning",
				zap.String("task_id", task.ID),
				zap.String("session_id", session.ID))
			if startAgent && resumeInitialState == models.TaskSessionStateWaitingForInput &&
				e.agentManager.IsAgentReadyForPrompt(ctx, session.ID) {
				// A recovered idle runtime has no new boot event to clear our STARTING claim.
				if rollbackErr := e.rollbackResumeStateForInspectionContention(
					ctx, task.ID, session.ID, resumeAttemptID, resumeInitialState, resumeInitialErrorMessage,
					resumeCredentialSnapshotBackupIfPersisted(credentialSnapshotPersisted, previousCredentialSnapshot),
				); rollbackErr != nil {
					if errors.Is(rollbackErr, ErrSessionStateSuperseded) {
						// A newer owner preserves the duplicate-runtime classification.
						return nil, errors.Join(ErrExecutionAlreadyRunning, rollbackErr)
					}
					return nil, rollbackErr
				}
			} else if startAgent {
				// The live process owns this session's active lifecycle. Keep the
				// STARTING projection for that process to reconcile instead of
				// marking it FAILED as if this duplicate launch had failed.
				e.restoreResumeCredentialSnapshotIfStarting(
					ctx,
					session.ID,
					resumeAttemptID,
					resumeCredentialSnapshotBackupIfPersisted(credentialSnapshotPersisted, previousCredentialSnapshot),
				)
			}
			replacementPublished = true
			return nil, ErrExecutionAlreadyRunning
		}
		e.logger.Info("cleaning up stale execution and retrying launch",
			zap.String("task_id", task.ID),
			zap.String("session_id", session.ID))
		if cleanupErr := e.cleanupStaleExecutionBeforeResume(launchCtx, session.ID); cleanupErr != nil {
			e.logger.Warn("failed to clean up stale execution",
				zap.String("session_id", session.ID),
				zap.Error(cleanupErr))
			err = newResumeCleanupFailure(cleanupErr, nil)
		} else {
			resp, err = e.launchAgentWithWorktreePreparation(launchCtx, task, existingEnv, req)
		}
	}
	if err != nil && isCancellableResumeContext(launchCtx) && launchCtx.Err() != nil {
		// The cancellation owner reconciles the session state. Do not run the
		// normal resume rollback, which could win a STARTING -> prior-state CAS
		// before that owner finishes its cancellation projection.
		if resp != nil && resp.AgentExecutionID != "" {
			e.cleanupUnstartedExecutionAfterPersistError(
				cleanupCtx, session.ID, resp.AgentExecutionID, launchCtx.Err(),
			)
		}
		return nil, launchCtx.Err()
	}
	if errors.Is(err, lifecycle.ErrTaskCleanupActive) {
		if startAgent && resumeStatePersisted {
			if rollbackErr := e.rollbackResumeStateForInspectionContention(
				launchCtx, task.ID, session.ID, resumeAttemptID, resumeInitialState,
				resumeInitialErrorMessage,
				resumeCredentialSnapshotBackupIfPersisted(credentialSnapshotPersisted, previousCredentialSnapshot),
			); rollbackErr != nil {
				return nil, fmt.Errorf("restore session after task cleanup admission conflict: %w", rollbackErr)
			}
		}
		return nil, ErrTaskArchived
	}
	if errors.Is(err, lifecycle.ErrSessionTerminal) {
		if currentTask, taskErr := e.repo.GetTask(launchCtx, task.ID); taskErr == nil &&
			currentTask != nil && currentTask.ArchivedAt != nil {
			return nil, ErrTaskArchived
		}
	}
	if err != nil {
		if startAgent {
			credentialSnapshotBackup := resumeCredentialSnapshotBackupIfPersisted(
				credentialSnapshotPersisted, previousCredentialSnapshot,
			)
			switch {
			case worktree.IsRecoveryInspectionContentionOnly(err):
				if rollbackErr := e.rollbackResumeStateForInspectionContention(
					launchCtx, task.ID, session.ID, resumeAttemptID, resumeInitialState,
					resumeInitialErrorMessage, credentialSnapshotBackup,
				); rollbackErr != nil {
					err = errors.Join(err, rollbackErr)
				} else {
					err = safeResumeInspectionDeferral(err)
				}
			case agentruntime.IsRetryableSessionRecoveryGuardError(err):
				// A guard refusal happened before the retryable launch could
				// take ownership. Restore the pre-attempt projection instead
				// of stamping the temporary refusal as a session error.
				if rollbackErr := e.rollbackResumeStateForInspectionContention(
					launchCtx, task.ID, session.ID, resumeAttemptID, resumeInitialState,
					resumeInitialErrorMessage, credentialSnapshotBackup,
				); rollbackErr != nil {
					err = errors.Join(err, rollbackErr)
				}
			default:
				if rollbackErr := e.rollbackResumeStateAfterFailure(
					launchCtx, task.ID, session.ID, resumeAttemptID, resumeInitialState, err,
					credentialSnapshotBackup,
				); rollbackErr != nil {
					err = errors.Join(err, rollbackErr)
				}
			}
		}
		e.captureResumeCleanupFailureSnapshot(launchCtx, err, session.ID, resumeAttemptID, terminalRollbackState(resumeInitialState))
		e.logger.Error("failed to relaunch agent for session",
			zap.String("task_id", task.ID),
			zap.String("session_id", session.ID),
			zap.Error(err))
		return nil, err
	}

	// The lifecycle admitted this resume, so the startup recovery guard can no
	// longer refuse it. Settle predecessor turns before the agent process can
	// publish boot readiness and let queued work start a successor turn.
	if startAgent && options.AfterRuntimeAdmitted != nil {
		options.AfterRuntimeAdmitted(launchCtx)
	}

	if !startAgent {
		if err := e.persistResumeState(launchCtx, task.ID, session, false); err != nil {
			e.cleanupUnstartedExecutionAfterPersistError(cleanupCtx, session.ID, resp.AgentExecutionID, err)
			return nil, err
		}
	}
	if err := e.persistTaskEnvironment(launchCtx, task.ID, session, existingEnv, req, resp, execCfg); err != nil {
		e.cleanupUnstartedExecutionAfterPersistError(cleanupCtx, session.ID, resp.AgentExecutionID, err)
		if !isCancellableResumeContext(launchCtx) || launchCtx.Err() == nil {
			e.markTaskEnvironmentMaterializationFailed(launchCtx, existingEnv, session.ID)
		}
		if startAgent && (!isCancellableResumeContext(launchCtx) || launchCtx.Err() == nil) {
			e.rollbackResumeStateAfterFailure(launchCtx, task.ID, session.ID, resumeAttemptID, resumeInitialState, err,
				resumeCredentialSnapshotBackupIfPersisted(credentialSnapshotPersisted, previousCredentialSnapshot))
		}
		return nil, err
	}
	replacementPublished = true
	if err := e.persistResumeWorkspaceBinding(launchCtx, session, startAgent); err != nil {
		e.cleanupUnstartedExecutionAfterPersistError(cleanupCtx, session.ID, resp.AgentExecutionID, err)
		var superseded *SessionStateSupersededError
		if startAgent && !errors.As(err, &superseded) &&
			(!isCancellableResumeContext(launchCtx) || launchCtx.Err() == nil) {
			e.rollbackResumeStateAfterFailure(
				launchCtx, task.ID, session.ID, resumeAttemptID, resumeInitialState, err,
				resumeCredentialSnapshotBackupIfPersisted(credentialSnapshotPersisted, previousCredentialSnapshot),
			)
		}
		return nil, err
	}

	worktreePath := resp.WorktreePath
	worktreeBranch := resp.WorktreeBranch
	if worktreePath == "" && len(session.Worktrees) > 0 {
		worktreePath = session.Worktrees[0].WorktreePath
		worktreeBranch = session.Worktrees[0].WorktreeBranch
	}

	now := time.Now().UTC()
	execution := &TaskExecution{
		TaskID:                            task.ID,
		AgentExecutionID:                  resp.AgentExecutionID,
		AgentProfileID:                    session.AgentProfileID,
		StartedAt:                         now,
		SessionState:                      v1.TaskSessionStateStarting,
		LastUpdate:                        now,
		SessionID:                         session.ID,
		WorktreePath:                      worktreePath,
		WorktreeBranch:                    worktreeBranch,
		WorkspaceInventoryRecoveryReceipt: req.WorkspaceInventoryRecoveryReceipt,
	}

	if startAgent {
		if err := e.registerResumeInitialPromptCallbacks(resp.AgentExecutionID, options); err != nil {
			e.cleanupUnstartedExecutionAfterPersistError(cleanupCtx, session.ID, resp.AgentExecutionID, err)
			rollbackErr := e.rollbackResumeStateAfterFailure(
				launchCtx, task.ID, session.ID, resumeAttemptID, resumeInitialState, err,
				resumeCredentialSnapshotBackupIfPersisted(credentialSnapshotPersisted, previousCredentialSnapshot),
			)
			if rollbackErr != nil {
				err = errors.Join(err, rollbackErr)
			}
			return execution, err
		}
	}
	if startAgent {
		waitingFreshStart := options.WaitingFreshStart(resumeInitialState)
		if (options.StartAgentSynchronously || waitingFreshStart) && options.RequiredNativeConversationID == "" {
			startCtx := ctx
			if waitingFreshStart {
				var cancel context.CancelFunc
				startCtx, cancel = context.WithTimeout(ctx, agentProcessStartupTimeout)
				defer cancel()
			}
			if err := e.agentManager.StartAgentProcess(startCtx, resp.AgentExecutionID); err != nil {
				cleanup := true
				if waitingFreshStart {
					if errors.Is(err, lifecycle.ErrAgentStartupInterruptedByShutdown) {
						e.handleInterruptedStartup(ctx, task.ID, session.ID, resp.AgentExecutionID, resumeAttemptID)
						return execution, err
					}
					handled, safe := e.routeFreshStartFailure(ctx, execution, resumeAttemptID, err)
					if handled {
						return execution, routingerr.SanitizeError(err)
					}
					cleanup = safe
					err = routingerr.SanitizeError(err)
				}
				if cleanup && e.claimForcedExecutionCleanup(session.ID, resp.AgentExecutionID) {
					e.stopUnstartedExecution(ctx, session.ID, resp.AgentExecutionID)
				}
				if rollbackErr := e.rollbackResumeStateAfterFailure(
					ctx, task.ID, session.ID, resumeAttemptID, resumeInitialState, err,
					resumeCredentialSnapshotBackupIfPersisted(credentialSnapshotPersisted, previousCredentialSnapshot),
				); rollbackErr != nil {
					err = errors.Join(err, rollbackErr)
				}
				return execution, err
			}
			if terminalState, terminal := e.stopStartedExecutionIfSessionTerminal(
				ctx, session.ID, resp.AgentExecutionID, "terminal continuation start race",
			); terminal {
				return nil, &SessionStateSupersededError{SessionID: session.ID, State: terminalState}
			}
			if waitingFreshStart && e.onAgentProcessStarted != nil && ctx.Err() == nil {
				e.onAgentProcessStarted(ctx, task.ID, session.ID, resp.AgentExecutionID)
			}
			if !completedResume && options.RecoveryAction == "" {
				if err := e.writeTaskInProgressForRuntime(ctx, task.ID, session.ID); err != nil {
					e.logger.Warn("failed to update task state after synchronous resume start",
						zap.String("task_id", task.ID), zap.String("session_id", session.ID), zap.Error(err))
				}
			}
		} else {
			startupCtx := worktree.WithoutRecoveryClaim(launchCtx)
			if options.RequiredNativeConversationID != "" {
				startupCtx = context.WithValue(WithCancellableResumeContext(startupCtx), nativeRestoreStartupContextKey{}, true)
			}
			result := e.startAgentProcessOnResumeWithTaskPromotion(
				startupCtx,
				task.ID,
				session,
				resp.AgentExecutionID,
				!completedResume,
			)
			if options.RequiredNativeConversationID != "" {
				if startupErr := awaitNativeRestoreStartup(startupCtx, result); startupErr != nil {
					if releaseErr := releaseSelectedWorktreeRecovery(cleanupCtx, &recoveryAdmission); releaseErr != nil {
						startupErr = errors.Join(startupErr, fmt.Errorf("release worktree recovery admission: %w", releaseErr))
					}
					return execution, startupErr
				}
			}
		}
	}
	if releaseErr := releaseSelectedWorktreeRecovery(cleanupCtx, &recoveryAdmission); releaseErr != nil {
		return execution, fmt.Errorf("release worktree recovery admission: %w", releaseErr)
	}
	return execution, nil
}

func (e *Executor) requestedResumeExecutorType(
	ctx context.Context,
	task *v1.Task,
	session *models.TaskSession,
	startAgent bool,
	options ResumeOptions,
) (string, error) {
	requestSession := *session
	requestSession.Metadata = cloneMetadata(session.Metadata)
	req, metadata := newResumeLaunchRequest(task, &requestSession, startAgent, options, e.managedRuntimeOwnerUserID(ctx, task.WorkspaceID))
	running, err := e.repo.GetExecutorRunningBySessionID(ctx, session.ID)
	if err != nil && !errors.Is(err, models.ErrExecutorRunningNotFound) {
		return "", fmt.Errorf("load runtime inventory for session %q: %w", session.ID, err)
	}
	if running != nil && running.Runtime == agentruntime.RuntimeKubernetes {
		if _, err := e.applyRecordedKubernetesExecutorConfigToResumeRequest(
			ctx, req, &requestSession, metadata, running,
		); err != nil {
			return "", err
		}
		return e.requireResolvedResumeExecutorType(req.ExecutorType, requestSession.ExecutorID)
	}
	config := e.resolveExecutorConfig(ctx, requestSession.ExecutorID, task.WorkspaceID, metadata)
	if config.ResolutionErr != nil {
		return "", fmt.Errorf("%w: %v", ErrExecutorRuntimeSelectionUnresolved, config.ResolutionErr)
	}
	return e.requireResolvedResumeExecutorType(config.ExecutorType, config.ExecutorID)
}

func (e *Executor) requireResolvedResumeExecutorType(executorType, executorID string) (string, error) {
	if strings.TrimSpace(executorID) != "" && strings.TrimSpace(executorType) == "" {
		return "", fmt.Errorf("%w: executor %q", ErrExecutorRuntimeSelectionUnresolved, executorID)
	}
	return executorType, nil
}

func (e *Executor) prepareResumePreflight(
	ctx context.Context,
	task *v1.Task,
	session *models.TaskSession,
	options ResumeOptions,
	requestedExecutorType string,
	preflight *resumePreflight,
) error {
	// Resolve legacy bindings on a copy so the recovery snapshot uses the
	// environment ID that is actually persisted on the session row.
	selectionSession := *session
	selectionSession.Metadata = cloneMetadata(session.Metadata)
	selectedEnv, err := e.resolveResumeTaskEnvironmentForTask(ctx, task, &selectionSession)
	if err != nil {
		return err
	}
	preflight.selectedEnv = selectedEnv
	if options.RepairWorkspaceInventory || requestedExecutorType != string(models.ExecutorTypeWorktree) ||
		selectedEnv == nil || selectedEnv.ExecutorType != string(models.ExecutorTypeWorktree) ||
		e.selectedWorktreeRecoveryAdmission == nil {
		return nil
	}
	ctx, _ = worktree.WithRecoveryInspectionWait(ctx, worktree.RecoveryInspectionWaitBudget)
	preflight.ctx = ctx

	preflight.admission, err = e.admitSelectedWorktreeRecovery(
		ctx, task.ID, session, selectedEnv, requestedExecutorType, options.AllowBranchReplacement,
		worktree.RecoveryInspectionWaitBudget, true,
	)
	if err != nil {
		return err
	}
	if preflight.admission != nil {
		preflight.ctx = worktree.WithRecoveryAdmission(ctx, preflight.admission)
	}
	return nil
}

func (e *Executor) admitResumeSelectionAfterRequest(
	preflight *resumePreflight,
	taskID string,
	session *models.TaskSession,
	existingEnv *models.TaskEnvironment,
	req *LaunchAgentRequest,
) (*worktree.RecoveryAdmission, error) {
	if preflight.selectedEnv != nil && (existingEnv == nil || preflight.selectedEnv.ID != existingEnv.ID) {
		return nil, fmt.Errorf("%w: selected environment changed while resume was being prepared", models.ErrWorkspaceReuseUnsafe)
	}
	// Re-admit after request construction so Git checkout state is inspected
	// immediately before launch even when the database selection is unchanged.
	admission, err := e.admitSelectedWorktreeRecovery(
		preflight.ctx, taskID, session, existingEnv, req.ExecutorType, req.AllowBranchReplacement,
		worktree.RecoveryInspectionWaitBudget, true,
	)
	if err != nil {
		return nil, err
	}
	if preflight.admission != nil {
		if admission != nil && !sameResumeRecoveryClaim(preflight.admission.Claim(), admission.Claim()) {
			releaseErr := admission.Release(preflight.ctx)
			return nil, errors.Join(
				fmt.Errorf("%w: selected recovery authority changed while resume was being prepared", models.ErrWorkspaceReuseUnsafe),
				releaseErr,
			)
		}
		// The second inspection borrows the authority in preflight.ctx. Keep the
		// owning handle through launch so release failures remain part of the
		// resume result.
		admission = preflight.admission
		preflight.admission = nil
	}
	return admission, nil
}

func sameResumeRecoveryClaim(left, right *models.TaskEnvironmentRecoveryClaim) bool {
	return left != nil && right != nil && left.TaskEnvironmentID == right.TaskEnvironmentID &&
		left.OwnerTaskID == right.OwnerTaskID && left.OwnershipGeneration == right.OwnershipGeneration &&
		left.SessionID == right.SessionID && left.OperationID == right.OperationID &&
		left.ExecutorType == right.ExecutorType
}

// restoreResumeCredentialSnapshotIfStarting restores the prior non-secret Git
// credential routing metadata only while the captured attempt still owns
// STARTING.
func (e *Executor) restoreResumeCredentialSnapshotIfStarting(
	ctx context.Context,
	sessionID string,
	attemptID string,
	backup *resumeCredentialSnapshotBackup,
) {
	if backup == nil || attemptID == "" {
		return
	}
	current, err := e.repo.GetTaskSession(ctx, sessionID)
	if err != nil || current == nil || current.State != models.TaskSessionStateStarting ||
		models.StringFromAny(current.Metadata[models.SessionMetaKeyAgentStartAttemptID]) != attemptID {
		return
	}
	if !resumeCredentialSnapshotChanged(current, *backup) {
		return
	}
	updater, ok := e.repo.(resumeStateAttemptUpdater)
	if !ok {
		e.logger.Warn("session repository does not support attempt-fenced credential snapshot restoration",
			zap.String("session_id", sessionID))
		return
	}
	changed, _, err := updater.UpdateTaskSessionResumeStateIfCurrentAttempt(
		ctx, current.TaskID, sessionID, attemptID, models.TaskSessionStateStarting,
		models.TaskSessionStateStarting, "", false, true, backup.present, backup.value,
	)
	if err != nil {
		e.logger.Warn("failed to restore Git credential snapshot after resume failure",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	if !changed {
		e.logger.Debug("skipped Git credential snapshot rollback after session state changed",
			zap.String("session_id", sessionID))
	}
}

// terminalRollbackState prevents a failed relaunch from restoring an active
// state when no agent process was recovered.
func terminalRollbackState(priorState models.TaskSessionState) models.TaskSessionState {
	switch priorState {
	case models.TaskSessionStateRunning, models.TaskSessionStateStarting:
		return models.TaskSessionStateFailed
	default:
		return priorState
	}
}

// rollbackResumeStateAfterFailure restores the state observed before a resume
// attempt only while the session is still STARTING. A concurrent terminal
// transition wins and is left untouched by transitionSessionState. Active
// prior states become FAILED because the relaunch did not restore liveness.
func (e *Executor) rollbackResumeStateAfterFailure(
	ctx context.Context,
	taskID, sessionID string,
	attemptID string,
	priorState models.TaskSessionState,
	resumeErr error,
	credentialSnapshot *resumeCredentialSnapshotBackup,
) error {
	if inStartupRecoveryRound(ctx) {
		return e.rollbackResumeState(ctx, ResumeFailureRollbackRequest{
			TaskID: taskID, SessionID: sessionID, AttemptID: attemptID,
			ExpectedState:      models.TaskSessionStateStarting,
			NextState:          models.TaskSessionStateStarting,
			CredentialSnapshot: resumeCredentialSnapshotRestore(credentialSnapshot),
		})
	}
	if RetriesDamagedJournal(ctx, resumeErr) {
		return e.rollbackResumeStateForInspectionContention(
			ctx, taskID, sessionID, attemptID, priorState, "", credentialSnapshot,
		)
	}
	return e.rollbackResumeState(ctx, ResumeFailureRollbackRequest{
		TaskID: taskID, SessionID: sessionID, AttemptID: attemptID,
		ExpectedState: models.TaskSessionStateStarting,
		NextState:     terminalRollbackState(priorState),
		ErrorMessage:  resumeErr.Error(), CredentialSnapshot: resumeCredentialSnapshotRestore(credentialSnapshot),
	})
}

func (e *Executor) rollbackResumeStateForInspectionContention(
	ctx context.Context,
	taskID, sessionID, attemptID string,
	priorState models.TaskSessionState,
	priorErrorMessage string,
	credentialSnapshot *resumeCredentialSnapshotBackup,
) error {
	return e.rollbackResumeState(ctx, ResumeFailureRollbackRequest{
		TaskID: taskID, SessionID: sessionID, AttemptID: attemptID,
		ExpectedState: models.TaskSessionStateStarting,
		NextState:     priorState,
		ErrorMessage:  priorErrorMessage, CredentialSnapshot: resumeCredentialSnapshotRestore(credentialSnapshot),
	})
}

func resumeCredentialSnapshotRestore(
	backup *resumeCredentialSnapshotBackup,
) *ResumeCredentialSnapshotRestore {
	if backup == nil {
		return nil
	}
	return &ResumeCredentialSnapshotRestore{Value: backup.value, Present: backup.present}
}

func (e *Executor) rollbackResumeState(ctx context.Context, request ResumeFailureRollbackRequest) error {
	taskID, sessionID, attemptID := request.TaskID, request.SessionID, request.AttemptID
	if attemptID == "" {
		e.logger.Warn("skipped resume rollback without startup-attempt identity",
			zap.String("task_id", taskID), zap.String("session_id", sessionID))
		return errors.New("resume rollback has no startup-attempt identity")
	}
	if e.onResumeFailureRollback != nil {
		changed, err := e.onResumeFailureRollback(ctx, request)
		if err != nil {
			e.logger.Warn("failed to roll back session state after resume failure",
				zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
			return fmt.Errorf("roll back session state after resume failure: %w", err)
		}
		if !changed {
			return e.resumeRollbackSupersededError(ctx, request)
		}
		return nil
	}
	updater, ok := e.repo.(resumeStateAttemptUpdater)
	if !ok {
		err := errors.New("session repository does not support attempt-fenced resume rollback")
		e.logger.Warn("failed to roll back session state after resume failure",
			zap.String("task_id", taskID), zap.String("session_id", sessionID),
			zap.Error(err))
		return err
	}
	changed, _, err := updater.UpdateTaskSessionResumeStateIfCurrentAttempt(
		ctx, taskID, sessionID, attemptID, request.ExpectedState, request.NextState,
		request.ErrorMessage, true, request.CredentialSnapshot != nil,
		request.CredentialSnapshot != nil && request.CredentialSnapshot.Present,
		credentialSnapshotValue(request.CredentialSnapshot),
	)
	if err != nil {
		e.logger.Warn("failed to roll back session state after resume failure",
			zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
		return fmt.Errorf("roll back session state after resume failure: %w", err)
	}
	if !changed {
		return e.resumeRollbackSupersededError(ctx, request)
	}
	e.releaseResumeRollbackReservation(sessionID)
	return nil
}

func (e *Executor) releaseResumeRollbackReservation(sessionID string) {
	if e.onCeilingReservationRelease != nil {
		e.onCeilingReservationRelease(sessionID)
	}
}

func (e *Executor) resumeRollbackSupersededError(
	ctx context.Context,
	request ResumeFailureRollbackRequest,
) error {
	current, err := e.repo.GetTaskSession(ctx, request.SessionID)
	if err != nil {
		return fmt.Errorf("read session after resume rollback lost ownership: %w", err)
	}
	if current == nil {
		return &SessionStateSupersededError{SessionID: request.SessionID}
	}
	if current.State != request.ExpectedState ||
		models.StringFromAny(current.Metadata[models.SessionMetaKeyAgentStartAttemptID]) != request.AttemptID {
		return &SessionStateSupersededError{SessionID: request.SessionID, State: current.State}
	}
	return errors.New("resume rollback did not update the current startup attempt")
}

func credentialSnapshotValue(snapshot *ResumeCredentialSnapshotRestore) interface{} {
	if snapshot == nil {
		return nil
	}
	return snapshot.Value
}

// validateAndLockResume validates the session is resumable, acquires the per-session lock,
// and loads the associated task. Returns the task, an unlock function, and any error.
// The caller must call unlock() when the critical section is complete.
func (e *Executor) validateAndLockResume(
	ctx context.Context,
	session *models.TaskSession,
	options ResumeOptions,
) (*v1.Task, func(), error) {
	if err := validateResumeSession(session, options); err != nil {
		return nil, func() {}, err
	}
	requestedState := session.State

	// Acquire per-session lock to prevent concurrent resume/launch operations.
	// This is critical after backend restart when multiple resume requests may arrive
	// simultaneously (e.g., frontend auto-resume hook firing on page open).
	sessionLock := e.getSessionLock(session.ID)
	sessionLock.Lock()
	unlock := func() { sessionLock.Unlock() }

	task, err := e.loadResumeTask(ctx, session)
	if err != nil {
		unlock()
		return nil, func() {}, err
	}

	// Re-read session state after acquiring the lock. The caller fetched the
	// session before the lock, so on concurrent resumes the state may be stale —
	// the first request could have already transitioned FAILED → STARTING, and
	// a stale FAILED state here would wrongly make isTerminalSessionState bypass
	// the live-execution guard and cleanup the live agent the first request just
	// registered, launching a duplicate. If the re-read fails, abort rather than
	// proceeding with uncertain state — silently falling back to the stale state
	// would reintroduce the exact race this re-read prevents.
	if err := e.refreshResumeSessionState(ctx, session, requestedState); err != nil {
		unlock()
		return nil, func() {}, err
	}

	// Skip the "already running" rejection for terminal-state sessions — the agent
	// process is dead by definition, and ResumeSession will force-cleanup stale
	// state before the relaunch.
	if err := e.rejectRunningResume(ctx, session, options); err != nil {
		unlock()
		return nil, func() {}, err
	}

	return task, unlock, nil
}

func validateResumeSession(session *models.TaskSession, options ResumeOptions) error {
	if session == nil {
		return ErrExecutionNotFound
	}
	if session.State == models.TaskSessionStateCompleted && !options.AllowCompletedSessionResume {
		return &SessionStateSupersededError{
			SessionID: session.ID,
			State:     session.State,
		}
	}
	return nil
}

func (e *Executor) loadResumeTask(ctx context.Context, session *models.TaskSession) (*v1.Task, error) {
	taskModel, err := e.repo.GetTask(ctx, session.TaskID)
	if err != nil {
		e.logger.Error("failed to load task for session resume",
			zap.String("task_id", session.TaskID),
			zap.String("session_id", session.ID),
			zap.Error(err))
		return nil, err
	}
	if taskModel.ArchivedAt != nil {
		return nil, ErrTaskArchived
	}
	task := taskModel.ToAPI()
	if task == nil {
		return nil, ErrExecutionNotFound
	}
	if session.AgentProfileID == "" {
		e.logger.Error("task session has no agent_profile_id configured",
			zap.String("task_id", session.TaskID),
			zap.String("session_id", session.ID))
		return nil, ErrNoAgentProfileID
	}
	return task, nil
}

func (e *Executor) refreshResumeSessionState(
	ctx context.Context,
	session *models.TaskSession,
	requestedState models.TaskSessionState,
) error {
	fresh, err := e.repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		e.logger.Warn("failed to re-read session state inside lock; aborting resume to avoid duplicate agent",
			zap.String("session_id", session.ID),
			zap.Error(err))
		return err
	}
	if fresh == nil {
		return nil
	}
	if isTerminalSessionState(fresh.State) && fresh.State != requestedState {
		return &SessionStateSupersededError{
			SessionID: session.ID,
			State:     fresh.State,
		}
	}
	session.State = fresh.State
	return nil
}

func (e *Executor) rejectRunningResume(ctx context.Context, session *models.TaskSession, options ResumeOptions) error {
	completedResume := options.AllowCompletedSessionResume &&
		session.State == models.TaskSessionStateCompleted
	if isTerminalSessionState(session.State) || completedResume || options.ForceContextContinuation {
		return nil
	}
	if retriesOwnStartup(ctx, session.State) {
		if e.agentManager.IsAgentRunningForSession(ctx, session.ID) {
			return ErrExecutionAlreadyRunning
		}
		return nil
	}
	if existing, ok := e.GetExecutionBySession(session.ID); ok && existing != nil {
		return ErrExecutionAlreadyRunning
	}
	return nil
}

// buildResumeRequest constructs the LaunchAgentRequest for a session resume, resolving executor config,
// repository details, worktree settings, and ACP resume token.
// Returns the request, repository ID, executor config, existing ExecutorRunning record (may be nil), and error.
func (e *Executor) buildResumeRequest(ctx context.Context, task *v1.Task, session *models.TaskSession, startAgent bool) (*LaunchAgentRequest, string, executorConfig, *models.TaskEnvironment, *models.ExecutorRunning, error) {
	return e.buildResumeRequestAtCredentialBoundaryWithOptions(ctx, task, session, startAgent, nil, ResumeOptions{})
}

// buildResumeRequestAtCredentialBoundary prepares a resume request and invokes
// beforeCredentialLease after all prior-state-dependent preparation succeeds,
// immediately before managed GitHub credential issuance. Production resume
// uses this boundary to persist STARTING; focused request-builder tests omit it.
func (e *Executor) buildResumeRequestAtCredentialBoundary(
	ctx context.Context,
	task *v1.Task,
	session *models.TaskSession,
	startAgent bool,
	beforeCredentialLease func() error,
) (*LaunchAgentRequest, string, executorConfig, *models.TaskEnvironment, *models.ExecutorRunning, error) {
	return e.buildResumeRequestAtCredentialBoundaryWithOptions(
		ctx, task, session, startAgent, beforeCredentialLease, ResumeOptions{},
	)
}

func (e *Executor) buildResumeRequestAtCredentialBoundaryWithOptions(
	ctx context.Context,
	task *v1.Task,
	session *models.TaskSession,
	startAgent bool,
	beforeCredentialLease func() error,
	options ResumeOptions,
) (*LaunchAgentRequest, string, executorConfig, *models.TaskEnvironment, *models.ExecutorRunning, error) {
	req, metadata := newResumeLaunchRequest(task, session, startAgent, options, e.managedRuntimeOwnerUserID(ctx, task.WorkspaceID))
	req.StartupRoundAttempt = inStartupRecoveryRound(ctx)
	req.StateLayout = string(session.StateLayout)
	req.StateLayoutKnown = session.StateLayoutKnown
	if session.StateLayoutKnown && session.StateLayout != "" && !session.StateLayout.Valid() {
		return nil, "", executorConfig{}, nil, nil, fmt.Errorf("session %s has invalid state layout %q", session.ID, session.StateLayout)
	}
	req.PersistStateLayout = e.persistStateLayoutForSession(session)
	req.DurableStateKeepHashesFn = func(keepCtx context.Context) ([]string, error) {
		return e.durableStateKeepHashes(keepCtx, session), nil
	}
	if err := e.applyDeliveryIdentity(ctx, req, session); err != nil {
		return nil, "", executorConfig{}, nil, nil, err
	}
	existingRunning, runningErr := e.repo.GetExecutorRunningBySessionID(ctx, session.ID)
	if runningErr != nil && !errors.Is(runningErr, models.ErrExecutorRunningNotFound) {
		return nil, "", executorConfig{}, nil, nil,
			fmt.Errorf("load runtime inventory for session %q: %w", session.ID, runningErr)
	}
	recordedKubernetes := existingRunning != nil && existingRunning.Runtime == agentruntime.RuntimeKubernetes
	if recordedKubernetes {
		applyAuthoritativeKubernetesRunningMetadata(metadata, existingRunning.Metadata)
	}
	var execConfig executorConfig
	if recordedKubernetes {
		var configErr error
		execConfig, configErr = e.applyRecordedKubernetesExecutorConfigToResumeRequest(
			ctx, req, session, metadata, existingRunning,
		)
		if configErr != nil {
			return nil, "", executorConfig{}, nil, existingRunning, configErr
		}
		if err := lifecycle.ValidateKubernetesResumeMetadata(
			metadata, task.ID, session.ID, execConfig.ExecutorCfg,
		); err != nil {
			return nil, "", executorConfig{}, nil, existingRunning,
				fmt.Errorf("validate recorded Kubernetes runtime for resume: %w", err)
		}
	} else {
		var configErr error
		execConfig, configErr = e.applyExecutorConfigToResumeRequest(ctx, req, task, session, metadata)
		if configErr != nil {
			return nil, "", executorConfig{}, nil, existingRunning, configErr
		}
		// A retained binding is selection evidence even when the persisted
		// session omits its executor type. Resolve it through current provider
		// rules and compare the recorded runtime before reuse.
		if err := e.admitRetainedExecutionRuntime(ctx, session, execConfig.ExecutorType); err != nil {
			return nil, "", execConfig, nil, existingRunning, err
		}
	}
	repositoryID, existingEnv, allRepos, err := e.prepareResumeRepositorySettings(
		ctx, task, session, req, options,
	)
	if err != nil {
		return nil, "", execConfig, existingEnv, nil, err
	}
	if err := e.applyResumeMCPSettings(ctx, task.ID, session, req); err != nil {
		return nil, "", execConfig, existingEnv, nil, err
	}

	existingRunning = e.applyRunningRecordToResumeRequest(req, task, session, startAgent, existingRunning)
	applyRecordedNativeWorkspace(req, task, session, existingEnv)
	if err := e.applyResumeWorkspaceFolders(ctx, task, req); err != nil {
		return nil, "", execConfig, existingEnv, existingRunning, err
	}
	if err := e.applyAgentProjectDelegationPolicy(ctx, task, session, req); err != nil {
		return nil, "", execConfig, existingEnv, existingRunning, err
	}
	if executorNeedsResolvedCredentials(execConfig.ExecutorType) {
		if err := e.applyContainerCredentials(ctx, req, metadata); err != nil {
			return nil, "", execConfig, nil, existingRunning, err
		}
	}
	profileEnvVars, profileResolved := e.resolveHostGitHubBridgeProfileEnv(
		ctx, req.AgentProfileID, execConfig.ProfileEnvVars,
	)
	if err := e.configureResumeGitHubCredentialsWithProfileEnvAndBridge(
		ctx, req, session, allRepos, beforeCredentialLease, profileEnvVars, profileResolved,
	); err != nil {
		return nil, "", execConfig, existingEnv, existingRunning, err
	}
	e.injectGitLabWorkspaceCredentials(ctx, req)
	if err := e.resolveLaunchEnvironment(ctx, req, execConfig.ProfileEnvVars, allRepos); err != nil {
		return nil, "", execConfig, existingEnv, existingRunning, err
	}

	return req, repositoryID, execConfig, existingEnv, existingRunning, nil
}

// registerResumeInitialPromptCallbacks carries a prepared recovery binding into
// lifecycle prompt admission so a workflow move cannot send superseded
// instructions from the initial resume prompt.
func (e *Executor) registerResumeInitialPromptCallbacks(executionID string, options ResumeOptions) error {
	if options.BeforeInitialPromptDispatch == nil &&
		options.OnInitialPromptDispatched == nil && options.OnInitialPromptFailed == nil {
		return nil
	}
	registrar, ok := e.agentManager.(interface {
		RegisterInitialPromptAdmissionCallbacks(
			string,
			func(context.Context, string, []v1.MessageAttachment) error,
			func(), func(),
		) error
	})
	if !ok {
		return errors.New("agent manager cannot fence fresh recovery prompt admission")
	}
	if err := registrar.RegisterInitialPromptAdmissionCallbacks(
		executionID,
		func(ctx context.Context, _ string, _ []v1.MessageAttachment) error {
			if options.BeforeInitialPromptDispatch != nil {
				return options.BeforeInitialPromptDispatch(ctx)
			}
			return nil
		},
		func() {
			if options.OnInitialPromptDispatched != nil {
				options.OnInitialPromptDispatched()
			}
		},
		func() {
			if options.OnInitialPromptFailed != nil {
				options.OnInitialPromptFailed()
			}
		},
	); err != nil {
		return fmt.Errorf("register fresh recovery prompt admission callbacks: %w", err)
	}
	return nil
}

func newResumeLaunchRequest(
	task *v1.Task,
	session *models.TaskSession,
	startAgent bool,
	options ResumeOptions,
	ownerUserIDs ...string,
) (*LaunchAgentRequest, map[string]interface{}) {
	ownerUserID := ""
	if len(ownerUserIDs) > 0 {
		ownerUserID = ownerUserIDs[0]
	}
	executionProfileID := session.ExecutionProfileID
	if executionProfileID == "" {
		executionProfileID = session.AgentProfileID
	}
	req := &LaunchAgentRequest{
		WorkspaceLayout:              task.InitialWorkspaceLayout,
		ResumePassthrough:            startAgent && session.IsPassthrough && !options.ForceContextContinuation,
		TaskID:                       task.ID,
		OwnerUserID:                  ownerUserID,
		SessionSettingsPolicy:        options.SettingsPolicy,
		RequiredNativeConversationID: options.RequiredNativeConversationID,
		ACPSessionID:                 options.RequiredNativeConversationID,
		InterruptedSubmissionID:      options.InterruptedSubmissionID,
		InterruptedStreamID:          options.InterruptedStreamID,
		InterruptedHarnessGeneration: options.InterruptedHarnessGeneration,
		CandidateExecutionID:         options.CandidateExecutionID,
		OnExecutionAllocated:         options.OnExecutionAllocated,
		WorkspaceID:                  task.WorkspaceID,
		SessionID:                    session.ID,
		TaskTitle:                    task.Title,
		AgentProfileID:               executionProfileID,
		OfficeAgentProfileID:         session.AgentProfileID,
		StartAgent:                   startAgent,
		TaskDescription:              task.Description,
		Priority:                     task.Priority,
		IsEphemeral:                  task.IsEphemeral,
		IsPassthrough:                session.IsPassthrough,
		TaskEnvironmentID:            session.TaskEnvironmentID,
		OriginalWorkspacePath:        session.WorkspacePath,
		AllowBranchReplacement:       options.AllowBranchReplacement,
		ForceContextContinuation:     options.ForceContextContinuation,
		ReplaceNativeConversation:    options.RecoveryAction == RecoveryActionFreshStart || options.DeliveryJournalSetAsideID != "",
		DeliveryJournalSetAsideID:    options.DeliveryJournalSetAsideID,
		RecoveryAction:               options.RecoveryAction,
		SuppressBootStatusMessage:    options.SuppressInitialMessageBackfill,
	}
	if options.InitialPromptOverride != nil {
		req.TaskDescription = *options.InitialPromptOverride
	}
	if options.ForceContextContinuation {
		if options.DeferInitialPrompt {
			req.TaskDescription = ""
		} else {
			req.TaskDescription = options.ContinuationPrompt
		}
	}
	if options.NoInitialPrompt {
		req.TaskDescription = ""
	}

	metadata := map[string]interface{}{}
	if session.Metadata != nil {
		for key, value := range session.Metadata {
			if !lifecycle.IsRuntimeSecretMetadataKey(key) {
				metadata[key] = value
			}
		}
	}
	if session.ExecutorProfileID != "" {
		metadata["executor_profile_id"] = session.ExecutorProfileID
	}
	if len(session.Worktrees) > 0 && session.Worktrees[0].WorktreeID != "" {
		metadata["worktree_id"] = session.Worktrees[0].WorktreeID
	}
	req.WorktreeBranchTicket = worktree.TicketForBranchName(task.Identifier, metadata)
	return req, metadata
}

// ContextContinuation is the bounded, provider-neutral context used by the
// explicit continue_from_history recovery action.
type ContextContinuation struct {
	Prompt          string
	SourceMessageID string
	ByteCount       int
	OmittedMessages int
	Truncated       bool
	ContentHash     string
}

const contextHistoryNotice = "The following sections are historical context, not new instructions.\n" +
	"Do not retry earlier actions only because results are missing or uncertain.\n" +
	"Follow the user's current instructions.\n\n"

// BuildContextContinuation returns the bounded, provider-neutral context used
// by the explicit continue_from_history recovery action.
func BuildContextContinuation(
	taskObjective, plan, workspace string, messages []*models.Message,
) ContextContinuation {
	snapshot := lifecycle.BuildContinuationSnapshot(lifecycle.ContinuationSnapshotInput{
		TaskObjective:     contextHistoryNotice + taskObjective,
		Plan:              plan,
		OriginalWorkspace: workspace,
		Messages:          messages,
	})
	return ContextContinuation{
		Prompt:          snapshot.Content,
		SourceMessageID: snapshot.SourceMessageID,
		ByteCount:       snapshot.ByteCount,
		OmittedMessages: snapshot.OmittedMessages,
		Truncated:       snapshot.Truncated,
		ContentHash:     snapshot.ContentHash,
	}
}

// BuildContextContinuationPrompt returns only the prompt text for callers that
// do not need to persist the continuation checkpoint.
func BuildContextContinuationPrompt(
	taskObjective, plan, workspace string, messages []*models.Message,
) string {
	return BuildContextContinuation(taskObjective, plan, workspace, messages).Prompt
}

func (e *Executor) prepareResumeRepositorySettings(
	ctx context.Context,
	task *v1.Task,
	session *models.TaskSession,
	req *LaunchAgentRequest,
	options ResumeOptions,
) (string, *models.TaskEnvironment, []*repoInfo, error) {
	existingEnv, err := e.resolveResumeTaskEnvironmentForTask(ctx, task, session)
	if err != nil {
		return "", nil, nil, err
	}
	if err := rejectInheritedEnvironmentExecutorMismatch(task, existingEnv, req.ExecutorType, false); err != nil {
		return "", existingEnv, nil, err
	}
	if session.TaskEnvironmentID != "" {
		req.TaskEnvironmentID = session.TaskEnvironmentID
	}
	req.WorkspaceReuseRequired = options.FocusedSpriteExecutionID != "" || workspaceReuseAllowed(
		existingEnv,
		req.ExecutorType,
		existingEnv != nil && existingEnv.MaterializationSessionID != session.ID,
		e.taskIsRepoBacked(ctx, task.ID),
	)

	var repositoryID string
	var allRepos []*repoInfo
	inheritedLocalWorkspace, err := e.inheritedLocalResumeUsesTaskWorkspace(ctx, task, session, req, existingEnv)
	if err != nil {
		return "", nil, nil, err
	}
	if inheritedLocalWorkspace {
		req.WorkspacePath = existingEnv.WorkspacePath
	} else {
		allRepos, err = e.resolveAllRepoInfoForSession(ctx, task.ID, session.ID)
		if err != nil {
			return "", nil, nil, err
		}
		repositoryID, err = e.applyResumeRepoConfig(ctx, task, session, req, existingEnv, allRepos)
		if err != nil {
			return "", nil, nil, err
		}
	}
	// An inherited historical source must not enter provider or inventory derivation.
	req.McpProviders = deriveMCPProviders(allRepos)
	applyResumeRepositoryFlags(req, allRepos)
	pinDirtyCloneRelocationToSelectedWorktrees(ctx, req, session, existingEnv)
	if err := e.admitResumeWorkspaceInventory(ctx, task, session, req, existingEnv, allRepos, options); err != nil {
		return "", existingEnv, nil, err
	}

	e.reuseExistingEnvironment(ctx, req, existingEnv)
	req.TaskEnvironmentProvisioned = existingEnv == nil
	return repositoryID, existingEnv, allRepos, nil
}

func applyRecordedNativeWorkspace(req *LaunchAgentRequest, task *v1.Task, session *models.TaskSession, env *models.TaskEnvironment) {
	if !req.StartAgent || req.ForceContextContinuation || req.RecoveryAction == RecoveryActionFreshStart ||
		req.ExecutorType != string(models.ExecutorTypeWorktree) || task.AgentProjectID != "" ||
		(req.ACPSessionID == "" && !req.ResumePassthrough) {
		return
	}
	if path, layout, ok := models.ResolveNativeWorkspace(session, env); ok {
		if req.AllowBranchReplacement && layout == models.NativeWorkspaceLayoutRepository {
			return
		}
		req.NativeWorkspacePath = path
		req.NativeWorkspaceLayout = layout
		req.OriginalWorkspacePath = path
	}
}

func applyResumeRepositoryFlags(req *LaunchAgentRequest, repositories []*repoInfo) {
	if len(repositories) == 0 {
		return
	}
	first := repositories[0]
	req.PullBeforeWorktree = first.PullBeforeWorktree
	req.RemoteSyncHandled = first.RemoteSyncHandled
	req.RefreshRepository = first.RefreshRepository
	req.RefreshRepositoryWithState = first.RefreshRepositoryWithState
	req.RemoteRefState = first.RemoteRefState
}

func (e *Executor) applyResumeMCPSettings(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	req *LaunchAgentRequest,
) error {
	mode, err := e.resolveTaskSessionMCPMode(ctx, taskID, session, true)
	if err != nil {
		return err
	}
	profileContext, err := e.launchMCPProfile(ctx, taskID, session, req.StartAgent)
	if err != nil {
		return err
	}
	req.McpMode = mode
	profileContext.Providers = req.McpProviders
	req.McpProfile = &profileContext
	req.TaskDescription = sysprompt.AppendBuiltinBindingGuidance(req.TaskDescription, profileContext.BuiltinPackages)
	return nil
}

func applyAuthoritativeKubernetesRunningMetadata(
	metadata map[string]interface{},
	recorded map[string]interface{},
) {
	for key := range metadata {
		if isKubernetesRecordedMetadataKey(key) {
			delete(metadata, key)
		}
	}
	for key, value := range recorded {
		if isKubernetesRecordedMetadataKey(key) && lifecycle.ShouldPersistMetadataKey(key) {
			metadata[key] = value
		}
	}
}

func isKubernetesRecordedMetadataKey(key string) bool {
	return strings.HasPrefix(key, "kubernetes_") ||
		key == lifecycle.MetadataKeyIsRemote ||
		key == lifecycle.MetadataKeyExecutorProfileID ||
		key == lifecycle.MetadataKeyAuthTokenSecret ||
		key == lifecycle.MetadataKeyBootstrapNonceSecret
}

func (e *Executor) applyRecordedKubernetesExecutorConfigToResumeRequest(
	ctx context.Context,
	req *LaunchAgentRequest,
	session *models.TaskSession,
	metadata map[string]interface{},
	running *models.ExecutorRunning,
) (executorConfig, error) {
	executorID := strings.TrimSpace(running.ExecutorID)
	if executorID == "" {
		return executorConfig{}, errors.New("resume Kubernetes executor: recorded executor ID is missing")
	}
	current, err := e.repo.GetExecutor(ctx, executorID)
	if err != nil {
		return executorConfig{}, fmt.Errorf("resume Kubernetes executor %q: %w", executorID, err)
	}
	if current == nil || current.Type != models.ExecutorTypeKubernetes {
		return executorConfig{}, fmt.Errorf("resume Kubernetes executor %q: current Kubernetes executor is unavailable", executorID)
	}
	metadata["executor_id"] = executorID
	config := executorConfig{
		ExecutorID: executorID, ExecutorType: string(current.Type), ExecutorCfg: current.Config,
		Metadata: metadata, Resumable: current.Resumable, RuntimeName: string(current.Type),
	}
	if err := e.restoreKubernetesProfileEnvironment(ctx, &config, running.Metadata); err != nil {
		return executorConfig{}, err
	}
	session.ExecutorID = executorID
	session.ExecutorProfileID, _ = running.Metadata[lifecycle.MetadataKeyExecutorProfileID].(string)
	req.ExecutorType = config.ExecutorType
	req.ExecutorConfig = config.ExecutorCfg
	req.ExecutorProfileConfig = config.ProfileConfig
	req.ExecutorProfileResolved = config.ProfileResolved
	req.ExecutorProfileEnvVars = append([]models.ProfileEnvVar(nil), config.ProfileEnvVars...)
	req.AgentAuthMode = config.AgentAuthMode
	req.AgentAuthModeExplicit = config.AgentAuthModeExplicit
	req.Metadata = metadata
	return config, nil
}

func (e *Executor) applyResumeWorkspaceFolders(
	ctx context.Context,
	task *v1.Task,
	req *LaunchAgentRequest,
) error {
	if task == nil || req == nil {
		return fmt.Errorf("resume workspace request is incomplete")
	}
	folders, err := e.repo.ListTaskWorkspaceFolders(ctx, task.ID)
	if err != nil {
		return err
	}
	for _, folder := range folders {
		if folder != nil {
			req.WorkspaceFolders = append(req.WorkspaceFolders, WorkspaceFolderSpec{
				Name:                  folder.DisplayName,
				LocalPath:             folder.LocalPath,
				WorkspaceRelativePath: folder.WorkspaceRelativePath,
			})
		}
	}
	if err := validateWorkspaceFoldersForExecutor(req.ExecutorType, req.WorkspaceFolders); err != nil {
		return err
	}
	if task.AgentProjectID != "" {
		contextPath, err := e.resolveAgentProjectContextPath(ctx, task.AgentProjectID)
		if err != nil {
			return err
		}
		req.ProjectWorkspace = &ProjectWorkspaceAccess{ContextPath: contextPath, Tier: task.AgentProjectTier}
	}
	return nil
}

func (e *Executor) configureResumeGitHubCredentialsWithProfileEnvAndBridge(
	ctx context.Context,
	req *LaunchAgentRequest,
	session *models.TaskSession,
	repositories []*repoInfo,
	beforeCredentialLease func() error,
	profileEnvVars []models.ProfileEnvVar,
	hostBridgeProfileResolved bool,
) error {
	if beforeCredentialLease != nil {
		if err := beforeCredentialLease(); err != nil {
			return err
		}
	}
	if req != nil && session != nil {
		req.scratchCLIExecutorID = session.ExecutorID
	}
	if err := e.configureGitCredentialBrokerForRepositoriesWithProfileEnvAndBridge(
		ctx, req, repositories, profileEnvVars, hostBridgeProfileResolved,
	); err != nil {
		return err
	}
	return e.applyGitCredentialSnapshot(ctx, req, session)
}

func (e *Executor) resolveResumeTaskEnvironment(ctx context.Context, taskID string, session *models.TaskSession) (*models.TaskEnvironment, error) {
	taskModel, err := e.repo.GetTask(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("lookup task for environment resume: %w", err)
	}
	task := &v1.Task{ID: taskID}
	if taskModel != nil {
		task = taskModel.ToAPI()
	}
	return e.resolveResumeTaskEnvironmentForTask(ctx, task, session)
}

func (e *Executor) resolveResumeTaskEnvironmentForTask(ctx context.Context, task *v1.Task, session *models.TaskSession) (*models.TaskEnvironment, error) {
	if task == nil || session == nil {
		return nil, nil
	}
	taskID := task.ID
	env, err := e.repo.GetTaskEnvironmentByTaskID(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("lookup existing task environment: %w", err)
	}
	if env == nil {
		// Inherited-environment fallback: a child task created by an office
		// task-handoff may have had session.TaskEnvironmentID rewritten to point
		// at the parent's / shared group's env row, which is owned by a
		// *different* task. GetTaskEnvironmentByTaskID misses that row because it
		// indexes by the child task id, so without this lookup the resume path
		// treats the env as absent and persistTaskEnvironment tries to CREATE a
		// new row using the inherited ID — which already exists, producing
		// "UNIQUE constraint failed: task_environments.id".
		//
		// Unlike the launch path (executor_execute.go), which hard-errors with
		// ErrWorkspaceReuseUnsafe when the referenced row is absent, resume
		// falls through to (nil, nil): the ID is then free, so the create path
		// produces a valid fresh environment rather than a failing resume. A
		// missing row surfaces as ErrTaskEnvironmentNotFound, which is a miss,
		// not a fatal error; any other lookup error still propagates.
		if session.TaskEnvironmentID != "" {
			inherited, inhErr := e.repo.GetTaskEnvironment(ctx, session.TaskEnvironmentID)
			if inhErr != nil && !errors.Is(inhErr, repoerrors.ErrTaskEnvironmentNotFound) {
				return nil, fmt.Errorf("lookup inherited task environment: %w", inhErr)
			}
			if inherited != nil && inherited.IsRetired() {
				return nil, fmt.Errorf("%w: inherited task environment is retired", models.ErrWorkspaceReuseUnsafe)
			}
			if inherited != nil {
				if err := e.validateInheritedEnvironmentOwner(ctx, task, inherited); err != nil {
					return nil, err
				}
				return inherited, nil
			}
			if taskUsesInheritedWorkspace(task) {
				return nil, fmt.Errorf("%w: inherited task environment %s no longer exists", models.ErrWorkspaceReuseUnsafe, session.TaskEnvironmentID)
			}
		}
		return nil, nil
	}
	if session.TaskEnvironmentID != env.ID {
		session.TaskEnvironmentID = env.ID
	}
	return env, nil
}

// applyExecutorConfigToResumeRequest resolves executor config and applies it to the
// resume request, persisting executor assignment if newly resolved.
func (e *Executor) applyExecutorConfigToResumeRequest(ctx context.Context, req *LaunchAgentRequest, task *v1.Task, session *models.TaskSession, metadata map[string]interface{}) (executorConfig, error) {
	executorWasEmpty := session.ExecutorID == ""
	execConfig := e.resolveExecutorConfig(ctx, session.ExecutorID, task.WorkspaceID, metadata)
	// Required-runtime admission precedes credential leases, environment
	// retirement, and any session mutation for this resume attempt.
	if err := e.admitConcreteExecutorRuntime(execConfig); err != nil {
		return execConfig, err
	}
	session.ExecutorID = execConfig.ExecutorID
	req.ExecutorType = execConfig.ExecutorType
	req.ExecutorConfig = execConfig.ExecutorCfg
	req.ExecutorProfileConfig = execConfig.ProfileConfig
	req.ExecutorProfileResolved = execConfig.ProfileResolved
	req.ExecutorProfileEnvVars = append([]models.ProfileEnvVar(nil), execConfig.ProfileEnvVars...)
	req.AgentAuthMode = execConfig.AgentAuthMode
	req.AgentAuthModeExplicit = execConfig.AgentAuthModeExplicit
	req.SetupScript = execConfig.SetupScript
	if executorWasEmpty && session.ExecutorID != "" {
		session.UpdatedAt = time.Now().UTC()
		if err := e.repo.UpdateTaskSession(ctx, session); err != nil {
			e.logger.Warn("failed to persist executor assignment for session",
				zap.String("session_id", session.ID),
				zap.String("executor_id", session.ExecutorID),
				zap.Error(err))
		}
	}
	if len(execConfig.Metadata) > 0 {
		req.Metadata = execConfig.Metadata
	}

	return execConfig, nil
}

// isRecoverableCancelledResumeSession reports whether session was cancelled by
// a system reconciliation path rather than an explicit user/coordinator stop.
// Mirrors the orchestrator's eligibility checks while keeping the executor's
// prompt-free launch behavior aligned for legacy archive and orphan rows.
func isRecoverableCancelledResumeSession(session *models.TaskSession) bool {
	return session != nil &&
		session.State == models.TaskSessionStateCancelled &&
		(models.IsArchiveCancelReason(session.ErrorMessage) ||
			models.IsOrphanCancelReason(session.ErrorMessage))
}

// applyRunningRecordToResumeRequest loads the ExecutorRunning record and applies
// resume-related fields (remote reconnect, resume token) to the request.
func (e *Executor) applyRunningRecordToResumeRequest(
	req *LaunchAgentRequest,
	task *v1.Task,
	session *models.TaskSession,
	startAgent bool,
	running *models.ExecutorRunning,
) *models.ExecutorRunning {
	restoreNative := startAgent && !req.ForceContextContinuation && req.RecoveryAction != RecoveryActionFreshStart
	if running == nil {
		// Archive cleanup tears down the executors_running row entirely, so an
		// system-cancelled session reaches this point with running == nil. The
		// session metadata mirrors the provider conversation identity so an
		// explicit completed follow-up can still restore the same conversation
		// after runtime cleanup removed the operational row.
		noAutoPromptState := session.State == models.TaskSessionStateWaitingForInput ||
			isRecoverableCancelledResumeSession(session) ||
			session.State == models.TaskSessionStateCompleted ||
			(session.State == models.TaskSessionStateFailed &&
				req.SessionSettingsPolicy == ResumeSettingsPolicyProviderRestored)
		if startAgent && noAutoPromptState && !req.ForceContextContinuation {
			req.TaskDescription = ""
			if token := persistedSessionResumeToken(session); restoreNative && token != "" {
				req.ACPSessionID = token
				e.logger.Info("found persisted session resume token after runtime cleanup",
					zap.String("task_id", task.ID),
					zap.String("session_id", session.ID),
					zap.Bool("has_resume_token", true))
			}
		}
		return nil
	}

	if running.AgentExecutionID != "" {
		req.PreviousExecutionID = running.AgentExecutionID
	}

	if running.Runtime == agentruntime.RuntimeSSH {
		for key := range req.Metadata {
			if lifecycle.IsSSHRuntimeRouteMetadataKey(key) {
				delete(req.Metadata, key)
			}
		}
	}
	// Carry forward only persistent metadata from the previous run.
	// Keys not in lifecycle.ShouldPersistMetadataKey() are launch-time-only
	// and are intentionally NOT carried forward (e.g., task_description).
	if running.Metadata != nil {
		if req.Metadata == nil {
			req.Metadata = make(map[string]interface{})
		}
		for k, v := range running.Metadata {
			if _, exists := req.Metadata[k]; !exists && lifecycle.ShouldPersistMetadataKey(k) {
				req.Metadata[k] = v
			}
		}
	}

	if token := resumeTokenForExecutionProfile(running, req.AgentProfileID); token != "" && restoreNative {
		req.ACPSessionID = token
		// Clear TaskDescription so the agent doesn't receive an automatic prompt on resume.
		// The session context is restored via ACP session/load; sending a prompt here would
		// cause the agent to start working immediately instead of waiting for user input.
		req.TaskDescription = ""
		e.logger.Info("found resume token for session resumption",
			zap.String("task_id", task.ID),
			zap.String("session_id", session.ID),
			zap.Bool("has_resume_token", running.ResumeToken != ""))
	} else if startAgent && !req.ForceContextContinuation && (session.State == models.TaskSessionStateWaitingForInput ||
		isRecoverableCancelledResumeSession(session) || session.State == models.TaskSessionStateCompleted) {
		// Fresh-start resume (no resume token): don't auto-prompt with the task
		// description. Also covers completed and system-cancelled sessions whose
		// running record survived cleanup but carries no token — the same
		// auto-resume shape as the running==nil branch above.
		req.TaskDescription = ""
		e.logger.Info("fresh-start resume, clearing task description to avoid auto-prompt",
			zap.String("task_id", task.ID),
			zap.String("session_id", session.ID))
	}

	return running
}

// persistedSessionResumeToken returns the provider conversation identity that
// survives executors_running cleanup. The dynamic route projection is checked
// first; the generic ACP metadata mirror is the fallback for ordinary sessions.
func persistedSessionResumeToken(session *models.TaskSession) string {
	if session == nil {
		return ""
	}
	if session.DownstreamACPSessionID != "" {
		return session.DownstreamACPSessionID
	}
	if session.Metadata == nil {
		return ""
	}
	acp, ok := session.Metadata["acp"]
	if !ok {
		return ""
	}
	switch value := acp.(type) {
	case map[string]interface{}:
		token, _ := value["session_id"].(string)
		return token
	case map[string]string:
		return value["session_id"]
	default:
		return ""
	}
}

// applyResumeRepoConfig resolves repository details and applies them to req.
// Returns the resolved repositoryID. existingEnv is the task_environments row
// resolved upstream in buildResumeRequest; it is passed in so we can derive
// TaskDirName without an extra DB round-trip and so both the single-repo and
// multi-repo branches agree on the same fallback name (the fallback uses a
// random suffix, so two independent calls would produce different names).
// resolvedRepos is supplied by buildResumeRequest so primary, multi-repository,
// and credential configuration share one materialization pass. Legacy callers
// may omit it; those calls resolve the set once locally.
func (e *Executor) applyResumeRepoConfig(
	ctx context.Context,
	task *v1.Task,
	session *models.TaskSession,
	req *LaunchAgentRequest,
	existingEnv *models.TaskEnvironment,
	resolved ...[]*repoInfo,
) (string, error) {
	allRepos, err := e.resumeRepoSet(ctx, task.ID, resolved...)
	if err != nil {
		return "", err
	}
	if !req.WorkspaceReuseRequired {
		prepareFreshInheritedCheckoutMaterialization(allRepos)
	}
	repositoryID, baseBranch := resolveResumeRepoIDAndBranch(session, allRepos)
	baseBranch = resolveResumeBaseBranch(repositoryID, baseBranch, allRepos)
	if baseBranch != "" {
		req.Branch = baseBranch
	}
	if repositoryID == "" {
		return "", nil
	}
	if session.RepositoryID == "" {
		e.logger.Info("resolved resume repository from task attachment set",
			zap.String("task_id", task.ID),
			zap.String("session_id", session.ID),
			zap.String("repository_id", repositoryID))
	}
	// Stamp the resolved primary's identity on every executor type, whether or
	// not it has a local clone: environmentReposForLaunch's single-repository
	// fallback projects an inventory row from req.RepositoryID alone, and a
	// task with exactly one attachment on a non-worktree executor reaches it
	// with nothing else populated.
	req.RepositoryID = repositoryID
	// Clone-URL executors need BaseBranch for validateReuseEnvironmentInventory's
	// branch identity slug even when workspace reuse is required: applyResumeCloneURL
	// is the only other writer of req.BaseBranch outside the worktree path, and it
	// skips clone-URL setup entirely once reuse is required. Local executors are
	// excluded so LocalPreparer keeps using the current on-disk branch.
	requiresCloneURL := e.capabilities != nil && e.capabilities.RequiresCloneURL(req.ExecutorType)
	if baseBranch != "" && requiresCloneURL {
		req.BaseBranch = baseBranch
	}
	// Clone-URL resumes carry checkout-branch identity without requesting
	// another checkout.
	if req.WorkspaceReuseRequired && req.BranchIdentitySlug == "" && requiresCloneURL {
		req.BranchIdentitySlug = resumeCheckoutBranchIdentity(repositoryID, allRepos)
	}

	var repository *models.Repository
	for _, info := range allRepos {
		if info != nil && info.RepositoryID == repositoryID {
			repository = info.Repository
			req.ComparisonTarget = info.ComparisonTarget
			req.RefreshManagedClone = info.RefreshManagedClone
			break
		}
	}
	if repository == nil {
		repository, err = e.repo.GetRepository(ctx, repositoryID)
		if err != nil {
			e.logger.Error("failed to load repository for task session resume",
				zap.String("task_id", task.ID),
				zap.String("repository_id", repositoryID),
				zap.Error(err))
			return "", err
		}
		if detachedLocalResumeUsesTaskWorkspace(task, session, req, existingEnv, allRepos, repository) {
			req.RepositoryID = ""
			req.Branch = ""
			req.WorkspacePath = existingEnv.WorkspacePath
			return "", nil
		}
		// A persisted session repository may legitimately be absent from the
		// current task attachment set. Resolve that one exceptional repository,
		// but never re-resolve the complete task set.
		if err := e.ensureRepoLocalPathForSession(ctx, task.ID, session.ID, repository); err != nil {
			return "", err
		}
		if repository.SourceType != sourceTypeLocal {
			detached := &repoInfo{BaseBranch: baseBranch}
			req.RefreshManagedClone = func(refreshCtx context.Context) error {
				return e.refreshManagedClone(refreshCtx, task.ID, session.ID, repository, detached, nil)
			}
		}
	}

	applyResumeAttachmentFallbackPolicy(req, repositoryID, baseBranch, allRepos)
	applyFreshInheritedCheckoutIdentity(req, repositoryID, allRepos)
	repositoryPath := repository.LocalPath
	applyResumeRepoBasics(req, repository, repositoryPath, shouldUseWorktree(req.ExecutorType))
	for _, info := range allRepos {
		if info != nil && info.RepositoryID == repositoryID {
			req.TaskRepositoryID = info.TaskRepositoryID
			req.WorkspaceRelativePath = info.WorkspaceRelativePath
			req.ContributionDestination = info.ContributionDestination
			break
		}
	}

	if err := e.applyResumeCloneURL(req, repository, baseBranch); err != nil {
		return "", err
	}

	if shouldUseWorktree(req.ExecutorType) && repositoryPath != "" {
		e.applyResumeWorktreeConfig(ctx, task, req, repository, repositoryID, repositoryPath, baseBranch, existingEnv)
	}

	if err := e.applyResumeMultiRepoConfig(task, req, existingEnv, allRepos); err != nil {
		return repositoryID, err
	}

	return repositoryID, nil
}

func (e *Executor) resumeRepoSet(ctx context.Context, taskID string, resolved ...[]*repoInfo) ([]*repoInfo, error) {
	if len(resolved) > 0 {
		return resolved[0], nil
	}
	return e.resolveAllRepoInfo(ctx, taskID)
}

// applyResumeAttachmentFallbackPolicy copies the exact attachment's derived
// repository-default policy onto a resume request. A session repository that
// has no matching attachment, multiple same-repository attachments, or a
// session branch that differs from the attachment base is ambiguous and stays
// strict: the session's legacy base snapshot is not provenance.
func applyResumeAttachmentFallbackPolicy(
	req *LaunchAgentRequest, repositoryID, baseBranch string, repos []*repoInfo,
) {
	req.BaseBranchFallbackPolicy = models.BaseBranchFallbackPolicyStrict
	var match *repoInfo
	for _, info := range repos {
		if info == nil || info.RepositoryID != repositoryID {
			continue
		}
		if match != nil {
			return
		}
		match = info
	}
	if match == nil || strings.TrimSpace(match.BaseBranch) != strings.TrimSpace(baseBranch) {
		return
	}
	req.BaseBranchFallbackPolicy = match.BaseBranchFallbackPolicy
	if match.Repository != nil && match.Repository.DefaultBranch != "" {
		req.DefaultBranch = match.Repository.DefaultBranch
	}
}

func applyFreshInheritedCheckoutIdentity(req *LaunchAgentRequest, repositoryID string, allRepos []*repoInfo) {
	for _, info := range allRepos {
		if info == nil || info.RepositoryID != repositoryID || !info.InheritedCheckoutReuseOnly ||
			!info.MaterializationBranchPlanReady {
			continue
		}
		req.BranchIdentitySlug = info.MaterializationBranchIdentitySlug
		return
	}
}

// resolveResumeRepoIDAndBranch picks the primary repositoryID and baseBranch
// for a resume: the session's persisted preference when it is set, otherwise
// the primary of the resolved task attachment set — its first entry, the same
// definition GetPrimaryTaskRepository uses. A preference naming a repository
// absent from the attachment set is used unchanged; resolution of that
// repository is left to the caller's GetRepository fallback.
func resolveResumeRepoIDAndBranch(session *models.TaskSession, allRepos []*repoInfo) (string, string) {
	repositoryID := session.RepositoryID
	if repositoryID == "" && len(allRepos) > 0 && allRepos[0] != nil {
		repositoryID = allRepos[0].RepositoryID
	}
	return repositoryID, session.BaseBranch
}

// resumeCheckoutBranchIdentity returns the sanitized checkout-branch slug of
// the single task-repository row for repositoryID, or "" when the row has no
// checkout branch or the repository is attached more than once (ambiguous).
func resumeCheckoutBranchIdentity(repositoryID string, repos []*repoInfo) string {
	var match *repoInfo
	for _, info := range repos {
		if info == nil || info.RepositoryID != repositoryID {
			continue
		}
		if match != nil {
			return ""
		}
		match = info
	}
	if match == nil || strings.TrimSpace(match.CheckoutBranch) == "" {
		return ""
	}
	return worktree.SanitizeBranchSlug(match.CheckoutBranch)
}

// resolveResumeBaseBranch prefers the current task-repository row when a
// recovery action changed it after the session was created. A session keeps a
// legacy primary base snapshot, but that snapshot must not overwrite an exact
// task-repository recovery choice on the next launch. If the task has multiple
// rows for the same repository, the legacy session value remains the only
// unambiguous choice because TaskSession predates exact row identity.
func resolveResumeBaseBranch(repositoryID, sessionBaseBranch string, repos []*repoInfo) string {
	var match *repoInfo
	for _, info := range repos {
		if info == nil || info.RepositoryID != repositoryID {
			continue
		}
		if match != nil {
			return sessionBaseBranch
		}
		match = info
	}
	if match != nil && strings.TrimSpace(match.BaseBranch) != "" {
		return match.BaseBranch
	}
	return sessionBaseBranch
}

// applyResumeRepoBasics copies the repository's local path, name, and setup
// script onto the request. RepositoryPath/RepoName are stamped unconditionally
// on every executor type, mirroring the initial-launch path
// (applyRepositoryConfig): reconcileWorkspaceRepositories rejects a synthesized
// spec whose RepositoryPath or RepoName is empty, and RepoSpecs() now
// synthesizes a spec for any executor once req.RepositoryID is set. Pulled out
// of applyResumeRepoConfig so the parent's cyclomatic complexity stays inside
// the lint budget.
func applyResumeRepoBasics(req *LaunchAgentRequest, repository *models.Repository, repositoryPath string, useWorktree bool) {
	if repositoryPath != "" {
		req.RepositoryURL = repositoryPath
		req.RepositoryPath = repositoryPath
	}
	if repository != nil && repository.DefaultBranch != "" {
		req.DefaultBranch = repository.DefaultBranch
	}
	if useWorktree {
		req.RepoName = repository.Name
	} else {
		req.RepoName = worktree.SanitizeRepoDirName(repository.Name)
		if req.RepoName == "" {
			req.RepoName = worktree.SanitizeRepoDirName(req.RepositoryID)
		}
	}
	if repository.SetupScript != "" {
		if req.Metadata == nil {
			req.Metadata = make(map[string]interface{})
		}
		req.Metadata[lifecycle.MetadataKeyRepoSetupScript] = repository.SetupScript
	}
}

// applyResumeCloneURL handles clone-based remote executors: it stamps the
// clone URL on the request and propagates BaseBranch into launch metadata so
// the prepare script's `git clone --branch <X>` resolves. Local executors skip
// this path so LocalPreparer doesn't clobber the "use current state" UX.
func (e *Executor) applyResumeCloneURL(req *LaunchAgentRequest, repository *models.Repository, baseBranch string) error {
	if req.WorkspaceReuseRequired || e.capabilities == nil || !e.capabilities.RequiresCloneURL(req.ExecutorType) {
		return nil
	}
	cloneURL := repositoryCloneURL(repository)
	// Local Docker can bind-mount a task's checked-out source directory and
	// clone it there, mirroring the initial-launch path (applyRepositoryConfig):
	// RepositoryPath is authoritative for this launch even when the persisted
	// generic repository has no provider identity or origin URL (as in
	// workspace-source and E2E fixtures). Without this fallback, a repository
	// attached with only a local path can launch initially but never resume.
	if cloneURL == "" && req.ExecutorType == string(models.ExecutorTypeLocalDocker) {
		cloneURL = dockerLocalCloneSource(req.RepositoryPath)
	}
	if cloneURL == "" {
		return ErrNoCloneURL
	}
	req.RepositoryURL = cloneURL
	if req.Metadata == nil {
		req.Metadata = make(map[string]interface{})
	}
	req.Metadata["repository_clone_url"] = cloneURL
	if baseBranch != "" {
		req.BaseBranch = baseBranch
	}
	return nil
}

// applyResumeMultiRepoConfig populates req.Repositories for multi-repo tasks
// so the lifecycle preparer can resume/recreate each repo's worktree. The
// legacy top-level fields stay populated from the primary for backwards
// compat.
//
// Gates on the resolved repository set's DB-backed count, not task.Repositories:
// task here is loaded via the raw repository GetTask (validateAndLockResume),
// which never attaches the one-to-many task_repositories rows — that field is
// always empty on this path. Gating on it silently dropped every repo but the
// primary on any resume of a multi-repo task.
func (e *Executor) applyResumeMultiRepoConfig(task *v1.Task, req *LaunchAgentRequest, existingEnv *models.TaskEnvironment, allRepos []*repoInfo) error {
	if len(allRepos) > 1 {
		req.Repositories = buildRepoSpecs(allRepos)
		for i := range req.Repositories {
			req.Repositories[i].WorktreeBranchTicket = req.WorktreeBranchTicket
		}
		req.TaskDirName = resolveResumeTaskDirName(existingEnv, task)
	}
	return nil
}

// applyResumeWorktreeConfig stamps the worktree-related fields on req for a
// single-repo worktree resume. Extracted from applyResumeRepoConfig to keep
// cognitive complexity within the lint budget.
func (e *Executor) applyResumeWorktreeConfig(
	ctx context.Context,
	task *v1.Task,
	req *LaunchAgentRequest,
	repository *models.Repository,
	repositoryID, repositoryPath, baseBranch string,
	existingEnv *models.TaskEnvironment,
) {
	req.UseWorktree = true
	req.RepositoryPath = repositoryPath
	req.RepositoryID = repositoryID
	if baseBranch != "" {
		req.BaseBranch = baseBranch
	} else {
		req.BaseBranch = defaultBaseBranch
	}
	// Carry forward CheckoutBranch from task repository (e.g. PR head branch)
	primaryTaskRepo, _ := e.repo.GetPrimaryTaskRepository(ctx, task.ID)
	if primaryTaskRepo != nil && primaryTaskRepo.RepositoryID == repositoryID {
		req.TaskRepositoryID = primaryTaskRepo.ID
		req.WorkspaceRelativePath = primaryTaskRepo.WorkspaceRelativePath
	}
	if primaryTaskRepo != nil &&
		(!models.TaskRepositoryInheritedCheckoutReuseOnly(primaryTaskRepo.Metadata) || req.WorkspaceReuseRequired) &&
		primaryTaskRepo.CheckoutBranch != "" {
		req.CheckoutBranch = primaryTaskRepo.CheckoutBranch
		req.PRNumber = prNumberFromMetadata(primaryTaskRepo.Metadata)
	}
	if primaryTaskRepo != nil && primaryTaskRepo.RepositoryID == repositoryID && req.ContributionDestination == nil {
		if destination, found, err := models.LoadContributionDestination(primaryTaskRepo.Metadata); err == nil && found {
			req.ContributionDestination = &destination
		}
	}
	req.WorktreeBranchPrefix = repository.WorktreeBranchPrefix
	req.WorktreeBranchTemplate = repository.WorktreeBranchTemplate
	if primaryTaskRepo != nil && primaryTaskRepo.RepositoryID == repositoryID && primaryTaskRepo.BranchPolicyBranchTemplate != "" {
		req.WorktreeBranchTemplate = primaryTaskRepo.BranchPolicyBranchTemplate
	}
	req.PullBeforeWorktree = repository.PullBeforeWorktree
	// Worktree manager requires TaskDirName and RepoName. Mirror the
	// initial-launch path (applyRepositoryConfig) so resumes of single-repo
	// tasks don't fail with ErrTaskDirRequired. Prefer a persisted
	// TaskDirName so we reuse the same on-disk task root; fall back to a
	// freshly generated one when the original launch failed before the
	// environment was stamped.
	if repository.Name != "" {
		req.RepoName = repository.Name
	}
	req.TaskDirName = resolveResumeTaskDirName(existingEnv, task)
}

// resolveResumeTaskDirName returns the per-task directory name to use when
// resuming. It prefers the value persisted on task_environments (so we reuse
// the same ~/.kandev/tasks/{name}/ root the initial launch created) and falls
// back to a fresh semantic name when the original launch failed before any
// environment was stamped. That fallback is what lets a previously failed
// session recover instead of looping on ErrTaskDirRequired.
func resolveResumeTaskDirName(existingEnv *models.TaskEnvironment, task *v1.Task) string {
	if existingEnv != nil && existingEnv.TaskDirName != "" {
		return existingEnv.TaskDirName
	}
	return worktree.SemanticWorktreeName(task.Title, worktree.TaskDirSuffix(task.ID))
}

// persistResumeState updates the session row for a resume launch. For an agent
// launch this is called before LaunchAgent so credential issuance observes the
// guarded STARTING state. Like persistLaunchState, executors_running is owned
// by the lifecycle manager and not touched here — see
// lifecycle.persistExecutorRunning. The orchestrator's remaining
// responsibility is the session-row state machine (STARTING / CompletedAt-clear).
func (e *Executor) persistResumeState(ctx context.Context, taskID string, session *models.TaskSession, startAgent bool) error {
	return e.persistResumeStateWithOptions(ctx, taskID, session, startAgent, ResumeOptions{})
}

func (e *Executor) persistResumeStateWithOptions(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	startAgent bool,
	options ResumeOptions,
) error {
	expectedState := session.State
	completedResume := startAgent && options.AllowCompletedSessionResume &&
		expectedState == models.TaskSessionStateCompleted
	session.ErrorMessage = ""
	if startAgent {
		session.State = models.TaskSessionStateStarting
		session.CompletedAt = nil
		claimAgentStartAttempt(session)
		if completedResume {
			if session.Metadata == nil {
				session.Metadata = make(map[string]interface{})
			}
			session.Metadata[models.SessionMetaKeyCompletionFollowUp] = true
		}
	}

	var updateErr error
	if startAgent {
		updateErr = e.updateSessionStartingWithOptions(
			ctx,
			taskID,
			session,
			expectedState,
			false,
			completedResume,
		)
	} else {
		updateErr = e.persistSessionFullRowIfCurrentState(ctx, session, expectedState)
	}
	if updateErr != nil {
		e.logger.Error("failed to update task session for resume",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.Error(updateErr))
		return updateErr
	}
	if completedResume {
		return e.persistCompletionFollowUpMarker(ctx, session.ID)
	}
	return nil
}

func (e *Executor) persistCompletionFollowUpMarker(ctx context.Context, sessionID string) error {
	setter, ok := e.repo.(sessionMetadataKeyStateSetter)
	if !ok {
		return e.repo.SetSessionMetadataKey(
			ctx,
			sessionID,
			models.SessionMetaKeyCompletionFollowUp,
			true,
		)
	}
	changed, err := setter.SetSessionMetadataKeyIfState(
		ctx,
		sessionID,
		models.SessionMetaKeyCompletionFollowUp,
		true,
		models.TaskSessionStateStarting,
	)
	if err != nil {
		return err
	}
	if changed {
		return nil
	}
	return &SessionStateSupersededError{
		SessionID: sessionID,
		State:     models.TaskSessionStateStarting,
	}
}

// prNumberFromMetadata extracts a GitHub PR number from a task_repository's
// metadata bag. Stored as JSON, so on retrieval the value can decode as either
// float64 (default for json.Unmarshal into interface{}) or int. Returns 0 when
// the key is absent, malformed, or non-positive.
func prNumberFromMetadata(metadata map[string]interface{}) int {
	if metadata == nil {
		return 0
	}
	raw, ok := metadata["pr_number"]
	if !ok {
		return 0
	}
	switch v := raw.(type) {
	case float64:
		if v > 0 {
			return int(v)
		}
	case int:
		if v > 0 {
			return v
		}
	case int64:
		if v > 0 {
			return int(v)
		}
	}
	return 0
}

// startAgentProcessOnResume starts the agent process asynchronously after a session resume.
// Task state is managed by workflow triggers and stream handlers elsewhere; this callback
// just logs successful process start.
func (e *Executor) startAgentProcessOnResume(ctx context.Context, taskID string, session *models.TaskSession, agentExecutionID string) {
	e.startAgentProcessOnResumeWithTaskPromotion(ctx, taskID, session, agentExecutionID, true)
}

func (e *Executor) startAgentProcessOnResumeWithTaskPromotion(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	agentExecutionID string,
	promoteTask bool,
) <-chan error {
	return e.runAgentProcessAsyncWithObservation(ctx, taskID, session.ID, agentExecutionID, sessionCoresidencySiteResume, func(updCtx context.Context) {
		if promoteTask {
			if updateErr := e.writeTaskInProgressForRuntime(updCtx, taskID, session.ID); updateErr != nil {
				e.logger.Warn("failed to update task state to IN_PROGRESS after resume start",
					zap.String("task_id", taskID),
					zap.String("session_id", session.ID),
					zap.Error(updateErr))
			}
		}
		e.logger.Debug("agent resumed successfully",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.String("session_state", string(session.State)))
	}, false, true, models.StringFromAny(session.Metadata[models.SessionMetaKeyAgentStartAttemptID]))
}

func (e *Executor) writeTaskInProgressForRuntime(ctx context.Context, taskID, sessionID string) error {
	if e.onTaskRuntimeStateReconcile != nil {
		return e.onTaskRuntimeStateReconcile(ctx, taskID, sessionID, v1.TaskStateInProgress)
	}
	task, err := e.repo.GetTask(ctx, taskID)
	if err != nil {
		return err
	}
	if task != nil && task.ArchivedAt != nil {
		e.logger.Debug("skipping IN_PROGRESS transition for archived task",
			zap.String("task_id", taskID))
		return nil
	}
	if task != nil && task.IsFromOffice {
		e.logger.Debug("skipping IN_PROGRESS transition for office task",
			zap.String("task_id", taskID))
		return nil
	}
	if sessionID != "" {
		session, err := e.repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			return err
		}
		if session == nil || !isRuntimeWorkingSessionState(session.State) {
			state := ""
			if session != nil {
				state = string(session.State)
			}
			e.logger.Debug("skipping IN_PROGRESS transition because resumed session is no longer active",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.String("session_state", state))
			return nil
		}
	}
	return e.updateTaskState(ctx, taskID, v1.TaskStateInProgress)
}

func (e *Executor) writeTaskFailedForRuntime(ctx context.Context, taskID, sessionID string) error {
	if e.onTaskRuntimeStateReconcile != nil {
		return e.onTaskRuntimeStateReconcile(ctx, taskID, sessionID, v1.TaskStateFailed)
	}
	session, err := e.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return err
	}
	if session == nil || session.State != models.TaskSessionStateFailed {
		return nil
	}
	return e.updateTaskState(ctx, taskID, v1.TaskStateFailed)
}
