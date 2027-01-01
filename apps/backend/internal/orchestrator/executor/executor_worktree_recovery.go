package executor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/worktree"
)

// admitSelectedWorktreeRecovery builds admission from the effective executor
// and environment selected by the launch path. It never inventories a task's
// unrelated environments or asks a remote executor to use host authority.
//
//nolint:cyclop,funlen // The boundary independently validates each selected repository slot.
func (e *Executor) admitSelectedWorktreeRecovery(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	env *models.TaskEnvironment,
	executorType string,
	allowBranchReplacement bool,
	inspectionWait time.Duration,
	sessionPersisted bool,
) (*worktree.RecoveryAdmission, error) {
	if e.selectedWorktreeRecoveryAdmission == nil || taskID == "" || session == nil || env == nil ||
		env.ID == "" || executorType != string(models.ExecutorTypeWorktree) ||
		env.ExecutorType != string(models.ExecutorTypeWorktree) {
		return nil, nil
	}
	if env.TaskID == "" || env.OwnershipGeneration <= 0 {
		return nil, fmt.Errorf("worktree recovery admission: selected environment identity is incomplete")
	}
	if err := e.reconcileMovedWorktreesForAdmission(ctx, env); err != nil {
		return nil, err
	}
	var inspectionDeadline time.Time
	if inspectionWait > 0 {
		ctx, inspectionDeadline = worktree.WithRecoveryInspectionWait(ctx, inspectionWait)
	}

	selectionSnapshot, selectedRepositories, err := e.captureSelectedWorkspaceRecoverySnapshot(ctx, session, env, sessionPersisted)
	if err != nil {
		return nil, err
	}
	activeRows := models.SelectedWorkspaceRecoveryRows(env)
	slots := make([]worktree.RecoverySlot, 0, len(activeRows))
	for _, row := range activeRows {
		if row.WorktreeID == "" {
			continue
		}
		repository := selectedRepositories[row.RepositoryID]
		if strings.TrimSpace(repository.LocalPath) == "" {
			return nil, fmt.Errorf("load repository %q for worktree recovery: local path is missing", row.RepositoryID)
		}
		repositoryPath := repository.LocalPath
		cloneRelocation := managedCloneRelocationProof(e.repoCloner, repository, row.WorktreeSourceClonePath, row.WorktreeSourceCommonDir)
		slots = append(slots, worktree.RecoverySlot{
			WorktreeID:      row.WorktreeID,
			RepositoryID:    row.RepositoryID,
			BranchSlug:      row.BranchSlug,
			RepositoryPath:  repositoryPath,
			CloneRelocation: cloneRelocation,
			Worktree: &worktree.Worktree{
				ID:                row.WorktreeID,
				TaskID:            env.TaskID,
				TaskEnvironmentID: env.ID,
				TaskDirName:       env.TaskDirName,
				RepositoryID:      row.RepositoryID,
				BranchSlug:        row.BranchSlug,
				RepositoryPath:    repositoryPath,
				SourceClonePath:   row.WorktreeSourceClonePath,
				SourceCommonDir:   row.WorktreeSourceCommonDir,
				Path:              row.WorktreePath,
				Branch:            row.WorktreeBranch,
				BaseBranch:        session.BaseBranch,
				Status:            worktree.StatusActive,
			},
		})
	}
	if len(slots) == 0 {
		return nil, nil
	}

	admission, err := e.selectedWorktreeRecoveryAdmission(ctx, worktree.RecoveryAdmissionRequest{
		TaskID:                 taskID,
		SessionID:              session.ID,
		TaskEnvironmentID:      env.ID,
		OwnerTaskID:            env.TaskID,
		OwnershipGeneration:    env.OwnershipGeneration,
		ExecutorType:           executorType,
		SelectionSnapshot:      selectionSnapshot,
		AllowBranchReplacement: allowBranchReplacement,
		InspectionWait:         inspectionWait,
		InspectionDeadline:     inspectionDeadline,
		Slots:                  slots,
	})
	if err != nil {
		return nil, err
	}
	// Admission may publish a replacement Worktree in each slot. Refresh the
	// canonical environment rows immediately so the same launch and the nested
	// lifecycle request cannot continue with the stale worktree identity.
	for _, slot := range slots {
		if slot.Worktree == nil {
			continue
		}
		for _, row := range env.Repos {
			if row == nil || row.RepositoryID != slot.RepositoryID || row.BranchSlug != slot.BranchSlug {
				continue
			}
			if slot.WorktreeID != "" && row.WorktreeID != slot.WorktreeID {
				continue
			}
			row.WorktreeID = slot.Worktree.ID
			row.WorktreePath = slot.Worktree.Path
			row.WorktreeBranch = slot.Worktree.Branch
			row.WorktreeSourceClonePath = slot.Worktree.SourceClonePath
			row.WorktreeSourceCommonDir = slot.Worktree.SourceCommonDir
			break
		}
	}
	return admission, nil
}

func (e *Executor) reconcileMovedWorktreesForAdmission(ctx context.Context, env *models.TaskEnvironment) error {
	if e.movedWorktreeReconciler == nil || !environmentHasMissingAdoptedRoot(env) {
		return nil
	}
	// A relocation failure keeps admission fail-closed: the existing
	// missing-checkout inspection still decides from the unchanged rows.
	if err := e.movedWorktreeReconciler(ctx, env.TaskID); err != nil {
		e.logger.Warn("worktree recovery admission: reconcile moved worktrees failed",
			zap.String("task_id", env.TaskID),
			zap.String("task_environment_id", env.ID),
			zap.Error(err))
	}
	refreshed, err := e.repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		return fmt.Errorf("reload selected task environment %q after worktree reconciliation: %w", env.ID, err)
	}
	if refreshed == nil {
		return fmt.Errorf("selected task environment %q is unavailable after worktree reconciliation", env.ID)
	}
	*env = *refreshed
	return nil
}

// syncLaunchRequestEnvironmentPaths copies canonical workspace-relative paths
// from the environment rows into a launch request prepared before recovery
// admission. Admission may relocate an adopted worktree after the request was
// built, and persistence must not write the stale path back over the new row.
func syncLaunchRequestEnvironmentPaths(req *LaunchAgentRequest, env *models.TaskEnvironment) {
	if req == nil || env == nil || len(env.Repos) == 0 {
		return
	}
	if len(req.Repositories) == 0 {
		spec, ok := topLevelLaunchRepoSpec(req)
		if !ok {
			return
		}
		if path, matched := environmentWorkspaceRelativePath(spec, env); matched {
			req.WorkspaceRelativePath = path
		}
		return
	}
	for index := range req.Repositories {
		if path, matched := environmentWorkspaceRelativePath(req.Repositories[index], env); matched {
			req.Repositories[index].WorkspaceRelativePath = path
		}
	}
}

func environmentWorkspaceRelativePath(spec RepoSpec, env *models.TaskEnvironment) (string, bool) {
	if path := environmentRelativePathForWorktreeID(spec, env); path != "" {
		return path, true
	}
	return environmentRelativePathForBranch(spec, env)
}

func environmentRelativePathForWorktreeID(spec RepoSpec, env *models.TaskEnvironment) string {
	if spec.WorktreeID == "" {
		return ""
	}
	for _, row := range env.Repos {
		if !environmentRepoMatchesRequest(row, spec.RepositoryID) || row.WorktreeID != spec.WorktreeID {
			continue
		}
		return row.WorkspaceRelativePath
	}
	return ""
}

func environmentRelativePathForBranch(spec RepoSpec, env *models.TaskEnvironment) (string, bool) {
	branchSlug := launchRepoBranchIdentitySlug(spec)
	found := ""
	for _, row := range env.Repos {
		if !environmentRepoMatchesRequest(row, spec.RepositoryID) {
			continue
		}
		if branchSlug != "" && worktree.SanitizeBranchSlug(row.BranchSlug) != branchSlug {
			continue
		}
		if found != "" && found != row.WorkspaceRelativePath {
			return "", false
		}
		found = row.WorkspaceRelativePath
	}
	if found == "" {
		return "", false
	}
	return found, true
}

func environmentRepoMatchesRequest(row *models.TaskEnvironmentRepo, repositoryID string) bool {
	if row == nil || row.DeletedAt != nil || row.RepositoryID != repositoryID || row.WorkspaceRelativePath == "" {
		return false
	}
	return row.Status == "" || row.Status == models.TaskEnvironmentRepoStatusActive
}

func environmentHasMissingAdoptedRoot(env *models.TaskEnvironment) bool {
	for _, row := range models.SelectedWorkspaceRecoveryRows(env) {
		if row.WorktreeOrigin != models.WorktreeOriginAdopted || row.WorktreePath == "" {
			continue
		}
		if _, err := os.Stat(row.WorktreePath); errors.Is(err, os.ErrNotExist) {
			return true
		}
	}
	return false
}

func (e *Executor) captureSelectedWorkspaceRecoverySnapshot(
	ctx context.Context,
	session *models.TaskSession,
	env *models.TaskEnvironment,
	sessionPersisted bool,
) (models.WorkspaceRecoverySelectionSnapshot, map[string]*models.Repository, error) {
	if session == nil || env == nil {
		return models.WorkspaceRecoverySelectionSnapshot{}, nil, nil
	}
	selectedRepositories := make(map[string]*models.Repository, len(env.Repos))
	selectionSnapshot, err := models.CaptureWorkspaceRecoverySelectionSnapshot(session, env, func(repositoryID string) (*models.Repository, error) {
		repository, err := e.repo.GetRepository(ctx, repositoryID)
		if repository != nil {
			selectedRepositories[repositoryID] = repository
		}
		return repository, err
	})
	if err != nil {
		return models.WorkspaceRecoverySelectionSnapshot{}, nil, err
	}
	selectionSnapshot.SessionPersisted = sessionPersisted
	return selectionSnapshot, selectedRepositories, nil
}

// PreflightSessionWorktreeRecovery performs selected-environment recovery
// before a recovery action mutates provider state such as its resume token.
// Hold the admission through LaunchSession. Call the returned replacement release
// after launch or any earlier exit, including errors and nil admissions.
func (e *Executor) PreflightSessionWorktreeRecovery(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	allowBranchReplacement bool,
) (*worktree.RecoveryAdmission, func(context.Context) error, error) {
	if e == nil || e.repo == nil || session == nil || taskID == "" || session.TaskID != taskID {
		return nil, nil, nil
	}
	previousEnvironmentID := session.TaskEnvironmentID
	retiredBinding, selected, err := e.prepareRetiredEnvironmentReplacementForRecovery(ctx, taskID, session, allowBranchReplacement)
	release := e.recoveryReplacementRelease(selected, session.ID)
	if err != nil {
		return nil, release, err
	}
	if retiredBinding && session.TaskEnvironmentID == previousEnvironmentID {
		return nil, release, nil
	}
	env, err := e.resolveEnvironmentForAdmission(ctx, taskID, session.TaskEnvironmentID)
	if err != nil || env == nil {
		return nil, release, err
	}
	admission, err := e.admitSelectedWorktreeRecovery(ctx, taskID, session, env, env.ExecutorType, allowBranchReplacement, worktree.RecoveryInspectionWaitBudget, true)
	return admission, release, err
}

func (e *Executor) prepareRetiredEnvironmentReplacementForRecovery(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	allowBranchReplacement bool,
) (bool, *models.TaskEnvironment, error) {
	if session.TaskEnvironmentID == "" {
		return false, nil, nil
	}
	retained, err := e.repo.GetTaskEnvironment(ctx, session.TaskEnvironmentID)
	if err != nil {
		return false, nil, fmt.Errorf("load selected task environment %q: %w", session.TaskEnvironmentID, err)
	}
	if !retained.IsRetired() {
		return false, nil, nil
	}
	if !isTerminalSessionState(session.State) && session.State != models.TaskSessionStateCompleted {
		return true, nil, fmt.Errorf("%w: retired environment is bound to a live session", models.ErrWorkspaceReuseUnsafe)
	}
	if _, err := e.repo.GetTaskEnvironmentByTaskID(ctx, taskID); errors.Is(err, repoerrors.ErrTaskEnvironmentNotFound) {
		return true, nil, nil
	} else if err != nil {
		return true, nil, fmt.Errorf("load active replacement environment: %w", err)
	}
	if err := e.cleanupStaleExecutionBeforeResume(ctx, session.ID); err != nil {
		return true, nil, err
	}
	task, err := e.loadResumeTask(ctx, session)
	if err != nil {
		return true, nil, err
	}
	options := ResumeOptions{
		AllowCompletedSessionResume: session.State == models.TaskSessionStateCompleted,
		AllowBranchReplacement:      allowBranchReplacement,
	}
	executorType, err := e.requestedResumeExecutorType(ctx, task, session, true, options)
	if err != nil {
		return true, nil, err
	}
	selected, err := e.replaceFailedEnvironmentForResume(ctx, task, session, executorType)
	return true, selected, err
}

type managedClonePathResolver interface {
	ManagedCloneRelocationPaths(
		*models.Repository,
	) (root, providerSource, ownerNameSource, destination string, ok bool, err error)
}

func managedCloneRelocationProof(cloner any, repository *models.Repository, recordedPath, recordedCommonDir string) *worktree.ManagedCloneRelocationProof {
	paths, ok := cloner.(managedClonePathResolver)
	if !ok || repository == nil {
		return nil
	}
	root, source, ownerNameSource, destination, managed, err := paths.ManagedCloneRelocationPaths(repository)
	if err != nil || !managed {
		return nil
	}
	if !sameExistingPath(repository.LocalPath, destination) {
		return nil
	}
	return &worktree.ManagedCloneRelocationProof{
		ManagedRoot: root, ExpectedSourcePath: source, LegacyOwnerNameSourcePath: ownerNameSource,
		ExpectedDestinationPath: destination,
		RecordedSourcePath:      recordedPath, RecordedSourceCommonDir: recordedCommonDir,
		Identity: worktree.ManagedRepositoryIdentity{
			Provider: repository.Provider, Host: repository.ProviderHost,
			Owner: repository.ProviderOwner, Name: repository.ProviderName,
		},
	}
}

func sameExistingPath(first, second string) bool {
	if strings.TrimSpace(first) == "" || strings.TrimSpace(second) == "" {
		return false
	}
	canonicalFirst, err := filepath.EvalSymlinks(first)
	if err != nil {
		return false
	}
	canonicalSecond, err := filepath.EvalSymlinks(second)
	return err == nil && filepath.Clean(canonicalFirst) == filepath.Clean(canonicalSecond)
}

func (e *Executor) resolveEnvironmentForAdmission(
	ctx context.Context,
	taskID, environmentID string,
) (*models.TaskEnvironment, error) {
	if environmentID != "" {
		env, err := e.repo.GetTaskEnvironment(ctx, environmentID)
		if err != nil {
			return nil, fmt.Errorf("load selected task environment %q: %w", environmentID, err)
		}
		if env.IsRetired() {
			return nil, fmt.Errorf("%w: task environment is retained as inactive history", models.ErrWorkspaceReuseUnsafe)
		}
		return env, nil
	}
	if taskID == "" {
		return nil, nil
	}
	return e.repo.GetTaskEnvironmentByTaskID(ctx, taskID)
}

func releaseSelectedWorktreeRecovery(ctx context.Context, admission **worktree.RecoveryAdmission) error {
	if admission == nil || *admission == nil {
		return nil
	}
	err := (*admission).Release(ctx)
	*admission = nil
	return err
}
