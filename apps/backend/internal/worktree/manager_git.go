package worktree

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/subproc"
)

const gitBooleanTrue = "true"

// pullRequestSnapshotRef is internal state owned by Kandev. Keeping PR heads
// outside refs/remotes/origin prevents ordinary remote pruning or a user branch
// named pr/<N> from changing the commit selected for a task launch.
func pullRequestSnapshotRef(prNumber int) string {
	return fmt.Sprintf("refs/kandev/pull/%d/head", prNumber)
}

// isGitRepo checks if a path is a Git repository.
func (m *Manager) isGitRepo(path string) bool {
	gitDir := filepath.Join(path, ".git")
	info, err := os.Stat(gitDir)
	if err != nil {
		return false
	}
	// .git can be either a directory (regular repo) or a file (worktree)
	return info.IsDir() || info.Mode().IsRegular()
}

// branchExists checks if a branch exists in the repository.
// Bounded by m.inspectTimeout so a hung git (credential prompt, stuck filter,
// filesystem stall) cannot deadlock the caller while holding repoLock.
//
// Returns:
//   - (true, nil)  branch exists
//   - (false, nil) git ran and reported the branch absent
//   - (false, err) check could not be completed (timeout, fs stall); err
//     carries the underlying ctx error so callers can distinguish a real
//     "missing branch" from a "could not tell" and avoid surfacing a
//     misleading ErrInvalidBaseBranch.
func (m *Manager) branchExists(ctx context.Context, repoPath, branch string) (bool, error) {
	output, runErr, execCtxErr := subproc.RunGitCombinedAfterAcquire(
		ctx,
		subproc.GitLifecycle,
		m.inspectTimeout,
		func(execCtx context.Context) *exec.Cmd {
			return m.newNonInteractiveGitCmd(execCtx, repoPath, "rev-parse", "--verify", "--quiet", branch)
		},
	)
	if runErr != nil {
		if ctxErr := firstContextError(execCtxErr, runErr); ctxErr != nil {
			m.logger.Warn("branchExists bounded by context",
				zap.String("repository_path", repoPath),
				zap.String("branch", branch),
				zap.Error(ctxErr))
			return false, fmt.Errorf("branch check timed out for %q after %s: %w", branch, m.inspectTimeout, ctxErr)
		}
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) && exitErr.ExitCode() == 1 {
			return false, nil
		}
		outStr := strings.TrimSpace(string(output))
		if outStr != "" {
			return false, fmt.Errorf("branch check failed for %q: %s: %w", branch, outStr, runErr)
		}
		return false, runErr
	}
	return true, nil
}

// remoteBranchExists performs an authoritative, bounded probe for a branch on
// origin. A successful `ls-remote --exit-code` with exit status 2 means the
// remote answered and did not advertise the requested ref. Any other failure
// remains an error because transport, authentication, and timeout failures do
// not prove that the branch was deleted.
func (m *Manager) remoteBranchExists(ctx context.Context, repoPath, branch string) (bool, error) {
	branch = normalizeOriginBranchName(branch)
	if branch == "" {
		return false, fmt.Errorf("remote branch name is empty: %w", ErrGitCommandFailed)
	}
	output, err := m.runBoundedGitInspect(
		ctx,
		repoPath,
		"ls-remote",
		"--exit-code",
		"--heads",
		"origin",
		"refs/heads/"+branch,
	)
	if err == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 2 {
		return false, nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false, err
	}
	if containsAuthFailure(strings.ToLower(output)) {
		return false, ErrAuthFailed
	}
	return false, ErrGitCommandFailed
}

func normalizeOriginBranchName(branch string) string {
	branch = strings.TrimSpace(branch)
	for _, prefix := range []string{"refs/remotes/origin/", "refs/heads/", "origin/"} {
		branch = strings.TrimPrefix(branch, prefix)
	}
	return branch
}

// runBoundedGitInspect runs a non-interactive local git inspection after
// acquiring the lifecycle throttle. The timeout starts after admission so
// queue wait does not consume the command's inspection budget.
func (m *Manager) runBoundedGitInspect(ctx context.Context, repoPath string, args ...string) (string, error) {
	return m.runBoundedGitInspectWithEnvironment(ctx, repoPath, nil, args...)
}

func (m *Manager) runBoundedGitInspectWithEnvironment(
	ctx context.Context,
	repoPath string,
	prepareEnvironment func([]string) []string,
	args ...string,
) (string, error) {
	output, runErr, execCtxErr := subproc.RunGitCombinedAfterAcquire(
		ctx,
		subproc.GitLifecycle,
		m.inspectTimeout,
		func(execCtx context.Context) *exec.Cmd {
			cmd := m.newNonInteractiveGitCmd(execCtx, repoPath, args...)
			if prepareEnvironment != nil {
				cmd.Env = prepareEnvironment(cmd.Env)
			}
			return cmd
		},
	)
	if ctxErr := firstContextError(execCtxErr, runErr); ctxErr != nil {
		return string(output), fmt.Errorf("git inspection timed out: %w", ctxErr)
	}
	return string(output), runErr
}

// checkoutBranchExistsAnywhere returns true when the named branch is present
// either locally or as origin/<branch>. Used by createInTaskDir to decide
// whether to treat req.CheckoutBranch as "fetch this existing ref" or as
// "create a new branch with this name". A timeout / fs stall counts as
// "present" so we don't accidentally clobber a working branch by creating a
// duplicate when the probe couldn't complete.
func (m *Manager) checkoutBranchExistsAnywhere(ctx context.Context, repoPath, branch string) bool {
	local, err := m.branchExists(ctx, repoPath, branch)
	if err != nil {
		return true
	}
	if local {
		return true
	}
	remote, err := m.branchExists(ctx, repoPath, "refs/remotes/origin/"+branch)
	if err != nil {
		return true
	}
	return remote
}

func (m *Manager) preferRefreshedRemoteRef(ctx context.Context, repoPath, branch string) (string, error) {
	localBranch := strings.TrimPrefix(branch, "origin/")
	if localBranch == "" {
		return branch, nil
	}
	remoteRef := "origin/" + localBranch
	return m.selectContainingRef(ctx, repoPath, branch, remoteRef)
}

func (m *Manager) resolveRefreshedBaseRefWithFallback(
	ctx context.Context, repoPath, baseBranch, fallbackBaseBranch string, preferRemoteOnDivergence bool,
) (string, string, string, string, error) {
	resolved, err := m.preferRefreshedRemoteRef(ctx, repoPath, baseBranch)
	if err == nil {
		return resolved, "", "", "", nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", "", "", "", ctxErr
	}
	var diverged *baseRefsDivergedError
	if preferRemoteOnDivergence && errors.As(err, &diverged) {
		m.logDivergedPRBase(diverged)
		warning, detail := divergedPRBaseWarning(diverged)
		return diverged.remoteRef, warning, detail, "", nil
	}
	reason := classifyBaseRefSelectionFailure(err)
	fallback := strings.TrimSpace(fallbackBaseBranch)
	if reason == gitFallbackReasonMissingRemoteRef && fallback != "" && fallback != baseBranch {
		resolvedFallback, fallbackWarning, fallbackDetail, _, fallbackErr := m.resolveRefreshedBaseRefWithFallback(
			ctx, repoPath, fallback, "", preferRemoteOnDivergence,
		)
		if fallbackErr == nil {
			return resolvedFallback, fallbackWarning, fallbackDetail, fallback, nil
		}
		return "", "", "", "", fallbackErr
	}
	if isRemoteOnlyBaseRef(baseBranch) {
		return "", "", "", "", err
	}
	localExists, localErr := m.branchExists(ctx, repoPath, baseBranch)
	if localErr != nil {
		return "", "", "", "", fmt.Errorf("could not verify local base ref %q: %w", baseBranch, localErr)
	}
	if !localExists {
		return "", "", "", "", err
	}
	warning, detail := localBaseRefreshWarning(reason, baseBranch)
	m.logger.Warn("refreshed remote base was incomplete; using local base",
		zap.String("branch", baseBranch),
		zap.String("reason", reason),
		zap.String("fallback_ref", baseBranch),
		zap.Error(err),
	)
	return baseBranch, warning, detail, "", nil
}

// prepareCheckoutFromRefreshedOrigin verifies a refreshed remote branch and
// returns whether a usable local or remote ref exists without contacting
// origin. It returns false when neither ref exists, preserving the existing
// "create a new branch from base" behavior.
func (m *Manager) prepareCheckoutFromRefreshedOrigin(ctx context.Context, repoPath, branch string) (bool, error) {
	selected, err := m.prepareBranchFromRefreshedOrigin(ctx, repoPath, branch, branch, 0)
	return selected != "", err
}

// prepareBranchFromRefreshedOrigin selects a provider-refreshed source branch
// without contacting origin. A PR number selects the dedicated Kandev-owned
// snapshot ref, which is also how fork PR heads are kept available after the
// authenticated refresh. PR preparation never creates or resets a local
// branch with the PR's source name.
func (m *Manager) prepareBranchFromRefreshedOrigin(
	ctx context.Context, repoPath, localBranch, sourceBranch string, prNumber int,
) (string, error) {
	remoteRef := "origin/" + sourceBranch
	if prNumber > 0 {
		remoteRef = pullRequestSnapshotRef(prNumber)
	}
	localExists, err := m.branchExists(ctx, repoPath, localBranch)
	if err != nil {
		return "", err
	}
	remoteExists, err := m.branchExists(ctx, repoPath, remoteRef)
	if err != nil {
		return "", err
	}
	if prNumber > 0 {
		if !remoteExists {
			return "", fmt.Errorf("required fetched remote ref %q is missing: %w", remoteRef, ErrWorkspaceCheckoutFailed)
		}
		return remoteRef, nil
	}
	if !localExists && !remoteExists {
		return "", nil
	}
	if !remoteExists {
		return "", fmt.Errorf("required fetched remote ref %q is missing", remoteRef)
	}
	if !localExists {
		output, runErr, execCtxErr := subproc.RunGitCombinedAfterAcquire(
			ctx,
			subproc.GitLifecycle,
			m.inspectTimeout,
			func(execCtx context.Context) *exec.Cmd {
				return m.newNonInteractiveGitCmd(execCtx, repoPath, "branch", "--track", localBranch, remoteRef)
			},
		)
		if runErr != nil {
			if ctxErr := firstContextError(execCtxErr, runErr); ctxErr != nil {
				return "", ctxErr
			}
			return "", fmt.Errorf("create local branch %q from refreshed origin: %s: %w",
				localBranch, strings.TrimSpace(string(output)), runErr)
		}
		return localBranch, nil
	}

	return m.selectContainingRef(ctx, repoPath, localBranch, remoteRef)
}

// Branch recovery statuses reported after checking recorded local refs.
const (
	BranchStatusLocal   = "local"
	BranchStatusRemote  = "remote"
	BranchStatusMissing = "missing"
	BranchStatusChanged = "changed"
	BranchStatusUnknown = "unknown"
)

// BranchRecoveryStatus reports where a worktree branch still exists:
// "local" when refs/heads/<branch> resolves, "remote" when only the
// remote-tracking ref refs/remotes/origin/<branch> does, "missing" when both
// refs were checked and neither exists, and "unknown" when a check fails.
// Offline-friendly best-effort probe — it inspects local refs only (no
// network), so a remote-tracking ref that was deleted upstream but not yet
// pruned still reports "remote"; the recreate-time fetch is authoritative.
func (m *Manager) BranchRecoveryStatus(ctx context.Context, repoPath, branch string) string {
	return m.branchRecoveryStatus(ctx, repoPath, branch)
}

func (m *Manager) branchRecoveryStatus(ctx context.Context, repoPath, branch string) string {
	if repoPath == "" || branch == "" {
		return BranchStatusUnknown
	}
	localExists, err := m.branchExists(ctx, repoPath, "refs/heads/"+branch)
	if err != nil {
		return BranchStatusUnknown
	}
	if localExists {
		return BranchStatusLocal
	}
	remoteExists, err := m.branchExists(ctx, repoPath, "refs/remotes/origin/"+branch)
	if err != nil {
		return BranchStatusUnknown
	}
	if remoteExists {
		return BranchStatusRemote
	}
	return BranchStatusMissing
}

// RecoverBranchStatus restores a safely compacted managed branch from its
// persisted exact head before reporting status. It performs no fetch.
func (m *Manager) RecoverBranchStatus(ctx context.Context, wt *Worktree) string {
	if wt == nil || wt.RepositoryPath == "" || wt.Branch == "" {
		return BranchStatusUnknown
	}
	repoLock := m.getRepoLock(wt.RepositoryPath)
	repoLock.Lock()
	defer func() {
		repoLock.Unlock()
		m.releaseRepoLock(wt.RepositoryPath)
	}()
	branchRef := "refs/heads/" + wt.Branch
	localExists, err := m.branchExists(ctx, wt.RepositoryPath, branchRef)
	if err != nil {
		return BranchStatusUnknown
	}
	if localExists {
		return m.existingRecoveredBranchStatus(ctx, wt, branchRef)
	}
	if status := m.restoreMissingManagedBranch(ctx, wt, branchRef); status != "" {
		return status
	}
	remoteExists, remoteErr := m.branchExists(ctx, wt.RepositoryPath, "refs/remotes/origin/"+wt.Branch)
	if remoteErr != nil {
		return BranchStatusUnknown
	}
	if remoteExists {
		return BranchStatusRemote
	}
	return BranchStatusMissing
}

func (m *Manager) restoreMissingManagedBranch(ctx context.Context, wt *Worktree, branchRef string) string {
	if wt.BranchOwner != BranchOwnerManaged || wt.RecoveryHeadSHA == "" {
		return ""
	}
	recoveryHeadExists, err := m.branchExists(ctx, wt.RepositoryPath, wt.RecoveryHeadSHA+"^{commit}")
	if err != nil {
		return BranchStatusUnknown
	}
	if !recoveryHeadExists {
		return ""
	}
	if err := m.restoreManagedBranchFromRecoveryHeadLocked(ctx, wt); err == nil {
		return BranchStatusLocal
	}
	return m.statusAfterFailedManagedBranchRestore(ctx, wt, branchRef)
}

func (m *Manager) statusAfterFailedManagedBranchRestore(ctx context.Context, wt *Worktree, branchRef string) string {
	localExists, err := m.branchExists(ctx, wt.RepositoryPath, branchRef)
	if err != nil || !localExists {
		return BranchStatusUnknown
	}
	current, err := m.resolveCommit(ctx, wt.RepositoryPath, branchRef)
	if err != nil {
		return BranchStatusUnknown
	}
	if !strings.EqualFold(current, wt.RecoveryHeadSHA) {
		return BranchStatusChanged
	}
	return BranchStatusLocal
}

func (m *Manager) existingRecoveredBranchStatus(ctx context.Context, wt *Worktree, branchRef string) string {
	if wt.RecoveryHeadSHA == "" {
		return BranchStatusLocal
	}
	current, err := m.resolveCommit(ctx, wt.RepositoryPath, branchRef)
	if err != nil {
		return BranchStatusUnknown
	}
	if !strings.EqualFold(current, wt.RecoveryHeadSHA) {
		return BranchStatusChanged
	}
	if err := m.finalizeRestoredManagedBranch(ctx, wt, current); err != nil {
		m.logger.Warn("branch recovery metadata finalization failed after exact branch verification",
			zap.String("worktree_id", wt.ID), zap.String("branch", wt.Branch), zap.Error(err))
	}
	return BranchStatusLocal
}

func (m *Manager) restoreManagedBranchFromRecoveryHeadLocked(ctx context.Context, wt *Worktree) error {
	if wt == nil || wt.BranchOwner != BranchOwnerManaged || wt.RecoveryHeadSHA == "" {
		return fmt.Errorf("managed branch recovery metadata is unavailable")
	}
	inspectCtx, cancel := context.WithTimeout(ctx, m.inspectTimeout)
	defer cancel()
	resolved, err := m.resolveCommit(inspectCtx, wt.RepositoryPath, wt.RecoveryHeadSHA)
	if err != nil || resolved != strings.ToLower(wt.RecoveryHeadSHA) {
		return fmt.Errorf("recovery commit is unavailable")
	}
	branchRef := "refs/heads/" + wt.Branch
	zeroOID := strings.Repeat("0", len(resolved))
	cmd := m.newNonInteractiveGitCmd(inspectCtx, wt.RepositoryPath, "update-ref", branchRef, resolved, zeroOID)
	if output, err := runGitCmdCombinedOutput(inspectCtx, cmd); err != nil {
		return fmt.Errorf("restore managed branch: %s: %w", strings.TrimSpace(string(output)), err)
	}
	if err := m.finalizeRestoredManagedBranch(ctx, wt, resolved); err != nil {
		return err
	}
	return nil
}

func (m *Manager) finalizeRestoredManagedBranch(ctx context.Context, wt *Worktree, resolved string) error {
	if wt.RecoveryHeadSHA == "" || !strings.EqualFold(wt.RecoveryHeadSHA, resolved) {
		return fmt.Errorf("restored managed branch does not match its recovery head")
	}
	metadataStore, ok := m.store.(BranchMetadataStore)
	if !ok {
		return fmt.Errorf("persist restored compacted branch: metadata store is unavailable")
	}
	if !m.deleteRecoveryRef(ctx, wt, resolved) {
		return fmt.Errorf("remove managed branch recovery ref")
	}
	persisted, persistErr := metadataStore.PersistBranchRecoveryRestored(ctx, wt.ID, resolved)
	if persistErr != nil || !persisted {
		return fmt.Errorf("persist restored compacted branch: %w", persistErr)
	}
	wt.RecoveryHeadSHA = ""
	wt.BranchCompactedAt = nil
	return nil
}

// refContains reports whether container already includes every commit in
// contained, i.e. `git merge-base --is-ancestor contained container`.
// A non-zero ancestry result is distinct from a failed probe: the former is a
// proven negative, while the latter must stop required refresh preparation.
func (m *Manager) refContains(ctx context.Context, repoPath, container, contained string) (bool, error) {
	runErr, execCtxErr := subproc.RunGitAfterAcquire(
		ctx,
		subproc.GitLifecycle,
		m.inspectTimeout,
		func(execCtx context.Context) *exec.Cmd {
			return m.newNonInteractiveGitCmd(execCtx, repoPath, "merge-base", "--is-ancestor", contained, container)
		},
	)
	if ctxErr := firstContextError(execCtxErr, runErr); ctxErr != nil {
		return false, fmt.Errorf("git ancestry check timed out: %w", ctxErr)
	}
	if runErr == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) && exitErr.ExitCode() == 1 {
		return false, nil
	}
	return false, fmt.Errorf("git ancestry check failed for %q and %q: %w", contained, container, runErr)
}

func (m *Manager) currentBranch(ctx context.Context, repoPath string) string {
	output, runErr, execCtxErr := subproc.RunGitOutputAfterAcquire(
		ctx,
		subproc.GitLifecycle,
		m.inspectTimeout,
		func(execCtx context.Context) *exec.Cmd {
			return m.newNonInteractiveGitCmd(execCtx, repoPath, "rev-parse", "--abbrev-ref", "HEAD")
		},
	)
	if runErr != nil {
		if ctxErr := firstContextError(execCtxErr, runErr); ctxErr != nil {
			m.logger.Warn("currentBranch bounded by context",
				zap.String("repository_path", repoPath),
				zap.Error(ctxErr))
		}
		return ""
	}
	return strings.TrimSpace(string(output))
}

func (m *Manager) isBareRepository(ctx context.Context, repoPath string) (bool, error) {
	output, err := m.runBoundedGitInspect(ctx, repoPath, "rev-parse", "--is-bare-repository")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(output) == gitBooleanTrue, nil
}

func (m *Manager) newNonInteractiveGitCmd(ctx context.Context, repoPath string, args ...string) *exec.Cmd {
	cmd := newGitCommand(ctx, args...)
	cmd.Dir = repoPath
	env := cmd.Env
	if env == nil {
		env = os.Environ()
	}
	cmd.Env = withEnvOverride(subproc.PrepareGitEnvironment(env), "LC_ALL", "C")
	// After the context cancels and the process is killed, child processes
	// (e.g. credential helpers) may still hold stdout/stderr pipes open.
	// WaitDelay bounds how long CombinedOutput waits for those pipes to close.
	cmd.WaitDelay = 500 * time.Millisecond
	return cmd
}

func withEnvOverride(env []string, key, value string) []string {
	prefix := key + "="
	result := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			continue
		}
		result = append(result, entry)
	}
	return append(result, prefix+value)
}

const gitFallbackReasonMissingRemoteRef = "missing_remote_ref"

func classifyGitFallbackReason(cmdErr error, cmdOutput string, ctxErr error) string {
	if errors.Is(ctxErr, context.DeadlineExceeded) || errors.Is(cmdErr, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(ctxErr, context.Canceled) || errors.Is(cmdErr, context.Canceled) {
		return "canceled"
	}

	if containsAuthFailure(strings.ToLower(cmdOutput)) {
		return "non_interactive_auth_failed"
	}
	if isRemoteBranchMissingError(cmdOutput) {
		return gitFallbackReasonMissingRemoteRef
	}
	return "git_command_failed"
}

// pullBaseBranch attempts to refresh origin and returns the safest ref to use
// for creating a new worktree. The function handles three scenarios:
//
//  1. baseBranch is already a remote ref (e.g., "origin/main"): fetch and use it directly
//  2. baseBranch is a local branch and we're currently on it: pull --ff-only to update
//  3. baseBranch is a local branch but we're on a different branch: use origin/<branch> instead
//
// A local base makes refresh best effort. Remote-only refs still require a
// successful fetch and an independently verified remote ref.
type baseSyncOutcome struct {
	ref      string
	warning  string
	detail   string
	fallback string
}

func (m *Manager) pullBaseBranch(
	ctx context.Context, repoPath, baseBranch string, onProgress SyncProgressCallback,
) (string, error) {
	out, err := m.pullBaseBranchWithOptions(ctx, repoPath, baseBranch, "", false, false, onProgress)
	return out.ref, err
}

func (m *Manager) pullBaseBranchWithFallback(
	ctx context.Context, repoPath, baseBranch, fallbackBaseBranch string, onProgress SyncProgressCallback,
) (string, string, error) {
	out, err := m.pullBaseBranchWithOptions(ctx, repoPath, baseBranch, fallbackBaseBranch, true, true, onProgress)
	return out.ref, out.fallback, err
}

func (m *Manager) pullPRBaseBranchWithFallback(
	ctx context.Context, repoPath, baseBranch, fallbackBaseBranch string, onProgress SyncProgressCallback,
) (baseSyncOutcome, error) {
	return m.pullBaseBranchWithOptions(ctx, repoPath, baseBranch, fallbackBaseBranch, true, true, onProgress)
}

func (m *Manager) pullBaseBranchWithPolicy(
	ctx context.Context, repoPath, baseBranch, fallbackBaseBranch string, required bool,
	onProgress SyncProgressCallback,
) (string, string, error) {
	out, err := m.pullBaseBranchWithOptions(ctx, repoPath, baseBranch, fallbackBaseBranch, required, false, onProgress)
	return out.ref, out.fallback, err
}

func (m *Manager) pullBaseBranchWithOptions(
	ctx context.Context, repoPath, baseBranch, fallbackBaseBranch string, required, preferRemoteOnDivergence bool,
	onProgress SyncProgressCallback,
) (baseSyncOutcome, error) {
	localBranch := strings.TrimPrefix(baseBranch, "origin/")
	isRemoteRef := localBranch != baseBranch
	stepName := "Sync base branch"
	localBaseExists := false

	m.reportSyncProgress(onProgress, SyncProgressEvent{
		StepName: stepName,
		Status:   SyncProgressRunning,
		Output:   fmt.Sprintf("Fetching latest changes for %s", baseBranch),
	})

	if !isRemoteRef {
		var err error
		localBaseExists, err = m.branchExists(ctx, repoPath, baseBranch)
		if err != nil {
			return baseSyncOutcome{}, m.failBaseBranchProbe(ctx, stepName, baseBranch, onProgress, err)
		}
	}

	// Acquire the git throttle slot first, then start the fetch timer.
	// Order matters: the previous "build fetchCtx, then runGitCmd" shape
	// let throttle queue time burn the fetch budget while we waited for a
	// slot, and the cmd was killed with `signal: killed` the moment it
	// got one (70s-lock-held trace under contention).
	fetchArgs := []string{"fetch", gitNoTags, "origin"}
	if localBranch != "" {
		if isRemoteRef {
			// Update the exact tracking ref even when remote.origin.fetch is narrow.
			refspec := "+refs/heads/" + localBranch + ":refs/remotes/origin/" + localBranch
			fetchArgs = append(fetchArgs, refspec)
		} else {
			fetchArgs = append(fetchArgs, localBranch)
		}
	}
	fetchResult := m.runRefreshGitWithLockRetry(
		ctx, "fetch", repoPath, baseBranch, m.fetchTimeout, fetchArgs...,
	)
	if fetchResult.runErr != nil {
		return m.handleBaseFetchFailure(
			ctx, repoPath, stepName, baseBranch, fallbackBaseBranch, required, preferRemoteOnDivergence,
			localBaseExists, fetchResult, onProgress,
		)
	}

	if isRemoteRef {
		resolved, _, resolveErr := m.resolveFetchedRemoteBase(ctx, repoPath, stepName, baseBranch, localBranch, required, onProgress)
		return baseSyncOutcome{ref: resolved}, resolveErr
	}

	return m.resolveLocalBaseRefWithOutcome(
		ctx, repoPath, baseBranch, localBranch, stepName, onProgress, localBaseExists && !required, preferRemoteOnDivergence,
	)
}

func (m *Manager) failBaseBranchProbe(
	ctx context.Context, stepName, baseBranch string, onProgress SyncProgressCallback, err error,
) error {
	reason := "base_ref_unverified"
	if ctxErr := ctx.Err(); ctxErr != nil {
		reason = syncContextFailureReason(ctxErr)
		err = ctxErr
	}
	return m.failRequiredSync(stepName, baseBranch, onProgress, reason, err)
}

func (m *Manager) handleBaseFetchFailure(
	ctx context.Context,
	repoPath, stepName, baseBranch, fallbackBaseBranch string,
	required, preferRemoteOnDivergence, localBaseExists bool,
	result refreshLockRetryResult,
	onProgress SyncProgressCallback,
) (baseSyncOutcome, error) {
	reason := classifyGitFallbackReason(result.runErr, string(result.output), result.execCtxErr)
	if ctxErr := ctx.Err(); ctxErr != nil {
		reason = syncContextFailureReason(ctxErr)
	}
	m.logRefreshDiagnostic(
		"fetch", repoPath, baseBranch, reason, result.output,
		result.runErr, result.execCtxErr, result.attempts,
	)
	if required {
		fallback := strings.TrimSpace(fallbackBaseBranch)
		if reason == gitFallbackReasonMissingRemoteRef && fallback != "" && fallback != baseBranch {
			fallbackOut, fallbackErr := m.pullBaseBranchWithOptions(
				ctx, repoPath, fallback, "", true, preferRemoteOnDivergence, onProgress,
			)
			if fallbackErr == nil {
				fallbackOut.fallback = fallback
				return fallbackOut, nil
			}
			return baseSyncOutcome{}, fallbackErr
		}
		failureCause := syncFailureCause(reason, result.runErr, result.execCtxErr)
		if ctxErr := ctx.Err(); ctxErr != nil {
			reason = syncContextFailureReason(ctxErr)
			failureCause = ctxErr
		} else if reason == gitFallbackReasonMissingRemoteRef && result.execCtxErr == nil {
			failureCause = fmt.Errorf("%w: %w", failureCause, ErrRemoteRefMissing)
		}
		return baseSyncOutcome{}, m.failRequiredSync(
			stepName, baseBranch, onProgress, reason,
			fmt.Errorf("required refresh of %q failed (%s): %w", baseBranch, reason, failureCause),
		)
	}
	if localBaseExists {
		resolved, warningErr := m.completeSyncWithWarning(
			ctx, stepName, baseBranch, "Fetch", reason, baseBranch, onProgress,
			syncFailureCause(reason, result.runErr, result.execCtxErr),
		)
		return baseSyncOutcome{ref: resolved}, warningErr
	}
	failureCause := syncFailureCause(reason, result.runErr, result.execCtxErr)
	if ctxErr := ctx.Err(); ctxErr != nil {
		reason = syncContextFailureReason(ctxErr)
		failureCause = ctxErr
	} else if reason == gitFallbackReasonMissingRemoteRef && result.execCtxErr == nil {
		failureCause = fmt.Errorf("%w: %w", failureCause, ErrRemoteRefMissing)
	}
	return baseSyncOutcome{}, m.failRequiredSync(
		stepName, baseBranch, onProgress, reason,
		fmt.Errorf("required refresh of %q failed (%s): %w", baseBranch, reason, failureCause),
	)
}

func (m *Manager) resolveFetchedRemoteBase(
	ctx context.Context,
	repoPath, stepName, baseBranch, localBranch string,
	required bool,
	onProgress SyncProgressCallback,
) (string, string, error) {
	resolved := "origin/" + localBranch
	if exists, branchErr := m.branchExists(ctx, repoPath, resolved); branchErr != nil {
		if required {
			return "", "", m.failRequiredSync(stepName, baseBranch, onProgress, "base_ref_unverified", branchErr)
		}
		return "", "", branchErr
	} else if !exists {
		return "", "", m.failRequiredSync(
			stepName, baseBranch, onProgress, gitFallbackReasonMissingRemoteRef,
			fmt.Errorf("required fetched remote ref %q is missing", resolved),
		)
	}
	m.reportSyncCompleted(stepName, onProgress, fmt.Sprintf("Synced and using %s", resolved), "")
	return resolved, "", nil
}

func (m *Manager) reportSyncProgress(cb SyncProgressCallback, event SyncProgressEvent) {
	if cb != nil {
		cb(event)
	}
}

func (m *Manager) reportSyncCompleted(stepName string, onProgress SyncProgressCallback, output, errOutput string) {
	m.reportSyncProgress(onProgress, SyncProgressEvent{
		StepName: stepName,
		Status:   SyncProgressCompleted,
		Output:   output,
		Error:    strings.TrimSpace(errOutput),
	})
}

func (m *Manager) completeSyncWithWarning(
	ctx context.Context,
	stepName, baseBranch, operation, reason, selectedRef string,
	onProgress SyncProgressCallback, cause error,
) (string, error) {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", m.failRequiredSync(stepName, baseBranch, onProgress, syncContextFailureReason(ctxErr), ctxErr)
	}

	m.logger.Warn("git refresh was incomplete; using selected base",
		zap.String("branch", baseBranch),
		zap.String("reason", reason),
		zap.String("fallback_ref", selectedRef),
		zap.Error(cause))
	warning, detail := localBaseRefreshWarning(reason, selectedRef)
	m.reportSyncProgress(onProgress, SyncProgressEvent{
		StepName:      stepName,
		Status:        SyncProgressCompleted,
		Output:        fmt.Sprintf("%s %s; using %s", operation, reason, selectedRef),
		Warning:       warning,
		WarningDetail: detail,
	})
	return selectedRef, nil
}

func localBaseRefreshWarning(reason, selectedRef string) (string, string) {
	baseKind := "local base"
	if isRemoteOnlyBaseRef(selectedRef) {
		baseKind = "remote-tracking base"
	}
	return fmt.Sprintf(
		"Remote refresh was incomplete (%s); using %s %q. Remote changes may be missing.",
		reason, baseKind, selectedRef,
	), fmt.Sprintf("The selected %s was verified before refresh. Kandev did not change Git refs.", baseKind)
}

func localCheckoutBranchRefreshDetail(branch string) string {
	return fmt.Sprintf("The local checkout branch %q was verified after refresh failed. Kandev did not change Git refs.", branch)
}

func syncContextFailureReason(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	return "git_command_failed"
}

func (m *Manager) failRequiredSync(
	stepName, branch string, onProgress SyncProgressCallback, reason string, err error,
) error {
	m.logger.Warn("required git refresh failed before worktree creation",
		zap.String("branch", branch),
		zap.String("reason", reason),
		zap.Error(err))
	m.reportSyncProgress(onProgress, SyncProgressEvent{
		StepName: stepName,
		Status:   SyncProgressFailed,
		Output:   fmt.Sprintf("Required refresh failed for %s (%s)", branch, reason),
		Error:    reason,
	})
	return err
}

func (m *Manager) resolveLocalBaseRefWithOutcome(
	ctx context.Context, repoPath, baseBranch, localBranch, stepName string,
	onProgress SyncProgressCallback, localBaseExists, preferRemoteOnDivergence bool,
) (baseSyncOutcome, error) {
	remoteRef := "origin/" + localBranch
	if m.currentBranch(ctx, repoPath) == baseBranch {
		isBare, probeErr := m.isBareRepository(ctx, repoPath)
		if probeErr != nil && ctx.Err() != nil {
			return baseSyncOutcome{}, m.failBaseBranchProbe(ctx, stepName, baseBranch, onProgress, probeErr)
		}
		// An uncertain probe keeps the pull policy; it never selects a base.
		if probeErr != nil || !isBare {
			return m.pullCurrentBranchWithOutcome(
				ctx, repoPath, baseBranch, remoteRef, stepName, onProgress, localBaseExists, preferRemoteOnDivergence,
			)
		}
		m.logger.Info("base pull skipped for bare source repository",
			zap.String("repository_path", repoPath),
			zap.String("branch", baseBranch),
			zap.String("reason", "source_repository_is_bare"))
	}
	resolved, err := m.selectContainingRef(ctx, repoPath, baseBranch, remoteRef)
	if err != nil {
		var diverged *baseRefsDivergedError
		if preferRemoteOnDivergence && errors.As(err, &diverged) {
			return m.completeDivergedPRBaseSync(ctx, stepName, baseBranch, onProgress, diverged)
		}
		if localBaseExists {
			ref, warnErr := m.completeSyncWithWarning(
				ctx, stepName, baseBranch, "Base ref selection", classifyBaseRefSelectionFailure(err),
				baseBranch, onProgress, err,
			)
			return baseSyncOutcome{ref: ref}, warnErr
		}
		return baseSyncOutcome{}, m.failRequiredSync(stepName, baseBranch, onProgress, "base_ref_unverified", err)
	}
	m.reportSyncCompleted(stepName, onProgress, fmt.Sprintf("Synced and using %s", resolved), "")
	return baseSyncOutcome{ref: resolved}, nil
}

func (m *Manager) pullCurrentBranchOrFallback(
	ctx context.Context, repoPath, baseBranch, remoteRef, stepName string,
	onProgress SyncProgressCallback, localBaseExists, preferRemoteOnDivergence bool,
) (string, error) {
	out, err := m.pullCurrentBranchWithOutcome(
		ctx, repoPath, baseBranch, remoteRef, stepName, onProgress, localBaseExists, preferRemoteOnDivergence,
	)
	return out.ref, err
}

func (m *Manager) pullCurrentBranchWithOutcome(
	ctx context.Context, repoPath, baseBranch, remoteRef, stepName string,
	onProgress SyncProgressCallback, localBaseExists, preferRemoteOnDivergence bool,
) (baseSyncOutcome, error) {
	// Same Acquire-then-build-execCtx ordering as the fetch path.
	pullResult := m.runRefreshGitWithLockRetry(
		ctx, "pull", repoPath, baseBranch, m.pullTimeout, "pull", "--ff-only", "--no-rebase", "--no-autostash", "origin", baseBranch,
	)
	if pullResult.runErr != nil {
		reason := classifyGitFallbackReason(pullResult.runErr, string(pullResult.output), pullResult.execCtxErr)
		m.logRefreshDiagnostic(
			"pull", repoPath, baseBranch, reason, pullResult.output,
			pullResult.runErr, pullResult.execCtxErr, pullResult.attempts,
		)
		resolved, selectErr := m.selectContainingRef(ctx, repoPath, baseBranch, remoteRef)
		var diverged *baseRefsDivergedError
		if preferRemoteOnDivergence && errors.As(selectErr, &diverged) {
			if !isFastForwardRefusal(pullResult) {
				return baseSyncOutcome{}, m.failRequiredSync(stepName, baseBranch, onProgress, reason, pullRefreshFailureCause(pullResult, nil))
			}
			return m.completeDivergedPRBaseSync(ctx, stepName, baseBranch, onProgress, diverged)
		}
		if selectErr != nil {
			failureCause := pullRefreshFailureCause(pullResult, selectErr)
			if !localBaseExists {
				return baseSyncOutcome{}, m.failRequiredSync(stepName, baseBranch, onProgress, reason, failureCause)
			}
			ref, warnErr := m.completeSyncWithWarning(
				ctx, stepName, baseBranch, "Pull", classifyBaseRefSelectionFailure(selectErr),
				baseBranch, onProgress, failureCause,
			)
			return baseSyncOutcome{ref: ref}, warnErr
		}
		failureCause := pullRefreshFailureCause(pullResult, nil)
		if localBaseExists {
			ref, warnErr := m.completeSyncWithWarning(
				ctx, stepName, baseBranch, "Pull", reason, resolved, onProgress, failureCause,
			)
			return baseSyncOutcome{ref: ref}, warnErr
		}
		return baseSyncOutcome{}, m.failRequiredSync(stepName, baseBranch, onProgress, reason, failureCause)
	}
	m.reportSyncCompleted(stepName, onProgress, fmt.Sprintf("Synced and using %s", baseBranch), "")
	return baseSyncOutcome{ref: baseBranch}, nil
}

// isFastForwardRefusal reports whether a pull failed only because Git could
// not fast-forward. Deadline, cancellation, exhausted-lock, and auth failures
// are excluded so they stay fatal for required refreshes.
func isFastForwardRefusal(result refreshLockRetryResult) bool {
	if result.runErr == nil || result.execCtxErr != nil {
		return false
	}
	var lockErr *refreshLockExhaustedError
	if errors.As(result.runErr, &lockErr) {
		return false
	}
	if containsAuthFailure(strings.ToLower(string(result.output))) {
		return false
	}
	return classifyRefreshDiagnostic(string(result.output), result.runErr, result.execCtxErr).code == refreshDiagnosticNonFastForward
}

// pullRefreshFailureCause preserves execution-context and exhausted-lock
// identities alongside a ref-selection failure. It keeps the selection error
// when neither richer cause exists.
func pullRefreshFailureCause(result refreshLockRetryResult, selectErr error) error {
	cause := result.runErr
	if result.execCtxErr != nil {
		cause = result.execCtxErr
	}
	if selectErr == nil {
		return cause
	}
	if result.execCtxErr != nil {
		return errors.Join(selectErr, result.execCtxErr)
	}
	var lockErr *refreshLockExhaustedError
	if errors.As(result.runErr, &lockErr) {
		return errors.Join(selectErr, result.runErr)
	}
	return selectErr
}

func classifyBaseRefSelectionFailure(err error) string {
	lowerErr := strings.ToLower(err.Error())
	switch {
	case strings.Contains(lowerErr, "diverged"):
		return "diverged_refs"
	case strings.Contains(lowerErr, "missing"):
		return "missing_remote_ref"
	default:
		return "base_ref_unverified"
	}
}

func (m *Manager) selectContainingRef(
	ctx context.Context, repoPath, localRef, remoteRef string,
) (string, error) {
	remoteExists, err := m.branchExists(ctx, repoPath, remoteRef)
	if err != nil {
		return "", fmt.Errorf("could not verify fetched remote ref %q: %w", remoteRef, err)
	}
	if !remoteExists {
		return "", fmt.Errorf("required fetched remote ref %q is missing", remoteRef)
	}
	if localRef == remoteRef {
		return remoteRef, nil
	}
	localExists, err := m.branchExists(ctx, repoPath, localRef)
	if err != nil {
		return "", fmt.Errorf("could not verify local base ref %q: %w", localRef, err)
	}
	if !localExists {
		return remoteRef, nil
	}
	remoteContainsLocal, err := m.refContains(ctx, repoPath, remoteRef, localRef)
	if err != nil {
		return "", err
	}
	if remoteContainsLocal {
		return remoteRef, nil
	}
	localContainsRemote, err := m.refContains(ctx, repoPath, localRef, remoteRef)
	if err != nil {
		return "", err
	}
	if localContainsRemote {
		return localRef, nil
	}
	return "", &baseRefsDivergedError{localRef: localRef, remoteRef: remoteRef}
}

// baseRefsDivergedError reports a verified remote ref and an existing local
// ref where neither contains the other.
type baseRefsDivergedError struct {
	localRef  string
	remoteRef string
}

func (e *baseRefsDivergedError) Error() string {
	return fmt.Sprintf("base refs %q and %q diverged", e.localRef, e.remoteRef)
}

// completeDivergedPRBaseSync selects the refreshed remote base for a
// pull-request task. The PR target lives on the remote, so a diverged local
// copy of that branch is stale for comparison purposes. No ref is changed.
func (m *Manager) completeDivergedPRBaseSync(
	ctx context.Context, stepName, baseBranch string, onProgress SyncProgressCallback, diverged *baseRefsDivergedError,
) (baseSyncOutcome, error) {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return baseSyncOutcome{}, m.failRequiredSync(stepName, baseBranch, onProgress, syncContextFailureReason(ctxErr), ctxErr)
	}
	m.logDivergedPRBase(diverged)
	warning, detail := divergedPRBaseWarning(diverged)
	m.reportSyncProgress(onProgress, SyncProgressEvent{
		StepName:      stepName,
		Status:        SyncProgressCompleted,
		Output:        fmt.Sprintf("Base ref selection diverged_refs; using %s", diverged.remoteRef),
		Warning:       warning,
		WarningDetail: detail,
	})
	return baseSyncOutcome{ref: diverged.remoteRef, warning: warning, detail: detail}, nil
}

func (m *Manager) logDivergedPRBase(diverged *baseRefsDivergedError) {
	m.logger.Warn("pull request base diverged from local branch; using refreshed remote base",
		zap.String("local_ref", diverged.localRef),
		zap.String("remote_ref", diverged.remoteRef),
		zap.String("reason", "diverged_refs"))
}

func divergedPRBaseWarning(diverged *baseRefsDivergedError) (string, string) {
	warning := fmt.Sprintf(
		"Local branch %q has diverged from %q; using the refreshed remote base for this pull request.",
		diverged.localRef, diverged.remoteRef,
	)
	detail := fmt.Sprintf(
		"Kandev did not change Git refs. Update or delete the local %q branch to clear this warning.",
		diverged.localRef,
	)
	return warning, detail
}

// syncFailureCause intentionally suppresses cmdErr because Git output can
// contain credentials. Callers expose only a bounded failure class and never
// include the command output in errors or progress. The exhausted lock error is
// fixed wording and credential-safe, so it is preserved for required failures.
func syncFailureCause(reason string, cmdErr error, contextErr error) error {
	if contextErr != nil {
		return contextErr
	}
	var lockErr *refreshLockExhaustedError
	if errors.As(cmdErr, &lockErr) {
		return cmdErr
	}
	switch reason {
	case "timeout":
		return context.DeadlineExceeded
	case "non_interactive_auth_failed":
		return ErrAuthFailed
	default:
		return ErrGitCommandFailed
	}
}

// runGitCombinedAfterAcquire acquires the backend git throttle slot,
// then constructs a child context with execTimeout and runs the
// non-interactive git command with CombinedOutput. The exec timer
// starts only AFTER Acquire returns so throttle queue time cannot
// burn the budget (otherwise the cmd gets killed with `signal: killed`
// the moment it acquires a slot under contention).
// Returns (combined output, run error, exec-ctx error). The exec-ctx
// error lets callers tell a context-driven kill (timeout) from a
// regular git failure when classifying fallbacks.
func (m *Manager) runGitCombinedAfterAcquire(
	ctx context.Context, execTimeout time.Duration, repoPath string, args ...string,
) ([]byte, error, error) {
	return subproc.RunGitCombinedAfterAcquire(ctx, subproc.GitLifecycle, execTimeout, func(execCtx context.Context) *exec.Cmd {
		return m.newNonInteractiveGitCmd(execCtx, repoPath, args...)
	})
}

func firstContextError(execCtxErr, runErr error) error {
	if execCtxErr != nil {
		return execCtxErr
	}
	if errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded) {
		return runErr
	}
	return nil
}
