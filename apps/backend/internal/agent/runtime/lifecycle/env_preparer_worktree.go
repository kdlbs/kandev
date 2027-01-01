package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/gitconfigenv"
	"github.com/kandev/kandev/internal/githubauth"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
)

const (
	prepareStepKindRepositoryFetch = "repository_fetch"
	prepareStepKindWorktreeCreate  = "worktree_create"
)

// isGitRepoPath reports whether path has a ".git" entry that is either a
// directory (regular repo) or a regular file (worktree gitdir pointer).
// Mirrors worktree.Manager.isGitRepo in internal/worktree/manager_git.go;
// kept local since that method is unexported on a different package's type.
func isGitRepoPath(path string) bool {
	info, err := os.Stat(filepath.Join(path, ".git"))
	if err != nil {
		return false
	}
	return info.IsDir() || info.Mode().IsRegular()
}

// copyFilesStep builds the "Copy N ignored files" prepare step shown after a
// worktree's CopyFiles spec has been applied. repoLabel is appended for
// multi-repo prepares; empty for single-repo. Thin adapter — see
// buildCopyFilesStep for the actual step shape (shared with the
// remote-executor path in remote_copyfiles.go).
func copyFilesStep(wt *worktree.Worktree, repoLabel string) PrepareStep {
	return buildCopyFilesStep(wt.CopiedFiles, wt.CopyFilesWarnings, repoLabel)
}

// WorktreePreparer prepares a worktree-based execution environment.
// Steps: validate repository → create worktree → checkout PR branch (if set) → run setup script (if any).
type WorktreePreparer struct {
	worktreeMgr *worktree.Manager
	logger      *logger.Logger
}

// NewWorktreePreparer creates a new WorktreePreparer.
func NewWorktreePreparer(worktreeMgr *worktree.Manager, log *logger.Logger) *WorktreePreparer {
	return &WorktreePreparer{
		worktreeMgr: worktreeMgr,
		logger:      log.WithFields(zap.String("component", "worktree-preparer")),
	}
}

func (p *WorktreePreparer) Name() string { return "worktree" }

func (p *WorktreePreparer) Prepare(ctx context.Context, req *EnvPrepareRequest, onProgress PrepareProgressCallback) (*EnvPrepareResult, error) {
	// Multi-repo (>=2 explicit specs) takes a dedicated path that creates one
	// worktree per repo and rolls back on partial failure. Single-repo and
	// repo-less requests use the original sequence unchanged.
	if specs := req.Repositories; len(specs) >= 2 {
		return p.prepareMultiRepo(ctx, req, specs, onProgress)
	} else if len(specs) == 1 {
		// An explicit single spec is authoritative over the legacy top-level
		// fields, which may be empty or disagree after resume/recovery copies.
		single := prepareRequestForRepoSpec(req, specs[0])
		req = &single
	}

	start := time.Now()
	var steps []PrepareStep

	totalSteps := 2 // validate + create worktree
	if req.PullBeforeWorktree {
		totalSteps++
	}
	if req.CheckoutBranch != "" {
		totalSteps++
	}
	// We can't resolve the setup script until we know the workspace path,
	// so we count the script step after worktree creation.
	stepIdx := 0

	// Step 1: Validate repository path
	steps, ok := p.validateWorktreeRequest(req, stepIdx, totalSteps, onProgress, steps)
	if !ok {
		msg := steps[len(steps)-1].Error
		return &EnvPrepareResult{
			Success: false, Steps: steps, ErrorMessage: msg, Error: errors.New(msg), Duration: time.Since(start),
		}, nil
	}
	stepIdx++

	// Steps 2 (and optional sync): Create worktree (with optional pre-sync).
	wt, created, steps, stepIdx, err := p.createWorktreeWithSync(ctx, req, stepIdx, totalSteps, onProgress, steps)
	if err != nil {
		cause := err
		if shouldWrapPreparationError(err) {
			cause = repositoryPreparationError(req, err)
		}
		return &EnvPrepareResult{
			Success: false, Steps: steps, ErrorMessage: cause.Error(), Error: cause, Duration: time.Since(start),
		}, nil
	}
	if req.WorkspaceReuseRequired {
		workspacePath, err := p.effectiveWorkspacePath(req, wt.Path)
		if err != nil {
			if req.NativeWorkspacePath != "" && created {
				p.rollbackWorktrees(ctx, []*worktree.Worktree{wt})
			}
			return nil, fmt.Errorf("resolve workspace root: %w", err)
		}
		return &EnvPrepareResult{
			Success:                true,
			Steps:                  steps,
			WorkspacePath:          workspacePath,
			Duration:               time.Since(start),
			WorktreeID:             wt.ID,
			WorktreePath:           wt.Path,
			WorktreeBranch:         wt.Branch,
			WorktreeBranchOwner:    wt.BranchOwner,
			WorktreeIntegrationRef: wt.IntegrationRef,
			MainRepoGitDir:         worktreeMainRepoGitDir(wt, req.RepositoryPath),
		}, nil
	}

	if len(wt.CopiedFiles) > 0 || len(wt.CopyFilesWarnings) > 0 {
		totalSteps++
		steps = append(steps, copyFilesStep(wt, ""))
		reportProgress(onProgress, steps[len(steps)-1], stepIdx, totalSteps)
		stepIdx++
	}

	workspacePath, err := p.effectiveWorkspacePath(req, wt.Path)
	if err != nil {
		if req.NativeWorkspacePath != "" && created {
			p.rollbackWorktrees(ctx, []*worktree.Worktree{wt})
		}
		return nil, fmt.Errorf("resolve workspace root: %w", err)
	}
	// Repository setup already ran at wt.Path inside worktree.Manager.Create.
	// The executor-level setup belongs to the agent's effective workspace root,
	// which can be the task directory for a parent-root layout.
	setupPath := workspacePath
	mainRepoGitDir := worktreeMainRepoGitDir(wt, req.RepositoryPath)

	// Step 3 (optional): Fetch PR branch is handled inside worktree.Manager.Create
	// via CreateRequest.CheckoutBranch. If it was set and failed, Create() would have
	// returned an error above. We report a success step here for UI visibility.
	if req.CheckoutBranch != "" {
		step := beginStep("Fetch PR branch")
		step.Command = fmt.Sprintf("git fetch origin %s", req.CheckoutBranch)
		reportProgress(onProgress, step, stepIdx, totalSteps)
		if wt.FetchWarning != "" {
			step.Warning = wt.FetchWarning
			step.WarningDetail = wt.FetchWarningDetail
		}
		completeStepSuccess(&step)
		steps = append(steps, step)
		reportProgress(onProgress, step, stepIdx, totalSteps)
		stepIdx++
	}

	// worktree.Manager.Create already executed the per-repo setup script via
	// its ScriptMessageHandler (recorded as a script_execution message). To
	// avoid running the same script twice we blank RepoSetupScript on a
	// request copy before resolving the prepare script — the placeholder
	// substitutes to empty and the resolved script is skipped via
	// isScriptEffectivelyEmpty.
	scriptReq := *req // shallow copy — Env map is shared (read-only in runSetupScriptStep)
	scriptReq.RepoSetupScript = ""
	resolvedScript, err := resolvePreparerSetupScript(&scriptReq, setupPath)
	if err != nil {
		return nil, fmt.Errorf("resolve setup script: %w", err)
	}
	if resolvedScript != "" {
		totalSteps++
		steps = runSetupScriptStep(ctx, &scriptReq, setupPath, resolvedScript, stepIdx, totalSteps, onProgress, steps, p.logger)
	}

	return &EnvPrepareResult{
		Success:                   true,
		Steps:                     steps,
		WorkspacePath:             workspacePath,
		Duration:                  time.Since(start),
		WorktreeID:                wt.ID,
		WorktreePath:              wt.Path,
		WorktreeBranch:            wt.Branch,
		WorktreeBranchOwner:       wt.BranchOwner,
		WorktreeIntegrationRef:    wt.IntegrationRef,
		MainRepoGitDir:            mainRepoGitDir,
		RequestedBaseBranch:       req.BaseBranch,
		BaseBranch:                wt.BaseBranch,
		BaseBranchFallbackWarning: wt.BaseBranchFallbackWarning,
	}, nil
}

// shouldWrapPreparationError limits the repository envelope to base-resolution
// failures, where the requested ref alone does not identify the attachment.
// Unrelated preparation errors keep their existing display text.
func shouldWrapPreparationError(err error) bool {
	if errors.Is(err, worktree.ErrInvalidBaseBranch) || errors.Is(err, worktree.ErrRemoteRefMissing) {
		return true
	}
	message := err.Error()
	return strings.Contains(message, "required fetched remote ref") ||
		strings.Contains(message, "missing_remote_ref") ||
		strings.Contains(message, "base branch does not exist")
}

// repositoryPreparationError names the failing attachment through the existing
// preparation-error envelope even on the single-repository path.
func repositoryPreparationError(req *EnvPrepareRequest, cause error) error {
	return &RepositoryPreparationError{
		RepositoryID:     req.RepositoryID,
		TaskRepositoryID: req.TaskRepositoryID,
		RepositoryName:   req.RepoName,
		Cause:            cause,
	}
}

func (p *WorktreePreparer) effectiveWorkspacePath(req *EnvPrepareRequest, worktreePath string) (string, error) {
	if req.NativeWorkspacePath != "" {
		return validateNativeWorkspacePath(req.NativeWorkspacePath, req.WorkspaceLayout, worktreePath)
	}
	parentLayout := req.WorkspaceLayout == workspaceLayoutTaskRoot || (req.WorkspaceLayout == "" && len(req.Repositories) > 1)
	if !parentLayout || req.TaskDirName == "" {
		return worktreePath, nil
	}
	return p.worktreeMgr.TaskRoot(req.TaskDirName)
}

func validateNativeWorkspacePath(path, layout, worktreePath string) (string, error) {
	if !nativeWorkspaceDirectoryExists(path) {
		return "", nativeWorkspaceIncompatible()
	}
	switch layout {
	case workspaceLayoutRepository:
		if path == filepath.Clean(worktreePath) {
			return path, nil
		}
	case workspaceLayoutTaskRoot:
		if models.NativeWorkspaceContains(path, worktreePath) {
			root, rootErr := filepath.EvalSymlinks(path)
			checkout, checkoutErr := filepath.EvalSymlinks(worktreePath)
			if rootErr == nil && checkoutErr == nil && models.NativeWorkspaceContains(root, checkout) {
				return path, nil
			}
		}
	}
	return "", nativeWorkspaceIncompatible()
}

func nativeWorkspaceDirectoryExists(path string) bool {
	info, err := os.Stat(path)
	return filepath.IsAbs(path) && err == nil && info.IsDir()
}

func nativeWorkspaceIncompatible() error {
	return &RestoreRequiredError{Decision: DecideRestore(RestoreRequest{
		Action:  RestoreActionNativeResume,
		Failure: RestoreFailure{Reason: RestoreReasonWorkspaceIncompatible},
	})}
}

// validateWorktreeRequest runs the "Validate repository" step.
// Returns the updated steps and ok=true on success, ok=false when a failure step was appended.
func (p *WorktreePreparer) validateWorktreeRequest(
	req *EnvPrepareRequest,
	stepIdx, totalSteps int,
	onProgress PrepareProgressCallback,
	steps []PrepareStep,
) ([]PrepareStep, bool) {
	step := beginStep("Validate repository")
	reportProgress(onProgress, step, stepIdx, totalSteps)
	if req.RepositoryPath == "" {
		completeStepError(&step, "no repository path provided")
		steps = append(steps, step)
		reportProgress(onProgress, step, stepIdx, totalSteps)
		return steps, false
	}
	if p.worktreeMgr == nil {
		completeStepError(&step, "worktree manager not available")
		steps = append(steps, step)
		reportProgress(onProgress, step, stepIdx, totalSteps)
		return steps, false
	}
	if !isGitRepoPath(req.RepositoryPath) {
		completeStepError(&step, fmt.Sprintf("repository path is not a git repository: %s", req.RepositoryPath))
		steps = append(steps, step)
		reportProgress(onProgress, step, stepIdx, totalSteps)
		return steps, false
	}
	completeStepSuccess(&step)
	steps = append(steps, step)
	reportProgress(onProgress, step, stepIdx, totalSteps)
	return steps, true
}

// createWorktreeWithSync creates the worktree (with optional sync-base-branch step).
// Returns the worktree, whether this request created its directory, updated steps,
// the next step index after creation, and any error.
func (p *WorktreePreparer) createWorktreeWithSync(
	ctx context.Context,
	req *EnvPrepareRequest,
	stepIdx, totalSteps int,
	onProgress PrepareProgressCallback,
	steps []PrepareStep,
) (*worktree.Worktree, bool, []PrepareStep, int, error) {
	var syncStep *PrepareStep
	syncStepIndex := -1
	if req.PullBeforeWorktree {
		s := beginStep("Sync base branch")
		s.Kind = prepareStepKindRepositoryFetch
		if req.BaseBranch != "" {
			s.Command = fmt.Sprintf("git fetch origin %s && git pull origin %s", req.BaseBranch, req.BaseBranch)
		} else {
			s.Command = "git fetch origin && git pull"
		}
		reportProgress(onProgress, s, stepIdx, totalSteps)
		syncStep = &s
		syncStepIndex = stepIdx
		stepIdx++
	}

	var step PrepareStep
	creationStarted := false
	startCreation := func() {
		if creationStarted {
			return
		}
		step = beginCreateWorktreeStep()
		creationStarted = true
		reportProgress(onProgress, step, stepIdx, totalSteps)
	}

	createReq := buildWorktreeCreateRequest(req)
	createReq.OnWorktreeCreationStarted = startCreation
	if syncStep != nil {
		createReq.OnSyncProgress = func(event worktree.SyncProgressEvent) {
			applySyncProgressEvent(syncStep, event)
			reportProgress(onProgress, *syncStep, syncStepIndex, totalSteps)
		}
	}
	// Complete the "Create worktree" step the moment the worktree dir is ready,
	// before the per-repo setup script runs inside Create() — the setup script
	// streams its own step, so this keeps the two from overlapping in the UI.
	var createdWorktree *worktree.Worktree
	createReq.OnWorktreeCreated = func(wt *worktree.Worktree) {
		startCreation()
		createdWorktree = wt
		completeCreateWorktreeStep(&step, wt, stepIdx, totalSteps, onProgress)
	}

	wt, err := p.worktreeMgr.Create(ctx, createReq)
	steps = finalizeSyncStep(syncStep, syncStepIndex, totalSteps, onProgress, steps, err)
	if err != nil {
		// If the callback already completed the step (worktree add succeeded,
		// but a later phase like the setup script failed), leave it green — the
		// failing phase owns its own step. Only attribute the error to "Create
		// worktree" when it never completed (the creation itself failed).
		if createdWorktree == nil && creationStarted {
			completeStepError(&step, err.Error())
			reportProgress(onProgress, step, stepIdx, totalSteps)
		}
		if creationStarted || createdWorktree != nil {
			steps = append(steps, step)
		}
		p.logger.Error("worktree creation failed", zap.String("task_id", req.TaskID), zap.Error(err))
		return createdWorktree, createdWorktree != nil, steps, stepIdx, err
	}

	// Reuse of an existing worktree skips OnWorktreeCreated, so complete the
	// step here without claiming that a new worktree was being created.
	if createdWorktree == nil {
		step = beginCreateWorktreeStep()
		completeCreateWorktreeStep(&step, wt, stepIdx, totalSteps, onProgress)
	}
	// A failed repository setup script is non-fatal: worktree.Manager.Create
	// keeps the worktree and records the warning, but the script runs *after*
	// OnWorktreeCreated already completed the step — so surface the warning
	// here, once Create has returned, rather than in completeCreateWorktreeStep.
	if wt.SetupScriptWarning != "" {
		// Don't clobber a base-branch fallback warning that
		// completeCreateWorktreeStep may have already set — append instead so
		// both "wrong branch" and "setup script failed" survive.
		if step.Warning != "" {
			step.Warning += "\n" + wt.SetupScriptWarning
			step.WarningDetail += "\n" + wt.SetupScriptWarningDetail
		} else {
			step.Warning = wt.SetupScriptWarning
			step.WarningDetail = wt.SetupScriptWarningDetail
		}
		reportProgress(onProgress, step, stepIdx, totalSteps)
	}
	// wt.FetchWarning is surfaced in the separate "Fetch PR branch" step
	// rendered later in the pipeline. It can only be non-empty when
	// req.CheckoutBranch != "" (it is set inside fetchBranchToLocal), so the
	// two warnings always co-occur and FetchWarning is never silently dropped.
	steps = append(steps, step)
	return wt, createdWorktree != nil, steps, stepIdx + 1, nil
}

func beginCreateWorktreeStep() PrepareStep {
	step := beginStep("Create worktree")
	step.Kind = prepareStepKindWorktreeCreate
	step.Command = "git worktree add"
	return step
}

// buildWorktreeCreateRequest maps an EnvPrepareRequest onto the worktree
// manager's CreateRequest. Progress callbacks are wired by the caller.
func buildWorktreeCreateRequest(req *EnvPrepareRequest) worktree.CreateRequest {
	return worktree.CreateRequest{
		TaskID:                     req.TaskID,
		WorkspaceID:                req.WorkspaceID,
		SessionID:                  req.SessionID,
		TaskEnvironmentID:          req.TaskEnvironmentID,
		TaskTitle:                  req.TaskTitle,
		RepositoryID:               req.RepositoryID,
		RepositoryPath:             req.RepositoryPath,
		BaseBranch:                 req.BaseBranch,
		BaseBranchFallbackPolicy:   req.BaseBranchFallbackPolicy,
		IntegrationRef:             req.IntegrationRef,
		FallbackBaseBranch:         req.DefaultBranch,
		CheckoutBranch:             req.CheckoutBranch,
		PRNumber:                   req.PRNumber,
		QualifiedPRBase:            req.QualifiedPRBase,
		RemoteContribution:         req.RemoteContribution,
		CheckoutOptions:            req.CheckoutOptions,
		WorktreeBranchPrefix:       req.WorktreeBranchPrefix,
		WorktreeBranchTemplate:     req.WorktreeBranchTemplate,
		WorktreeBranchTicket:       req.WorktreeBranchTicket,
		PullBeforeWorktree:         req.PullBeforeWorktree,
		RemoteSyncHandled:          req.RemoteSyncHandled,
		RefreshRepository:          req.RefreshRepository,
		RefreshRepositoryWithState: req.RefreshRepositoryWithState,
		RemoteRefState:             req.RemoteRefState,
		WorktreeID:                 req.WorktreeID,
		ReuseRequired:              req.WorkspaceReuseRequired && !req.AllowBranchReplacement,
		AllowBranchReplacement:     req.AllowBranchReplacement,
		TaskDirName:                req.TaskDirName,
		RepoName:                   req.RepoName,
		BranchSlug:                 req.BranchSlug,
		BranchIdentitySlug:         req.BranchIdentitySlug,
		WorkspaceRelativePath:      req.WorkspaceRelativePath,
		ContributionDestination:    req.ContributionDestination,
		// Repository setup scripts receive profile and repository environment,
		// but never the managed Git credential broker capabilities used to
		// prepare the agent runtime.
		ScriptEnv:   setupScriptEnvironment(req.Env),
		CheckoutEnv: checkoutCredentialEnvironment(req.Env),
	}
}

func setupScriptEnvironment(env map[string]string) map[string]string {
	result := cloneStringMap(env)
	for _, key := range append([]string{
		githubauth.CredentialHelperPathEnv,
		githubauth.CredentialCLIShimDirEnv,
		githubauth.CredentialCLIBashEnvEnv,
		githubauth.CredentialParentBashEnv,
	}, managedGitCredentialBrokerEnvKeys...) {
		delete(result, key)
	}
	filtered, err := gitconfigenv.Filter(result, func(index int, entries []gitconfigenv.Entry) bool {
		return !isManagedSetupScriptGitHelper(index, entries)
	})
	if err == nil {
		return filtered
	}
	for key := range result {
		if gitconfigenv.IsIndexedKey(key) {
			delete(result, key)
		}
	}
	return result
}

func isManagedSetupScriptGitHelper(index int, entries []gitconfigenv.Entry) bool {
	entry := entries[index]
	key, value := entry.Key, entry.Value
	if !isCredentialHelperConfigKey(key) {
		return false
	}
	if value == "" && index+1 < len(entries) && entries[index+1].Key == key {
		return isManagedSetupScriptGitHelper(index+1, entries)
	}
	return value == githubauth.ManagedGitCredentialHelper ||
		value == githubauth.LegacyShimGitCredentialHelper ||
		value == githubauth.LegacyGitCredentialHelper ||
		githubauth.IsHostGitHubCredentialHelper(value)
}

// completeCreateWorktreeStep marks the "Create worktree" step successful,
// attaches any base-branch fallback warning carried by the worktree, and
// reports progress.
func completeCreateWorktreeStep(step *PrepareStep, wt *worktree.Worktree, stepIdx, totalSteps int, onProgress PrepareProgressCallback) {
	completeStepSuccess(step)
	if wt.BaseBranchFallbackWarning != "" {
		step.Warning = wt.BaseBranchFallbackWarning
		step.WarningDetail = wt.BaseBranchFallbackDetail
	}
	reportProgress(onProgress, *step, stepIdx, totalSteps)
}

// finalizeSyncStep closes out the optional sync step after worktree.Create returns.
func finalizeSyncStep(
	syncStep *PrepareStep,
	syncStepIndex, totalSteps int,
	onProgress PrepareProgressCallback,
	steps []PrepareStep,
	createErr error,
) []PrepareStep {
	if syncStep == nil {
		return steps
	}
	if syncStep.Status == PrepareStepRunning {
		if createErr != nil {
			completeStepError(syncStep, "sync interrupted by worktree creation failure")
		} else {
			completeStepSuccess(syncStep)
		}
	}
	steps = append(steps, *syncStep)
	reportProgress(onProgress, *syncStep, syncStepIndex, totalSteps)
	return steps
}

// prepareMultiRepo prepares N worktrees, one per spec. On any per-repo
// failure, all already-created worktrees for this preparation are rolled back
// and the request is reported as failed with the originating error.
//
// Per-repo setup scripts (RepoSetupScript) are executed by the worktree
// manager during Create() via its script handler, which streams output to a
// "script_execution" chat message. The env preparer does not run them as a
// separate step — doing so caused the script to run twice per repo. The
// task-level setup script (req.SetupScript) is intentionally NOT run from
// this path — that resolution depends on the task root layout and is handled
// by the caller in a future phase.
//
// On success the legacy single-worktree fields on EnvPrepareResult mirror
// Worktrees[0] so existing downstream code (manager_launch.launchApplyPrepareResult,
// orchestrator persistence) continues to consume the first repo's worktree
// without changes.
func (p *WorktreePreparer) prepareMultiRepo(
	ctx context.Context,
	req *EnvPrepareRequest,
	specs []RepoPrepareSpec,
	onProgress PrepareProgressCallback,
) (*EnvPrepareResult, error) {
	start := time.Now()
	var steps []PrepareStep

	if p.worktreeMgr == nil {
		step := beginStep("Validate repositories")
		completeStepError(&step, "worktree manager not available")
		steps = append(steps, step)
		reportProgress(onProgress, step, 0, 1)
		return &EnvPrepareResult{
			Success:      false,
			Steps:        steps,
			ErrorMessage: step.Error,
			Error:        errors.New(step.Error),
			Duration:     time.Since(start),
		}, nil
	}

	// Step budget: per-repo (validate + create + optional sync + optional checkout).
	// Per-repo setup scripts are executed by the worktree manager during
	// Create() (via its script handler, which also creates the chat
	// "script_execution" message). The env preparer no longer re-runs them
	// here — doing so caused the script to run twice per repo and broke
	// non-idempotent scripts (e.g. "mkdir build" on the second run).
	totalSteps := 0
	for _, spec := range specs {
		totalSteps += 2
		if spec.PullBeforeWorktree {
			totalSteps++
		}
		if spec.CheckoutBranch != "" {
			totalSteps++
		}
	}

	stepIdx := 0
	worktrees := make([]RepoWorktreeResult, 0, len(specs))
	createdByAttempt := make([]*worktree.Worktree, 0, len(specs))

	for _, spec := range specs {
		wt, createdByRequest, newSteps, nextIdx, err := p.prepareOneRepo(ctx, req, spec, stepIdx, totalSteps, onProgress, steps)
		steps = newSteps
		stepIdx = nextIdx
		if err != nil {
			if createdByRequest && wt != nil {
				createdByAttempt = append(createdByAttempt, wt)
			}
			err = &RepositoryPreparationError{
				RepositoryID:     spec.RepositoryID,
				TaskRepositoryID: spec.TaskRepositoryID,
				RepositoryName:   spec.RepoName,
				Cause:            err,
			}
			p.rollbackWorktrees(ctx, createdByAttempt)
			return &EnvPrepareResult{
				Success:      false,
				Steps:        steps,
				ErrorMessage: err.Error(),
				Error:        err,
				Duration:     time.Since(start),
			}, nil
		}
		if createdByRequest {
			createdByAttempt = append(createdByAttempt, wt)
		}
		worktrees = append(worktrees, RepoWorktreeResult{
			TaskRepositoryID:          spec.TaskRepositoryID,
			RepositoryID:              spec.RepositoryID,
			WorkspaceRelativePath:     spec.WorkspaceRelativePath,
			BranchSlug:                repoBranchIdentitySlug(spec),
			WorktreeID:                wt.ID,
			WorktreeBranch:            wt.Branch,
			WorktreeBranchOwner:       wt.BranchOwner,
			WorktreeIntegrationRef:    wt.IntegrationRef,
			WorktreePath:              wt.Path,
			MainRepoGitDir:            worktreeMainRepoGitDir(wt, spec.RepositoryPath),
			RequestedBaseBranch:       spec.BaseBranch,
			BaseBranch:                wt.BaseBranch,
			BaseBranchFallbackWarning: wt.BaseBranchFallbackWarning,
		})
	}

	// Workspace path is the effective agent root. New parent-root layouts place
	// repositories below the task root, so taking the first worktree's parent
	// would incorrectly select an intermediate repository directory.
	workspacePath := ""
	if len(worktrees) > 0 {
		workspaceErr := error(nil)
		workspacePath, workspaceErr = p.effectiveWorkspacePath(req, worktrees[0].WorktreePath)
		if workspaceErr != nil {
			p.rollbackWorktrees(ctx, createdByAttempt)
			return nil, fmt.Errorf("resolve workspace root: %w", workspaceErr)
		}
	}
	steps = append(steps, p.unreachableCopyFilesSeedSteps(specs, worktrees, workspacePath)...)

	res := &EnvPrepareResult{
		Success:       true,
		Steps:         steps,
		WorkspacePath: workspacePath,
		Duration:      time.Since(start),
		Worktrees:     worktrees,
	}
	// Mirror first repo into legacy fields for downstream consumers that
	// haven't been migrated yet.
	if len(worktrees) > 0 {
		res.WorktreeID = worktrees[0].WorktreeID
		res.WorktreePath = worktrees[0].WorktreePath
		res.WorktreeBranch = worktrees[0].WorktreeBranch
		res.WorktreeBranchOwner = worktrees[0].WorktreeBranchOwner
		res.WorktreeIntegrationRef = worktrees[0].WorktreeIntegrationRef
		res.MainRepoGitDir = worktrees[0].MainRepoGitDir
		res.RequestedBaseBranch = worktrees[0].RequestedBaseBranch
		res.BaseBranch = worktrees[0].BaseBranch
		res.BaseBranchFallbackWarning = worktrees[0].BaseBranchFallbackWarning
	}
	return res, nil
}

func worktreeMainRepoGitDir(wt *worktree.Worktree, registeredPath string) string {
	if wt.SourceCommonDir != "" {
		return wt.SourceCommonDir
	}
	return filepath.Join(registeredPath, ".git")
}

// prepareOneRepo runs the validate → create-worktree → fetch-PR sequence for
// a single repo within a multi-repo preparation. The per-repo setup script
// is executed by the worktree manager during Create() and is not re-run
// here. Returns the worktree, whether this request created its directory,
// updated steps, the next step index, and any error.
func (p *WorktreePreparer) prepareOneRepo(
	ctx context.Context,
	req *EnvPrepareRequest,
	spec RepoPrepareSpec,
	stepIdx, totalSteps int,
	onProgress PrepareProgressCallback,
	steps []PrepareStep,
) (*worktree.Worktree, bool, []PrepareStep, int, error) {
	repoLabel := spec.RepoName
	if repoLabel == "" {
		repoLabel = spec.RepositoryID
	}

	// Validate
	validateStep := beginStep(fmt.Sprintf("Validate %s repository", repoLabel))
	reportProgress(onProgress, validateStep, stepIdx, totalSteps)
	if spec.RepositoryPath == "" {
		completeStepError(&validateStep, "no repository path provided")
		steps = append(steps, validateStep)
		reportProgress(onProgress, validateStep, stepIdx, totalSteps)
		return nil, false, steps, stepIdx + 1, fmt.Errorf("repo %q: no repository path", repoLabel)
	}
	if !isGitRepoPath(spec.RepositoryPath) {
		errMsg := fmt.Sprintf("repository path is not a git repository: %s", spec.RepositoryPath)
		completeStepError(&validateStep, errMsg)
		steps = append(steps, validateStep)
		reportProgress(onProgress, validateStep, stepIdx, totalSteps)
		return nil, false, steps, stepIdx + 1, fmt.Errorf("repo %q: %s", repoLabel, errMsg)
	}
	completeStepSuccess(&validateStep)
	steps = append(steps, validateStep)
	reportProgress(onProgress, validateStep, stepIdx, totalSteps)
	stepIdx++

	// Sync (optional) + Create — reuses single-repo helper by translating spec→req.
	subReq := prepareRequestForRepoSpec(req, spec)

	wt, createdByRequest, steps, stepIdx, err := p.createWorktreeWithSync(ctx, &subReq, stepIdx, totalSteps, onProgress, steps)
	if err != nil {
		return wt, createdByRequest, steps, stepIdx, err
	}
	if subReq.WorkspaceReuseRequired {
		return wt, createdByRequest, steps, stepIdx, nil
	}

	// PR fetch step (mirrors single-repo path).
	if spec.CheckoutBranch != "" {
		step := beginStep(fmt.Sprintf("Fetch PR branch (%s)", repoLabel))
		step.Command = fmt.Sprintf("git fetch origin %s", spec.CheckoutBranch)
		reportProgress(onProgress, step, stepIdx, totalSteps)
		if wt.FetchWarning != "" {
			step.Warning = wt.FetchWarning
			step.WarningDetail = wt.FetchWarningDetail
		}
		completeStepSuccess(&step)
		steps = append(steps, step)
		reportProgress(onProgress, step, stepIdx, totalSteps)
		stepIdx++
	}

	if len(wt.CopiedFiles) > 0 || len(wt.CopyFilesWarnings) > 0 {
		totalSteps++
		step := copyFilesStep(wt, repoLabel)
		steps = append(steps, step)
		reportProgress(onProgress, step, stepIdx, totalSteps)
		stepIdx++
	}

	// Per-repo setup script execution is owned by the worktree manager
	// (createInTaskDir → runWorktreeSetupScript), which streams output to a
	// "script_execution" chat message. Running it here as well caused the
	// script to execute twice per repo and broke non-idempotent setups.

	return wt, createdByRequest, steps, stepIdx, nil
}

// prepareRequestForRepoSpec copies one attachment's prepare fields onto a
// request. The returned request has no repository list so callers cannot
// re-enter multi-repository preparation.
func prepareRequestForRepoSpec(req *EnvPrepareRequest, spec RepoPrepareSpec) EnvPrepareRequest {
	subReq := *req
	subReq.RepositoryID = spec.RepositoryID
	subReq.TaskRepositoryID = spec.TaskRepositoryID
	subReq.RepositoryPath = spec.RepositoryPath
	subReq.RepoName = spec.RepoName
	subReq.BaseBranch = spec.BaseBranch
	subReq.BaseBranchFallbackPolicy = spec.BaseBranchFallbackPolicy
	subReq.IntegrationRef = spec.IntegrationRef
	subReq.DefaultBranch = spec.DefaultBranch
	subReq.CheckoutBranch = spec.CheckoutBranch
	subReq.PRNumber = spec.PRNumber
	subReq.QualifiedPRBase = spec.QualifiedPRBase
	subReq.RemoteContribution = spec.RemoteContribution
	subReq.CheckoutOptions = spec.CheckoutOptions
	subReq.ContributionDestination = spec.ContributionDestination
	subReq.WorktreeID = spec.WorktreeID
	subReq.WorkspaceReuseRequired = req.WorkspaceReuseRequired || spec.WorkspaceReuseRequired
	subReq.AllowBranchReplacement = req.AllowBranchReplacement || spec.AllowBranchReplacement
	subReq.WorktreeBranchPrefix = spec.WorktreeBranchPrefix
	subReq.WorktreeBranchTemplate = spec.WorktreeBranchTemplate
	subReq.WorktreeBranchTicket = spec.WorktreeBranchTicket
	subReq.PullBeforeWorktree = spec.PullBeforeWorktree
	subReq.RemoteSyncHandled = spec.RemoteSyncHandled
	subReq.RefreshRepository = spec.RefreshRepository
	subReq.RefreshRepositoryWithState = spec.RefreshRepositoryWithState
	subReq.RemoteRefState = spec.RemoteRefState
	subReq.BranchSlug = spec.BranchSlug
	subReq.BranchIdentitySlug = repoBranchIdentitySlug(spec)
	subReq.WorkspaceRelativePath = spec.WorkspaceRelativePath
	subReq.Repositories = nil
	return subReq
}

func repoBranchIdentitySlug(spec RepoPrepareSpec) string {
	if spec.BranchIdentitySlug != "" {
		return spec.BranchIdentitySlug
	}
	return spec.BranchSlug
}

// rollbackWorktrees removes any worktrees created during a failed multi-repo
// preparation. Initial materialization can create a checkout before its
// environment transaction persists inventory, so rollback addresses the
// worktree record itself rather than assuming a store row exists. Best
// effort: failures are logged and do not interrupt teardown.
func (p *WorktreePreparer) rollbackWorktrees(ctx context.Context, created []*worktree.Worktree) {
	for _, wt := range created {
		if err := p.worktreeMgr.RollbackCreatedPreparation(ctx, wt); err != nil {
			p.logger.Warn("rollback: failed to remove worktree",
				zap.String("worktree_id", wt.ID), zap.String("path", wt.Path), zap.Error(err))
		}
	}
}

func applySyncProgressEvent(step *PrepareStep, event worktree.SyncProgressEvent) {
	if event.StepName != "" {
		step.Name = event.StepName
	}
	step.Output = event.Output
	step.Error = event.Error
	step.Warning = event.Warning
	step.WarningDetail = event.WarningDetail
	switch event.Status {
	case worktree.SyncProgressRunning:
		step.Status = PrepareStepRunning
		if step.StartedAt == nil {
			now := time.Now()
			step.StartedAt = &now
		}
	case worktree.SyncProgressCompleted:
		now := time.Now()
		step.Status = PrepareStepCompleted
		step.EndedAt = &now
	case worktree.SyncProgressFailed:
		completeStepError(step, event.Error)
	}
}

// unreachableCopyFilesSeedSteps reports a repository copy_files seed that the
// agent cannot read in this layout.
//
// copy_files always materializes into the repository's own worktree root. For a
// single repository that is the agent's working directory; for two or more it
// is one level below the task root the agent actually runs in. A seed meant to
// configure the agent then lands where the agent never looks, and the resulting
// session behaves as though the configuration were absent — which reads as a
// missing permission rather than as a misplaced file.
// It returns one prepare step per affected repository so the session surfaces
// the mismatch. A backend log alone left the operator with a session that
// behaves like a missing permission and no way to see why.
func (p *WorktreePreparer) unreachableCopyFilesSeedSteps(
	specs []RepoPrepareSpec, worktrees []RepoWorktreeResult, agentWorkingDir string,
) []PrepareStep {
	if len(specs) < 2 || agentWorkingDir == "" {
		return nil
	}
	pathByRepositoryID := make(map[string]string, len(worktrees))
	for _, wt := range worktrees {
		pathByRepositoryID[wt.RepositoryID] = wt.WorktreePath
	}
	var out []PrepareStep
	for _, spec := range specs {
		if strings.TrimSpace(spec.CopyFiles) == "" {
			continue
		}
		destination := pathByRepositoryID[spec.RepositoryID]
		if p.logger != nil {
			p.logger.Warn("copy_files seed does not reach the agent working directory",
				zap.String("repository", spec.RepoName),
				zap.String("seed_destination", destination),
				zap.String("agent_working_dir", agentWorkingDir),
				zap.Int("repository_count", len(specs)))
		}
		step := beginStep("Check copy_files reachability for " + spec.RepoName)
		completeStepSuccess(&step)
		step.Warning = "Seeded files land in the " + spec.RepoName +
			" worktree, which is below the agent's working directory."
		step.WarningDetail = "Seed destination: " + destination +
			"; agent working directory: " + agentWorkingDir +
			". The agent does not read this location in a multi-repository task."
		out = append(out, step)
	}
	return out
}
