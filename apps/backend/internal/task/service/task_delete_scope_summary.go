package service

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

const taskDeleteScopeFolderLimit = 10
const taskDeleteScopeLocationHost = "host"

// TaskDeletePreflightScope summarizes database-owned workspace sources for a
// delete selection. Folder paths are display data; cleanup never acts on them.
type TaskDeletePreflightScope struct {
	FolderOnlyHost        bool                     `json:"folder_only_host"`
	Folders               []TaskDeleteScopeFolder  `json:"folders"`
	FolderCount           int                      `json:"folder_count"`
	FolderTaskCount       int                      `json:"folder_task_count"`
	Locations             []string                 `json:"locations"`
	CleanupExecutorCounts map[string]int           `json:"cleanup_executor_counts"`
	Task                  *TaskDeletePreflightTask `json:"task"`
}

type TaskDeleteScopeFolder struct {
	DisplayName string `json:"display_name"`
	LocalPath   string `json:"local_path"`
}

type TaskDeletePreflightTask struct {
	ExecutorType string                      `json:"executor_type"`
	ExecutorName string                      `json:"executor_name"`
	Location     string                      `json:"location"`
	Repositories []TaskDeleteScopeRepository `json:"repositories"`
	Folders      []TaskDeleteScopeFolder     `json:"folders"`
}

type TaskDeleteScopeRepository struct {
	Name   string `json:"name,omitempty"`
	Branch string `json:"branch,omitempty"`
}

type taskDeleteScopeExecutor struct {
	typ  string
	name string
}

type taskDeleteScopeInventory struct {
	tasks                []*models.Task
	tasksByID            map[string]*models.Task
	repositoriesByTaskID map[string][]*models.TaskRepository
	foldersByTaskID      map[string][]*models.TaskWorkspaceFolder
}

func (s *Service) buildTaskDeletePreflightScope(
	ctx context.Context,
	roots, targetIDs []string,
) (TaskDeletePreflightScope, error) {
	scope := TaskDeletePreflightScope{
		Folders:               make([]TaskDeleteScopeFolder, 0),
		Locations:             make([]string, 0),
		CleanupExecutorCounts: make(map[string]int),
		FolderOnlyHost:        len(targetIDs) > 0,
	}
	inventory, err := s.loadTaskDeleteScopeInventory(ctx, targetIDs)
	if err != nil {
		return TaskDeletePreflightScope{}, err
	}
	executorsByTaskID, err := s.aggregateTaskDeleteScope(ctx, &scope, inventory)
	if err != nil {
		return TaskDeletePreflightScope{}, err
	}
	if err := s.fillTaskDeleteScopeRoot(ctx, roots, inventory, executorsByTaskID, &scope); err != nil {
		return TaskDeletePreflightScope{}, err
	}
	return scope, nil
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
	return taskDeleteScopeInventory{
		tasks: orderedTasks, tasksByID: tasksByID,
		repositoriesByTaskID: repositoriesByTask, foldersByTaskID: foldersByTask,
	}, nil
}

func (s *Service) aggregateTaskDeleteScope(
	ctx context.Context,
	scope *TaskDeletePreflightScope,
	inventory taskDeleteScopeInventory,
) (map[string]taskDeleteScopeExecutor, error) {
	locations := make(map[string]struct{})
	seenPaths := make(map[string]struct{})
	executorsByTaskID := make(map[string]taskDeleteScopeExecutor, len(inventory.tasks))
	for _, task := range inventory.tasks {
		executor, executorErr := s.taskDeleteScopeExecutor(ctx, task)
		if executorErr != nil {
			return nil, executorErr
		}
		executorsByTaskID[task.ID] = executor
		location := taskDeleteExecutorLocation(executor.typ)
		if location != "" {
			locations[location] = struct{}{}
		}
		folders := inventory.foldersByTaskID[task.ID]
		taskRepos := inventory.repositoriesByTaskID[task.ID]
		workspaceMode := taskDeleteScopeWorkspaceMode(task)
		inheritsParent := workspaceMode == models.WorkspaceModeInheritParent
		if len(folders) > 0 {
			scope.FolderTaskCount++
		}
		for _, folder := range folders {
			appendTaskDeleteScopeFolder(&scope.Folders, seenPaths, folder)
		}
		folderOnlyHostTask := isTaskDeleteScopeFolderOnlyHost(
			location, len(folders), len(taskRepos), inheritsParent,
		)
		scope.FolderOnlyHost = scope.FolderOnlyHost && folderOnlyHostTask
		if !inheritsParent && !folderOnlyHostTask && executor.typ != "" {
			scope.CleanupExecutorCounts[executor.typ]++
		}
	}
	scope.FolderCount = len(seenPaths)
	for location := range locations {
		scope.Locations = append(scope.Locations, location)
	}
	sort.Strings(scope.Locations)
	return executorsByTaskID, nil
}

func isTaskDeleteScopeFolderOnlyHost(
	location string,
	folderCount, repositoryCount int,
	inheritsParent bool,
) bool {
	return location == taskDeleteScopeLocationHost && folderCount > 0 && repositoryCount == 0 && !inheritsParent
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
		ExecutorType: rootExecutor.typ,
		ExecutorName: rootExecutor.name,
		Location:     taskDeleteExecutorLocation(rootExecutor.typ),
		Repositories: make([]TaskDeleteScopeRepository, 0),
		Folders:      make([]TaskDeleteScopeFolder, 0),
	}
	if err := s.fillTaskDeleteScopeRepositories(ctx, rootTask, inventory.repositoriesByTaskID[rootTask.ID], scope.Task); err != nil {
		return err
	}
	rootSeenPaths := make(map[string]struct{})
	for _, folder := range inventory.foldersByTaskID[rootTask.ID] {
		appendTaskDeleteScopeFolder(&scope.Task.Folders, rootSeenPaths, folder)
	}
	return nil
}

func (s *Service) taskDeleteScopeExecutor(ctx context.Context, task *models.Task) (taskDeleteScopeExecutor, error) {
	resolved := taskDeleteScopeExecutor{}
	executorID := models.StringFromAny(task.Metadata[models.MetaKeyExecutorID])
	profileID := models.StringFromAny(task.Metadata[models.MetaKeyExecutorProfileID])
	if s.taskEnvironments != nil {
		environment, err := s.taskEnvironments.GetTaskEnvironmentByTaskID(ctx, task.ID)
		if err != nil {
			return taskDeleteScopeExecutor{}, taskDeleteScopeReadError("load executor for task "+task.ID, err)
		}
		if environment != nil {
			resolved.typ = strings.TrimSpace(environment.ExecutorType)
			executorID = environment.ExecutorID
			profileID = environment.ExecutorProfileID
		}
	}
	if s.executors == nil {
		return resolved, nil
	}
	if profileID != "" {
		profile, err := s.executors.GetExecutorProfile(ctx, profileID)
		if err == nil && profile != nil {
			executorID = profile.ExecutorID
		} else if err != nil && !errors.Is(err, repoerrors.ErrExecutorProfileNotFound) {
			return taskDeleteScopeExecutor{}, taskDeleteScopeReadError("load executor profile for task "+task.ID, err)
		}
	}
	if executorID == "" {
		return resolved, nil
	}
	executor, err := s.executors.GetExecutor(ctx, executorID)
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
