package lifecycle

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/common/constants"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/common/shellexec"
	"github.com/kdlbs/kandev/apps/backend/internal/common/subproc"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/worktree"
)

// LocalPreparer prepares a local (non-worktree) execution environment.
// Steps: validate workspace → checkout target branch (only when it differs
// from the workspace's current branch) → run setup script (if any).
// "Switching branches" is an explicit user choice from the chip; matching
// values are treated as "use current state" and no git ops fire. Creating
// a new branch is a separate flow (handlers.applyFreshBranch).
type LocalPreparer struct {
	logger *logger.Logger
}

const localGitNetworkTimeout = 30 * time.Second

// NewLocalPreparer creates a new LocalPreparer.
func NewLocalPreparer(log *logger.Logger) *LocalPreparer {
	return &LocalPreparer{
		logger: log.WithFields(zap.String("component", "local-preparer")),
	}
}

func (p *LocalPreparer) Name() string { return "local" }

// Prepare runs the local-executor environment preparation: validate the
// workspace path → checkout target branch (only when explicitly different
// from the current branch) → run setup script (if any). The checkout step
// is skipped when the request's effective branch matches the workspace's
// current branch, so "use current state" submissions (chip unchanged) never
// touch the working tree — this includes the case where resolveTaskRepoInfo
// has fallen back to the repo's default branch and that default happens to
// equal what the user is already on.
//
// Creating a new branch from a base is a separate flow handled before
// launch (handlers.applyFreshBranch → service.PerformFreshBranch), not
// here. The local preparer only ever switches between existing branches.
func (p *LocalPreparer) Prepare(ctx context.Context, req *EnvPrepareRequest, onProgress PrepareProgressCallback) (*EnvPrepareResult, error) {
	start := time.Now()
	var steps []PrepareStep

	workspacePath := req.WorkspacePath
	if workspacePath == "" {
		workspacePath = req.RepositoryPath
	}
	if req.WorkspaceReuseRequired {
		step := beginStep("Validate workspace")
		reportProgress(onProgress, step, 0, 1)
		var reuseErr error
		switch workspacePath {
		case "":
			reuseErr = permanentLocalWorkspaceReuseRefusal("the required workspace path is empty")
		default:
			info, statErr := os.Stat(workspacePath)
			switch {
			case statErr != nil:
				reuseErr = localWorkspaceInspectionFailure("inspect required workspace", statErr)
			case !info.IsDir():
				reuseErr = permanentLocalWorkspaceReuseRefusal("the required workspace path is not a directory")
			}
		}
		if reuseErr != nil {
			completeStepError(&step, "required workspace is unavailable")
			return &EnvPrepareResult{Success: false, Steps: []PrepareStep{step}, ErrorMessage: step.Error, Error: reuseErr, Duration: time.Since(start)}, nil
		}
		if (req.RepositoryID != "" || req.RepositoryPath != "") && !localWorkspaceUsesEstablishedRoot(req) {
			if err := validateLocalRepositoryWorkspace(ctx, workspacePath, req.RepositoryPath); err != nil {
				completeStepError(&step, "workspace is not the expected Git repository checkout")
				prepErr := fmt.Errorf("validate local repository workspace: %w", err)
				return &EnvPrepareResult{
					Success:      false,
					Steps:        []PrepareStep{step},
					ErrorMessage: step.Error,
					Duration:     time.Since(start),
					Error:        prepErr,
				}, prepErr
			}
		}
		completeStepSuccess(&step)
		reportProgress(onProgress, step, 0, 1)
		return &EnvPrepareResult{Success: true, Steps: []PrepareStep{step}, WorkspacePath: workspacePath, Duration: time.Since(start)}, nil
	}
	resolvedScript, err := resolvePreparerSetupScript(req, workspacePath)
	if err != nil {
		return nil, fmt.Errorf("resolve setup script: %w", err)
	}

	// CheckoutBranch (PR head) takes priority over BaseBranch when both set.
	effectiveBranch := req.CheckoutBranch
	if effectiveBranch == "" {
		effectiveBranch = req.BaseBranch
	}

	totalSteps := 1 // validate workspace
	if effectiveBranch != "" {
		totalSteps++
	}
	if resolvedScript != "" {
		totalSteps++
	}

	stepIdx := 0

	// Step 1: Validate workspace path
	step := beginStep("Validate workspace")
	reportProgress(onProgress, step, stepIdx, totalSteps)
	if req.WorkspacePath == "" && req.RepositoryPath == "" {
		completeStepError(&step, "no workspace or repository path provided")
		steps = append(steps, step)
		prepErr := fmt.Errorf("no workspace path")
		return &EnvPrepareResult{
			Success:      false,
			Steps:        steps,
			ErrorMessage: step.Error,
			Duration:     time.Since(start),
			Error:        prepErr,
		}, prepErr
	}
	if (req.RepositoryID != "" || req.RepositoryPath != "") && !localWorkspaceUsesEstablishedRoot(req) {
		if err := validateLocalRepositoryWorkspace(ctx, workspacePath, req.RepositoryPath); err != nil {
			completeStepError(&step, "workspace is not the expected Git repository checkout")
			steps = append(steps, step)
			reportProgress(onProgress, step, stepIdx, totalSteps)
			prepErr := fmt.Errorf("validate local repository workspace: %w", err)
			return &EnvPrepareResult{
				Success:      false,
				Steps:        steps,
				ErrorMessage: step.Error,
				Duration:     time.Since(start),
				Error:        prepErr,
			}, prepErr
		}
	}
	completeStepSuccess(&step)
	steps = append(steps, step)
	reportProgress(onProgress, step, stepIdx, totalSteps)
	stepIdx++

	// Step 2: Checkout target branch (only when it differs from current).
	if effectiveBranch != "" && !localWorkspaceUsesEstablishedRoot(req) {
		step, checkoutErr := prepareLocalCheckoutStep(ctx, req, workspacePath, effectiveBranch, onProgress, stepIdx, totalSteps)
		steps = append(steps, step)
		reportProgress(onProgress, step, stepIdx, totalSteps)
		if checkoutErr != nil {
			return &EnvPrepareResult{
				Success:      false,
				Steps:        steps,
				ErrorMessage: step.Error,
				Duration:     time.Since(start),
				Error:        checkoutErr,
			}, checkoutErr
		}
		stepIdx++
	}

	// Step 3: Run setup script (if provided)
	if resolvedScript != "" {
		steps = runSetupScriptStep(ctx, req, workspacePath, resolvedScript, stepIdx, totalSteps, onProgress, steps, p.logger)
	}

	return &EnvPrepareResult{
		Success:       true,
		Steps:         steps,
		WorkspacePath: workspacePath,
		Duration:      time.Since(start),
	}, nil
}

func prepareLocalCheckoutStep(ctx context.Context, req *EnvPrepareRequest, workspacePath, effectiveBranch string, onProgress PrepareProgressCallback, stepIdx, totalSteps int) (PrepareStep, error) {
	step := beginStep("Checkout branch")
	currentBranch := readCurrentBranchForLocal(workspacePath)
	if currentBranch != "" && currentBranch == effectiveBranch {
		// Workspace already on the target branch. The use-current-state path does
		// not run Git operations that could fail on a dirty or unmerged index.
		step.Command = fmt.Sprintf("git checkout %s", effectiveBranch)
		step.Output = fmt.Sprintf("already on %q, skipping", effectiveBranch)
		completeStepSuccess(&step)
		return step, nil
	}

	if req.RemoteSyncHandled {
		step.Command = fmt.Sprintf("git checkout %s", effectiveBranch)
	} else {
		step.Command = fmt.Sprintf("git fetch origin %s && git checkout %s", effectiveBranch, effectiveBranch)
	}
	reportProgress(onProgress, step, stepIdx, totalSteps)
	output, err := checkoutBranch(ctx, workspacePath, effectiveBranch, gitCredentialValues(req.Env), req.RemoteSyncHandled)
	if err != nil {
		errMsg := fmt.Sprintf("failed to checkout branch %q: %s", effectiveBranch, output)
		completeStepError(&step, errMsg)
		return step, fmt.Errorf("checkout branch: %w", err)
	}
	step.Output = output
	completeStepSuccess(&step)
	return step, nil
}

func localWorkspaceUsesEstablishedRoot(req *EnvPrepareRequest) bool {
	if req == nil {
		return false
	}
	return req.WorkspaceLayout == workspaceLayoutCurrentRoot || req.WorkspaceLayout == workspaceLayoutKandevDirectory
}

func validateLocalRepositoryWorkspace(ctx context.Context, workspacePath, repositoryPath string) error {
	if _, err := localGitTopLevel(ctx, workspacePath); err != nil {
		return err
	}
	if repositoryPath == "" {
		return nil
	}
	workspaceCommonDir, err := localGitCommonDir(ctx, workspacePath)
	if err != nil {
		return err
	}
	repositoryCommonDir, err := localGitCommonDir(ctx, repositoryPath)
	if err != nil {
		return err
	}
	workspaceCommonInfo, err := os.Stat(workspaceCommonDir)
	if err != nil {
		return localWorkspaceInspectionFailure("inspect workspace Git common directory", err)
	}
	repositoryCommonInfo, err := os.Stat(repositoryCommonDir)
	if err != nil {
		return localWorkspaceInspectionFailure("inspect repository Git common directory", err)
	}
	if !workspaceCommonInfo.IsDir() || !repositoryCommonInfo.IsDir() {
		return permanentLocalWorkspaceReuseRefusal("a Git common directory is not a directory")
	}
	if !os.SameFile(workspaceCommonInfo, repositoryCommonInfo) {
		return permanentLocalWorkspaceReuseRefusal("the workspace and repository belong to different Git repositories")
	}
	return nil
}

func permanentLocalWorkspaceReuseRefusal(reason string) error {
	return fmt.Errorf("%w: %w", worktree.ErrReuseWorktreeUnavailable,
		taskmodels.PermanentWorkspaceReuseError(reason))
}

func localWorkspaceInspectionFailure(operation string, cause error) error {
	return fmt.Errorf("%w: %s: %w", worktree.ErrReuseWorktreeUnavailable, operation, cause)
}

func localGitTopLevel(ctx context.Context, path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", localWorkspaceInspectionFailure("inspect workspace path", err)
	}
	if !info.IsDir() {
		return "", permanentLocalWorkspaceReuseRefusal("the required workspace path is not a directory")
	}
	cmd := subproc.NewGitCommand(ctx, "rev-parse", "--show-toplevel")
	cmd.Dir = path
	out, err := subproc.RunGitCombinedOutputClass(ctx, subproc.GitLifecycle, cmd)
	if err != nil {
		return "", localWorkspaceInspectionFailure("inspect workspace Git root", err)
	}
	root := strings.TrimSpace(string(out))
	if root == "" {
		return "", permanentLocalWorkspaceReuseRefusal("the workspace has no Git root")
	}
	return root, nil
}

// localGitCommonDir returns the canonical Git directory shared by a checkout
// and all of its linked worktrees. Its filesystem identity, rather than its
// path spelling, proves that a linked worktree belongs to the selected
// repository while still rejecting an unrelated Git checkout.
func localGitCommonDir(ctx context.Context, path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", localWorkspaceInspectionFailure("inspect Git directory path", err)
	}
	if !info.IsDir() {
		return "", permanentLocalWorkspaceReuseRefusal("the required Git directory path is not a directory")
	}
	cmd := subproc.NewGitCommand(ctx, "rev-parse", "--git-common-dir")
	cmd.Dir = path
	out, err := subproc.RunGitCombinedOutputClass(ctx, subproc.GitLifecycle, cmd)
	if err != nil {
		return "", localWorkspaceInspectionFailure("inspect Git common directory", err)
	}
	commonDir := strings.TrimSpace(string(out))
	if commonDir == "" {
		return "", permanentLocalWorkspaceReuseRefusal("the repository has no Git common directory")
	}
	if !filepath.IsAbs(commonDir) {
		commonDir = filepath.Join(path, commonDir)
	}
	commonDir, err = filepath.Abs(commonDir)
	if err != nil {
		return "", localWorkspaceInspectionFailure("resolve Git common directory path", err)
	}
	commonDir, err = filepath.EvalSymlinks(commonDir)
	if err != nil {
		return "", localWorkspaceInspectionFailure("resolve Git common directory symlinks", err)
	}
	return filepath.Clean(commonDir), nil
}

// readCurrentBranchForLocal returns the workspace's currently-checked-out
// branch name, or "" when HEAD is detached, the dir is not a git repo, or
// git is unavailable. Used to short-circuit a same-branch checkout that
// would otherwise touch the working tree (and fail on dirty/unmerged index).
//
// Uses `git symbolic-ref --short HEAD` instead of reading .git/HEAD directly:
// the workspace_path may be a worktree pointer file or a submodule, both of
// which git resolves correctly while a manual HEAD read would not.
func readCurrentBranchForLocal(workDir string) string {
	// `git symbolic-ref` is a cheap local-only call. The after-admission
	// helper starts the 5s exec timer only after the lifecycle slot is granted;
	// otherwise queue time eats the exec budget and a stale "" sentinel could
	// fall through to a same-branch-checkout that touches the working tree.
	acquireCtx, cancelAcquire := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelAcquire()
	out, runErr, execCtxErr := subproc.RunGitOutputAfterAcquireWithExecutionContext(
		acquireCtx,
		context.Background(),
		subproc.GitLifecycle,
		5*time.Second,
		func(execCtx context.Context) *exec.Cmd {
			cmd := subproc.NewGitCommand(execCtx, "symbolic-ref", "--short", "HEAD")
			cmd.Dir = workDir
			return cmd
		},
	)
	if runErr != nil || execCtxErr != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// checkoutBranch ensures a branch is checked out in the given working directory.
// Best-effort fetch first so newly-created remote branches are visible, then
// the checkout. If the local branch doesn't exist but the remote tracking
// branch does (from the fetch), git creates a local branch tracking it.
func checkoutBranch(
	ctx context.Context, workDir, branch string, sensitiveValues []string, remoteSyncHandled bool,
) (string, error) {
	var fetchOut []byte
	var fetchErr error
	if !remoteSyncHandled {
		fetchOut, fetchErr = runLocalGit(ctx, workDir, "fetch", "origin", branch)
	}

	out, err := runLocalGit(ctx, workDir, "checkout", branch)
	outStr := redactCheckoutOutput(strings.TrimSpace(string(out)), sensitiveValues)
	if err != nil {
		if fetchErr != nil {
			fetchDetail := redactCheckoutOutput(strings.TrimSpace(string(fetchOut)), sensitiveValues)
			outStr = fmt.Sprintf("fetch branch failed: %v: %s\ncheckout branch failed: %s", fetchErr, fetchDetail, outStr)
		}
		return outStr, worktree.ClassifyGitError(outStr, err)
	}
	return outStr, nil
}

func runLocalGit(ctx context.Context, workDir string, args ...string) ([]byte, error) {
	output, runErr, execCtxErr := subproc.RunGitCombinedAfterAcquire(
		ctx,
		subproc.GitLifecycle,
		localGitNetworkTimeout,
		func(execCtx context.Context) *exec.Cmd {
			cmd := subproc.NewGitCommand(execCtx, args...)
			cmd.Dir = workDir
			return cmd
		},
	)
	if runErr == nil {
		runErr = execCtxErr
	}
	return output, runErr
}

var credentialURLPattern = regexp.MustCompile(`(?i)(https?://)[^\s/@]+@`)

// redactCheckoutOutput removes credentials from git diagnostics before they
// are persisted or shown to a user. Git commonly echoes the configured remote
// URL on fetch failures, and local executor remotes may contain URL userinfo.
func redactCheckoutOutput(output string, sensitiveValues []string) string {
	redacted := credentialURLPattern.ReplaceAllString(output, "${1}[REDACTED]@")
	for _, value := range sensitiveValues {
		if value != "" {
			redacted = strings.ReplaceAll(redacted, value, "[REDACTED]")
		}
	}
	return redacted
}

// gitCredentialValues returns request environment values that may authenticate
// git operations. Longest values go first so overlapping values are fully
// replaced rather than leaving a suffix exposed.
func gitCredentialValues(env map[string]string) []string {
	values := make([]string, 0)
	for key, value := range env {
		if value != "" && isSensitiveGitEnvKey(key) {
			values = append(values, value)
		}
	}
	sort.Slice(values, func(i, j int) bool { return len(values[i]) > len(values[j]) })
	return values
}

func isSensitiveGitEnvKey(key string) bool {
	key = strings.ToUpper(key)
	return strings.Contains(key, "TOKEN") ||
		strings.Contains(key, "SECRET") ||
		strings.Contains(key, "PASSWORD") ||
		strings.HasSuffix(key, "_KEY")
}

// setupScriptStreamInterval is the minimum gap between streaming-output callbacks
// while a setup script runs. Chatty scripts (e.g. npm install with progress bars)
// can emit hundreds of writes per second; throttling keeps WS event volume sane
// while still showing live output.
const setupScriptStreamInterval = 100 * time.Millisecond

// runSetupScript executes a setup script in the given working directory,
// streaming combined stdout/stderr to onOutput (if non-nil) as it runs.
// Returns the full accumulated output (trimmed) and any execution error.
func runSetupScript(ctx context.Context, script, workDir string, env map[string]string, onOutput func(current string)) (string, error) {
	setupCtx, cancel := context.WithTimeout(ctx, constants.SetupScriptTimeout)
	defer cancel()

	cmd := shellexec.CommandContext(setupCtx, shellexec.Bash, script)
	if workDir != "" {
		cmd.Dir = workDir
	}
	cmd.Env = buildEnvSlice(env)

	w := newStreamingWriter(onOutput, setupScriptStreamInterval)
	cmd.Stdout = w
	cmd.Stderr = w

	err := cmd.Run()
	return strings.TrimSpace(w.String()), err
}

// streamingWriter accumulates writes into a buffer and invokes onFlush with the
// current snapshot at most once per minGap. It's safe for concurrent Write calls
// (both stdout and stderr write through the same writer).
type streamingWriter struct {
	mu        sync.Mutex
	buf       bytes.Buffer
	onFlush   func(current string)
	lastFlush time.Time
	minGap    time.Duration
}

func newStreamingWriter(onFlush func(current string), minGap time.Duration) *streamingWriter {
	return &streamingWriter{onFlush: onFlush, minGap: minGap}
}

func (w *streamingWriter) Write(p []byte) (int, error) {
	// Hold the lock through the flush so concurrent stdout+stderr writes
	// can't both observe `now-lastFlush >= minGap` and race on the captured
	// `step.Output` shared by the caller's callback.
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.buf.Write(p)
	now := time.Now()
	if w.onFlush != nil && now.Sub(w.lastFlush) >= w.minGap {
		w.lastFlush = now
		w.onFlush(strings.TrimSpace(w.buf.String()))
	}
	return n, err
}

// String returns the full accumulated output.
func (w *streamingWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

// buildEnvSlice converts a map to os.Environ format (KEY=VALUE).
func buildEnvSlice(env map[string]string) []string {
	base := os.Environ()
	if len(env) == 0 {
		return base
	}
	// No size hint: CodeQL flags len(base)+len(env) as a potential
	// allocation overflow. The slice grows on append; the hint was only
	// an optimisation.
	result := make([]string, 0)
	result = append(result, base...)
	for k, v := range env {
		result = append(result, k+"="+v)
	}
	return result
}

// setupScriptDisplayCommand returns a short, user-facing command string for the
// "Run setup script" step. Prefers the explicit profile script, then the
// repository-level script. Falls back to empty (the step still shows its name).
func setupScriptDisplayCommand(req *EnvPrepareRequest) string {
	if s := strings.TrimSpace(req.SetupScript); s != "" {
		return s
	}
	if s := strings.TrimSpace(req.RepoSetupScript); s != "" {
		return s
	}
	return ""
}

// Helper functions for step lifecycle

func beginStep(name string) PrepareStep {
	now := time.Now()
	return PrepareStep{
		Name:      name,
		Status:    PrepareStepRunning,
		StartedAt: &now,
	}
}

func completeStepSuccess(step *PrepareStep) {
	now := time.Now()
	step.Status = PrepareStepCompleted
	step.EndedAt = &now
}

func completeStepError(step *PrepareStep, errMsg string) {
	now := time.Now()
	step.Status = PrepareStepFailed
	step.Error = errMsg
	step.EndedAt = &now
}

func completeStepSkipped(step *PrepareStep) {
	now := time.Now()
	step.Status = PrepareStepSkipped
	step.EndedAt = &now
}

func reportProgress(cb PrepareProgressCallback, step PrepareStep, index, total int) {
	if cb != nil {
		cb(step, index, total)
	}
}
