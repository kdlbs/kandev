package service

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/worktree"
)

const taskDeleteScopeFolderLimit = 10
const taskDeleteScopeLocationHost = "host"

// TaskDeletePreflightScope summarizes database-owned workspace sources for a
// delete selection. Folder paths are display data; cleanup never acts on them.
type TaskDeletePreflightScope struct {
	FolderOnlyHost             bool                     `json:"folder_only_host"`
	Folders                    []TaskDeleteScopeFolder  `json:"folders"`
	FolderCount                int                      `json:"folder_count"`
	FolderTaskCount            int                      `json:"folder_task_count"`
	WorktreeRemovedFolders     []TaskDeleteScopeFolder  `json:"worktree_removed_folders"`
	WorktreeRemovedFolderCount int                      `json:"worktree_removed_folder_count"`
	Locations                  []string                 `json:"locations"`
	CleanupExecutorCounts      map[string]int           `json:"cleanup_executor_counts"`
	Task                       *TaskDeletePreflightTask `json:"task"`
}

type TaskDeleteScopeFolder struct {
	DisplayName string `json:"display_name"`
	LocalPath   string `json:"local_path"`
}

type TaskDeletePreflightTask struct {
	ExecutorType               string                      `json:"executor_type"`
	ExecutorName               string                      `json:"executor_name"`
	Location                   string                      `json:"location"`
	Repositories               []TaskDeleteScopeRepository `json:"repositories"`
	Folders                    []TaskDeleteScopeFolder     `json:"folders"`
	FolderCount                int                         `json:"folder_count"`
	WorktreeRemovedFolders     []TaskDeleteScopeFolder     `json:"worktree_removed_folders"`
	WorktreeRemovedFolderCount int                         `json:"worktree_removed_folder_count"`
}

type TaskDeleteScopeRepository struct {
	Name   string `json:"name,omitempty"`
	Branch string `json:"branch,omitempty"`
}

type taskDeleteScopeExecutor struct {
	typ  string
	name string
}

type taskDeleteScopeProfileResult struct {
	profile *models.ExecutorProfile
	err     error
}

type taskDeleteScopeExecutorResult struct {
	executor *models.Executor
	err      error
}

type taskDeleteScopeLookupCache struct {
	profiles  map[string]taskDeleteScopeProfileResult
	executors map[string]taskDeleteScopeExecutorResult
}

func (c *taskDeleteScopeLookupCache) executorProfile(
	ctx context.Context,
	repository taskrepo.ExecutorRepository,
	profileID string,
) (*models.ExecutorProfile, error) {
	if result, exists := c.profiles[profileID]; exists {
		return result.profile, result.err
	}
	profile, err := repository.GetExecutorProfile(ctx, profileID)
	c.profiles[profileID] = taskDeleteScopeProfileResult{profile: profile, err: err}
	return profile, err
}

func (c *taskDeleteScopeLookupCache) executor(
	ctx context.Context,
	repository taskrepo.ExecutorRepository,
	executorID string,
) (*models.Executor, error) {
	if result, exists := c.executors[executorID]; exists {
		return result.executor, result.err
	}
	executor, err := repository.GetExecutor(ctx, executorID)
	c.executors[executorID] = taskDeleteScopeExecutorResult{executor: executor, err: err}
	return executor, err
}

type taskDeleteScopeInventory struct {
	tasks                []*models.Task
	tasksByID            map[string]*models.Task
	repositoriesByTaskID map[string][]*models.TaskRepository
	foldersByTaskID      map[string][]*models.TaskWorkspaceFolder
	worktreesByTaskID    map[string][]*worktree.Worktree
}

func (s *Service) buildTaskDeletePreflightScope(
	ctx context.Context,
	roots, targetIDs []string,
) (TaskDeletePreflightScope, taskDeleteScopeInventory, error) {
	scope := TaskDeletePreflightScope{
		Folders:                make([]TaskDeleteScopeFolder, 0),
		WorktreeRemovedFolders: make([]TaskDeleteScopeFolder, 0),
		Locations:              make([]string, 0),
		CleanupExecutorCounts:  make(map[string]int),
		FolderOnlyHost:         len(targetIDs) > 0,
	}
	inventory, err := s.loadTaskDeleteScopeInventory(ctx, targetIDs)
	if err != nil {
		return TaskDeletePreflightScope{}, taskDeleteScopeInventory{}, err
	}
	executorsByTaskID, err := s.aggregateTaskDeleteScope(ctx, &scope, inventory)
	if err != nil {
		return TaskDeletePreflightScope{}, taskDeleteScopeInventory{}, err
	}
	if err := s.fillTaskDeleteScopeRoot(ctx, roots, inventory, executorsByTaskID, &scope); err != nil {
		return TaskDeletePreflightScope{}, taskDeleteScopeInventory{}, err
	}
	return scope, inventory, nil
}

func (s *Service) loadTaskDeleteScopeInventory(
	ctx context.Context,
	targetIDs []string,
) (taskDeleteScopeInventory, error) {
	tasks, err := s.tasks.GetTasksByIDs(ctx, targetIDs)
	if err != nil {
		return taskDeleteScopeInventory{}, taskDeleteScopeReadError("load tasks", err)
	}
	tasksByID := make(map[string]*models.Task, len(tasks))
	for _, task := range tasks {
		if task != nil {
			tasksByID[task.ID] = task
		}
	}
	orderedTasks := make([]*models.Task, 0, len(targetIDs))
	for _, taskID := range targetIDs {
		task := tasksByID[taskID]
		if task == nil {
			return taskDeleteScopeInventory{}, taskDeleteScopeReadError(
				"load task "+taskID, errors.New("task disappeared while building scope"),
			)
		}
		orderedTasks = append(orderedTasks, task)
	}
	if s.taskRepos == nil {
		return taskDeleteScopeInventory{}, taskDeleteScopeReadError("load repository attachments", errors.New("task repository is not configured"))
	}
	if s.workspaceFolders == nil {
		return taskDeleteScopeInventory{}, taskDeleteScopeReadError("load folder attachments", errors.New("workspace folder repository is not configured"))
	}
	repositoriesByTask, err := s.taskRepos.ListTaskRepositoriesByTaskIDs(ctx, targetIDs)
	if err != nil {
		return taskDeleteScopeInventory{}, taskDeleteScopeReadError("load repository attachments", err)
	}
	foldersByTask, err := s.workspaceFolders.ListTaskWorkspaceFoldersByTaskIDs(ctx, targetIDs)
	if err != nil {
		return taskDeleteScopeInventory{}, taskDeleteScopeReadError("load folder attachments", err)
	}
	provider, ok := s.worktreeCleanup.(WorktreeProvider)
	if !ok {
		return taskDeleteScopeInventory{}, taskDeleteScopeReadError(
			"load cleanup worktrees", errors.New("worktree inventory is not configured"),
		)
	}
	worktreesByTaskID := make(map[string][]*worktree.Worktree, len(targetIDs))
	for _, taskID := range targetIDs {
		worktrees, err := provider.GetAllByTaskID(ctx, taskID)
		if err != nil {
			return taskDeleteScopeInventory{}, taskDeleteScopeReadError(
				"load cleanup worktrees for task "+taskID, err,
			)
		}
		worktreesByTaskID[taskID] = worktrees
	}
	return taskDeleteScopeInventory{
		tasks: orderedTasks, tasksByID: tasksByID,
		repositoriesByTaskID: repositoriesByTask, foldersByTaskID: foldersByTask,
		worktreesByTaskID: worktreesByTaskID,
	}, nil
}

func (s *Service) aggregateTaskDeleteScope(
	ctx context.Context,
	scope *TaskDeletePreflightScope,
	inventory taskDeleteScopeInventory,
) (map[string]taskDeleteScopeExecutor, error) {
	locations := make(map[string]struct{})
	seenPaths := make(map[string]struct{})
	seenWorktreeRemovedPaths := make(map[string]struct{})
	executorsByTaskID := make(map[string]taskDeleteScopeExecutor, len(inventory.tasks))
	lookupCache := taskDeleteScopeLookupCache{
		profiles:  make(map[string]taskDeleteScopeProfileResult),
		executors: make(map[string]taskDeleteScopeExecutorResult),
	}
	for _, task := range inventory.tasks {
		executor, executorErr := s.taskDeleteScopeExecutor(ctx, task, &lookupCache)
		if executorErr != nil {
			return nil, executorErr
		}
		executorsByTaskID[task.ID] = executor
		location := taskDeleteExecutorLocation(executor.typ)
		if location != "" {
			locations[location] = struct{}{}
		}
		folders := inventory.foldersByTaskID[task.ID]
		worktrees := inventory.worktreesByTaskID[task.ID]
		taskRepos := inventory.repositoriesByTaskID[task.ID]
		workspaceMode := taskDeleteScopeWorkspaceMode(task)
		inheritsParent := workspaceMode == models.WorkspaceModeInheritParent
		survivingFolderCount := 0
		for _, folder := range folders {
			if taskDeleteScopeFolderRemovedWithWorktree(folder, worktrees) {
				appendTaskDeleteScopeFolder(&scope.WorktreeRemovedFolders, seenWorktreeRemovedPaths, folder)
				continue
			}
			appendTaskDeleteScopeFolder(&scope.Folders, seenPaths, folder)
			survivingFolderCount++
		}
		if survivingFolderCount > 0 {
			scope.FolderTaskCount++
		}
		hasRepository := len(taskRepos) > 0 || len(worktrees) > 0
		folderOnlyHostTask := isTaskDeleteScopeFolderOnlyHost(location, survivingFolderCount, hasRepository, inheritsParent)
		scope.FolderOnlyHost = scope.FolderOnlyHost && folderOnlyHostTask
		if !inheritsParent && !folderOnlyHostTask && executor.typ != "" {
			scope.CleanupExecutorCounts[executor.typ]++
		}
	}
	scope.FolderCount = len(seenPaths)
	scope.WorktreeRemovedFolderCount = len(seenWorktreeRemovedPaths)
	for location := range locations {
		scope.Locations = append(scope.Locations, location)
	}
	sort.Strings(scope.Locations)
	return executorsByTaskID, nil
}

func isTaskDeleteScopeFolderOnlyHost(location string, folderCount int, hasRepository, inheritsParent bool) bool {
	return location == taskDeleteScopeLocationHost && folderCount > 0 && !hasRepository && !inheritsParent
}

func (s *Service) fillTaskDeleteScopeRoot(
	ctx context.Context,
	roots []string,
	inventory taskDeleteScopeInventory,
	executorsByTaskID map[string]taskDeleteScopeExecutor,
	scope *TaskDeletePreflightScope,
) error {
	if len(roots) != 1 {
		return nil
	}
	rootTask := inventory.tasksByID[roots[0]]
	if rootTask == nil {
		return nil
	}
	rootExecutor := executorsByTaskID[rootTask.ID]
	scope.Task = &TaskDeletePreflightTask{
		ExecutorType:           rootExecutor.typ,
		ExecutorName:           rootExecutor.name,
		Location:               taskDeleteExecutorLocation(rootExecutor.typ),
		Repositories:           make([]TaskDeleteScopeRepository, 0),
		Folders:                make([]TaskDeleteScopeFolder, 0),
		WorktreeRemovedFolders: make([]TaskDeleteScopeFolder, 0),
	}
	if err := s.fillTaskDeleteScopeRepositories(ctx, rootTask, inventory.repositoriesByTaskID[rootTask.ID], scope.Task); err != nil {
		return err
	}
	rootSeenPaths := make(map[string]struct{})
	rootSeenWorktreeRemovedPaths := make(map[string]struct{})
	for _, folder := range inventory.foldersByTaskID[rootTask.ID] {
		if taskDeleteScopeFolderRemovedWithWorktree(folder, inventory.worktreesByTaskID[rootTask.ID]) {
			appendTaskDeleteScopeFolder(&scope.Task.WorktreeRemovedFolders, rootSeenWorktreeRemovedPaths, folder)
			continue
		}
		appendTaskDeleteScopeFolder(&scope.Task.Folders, rootSeenPaths, folder)
	}
	scope.Task.FolderCount = len(rootSeenPaths)
	scope.Task.WorktreeRemovedFolderCount = len(rootSeenWorktreeRemovedPaths)
	return nil
}

func taskDeleteScopeFolderRemovedWithWorktree(folder *models.TaskWorkspaceFolder, worktrees []*worktree.Worktree) bool {
	if folder == nil {
		return false
	}
	folderPath := taskDeleteScopeCanonicalPath(folder.LocalPath)
	if folderPath == "." || folderPath == "" {
		return false
	}
	for _, item := range worktrees {
		if item == nil {
			continue
		}
		worktreePath := taskDeleteScopeCanonicalPath(item.Path)
		if worktreePath == "." || worktreePath == "" {
			continue
		}
		relative, err := filepath.Rel(worktreePath, folderPath)
		if err != nil {
			continue
		}
		if relative == "." || (relative != ".." && !filepath.IsAbs(relative) && !strings.HasPrefix(relative, ".."+string(filepath.Separator))) {
			return true
		}
	}
	return false
}

func taskDeleteScopeCanonicalPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		path = resolved
	}
	return filepath.Clean(path)
}

func (s *Service) taskDeleteScopeExecutor(
	ctx context.Context,
	task *models.Task,
	lookupCache *taskDeleteScopeLookupCache,
) (taskDeleteScopeExecutor, error) {
	resolved, executorID, profileID, err := s.taskDeleteScopeEnvironmentExecutor(ctx, task)
	if err != nil {
		return taskDeleteScopeExecutor{}, err
	}
	return s.resolveTaskDeleteScopeExecutor(ctx, task, resolved, executorID, profileID, lookupCache)
}

func (s *Service) taskDeleteScopeEnvironmentExecutor(
	ctx context.Context,
	task *models.Task,
) (taskDeleteScopeExecutor, string, string, error) {
	resolved := taskDeleteScopeExecutor{}
	executorID := models.StringFromAny(task.Metadata[models.MetaKeyExecutorID])
	profileID := models.StringFromAny(task.Metadata[models.MetaKeyExecutorProfileID])
	if s.taskEnvironments == nil {
		return resolved, executorID, profileID, nil
	}
	environment, err := s.taskEnvironments.GetTaskEnvironmentByTaskID(ctx, task.ID)
	if err != nil {
		return taskDeleteScopeExecutor{}, "", "", taskDeleteScopeReadError("load executor for task "+task.ID, err)
	}
	if environment == nil {
		return resolved, executorID, profileID, nil
	}
	resolved, executorID, profileID = overlayTaskDeleteScopeEnvironment(resolved, executorID, profileID, environment)
	return resolved, executorID, profileID, nil
}

func overlayTaskDeleteScopeEnvironment(
	resolved taskDeleteScopeExecutor,
	executorID, profileID string,
	environment *models.TaskEnvironment,
) (taskDeleteScopeExecutor, string, string) {
	if executorType := strings.TrimSpace(environment.ExecutorType); executorType != "" {
		resolved.typ = executorType
	}
	if environmentExecutorID := strings.TrimSpace(environment.ExecutorID); environmentExecutorID != "" {
		executorID = environmentExecutorID
	}
	if environmentProfileID := strings.TrimSpace(environment.ExecutorProfileID); environmentProfileID != "" {
		profileID = environmentProfileID
	}
	return resolved, executorID, profileID
}

func (s *Service) resolveTaskDeleteScopeExecutor(
	ctx context.Context,
	task *models.Task,
	resolved taskDeleteScopeExecutor,
	executorID, profileID string,
	lookupCache *taskDeleteScopeLookupCache,
) (taskDeleteScopeExecutor, error) {
	if s.executors == nil {
		return resolved, nil
	}
	if profileID != "" {
		profile, err := lookupCache.executorProfile(ctx, s.executors, profileID)
		if err == nil && profile != nil {
			executorID = profile.ExecutorID
		} else if err != nil && !errors.Is(err, repoerrors.ErrExecutorProfileNotFound) {
			return taskDeleteScopeExecutor{}, taskDeleteScopeReadError("load executor profile for task "+task.ID, err)
		}
	}
	if executorID == "" {
		return resolved, nil
	}
	executor, err := lookupCache.executor(ctx, s.executors, executorID)
	if err != nil {
		if errors.Is(err, models.ErrExecutorNotFound) {
			return resolved, nil
		}
		return taskDeleteScopeExecutor{}, taskDeleteScopeReadError("load executor for task "+task.ID, err)
	}
	if executor == nil {
		return resolved, nil
	}
	if resolved.typ == "" {
		resolved.typ = strings.TrimSpace(string(executor.Type))
	}
	resolved.name = strings.TrimSpace(executor.Name)
	return resolved, nil
}

func (s *Service) fillTaskDeleteScopeRepositories(
	ctx context.Context,
	task *models.Task,
	taskRepos []*models.TaskRepository,
	result *TaskDeletePreflightTask,
) error {
	if len(taskRepos) == 0 {
		return nil
	}
	if s.repoEntities == nil {
		return taskDeleteScopeReadError("load repository names", errors.New("repository entity repository is not configured"))
	}
	repositoryNames := make(map[string]string)
	repositories, err := s.repoEntities.ListRepositories(ctx, task.WorkspaceID)
	if err != nil {
		return taskDeleteScopeReadError("load repository names", err)
	}
	for _, repository := range repositories {
		if repository != nil {
			repositoryNames[repository.ID] = strings.TrimSpace(repository.Name)
		}
	}
	for _, taskRepo := range taskRepos {
		if taskRepo == nil {
			continue
		}
		branch := strings.TrimSpace(taskRepo.CheckoutBranch)
		if branch == "" {
			branch = strings.TrimSpace(taskRepo.BaseBranch)
		}
		result.Repositories = append(result.Repositories, TaskDeleteScopeRepository{
			Name: repositoryNames[taskRepo.RepositoryID], Branch: branch,
		})
	}
	return nil
}

func appendTaskDeleteScopeFolder(
	result *[]TaskDeleteScopeFolder,
	seen map[string]struct{},
	folder *models.TaskWorkspaceFolder,
) {
	if folder == nil {
		return
	}
	path := filepath.Clean(strings.TrimSpace(folder.LocalPath))
	if _, exists := seen[path]; exists {
		return
	}
	seen[path] = struct{}{}
	if len(*result) >= taskDeleteScopeFolderLimit {
		return
	}
	*result = append(*result, TaskDeleteScopeFolder{
		DisplayName: folder.DisplayName,
		LocalPath:   path,
	})
}

func taskDeleteExecutorLocation(executorType string) string {
	switch models.ExecutorType(executorType) {
	case models.ExecutorTypeLocal, models.ExecutorTypeLocalPC, models.ExecutorTypeWorktree:
		return taskDeleteScopeLocationHost
	case models.ExecutorTypeLocalDocker:
		return "host_container"
	default:
		if strings.TrimSpace(executorType) == "" {
			return ""
		}
		return "remote"
	}
}

func taskDeleteScopeWorkspaceMode(task *models.Task) string {
	workspace, ok := task.Metadata["workspace"].(map[string]interface{})
	if !ok {
		return ""
	}
	mode, _ := workspace["mode"].(string)
	return strings.TrimSpace(mode)
}

func taskDeleteScopeReadError(operation string, err error) error {
	return fmt.Errorf("%w: %s: %v", ErrTaskDeletePreflightUnavailable, operation, err)
}
