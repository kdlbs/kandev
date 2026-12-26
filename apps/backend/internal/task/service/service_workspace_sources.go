package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/kandev/kandev/internal/authz"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/securityutil"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/repoclone"
	"github.com/kandev/kandev/internal/task/models"
	taskrepository "github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/worktree"
)

type WorkspaceSourceKind string

const (
	WorkspaceSourceRepository       WorkspaceSourceKind = "repository"
	WorkspaceSourceFolder           WorkspaceSourceKind = "folder"
	workspaceSourceRemoteProjection models.ExecutorType = "remote"
)

type WorkspaceSourceInput struct {
	Kind                                                                                                                              WorkspaceSourceKind
	CheckoutOptions                                                                                                                   *models.RepositoryCheckoutOptions
	RepositoryID, LocalPath, GitHubURL, RemoteURL, Provider, ProviderHost, ProviderScope, ProviderRepoID, ProviderOwner, ProviderName string
	BaseBranch, CheckoutBranch, BranchPolicyID, DisplayName, CheckoutSource, ExpectedOrigin                                           string
	PRNumber                                                                                                                          int
	FreshBranch, ConfirmDiscard                                                                                                       bool
	NewBranchName                                                                                                                     string
	ConsentedDirtyFiles                                                                                                               []string
}

type AttachWorkspaceSourcesRequest struct {
	TaskID                    string
	Sources                   []WorkspaceSourceInput
	RepositoryPlacement       WorkspaceRepositoryPlacement
	PreviewRevision           string
	ExpectedParentID          string
	ExpectedParentWorkspaceID string
}

// AttachWorkspaceSourcesResult is the authoritative post-materialization
// projection shared by HTTP and MCP callers. Every field is loaded before the
// durable commit is declared successful and task.updated is published.
type AttachWorkspaceSourcesResult struct {
	Task          *models.Task
	WorkspacePath string
	WorktreePath  string
	SessionIDs    []string
	// Changed reports whether this request made a durable mutation. Exact
	// normalized retries return the same projection without runtime side effects.
	Changed            bool
	AddedRepositoryIDs []string
}

// WorkspaceSourceMaterializationResult is returned by the runtime boundary
// after it has successfully adopted the durable source batch. Its values are
// authoritative: callers must not perform fallible hydration after this point.
type WorkspaceSourceMaterializationResult struct {
	WorkspacePath string
	WorktreePath  string
	SessionIDs    []string
}

// WorkspaceSourceMaterializer applies durable sources to the active runtime.
type WorkspaceSourceMaterializer interface {
	MaterializeWorkspaceSources(context.Context, string, *models.WorkspaceSourceBatch) (*WorkspaceSourceMaterializationResult, error)
}

// WorkspaceSourceProviderRefresher reconciles the live task-mode MCP provider
// set after a durable source attachment has been materialized. Refresh errors
// are best-effort: the source attachment remains committed and the next
// launch/resume recomputes the authoritative provider union.
type WorkspaceSourceProviderRefresher interface {
	RefreshTaskMCPProviders(context.Context, string) error
}

// WorkspaceSourceRescanner updates one live session's tracked workspace roots.
// Adoption and detach use it to add or retire a repository tracker without
// touching the agent process. Failures are best-effort: the attachment stays
// authoritative and the next observer snapshot retries.
type WorkspaceSourceRescanner interface {
	RescanWorkspaceForSession(ctx context.Context, sessionID, workDir string, sourceRoots ...[]string) error
}

// WorkspaceSourceRescanExcluder keeps detached checkouts out of discovery
// while a live session rescans its remaining roots.
type WorkspaceSourceRescanExcluder interface {
	RescanWorkspaceForSessionWithExclusions(ctx context.Context, sessionID, workDir string, sourceRoots, excludedRoots []string) error
}

// NestedWorkspaceExclusioner manages the outer checkout's Git excludes for a
// worktree nested inside it. It keeps outer status and staging from exposing
// the nested repository.
type NestedWorkspaceExclusioner interface {
	AddNestedWorkspaceExclusion(ctx context.Context, outerRoot, nestedPath string) (bool, error)
	RemoveNestedWorkspaceExclusion(ctx context.Context, outerRoot, nestedPath string) error
}

// workspaceSourceProviderRefreshTimeout bounds the best-effort live update
// after a source batch is committed. The attachment remains authoritative when
// a database or agentctl dependency does not finish within this window.
var workspaceSourceProviderRefreshTimeout = 5 * time.Second

func (s *Service) AttachWorkspaceSources(ctx context.Context, req AttachWorkspaceSourcesRequest) (*AttachWorkspaceSourcesResult, error) {
	if req.TaskID == "" || len(req.Sources) == 0 {
		return nil, fmt.Errorf("%w: task_id and at least one source are required", ErrInvalidWorkspaceSource)
	}
	// Per-user scoping: this attaches repositories and folders to the task and
	// materializes them into its workspace, so it must be owner-only. Guard
	// before taking the per-task lock. Denial surfaces as ErrTaskNotFound,
	// which the HTTP layer already maps to 404.
	workspaceID, err := s.authorizeTaskScopeWorkspace(ctx, req.TaskID, authz.ScopeWorkspaceRead)
	if err != nil {
		return nil, err
	}
	unlock := s.lockWorkspaceSources(req.TaskID)
	defer unlock()
	ctx, release, err := s.holdTaskRepositories(ctx, req.TaskID, workspaceID)
	if err != nil {
		return nil, err
	}
	defer release()
	task, err := s.tasks.GetTask(ctx, req.TaskID)
	if err != nil {
		return nil, fmt.Errorf("get task: %w", err)
	}
	if task == nil {
		return nil, fmt.Errorf("%w: %s", taskrepository.ErrTaskNotFound, req.TaskID)
	}
	if req.ExpectedParentID != "" && (task.ParentID != req.ExpectedParentID || task.WorkspaceID != req.ExpectedParentWorkspaceID) {
		return nil, fmt.Errorf("%w: %s", taskrepository.ErrTaskParentMismatch, task.ID)
	}
	if err := s.workspaceSourcesIdle(ctx, task.ID); err != nil {
		return nil, err
	}
	existing, err := s.taskRepos.ListTaskRepositories(ctx, task.ID)
	if err != nil {
		return nil, err
	}
	store := s.workspaceSourceStore()
	if store == nil {
		return nil, fmt.Errorf("%w: workspace source persistence is unavailable", ErrWorkspaceSourceMaterialize)
	}
	folders, err := store.ListTaskWorkspaceFolders(ctx, task.ID)
	if err != nil {
		return nil, err
	}
	inputs, err := s.filterExactWorkspaceSourceDuplicates(existing, folders, req.Sources)
	if err != nil {
		// Preserve the capability-first error for unsupported executors when a
		// new folder path cannot be normalized. Valid paths still reach the
		// duplicate filter first, so exact retries remain no-ops after an
		// executor change.
		if errors.Is(err, ErrInvalidWorkspaceSource) {
			if capabilityErr := s.rejectUnsupportedFolderSources(ctx, task.ID, req.Sources); capabilityErr != nil {
				return nil, capabilityErr
			}
		}
		return nil, err
	}
	if err := s.rejectUnsupportedFolderSources(ctx, task.ID, inputs); err != nil {
		return nil, err
	}
	if len(inputs) == 0 {
		if err := guardWorkspaceSourceParent(ctx, store, task, req); err != nil {
			return nil, err
		}
		return s.hydrateWorkspaceSourceResult(ctx, task, store)
	}
	batch, cleanupCreated, err := s.prepareWorkspaceSourceBatch(ctx, task, existing, folders, inputs)
	if err != nil {
		return nil, err
	}
	batch.ExpectedParentID = req.ExpectedParentID
	batch.ExpectedParentWorkspaceID = req.ExpectedParentWorkspaceID
	if len(batch.Sources) == 0 && len(batch.RepositoryUpdates) == 0 && req.RepositoryPlacement != "" {
		if err := s.validateExactWorkspaceRepositoryPlacement(ctx, task, inputs, req.RepositoryPlacement); err != nil {
			return nil, err
		}
		if err := guardWorkspaceSourceParent(ctx, store, task, req); err != nil {
			return nil, err
		}
		return s.hydrateWorkspaceSourceResult(ctx, task, store)
	}
	if err := s.applyWorkspaceRepositoryPlacement(ctx, task, batch, req.RepositoryPlacement, req.PreviewRevision); err != nil {
		cleanupCreated(context.WithoutCancel(ctx))
		return nil, err
	}
	if len(batch.Sources) == 0 && len(batch.RepositoryUpdates) == 0 {
		cleanupCreated(context.WithoutCancel(ctx))
		if err := guardWorkspaceSourceParent(ctx, store, task, req); err != nil {
			return nil, err
		}
		return s.hydrateWorkspaceSourceResult(ctx, task, store)
	}
	return s.commitWorkspaceSourceBatch(ctx, task, batch, cleanupCreated, s.materializeWorkspaceSources)
}

func guardWorkspaceSourceParent(ctx context.Context, store taskrepository.TaskWorkspaceFolderRepository, task *models.Task, req AttachWorkspaceSourcesRequest) error {
	if req.ExpectedParentID == "" {
		return nil
	}
	return store.CreateWorkspaceSourceBatch(ctx, &models.WorkspaceSourceBatch{
		TaskID:                    task.ID,
		ExpectedParentID:          req.ExpectedParentID,
		ExpectedParentWorkspaceID: req.ExpectedParentWorkspaceID,
	})
}

func (s *Service) filterExactWorkspaceSourceDuplicates(existing []*models.TaskRepository, folders []*models.TaskWorkspaceFolder, inputs []WorkspaceSourceInput) ([]WorkspaceSourceInput, error) {
	paths, names := map[string]string{}, map[string]string{}
	for _, folder := range folders {
		paths[folder.LocalPath] = folder.DisplayName
		names[folder.DisplayName] = folder.LocalPath
	}
	filtered := make([]WorkspaceSourceInput, 0, len(inputs))
	for _, input := range inputs {
		if input.Kind == WorkspaceSourceFolder {
			folder, duplicate, err := s.filterWorkspaceFolderDuplicate(input, paths, names)
			if err != nil {
				return nil, err
			}
			if !duplicate {
				filtered = append(filtered, folder)
			}
			continue
		}
		filtered = append(filtered, input)
	}
	return filtered, nil
}

func (s *Service) filterWorkspaceFolderDuplicate(input WorkspaceSourceInput, paths, names map[string]string) (WorkspaceSourceInput, bool, error) {
	path, err := s.canonicalWorkspaceFolder(input.LocalPath)
	if err != nil {
		return input, false, err
	}
	name := input.DisplayName
	if name == "" {
		name = filepath.Base(path)
	}
	if existingName, exists := paths[path]; exists {
		if existingName == name {
			return input, true, nil
		}
		return input, false, fmt.Errorf("%w: workspace folder path is already attached", ErrWorkspaceSourceConflict)
	}
	if existingPath, exists := names[name]; exists && existingPath != path {
		return input, false, fmt.Errorf("%w: workspace folder name is already attached", ErrWorkspaceSourceConflict)
	}
	paths[path], names[name] = name, path
	input.LocalPath, input.DisplayName = path, name
	return input, false, nil
}

func (s *Service) prepareWorkspaceSourceBatch(ctx context.Context, task *models.Task, existing []*models.TaskRepository, folders []*models.TaskWorkspaceFolder, inputs []WorkspaceSourceInput) (*models.WorkspaceSourceBatch, func(context.Context), error) {
	batch := &models.WorkspaceSourceBatch{TaskID: task.ID}
	created := make([]string, 0)
	cleanup := func(cleanupCtx context.Context) { s.cleanupCreatedWorkspaceRepositories(cleanupCtx, created) }
	keepCreatedRepositories := false
	defer func() {
		if !keepCreatedRepositories {
			cleanup(context.WithoutCancel(ctx))
		}
	}()
	seenPaths, seenNames := map[string]bool{}, map[string]bool{}
	for _, folder := range folders {
		seenPaths[folder.LocalPath], seenNames[folder.DisplayName] = true, true
	}
	prospective := cloneTaskRepositories(existing)
	updates, err := s.deriveLegacyWorkspaceSourceBranches(ctx, task.ID, prospective)
	if err != nil {
		return nil, nil, err
	}
	batch.RepositoryUpdates = updates
	for _, input := range inputs {
		switch input.Kind {
		case WorkspaceSourceFolder:
			folder, err := s.prepareFolderWorkspaceSource(input, seenPaths, seenNames)
			if err != nil {
				return nil, nil, err
			}
			batch.Sources = append(batch.Sources, models.WorkspaceSource{Folder: folder})
		case WorkspaceSourceRepository:
			taskRepository, createdByUs, duplicate, err := s.prepareRepositoryWorkspaceSource(ctx, task, input, prospective)
			if err != nil {
				return nil, nil, err
			}
			if duplicate {
				if createdByUs != "" {
					s.cleanupCreatedWorkspaceRepositories(context.WithoutCancel(ctx), []string{createdByUs})
				}
				continue
			}
			if createdByUs != "" {
				created = append(created, createdByUs)
			}
			prospective = append(prospective, taskRepository)
			batch.Sources = append(batch.Sources, models.WorkspaceSource{Repository: taskRepository})
		default:
			return nil, nil, fmt.Errorf("%w: unsupported workspace source kind %q", ErrInvalidWorkspaceSource, input.Kind)
		}
	}
	if err := s.rejectRuntimeNameCollisions(ctx, prospective, batch); err != nil {
		return nil, nil, err
	}
	keepCreatedRepositories = true
	return batch, cleanup, nil
}

func cloneTaskRepositories(repositories []*models.TaskRepository) []*models.TaskRepository {
	clones := make([]*models.TaskRepository, 0, len(repositories))
	for _, repository := range repositories {
		if repository == nil {
			clones = append(clones, nil)
			continue
		}
		clone := *repository
		clones = append(clones, &clone)
	}
	return clones
}

func (s *Service) deriveLegacyWorkspaceSourceBranches(ctx context.Context, taskID string, repositories []*models.TaskRepository) ([]models.WorkspaceSourceRepositoryUpdate, error) {
	executorType, err := s.workspaceSourceExecutorType(ctx, taskID)
	if err != nil || isLocalWorkspaceExecutor(executorType) {
		return nil, err
	}
	updates := make([]models.WorkspaceSourceRepositoryUpdate, 0)
	for _, taskRepository := range repositories {
		if taskRepository == nil || taskRepository.BaseBranch != "" || taskRepository.CheckoutBranch != "" {
			continue
		}
		repository, err := s.repoEntities.GetRepository(ctx, taskRepository.RepositoryID)
		if err != nil {
			return nil, classifyWorkspaceRepositoryError(err)
		}
		if repository == nil || repository.LocalPath == "" {
			continue
		}
		branch, err := s.RepositoryCurrentBranch(ctx, repository.ID)
		if err != nil || !securityutil.IsValidBranchName(branch) {
			return nil, fmt.Errorf("%w: repository %q has no safe runtime branch", ErrInvalidWorkspaceSource, repository.Name)
		}
		taskRepository.BaseBranch = branch
		updates = append(updates, models.WorkspaceSourceRepositoryUpdate{
			TaskRepositoryID: taskRepository.ID, RepositoryID: taskRepository.RepositoryID, BaseBranch: branch,
		})
	}
	return updates, nil
}

func (s *Service) prepareFolderWorkspaceSource(input WorkspaceSourceInput, seenPaths, seenNames map[string]bool) (*models.TaskWorkspaceFolder, error) {
	path, err := s.canonicalWorkspaceFolder(input.LocalPath)
	if err != nil {
		return nil, err
	}
	name := input.DisplayName
	if name == "" {
		name = filepath.Base(path)
	}
	if filepath.Base(name) != name || name == "." || name == ".." || worktree.SanitizeRepoDirName(name) != name {
		return nil, fmt.Errorf("%w: folder display_name %q is not a safe workspace entry", ErrInvalidWorkspaceSource, name)
	}
	if seenPaths[path] || seenNames[name] {
		return nil, fmt.Errorf("%w: workspace folder %q is already attached", ErrWorkspaceSourceConflict, name)
	}
	seenPaths[path], seenNames[name] = true, true
	return &models.TaskWorkspaceFolder{LocalPath: path, DisplayName: name}, nil
}

func (s *Service) prepareRepositoryWorkspaceSource(ctx context.Context, task *models.Task, input WorkspaceSourceInput, existing []*models.TaskRepository) (*models.TaskRepository, string, bool, error) {
	if err := s.validateRepositoryWorkspaceSourceInput(ctx, task, input); err != nil {
		return nil, "", false, err
	}
	id, base, createdID, err := s.resolveRepositoryWorkspaceSource(ctx, task, input)
	if err != nil {
		return nil, createdID, false, err
	}
	repo, base, err := s.resolveWorkspaceSourceBaseBranch(ctx, task, id, base)
	if err != nil {
		return nil, createdID, false, err
	}
	if err := validateWorkspaceSourceBranches(base, input.CheckoutBranch); err != nil {
		return nil, createdID, false, err
	}
	if input.LocalPath != "" {
		if err := s.requireCloneableLocalRepository(ctx, task.ID, repo); err != nil {
			return nil, createdID, false, err
		}
	}
	if hasExactWorkspaceSourceRepository(existing, id, base, input.CheckoutBranch) {
		return nil, createdID, true, nil
	}
	checkout := input.CheckoutBranch
	if _, duplicate := scanForBranchAddDuplicate(existing, id, base, checkout, repo); duplicate != nil {
		return nil, createdID, false, fmt.Errorf("%w: %v", ErrWorkspaceSourceConflict, duplicate)
	}
	metadata, err := buildTaskRepositoryMetadata(TaskRepositoryInput{
		CheckoutOptions: input.CheckoutOptions,
		CheckoutSource:  input.CheckoutSource,
		ExpectedOrigin:  input.ExpectedOrigin,
		PRNumber:        input.PRNumber,
	})
	if err != nil {
		return nil, createdID, false, err
	}
	selectionSource := models.BaseBranchSelectionSourceExplicit
	if strings.TrimSpace(input.BaseBranch) == "" {
		selectionSource = models.BaseBranchSelectionSourceRepositoryDefault
	}
	if err := models.PutBaseBranchSelection(metadata, &models.BaseBranchSelection{
		Version: models.BaseBranchSelectionVersion,
		Branch:  base,
		Source:  selectionSource,
	}); err != nil {
		return nil, createdID, false, err
	}
	return &models.TaskRepository{RepositoryID: id, BaseBranch: base, CheckoutBranch: checkout, Metadata: metadata}, createdID, false, nil
}

func hasExactWorkspaceSourceRepository(existing []*models.TaskRepository, repositoryID, baseBranch, checkoutBranch string) bool {
	for _, repository := range existing {
		if repository != nil && repository.RepositoryID == repositoryID && repository.BaseBranch == baseBranch && repository.CheckoutBranch == checkoutBranch {
			return true
		}
	}
	return false
}

func (s *Service) validateRepositoryWorkspaceSourceInput(ctx context.Context, task *models.Task, input WorkspaceSourceInput) error {
	if repositoryLocatorCount(input) != 1 {
		return fmt.Errorf("%w: repository source requires exactly one locator", ErrInvalidWorkspaceSource)
	}
	if input.CheckoutSource != "" && input.CheckoutSource != checkoutSourceRemoteOrigin {
		return fmt.Errorf("%w: unsupported checkout_source %q", ErrInvalidWorkspaceSource, input.CheckoutSource)
	}
	if input.CheckoutSource == "" && input.ExpectedOrigin != "" {
		return fmt.Errorf("%w: expected_origin requires checkout_source", ErrInvalidWorkspaceSource)
	}
	if input.CheckoutSource == checkoutSourceRemoteOrigin {
		if input.GitHubURL != "" || input.RemoteURL != "" || input.Provider != "" || input.ProviderHost != "" ||
			input.ProviderScope != "" || input.ProviderRepoID != "" || input.ProviderOwner != "" || input.ProviderName != "" {
			return fmt.Errorf("%w: remote_origin cannot include a client-supplied remote descriptor", ErrInvalidWorkspaceSource)
		}
		if strings.TrimSpace(input.ExpectedOrigin) == "" {
			return fmt.Errorf("%w: remote_origin requires expected_origin", ErrInvalidWorkspaceSource)
		}
	}
	// base_branch may be omitted when the resolved repository has a default
	// branch. Validate a supplied value here and the effective value after
	// resolution in prepareRepositoryWorkspaceSource.
	if input.BaseBranch != "" && !securityutil.IsValidBranchName(input.BaseBranch) {
		return fmt.Errorf("%w: base_branch %q is not a safe git branch", ErrInvalidWorkspaceSource, input.BaseBranch)
	}
	if input.CheckoutBranch != "" && !securityutil.IsValidBranchName(input.CheckoutBranch) {
		return fmt.Errorf("%w: checkout_branch %q is not a safe git branch", ErrInvalidWorkspaceSource, input.CheckoutBranch)
	}
	if input.RepositoryID == "" {
		return nil
	}
	if _, err := s.resolveBranchRepo(ctx, task, input.RepositoryID); err != nil {
		return classifyWorkspaceRepositoryError(err)
	}
	return nil
}

func (s *Service) resolveRepositoryWorkspaceSource(ctx context.Context, task *models.Task, input WorkspaceSourceInput) (string, string, string, error) {
	repositoryInput := TaskRepositoryInput{
		RepositoryID: input.RepositoryID, LocalPath: input.LocalPath, GitHubURL: input.GitHubURL,
		RemoteURL: input.RemoteURL, Provider: input.Provider, ProviderHost: input.ProviderHost,
		ProviderScope: input.ProviderScope, ProviderRepoID: input.ProviderRepoID,
		ProviderOwner: input.ProviderOwner, ProviderName: input.ProviderName,
		BaseBranch: input.BaseBranch, CheckoutBranch: input.CheckoutBranch,
		CheckoutSource: input.CheckoutSource, ExpectedOrigin: input.ExpectedOrigin,
		ResolveProviderDefaults: true,
	}
	var err error
	if input.CheckoutSource != "" {
		repositoryInput, err = s.resolveRemoteOriginInput(ctx, task.WorkspaceID, repositoryInput)
		if err != nil {
			return "", "", "", err
		}
	}
	id, base, created, err := s.ResolveRepositoryRef(ctx, task.WorkspaceID, repositoryInput)
	if err != nil {
		return "", "", "", classifyWorkspaceRepositoryError(err)
	}
	createdID := ""
	if created {
		createdID = id
	}
	if base == "" {
		base = repositoryInput.BaseBranch
	}
	return id, base, createdID, nil
}

func (s *Service) resolveWorkspaceSourceBaseBranch(ctx context.Context, task *models.Task, repositoryID, base string) (*models.Repository, string, error) {
	repo, err := s.resolveBranchRepo(ctx, task, repositoryID)
	if err != nil {
		return nil, "", classifyWorkspaceRepositoryError(err)
	}
	if base == "" && repo.LocalPath != "" {
		base, err = s.RepositoryCurrentBranch(ctx, repo.ID)
		if err != nil {
			return nil, "", fmt.Errorf("%w: resolve local repository branch: %v", ErrInvalidWorkspaceSource, err)
		}
	}
	if base == "" {
		base = repo.DefaultBranch
	}
	if base == "" {
		return nil, "", fmt.Errorf("%w: repository source requires base_branch", ErrInvalidWorkspaceSource)
	}
	return repo, base, nil
}

func validateWorkspaceSourceBranches(baseBranch, checkoutBranch string) error {
	if !securityutil.IsValidBranchName(baseBranch) {
		return fmt.Errorf("%w: base_branch %q is not a safe git branch", ErrInvalidWorkspaceSource, baseBranch)
	}
	if checkoutBranch != "" && !securityutil.IsValidBranchName(checkoutBranch) {
		return fmt.Errorf("%w: checkout_branch %q is not a safe git branch", ErrInvalidWorkspaceSource, checkoutBranch)
	}
	return nil
}

func validateTaskRepositoryBranches(repositories []TaskRepositoryInput) error {
	for _, repository := range repositories {
		if repository.BaseBranch != "" && !securityutil.IsValidBranchName(repository.BaseBranch) {
			return fmt.Errorf("base_branch %q is not a safe git branch", repository.BaseBranch)
		}
		if repository.CheckoutBranch != "" && !securityutil.IsValidBranchName(repository.CheckoutBranch) {
			return fmt.Errorf("checkout_branch %q is not a safe git branch", repository.CheckoutBranch)
		}
	}
	return nil
}

func (s *Service) requireCloneableLocalRepository(ctx context.Context, taskID string, repository *models.Repository) error {
	executorType, err := s.workspaceSourceExecutorType(ctx, taskID)
	if err != nil || executorType == "" || isLocalWorkspaceExecutor(executorType) || executorType == string(models.ExecutorTypeWorktree) {
		return err
	}
	if !hasCloneableWorkspaceRepositoryLocator(repository) {
		return fmt.Errorf("%w: local repository has no safe cloneable origin", ErrUnsupportedWorkspaceSource)
	}
	return nil
}

func hasCloneableWorkspaceRepositoryLocator(repository *models.Repository) bool {
	if repository == nil {
		return false
	}
	locator := strings.TrimSpace(repository.RemoteURL)
	if locator == "" && repository.ProviderOwner != "" && repository.ProviderName != "" {
		locator, _ = repoclone.CloneURLWithHost(repository.Provider, repository.ProviderHost, repository.ProviderOwner, repository.ProviderName, repoclone.ProtocolHTTPS)
	}
	if locator == "" || strings.HasPrefix(locator, "/") || strings.HasPrefix(locator, "file:") {
		return false
	}
	if strings.HasPrefix(locator, "git@") {
		return true
	}
	parsed, err := url.Parse(locator)
	return err == nil && parsed.Host != "" && (parsed.Scheme == protocolHTTPS || parsed.Scheme == protocolHTTP || parsed.Scheme == repoclone.ProtocolSSH || parsed.Scheme == "git")
}

func classifyWorkspaceRepositoryError(err error) error {
	if errors.Is(err, taskrepository.ErrRepositoryNotFound) {
		return fmt.Errorf("repository source: %w", err)
	}
	return fmt.Errorf("%w: %v", ErrInvalidWorkspaceSource, err)
}

func (s *Service) rejectRuntimeNameCollisions(ctx context.Context, repositories []*models.TaskRepository, batch *models.WorkspaceSourceBatch) error {
	executorType, err := s.workspaceSourceExecutorType(ctx, batch.TaskID)
	if err != nil {
		return err
	}
	names := make(map[string]bool, len(repositories))
	for _, taskRepository := range repositories {
		repo, err := s.repoEntities.GetRepository(ctx, taskRepository.RepositoryID)
		if err != nil {
			return classifyWorkspaceRepositoryError(err)
		}
		if repo == nil || repo.WorkspaceID == "" {
			return fmt.Errorf("%w: repository %q", taskrepository.ErrRepositoryNotFound, taskRepository.RepositoryID)
		}
		name, err := WorkspaceSourceRuntimeEntryName(executorType, repo, taskRepository)
		if err != nil {
			return err
		}
		if names[name] {
			return fmt.Errorf("%w: workspace runtime name %q collides", ErrWorkspaceSourceConflict, name)
		}
		names[name] = true
	}
	for _, source := range batch.Sources {
		if source.Folder == nil {
			continue
		}
		if _, exists := names[source.Folder.DisplayName]; exists {
			return fmt.Errorf("%w: folder %q collides with repository runtime name", ErrWorkspaceSourceConflict, source.Folder.DisplayName)
		}
		names[source.Folder.DisplayName] = true
	}
	return nil
}

// WorkspaceSourceRuntimeEntryName derives the owned workspace entry name used
// by both service collision checks and runtime materialization. Local runtimes
// link repositories under bare repository names; branch-capable runtimes use
// the repository and effective ref so independent checkouts cannot collide.
func WorkspaceSourceRuntimeEntryName(executorType string, repository *models.Repository, taskRepository *models.TaskRepository) (string, error) {
	if repository == nil || taskRepository == nil {
		return "", fmt.Errorf("%w: missing repository runtime source", ErrInvalidWorkspaceSource)
	}
	name := worktree.SanitizeRepoDirName(repository.Name)
	if name == "" {
		return "", fmt.Errorf("%w: repository %q has unsafe runtime name", ErrInvalidWorkspaceSource, repository.Name)
	}
	if isLocalWorkspaceExecutor(executorType) {
		if taskRepository.CheckoutBranch != "" {
			return "", fmt.Errorf("%w: checkout_branch is unsupported by local executor", ErrInvalidWorkspaceSource)
		}
		return name, nil
	}
	if !supportsBranchedWorkspaceSources(executorType) {
		return "", fmt.Errorf("%w: executor %q cannot materialize repository sources", ErrUnsupportedWorkspaceSource, executorType)
	}
	branch := worktree.SanitizeBranchSlug(taskRepository.CheckoutBranch)
	if branch == "" {
		branch = worktree.SanitizeBranchSlug(taskRepository.BaseBranch)
	}
	if branch == "" {
		return "", fmt.Errorf("%w: repository %q has no safe runtime branch", ErrInvalidWorkspaceSource, repository.Name)
	}
	return name + "-" + branch, nil
}

func isLocalWorkspaceExecutor(executorType string) bool {
	return executorType == string(models.ExecutorTypeLocal) || executorType == "local_pc"
}

func supportsBranchedWorkspaceSources(executorType string) bool {
	t := models.ExecutorType(executorType)
	// "remote" is the backend materializer's explicit executor-agnostic
	// projection mode. Unknown persisted executor types still fail closed.
	return t == "" || t == workspaceSourceRemoteProjection || t == models.ExecutorTypeWorktree || models.IsRemoteExecutorType(t)
}

func (s *Service) workspaceSourceExecutorType(ctx context.Context, taskID string) (string, error) {
	if s.taskEnvironments == nil {
		return "", nil
	}
	environment, err := s.taskEnvironments.GetTaskEnvironmentByTaskID(ctx, taskID)
	if errors.Is(err, sql.ErrNoRows) || environment == nil {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return environment.ExecutorType, nil
}

// commitWorkspaceSourceBatch persists and materializes a batch. Its caller holds
// the task from before it prepared the batch.
func (s *Service) commitWorkspaceSourceBatch(ctx context.Context, task *models.Task, batch *models.WorkspaceSourceBatch, cleanupCreated func(context.Context), materialize func(context.Context, string, *models.WorkspaceSourceBatch) (*WorkspaceSourceMaterializationResult, error)) (*AttachWorkspaceSourcesResult, error) {
	store := s.workspaceSourceStore()
	if store == nil {
		return nil, fmt.Errorf("%w: workspace source persistence is unavailable", ErrWorkspaceSourceMaterialize)
	}
	if err := store.CreateWorkspaceSourceBatch(ctx, batch); err != nil {
		cleanupCreated(context.WithoutCancel(ctx))
		return nil, err
	}
	succeeded := false
	defer func() {
		if !succeeded {
			s.compensateWorkspaceSources(ctx, batch, nil)
			cleanupCreated(context.WithoutCancel(ctx))
		}
	}()
	result, err := s.hydrateWorkspaceSourceResult(ctx, task, store)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("workspace source request canceled: %w", err)
	}
	var materialized *WorkspaceSourceMaterializationResult
	if materialize != nil {
		var err error
		materialized, err = materialize(ctx, task.ID, batch)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrWorkspaceSourceMaterialize, err)
		}
		if s.workspaceSourceMaterializer != nil && materialized == nil {
			return nil, fmt.Errorf("%w: empty materialization result", ErrWorkspaceSourceMaterialize)
		}
	}
	if materialized != nil {
		result.WorkspacePath = materialized.WorkspacePath
		result.WorktreePath = materialized.WorktreePath
		result.SessionIDs = materialized.SessionIDs
	}
	if s.workspaceSourceProviderRefresher != nil {
		if err := s.refreshWorkspaceSourceProviders(ctx, task.ID); err != nil {
			s.logger.Warn("workspace source committed but live MCP provider refresh failed",
				zap.String("task_id", task.ID), zap.Error(err))
		}
	}
	s.publishTaskEvent(context.WithoutCancel(ctx), events.TaskUpdated, result.Task, nil)
	if materialized != nil {
		s.PublishWorkspaceSourcesAdopted(context.WithoutCancel(ctx), task.ID, result.WorkspacePath, result.SessionIDs)
	}
	succeeded = true
	result.Changed = true
	result.AddedRepositoryIDs = addedWorkspaceSourceRepositoryIDs(batch)
	return result, nil
}

func addedWorkspaceSourceRepositoryIDs(batch *models.WorkspaceSourceBatch) []string {
	if batch == nil {
		return nil
	}
	ids := make([]string, 0, len(batch.Sources))
	for _, source := range batch.Sources {
		if source.Repository != nil && source.Repository.RepositoryID != "" {
			ids = append(ids, source.Repository.RepositoryID)
		}
	}
	return ids
}

func (s *Service) refreshWorkspaceSourceProviders(ctx context.Context, taskID string) error {
	refreshCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), workspaceSourceProviderRefreshTimeout)
	defer cancel()
	return s.workspaceSourceProviderRefresher.RefreshTaskMCPProviders(refreshCtx, taskID)
}

func (s *Service) hydrateWorkspaceSourceResult(ctx context.Context, task *models.Task, store taskrepository.TaskWorkspaceFolderRepository) (*AttachWorkspaceSourcesResult, error) {
	projected := *task
	var err error
	if projected.Repositories, err = s.taskRepos.ListTaskRepositories(ctx, task.ID); err != nil {
		return nil, fmt.Errorf("hydrate repositories: %w", err)
	}
	if projected.WorkspaceFolders, err = store.ListTaskWorkspaceFolders(ctx, task.ID); err != nil {
		return nil, fmt.Errorf("hydrate workspace folders: %w", err)
	}
	result := &AttachWorkspaceSourcesResult{Task: &projected, SessionIDs: []string{}}
	if s.taskEnvironments != nil {
		env, err := s.taskEnvironments.GetTaskEnvironmentByTaskID(ctx, task.ID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("hydrate task environment: %w", err)
		}
		if env != nil {
			result.WorkspacePath = env.WorkspacePath
		}
	}
	sessions, err := s.sessions.ListTaskSessions(ctx, task.ID)
	if err != nil {
		return nil, fmt.Errorf("hydrate task sessions: %w", err)
	}
	result.SessionIDs = make([]string, 0, len(sessions))
	for _, session := range sessions {
		result.SessionIDs = append(result.SessionIDs, session.ID)
	}
	return result, nil
}

func (s *Service) materializeWorkspaceSources(ctx context.Context, taskID string, batch *models.WorkspaceSourceBatch) (*WorkspaceSourceMaterializationResult, error) {
	if s.workspaceSourceMaterializer == nil {
		return nil, nil
	}
	return s.workspaceSourceMaterializer.MaterializeWorkspaceSources(ctx, taskID, batch)
}

func repositoryLocatorCount(in WorkspaceSourceInput) int {
	n := 0
	if in.RepositoryID != "" {
		n++
	}
	if in.LocalPath != "" {
		n++
	}
	if in.GitHubURL != "" || in.RemoteURL != "" {
		n++
	}
	return n
}

func canonicalFolder(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("folder source requires local_path")
	}
	p, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	p, err = filepath.EvalSymlinks(p)
	if err != nil {
		return "", err
	}
	// codeql[go/path-injection] Explicit local-folder selection resolves to a canonical directory for the trusted local-user model; remote executors are rejected before this path is reached.
	info, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("folder source %q is not a directory", p)
	}
	return p, nil
}

func (s *Service) canonicalWorkspaceFolder(path string) (string, error) {
	canonical, err := canonicalFolder(path)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidWorkspaceSource, err)
	}
	if isManagedTaskWorktreePath(canonical, s.discoveryConfig.TaskWorktreeRoots) {
		return "", ErrWorkspaceFolderManagedTaskRoot
	}
	return canonical, nil
}

func isManagedTaskWorktreePath(path string, roots []string) bool {
	if isKandevTaskWorktreePath(path, roots) {
		return true
	}
	canonicalPath := normalizeTaskWorktreePath(path)
	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		absoluteRoot, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		canonicalRoot, err := filepath.EvalSymlinks(absoluteRoot)
		if err == nil && pathAtOrInsideRoot(canonicalPath, normalizeTaskWorktreePath(canonicalRoot)) {
			return true
		}
	}
	return false
}

func (s *Service) workspaceSourcesIdle(ctx context.Context, taskID string) error {
	sessions, err := s.sessions.ListTaskSessions(ctx, taskID)
	if err != nil {
		return err
	}
	for _, session := range sessions {
		turn, err := s.turns.GetActiveTurnBySessionID(ctx, session.ID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if turn != nil {
			return fmt.Errorf("%w: task has an active turn", ErrWorkspaceSourceActive)
		}
	}
	return nil
}

func (s *Service) rejectUnsupportedFolderSources(ctx context.Context, taskID string, sources []WorkspaceSourceInput) error {
	for _, source := range sources {
		if source.Kind == WorkspaceSourceFolder {
			return s.requireFolderSourceExecutor(ctx, taskID)
		}
	}
	return nil
}

func (s *Service) requireFolderSourceExecutor(ctx context.Context, taskID string) error {
	if s.taskEnvironments == nil {
		return nil
	}
	env, err := s.taskEnvironments.GetTaskEnvironmentByTaskID(ctx, taskID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if env == nil || env.ExecutorType == "" || env.ExecutorType == string(models.ExecutorTypeLocal) || env.ExecutorType == "local_pc" || env.ExecutorType == string(models.ExecutorTypeWorktree) {
		return nil
	}
	return fmt.Errorf("%w: folder sources are not supported by executor %q", ErrUnsupportedWorkspaceSource, env.ExecutorType)
}

func (s *Service) compensateWorkspaceSources(ctx context.Context, batch *models.WorkspaceSourceBatch, created []string) {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if store := s.workspaceSourceStore(); store != nil {
		_ = store.CompensateWorkspaceSourceBatch(cleanupCtx, batch)
	}
	s.cleanupCreatedWorkspaceRepositories(cleanupCtx, created)
}

// workspaceSourceStore keeps the shared commit path compatible with service
// tests and older construction sites that supplied the SQLite repository only
// through TaskRepos before folder attachments existed.
func (s *Service) workspaceSourceStore() taskrepository.TaskWorkspaceFolderRepository {
	if s.workspaceFolders != nil {
		return s.workspaceFolders
	}
	store, _ := s.taskRepos.(taskrepository.TaskWorkspaceFolderRepository)
	return store
}

func (s *Service) cleanupCreatedWorkspaceRepositories(ctx context.Context, ids []string) {
	if s.repositoryCleanup == nil {
		return
	}
	for _, id := range ids {
		repository, err := s.repoEntities.GetRepository(ctx, id)
		if err != nil {
			continue
		}
		deleted, err := s.repositoryCleanup.DeleteRepositoryIfUnreferenced(ctx, id)
		if err != nil || !deleted {
			continue
		}
		s.publishRepositoryEvent(ctx, events.RepositoryDeleted, repository)
	}
}

func (s *Service) lockWorkspaceSources(taskID string) func() {
	s.workspaceSourceLocksMu.Lock()
	if s.workspaceSourceLocks == nil {
		s.workspaceSourceLocks = map[string]*sync.Mutex{}
	}
	lock := s.workspaceSourceLocks[taskID]
	if lock == nil {
		lock = &sync.Mutex{}
		s.workspaceSourceLocks[taskID] = lock
	}
	s.workspaceSourceLocksMu.Unlock()
	lock.Lock()
	return lock.Unlock
}
