//revive:disable:file-length-limit // PR watch orchestration shares one provider-state boundary.

package github

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
)

// --- PR Watch operations ---

// CreatePRWatch creates a new PR watch for a (session, repository, branch)
// triple. `repositoryID` may be empty for legacy single-repo callers;
// multi-repo callers must pass the per-task repository_id so each repo gets
// its own watch row. Multi-branch tasks store one watch per branch so a
// secondary branch's push isn't lost behind the primary's existing watch.
func (s *Service) CreatePRWatch(ctx context.Context, sessionID, taskID, repositoryID, owner, repo string, prNumber int, branch string) (*PRWatch, error) {
	return s.createPRWatch(ctx, "", sessionID, taskID, repositoryID, owner, repo, prNumber, branch)
}

func (s *Service) CreatePRWatchForWorkspace(
	ctx context.Context, workspaceID, sessionID, taskID, repositoryID, owner, repo string, prNumber int, branch string,
) (*PRWatch, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return nil, ErrGitHubWorkspaceRequired
	}
	if err := s.authorizeWorkspaceAccess(ctx, workspaceID); err != nil {
		return nil, err
	}
	return s.createPRWatch(ctx, workspaceID, sessionID, taskID, repositoryID, owner, repo, prNumber, branch)
}

func (s *Service) createPRWatch(
	ctx context.Context, workspaceID, sessionID, taskID, repositoryID, owner, repo string, prNumber int, branch string,
) (*PRWatch, error) {
	var unlock func()
	var hostErr error
	ctx, unlock, hostErr = s.lockResourceMutation(ctx, workspaceID)
	if hostErr != nil {
		return nil, hostErr
	}
	defer unlock()
	host, hostErr := s.selectedGitHubHost(ctx, workspaceID)
	if hostErr != nil {
		return nil, hostErr
	}
	if err := s.requireAttachedGitHubHost(ctx, repositoryID, host); err != nil {
		return nil, err
	}

	// Task-owned identity (ADR 2026-08-31-task-owned-pr-watch-identity):
	// look up the canonical watch by task/repository, not by session, so a
	// resumed or concurrent session on the same task/branch reuses the
	// existing watch instead of creating a duplicate. Retired branch and PR
	// identities are checked before choosing which active identity to reuse.
	taskID = s.resolveEffectiveAssociationTaskIDForSession(ctx, sessionID, taskID, repositoryID)
	existing, err := s.getExistingCanonicalPRWatch(ctx, taskID, repositoryID, prNumber, branch)
	if err != nil {
		return nil, err
	}
	// Explicit retirement is checked after resolving the effective owner so a
	// shared worktree cannot create a member-owned watch beside the owner's
	// reserved target.
	if existing != nil && existing.RetiredAt != nil {
		return nil, ErrPRWatchRetired
	}
	// Caller intent is to watch this repository. Clear a stale missing verdict
	// only after retirement admission succeeds.
	s.evictRepoNegative(owner, repo)
	if existing != nil {
		if existing.GitHubHost != host.String() {
			return nil, ErrGitHubHostMismatch
		}
		return existing, nil // already watching this (task, repo, branch/PR)
	}
	w := &PRWatch{
		GitHubHost:   host.String(),
		WorkspaceID:  workspaceID,
		SessionID:    sessionID,
		TaskID:       taskID,
		RepositoryID: repositoryID,
		Owner:        owner,
		Repo:         repo,
		PRNumber:     prNumber,
		Branch:       branch,
	}
	if err := s.store.CreatePRWatch(ctx, w); err != nil {
		return nil, fmt.Errorf("create PR watch: %w", err)
	}
	s.resetPassiveWorkspaceRefreshAdmission(workspaceID)
	s.logger.Info("created PR watch",
		zap.String("session_id", sessionID),
		zap.String("repository_id", repositoryID),
		zap.String("branch", branch),
		zap.Int("pr_number", prNumber))
	return w, nil
}

// getExistingCanonicalPRWatch resolves the task-owned canonical watch for a
// prospective (task, repository, branch/PR) target: discovered identity
// (task_id, repository_id, pr_number) when prNumber is known, otherwise
// searching identity (task_id, repository_id, branch). Shared by
// createPRWatch and ensurePRWatch so both dedupe against the same canonical
// row regardless of which session is asking.
func (s *Service) getExistingCanonicalPRWatch(
	ctx context.Context, taskID, repositoryID string, prNumber int, branch string,
) (*PRWatch, error) {
	retiredBranch, err := s.store.HasRetiredPRWatchByTaskRepoBranch(ctx, taskID, repositoryID, branch)
	if err != nil {
		return nil, err
	}
	if retiredBranch {
		return nil, ErrPRWatchRetired
	}
	if prNumber == 0 {
		return s.store.GetPRWatchByTaskRepoBranch(ctx, taskID, repositoryID, branch)
	}
	byPR, err := s.store.GetPRWatchByTaskRepoPRNumber(ctx, taskID, repositoryID, prNumber)
	if err != nil {
		return nil, err
	}
	byBranch, err := s.store.GetPRWatchByTaskRepoBranch(ctx, taskID, repositoryID, branch)
	if err != nil {
		return nil, err
	}
	if byPR != nil && byPR.RetiredAt != nil {
		return nil, ErrPRWatchRetired
	}
	if byPR != nil {
		return byPR, nil
	}
	if byBranch != nil {
		return byBranch, nil
	}
	return nil, nil
}

// GetPRWatch returns one PR watch after authorizing its stored workspace.
func (s *Service) GetPRWatch(ctx context.Context, id string) (*PRWatch, error) {
	watch, err := s.store.GetPRWatch(ctx, id)
	if err != nil || watch == nil {
		return watch, err
	}
	if err := s.authorizeWorkspaceAccess(ctx, watch.WorkspaceID); err != nil {
		return nil, err
	}
	return watch, nil
}

// GetPRWatchBySessionAndRepo returns the PR watch for a (session, repo) pair.
func (s *Service) GetPRWatchBySessionAndRepo(ctx context.Context, sessionID, repositoryID string) (*PRWatch, error) {
	return s.store.GetPRWatchBySessionAndRepo(ctx, sessionID, repositoryID)
}

// GetPRWatchBySessionRepoAndBranch returns the PR watch for a precise
// (session, repository, branch) triple — used by push detection in
// multi-branch tasks so each branch's push lands on its own watch row.
func (s *Service) GetPRWatchBySessionRepoAndBranch(ctx context.Context, sessionID, repositoryID, branch string) (*PRWatch, error) {
	return s.store.GetPRWatchBySessionRepoAndBranch(ctx, sessionID, repositoryID, branch)
}

// ListPRWatchesBySession returns every PR watch for a session.
func (s *Service) ListPRWatchesBySession(ctx context.Context, sessionID string) ([]*PRWatch, error) {
	return s.store.ListPRWatchesBySession(ctx, sessionID)
}

// ListPRWatchesByTask returns every PR watch for a task.
func (s *Service) ListPRWatchesByTask(ctx context.Context, taskID string) ([]*PRWatch, error) {
	return s.store.ListPRWatchesByTask(ctx, taskID)
}

// ListActivePRWatches returns all active PR watches.
func (s *Service) ListActivePRWatches(ctx context.Context) ([]*PRWatch, error) {
	return s.store.ListActivePRWatches(ctx)
}

// PRWatchCardinality returns aggregate watch-health gauges without exposing
// watch identities.
func (s *Service) PRWatchCardinality(ctx context.Context) (PRWatchCardinality, error) {
	return s.store.PRWatchCardinality(ctx)
}

// ListActivePRWatchesForWorkspace returns active PR watches for one authorized
// workspace. The all-workspaces variant is reserved for identity-less pollers.
func (s *Service) ListActivePRWatchesForWorkspace(ctx context.Context, workspaceID string) ([]*PRWatch, error) {
	if err := s.authorizeWorkspaceAccess(ctx, workspaceID); err != nil {
		return nil, err
	}
	return s.store.ListActivePRWatchesForWorkspace(ctx, workspaceID)
}

// UpdatePRWatchBranchIfSearching atomically updates branch only when pr_number = 0.
func (s *Service) UpdatePRWatchBranchIfSearching(ctx context.Context, watch *PRWatch, branch string) error {
	if watch == nil {
		return nil
	}
	if err := s.store.UpdatePRWatchBranchIfSearching(ctx, watch, branch); err != nil {
		return err
	}
	s.resetPassiveWorkspaceRefreshAdmission(watch.WorkspaceID)
	s.removePRDiscoveryWatchConsumer(watch)
	return nil
}

// UpdatePRWatchPRNumber updates a PR watch's PR number after discovery.
func (s *Service) UpdatePRWatchPRNumber(ctx context.Context, id string, prNumber int) error {
	return s.store.UpdatePRWatchPRNumber(ctx, id, prNumber)
}

// UpdatePRWatchRepository updates a watch's provider repository identity after
// PR discovery. This keeps future status polling on the repository that owns
// the PR rather than the repository used to discover the branch.
func (s *Service) UpdatePRWatchRepository(ctx context.Context, watch *PRWatch, owner, repo string) error {
	return s.store.UpdatePRWatchRepository(ctx, watch, owner, repo)
}

func (s *Service) rebindPRWatchRepository(ctx context.Context, watch *PRWatch, pr *PR) error {
	if watch == nil || pr == nil || strings.TrimSpace(pr.RepoOwner) == "" || strings.TrimSpace(pr.RepoName) == "" {
		return nil
	}
	if sameRepositoryIdentity(watch.Owner, watch.Repo, pr.RepoOwner, pr.RepoName) {
		return nil
	}
	if err := s.store.UpdatePRWatchRepository(ctx, watch, pr.RepoOwner, pr.RepoName); err != nil {
		return fmt.Errorf("update PR watch repository: %w", err)
	}
	watch.Owner = pr.RepoOwner
	watch.Repo = pr.RepoName
	return nil
}

// ResetPRWatch atomically resets a watch's branch and clears its pr_number so
// the poller re-searches for a PR on the new branch. See Store.ResetPRWatch.
func (s *Service) ResetPRWatch(ctx context.Context, id, branch string) error {
	watch, err := s.store.GetPRWatch(ctx, id)
	if err != nil {
		return err
	}
	if err := s.store.ResetPRWatch(ctx, id, branch); err != nil {
		return err
	}
	if watch != nil {
		s.resetPassiveWorkspaceRefreshAdmission(watch.WorkspaceID)
	}
	s.removePRDiscoveryWatchConsumer(watch)
	return nil
}

// CheckPRWatch fetches lightweight PR status for a watch and determines if there are changes.
func (s *Service) CheckPRWatch(ctx context.Context, watch *PRWatch) (*PRStatus, bool, error) {
	if s.client == nil {
		return nil, false, fmt.Errorf("github client not available")
	}
	return s.checkPRWatchWithClient(ctx, s.client, "legacy", watch)
}

func (s *Service) CheckPRWatchForWorkspace(ctx context.Context, watch *PRWatch) (*PRStatus, bool, error) {
	if watch == nil || strings.TrimSpace(watch.WorkspaceID) == "" {
		return nil, false, ErrGitHubWorkspaceRequired
	}
	if err := s.validatePRWatchHost(ctx, watch.WorkspaceID, watch); err != nil {
		return nil, false, err
	}
	ctx = withExpectedGitHubHost(ctx, defaultAuthFlowHost(watch.GitHubHost))
	if err := s.checkPRWatchActive(ctx, watch); err != nil {
		return nil, false, err
	}
	resolved, err := s.resolveAutomationClient(ctx, watch.WorkspaceID, watch.Owner, watch.Repo)
	if err != nil {
		return nil, false, err
	}
	ctx = withGitHubOperationFence(ctx, s, watch.WorkspaceID, resolved)
	status, hasNew, err := s.checkPRWatchWithClient(ctx, resolved.Client, resolved.CacheScope, watch)
	if status != nil {
		copy := *status
		fence := githubOperationFence{service: s, workspaceID: watch.WorkspaceID, resolved: resolved}
		copy.operationFence = &fence
		status = &copy
	}
	return status, hasNew, err
}

func (s *Service) checkPRWatchWithClient(
	ctx context.Context, client Client, cacheScope string, watch *PRWatch,
) (*PRStatus, bool, error) {
	if err := s.checkPRWatchActive(ctx, watch); err != nil {
		return nil, false, err
	}
	ctx = withWorkflowAttentionCollector(ctx, func(
		collectorCtx context.Context, collectorClient Client, owner, repo string, pr *PR,
	) (*workflowObservation, error) {
		return s.collectWorkflowObservation(collectorCtx, collectorClient, cacheScope, owner, repo, pr)
	})
	status, err := client.GetPRStatus(ctx, watch.Owner, watch.Repo, watch.PRNumber)
	if err != nil {
		return nil, false, err
	}

	if err := requireGitHubOperationCurrent(ctx); err != nil {
		return nil, false, err
	}
	hasNew := status.ChecksState != watch.LastCheckStatus || status.ReviewState != watch.LastReviewState ||
		prWatchFeedbackUpdatedSinceWatch(watch, status)
	return status, hasNew, nil
}

func (s *Service) checkPRWatchActive(ctx context.Context, watch *PRWatch) error {
	if watch == nil || watch.ID == "" {
		return ErrPRWatchNotFound
	}
	active, err := s.store.IsPRWatchActive(ctx, watch.ID)
	if err != nil {
		return err
	}
	if active {
		effectiveTaskID := s.resolveEffectiveAssociationTaskIDForSession(
			ctx, watch.SessionID, watch.TaskID, watch.RepositoryID,
		)
		retiredBranch, err := s.store.HasRetiredPRWatchByTaskRepoBranch(
			ctx, effectiveTaskID, watch.RepositoryID, watch.Branch,
		)
		if err != nil {
			return err
		}
		if retiredBranch {
			return ErrPRWatchRetired
		}
		return nil
	}
	current, err := s.store.GetPRWatch(ctx, watch.ID)
	if err != nil {
		return err
	}
	if current == nil {
		return ErrPRWatchNotFound
	}
	return ErrPRWatchRetired
}

// ApplyPRWatchDiscoveryResult applies a provider discovery result only while
// the same active watch lifetime remains current.
func (s *Service) ApplyPRWatchDiscoveryResult(ctx context.Context, watch *PRWatch, pr *PR) (bool, error) {
	applied, _, err := s.applyPRWatchDiscoveryResult(ctx, watch, pr, time.Now().UTC())
	return applied, err
}

func (s *Service) applyPRWatchStatus(
	ctx context.Context, watch *PRWatch, status *PRStatus,
) (bool, error) {
	if watch == nil || status == nil {
		return false, nil
	}
	hasNew := status.ChecksState != watch.LastCheckStatus || status.ReviewState != watch.LastReviewState
	commentAt := prWatchFeedbackWatermark(watch, status)
	hasNew = hasNew || prWatchFeedbackUpdatedSinceWatch(watch, status)
	now := time.Now().UTC()
	err := s.store.UpdatePRWatchTimestamps(ctx, watch.ID, now, commentAt, status.ChecksState, status.ReviewState)
	return hasNew, err
}

// logSyncError logs a PR-watch synchronization failure at ERROR, except when
// the error is a context cancellation. That happens when the poll/sync cycle is
// interrupted by backend shutdown, which is expected teardown rather than a
// fault, so it is downgraded to DEBUG to keep shutdown logs quiet. Mirrors
// Poller.logCleanupError, and like it leaves context.DeadlineExceeded at the
// higher level because a timeout is a real fault.
func (s *Service) logSyncError(msg string, err error, fields ...zap.Field) {
	fields = append(fields, zap.Error(err))
	if errors.Is(err, context.Canceled) {
		s.logger.Debug(msg+" (context canceled during shutdown)", fields...)
		return
	}
	s.logger.Error(msg, fields...)
}

func prWatchFeedbackUpdatedSinceWatch(watch *PRWatch, status *PRStatus) bool {
	if watch == nil || status == nil || status.PR == nil || status.PR.UpdatedAt.IsZero() {
		return false
	}
	return watch.LastCommentAt == nil || status.PR.UpdatedAt.After(*watch.LastCommentAt)
}

func prWatchFeedbackWatermark(watch *PRWatch, status *PRStatus) *time.Time {
	if status != nil && status.PR != nil && !status.PR.UpdatedAt.IsZero() {
		updatedAt := status.PR.UpdatedAt
		if watch != nil && watch.LastCommentAt != nil && watch.LastCommentAt.After(updatedAt) {
			return watch.LastCommentAt
		}
		return &updatedAt
	}
	if watch == nil {
		return nil
	}
	return watch.LastCommentAt
}

// EnsurePRWatch creates a PRWatch with pr_number=0 for a
// (session, repo, branch) triple if one doesn't already exist. The poller
// will detect the PR by searching for the branch on GitHub. `repositoryID`
// is empty for legacy single-repo callers; multi-repo / multi-branch
// callers MUST pass the per-task repository_id and the worktree's branch
// so each branch gets its own watch — keying on (session, repo) alone
// drops secondary branches' watches behind the primary's existing row.
func (s *Service) EnsurePRWatch(ctx context.Context, sessionID, taskID, repositoryID, owner, repo, branch string) (*PRWatch, error) {
	return s.ensurePRWatch(ctx, "", sessionID, taskID, repositoryID, owner, repo, branch)
}

func (s *Service) EnsurePRWatchForWorkspace(
	ctx context.Context, workspaceID, sessionID, taskID, repositoryID, owner, repo, branch string,
) (*PRWatch, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return nil, ErrGitHubWorkspaceRequired
	}
	return s.ensurePRWatch(ctx, workspaceID, sessionID, taskID, repositoryID, owner, repo, branch)
}

func (s *Service) ensurePRWatch(
	ctx context.Context, workspaceID, sessionID, taskID, repositoryID, owner, repo, branch string,
) (*PRWatch, error) {
	var unlock func()
	var hostErr error
	ctx, unlock, hostErr = s.lockResourceMutation(ctx, workspaceID)
	if hostErr != nil {
		return nil, hostErr
	}
	defer unlock()
	host, hostErr := s.selectedGitHubHost(ctx, workspaceID)
	if hostErr != nil {
		return nil, hostErr
	}
	if err := s.requireAttachedGitHubHost(ctx, repositoryID, host); err != nil {
		return nil, err
	}

	// Task-owned identity — see createPRWatch's getExistingCanonicalPRWatch
	// comment. Reusing the canonical searching watch here is what stops a
	// resumed/concurrent session from multiplying watches for the same
	// task/repository/branch (ADR 2026-08-31-task-owned-pr-watch-identity).
	taskID = s.resolveEffectiveAssociationTaskIDForSession(ctx, sessionID, taskID, repositoryID)
	retiredBranch, err := s.store.HasRetiredPRWatchByTaskRepoBranch(ctx, taskID, repositoryID, branch)
	if err != nil {
		return nil, err
	}
	if retiredBranch {
		return nil, ErrPRWatchRetired
	}
	existing, err := s.store.GetPRWatchByTaskRepoBranch(ctx, taskID, repositoryID, branch)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		existing, err = s.store.GetPRWatchByTaskRepoBranchAny(ctx, taskID, repositoryID, branch)
		if err != nil {
			return nil, err
		}
	}
	if existing != nil {
		if existing.GitHubHost != host.String() {
			return nil, ErrGitHubHostMismatch
		}
		if existing.RetiredAt != nil {
			return nil, ErrPRWatchRetired
		}
		return existing, nil
	}
	w := &PRWatch{
		GitHubHost:   host.String(),
		WorkspaceID:  workspaceID,
		SessionID:    sessionID,
		TaskID:       taskID,
		RepositoryID: repositoryID,
		Owner:        owner,
		Repo:         repo,
		PRNumber:     0,
		Branch:       branch,
	}
	if err := s.store.CreatePRWatch(ctx, w); err != nil {
		return nil, fmt.Errorf("ensure PR watch: %w", err)
	}
	s.resetPassiveWorkspaceRefreshAdmission(workspaceID)
	s.logger.Info("created PR watch for task (will search for PR)",
		zap.String("session_id", sessionID),
		zap.String("task_id", taskID),
		zap.String("repository_id", repositoryID),
		zap.String("branch", branch))
	return w, nil
}

// --- Task-PR association ---

// AssociatePRWithTask creates a task-PR association scoped to a specific
// repository. `repositoryID` is repositories.ID — the repository_id COLUMN
// value stored on the task's task_repositories row, NOT that row's own id.
// Passing the row id instead lets two writers disagree on repository_id for
// the same task+PR, so both pass the UNIQUE(task_id, repository_id,
// pr_number) constraint and the PR is associated twice. Empty preserves
// legacy single-repo behavior. Multi-repo callers MUST pass it — empty
// causes ReplaceTaskPR to wipe the entire task's PR rows (legacy "delete
// all" branch), which is what older code relied on.
func (s *Service) AssociatePRWithTask(ctx context.Context, taskID, repositoryID string, pr *PR) (*TaskPR, error) {
	// pr here comes from branch-search discovery (poller.detectPRForWatch) or
	// a batched status result of unknown populated-ness — never assert
	// outcomeFieldsPopulated for this wrapper's callers (AC-11).
	return s.associatePRWithTask(ctx, "", taskID, repositoryID, pr, false, false, TaskPRSourceWatch)
}

// AssociatePRWithTaskForWorkspace is the workspace-scoped variant of
// AssociatePRWithTask; `repositoryID` is repositories.ID, same as there.
func (s *Service) AssociatePRWithTaskForWorkspace(
	ctx context.Context, workspaceID, taskID, repositoryID string, pr *PR,
) (*TaskPR, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return nil, ErrGitHubWorkspaceRequired
	}
	return s.associatePRWithTask(ctx, workspaceID, taskID, repositoryID, pr, false, false, TaskPRSourceWatch)
}

// resolveEffectiveAssociationTaskID redirects a watch-sourced association
// write to the workspace-group owner task, independently of whatever
// producer called in. It exists as defense-in-depth alongside
// internal/orchestrator's resolveEffectivePushTaskID: that helper redirects
// every watch/association call site the orchestrator package controls, but
// Review Round 2 (F4) found a fifth orchestrator producer it had missed, and
// F5 found that redirect alone does nothing for github_pr_watches rows that
// already carry a member task_id from before the fix existed — those stale
// watches keep feeding poller.go's AssociatePRWithTask(watch.TaskID, ...)
// forever, since nothing ever rewrites a watch's task_id. Applying the same
// redirect again at this single private write funnel closes both gaps at
// once: it does not matter which orchestrator producer supplied taskID, or
// whether the watch driving it predates this fix, because every watch-sourced
// write is re-checked here before it lands.
//
// Only applied to source == TaskPRSourceWatch. TaskPRSourceURLLink
// (AssociateExistingPRByURL/ForWorkspace) is a deliberate cross-task action —
// the user explicitly chose to link a specific PR to the task whose card they
// were viewing, independent of worktree sharing — and must never be
// silently rerouted to a different task.
//
// Falls back to taskID unchanged (matching the orchestrator resolver's
// fallback semantics) whenever the redirect can't be safely applied: no
// resolver wired, taskID empty, no group/no distinct owner, the lookup
// errors, the owner task can't be loaded or is archived, or the owner
// doesn't hold repositoryID itself (redirecting would just make
// validateTaskRepositoryID reject the owner and drop the association, which
// is worse than leaving it under the observing task — the same reasoning
// Round 2 applied to resolveEffectivePushTaskID's own repository check).
func (s *Service) resolveEffectiveAssociationTaskIDForSession(
	ctx context.Context, sessionID, taskID, repositoryID string,
) string {
	if taskID == "" {
		return taskID
	}
	resolver := s.workspaceGroupOwnerResolver
	if resolver == nil {
		return taskID
	}
	var ownerTaskID string
	var err error
	if sessionID != "" {
		if sessionResolver, ok := any(resolver).(WorkspaceGroupOwnerSessionResolver); ok {
			ownerTaskID, err = sessionResolver.GetWorkspaceGroupOwnerTaskIDForSession(ctx, taskID, sessionID)
		} else {
			// Keep compatibility with older adapters and focused test doubles.
			ownerTaskID, err = resolver.GetWorkspaceGroupOwnerTaskID(ctx, taskID)
		}
	} else {
		ownerTaskID, err = resolver.GetWorkspaceGroupOwnerTaskID(ctx, taskID)
	}
	if err != nil || ownerTaskID == "" || ownerTaskID == taskID {
		return taskID
	}
	store := s.getTaskIssueStore()
	if store == nil {
		return taskID
	}
	ownerTask, err := store.GetTask(ctx, ownerTaskID)
	if err != nil || ownerTask == nil || ownerTask.ArchivedAt != nil {
		return taskID
	}
	if repositoryID != "" && !s.associationOwnerHoldsRepository(ctx, store, ownerTaskID, repositoryID) {
		return taskID
	}
	s.logger.Info("redirecting watch-sourced PR association to workspace group owner",
		zap.String("from_task_id", taskID),
		zap.String("to_task_id", ownerTaskID),
		zap.String("repository_id", repositoryID))
	return ownerTaskID
}

// associationOwnerHoldsRepository reports whether taskID has a
// task_repositories row for repositoryID. Used by
// resolveEffectiveAssociationTaskID to avoid redirecting into a write that
// validateTaskRepositoryID would reject and associatePRWithTask would then
// silently drop.
func (s *Service) associationOwnerHoldsRepository(ctx context.Context, store TaskIssueStore, taskID, repositoryID string) bool {
	taskRepos, err := store.ListTaskRepositories(ctx, taskID)
	if err != nil {
		return false
	}
	for _, tr := range taskRepos {
		if tr != nil && tr.RepositoryID == repositoryID {
			return true
		}
	}
	return false
}

// reconcileTaskPROwnership repairs an active member-owned row before a
// watch-sourced sync writes the effective owner. The store operation is
// atomic and does not publish an intermediate member event, so one upstream
// observation produces one owner-scoped update.
func (s *Service) reconcileTaskPROwnership(
	ctx context.Context, sessionID, memberTaskID, repositoryID string, prNumber int,
) string {
	ownerTaskID := s.resolveEffectiveAssociationTaskIDForSession(ctx, sessionID, memberTaskID, repositoryID)
	if ownerTaskID == "" || ownerTaskID == memberTaskID || prNumber == 0 || s.store == nil {
		return ownerTaskID
	}
	reconciler, ok := any(s.store).(TaskPROwnershipReconciler)
	if !ok {
		return ownerTaskID
	}
	if _, err := reconciler.ReconcileTaskPROwnership(
		ctx, memberTaskID, ownerTaskID, repositoryID, prNumber,
	); err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to reconcile legacy member task PR",
				zap.String("member_task_id", memberTaskID),
				zap.String("owner_task_id", ownerTaskID),
				zap.String("repository_id", repositoryID),
				zap.Int("pr_number", prNumber),
				zap.Error(err))
		}
	}
	return ownerTaskID
}

// associatePRWithTask creates the task-PR association. outcomeFieldsPopulated
// tells it whether pr came from a full single-PR fetch (AC-10) — only the
// direct GetPR-based callers in this file set it true; the two public
// wrappers above always pass false, preserving their existing callers'
// behavior exactly, because a branch-search or batched-status pr may not
// carry real observations for these fields (AC-11). source is only applied
// when this call creates a brand-new row (see TaskPRSourceWatch /
// TaskPRSourceURLLink) — an existing or restored row keeps its original
// source classification (no backfill). taskID is redirected to the
// workspace-group owner before anything else runs when source is
// TaskPRSourceWatch — see resolveEffectiveAssociationTaskID.
func (s *Service) associatePRWithTask(
	ctx context.Context, workspaceID, taskID, repositoryID string, pr *PR,
	restoreDetached, outcomeFieldsPopulated bool, source string,
) (*TaskPR, error) {
	return s.associatePRWithTaskForSession(ctx, workspaceID, "", taskID, repositoryID, pr,
		restoreDetached, outcomeFieldsPopulated, source)
}

func (s *Service) associatePRWithTaskForSession(
	ctx context.Context, workspaceID, sessionID, taskID, repositoryID string, pr *PR,
	restoreDetached, outcomeFieldsPopulated bool, source string,
) (*TaskPR, error) {
	var unlock func()
	var hostErr error
	ctx, unlock, hostErr = s.lockResourceMutation(ctx, workspaceID)
	if hostErr != nil {
		return nil, hostErr
	}
	defer unlock()
	host, hostErr := s.selectedGitHubHost(ctx, workspaceID)
	if hostErr != nil {
		return nil, hostErr
	}

	originalTaskID := taskID
	if source == TaskPRSourceWatch {
		taskID = s.resolveEffectiveAssociationTaskIDForSession(ctx, sessionID, taskID, repositoryID)

	}
	if err := s.validateTaskRepositoryID(ctx, taskID, repositoryID); err != nil {
		return nil, err
	}
	if err := s.requireAttachedGitHubHost(ctx, repositoryID, host); err != nil {
		return nil, err
	}
	if source == TaskPRSourceWatch && taskID != originalTaskID {
		s.reconcileTaskPROwnership(ctx, sessionID, originalTaskID, repositoryID, pr.Number)
	}

	// Multi-branch: scope the "already-current" short-circuit by exact
	// pr_number too. A task can hold multiple PR rows per (task, repo) on
	// different branches; the legacy by-repo lookup returns whichever row
	// was most recently updated, which would make Associate think the
	// secondary PR is already there (wrong PR number) and skip the insert
	// — or worse, fall through to ReplaceTaskPR which used to delete the
	// sibling row.
	existing, err := s.store.GetTaskPRByRepoAndNumberIncludingDetached(ctx, taskID, repositoryID, pr.Number)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		if existing.GitHubHost != host.String() {
			return nil, ErrGitHubHostMismatch
		}
		if source != TaskPRSourceWatch {
			// A link without a repository keeps its key when the task moves.
			if err := s.store.EnsureTaskWorkspace(ctx, taskID, workspaceID); err != nil {
				return nil, err
			}
		}
		if existing.DetachedAt != nil && restoreDetached {
			// RestoreTaskPR resolves the five outcome-attribution columns
			// itself, inside its own transaction, against the row it is
			// about to overwrite (AC-43, AC-43a) — this caller must not
			// pre-resolve them via resolveTaskPROutcomeFields, since a
			// value resolved here would be stale by the time the store's
			// statement executes.
			restored, restoreErr := s.store.RestoreTaskPR(
				ctx, workspaceID, taskID, repositoryID, &PRStatus{PR: pr, OutcomeFieldsPopulated: outcomeFieldsPopulated},
			)
			if restoreErr != nil || restored == nil {
				return restored, restoreErr
			}
			if s.eventBus != nil {
				event := bus.NewEvent(events.GitHubTaskPRUpdated, "github", restored)
				if err := s.eventBus.Publish(ctx, events.GitHubTaskPRUpdated, event); err != nil {
					s.logger.Debug("failed to publish restored task PR event", zap.Error(err))
				}
			}
			s.reconcileComparisonTargetForTaskPR(ctx, taskID, restored, pr)
			return restored, nil
		}
		if source == TaskPRSourceWatch && existing.DetachedAt == nil && IsObservationTaskPR(existing) {
			adopted, _, adoptErr := s.store.AdoptTaskPRObservationForWatch(
				ctx, taskID, repositoryID, pr.Number,
			)
			if adoptErr != nil {
				return nil, adoptErr
			}
			if adopted != nil {
				existing = adopted
			}
			if IsObservationTaskPR(existing) {
				s.reconcileComparisonTargetForTaskPR(ctx, taskID, existing, pr)
				return existing, nil
			}
			if s.eventBus != nil && existing.DetachedAt == nil {
				event := bus.NewEvent(events.GitHubTaskPRUpdated, "github", existing)
				if err := s.eventBus.Publish(ctx, events.GitHubTaskPRUpdated, event); err != nil {
					s.logger.Debug("failed to publish adopted task PR event", zap.Error(err))
				}
			}
			s.reconcileComparisonTargetForTaskPR(ctx, taskID, existing, pr)
			return existing, nil
		}
		s.reconcileComparisonTargetForTaskPR(ctx, taskID, existing, pr)
		return existing, nil
	}
	tp := &TaskPR{
		GitHubHost:        host.String(),
		WorkspaceID:       workspaceID,
		TaskID:            taskID,
		RepositoryID:      repositoryID,
		Owner:             pr.RepoOwner,
		Repo:              pr.RepoName,
		PRNumber:          pr.Number,
		PRURL:             pr.HTMLURL,
		PRTitle:           pr.Title,
		HeadBranch:        pr.HeadBranch,
		BaseBranch:        pr.BaseBranch,
		HeadSHA:           pr.HeadSHA,
		AuthorLogin:       pr.AuthorLogin,
		State:             pr.State,
		Additions:         pr.Additions,
		Deletions:         pr.Deletions,
		CreatedAt:         pr.CreatedAt,
		MergedAt:          pr.MergedAt,
		ClosedAt:          pr.ClosedAt,
		Source:            source,
		HasMergeConflicts: observedTaskPRMergeConflict(nil, pr, pr.MergeableState),
	}
	// ReplaceTaskPR upserts the row matching (task, repository, pr_number)
	// and resolves the five outcome-attribution columns itself, inside its
	// own transaction, against the row it is about to overwrite (AC-43,
	// AC-43a) — this caller must not pre-resolve them. Multi-branch tasks
	// may already hold sibling rows for the SAME (task, repository) on
	// different PR numbers — ReplaceTaskPR no longer touches them. The
	// early-return above guarantees we only reach this line when no row for
	// the exact pr_number exists yet, so this is a straight insert in
	// steady state; the delete-then-insert form is retained so a retry that
	// races a partial write resolves cleanly.
	replaced, err := s.store.ReplaceTaskPR(ctx, tp, &PRStatus{PR: pr, OutcomeFieldsPopulated: outcomeFieldsPopulated})
	if err != nil {
		return nil, fmt.Errorf("replace task PR: %w", err)
	}
	tp = replaced

	// Publish event for UI
	if s.eventBus != nil {
		event := bus.NewEvent(events.GitHubTaskPRUpdated, "github", tp)
		if err := s.eventBus.Publish(ctx, events.GitHubTaskPRUpdated, event); err != nil {
			s.logger.Debug("failed to publish task PR updated event", zap.Error(err))
		}
	}
	s.reconcileComparisonTargetForTaskPR(ctx, taskID, tp, pr)

	s.logger.Info("associated PR with task",
		zap.String("task_id", taskID),
		zap.String("repository_id", repositoryID),
		zap.Int("pr_number", pr.Number))
	return tp, nil
}

// AssociateExistingPRByURL parses a GitHub PR URL, fetches the PR data, and
// associates it with the given task. No PR watch is created — this is used
// when the caller already knows the PR (e.g. user clicked "+ Task" on a PR
// in the GitHub page), so branch-based discovery is unnecessary. The watch
// for ongoing status sync is still created later when the agent session
// starts (see ensureSessionPRWatch).
//
// Returns the persisted TaskPR row so callers can confirm the association
// and react to errors synchronously, in contrast to AssociatePRByURL's
// fire-and-forget logging. `repositoryID` is repositories.ID, same id space
// as AssociatePRWithTask.
func (s *Service) AssociateExistingPRByURL(ctx context.Context, taskID, repositoryID, prURL string) (*TaskPR, error) {
	if s.client == nil {
		return nil, fmt.Errorf("github client not available")
	}
	owner, repo, prNumber, err := parsePRURL(prURL)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPRURL, err)
	}
	if err := s.validateTaskRepositoryID(ctx, taskID, repositoryID); err != nil {
		return nil, err
	}
	pr, err := s.client.GetPR(ctx, owner, repo, prNumber)
	if err != nil {
		return nil, fmt.Errorf("fetch PR: %w", err)
	}
	tp, err := s.associatePRWithTask(ctx, "", taskID, repositoryID, pr, true, true, TaskPRSourceURLLink)
	if err != nil {
		return nil, fmt.Errorf("associate PR with task: %w", err)
	}
	return tp, nil
}

// AssociateExistingPRByURLForWorkspace is the workspace-scoped variant of
// AssociateExistingPRByURL; `repositoryID` is repositories.ID, same as there.
func (s *Service) AssociateExistingPRByURLForWorkspace(
	ctx context.Context, workspaceID, userID, taskID, repositoryID, prURL string,
) (*TaskPR, error) {
	owner, repo, prNumber, err := parsePRURL(prURL)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPRURL, err)
	}
	if err := s.validateTaskRepositoryID(ctx, taskID, repositoryID); err != nil {
		return nil, err
	}
	if err := s.ensureRepositoryInWorkspaceScope(ctx, workspaceID, owner, repo); err != nil {
		return nil, err
	}
	resolved, err := s.resolvePersonalReadClient(ctx, workspaceID, userID, owner, repo)
	if err != nil {
		return nil, err
	}
	pr, err := resolved.Client.GetPR(ctx, owner, repo, prNumber)
	if err != nil {
		return nil, fmt.Errorf("fetch PR: %w", err)
	}
	tp, err := s.associatePRWithTask(ctx, workspaceID, taskID, repositoryID, pr, true, true, TaskPRSourceURLLink)
	if err != nil {
		return nil, fmt.Errorf("associate PR with task: %w", err)
	}
	return tp, nil
}

// AssociatePRByURL parses a GitHub PR URL, fetches the PR data, creates a PR
// watch, and associates it with the given task. Called after the user
// creates a PR from the UI. `repositoryID` scopes the watch + association to
// a specific per-task repository (multi-repo tasks); empty preserves the
// legacy single-repo behavior. Without this, the second repo's UI-initiated
// PR would overwrite the first's TaskPR row.
func (s *Service) AssociatePRByURL(ctx context.Context, sessionID, taskID, repositoryID, prURL, branch string) {
	if s.client == nil {
		return
	}
	owner, repo, prNumber, err := parsePRURL(prURL)
	if err != nil {
		s.logger.Error("failed to parse PR URL", zap.String("url", prURL), zap.Error(err))
		return
	}
	if err := s.validateTaskRepositoryID(ctx, taskID, repositoryID); err != nil {
		s.logger.Error("invalid task repository for PR association",
			zap.String("task_id", taskID), zap.String("repository_id", repositoryID), zap.Error(err))
		return
	}

	pr, err := s.client.GetPR(ctx, owner, repo, prNumber)
	if err != nil {
		s.logger.Error("failed to fetch PR after creation",
			zap.String("url", prURL), zap.Error(err))
		return
	}

	// Create PR watch for ongoing monitoring
	if branch == "" {
		branch = pr.HeadBranch
	}
	// Resolved once and reused for both writes below: the watch's task_id is
	// its only sync handle (get-or-create, never re-pointed on a hit), so it
	// must agree with the association's task_id or the redirected owner's
	// row never syncs.
	effectiveTaskID := s.resolveEffectiveAssociationTaskIDForSession(ctx, sessionID, taskID, repositoryID)
	if _, watchErr := s.CreatePRWatch(ctx, sessionID, effectiveTaskID, repositoryID, owner, repo, prNumber, branch); watchErr != nil &&
		!errors.Is(watchErr, ErrPRWatchRetired) {
		s.logger.Error("failed to create PR watch after PR creation",
			zap.String("session_id", sessionID), zap.Error(watchErr))
	}

	// Associate PR with task (persists + publishes WS event)
	if _, assocErr := s.associatePRWithTaskForSession(ctx, "", sessionID, taskID, repositoryID, pr, true, true, TaskPRSourceWatch); assocErr != nil {
		s.logger.Error("failed to associate PR with task after creation",
			zap.String("task_id", effectiveTaskID), zap.Error(assocErr))
	}
}

func (s *Service) AssociatePRByURLForWorkspace(
	ctx context.Context, workspaceID, userID, sessionID, taskID, repositoryID, prURL, branch string,
) error {
	if err := s.authorizeWorkspaceAccess(ctx, workspaceID); err != nil {
		return err
	}
	host, err := s.selectedGitHubHost(ctx, workspaceID)
	if err != nil {
		return err
	}
	owner, repo, prNumber, err := parseGitHubContributionURLForHost(prURL, host)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidPRURL, err)
	}
	ctx = withExpectedGitHubHost(ctx, host.String())
	if err := s.validateTaskRepositoryID(ctx, taskID, repositoryID); err != nil {
		return err
	}
	if err := s.ensureRepositoryInWorkspaceScope(ctx, workspaceID, owner, repo); err != nil {
		return err
	}
	resolved, err := s.resolvePersonalReadClient(ctx, workspaceID, userID, owner, repo)
	if err != nil {
		return err
	}
	pr, err := resolved.Client.GetPR(ctx, owner, repo, prNumber)
	if err != nil {
		return fmt.Errorf("fetch PR: %w", err)
	}
	ctx = withGitHubOperationFence(ctx, s, workspaceID, resolved)
	var unlock func()
	ctx, unlock, err = s.lockResourceMutation(ctx, workspaceID)
	if err != nil {
		return err
	}
	defer unlock()
	if branch == "" {
		branch = pr.HeadBranch
	}
	// Resolved once and reused for both writes below: the watch's task_id is
	// its only sync handle (get-or-create, never re-pointed on a hit), so it
	// must agree with the association's task_id or the redirected owner's
	// row never syncs.
	effectiveTaskID := s.resolveEffectiveAssociationTaskIDForSession(ctx, sessionID, taskID, repositoryID)
	if _, err := s.CreatePRWatchForWorkspace(
		ctx, workspaceID, sessionID, effectiveTaskID, repositoryID, owner, repo, prNumber, branch,
	); err != nil {
		return fmt.Errorf("create PR watch: %w", err)
	}
	if _, err := s.associatePRWithTaskForSession(ctx, workspaceID, sessionID, taskID, repositoryID, pr, true, true, TaskPRSourceWatch); err != nil {
		return fmt.Errorf("associate PR with task: %w", err)
	}
	return nil
}

// parsePRURL extracts owner, repo, and PR number from a GitHub PR URL.
// Expected format: https://github.com/{owner}/{repo}/pull/{number}
// Handles trailing slashes, query parameters, and URL fragments.
func parsePRURL(prURL string) (owner, repo string, number int, err error) {
	// Strip trailing whitespace/newlines
	prURL = strings.TrimSpace(prURL)

	// Find the /pull/ segment
	idx := strings.Index(prURL, "/pull/")
	if idx < 0 {
		return "", "", 0, fmt.Errorf("URL does not contain /pull/: %s", prURL)
	}

	// Parse PR number after /pull/, stripping query params, fragments, and trailing slashes
	numStr := prURL[idx+len("/pull/"):]
	if i := strings.IndexAny(numStr, "?#"); i >= 0 {
		numStr = numStr[:i]
	}
	numStr = strings.TrimRight(numStr, "/")
	number, err = strconv.Atoi(numStr)
	if err != nil {
		return "", "", 0, fmt.Errorf("invalid PR number in URL %s: %w", prURL, err)
	}
	if number <= 0 {
		return "", "", 0, fmt.Errorf("invalid PR number in URL %s: must be greater than zero", prURL)
	}

	// Parse owner/repo from path before /pull/
	pathBefore := prURL[:idx]
	// Remove scheme+host prefix (find last two path segments)
	parts := strings.Split(strings.TrimRight(pathBefore, "/"), "/")
	if len(parts) < 2 {
		return "", "", 0, fmt.Errorf("cannot extract owner/repo from URL: %s", prURL)
	}
	repo = parts[len(parts)-1]
	owner = parts[len(parts)-2]
	if owner == "" || repo == "" {
		return "", "", 0, fmt.Errorf("empty owner or repo in URL: %s", prURL)
	}
	return owner, repo, number, nil
}

// GetTaskPR returns the PR association for a task after filtering revoked
// workspace access.
func (s *Service) GetTaskPR(ctx context.Context, taskID string) (*TaskPR, error) {
	tp, err := s.store.GetTaskPR(ctx, taskID)
	if err != nil || tp == nil {
		return tp, err
	}
	if tp.WorkspaceID != "" {
		if err := s.authorizeWorkspaceAccess(ctx, tp.WorkspaceID); err != nil {
			return nil, nil
		}
	}
	return tp, nil
}

// GetTaskPRByOwnerRepoNumber returns the task PR row matching a PR feedback event.
func (s *Service) GetTaskPRByOwnerRepoNumber(ctx context.Context, taskID, owner, repo string, prNumber int) (*TaskPR, error) {
	prs, err := s.store.ListTaskPRsByTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	for _, pr := range prs {
		if pr.Owner == owner && pr.Repo == repo && pr.PRNumber == prNumber {
			return pr, nil
		}
	}
	return nil, nil
}

// ListTaskPRs returns PR associations for multiple tasks, grouped by task_id.
// Multi-repo tasks may have more than one PR per task.
func (s *Service) ListTaskPRs(ctx context.Context, taskIDs []string) (map[string][]*TaskPR, error) {
	return s.ListTaskPRsByTaskIDs(ctx, taskIDs)
}

// filterAuthorizedTaskPRs drops rows whose workspace access was revoked.
func (s *Service) filterAuthorizedTaskPRs(
	ctx context.Context, byTask map[string][]*TaskPR,
) map[string][]*TaskPR {
	if s.workspaceAuthorizer == nil {
		return byTask
	}
	filtered := make(map[string][]*TaskPR, len(byTask))
	authorized := make(map[string]bool)
	for taskID, prs := range byTask {
		kept := make([]*TaskPR, 0, len(prs))
		for _, pr := range prs {
			if pr == nil {
				continue
			}
			workspaceID := pr.WorkspaceID
			if workspaceID != "" {
				allowed, checked := authorized[workspaceID]
				if !checked {
					allowed = s.authorizeWorkspaceAccess(ctx, workspaceID) == nil
					authorized[workspaceID] = allowed
				}
				if !allowed {
					continue
				}
			}
			kept = append(kept, pr)
		}
		if len(kept) > 0 {
			filtered[taskID] = kept
		}
	}
	return filtered
}

// FindTaskIDsByPRNumber returns the IDs of tasks in a workspace associated with
// the given PR number. Used by task search to surface a task by its PR number.
func (s *Service) FindTaskIDsByPRNumber(ctx context.Context, workspaceID string, prNumber int) ([]string, error) {
	return s.store.ListTaskIDsByPRNumber(ctx, workspaceID, prNumber)
}

// ListWorkspaceTaskPRs returns all PR associations for a workspace, grouped by
// task_id. Multi-repo tasks may have more than one PR per task. It returns
// cached data immediately and triggers background refresh for stale entries.
func (s *Service) ListWorkspaceTaskPRs(ctx context.Context, workspaceID string) (map[string][]*TaskPR, error) {
	if err := s.authorizeWorkspaceAccess(ctx, workspaceID); err != nil {
		return nil, err
	}
	result, err := s.store.ListTaskPRsByWorkspaceID(ctx, workspaceID)
	if err != nil {
		return nil, err
	}

	// Collect stale task IDs for background refresh. A task is considered stale
	// if any of its PRs are stale.
	staleTasks := make(map[string]struct{})
	for taskID, prs := range result {
		for _, tp := range prs {
			if tp.LastSyncedAt == nil || s.now().Sub(*tp.LastSyncedAt) >= PRSyncFreshnessWindow {
				staleTasks[taskID] = struct{}{}
				break
			}
		}
	}
	refreshNeeded := len(staleTasks) > 0
	if refreshNeeded || s.admitPassiveWorkspaceRefresh(workspaceID, s.now()) {
		if activeWatches, watchErr := s.store.ListActivePRWatchesForWorkspace(ctx, workspaceID); watchErr != nil {
			s.logger.Debug("list active PR watches for passive refresh failed", zap.Error(watchErr))
		} else {
			for _, watch := range activeWatches {
				if watch != nil && watch.PRNumber == 0 {
					refreshNeeded = true
					break
				}
			}
		}
	}
	if refreshNeeded {
		s.refreshStaleWorkspaceWatches(workspaceID, staleTasks)
	}
	return result, nil
}

func (s *Service) admitPassiveWorkspaceRefresh(workspaceID string, now time.Time) bool {
	if s == nil || strings.TrimSpace(workspaceID) == "" {
		return false
	}
	s.passiveWorkspaceRefreshMu.Lock()
	defer s.passiveWorkspaceRefreshMu.Unlock()
	if last, ok := s.passiveWorkspaceRefreshAt[workspaceID]; ok && !now.Before(last) &&
		now.Sub(last) < searchFastPollInterval {
		return false
	}
	if s.passiveWorkspaceRefreshAt == nil {
		s.passiveWorkspaceRefreshAt = make(map[string]time.Time)
	}
	s.passiveWorkspaceRefreshAt[workspaceID] = now
	return true
}

func (s *Service) resetPassiveWorkspaceRefreshAdmission(workspaceID string) {
	if s == nil || strings.TrimSpace(workspaceID) == "" {
		return
	}
	s.passiveWorkspaceRefreshMu.Lock()
	delete(s.passiveWorkspaceRefreshAt, workspaceID)
	s.passiveWorkspaceRefreshMu.Unlock()
}

// refreshStaleWorkspaceWatches fans in all stale watches across the stale
// tasks and runs ONE batched GraphQL sync, so a 40-watch workspace fires
// ~2 gh subprocess calls instead of 40 (one per_task * five concurrent).
// Best-effort: errors are logged at Debug and the cached result is still
// returned to the caller. Background goroutine so the WS handler returns
// immediately.
//
// Coalesces overlapping refreshes for the same workspace: if a refresh is
// already in flight, subsequent calls drop their stale set on the floor
// and let the running goroutine finish. Without this, the frontend's 5s
// poll (or a burst of workspace events) would stack goroutines that each
// fire a batched GraphQL request, defeating the per-process throttle
// once the cap is small enough to start queueing.
func (s *Service) refreshStaleWorkspaceWatches(workspaceID string, staleTasks map[string]struct{}) {
	if _, inflight := s.inflightWorkspaceRefreshes.LoadOrStore(workspaceID, struct{}{}); inflight {
		return
	}
	// Track the goroutine on the service WaitGroup so Stop() drains it,
	// and derive syncCtx from s.stopCtx so shutdown cancels the in-flight
	// sync instead of letting it run past process teardown. See
	// apps/backend/AGENTS.md "Goroutine ownership and leak testing".
	s.bgWG.Add(1)
	go func() {
		defer s.bgWG.Done()
		defer s.inflightWorkspaceRefreshes.Delete(workspaceID)
		syncCtx, cancel := context.WithTimeout(s.stopCtx, 60*time.Second)
		defer cancel()
		allWatches, unwatched := s.collectStaleWorkspaceSyncTargets(syncCtx, workspaceID, staleTasks)
		allWatches = selectDuePRWatches(syncCtx, allWatches, s.taskActivityProvider, s.now(), s.logger)
		// PRs left behind by a branch handover have no watch to fan in, so
		// they would stay stale on every workspace load. Reconcile them in
		// one batched call for the whole workspace; once a row reaches a
		// terminal state it drops out of this set permanently.
		if len(unwatched) > 0 {
			s.syncUnwatchedTaskPRs(syncCtx, unwatched, workspaceID, false)
		}
		if len(allWatches) == 0 {
			return
		}
		outcome := s.syncWorkspaceWatchesBatched(syncCtx, workspaceID, allWatches, false, false)
		if outcome.Err != nil {
			// Batched fetch failed (noop client, auth blip, GraphQL error).
			// Classify the failure before fallback. Authentication and rate
			// failures are workspace-wide, so another provider call cannot
			// improve the result and would consume the same exhausted budget.
			s.logger.Debug("batched workspace PR sync failed; falling back per-task",
				zap.Int("watches", len(allWatches)), zap.Error(outcome.Err))
			if !prWatchBatchFallbackAllowed(outcome.Err) {
				s.logger.Debug("skipping workspace PR fallback after provider admission failure",
					zap.String("workspace_id", workspaceID), zap.Error(outcome.Err))
				return
			}
			fallbackWatches := prWatchStatusPendingWatches(outcome.Pending)
			if len(fallbackWatches) == 0 {
				fallbackWatches = allWatches
			}
			if fallbackErr := s.refreshWatchesPerWatch(syncCtx, workspaceID, fallbackWatches); fallbackErr != nil {
				s.logger.Debug("workspace PR fallback stopped after provider admission failure",
					zap.String("workspace_id", workspaceID), zap.Error(fallbackErr))
			}
		}
	}()
}

// refreshStaleTasksPerTask is the legacy bounded-concurrency fallback for
// when SyncWatchesBatched can't be used (e.g. NoopClient). Kept small —
// the global gh subprocess semaphore in gh_throttle.go is what actually
// caps fan-out now, the worker pool here just bounds goroutine count.
//
// Blocks until every spawned goroutine returns. The caller relies on this
// to keep `inflightWorkspaceRefreshes` from being cleared while
// TriggerPRSyncAll is still writing PR-watch state — otherwise a follow-up
// refresh for the same workspace could race the still-running fallback.
func (s *Service) refreshStaleTasksPerTask(ctx context.Context, staleTasks map[string]struct{}) {
	sem := make(chan struct{}, 5)
	var wg sync.WaitGroup
	for taskID := range staleTasks {
		// Honor ctx so shutdown / parent-timeout stops queuing new tasks
		// instead of waiting on a busy semaphore slot.
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return
		}
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			defer func() { <-sem }()
			if _, _, syncErr := s.TriggerPRSyncAllPermanentWithOptions(ctx, id, false); syncErr != nil {
				s.logger.Debug("background PR sync failed",
					zap.String("task_id", id), zap.Error(syncErr))
			}
		}(taskID)
	}
	wg.Wait()
}

// refreshWatchesPerWatch is the passive fallback when a workspace batch is
// unavailable. The caller has already applied adaptive due admission, so this
// path checks only the selected watches and cannot turn a slow searching watch
// into an immediate provider call through TriggerPRSyncAll.
func (s *Service) refreshWatchesPerWatch(ctx context.Context, workspaceID string, watches []*PRWatch) error {
	selected := s.selectPassiveFallbackTargets(workspaceID, watches)
	groups := groupPRWatchFallbackTargets(watches)
	// The target budget is deliberately admitted before this loop. Running the
	// small set serially makes the stop rule precise: a rate/auth failure never
	// has more than the current provider call in flight when the remaining
	// targets are abandoned.
	for _, watch := range selected {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := s.refreshPassiveFallbackTarget(ctx, groups[prWatchFallbackTargetKey(watch)])
		if err == nil {
			continue
		}
		s.logger.Debug("background PR watch fallback failed",
			zap.String("watch_id", watch.ID), zap.Error(err))
		if prWatchFallbackShouldStopWorkspace(err) {
			return err
		}
	}
	return nil
}

func (s *Service) refreshPassiveFallbackTarget(ctx context.Context, watches []*PRWatch) error {
	if len(watches) == 0 || watches[0] == nil {
		return nil
	}
	representative := watches[0]
	var snapshot *TaskPR
	var err error
	if representative.PRNumber == 0 {
		snapshot, err = s.triggerPRDetection(ctx, representative, representative.TaskID)
	} else {
		snapshot, err = s.triggerPRStatusSync(ctx, representative, representative.TaskID)
	}
	if err != nil {
		return err
	}
	for _, watch := range watches[1:] {
		if err := s.applyPassiveFallbackSnapshot(ctx, watch, snapshot); err != nil {
			s.logger.Debug("background PR watch fallback apply failed",
				zap.String("watch_id", watch.ID), zap.Error(err))
		}
	}
	return nil
}

func (s *Service) applyPassiveFallbackSnapshot(ctx context.Context, watch *PRWatch, snapshot *TaskPR) error {
	if watch == nil {
		return nil
	}
	if snapshot == nil {
		_, _, err := s.applyPRWatchDiscoveryResult(ctx, watch, nil, time.Now().UTC())
		return err
	}
	status := prStatusFromTaskPRSnapshot(ctx, snapshot)
	if watch.PRNumber == 0 {
		applied, _, err := s.applyPRWatchDiscoveryResult(ctx, watch, status.PR, time.Now().UTC())
		if err != nil || !applied {
			return err
		}
	}
	_, _, err := s.applyPRWatchStatusResult(ctx, watch, status, time.Now().UTC(), false)
	return err
}

func prStatusFromTaskPRSnapshot(ctx context.Context, snapshot *TaskPR) *PRStatus {
	pr := &PR{
		Number:                                snapshot.PRNumber,
		Title:                                 snapshot.PRTitle,
		URL:                                   snapshot.PRURL,
		State:                                 snapshot.State,
		HeadBranch:                            snapshot.HeadBranch,
		HeadSHA:                               snapshot.HeadSHA,
		BaseBranch:                            snapshot.BaseBranch,
		AuthorLogin:                           snapshot.AuthorLogin,
		RepoOwner:                             snapshot.Owner,
		RepoName:                              snapshot.Repo,
		MergeableState:                        snapshot.MergeableState,
		MergeQueueState:                       snapshot.MergeQueueState,
		MergeQueuePosition:                    snapshot.MergeQueuePosition,
		MergeQueueEntryID:                     snapshot.MergeQueueEntryID,
		MergeQueueEntryHeadSHA:                snapshot.MergeQueueEntryHeadSHA,
		MergeQueueEstimatedTimeToMergeSeconds: snapshot.MergeQueueEstimatedTimeToMergeSeconds,
		MergeQueueLastRemovalID:               snapshot.MergeQueueLastRemovalID,
		MergeQueueLastRemovedAt:               snapshot.MergeQueueLastRemovedAt,
		MergeQueueLastRemovalReason:           snapshot.MergeQueueLastRemovalReason,
		MergeQueueLastRemovalBeforeSHA:        snapshot.MergeQueueLastRemovalBeforeSHA,
		Additions:                             snapshot.Additions,
		Deletions:                             snapshot.Deletions,
		CreatedAt:                             snapshot.CreatedAt,
		MergedAt:                              snapshot.MergedAt,
		ClosedAt:                              snapshot.ClosedAt,
	}
	if snapshot.IsDraft != nil {
		pr.Draft = *snapshot.IsDraft
		pr.IsDraftObserved = true
	}
	pr.HasMergeConflicts = snapshot.HasMergeConflicts
	pr.HasMergeConflictsObserved = true
	status := &PRStatus{
		PR:                                    pr,
		InboxEvidence:                         snapshot.InboxEvidence,
		WorkflowAttention:                     snapshot.WorkflowAttention,
		CheckSummary:                          cloneCheckSummary(snapshot.CheckSummary),
		CheckDisplay:                          storedCheckDisplay(snapshot.CheckSummary, snapshot.HeadSHA),
		ChecksState:                           snapshot.ChecksState,
		MergeableState:                        snapshot.MergeableState,
		MergeQueueState:                       snapshot.MergeQueueState,
		MergeQueuePosition:                    snapshot.MergeQueuePosition,
		MergeQueueEntryID:                     snapshot.MergeQueueEntryID,
		MergeQueueEntryHeadSHA:                snapshot.MergeQueueEntryHeadSHA,
		MergeQueueEstimatedTimeToMergeSeconds: snapshot.MergeQueueEstimatedTimeToMergeSeconds,
		MergeQueueLastRemovalID:               snapshot.MergeQueueLastRemovalID,
		MergeQueueLastRemovedAt:               snapshot.MergeQueueLastRemovedAt,
		MergeQueueLastRemovalReason:           snapshot.MergeQueueLastRemovalReason,
		MergeQueueLastRemovalBeforeSHA:        snapshot.MergeQueueLastRemovalBeforeSHA,
		RequiredReviews:                       snapshot.RequiredReviews,
		ChecksTotal:                           snapshot.ChecksTotal,
		ChecksPassing:                         snapshot.ChecksPassing,
		ChecksPopulated:                       true,
		OutcomeFieldsPopulated:                snapshot.IsDraft != nil || snapshot.ChangedFiles != nil || snapshot.MergedByLogin != nil,
		WorkflowAttentionPopulated:            snapshot.WorkflowAttention != nil,
	}
	if group := taskPRSnapshotEvidence(ctx, snapshot, snapshotInboxReviews(snapshot)); group != nil && group.RequestedReviewCount != nil {
		count := *group.RequestedReviewCount
		pr.RequestedReviewCount = &count
		pr.countComplete = !group.RequestCountPartial
		pr.ObservedAt = group.ObservedAt
	}
	if group := taskPRSnapshotReviewHistory(ctx, snapshot); group != nil && group.ReviewCount != nil {
		status.ReviewState = group.ReviewState
		status.ReviewCount = *group.ReviewCount
		status.ReviewCountsPopulated = true
	}
	if group := taskPRSnapshotThreads(ctx, snapshot); group != nil && group.UnresolvedReviewThreads != nil {
		status.UnresolvedReviewThreads = *group.UnresolvedReviewThreads
		status.UnresolvedReviewThreadsPopulated = true
		status.ObservedAt = group.ObservedAt
	}
	return status
}

func snapshotInboxGroup(snapshot *TaskPR, selectGroup func(*InboxEvidence) *InboxEvidenceGroup) *InboxEvidenceGroup {
	if snapshot == nil || snapshot.InboxEvidence == nil {
		return nil
	}
	return selectGroup(snapshot.InboxEvidence)
}

func taskPRSnapshotEvidence(ctx context.Context, snapshot *TaskPR, group *InboxEvidenceGroup) *InboxEvidenceGroup {
	if group == nil || group.Stale || !group.Applicable(snapshot, inboxEvidenceScope(ctx)) {
		return nil
	}
	if fingerprint := inboxEvidenceFingerprint(ctx); fingerprint != "" && group.ConnectionFingerprint != fingerprint {
		return nil
	}
	return group
}

func snapshotInboxReviews(snapshot *TaskPR) *InboxEvidenceGroup {
	return snapshotInboxGroup(snapshot, func(e *InboxEvidence) *InboxEvidenceGroup { return e.Reviews })
}

func taskPRSnapshotReviewHistory(ctx context.Context, snapshot *TaskPR) *InboxEvidenceGroup {
	return taskPRSnapshotEvidence(ctx, snapshot, snapshotInboxGroup(snapshot, func(e *InboxEvidence) *InboxEvidenceGroup { return e.ReviewHistory }))
}

func taskPRSnapshotThreads(ctx context.Context, snapshot *TaskPR) *InboxEvidenceGroup {
	return taskPRSnapshotEvidence(ctx, snapshot, snapshotInboxGroup(snapshot, func(e *InboxEvidence) *InboxEvidenceGroup { return e.Threads }))
}

type passiveFallbackAdmission struct {
	at          time.Time
	workspaceID string
}

func (s *Service) selectPassiveFallbackTargets(workspaceID string, watches []*PRWatch) []*PRWatch {
	if len(watches) == 0 || workspaceID == "" {
		return nil
	}
	byTarget := make(map[string]*PRWatch, len(watches))
	for _, watch := range watches {
		if watch != nil {
			key := prWatchFallbackTargetKey(watch)
			if _, exists := byTarget[key]; !exists {
				byTarget[key] = watch
			}
		}
	}
	ordered := make([]*PRWatch, 0, len(byTarget))
	for _, watch := range byTarget {
		ordered = append(ordered, watch)
	}
	if len(ordered) == 0 {
		return nil
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		return prWatchFallbackTargetKey(ordered[i]) < prWatchFallbackTargetKey(ordered[j])
	})

	now := s.now()
	s.passiveFallbackMu.Lock()
	defer s.passiveFallbackMu.Unlock()
	if s.passiveFallbackTargetCursors == nil {
		s.passiveFallbackTargetCursors = make(map[string]int)
	}
	cutoff := now.Add(-time.Minute)
	retained := s.passiveFallbackAdmissions[:0]
	workspaceUsed := 0
	for _, admission := range s.passiveFallbackAdmissions {
		if !admission.at.After(cutoff) {
			continue
		}
		retained = append(retained, admission)
		if admission.workspaceID == workspaceID {
			workspaceUsed++
		}
	}
	s.passiveFallbackAdmissions = retained
	remaining := minInt(
		prWatchFallbackWorkspaceBudget-workspaceUsed,
		prWatchFallbackCycleBudget-len(s.passiveFallbackAdmissions),
	)
	if remaining <= 0 {
		return nil
	}
	if remaining > len(ordered) {
		remaining = len(ordered)
	}
	cursor := s.passiveFallbackTargetCursors[workspaceID] % len(ordered)
	selected := make([]*PRWatch, 0, remaining)
	for offset := 0; offset < remaining; offset++ {
		selected = append(selected, ordered[(cursor+offset)%len(ordered)])
		s.passiveFallbackAdmissions = append(s.passiveFallbackAdmissions, passiveFallbackAdmission{
			at:          now,
			workspaceID: workspaceID,
		})
	}
	s.passiveFallbackTargetCursors[workspaceID] = (cursor + remaining) % len(ordered)
	return selected
}

// findTaskPRForStatus locates the TaskPR row matching the (task, owner, repo,
// pr_number) tuple from a poll result. Multi-repo tasks can have multiple
// rows for the same task — narrowing by (owner, repo, pr_number) ensures the
// caller updates the right one. Returns nil (no error) when no row exists,
// matching the prior GetTaskPR semantics.
func (s *Service) findTaskPRForStatus(ctx context.Context, taskID string, pr *PR) (*TaskPR, error) {
	rows, err := s.store.ListTaskPRsByTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	expected := ""
	if fence, ok := ctx.Value(githubOperationFenceKey{}).(githubOperationFence); ok {
		expected = fence.resolved.host().String()
	}
	for _, tp := range rows {
		if expected != "" && tp.GitHubHost != expected {
			continue
		}
		if tp.Owner == pr.RepoOwner && tp.Repo == pr.RepoName && tp.PRNumber == pr.Number {
			return tp, nil
		}
	}
	return nil, nil
}

type taskPRSyncState struct {
	checksTotal, checksPassing                           int
	unresolved, reviewCount, pendingReviewCount          int
	reviewState                                          string
	requiredReviews                                      *int
	baseBranch, mergeableState, state                    string
	hasMergeConflicts                                    *bool
	mergeQueueState                                      string
	mergeQueuePosition, mergeQueueEstimate               *int
	mergeQueueEntryID, mergeQueueEntryHeadSHA            string
	mergeQueueLastRemovalID, mergeQueueLastRemovalReason string
	mergeQueueLastRemovalBeforeSHA                       string
	mergeQueueLastRemovedAt                              *time.Time
	headSHA                                              string
	mergedAt, closedAt                                   *time.Time
	isDraft                                              *bool
	changedFiles                                         *int
	mergedByLogin, closedByLogin                         *string
	autoMergeObservedAt                                  *time.Time
	inboxEvidence                                        *InboxEvidence
	workflowAttention                                    *WorkflowAttention
	checkSummary                                         *CheckSummary
}

type taskPRMergeQueueState struct {
	state, entryID, entryHeadSHA                           string
	position, estimate                                     *int
	lastRemovalID, lastRemovalReason, lastRemovalBeforeSHA string
	lastRemovedAt                                          *time.Time
}

func resolveTaskPRMergeQueueState(tp *TaskPR, status *PRStatus) taskPRMergeQueueState {
	var queue taskPRMergeQueueState
	if tp != nil {
		queue.state = tp.MergeQueueState
		queue.position = tp.MergeQueuePosition
		queue.estimate = tp.MergeQueueEstimatedTimeToMergeSeconds
		queue.entryID = tp.MergeQueueEntryID
		queue.entryHeadSHA = tp.MergeQueueEntryHeadSHA
		queue.lastRemovalID = tp.MergeQueueLastRemovalID
		queue.lastRemovedAt = tp.MergeQueueLastRemovedAt
		queue.lastRemovalReason = tp.MergeQueueLastRemovalReason
		queue.lastRemovalBeforeSHA = tp.MergeQueueLastRemovalBeforeSHA
	}
	if status == nil || status.PR == nil {
		return queue
	}
	if strings.EqualFold(status.PR.State, prStateMerged) || strings.EqualFold(status.PR.State, prStateClosed) {
		queue.state, queue.position, queue.estimate = "", nil, nil
		queue.entryID, queue.entryHeadSHA = "", ""
	} else if status.mergeQueuePopulated {
		queue.state = normalizeMergeQueueState(status.MergeQueueState)
		queue.position = positiveIntPtr(status.MergeQueuePosition)
		queue.estimate = nonNegativeIntPtr(status.MergeQueueEstimatedTimeToMergeSeconds)
		queue.entryID = status.MergeQueueEntryID
		queue.entryHeadSHA = status.MergeQueueEntryHeadSHA
	} else {
		// REST and gh CLI status reads do not expose merge-queue fields. They
		// are still authoritative for the absence of an active entry once the
		// PR itself was fetched, so do not let an old GraphQL entry identifier
		// keep auto-merge blocked indefinitely.
		queue.state, queue.position, queue.estimate = "", nil, nil
		queue.entryID, queue.entryHeadSHA = "", ""
	}
	if status.mergeQueueRecoveryPopulated && shouldApplyTaskPRMergeQueueRemoval(queue, status) {
		queue.lastRemovalID = status.MergeQueueLastRemovalID
		queue.lastRemovedAt = status.MergeQueueLastRemovedAt
		queue.lastRemovalReason = status.MergeQueueLastRemovalReason
		queue.lastRemovalBeforeSHA = status.MergeQueueLastRemovalBeforeSHA
	}
	return queue
}

func shouldApplyTaskPRMergeQueueRemoval(current taskPRMergeQueueState, status *PRStatus) bool {
	if status == nil || status.MergeQueueLastRemovalID == "" || current.lastRemovalID == status.MergeQueueLastRemovalID {
		return false
	}
	if current.lastRemovalID == "" || current.lastRemovedAt == nil {
		return true
	}
	if status.MergeQueueLastRemovedAt == nil {
		return false
	}
	return status.MergeQueueLastRemovedAt.After(*current.lastRemovedAt)
}

// resolveTaskPROutcomeFields applies the populated/preserve dance for the
// five outcome-attribution columns, split out of prepareTaskPRSyncState to
// keep that function's complexity within the repo's lint limits (see the
// cyclomatic-complexity suppression on SyncTaskPR below).
//
//   - is_draft / changed_files each follow their own presence flag
//     (status.PR.IsDraftObserved / status.PR.ChangedFilesObserved) rather
//     than the whole-group status.OutcomeFieldsPopulated: a group marked
//     populated is not a promise that every field in it arrived, so a
//     populated sync whose upstream response omitted or nulled one of these
//     two writes NULL for that column specifically, not the decoder's zero
//     value (AC-12a). merged_by_login stays keyed off the group flag alone
//     (nil merged_by_login when upstream reports no merger, never "").
//     An unpopulated group preserves all three stored values verbatim,
//     including NULL (AC-13).
//   - closed_by_login follows status.ClosureAttributionPopulated the same
//     way (AC-14, AC-15) — only the GraphQL path ever sets it.
//   - auto_merge_observed_at is a latch: set once, on the first populating
//     sync that observes auto-merge armed while the stored value is NULL,
//     and never cleared or overwritten afterwards (AC-16, AC-17).
func resolveTaskPROutcomeFields(tp *TaskPR, status *PRStatus) (
	isDraft *bool, changedFiles *int, mergedByLogin, closedByLogin *string, autoMergeObservedAt *time.Time,
) {
	isDraft, changedFiles, mergedByLogin = tp.IsDraft, tp.ChangedFiles, tp.MergedByLogin
	if status.OutcomeFieldsPopulated {
		isDraft = nil
		if status.PR.IsDraftObserved {
			draft := status.PR.Draft
			isDraft = &draft
		}
		changedFiles = nil
		if status.PR.ChangedFilesObserved {
			files := status.PR.ChangedFiles
			changedFiles = &files
		}
		mergedByLogin = nil
		if status.PR.MergedByLogin != "" {
			login := status.PR.MergedByLogin
			mergedByLogin = &login
		}
	}

	closedByLogin = tp.ClosedByLogin
	if status.ClosureAttributionPopulated {
		login := status.ClosedByLogin
		closedByLogin = &login
	}

	autoMergeObservedAt = tp.AutoMergeObservedAt
	if status.OutcomeFieldsPopulated && status.PR.AutoMergeEnabled && tp.AutoMergeObservedAt == nil {
		now := time.Now().UTC()
		autoMergeObservedAt = &now
	}
	return isDraft, changedFiles, mergedByLogin, closedByLogin, autoMergeObservedAt
}

// resolveTerminalMergeState keeps a row that already reached "merged" there.
// GitHub cannot un-merge a PR, so a live read reporting anything else for a
// merged row is stale — an eventually-consistent REST reply, or a fetch that
// started before a concurrent writer observed the merge. Without this, two
// writers racing the same PR could flip its badge back to green.
//
// Only "merged" is guarded. The PR detail panel used to apply a full
// merged > closed > open rank client-side; that is deliberately not ported,
// because closed -> open is a real transition (a PR can be reopened on GitHub)
// and ranking it as a regression would pin every reopened PR closed forever.
func resolveTerminalMergeState(tp *TaskPR, pr *PR) (string, *time.Time, *time.Time) {
	if tp.State == prStateMerged && pr.State != prStateMerged {
		return tp.State, tp.MergedAt, tp.ClosedAt
	}
	return pr.State, pr.MergedAt, pr.ClosedAt
}

func (s *Service) prepareTaskPRSyncState(ctx context.Context, tp *TaskPR, status *PRStatus) taskPRSyncState {
	return s.prepareTaskPRSyncStateWithRequiredReviews(ctx, tp, status, true)
}

func (s *Service) prepareTaskPRSyncStateWithRequiredReviews(
	ctx context.Context, tp *TaskPR, status *PRStatus, fetchRequiredReviews bool,
) taskPRSyncState {
	// Some sync paths (notably the batched GraphQL poller) don't populate
	// ChecksTotal / ChecksPassing — they only carry the rollup state. The
	// caller sets status.ChecksPopulated=true when it actually counted
	// checks; otherwise we preserve the persisted values so the popover
	// doesn't flap to "0/0" between a rich REST sync and a lightweight
	// GraphQL one. When the populated counter says 0/0 it really is 0/0
	// (e.g. all workflows were removed from the PR), so we honor it.
	nextChecksTotal, nextChecksPassing := tp.ChecksTotal, tp.ChecksPassing
	if status.ChecksPopulated {
		nextChecksTotal = status.ChecksTotal
		nextChecksPassing = status.ChecksPassing
	}
	// Same Populated/preserve dance for unresolved review threads — the
	// REST path doesn't fetch them, so blindly writing status.UnresolvedReviewThreads
	// would clobber the non-zero value set by the GraphQL path on every poll.
	nextUnresolved := tp.UnresolvedReviewThreads
	threadObservationStale := taskPRThreadObservationIsStale(ctx, tp, status)
	if status.UnresolvedReviewThreadsPopulated && !threadObservationStale {
		nextUnresolved = status.UnresolvedReviewThreads
	}
	// Review history and request totals keep separate presence and freshness.
	reviewObservationStale := taskPRReviewObservationIsStale(ctx, tp, status)
	reviewHistoryStale := taskPRReviewHistoryObservationIsStale(ctx, tp, status)
	headChanged := status.PR.HeadSHA != "" && status.PR.HeadSHA != tp.HeadSHA
	nextReviewCount, nextPendingReviewCount := tp.ReviewCount, tp.PendingReviewCount
	previousReviewState := tp.ReviewState
	if headChanged {
		nextReviewCount, nextPendingReviewCount = 0, 0
		previousReviewState = ""
	}
	if status.ReviewCountsPopulated && !reviewHistoryStale {
		nextReviewCount = status.ReviewCount
	}
	acceptedReviewRequestCount := taskPRAcceptedReviewRequestCount(ctx, tp, status, reviewObservationStale)
	if acceptedReviewRequestCount != nil {
		nextPendingReviewCount = *acceptedReviewRequestCount
	}
	nextReviewState := resolveTaskPRReviewState(previousReviewState, status, acceptedReviewRequestCount, reviewHistoryStale)
	// PRs can be retargeted to a different base branch; pick up the new
	// branch from status.PR before resolving branch-protection so we don't
	// indefinitely surface the wrong rule.
	nextBaseBranch := tp.BaseBranch
	if status.PR.BaseBranch != "" && status.PR.BaseBranch != tp.BaseBranch {
		nextBaseBranch = status.PR.BaseBranch
	}
	// RequiredReviews comes from branch protection, fetched separately.
	// Treat nil as "unknown — don't touch"; only write when the caller has it
	// or our cache resolves the rule for this base branch.
	nextRequiredReviews := tp.RequiredReviews
	if status.RequiredReviews != nil {
		nextRequiredReviews = status.RequiredReviews
	} else if fetchRequiredReviews {
		if fetched := s.fetchRequiredReviewsForTaskPR(ctx, tp, nextBaseBranch); fetched != nil {
			nextRequiredReviews = fetched
		}
	}
	// GitHub reports draft status separately from mergeStateStatus and can
	// return CLEAN for a draft PR. Persist the effective blocker so every
	// TaskPR consumer agrees that drafts are not ready to merge.
	nextMergeableState := status.MergeableState
	if status.PR.Draft {
		nextMergeableState = "draft"
	}
	queue := resolveTaskPRMergeQueueState(tp, status)
	nextState, nextMergedAt, nextClosedAt := resolveTerminalMergeState(tp, status.PR)
	nextHeadSHA := tp.HeadSHA
	if status.PR.HeadSHA != "" {
		nextHeadSHA = status.PR.HeadSHA
	}
	nextWorkflowAttention := resolveTaskPRWorkflowAttention(tp, status, nextHeadSHA)
	nextCheckSummary := resolveTaskPRCheckSummary(tp, status, nextHeadSHA)
	nextIsDraft, nextChangedFiles, nextMergedByLogin, nextClosedByLogin, nextAutoMergeObservedAt :=
		resolveTaskPROutcomeFields(tp, status)
	return taskPRSyncState{
		checksTotal: nextChecksTotal, checksPassing: nextChecksPassing,
		unresolved: nextUnresolved, reviewCount: nextReviewCount, pendingReviewCount: nextPendingReviewCount,
		reviewState:     nextReviewState,
		requiredReviews: nextRequiredReviews, baseBranch: nextBaseBranch, mergeableState: nextMergeableState,
		hasMergeConflicts: observedTaskPRMergeConflict(tp.HasMergeConflicts, status.PR, status.MergeableState),
		mergeQueueState:   queue.state, mergeQueuePosition: queue.position, mergeQueueEstimate: queue.estimate,
		mergeQueueEntryID: queue.entryID, mergeQueueEntryHeadSHA: queue.entryHeadSHA,
		mergeQueueLastRemovalID: queue.lastRemovalID, mergeQueueLastRemovalReason: queue.lastRemovalReason,
		mergeQueueLastRemovalBeforeSHA: queue.lastRemovalBeforeSHA, mergeQueueLastRemovedAt: queue.lastRemovedAt,
		headSHA: nextHeadSHA,
		state:   nextState, mergedAt: nextMergedAt, closedAt: nextClosedAt,
		isDraft: nextIsDraft, changedFiles: nextChangedFiles,
		mergedByLogin: nextMergedByLogin, closedByLogin: nextClosedByLogin,
		autoMergeObservedAt: nextAutoMergeObservedAt,
		inboxEvidence:       resolveTaskPRInboxEvidence(ctx, tp, status, nextHeadSHA),
		workflowAttention:   nextWorkflowAttention,
		checkSummary:        nextCheckSummary,
	}
}

func taskPRReviewObservationIsStale(ctx context.Context, tp *TaskPR, status *PRStatus) bool {
	return taskPRInboxEvidenceObservationIsStale(
		ctx, tp, status, reviewRequestObservedAt(status), taskPRInboxReviews(tp),
	)
}

func taskPRReviewHistoryObservationIsStale(ctx context.Context, tp *TaskPR, status *PRStatus) bool {
	return taskPRInboxEvidenceObservationIsStale(
		ctx, tp, status, reviewHistoryObservedAt(status), taskPRInboxReviewHistory(tp),
	)
}

func taskPRThreadObservationIsStale(ctx context.Context, tp *TaskPR, status *PRStatus) bool {
	return taskPRInboxEvidenceObservationIsStale(
		ctx, tp, status, threadObservationAt(status), taskPRInboxThreads(tp),
	)
}

func resolveTaskPRReviewState(previous string, status *PRStatus, requestedCount *int, historyStale bool) string {
	if status.ReviewCountsPopulated && !historyStale {
		return resolvePopulatedTaskPRReviewState(previous, status.ReviewState, requestedCount)
	}
	if requestedCount != nil {
		if *requestedCount > 0 && previous == "" {
			return computedReviewStatePending
		}
		if *requestedCount == 0 && previous == computedReviewStatePending {
			return ""
		}
	}
	return previous
}

func resolvePopulatedTaskPRReviewState(previous, historyState string, requestedCount *int) string {
	if historyState != "" && historyState != computedReviewStatePending {
		return historyState
	}
	if requestedCount != nil {
		if *requestedCount > 0 {
			return computedReviewStatePending
		}
		return ""
	}
	if previous == computedReviewStatePending {
		return previous
	}
	return ""
}

func taskPRAcceptedReviewRequestCount(ctx context.Context, tp *TaskPR, status *PRStatus, requestsStale bool) *int {
	headChanged := status != nil && status.PR != nil && status.PR.HeadSHA != "" && tp != nil && status.PR.HeadSHA != tp.HeadSHA
	if status != nil && status.PR != nil && status.PR.RequestedReviewCount != nil && !requestsStale {
		count := *status.PR.RequestedReviewCount
		if taskPRRequestCountPartial(status.PR) && !headChanged {
			count = maxReviewRequestCount(count, taskPRPreviousReviewRequestCount(ctx, tp))
		}
		return &count
	}
	if headChanged {
		return nil
	}
	return taskPRPreviousReviewRequestCountPtr(ctx, tp)
}

func taskPRRequestCountPartial(pr *PR) bool {
	return pr != nil && pr.RequestedReviewCount != nil &&
		*pr.RequestedReviewCount > 0 && !pr.countComplete
}

func taskPRPreviousReviewRequestCount(ctx context.Context, tp *TaskPR) int {
	if tp == nil {
		return 0
	}
	previous := taskPRInboxReviews(tp)
	if previous == nil {
		return tp.PendingReviewCount
	}
	if previous.RequestedReviewCount == nil || !previous.Applicable(tp, inboxEvidenceScope(ctx)) {
		return 0
	}
	return maxReviewRequestCount(tp.PendingReviewCount, *previous.RequestedReviewCount)
}

func taskPRPreviousReviewRequestCountPtr(ctx context.Context, tp *TaskPR) *int {
	previous := taskPRInboxReviews(tp)
	if previous == nil || previous.RequestedReviewCount == nil || !previous.Applicable(tp, inboxEvidenceScope(ctx)) {
		return nil
	}
	return previous.RequestedReviewCount
}

func taskPRInboxEvidenceObservationIsStale(
	ctx context.Context, tp *TaskPR, status *PRStatus, observedAt time.Time, previous *InboxEvidenceGroup,
) bool {
	if tp == nil || status == nil || status.PR == nil || observedAt.IsZero() ||
		status.PR.HeadSHA == "" || status.PR.HeadSHA != tp.HeadSHA {
		return false
	}
	return previous.Applicable(tp, inboxEvidenceScope(ctx)) && observedAt.Before(previous.ObservedAt)
}

func taskPRInboxReviews(tp *TaskPR) *InboxEvidenceGroup {
	if tp == nil || tp.InboxEvidence == nil {
		return nil
	}
	return tp.InboxEvidence.Reviews
}

func taskPRInboxReviewHistory(tp *TaskPR) *InboxEvidenceGroup {
	if tp == nil || tp.InboxEvidence == nil {
		return nil
	}
	return tp.InboxEvidence.ReviewHistory
}

func taskPRInboxThreads(tp *TaskPR) *InboxEvidenceGroup {
	if tp == nil || tp.InboxEvidence == nil {
		return nil
	}
	return tp.InboxEvidence.Threads
}

func reviewRequestObservedAt(status *PRStatus) time.Time {
	if status == nil || status.PR == nil {
		return time.Time{}
	}
	if status.InboxEvidence != nil && status.InboxEvidence.Reviews != nil &&
		status.InboxEvidence.Reviews.RequestedReviewCount != nil {
		return status.InboxEvidence.Reviews.ObservedAt
	}
	return status.PR.ObservedAt
}

func threadObservationAt(status *PRStatus) time.Time {
	if status != nil && status.InboxEvidence != nil && status.InboxEvidence.Threads != nil &&
		status.InboxEvidence.Threads.UnresolvedReviewThreads != nil {
		return status.InboxEvidence.Threads.ObservedAt
	}
	if status == nil {
		return time.Time{}
	}
	return status.ObservedAt
}

func observedPRMergeConflict(previous *bool, mergeableState string) *bool {
	switch strings.ToLower(strings.TrimSpace(mergeableState)) {
	case "dirty":
		value := true
		return &value
	case "", "unknown":
		return previous
	default:
		value := false
		return &value
	}
}

// observedTaskPRMergeConflict prefers independent snapshot evidence over effective mergeability.
func observedTaskPRMergeConflict(previous *bool, pr *PR, mergeableState string) *bool {
	if pr != nil && pr.HasMergeConflictsObserved {
		if pr.HasMergeConflicts == nil {
			return previous
		}
		value := *pr.HasMergeConflicts
		return &value
	}
	return observedPRMergeConflict(previous, mergeableState)
}

func effectivePRMergeableState(pr *PR) string {
	if pr.Draft {
		return "draft"
	}
	return pr.MergeableState
}

func taskPRChangedFields(tp *TaskPR, status *PRStatus, next taskPRSyncState) []string {
	if tp == nil || status == nil || status.PR == nil {
		return nil
	}
	changed := make([]string, 0, 16)
	changed = appendChangedField(changed, "head_sha", tp.HeadSHA != next.headSHA)
	changed = appendChangedField(changed, "state", tp.State != next.state)
	changed = appendChangedField(changed, "pr_title", tp.PRTitle != status.PR.Title)
	changed = appendChangedField(changed, "additions", tp.Additions != status.PR.Additions)
	changed = appendChangedField(changed, "deletions", tp.Deletions != status.PR.Deletions)
	changed = appendChangedField(changed, "review_state", tp.ReviewState != next.reviewState)
	changed = appendChangedField(changed, "checks_state", tp.ChecksState != status.ChecksState)
	changed = appendChangedField(changed, "mergeable_state", tp.MergeableState != next.mergeableState)
	changed = appendChangedField(changed, "has_merge_conflicts", !boolPtrEqual(tp.HasMergeConflicts, next.hasMergeConflicts))
	changed = appendChangedField(changed, "merge_queue_state", tp.MergeQueueState != next.mergeQueueState)
	changed = appendChangedField(changed, "merge_queue_position", !intPtrEqual(tp.MergeQueuePosition, next.mergeQueuePosition))
	changed = appendChangedField(changed, "merge_queue_entry_id", tp.MergeQueueEntryID != next.mergeQueueEntryID)
	changed = appendChangedField(changed, "merge_queue_entry_head_sha", tp.MergeQueueEntryHeadSHA != next.mergeQueueEntryHeadSHA)
	changed = appendChangedField(changed, "merge_queue_estimated_time_to_merge_seconds", !intPtrEqual(tp.MergeQueueEstimatedTimeToMergeSeconds, next.mergeQueueEstimate))
	changed = appendChangedField(changed, "merge_queue_last_removal_id", tp.MergeQueueLastRemovalID != next.mergeQueueLastRemovalID)
	changed = appendChangedField(changed, "merge_queue_last_removed_at", !timeEqual(tp.MergeQueueLastRemovedAt, next.mergeQueueLastRemovedAt))
	changed = appendChangedField(changed, "merge_queue_last_removal_reason", tp.MergeQueueLastRemovalReason != next.mergeQueueLastRemovalReason)
	changed = appendChangedField(changed, "merge_queue_last_removal_before_sha", tp.MergeQueueLastRemovalBeforeSHA != next.mergeQueueLastRemovalBeforeSHA)
	changed = appendChangedField(changed, "review_count", tp.ReviewCount != next.reviewCount)
	changed = appendChangedField(
		changed,
		"pending_review_count",
		tp.PendingReviewCount != next.pendingReviewCount,
	)
	changed = appendChangedField(
		changed,
		"required_reviews",
		!intPtrEqual(tp.RequiredReviews, next.requiredReviews),
	)
	changed = appendChangedField(changed, "checks_total", tp.ChecksTotal != next.checksTotal)
	changed = appendChangedField(changed, "checks_passing", tp.ChecksPassing != next.checksPassing)
	changed = appendChangedField(
		changed,
		"unresolved_review_threads",
		tp.UnresolvedReviewThreads != next.unresolved,
	)
	changed = appendChangedField(changed, "base_branch", tp.BaseBranch != next.baseBranch)
	changed = appendChangedField(changed, "merged_at", !timeEqual(tp.MergedAt, next.mergedAt))
	changed = appendChangedField(changed, "closed_at", !timeEqual(tp.ClosedAt, next.closedAt))
	changed = appendChangedField(changed, "is_draft", !boolPtrEqual(tp.IsDraft, next.isDraft))
	changed = appendChangedField(changed, "changed_files", !intPtrEqual(tp.ChangedFiles, next.changedFiles))
	changed = appendChangedField(changed, "merged_by_login", !stringPtrEqual(tp.MergedByLogin, next.mergedByLogin))
	changed = appendChangedField(changed, "closed_by_login", !stringPtrEqual(tp.ClosedByLogin, next.closedByLogin))
	changed = appendChangedField(
		changed,
		"auto_merge_observed_at",
		!timeEqual(tp.AutoMergeObservedAt, next.autoMergeObservedAt),
	)
	changed = appendChangedField(
		changed,
		"workflow_attention",
		!workflowAttentionSemanticEqual(tp.WorkflowAttention, next.workflowAttention),
	)
	changed = appendChangedField(
		changed,
		"check_summary",
		!checkSummarySemanticEqual(tp.CheckSummary, next.checkSummary),
	)
	return changed
}

func appendChangedField(changed []string, field string, isChanged bool) []string {
	if !isChanged {
		return changed
	}
	return append(changed, field)
}

// SyncTaskPR updates a TaskPR record with the latest PR status. Multi-repo:
// the row is found by (task_id, owner, repo, pr_number) since the same
// task can have several PRs; the legacy GetTaskPR(taskID) "first match"
// would cross repos and silently update the wrong row.
// It only publishes a github.task_pr.updated event when data actually changed,
// preventing feedback loops with frontend sync handlers.
//
//nolint:cyclop // sequential field-by-field reconciliation keeps update intent clear
func (s *Service) SyncTaskPR(ctx context.Context, taskID string, status *PRStatus) error {
	return s.syncTaskPRFromWorkspace(ctx, "", taskID, status)
}

// syncTaskPRFromWorkspace applies a status fetched through one workspace's
// connection. It discards the status when the association has left that
// workspace since. A blank workspace applies to the current association.
func (s *Service) syncTaskPRFromWorkspace(ctx context.Context, workspaceID, taskID string, status *PRStatus) error {
	if err := requireGitHubOperationCurrent(ctx); err != nil {
		return err
	}
	prepared, err := s.prepareTaskPRSync(ctx, workspaceID, taskID, status)
	if err != nil || prepared == nil {
		return err
	}
	if inboxEvidenceRejectsStatus(prepared.tp, status) {
		return nil
	}
	return s.persistAndPublishTaskPRSync(
		ctx, taskID, status.PR, prepared.tp, prepared.changed, status.OutcomeFieldsPopulated,
		prepared.baseBranchChanged,
	)
}

type preparedTaskPRSync struct {
	tp                *TaskPR
	changed           bool
	baseBranchChanged bool
}

// prepareTaskPRSync reports nothing to sync before it uses the connection of
// another workspace than the one the status was read in.
func (s *Service) prepareTaskPRSync(ctx context.Context, workspaceID, taskID string, status *PRStatus) (*preparedTaskPRSync, error) {
	if status == nil || status.PR == nil {
		return nil, fmt.Errorf("sync task PR: missing PR data for task %s", taskID)
	}
	ctx = withInboxEvidenceFingerprint(ctx)
	tp, err := s.findTaskPRForStatus(ctx, taskID, status.PR)
	if err != nil || tp == nil {
		return nil, err
	}
	if workspaceID != "" && tp.WorkspaceID != "" && tp.WorkspaceID != workspaceID {
		return nil, nil
	}
	var unlock func()
	ctx, unlock, err = s.lockResourceMutation(ctx, tp.WorkspaceID)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if tp.WorkspaceID != "" {
		selected, hostErr := s.selectedGitHubHost(ctx, tp.WorkspaceID)
		if hostErr != nil {
			return nil, hostErr
		}
		if tp.GitHubHost == "" || tp.GitHubHost != selected.String() {
			return nil, ErrGitHubHostMismatch
		}
	}
	return s.prepareTaskPRSyncFromRow(ctx, taskID, tp, status), nil
}

func (s *Service) prepareTaskPRSyncFromRow(
	ctx context.Context, taskID string, tp *TaskPR, status *PRStatus,
) *preparedTaskPRSync {
	return s.prepareTaskPRSyncFromRowWithRequiredReviews(ctx, taskID, tp, status, true)
}

func (s *Service) prepareTaskPRSyncFromRowWithRequiredReviews(
	ctx context.Context, taskID string, tp *TaskPR, status *PRStatus, fetchRequiredReviews bool,
) *preparedTaskPRSync {
	if inboxEvidenceRejectsStatus(tp, status) {
		return &preparedTaskPRSync{tp: tp}
	}
	next := s.prepareTaskPRSyncStateWithRequiredReviews(ctx, tp, status, fetchRequiredReviews)
	nextLastSyncedAt := taskPRStatusSyncTimestamp(tp, status, next.headSHA, next.baseBranch)
	baseBranchChanged := tp.BaseBranch != next.baseBranch && strings.TrimSpace(next.baseBranch) != ""

	changedFields := taskPRChangedFields(tp, status, next)
	if !inboxEvidenceSemanticEqual(tp.InboxEvidence, next.inboxEvidence) {
		changedFields = append(changedFields, "inbox_evidence")
	}
	changed := len(changedFields) > 0

	tp.State = next.state
	tp.HeadSHA = next.headSHA
	tp.PRTitle = status.PR.Title
	tp.Additions = status.PR.Additions
	tp.Deletions = status.PR.Deletions
	tp.MergedAt = next.mergedAt
	tp.ClosedAt = next.closedAt
	tp.ReviewState = next.reviewState
	tp.ChecksState = status.ChecksState
	tp.MergeableState = next.mergeableState
	tp.HasMergeConflicts = next.hasMergeConflicts
	tp.MergeQueueState = next.mergeQueueState
	tp.MergeQueuePosition = next.mergeQueuePosition
	tp.MergeQueueEntryID = next.mergeQueueEntryID
	tp.MergeQueueEntryHeadSHA = next.mergeQueueEntryHeadSHA
	tp.MergeQueueEstimatedTimeToMergeSeconds = next.mergeQueueEstimate
	tp.MergeQueueLastRemovalID = next.mergeQueueLastRemovalID
	tp.MergeQueueLastRemovedAt = next.mergeQueueLastRemovedAt
	tp.MergeQueueLastRemovalReason = next.mergeQueueLastRemovalReason
	tp.MergeQueueLastRemovalBeforeSHA = next.mergeQueueLastRemovalBeforeSHA
	tp.ReviewCount = next.reviewCount
	tp.PendingReviewCount = next.pendingReviewCount
	tp.RequiredReviews = next.requiredReviews
	tp.ChecksTotal = next.checksTotal
	tp.ChecksPassing = next.checksPassing
	tp.UnresolvedReviewThreads = next.unresolved
	tp.BaseBranch = next.baseBranch
	tp.IsDraft = next.isDraft
	tp.ChangedFiles = next.changedFiles
	tp.MergedByLogin = next.mergedByLogin
	tp.ClosedByLogin = next.closedByLogin
	tp.AutoMergeObservedAt = next.autoMergeObservedAt
	tp.InboxEvidence = next.inboxEvidence
	tp.WorkflowAttention = next.workflowAttention
	tp.WorkflowAttentionJSON = marshalWorkflowAttention(next.workflowAttention)
	tp.CheckSummary = next.checkSummary
	tp.CheckSummaryJSON = marshalCheckSummary(next.checkSummary)
	// CommentCount is no longer updated from polling -- only refreshed on-demand
	tp.LastSyncedAt = nextLastSyncedAt
	if len(changedFields) > 0 && s.logger != nil {
		s.logger.Debug("task PR semantic state changed",
			zap.String("task_id", taskID),
			zap.String("pr_owner", tp.Owner),
			zap.String("pr_repo", tp.Repo),
			zap.Int("pr_number", tp.PRNumber),
			zap.Strings("changed_fields", changedFields),
		)
	}

	return &preparedTaskPRSync{tp: tp, changed: changed, baseBranchChanged: baseBranchChanged}
}

func (s *Service) persistTaskPRSyncTx(
	ctx context.Context, tx *sqlx.Tx, taskID string, status *PRStatus,
	prepared *preparedTaskPRSync,
) (*TaskPR, error) {
	if prepared == nil || prepared.tp == nil || status == nil || status.PR == nil {
		return nil, nil
	}
	incTaskPROutcomeSync(status.OutcomeFieldsPopulated)
	if err := s.store.UpdateTaskPRTx(ctx, tx, prepared.tp); err != nil {
		return nil, fmt.Errorf("update task PR: %w", err)
	}
	published, err := getTaskPRByIDTx(ctx, tx, prepared.tp.ID)
	if err != nil {
		return nil, fmt.Errorf("reload task PR in result transaction: %w", err)
	}
	if published == nil {
		return nil, nil
	}
	return published, nil
}

func (s *Service) propagateTaskRepositoryBaseBranch(ctx context.Context, tp *TaskPR, changed bool) {
	if !changed || s.taskRepositoryUpdater == nil || tp == nil || IsObservationTaskPR(tp) {
		return
	}
	err := s.taskRepositoryUpdater.UpdateTaskRepositoryBaseBranch(ctx, tp.TaskID, tp.RepositoryID, tp.HeadBranch, tp.BaseBranch)
	if err != nil {
		// A workspace transfer rebinds the association and the task repository
		// together. Later syncs see no change, so follow it now.
		if current, readErr := s.store.GetTaskPRByID(ctx, tp.ID); readErr == nil && current != nil &&
			current.DetachedAt == nil && current.RepositoryID != tp.RepositoryID {
			tp = current
			err = s.taskRepositoryUpdater.UpdateTaskRepositoryBaseBranch(ctx, tp.TaskID, tp.RepositoryID, tp.HeadBranch, tp.BaseBranch)
		}
	}
	if err != nil && s.logger != nil {
		s.logger.Warn("failed to propagate pull request base branch to task repository",
			zap.String("task_id", tp.TaskID),
			zap.String("repository_id", tp.RepositoryID),
			zap.Int("pr_number", tp.PRNumber),
			zap.String("base_branch", tp.BaseBranch),
			zap.Error(err))
	}
}

// persistAndPublishTaskPRSync writes the reconciled sync state and, on
// change, publishes github.task_pr.updated. It re-reads the row after the
// write rather than publishing tp directly: tp.AutoMergeObservedAt is
// computed from THIS call's own (possibly stale-by-the-time-of-write) read
// at the top of SyncTaskPR, but UpdateTaskPR persists it through
// COALESCE(auto_merge_observed_at, ?), so a concurrent sync that lands its
// own write in the gap between this call's read and its write can leave the
// column holding a DIFFERENT, earlier timestamp than tp carries in memory.
// Publishing tp unmodified would then broadcast a value that never matches
// what a subsequent read of the row returns (codex [P2]). Split out of
// SyncTaskPR to keep that function within the repo's complexity limits and
// to make the re-read-before-publish behavior directly testable.
func (s *Service) persistAndPublishTaskPRSync(
	ctx context.Context, taskID string, pr *PR, tp *TaskPR,
	changed, outcomeFieldsPopulated, baseBranchChanged bool,
) error {
	// AC-38/AC-18c: the counter fires at the populated-ness decision point,
	// before the write is attempted, and survives write failure — it
	// measures what the sync observed, not whether the store call happened
	// to succeed.
	incTaskPROutcomeSync(outcomeFieldsPopulated)
	if err := s.store.UpdateTaskPR(ctx, tp); err != nil {
		return fmt.Errorf("update task PR: %w", err)
	}
	s.propagateTaskRepositoryBaseBranch(ctx, tp, baseBranchChanged)
	// Provider payloads carry the authoritative head/base repository identity
	// and branch. Reconcile after the TaskPR write so a malformed or
	// unmatchable payload never prevents the review association from persisting.
	// Observation-only associations never participate in comparison selection.
	if !IsObservationTaskPR(tp) {
		s.reconcileComparisonTargetFromSync(ctx, taskID, pr)
	}

	if changed && s.eventBus != nil {
		published, err := s.store.GetTaskPRByID(ctx, tp.ID)
		if err != nil {
			s.logger.Debug("failed to re-read task PR before publishing", zap.Error(err))
			published = tp
		}
		event := bus.NewEvent(events.GitHubTaskPRUpdated, "github", published)
		if err := s.eventBus.Publish(ctx, events.GitHubTaskPRUpdated, event); err != nil {
			s.logger.Debug("failed to publish task PR updated event", zap.Error(err))
		}
	}
	return nil
}

func (s *Service) fetchRequiredReviewsForTaskPR(ctx context.Context, tp *TaskPR, branch string) *int {
	if tp == nil {
		return nil
	}
	if tp.WorkspaceID == "" {
		return s.fetchRequiredReviews(ctx, tp.Owner, tp.Repo, branch)
	}
	return s.fetchRequiredReviewsForWorkspace(ctx, tp.WorkspaceID, tp.Owner, tp.Repo, branch)
}

// TriggerPRSync performs an immediate PR status sync for a task. Single-repo
// callers see the same single-PR contract as before. Multi-repo callers get
// the primary repo's PR back; they should use TriggerPRSyncAll to refresh
// every repo's PR in one round-trip.
func (s *Service) TriggerPRSync(ctx context.Context, taskID string) (*TaskPR, error) {
	watch, err := s.store.GetPRWatchByTask(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("get PR watch: %w", err)
	}
	if watch == nil {
		// No watch — just return existing TaskPR if any
		return s.store.GetTaskPR(ctx, taskID)
	}

	if watch.PRNumber == 0 {
		return s.triggerPRDetection(ctx, watch, taskID)
	}

	return s.triggerPRStatusSyncWithOptions(ctx, watch, taskID, true)
}

// TriggerPRSyncAll performs an immediate PR status sync for every PR watch
// associated with the task and returns every resulting TaskPR. For
// multi-repo tasks this is the right entry point — TriggerPRSync only
// touches the most recently updated watch and silently leaves the other
// repos' PRs stale. Returns an empty slice (not nil) when the task has no
// watches.
//
// When the client supports GraphQL (the production path) all of the task's
// watches are fetched in 1-2 batched gh subprocess calls. The per-watch
// fallback below is reached only for the NoopClient (auth disabled) or
// when the batched fetch itself fails; in those cases we fan out one
// subprocess per watch as before.
func (s *Service) TriggerPRSyncAll(ctx context.Context, taskID string) ([]*TaskPR, error) {
	prs, _, err := s.triggerPRSyncAllPermanent(ctx, taskID, true)
	return prs, err
}

// TriggerPRSyncAllPermanent extends TriggerPRSyncAll with a "permanent"
// flag: true iff the task has at least one PR watch and every one of
// those watches is currently in the 10-min negative cache (or its repo
// is otherwise classified as unresolvable). The WS handler uses this to
// tell the frontend to stop the 5s sync-retry interval, so a task
// pointing at a deleted repo doesn't keep hammering the gh throttle for
// the lifetime of the task.
func (s *Service) TriggerPRSyncAllPermanent(ctx context.Context, taskID string) ([]*TaskPR, bool, error) {
	return s.triggerPRSyncAllPermanent(ctx, taskID, true)
}

// TriggerPRSyncAllPermanentWithOptions runs the task PR sync with an explicit
// refresh decision supplied by the request boundary. Automatic task views use
// passive admission so an idle searching watch does not become a provider
// request; a user refresh can bypass that admission and invalidate cached
// observations.
func (s *Service) TriggerPRSyncAllPermanentWithOptions(
	ctx context.Context, taskID string, explicitRefresh bool,
) ([]*TaskPR, bool, error) {
	return s.triggerPRSyncAllPermanent(ctx, taskID, explicitRefresh)
}

func (s *Service) triggerPRSyncAllPermanent(
	ctx context.Context, taskID string, explicitRefresh bool,
) ([]*TaskPR, bool, error) {
	watches, err := s.store.ListPRWatchesByTask(ctx, taskID)
	if err != nil {
		return nil, false, fmt.Errorf("list PR watches: %w", err)
	}
	watchLifetimes, err := s.store.ListPRWatchesByTaskIncludingRetired(ctx, taskID)
	if err != nil {
		return nil, false, fmt.Errorf("list PR watch lifetimes: %w", err)
	}
	if len(watches) == 0 {
		// No watches — the TaskPRs that already exist (e.g. PRs imported via
		// task-create-from-PR-URL where the watch is optional) have no other
		// sync path at all, so reconcile them here rather than returning the
		// stored snapshot verbatim. Empty slice if none. permanent=false (the
		// task can still acquire a watch later via push detection).
		existing, listErr := s.reconcileTaskUnwatchedPRs(ctx, taskID, watchLifetimes, explicitRefresh)
		if listErr != nil {
			return nil, false, listErr
		}
		return existing, false, nil
	}
	allWatches := watches
	watchesToSync := watches
	if !explicitRefresh {
		watchesToSync = selectDuePRWatches(ctx, watches, s.taskActivityProvider, s.now(), s.logger)
	}
	prs, syncErr := s.runBatchedOrPerWatchSync(ctx, taskID, watchesToSync, explicitRefresh)
	// PRs the task linked from an earlier branch are no longer covered by any
	// watch — the loop above cannot see them, and without this they keep their
	// last-observed state (open, green, mergeable) forever.
	if reconciled, listErr := s.reconcileTaskUnwatchedPRs(ctx, taskID, watchLifetimes, explicitRefresh); listErr != nil {
		s.logger.Debug("unwatched task PR reconciliation failed",
			zap.String("task_id", taskID), zap.Error(listErr))
	} else {
		prs = reconciled
	}
	return prs, s.areAllWatchesPermanentlyMissing(ctx, allWatches), syncErr
}

// runBatchedOrPerWatchSync is the shared "try batched, fall back to
// per-watch" body of triggerPRSyncAllPermanent. Split out so the
// permanent-flag computation can wrap the result without duplicating
// the batched / fallback branches inline.
func (s *Service) runBatchedOrPerWatchSync(
	ctx context.Context, taskID string, watches []*PRWatch, explicitRefresh bool,
) ([]*TaskPR, error) {
	if len(watches) == 0 {
		return s.store.ListTaskPRsByTask(ctx, taskID)
	}
	workspaceID := watches[0].WorkspaceID
	outcome := s.syncWorkspaceWatchesBatched(ctx, workspaceID, watches, explicitRefresh, false)
	if outcome.Err != nil {
		if !prWatchBatchFallbackAllowed(outcome.Err) {
			// Local admission deferral is not a provider observation, and an
			// authentication or rate boundary cannot be improved by a second
			// transport. Keep completed rows and report the pending result
			// without another provider attempt.
			s.logger.Debug("batched PR sync incomplete; skipping per-watch fallback",
				zap.String("task_id", taskID),
				zap.Bool("deferred", outcome.Deferred != nil),
				zap.Error(outcome.Err))
			prs, listErr := s.store.ListTaskPRsByTask(ctx, taskID)
			if listErr != nil {
				return nil, outcome.Err
			}
			return prs, outcome.Err
		}
		s.logger.Debug("batched PR sync failed; falling back to per-watch",
			zap.String("task_id", taskID), zap.Error(outcome.Err))
		fallbackWatches := prWatchStatusPendingWatches(outcome.Pending)
		if len(fallbackWatches) == 0 {
			fallbackWatches = watches
		}
		return s.triggerPRSyncAllPerWatch(ctx, taskID, fallbackWatches, explicitRefresh)
	}
	// Batched path applied all DB updates inline; reload so the WS caller
	// sees the freshest TaskPR rows.
	return s.store.ListTaskPRsByTask(ctx, taskID)
}

// areAllWatchesPermanentlyMissing reports whether every supplied watch's
// (owner, repo) is currently in the 10-min negative cache. Used to set
// the permanent flag on wsSyncTaskPR's response so the frontend stops
// retrying when a task points only at deleted/inaccessible repositories.
// Returns false when the input is empty so an empty task doesn't get
// classified as permanently missing.
func (s *Service) areAllWatchesPermanentlyMissing(ctx context.Context, watches []*PRWatch) bool {
	if len(watches) == 0 {
		return false
	}
	for _, w := range watches {
		watchCtx := withExpectedGitHubHost(ctx, defaultAuthFlowHost(w.GitHubHost))
		resolved, err := s.resolveAutomationClient(watchCtx, w.WorkspaceID, w.Owner, w.Repo)
		if err != nil || !s.isRepoCachedAsMissingForScope(resolved.CacheScope, w.Owner, w.Repo) {
			return false
		}
	}
	return true
}

// triggerPRSyncAllPerWatch is the legacy fan-out path: one gh subprocess
// per watch. Kept as a fallback for the NoopClient and for the rare case
// where the batched GraphQL call fails (auth glitch, network blip) so a
// single bad cycle doesn't leave the UI staring at stale data.
func (s *Service) triggerPRSyncAllPerWatch(
	ctx context.Context, taskID string, watches []*PRWatch, explicitRefresh bool,
) ([]*TaskPR, error) {
	results := make([]*TaskPR, 0, len(watches))
	var syncErrs []error
	for _, w := range watches {
		var tp *TaskPR
		var syncErr error
		if w.PRNumber == 0 {
			tp, syncErr = s.triggerPRDetectionWithOptions(ctx, w, taskID, explicitRefresh)
		} else {
			tp, syncErr = s.triggerPRStatusSyncWithOptions(ctx, w, taskID, explicitRefresh)
		}
		if syncErr != nil {
			// Debug, not Warn: this is best-effort background reconciliation and
			// the most common failure — a branch with no PR yet, or an
			// unresolvable repo — is an expected steady state, not an
			// operational warning. The background poller logs the same failure
			// at Debug (see poller.detectPRForWatch / checkSinglePRWatch); the
			// WS handler still returns the error to the caller.
			s.logger.Debug("per-repo PR sync failed",
				zap.String("task_id", taskID),
				zap.String("repository_id", w.RepositoryID),
				zap.Int("pr_number", w.PRNumber),
				zap.Error(syncErr))
			syncErrs = append(syncErrs, fmt.Errorf("%s/%s#%d: %w", w.Owner, w.Repo, w.PRNumber, syncErr))
			continue
		}
		if tp != nil {
			results = append(results, tp)
		}
	}
	if len(syncErrs) == 0 {
		return results, nil
	}
	err := errors.Join(syncErrs...)
	if len(results) > 0 {
		return results, &PartialPRSyncError{Err: err}
	}
	return results, err
}

// PartialPRSyncError reports that some PR watches failed while others synced.
type PartialPRSyncError struct {
	Err error
}

func (e *PartialPRSyncError) Error() string {
	if e == nil || e.Err == nil {
		return "partial PR sync failure"
	}
	return e.Err.Error()
}

func (e *PartialPRSyncError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func (s *Service) triggerPRDetection(ctx context.Context, watch *PRWatch, taskID string) (*TaskPR, error) {
	return s.triggerPRDetectionWithOptions(ctx, watch, taskID, false)
}

func (s *Service) triggerPRDetectionWithOptions(
	ctx context.Context, watch *PRWatch, taskID string, explicitRefresh bool,
) (*TaskPR, error) {
	if watch == nil || strings.TrimSpace(watch.WorkspaceID) == "" {
		return nil, ErrGitHubWorkspaceRequired
	}
	if err := s.validatePRWatchHost(ctx, watch.WorkspaceID, watch); err != nil {
		return nil, err
	}
	ctx = withExpectedGitHubHost(ctx, defaultAuthFlowHost(watch.GitHubHost))
	if err := s.checkPRWatchActive(ctx, watch); err != nil {
		return nil, err
	}
	resolved, err := s.resolveAutomationClient(ctx, watch.WorkspaceID, watch.Owner, watch.Repo)
	if err != nil {
		return nil, err
	}
	ctx = withGitHubOperationFence(ctx, s, watch.WorkspaceID, resolved)
	// Coalesce concurrent detection probes for the same watch. Without this the
	// freshness check below is racy: parallel callers (e.g. the 5s frontend
	// retry racing the workspace background refresh) can all read a stale
	// last_checked_at and probe GitHub simultaneously, defeating the throttle.
	// Keyed distinctly from triggerPRStatusSync's owner/repo/number key so the
	// two never collide. singleflight only blocks same-key calls, so the nested
	// triggerPRStatusSync (different key) below cannot deadlock.
	key := scopedCacheKey(resolved.CacheScope, "pr-detect:"+watch.ID)
	if explicitRefresh {
		key += prSyncExplicitRefreshKeySuffix
	}
	v, err, _ := s.syncGroup.Do(key, func() (interface{}, error) {
		return s.detectPRForWatchOnce(ctx, resolved, watch, taskID, explicitRefresh)
	})
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, nil
	}
	return v.(*TaskPR), nil
}

// detectPRForWatchOnce performs a single branch-detection probe for a
// searching (pr_number=0) watch. It runs inside triggerPRDetection's
// singleflight so only one probe per watch is in flight at a time.
func (s *Service) detectPRForWatchOnce(
	ctx context.Context, resolved *resolvedServiceClient, watch *PRWatch, taskID string,
	explicitRefresh bool,
) (*TaskPR, error) {
	// Short-circuit when this repo is already in the 10-min negative
	// cache. Without this, an unresolvable repo gets a fresh per-watch
	// probe every 5s (the frontend retry cadence) until the freshness
	// timestamp below stamps in — multiplied by every watch the task has.
	if s.isRepoCachedAsMissingForScope(resolved.CacheScope, watch.Owner, watch.Repo) {
		return nil, ErrRepoNotResolvable
	}
	// Throttle branch-detection probes. A watch still searching for its PR
	// (pr_number=0) has no TaskPR row yet, so triggerPRStatusSync's freshness
	// check can't gate it — we gate on the watch's own last_checked_at instead.
	// Without this, a branch whose PR never appears (e.g. an unresolvable repo)
	// re-hits `gh` on every on-demand sync, and the frontend re-syncs every 5s
	// while no PR is found — flooding the logs with identical failures.
	if !explicitRefresh && watch.LastCheckedAt != nil && time.Since(*watch.LastCheckedAt) < PRSyncFreshnessWindow {
		effectiveTaskID := s.reconcileTaskPROwnership(ctx, watch.SessionID, watch.TaskID, watch.RepositoryID, watch.PRNumber)
		return s.store.GetTaskPRByRepository(ctx, effectiveTaskID, watch.RepositoryID)
	}

	// Snapshot the negative-cache generation BEFORE the fetch so an
	// eviction (CreatePRWatch / EnsurePRWatch / explicit clear) that
	// fires WHILE FindPRByBranch is running wins over our post-fetch
	// classification — see Service.markRepoAsMissing for the rationale.
	repoErrGen := s.repoErrorGenSnapshot()
	credentialGeneration := int64(0)
	if resolved.credential != nil {
		credentialGeneration = resolved.credential.CredentialGeneration
	}
	attempt, admitted := s.beginPRDiscoveryWatchWithOptions(
		watch.WorkspaceID, resolved.CacheScope, credentialGeneration, watch, explicitRefresh,
	)
	if !admitted {
		effectiveTaskID := s.reconcileTaskPROwnership(ctx, watch.SessionID, watch.TaskID, watch.RepositoryID, watch.PRNumber)
		return s.store.GetTaskPRByRepository(ctx, effectiveTaskID, watch.RepositoryID)
	}
	var pr *PR
	var err error
	if attempt.joined {
		pr, err = sharedPRDiscoveryResult(ctx, attempt)
	} else {
		pr, err = s.findPRByBranchInForkNetwork(
			ctx, resolved.Client, resolved.CacheScope, watch.Owner, watch.Repo, watch.Branch,
		)
		if err != nil && isRepoNotResolvableErr(err) {
			s.markRepoAsMissingForScope(resolved.CacheScope, watch.Owner, watch.Repo, repoErrGen)
			// Wrap so wsSyncTaskPR can errors.Is(err, ErrRepoNotResolvable)
			// to flag the WS response as permanent without re-running the
			// classifier on the raw upstream error string.
			err = fmt.Errorf("%w: %w", ErrRepoNotResolvable, err)
		}
		if err != nil {
			category := classifyPRDiscoveryError(err)
			s.completePRDiscoveryWatchAttempt(
				attempt, nil, false, true, err,
				category == PRDiscoveryHealthInvalidQuery || category == PRDiscoveryHealthRateLimited,
			)
			s.finishPRDiscoveryWatchFailure(
				watch.WorkspaceID, resolved.CacheScope, credentialGeneration, attempt, err,
			)
		} else {
			s.completePRDiscoveryWatchAttempt(
				attempt, &PRStatus{PR: pr}, true, false, nil, false,
			)
			s.finishPRDiscoveryWatchSuccess(
				watch.WorkspaceID, resolved.CacheScope, credentialGeneration, attempt,
			)
		}
		s.forgetPRDiscoveryWatchAttempt(
			watch.WorkspaceID, resolved.CacheScope, credentialGeneration, attempt,
		)
	}
	// Stamp last_checked_at regardless of outcome — including on error. The
	// flood this fixes IS the error path (an unresolvable repo makes `gh` exit
	// non-zero), so stamping only on success would leave the bug unfixed. The
	// tradeoff: a transient GitHub error throttles the next on-demand probe for
	// PRSyncFreshnessWindow, which is fine — it stops hammering a failing
	// endpoint, and the 60s background poller still retries. This diverges
	// intentionally from poller.detectPRForWatch, which stamps only on success.
	// The empty-string check/review args clear last_check_status /
	// last_review_state. That's harmless here — this path only runs for
	// pr_number=0 (searching) watches, which never carry those fields — and
	// matches the poller's detection stamp. Only call this on searching
	// watches; for a resolved PR use the status-sync path instead.
	now := time.Now().UTC()
	if err != nil || pr == nil {
		if _, _, stampErr := s.applyPRWatchDiscoveryResult(ctx, watch, nil, now); stampErr != nil {
			s.logger.Debug("failed to stamp PR watch after detection probe",
				zap.String("watch_id", watch.ID), zap.Error(stampErr))
		}
		return nil, err
	}
	applied, promoted, applyErr := s.applyPRWatchDiscoveryResult(ctx, watch, pr, now)
	if applyErr != nil {
		return nil, applyErr
	}
	if !applied || !promoted {
		return nil, nil
	}
	s.trackPRDiscoveryWatchTarget(
		watch.WorkspaceID, resolved.CacheScope, credentialGeneration, watch,
		prDiscoveryHealthTarget{
			Owner: watch.Owner, Repo: watch.Repo, Branch: watch.Branch, PRNumber: pr.Number,
		},
	)
	// Also fetch status so the first response includes review/check state
	return s.triggerPRStatusSyncWithOptions(ctx, watch, taskID, explicitRefresh)
}

func (s *Service) triggerPRStatusSync(ctx context.Context, watch *PRWatch, taskID string) (*TaskPR, error) {
	return s.triggerPRStatusSyncWithOptions(ctx, watch, taskID, false)
}

func (s *Service) triggerPRStatusSyncWithOptions(
	ctx context.Context, watch *PRWatch, taskID string, explicitRefresh bool,
) (*TaskPR, error) {
	if watch == nil || strings.TrimSpace(watch.WorkspaceID) == "" {
		return nil, ErrGitHubWorkspaceRequired
	}
	if err := s.checkPRWatchActive(ctx, watch); err != nil {
		return nil, err
	}
	// taskID is derived from the watch (callers fetch watches by task_id), so
	// a numbered watch that found its PR before this fix existed still carries
	// the observing member's task_id — watches are never re-pointed once they
	// have a PR (see apps/backend/CLAUDE.md's "PR status sync coverage").
	// Resolve the effective owner the same way associatePRWithTask does for
	// the association write, so an on-demand sync keeps landing on the
	// owner's github_task_prs row instead of silently updating nothing.
	rawTaskID := taskID
	if watch.TaskID != "" {
		rawTaskID = watch.TaskID
	}
	taskID = s.resolveEffectiveAssociationTaskIDForSession(ctx, watch.SessionID, rawTaskID, watch.RepositoryID)
	if err := s.validatePRWatchHost(ctx, watch.WorkspaceID, watch); err != nil {
		return nil, err
	}
	ctx = withExpectedGitHubHost(ctx, defaultAuthFlowHost(watch.GitHubHost))
	resolved, err := s.resolveAutomationClient(ctx, watch.WorkspaceID, watch.Owner, watch.Repo)
	if err != nil {
		return nil, err
	}
	ctx = withGitHubOperationFence(ctx, s, watch.WorkspaceID, resolved)
	if explicitRefresh {
		s.invalidateWorkflowAttentionForResolvedPR(
			resolved, watch.Owner, watch.Repo, watch.PRNumber, "",
		)
	}
	if !explicitRefresh {
		if tp, _ := s.loadTaskPRForWatch(ctx, taskID, watch); tp != nil && tp.LastSyncedAt != nil {
			if time.Since(*tp.LastSyncedAt) < PRSyncFreshnessWindow {
				return tp, nil
			}
		}
	}

	// Short-circuit on negative cache so a 5s frontend retry against a
	// dead repo doesn't burn the gh throttle. Eviction happens on watch
	// (re)create paths, so a freshly linked repo is probed immediately.
	if s.isRepoCachedAsMissingForScope(resolved.CacheScope, watch.Owner, watch.Repo) {
		return nil, ErrRepoNotResolvable
	}
	return s.runPRStatusSync(ctx, resolved, watch, taskID, explicitRefresh)
}

// loadTaskPRForWatch reads the exact repository row first, then preserves the
// legacy single-repository fallback for older associations.
func (s *Service) loadTaskPRForWatch(
	ctx context.Context, taskID string, watch *PRWatch,
) (*TaskPR, error) {
	tp, err := s.store.GetTaskPRByRepoAndNumber(ctx, taskID, watch.RepositoryID, watch.PRNumber)
	if err != nil || tp != nil || watch.RepositoryID != "" {
		return tp, err
	}
	return s.store.GetTaskPR(ctx, taskID)
}

func (s *Service) runPRStatusSync(
	ctx context.Context,
	resolved *resolvedServiceClient,
	watch *PRWatch,
	taskID string,
	explicitRefresh bool,
) (*TaskPR, error) {
	key := scopedCacheKey(resolved.CacheScope, fmt.Sprintf("%s/%s/%d", watch.Owner, watch.Repo, watch.PRNumber))
	if explicitRefresh {
		key += prSyncExplicitRefreshKeySuffix
	}
	v, err, _ := s.syncGroup.Do(key, func() (interface{}, error) {
		bgCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		// Snapshot cache generation BEFORE the per-watch probe so a
		// concurrent eviction wins; see Service.markRepoAsMissing.
		repoErrGen := s.repoErrorGenSnapshot()
		status, _, checkErr := s.checkPRWatchWithClient(bgCtx, resolved.Client, resolved.CacheScope, watch)
		if checkErr != nil {
			if isRepoNotResolvableErr(checkErr) {
				s.markRepoAsMissingForScope(resolved.CacheScope, watch.Owner, watch.Repo, repoErrGen)
				return nil, fmt.Errorf("%w: %w", ErrRepoNotResolvable, checkErr)
			}
			return nil, checkErr
		}
		if status == nil {
			return s.loadTaskPRForWatch(bgCtx, taskID, watch)
		}
		applied, _, applyErr := s.applyPRWatchStatusResult(bgCtx, watch, status, time.Now().UTC(), false)
		if applyErr != nil {
			return nil, applyErr
		}
		if !applied {
			return s.loadTaskPRForWatch(bgCtx, taskID, watch)
		}
		return s.loadTaskPRForWatch(bgCtx, taskID, watch)
	})
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, nil
	}
	return v.(*TaskPR), nil
}
