package worktree

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

// FirstStartRefreshRequest identifies a worktree that may be advanced before
// its first agent starts. CanRefresh is called while the repository lock is
// held so the executor can recheck turns and running agents immediately before
// the worktree is changed.
type FirstStartRefreshRequest struct {
	TaskID             string
	TaskEnvironmentID  string
	RepositoryID       string
	RepositoryPath     string
	WorktreeID         string
	WorktreeOrigin     string
	BaseBranch         string
	PullBeforeWorktree bool
	CanRefresh         func(context.Context) bool
	OnSyncProgress     SyncProgressCallback
}

// FirstStartRefreshResult describes a best-effort refresh of an existing
// worktree. Ineligible worktrees are left untouched without a warning.
type FirstStartRefreshResult struct {
	Eligible      bool
	CommitsAhead  int
	Warning       string
	WarningDetail string
}

// RefreshWorktreeForFirstStart advances a clean, unused Kandev-created
// worktree to its refreshed base. Every uncertain eligibility check leaves the
// checkout untouched. Fetch and fast-forward errors are warnings; cancellation
// is returned so the caller can stop the launch.
func (m *Manager) RefreshWorktreeForFirstStart(
	ctx context.Context,
	req FirstStartRefreshRequest,
) (FirstStartRefreshResult, error) {
	result := FirstStartRefreshResult{}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if !firstStartRefreshRequestEligible(m, req) {
		return result, nil
	}

	initial, err := m.GetByID(ctx, req.WorktreeID)
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if err != nil || !matchesFirstStartRefreshIdentity(initial, req) {
		return result, nil
	}
	return m.refreshInitialFirstStartWorktree(ctx, req, initial)
}

func firstStartRefreshRequestEligible(m *Manager, req FirstStartRefreshRequest) bool {
	return m != nil && m.store != nil && req.PullBeforeWorktree && req.TaskID != "" &&
		req.TaskEnvironmentID != "" && req.RepositoryID != "" && req.RepositoryPath != "" &&
		req.WorktreeID != "" && req.WorktreeOrigin == models.WorktreeOriginKandev &&
		strings.TrimSpace(req.BaseBranch) != "" && req.CanRefresh != nil
}

func (m *Manager) refreshInitialFirstStartWorktree(
	ctx context.Context,
	req FirstStartRefreshRequest,
	initial *Worktree,
) (FirstStartRefreshResult, error) {
	result := FirstStartRefreshResult{}
	repoLock := m.getRepoLock(req.RepositoryPath)
	repoLock.Lock()
	lockAcquired := time.Now()
	defer func() {
		repoLock.Unlock()
		m.logger.Debug("released first-start worktree refresh lock",
			zap.String("repository_path", req.RepositoryPath),
			zap.Duration("held", time.Since(lockAcquired)))
		m.releaseRepoLock(req.RepositoryPath)
	}()
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	current, err := m.GetByID(ctx, req.WorktreeID)
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if err != nil || !matchesFirstStartRefreshIdentity(current, req) ||
		current.RepositoryPath != initial.RepositoryPath || current.Path != initial.Path {
		return result, nil
	}
	canRefresh := req.CanRefresh(ctx)
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if !canRefresh {
		return result, nil
	}

	handle, valid, err := m.openReusableWorktreePath(ctx, current.Path, current)
	if ctx.Err() != nil {
		if handle != nil {
			_ = handle.Close()
		}
		return result, ctx.Err()
	}
	if err != nil || !valid {
		if handle != nil {
			_ = handle.Close()
		}
		return result, nil
	}
	defer func() { _ = handle.Close() }()
	return m.refreshCleanFirstStartWorktree(ctx, req, current)
}

func (m *Manager) refreshCleanFirstStartWorktree(
	ctx context.Context,
	req FirstStartRefreshRequest,
	current *Worktree,
) (FirstStartRefreshResult, error) {
	result := FirstStartRefreshResult{}
	startHead, ready, err := m.firstStartWorktreeStartHead(ctx, req, current)
	if err != nil || !ready {
		return result, err
	}
	return m.advanceFirstStartWorktree(ctx, req, current, startHead)
}

func (m *Manager) firstStartWorktreeStartHead(
	ctx context.Context,
	req FirstStartRefreshRequest,
	current *Worktree,
) (string, bool, error) {
	identityMatches, err := firstStartWorktreeIdentityMatches(ctx, req.RepositoryPath, current)
	if err != nil || !identityMatches {
		return "", false, err
	}
	clean, err := firstStartWorktreeIsClean(ctx, current.Path)
	if err != nil || !clean {
		return "", false, err
	}
	startHead, headErr := gitText(ctx, current.Path, "rev-parse", "--verify", "HEAD^{commit}")
	if ctx.Err() != nil {
		return "", false, ctx.Err()
	}
	if headErr != nil || startHead == "" {
		return "", false, nil
	}
	return startHead, true, nil
}

func firstStartWorktreeIdentityMatches(
	ctx context.Context,
	repositoryPath string,
	current *Worktree,
) (bool, error) {
	commonDir, commonErr := gitAbsolutePath(ctx, current.Path, "--git-common-dir")
	repositoryCommonDir, repositoryCommonErr := gitAbsolutePath(ctx, repositoryPath, "--git-common-dir")
	branch, branchErr := gitText(ctx, current.Path, "symbolic-ref", "--quiet", "--short", "HEAD")
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	return commonErr == nil && repositoryCommonErr == nil && commonDir == repositoryCommonDir &&
		branchErr == nil && branch == current.Branch, nil
}

func firstStartWorktreeIsClean(ctx context.Context, path string) (bool, error) {
	status, statusErr := gitText(ctx, path, "status", "--porcelain=v1", "--untracked-files=all")
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if statusErr != nil || status != "" {
		return false, nil
	}
	inProgress, progressErr := worktreeGitOperationInProgress(ctx, path)
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	return progressErr == nil && !inProgress, nil
}

func (m *Manager) advanceFirstStartWorktree(
	ctx context.Context,
	req FirstStartRefreshRequest,
	current *Worktree,
	startHead string,
) (FirstStartRefreshResult, error) {
	result := FirstStartRefreshResult{}
	ref, syncWarning, syncWarningDetail, refreshErr := m.refreshFirstStartBase(ctx, req)
	if refreshErr != nil {
		return result, refreshErr
	}
	if strings.TrimSpace(ref) == "" {
		result.Eligible = true
		result.Warning = firstStartRefreshWarning(syncWarning, "Could not refresh the repository base; the agent will start from the existing worktree.")
		result.WarningDetail = syncWarningDetail
		return result, nil
	}
	result, err := m.fastForwardFirstStartWorktree(ctx, current, startHead, ref)
	if err != nil {
		return result, err
	}
	if syncWarning != "" {
		result.Warning = syncWarning
		result.WarningDetail = syncWarningDetail
	}
	return result, nil
}

func (m *Manager) refreshFirstStartBase(
	ctx context.Context,
	req FirstStartRefreshRequest,
) (string, string, string, error) {
	var syncWarning, syncWarningDetail string
	onSyncProgress := func(event SyncProgressEvent) {
		if event.Warning != "" {
			syncWarning = event.Warning
			syncWarningDetail = event.WarningDetail
		}
		if event.Status == SyncProgressFailed {
			if syncWarning == "" {
				syncWarning = event.Error
			}
			if syncWarningDetail == "" {
				syncWarningDetail = event.WarningDetail
			}
		}
		if req.OnSyncProgress != nil {
			req.OnSyncProgress(event)
		}
	}
	ref, _, refreshErr := m.pullBaseBranchWithPolicy(
		ctx, req.RepositoryPath, req.BaseBranch, "", false, onSyncProgress,
	)
	if ctx.Err() != nil {
		return "", "", "", ctx.Err()
	}
	if refreshErr != nil {
		return "", syncWarning, syncWarningDetail, nil
	}
	return ref, syncWarning, syncWarningDetail, nil
}

func (m *Manager) fastForwardFirstStartWorktree(
	ctx context.Context,
	current *Worktree,
	startHead, ref string,
) (FirstStartRefreshResult, error) {
	result := FirstStartRefreshResult{}
	ancestorOutput, ancestorErr := m.runBoundedGitInspect(ctx, current.Path, "merge-base", "--is-ancestor", "HEAD", ref)
	_ = ancestorOutput
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if ancestorErr != nil {
		// Preserve HEAD when the refreshed base cannot be proven to be a
		// descendant. A rewritten base and local worktree commits have the same
		// observable Git result, so record the failed condition without warning.
		m.logger.Info("skipping first-start worktree refresh after ancestry check",
			zap.String("worktree_id", current.ID),
			zap.String("base_ref", ref),
			zap.String("reason", "current HEAD is not an ancestor of the refreshed base or ancestry could not be proven"),
			zap.Error(ancestorErr),
		)
		return result, nil
	}

	result.Eligible = true
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	mergeCmd := m.newNonInteractiveGitCmd(ctx, current.Path, "merge", "--ff-only", "--no-overwrite-ignore", ref)
	mergeOutput, mergeErr := runGitCmdCombinedOutput(ctx, mergeCmd)
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if mergeErr != nil {
		result.Warning = "Could not fast-forward the existing worktree; the agent will start from its current base."
		result.WarningDetail = strings.TrimSpace(string(mergeOutput))
		return result, nil
	}

	endHead, endErr := gitText(ctx, current.Path, "rev-parse", "--verify", "HEAD^{commit}")
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if endErr != nil {
		return result, nil
	}
	countOutput, countErr := m.runBoundedGitInspect(ctx, current.Path, "rev-list", "--count", startHead+".."+endHead)
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if countErr == nil {
		if count, parseErr := strconv.Atoi(strings.TrimSpace(countOutput)); parseErr == nil {
			result.CommitsAhead = count
		}
	}
	return result, nil
}

func matchesFirstStartRefreshIdentity(wt *Worktree, req FirstStartRefreshRequest) bool {
	return wt != nil && wt.ID == req.WorktreeID && wt.Status == StatusActive &&
		wt.TaskID == req.TaskID && wt.TaskEnvironmentID == req.TaskEnvironmentID &&
		wt.RepositoryID == req.RepositoryID && wt.RepositoryPath == req.RepositoryPath &&
		wt.Path != "" && wt.Branch != "" && wt.BranchOwner == BranchOwnerManaged
}

func worktreeGitOperationInProgress(ctx context.Context, path string) (bool, error) {
	for _, marker := range []string{
		"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_LOG",
		"rebase-merge", "rebase-apply", "sequencer",
	} {
		markerPath, err := gitText(ctx, path, "rev-parse", "--path-format=absolute", "--git-path", marker)
		if err != nil || markerPath == "" {
			return false, err
		}
		_, err = os.Lstat(filepath.Clean(markerPath))
		if err == nil {
			return true, nil
		}
		if !os.IsNotExist(err) {
			return false, fmt.Errorf("inspect in-progress Git marker %s: %w", marker, err)
		}
	}
	return false, nil
}

func firstStartRefreshWarning(warning, fallback string) string {
	if strings.TrimSpace(warning) != "" {
		return warning
	}
	return fallback
}
