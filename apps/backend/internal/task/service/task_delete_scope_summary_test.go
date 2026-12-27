package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/worktree"
)

type taskDeleteScopeTestFolder struct {
	DisplayName string `json:"display_name"`
	LocalPath   string `json:"local_path"`
}

type taskDeleteScopeTestRepository struct {
	Name   string `json:"name"`
	Branch string `json:"branch"`
}

type taskDeleteScopeTestTask struct {
	ExecutorType               string                          `json:"executor_type"`
	ExecutorName               string                          `json:"executor_name"`
	Location                   string                          `json:"location"`
	Repositories               []taskDeleteScopeTestRepository `json:"repositories"`
	Folders                    []taskDeleteScopeTestFolder     `json:"folders"`
	FolderCount                int                             `json:"folder_count"`
	WorktreeRemovedFolders     []taskDeleteScopeTestFolder     `json:"worktree_removed_folders"`
	WorktreeRemovedFolderCount int                             `json:"worktree_removed_folder_count"`
}

type taskDeleteScopeTestView struct {
	FolderOnlyHost             bool                        `json:"folder_only_host"`
	Folders                    []taskDeleteScopeTestFolder `json:"folders"`
	FolderCount                int                         `json:"folder_count"`
	FolderTaskCount            int                         `json:"folder_task_count"`
	WorktreeRemovedFolders     []taskDeleteScopeTestFolder `json:"worktree_removed_folders"`
	WorktreeRemovedFolderCount int                         `json:"worktree_removed_folder_count"`
	Locations                  []string                    `json:"locations"`
	CleanupExecutorCounts      map[string]int              `json:"cleanup_executor_counts"`
	Task                       *taskDeleteScopeTestTask    `json:"task"`
}

type taskDeleteScopeSummaryRepository interface {
	DB() *sql.DB
	CreateWorkspace(context.Context, *models.Workspace) error
	CreateWorkflow(context.Context, *models.Workflow) error
	CreateTask(context.Context, *models.Task) error
	GetTask(context.Context, string) (*models.Task, error)
	UpdateTask(context.Context, *models.Task) error
	CreateWorkspaceSourceBatch(context.Context, *models.WorkspaceSourceBatch) error
	CreateRepository(context.Context, *models.Repository) error
	CreateTaskRepository(context.Context, *models.TaskRepository) error
	DeleteTaskRepositoriesByTask(context.Context, string) error
	CreateTaskEnvironment(context.Context, *models.TaskEnvironment) error
}

func TestTaskDeletePreflightScopeSummary(t *testing.T) {
	svc, _, repo := createTestService(t)
	database := sqlx.NewDb(repo.DB(), "sqlite3")
	worktreeStore, err := worktree.NewSQLiteStore(database, database)
	if err != nil {
		t.Fatalf("create worktree store: %v", err)
	}
	cleanup := &taskDeletePreflightCleanup{worktreesByTaskID: map[string][]*worktree.Worktree{}}
	svc.SetWorktreeCleanup(cleanup)

	localProfile := seedTaskDeleteScopeExecutor(t, repo, "scope-local", "Laptop", models.ExecutorTypeLocal)
	worktreeProfile := seedTaskDeleteScopeExecutor(t, repo, "scope-worktree", "Worktree runner", models.ExecutorTypeWorktree)
	localDockerProfile := seedTaskDeleteScopeExecutor(t, repo, "scope-local-docker", "Local containers", models.ExecutorTypeLocalDocker)
	pluginProfile := seedTaskDeleteScopeExecutor(t, repo, "scope-plugin", "Plugin runner", models.ExecutorTypePluginRemote)

	t.Run("folder and retain summary", func(t *testing.T) {
		testTaskDeleteScopeFolderSummary(t, svc, repo, localProfile)
	})
	t.Run("legacy nested folder cleanup summary", func(t *testing.T) {
		testTaskDeleteScopeLegacyNestedFolder(t, svc, repo, worktreeProfile, cleanup)
	})
	t.Run("legacy nested folder with symlinked worktree path", func(t *testing.T) {
		testTaskDeleteScopeLegacyNestedFolderWithSymlinkedWorktree(t, svc, repo, worktreeProfile, cleanup)
	})
	t.Run("repository and bulk counts", func(t *testing.T) {
		testTaskDeleteScopeRepositorySummary(t, svc, repo, worktreeProfile)
	})
	t.Run("existing environment repositories", func(t *testing.T) {
		testTaskDeleteScopeExistingEnvironmentRepositories(t, svc, repo, worktreeProfile, cleanup, worktreeStore)
	})
	t.Run("deleted environment worktrees", func(t *testing.T) {
		testTaskDeleteScopeDeletedEnvironmentWorktrees(t, svc, repo, worktreeProfile, cleanup, worktreeStore)
	})
	t.Run("retired environment worktrees", func(t *testing.T) {
		testTaskDeleteScopeRetiredEnvironmentWorktrees(t, svc, repo, worktreeProfile, cleanup, worktreeStore)
	})
	t.Run("environment metadata fallback", func(t *testing.T) {
		testTaskDeleteScopeEnvironmentMetadataFallback(t, svc, repo, worktreeProfile)
	})
	t.Run("scratch host executor counts", func(t *testing.T) {
		testTaskDeleteScopeScratchExecutorCounts(t, svc, repo, localProfile, worktreeProfile)
	})
	t.Run("executor locations", func(t *testing.T) {
		testTaskDeleteScopeExecutorKinds(t, svc, repo, localDockerProfile, pluginProfile)
	})
	t.Run("cascade and inherited target", func(t *testing.T) {
		testTaskDeleteScopeCascadeSummary(t, svc, repo, worktreeProfile)
	})
	t.Run("deduplicated folder cap", func(t *testing.T) {
		testTaskDeleteScopeFolderCap(t, svc, repo, localProfile)
	})
}

func testTaskDeleteScopeLegacyNestedFolder(
	t *testing.T,
	svc *Service,
	repo taskDeleteScopeSummaryRepository,
	worktreeProfile *models.ExecutorProfile,
	cleanup *taskDeletePreflightCleanup,
) {
	t.Helper()
	const taskID = "scope-legacy-nested-folder"
	worktreePath := t.TempDir()
	nestedFolderPath := filepath.Join(worktreePath, "legacy-assets")
	seedTaskDeleteScopeTask(t, repo, taskID, "", worktreeProfile, "")
	addTaskDeleteScopeFolder(t, repo, taskID, nestedFolderPath, "legacy-assets")
	cleanup.worktreesByTaskID[taskID] = []*worktree.Worktree{{ID: "legacy-nested-worktree", TaskID: taskID, Path: worktreePath}}

	scope := getTaskDeleteScope(t, svc, []string{taskID}, false, DeleteTaskOptions{})
	if scope.FolderOnlyHost || scope.FolderCount != 0 || scope.FolderTaskCount != 0 || len(scope.Folders) != 0 {
		t.Fatalf("legacy nested folder scope = %+v, want no surviving folder and no folder-only classification", scope)
	}
	if scope.WorktreeRemovedFolderCount != 1 || len(scope.WorktreeRemovedFolders) != 1 || scope.WorktreeRemovedFolders[0].LocalPath != nestedFolderPath {
		t.Fatalf("worktree-removed folders = %+v, want %q", scope.WorktreeRemovedFolders, nestedFolderPath)
	}
	if !reflect.DeepEqual(scope.CleanupExecutorCounts, map[string]int{"worktree": 1}) {
		t.Fatalf("cleanup executor counts = %v, want worktree removal", scope.CleanupExecutorCounts)
	}
	if scope.Task == nil || scope.Task.FolderCount != 0 || scope.Task.WorktreeRemovedFolderCount != 1 || len(scope.Task.Folders) != 0 || len(scope.Task.WorktreeRemovedFolders) != 1 ||
		scope.Task.WorktreeRemovedFolders[0].LocalPath != nestedFolderPath {
		t.Fatalf("single-task folder context = %+v, want nested folder classified with worktree removal", scope.Task)
	}
}

func testTaskDeleteScopeLegacyNestedFolderWithSymlinkedWorktree(
	t *testing.T,
	svc *Service,
	repo taskDeleteScopeSummaryRepository,
	worktreeProfile *models.ExecutorProfile,
	cleanup *taskDeletePreflightCleanup,
) {
	t.Helper()
	const taskID = "scope-legacy-nested-symlinked-worktree"
	basePath := t.TempDir()
	resolvedWorktreePath := filepath.Join(basePath, "resolved", "worktree")
	nestedFolderPath := filepath.Join(resolvedWorktreePath, "legacy-assets")
	if err := os.MkdirAll(nestedFolderPath, 0o755); err != nil {
		t.Fatalf("create nested folder: %v", err)
	}
	symlinkRoot := filepath.Join(basePath, "managed")
	if err := os.Symlink(filepath.Dir(resolvedWorktreePath), symlinkRoot); err != nil {
		t.Skipf("create symlinked worktree root: %v", err)
	}
	seedTaskDeleteScopeTask(t, repo, taskID, "", worktreeProfile, "")
	addTaskDeleteScopeFolder(t, repo, taskID, nestedFolderPath, "legacy-assets")
	cleanup.worktreesByTaskID[taskID] = []*worktree.Worktree{{
		ID: "legacy-nested-symlinked-worktree", TaskID: taskID,
		Path: filepath.Join(symlinkRoot, "worktree"),
	}}

	scope := getTaskDeleteScope(t, svc, []string{taskID}, false, DeleteTaskOptions{})
	if scope.FolderOnlyHost || scope.FolderCount != 0 || scope.FolderTaskCount != 0 || len(scope.Folders) != 0 {
		t.Fatalf("legacy nested folder under a symlinked worktree scope = %+v, want no surviving folder and no folder-only classification", scope)
	}
	if scope.WorktreeRemovedFolderCount != 1 || len(scope.WorktreeRemovedFolders) != 1 || scope.WorktreeRemovedFolders[0].LocalPath != nestedFolderPath {
		t.Fatalf("worktree-removed folders = %+v, want %q", scope.WorktreeRemovedFolders, nestedFolderPath)
	}
}

func testTaskDeleteScopeExistingEnvironmentRepositories(
	t *testing.T,
	svc *Service,
	repo taskDeleteScopeSummaryRepository,
	worktreeProfile *models.ExecutorProfile,
	cleanup *taskDeletePreflightCleanup,
	worktreeStore *worktree.SQLiteStore,
) {
	t.Helper()
	ctx := context.Background()
	taskID := "scope-cleared-attachment"
	seedTaskDeleteScopeTask(t, repo, taskID, "", worktreeProfile, "")
	addTaskDeleteScopeFolder(t, repo, taskID, "/missing/remaining-worktree", "assets")
	addTaskDeleteScopeRepository(t, repo, taskID, "scope-cleared-attachment-repo", "Old repository", "feature/old", "main")
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: "env-scope-cleared-attachment", TaskID: taskID,
		ExecutorType: string(models.ExecutorTypeWorktree), WorkspacePath: t.TempDir(),
		Status: models.TaskEnvironmentStatusReady,
		Repos: []*models.TaskEnvironmentRepo{{
			ID: "env-repo-scope-cleared-attachment", RepositoryID: "scope-cleared-attachment-repo",
			WorktreeID: "remaining-worktree", WorktreePath: "/missing/remaining-worktree",
			Status: models.TaskEnvironmentRepoStatusActive,
		}},
	}); err != nil {
		t.Fatalf("create task environment: %v", err)
	}
	if err := repo.DeleteTaskRepositoriesByTask(ctx, taskID); err != nil {
		t.Fatalf("clear task repository attachments: %v", err)
	}
	setTaskDeleteScopeCleanupInventory(t, cleanup, worktreeStore, taskID)

	scope := getTaskDeleteScope(t, svc, []string{taskID}, false, DeleteTaskOptions{})
	wantCounts := map[string]int{string(models.ExecutorTypeWorktree): 1}
	if scope.FolderOnlyHost || !reflect.DeepEqual(scope.CleanupExecutorCounts, wantCounts) {
		t.Fatalf("scope after repository attachments were cleared = folder-only %v, cleanup %v; want folder-only false and cleanup %v",
			scope.FolderOnlyHost, scope.CleanupExecutorCounts, wantCounts)
	}
}

func testTaskDeleteScopeDeletedEnvironmentWorktrees(
	t *testing.T,
	svc *Service,
	repo taskDeleteScopeSummaryRepository,
	worktreeProfile *models.ExecutorProfile,
	cleanup *taskDeletePreflightCleanup,
	worktreeStore *worktree.SQLiteStore,
) {
	t.Helper()
	ctx := context.Background()
	deletedAt := time.Now().UTC()
	cases := []struct {
		name      string
		status    string
		deletedAt *time.Time
	}{
		{name: "deleted status", status: worktree.StatusDeleted},
		{name: "deleted timestamp", status: models.TaskEnvironmentRepoStatusActive, deletedAt: &deletedAt},
		{name: "deleted status and timestamp", status: worktree.StatusDeleted, deletedAt: &deletedAt},
	}
	for index, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			taskID := fmt.Sprintf("scope-deleted-environment-%d", index)
			repositoryID := taskID + "-repo"
			seedTaskDeleteScopeTask(t, repo, taskID, "", worktreeProfile, "")
			addTaskDeleteScopeFolder(t, repo, taskID, "/missing/deleted-worktree", "assets")
			addTaskDeleteScopeRepository(t, repo, taskID, repositoryID, "Removed repository", "feature/removed", "main")
			if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
				ID: taskID + "-env", TaskID: taskID,
				ExecutorType: string(models.ExecutorTypeWorktree), WorkspacePath: t.TempDir(),
				Status: models.TaskEnvironmentStatusReady,
				Repos: []*models.TaskEnvironmentRepo{{
					ID: taskID + "-env-repo", RepositoryID: repositoryID,
					WorktreeID: "gone-" + taskID, WorktreePath: "/missing/gone-worktree",
					Status: testCase.status, DeletedAt: testCase.deletedAt,
				}},
			}); err != nil {
				t.Fatalf("create deleted task environment: %v", err)
			}
			if err := repo.DeleteTaskRepositoriesByTask(ctx, taskID); err != nil {
				t.Fatalf("clear task repository attachments: %v", err)
			}
			if _, err := repo.DB().ExecContext(ctx, `UPDATE task_environment_repos SET status = ?, deleted_at = ? WHERE id = ?`,
				testCase.status, testCase.deletedAt, taskID+"-env-repo"); err != nil {
				t.Fatalf("set deleted task environment repo state: %v", err)
			}
			setTaskDeleteScopeCleanupInventory(t, cleanup, worktreeStore, taskID)
			if len(cleanup.worktreesByTaskID[taskID]) != 0 {
				t.Fatalf("cleanup inventory = %+v, want deleted rows excluded", cleanup.worktreesByTaskID[taskID])
			}

			scope := getTaskDeleteScope(t, svc, []string{taskID}, false, DeleteTaskOptions{})
			if !scope.FolderOnlyHost || len(scope.CleanupExecutorCounts) != 0 {
				t.Fatalf("scope with deleted environment worktree = folder-only %v, cleanup %v; want folder-only and no executor cleanup",
					scope.FolderOnlyHost, scope.CleanupExecutorCounts)
			}
		})
	}
}

func testTaskDeleteScopeRetiredEnvironmentWorktrees(
	t *testing.T,
	svc *Service,
	repo taskDeleteScopeSummaryRepository,
	worktreeProfile *models.ExecutorProfile,
	cleanup *taskDeletePreflightCleanup,
	worktreeStore *worktree.SQLiteStore,
) {
	t.Helper()
	ctx := context.Background()
	taskID := "scope-retired-environment-worktree"
	repositoryID := taskID + "-repo"
	seedTaskDeleteScopeTask(t, repo, taskID, "", worktreeProfile, "")
	addTaskDeleteScopeFolder(t, repo, taskID, "/missing/retired-worktree", "assets")
	addTaskDeleteScopeRepository(t, repo, taskID, repositoryID, "Retired repository", "feature/retired", "main")
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: taskID + "-old-env", TaskID: taskID,
		ExecutorType: string(models.ExecutorTypeWorktree), WorkspacePath: t.TempDir(),
		Status: models.TaskEnvironmentStatusStopped,
		Repos: []*models.TaskEnvironmentRepo{{
			ID: taskID + "-old-env-repo", RepositoryID: repositoryID,
			WorktreeID: "live-retired-worktree", WorktreePath: "/missing/live-retired-worktree",
			Status: models.TaskEnvironmentRepoStatusActive,
		}},
	}); err != nil {
		t.Fatalf("create retired environment inventory: %v", err)
	}
	retiredAt := time.Now().UTC()
	if _, err := repo.DB().ExecContext(ctx, `UPDATE task_environments SET retired_at = ? WHERE id = ?`, retiredAt, taskID+"-old-env"); err != nil {
		t.Fatalf("retire old task environment: %v", err)
	}
	if err := repo.DeleteTaskRepositoriesByTask(ctx, taskID); err != nil {
		t.Fatalf("clear task repository attachments: %v", err)
	}
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: taskID + "-current-env", TaskID: taskID,
		ExecutorType: string(models.ExecutorTypeWorktree), WorkspacePath: t.TempDir(),
		Status: models.TaskEnvironmentStatusReady,
	}); err != nil {
		t.Fatalf("create current task environment: %v", err)
	}
	setTaskDeleteScopeCleanupInventory(t, cleanup, worktreeStore, taskID)
	if len(cleanup.worktreesByTaskID[taskID]) != 1 || cleanup.worktreesByTaskID[taskID][0].TaskEnvironmentID != taskID+"-old-env" {
		t.Fatalf("cleanup inventory = %+v, want the live worktree from the retired environment", cleanup.worktreesByTaskID[taskID])
	}

	scope := getTaskDeleteScope(t, svc, []string{taskID}, false, DeleteTaskOptions{})
	wantCounts := map[string]int{string(models.ExecutorTypeWorktree): 1}
	if scope.FolderOnlyHost || !reflect.DeepEqual(scope.CleanupExecutorCounts, wantCounts) {
		t.Fatalf("scope with retired environment worktree = folder-only %v, cleanup %v; want Worktree cleanup from every task environment",
			scope.FolderOnlyHost, scope.CleanupExecutorCounts)
	}
}

func setTaskDeleteScopeCleanupInventory(
	t *testing.T,
	cleanup *taskDeletePreflightCleanup,
	store *worktree.SQLiteStore,
	taskID string,
) {
	t.Helper()
	worktrees, err := store.GetWorktreesByTaskID(context.Background(), taskID)
	if err != nil {
		t.Fatalf("load cleanup worktree inventory: %v", err)
	}
	cleanup.worktreesByTaskID[taskID] = worktrees
}

func testTaskDeleteScopeEnvironmentMetadataFallback(
	t *testing.T,
	svc *Service,
	repo taskDeleteScopeSummaryRepository,
	worktreeProfile *models.ExecutorProfile,
) {
	t.Helper()
	const taskID = "scope-environment-metadata-fallback"
	seedTaskDeleteScopeTask(t, repo, taskID, "", worktreeProfile, "")
	if err := repo.CreateTaskEnvironment(context.Background(), &models.TaskEnvironment{
		ID: "env-scope-environment-metadata-fallback", TaskID: taskID,
		ExecutorType: string(models.ExecutorTypeWorktree), WorkspacePath: t.TempDir(),
		Status: models.TaskEnvironmentStatusStopped,
	}); err != nil {
		t.Fatalf("create task environment: %v", err)
	}

	scope := getTaskDeleteScope(t, svc, []string{taskID}, false, DeleteTaskOptions{})
	if scope.Task == nil || scope.Task.ExecutorName != "Worktree runner" {
		t.Fatalf("task context = %+v, want the executor name from task metadata when environment IDs are blank", scope.Task)
	}
}

type countingTaskDeleteScopeExecutorRepository struct {
	taskrepo.ExecutorRepository
	profileLookups  int
	executorLookups int
}

func (r *countingTaskDeleteScopeExecutorRepository) GetExecutorProfile(
	ctx context.Context,
	id string,
) (*models.ExecutorProfile, error) {
	r.profileLookups++
	return r.ExecutorRepository.GetExecutorProfile(ctx, id)
}

func (r *countingTaskDeleteScopeExecutorRepository) GetExecutor(
	ctx context.Context,
	id string,
) (*models.Executor, error) {
	r.executorLookups++
	return r.ExecutorRepository.GetExecutor(ctx, id)
}

func TestTaskDeleteScopeSummaryCachesExecutorLookups(t *testing.T) {
	svc, _, repo := createTestService(t)
	svc.SetWorktreeCleanup(&taskDeletePreflightCleanup{worktreesByTaskID: map[string][]*worktree.Worktree{}})
	profile := seedTaskDeleteScopeExecutor(t, repo, "scope-lookup-cache", "Worktree runner", models.ExecutorTypeWorktree)
	for _, taskID := range []string{"scope-lookup-cache-a", "scope-lookup-cache-b"} {
		seedTaskDeleteScopeTask(t, repo, taskID, "", profile, "")
	}
	counting := &countingTaskDeleteScopeExecutorRepository{ExecutorRepository: svc.executors}
	svc.executors = counting
	ctx := context.Background()
	inventory, err := svc.loadTaskDeleteScopeInventory(ctx, []string{"scope-lookup-cache-a", "scope-lookup-cache-b"})
	if err != nil {
		t.Fatalf("load scope inventory: %v", err)
	}
	scope := TaskDeletePreflightScope{CleanupExecutorCounts: make(map[string]int)}
	if _, err := svc.aggregateTaskDeleteScope(ctx, &scope, inventory); err != nil {
		t.Fatalf("aggregate task delete scope: %v", err)
	}
	if counting.profileLookups != 1 || counting.executorLookups != 1 {
		t.Fatalf("executor/profile lookups = %d/%d, want one each for the shared profile and executor",
			counting.profileLookups, counting.executorLookups)
	}
	if !reflect.DeepEqual(scope.CleanupExecutorCounts, map[string]int{"worktree": 2}) {
		t.Fatalf("cleanup executor counts = %v, want both Worktree tasks", scope.CleanupExecutorCounts)
	}
}

func testTaskDeleteScopeFolderSummary(
	t *testing.T,
	svc *Service,
	repo taskDeleteScopeSummaryRepository,
	localProfile *models.ExecutorProfile,
) {
	t.Helper()
	seedTaskDeleteScopeTask(t, repo, "scope-single-folder", "", localProfile, "")
	addTaskDeleteScopeFolder(t, repo, "scope-single-folder", "/missing/./assets", "assets")
	single := getTaskDeleteScope(t, svc, []string{"scope-single-folder"}, false, DeleteTaskOptions{})
	if !single.FolderOnlyHost || single.FolderCount != 1 || single.FolderTaskCount != 1 {
		t.Fatalf("single folder scope = %+v, want folder-only host with one folder and one task", single)
	}
	if !reflect.DeepEqual(single.Locations, []string{taskDeleteScopeLocationHost}) || len(single.CleanupExecutorCounts) != 0 {
		t.Fatalf("single folder location/counts = %v / %v, want host and no cleanup effects", single.Locations, single.CleanupExecutorCounts)
	}
	if single.Task == nil || single.Task.ExecutorType != string(models.ExecutorTypeLocal) ||
		single.Task.ExecutorName != "Laptop" || single.Task.Location != taskDeleteScopeLocationHost {
		t.Fatalf("single task context = %+v, want Local on Laptop", single.Task)
	}
	if len(single.Task.Folders) != 1 || single.Task.Folders[0].LocalPath != "/missing/assets" {
		t.Fatalf("single task folders = %+v, want the cleaned missing path", single.Task.Folders)
	}
	retained := getTaskDeleteScope(t, svc, []string{"scope-single-folder"}, false, DeleteTaskOptions{WorkspaceCleanup: models.WorkspaceCleanupRetain})
	if !reflect.DeepEqual(single, retained) {
		t.Fatalf("retain scope = %+v, want same database summary as delete scope %+v", retained, single)
	}
	if single.Task == nil || len(single.Task.Folders) != 1 || single.Task.Folders[0].LocalPath != "/missing/assets" {
		t.Fatalf("single task folder context = %+v, want the cleaned missing path", single.Task)
	}
}

func testTaskDeleteScopeRepositorySummary(
	t *testing.T,
	svc *Service,
	repo taskDeleteScopeSummaryRepository,
	worktreeProfile *models.ExecutorProfile,
) {
	t.Helper()
	seedTaskDeleteScopeTask(t, repo, "scope-repo-folder", "", worktreeProfile, "")
	addTaskDeleteScopeFolder(t, repo, "scope-repo-folder", "/missing/repository-assets", "assets")
	addTaskDeleteScopeRepository(t, repo, "scope-repo-folder", "scope-repo-folder-repo", "Ingest service", "feature/queue", "main")
	repositoryScope := getTaskDeleteScope(t, svc, []string{"scope-repo-folder"}, false, DeleteTaskOptions{})
	if repositoryScope.Task == nil || len(repositoryScope.Task.Repositories) != 1 ||
		repositoryScope.Task.Repositories[0] != (taskDeleteScopeTestRepository{Name: "Ingest service", Branch: "feature/queue"}) {
		t.Fatalf("repository context = %+v, want display name and checkout branch", repositoryScope.Task)
	}

	seedTaskDeleteScopeTask(t, repo, "scope-bulk-folder", "", worktreeProfile, "")
	addTaskDeleteScopeFolder(t, repo, "scope-bulk-folder", "/missing/bulk", "bulk")
	seedTaskDeleteScopeTask(t, repo, "scope-bulk-repository", "", worktreeProfile, "")
	addTaskDeleteScopeRepository(t, repo, "scope-bulk-repository", "scope-bulk-repo", "Bulk repository", "feature/bulk", "main")
	bulk := getTaskDeleteScope(t, svc, []string{"scope-bulk-folder", "scope-bulk-repository"}, false, DeleteTaskOptions{})
	if bulk.FolderOnlyHost || bulk.Task != nil || bulk.FolderTaskCount != 1 || bulk.FolderCount != 1 {
		t.Fatalf("bulk scope = %+v, want mixed roots, one folder task, and no single-task context", bulk)
	}
	if !reflect.DeepEqual(bulk.CleanupExecutorCounts, map[string]int{"worktree": 1}) {
		t.Fatalf("bulk cleanup executor counts = %v, want only the repository-backed Worktree task", bulk.CleanupExecutorCounts)
	}
}

func testTaskDeleteScopeScratchExecutorCounts(
	t *testing.T,
	svc *Service,
	repo taskDeleteScopeSummaryRepository,
	localProfile, worktreeProfile *models.ExecutorProfile,
) {
	t.Helper()
	for _, testCase := range []struct {
		name         string
		taskID       string
		profile      *models.ExecutorProfile
		executorType models.ExecutorType
	}{
		{name: "Local", taskID: "scope-scratch-local", profile: localProfile, executorType: models.ExecutorTypeLocal},
		{name: "Worktree", taskID: "scope-scratch-worktree", profile: worktreeProfile, executorType: models.ExecutorTypeWorktree},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			seedTaskDeleteScopeTask(t, repo, testCase.taskID, "", testCase.profile, "")
			scope := getTaskDeleteScope(t, svc, []string{testCase.taskID}, false, DeleteTaskOptions{})
			if scope.FolderOnlyHost || scope.FolderCount != 0 || scope.FolderTaskCount != 0 {
				t.Fatalf("scratch scope = %+v, want no selected folders and not folder-only", scope)
			}
			if !reflect.DeepEqual(scope.Locations, []string{taskDeleteScopeLocationHost}) {
				t.Fatalf("scratch locations = %v, want host", scope.Locations)
			}
			wantCounts := map[string]int{string(testCase.executorType): 1}
			if !reflect.DeepEqual(scope.CleanupExecutorCounts, wantCounts) {
				t.Fatalf("scratch cleanup counts = %v, want %v", scope.CleanupExecutorCounts, wantCounts)
			}
		})
	}
}

func testTaskDeleteScopeExecutorKinds(
	t *testing.T,
	svc *Service,
	repo taskDeleteScopeSummaryRepository,
	localDockerProfile, pluginProfile *models.ExecutorProfile,
) {
	t.Helper()
	seedTaskDeleteScopeTask(t, repo, "scope-local-docker", "", localDockerProfile, "")
	addTaskDeleteScopeRepository(t, repo, "scope-local-docker", "scope-docker-repo", "Docker repository", "", "main")
	seedTaskDeleteScopeTask(t, repo, "scope-plugin-remote", "", pluginProfile, "")
	addTaskDeleteScopeRepository(t, repo, "scope-plugin-remote", "scope-plugin-repo", "Plugin repository", "plugin-branch", "main")
	seedTaskDeleteScopeTask(t, repo, "scope-unknown-executor", "", nil, "")
	addTaskDeleteScopeRepository(t, repo, "scope-unknown-executor", "scope-unknown-repo", "Unknown repository", "", "main")
	executorKinds := getTaskDeleteScope(t, svc, []string{"scope-local-docker", "scope-plugin-remote", "scope-unknown-executor"}, false, DeleteTaskOptions{})
	if !reflect.DeepEqual(executorKinds.Locations, []string{"host_container", "remote"}) {
		t.Fatalf("executor locations = %v, want host_container and remote", executorKinds.Locations)
	}
	wantCounts := map[string]int{"local_docker": 1, "plugin_remote": 1}
	if !reflect.DeepEqual(executorKinds.CleanupExecutorCounts, wantCounts) {
		t.Fatalf("executor cleanup counts = %v, want %v", executorKinds.CleanupExecutorCounts, wantCounts)
	}
	if executorKinds.Task != nil {
		t.Fatalf("multi-root task context = %+v, want nil", executorKinds.Task)
	}
	unknown := getTaskDeleteScope(t, svc, []string{"scope-unknown-executor"}, false, DeleteTaskOptions{})
	if unknown.Task == nil || unknown.Task.ExecutorType != "" || unknown.Task.Location != "" {
		t.Fatalf("unknown executor context = %+v, want absent executor and location", unknown.Task)
	}
	localDocker := getTaskDeleteScope(t, svc, []string{"scope-local-docker"}, false, DeleteTaskOptions{})
	if localDocker.Task == nil || len(localDocker.Task.Repositories) != 1 ||
		localDocker.Task.Repositories[0].Branch != "main" {
		t.Fatalf("base branch fallback context = %+v, want repository base branch", localDocker.Task)
	}
}

func testTaskDeleteScopeCascadeSummary(
	t *testing.T,
	svc *Service,
	repo taskDeleteScopeSummaryRepository,
	worktreeProfile *models.ExecutorProfile,
) {
	t.Helper()
	seedTaskDeleteScopeTask(t, repo, "scope-cascade-root", "", worktreeProfile, "")
	addTaskDeleteScopeFolder(t, repo, "scope-cascade-root", "/missing/cascade-root", "root")
	seedTaskDeleteScopeTask(t, repo, "scope-cascade-repo", "scope-cascade-root", worktreeProfile, "")
	addTaskDeleteScopeRepository(t, repo, "scope-cascade-repo", "scope-cascade-child-repo", "Cascade repository", "", "main")
	cascade := getTaskDeleteScope(t, svc, []string{"scope-cascade-root"}, true, DeleteTaskOptions{})
	if cascade.FolderOnlyHost || cascade.Task == nil || cascade.Task.ExecutorType != string(models.ExecutorTypeWorktree) {
		t.Fatalf("cascade scope = %+v, want root context retained and folder-only false", cascade)
	}
	if cascade.FolderTaskCount != 1 || !reflect.DeepEqual(cascade.CleanupExecutorCounts, map[string]int{"worktree": 1}) {
		t.Fatalf("cascade aggregates = folder tasks %d, cleanup %v", cascade.FolderTaskCount, cascade.CleanupExecutorCounts)
	}

	seedTaskDeleteScopeTask(t, repo, "scope-inherited-parent", "", worktreeProfile, "")
	addTaskDeleteScopeFolder(t, repo, "scope-inherited-parent", "/missing/inherited", "parent")
	seedTaskDeleteScopeTask(t, repo, "scope-inherited-child", "scope-inherited-parent", worktreeProfile, "inherit_parent")
	inherited := getTaskDeleteScope(t, svc, []string{"scope-inherited-child"}, false, DeleteTaskOptions{})
	if inherited.FolderOnlyHost || inherited.FolderTaskCount != 0 || len(inherited.CleanupExecutorCounts) != 0 {
		t.Fatalf("inherited scope = %+v, want no folder-only or executor cleanup count", inherited)
	}
}

func testTaskDeleteScopeFolderCap(
	t *testing.T,
	svc *Service,
	repo taskDeleteScopeSummaryRepository,
	localProfile *models.ExecutorProfile,
) {
	t.Helper()
	bulkFolderTaskIDs := make([]string, 0, 12)
	for i := 0; i < 12; i++ {
		taskID := fmt.Sprintf("scope-cap-%02d", i)
		seedTaskDeleteScopeTask(t, repo, taskID, "", localProfile, "")
		path := fmt.Sprintf("/missing/cap-%02d", i)
		if i == 11 {
			path = "/missing/./cap-00"
		}
		addTaskDeleteScopeFolder(t, repo, taskID, path, taskID)
		bulkFolderTaskIDs = append(bulkFolderTaskIDs, taskID)
	}
	capped := getTaskDeleteScope(t, svc, bulkFolderTaskIDs, false, DeleteTaskOptions{})
	if !capped.FolderOnlyHost || capped.FolderCount != 11 || capped.FolderTaskCount != 12 || len(capped.Folders) != 10 {
		t.Fatalf("capped folder scope = folder-only %v, paths %d/%d, tasks %d; want true, 10/11, 12", capped.FolderOnlyHost, len(capped.Folders), capped.FolderCount, capped.FolderTaskCount)
	}
}

func seedTaskDeleteScopeExecutor(
	t *testing.T,
	repo interface {
		CreateExecutor(context.Context, *models.Executor) error
		CreateExecutorProfile(context.Context, *models.ExecutorProfile) error
	},
	id, name string,
	typ models.ExecutorType,
) *models.ExecutorProfile {
	t.Helper()
	ctx := context.Background()
	executorID := "executor-" + id
	if err := repo.CreateExecutor(ctx, &models.Executor{ID: executorID, Name: name, Type: typ, Status: models.ExecutorStatusActive}); err != nil {
		t.Fatalf("create executor %s: %v", id, err)
	}
	profile := &models.ExecutorProfile{ID: "profile-" + id, ExecutorID: executorID, Name: name + " profile"}
	if err := repo.CreateExecutorProfile(ctx, profile); err != nil {
		t.Fatalf("create executor profile %s: %v", id, err)
	}
	return profile
}

func seedTaskDeleteScopeTask(t *testing.T, repo interface {
	CreateWorkspace(context.Context, *models.Workspace) error
	CreateWorkflow(context.Context, *models.Workflow) error
	CreateTask(context.Context, *models.Task) error
	GetTask(context.Context, string) (*models.Task, error)
	UpdateTask(context.Context, *models.Task) error
}, id, parentID string, profile *models.ExecutorProfile, workspaceMode string) {
	t.Helper()
	seedTaskDeletePreflightTask(t, repo, id, parentID, false)
	task, err := repo.GetTask(context.Background(), id)
	if err != nil {
		t.Fatalf("get task %s: %v", id, err)
	}
	task.Metadata = make(map[string]interface{})
	if profile != nil {
		task.Metadata[models.MetaKeyExecutorProfileID] = profile.ID
		task.Metadata[models.MetaKeyExecutorID] = profile.ExecutorID
	}
	if workspaceMode != "" {
		task.Metadata["workspace"] = map[string]interface{}{"mode": workspaceMode}
	}
	if err := repo.UpdateTask(context.Background(), task); err != nil {
		t.Fatalf("update task %s metadata: %v", id, err)
	}
}

func addTaskDeleteScopeFolder(t *testing.T, repo interface {
	CreateWorkspaceSourceBatch(context.Context, *models.WorkspaceSourceBatch) error
}, taskID, path, name string) {
	t.Helper()
	if err := repo.CreateWorkspaceSourceBatch(context.Background(), &models.WorkspaceSourceBatch{
		TaskID:  taskID,
		Sources: []models.WorkspaceSource{{Folder: &models.TaskWorkspaceFolder{LocalPath: path, DisplayName: name}}},
	}); err != nil {
		t.Fatalf("add folder %s to %s: %v", path, taskID, err)
	}
}

func addTaskDeleteScopeRepository(t *testing.T, repo interface {
	CreateRepository(context.Context, *models.Repository) error
	CreateTaskRepository(context.Context, *models.TaskRepository) error
}, taskID, repositoryID, name, checkoutBranch, baseBranch string) {
	t.Helper()
	ctx := context.Background()
	if err := repo.CreateRepository(ctx, &models.Repository{
		ID: repositoryID, WorkspaceID: "ws-preflight", Name: name, SourceType: "local", LocalPath: "/missing/repository",
	}); err != nil {
		t.Fatalf("create repository %s: %v", repositoryID, err)
	}
	if err := repo.CreateTaskRepository(ctx, &models.TaskRepository{
		ID: "task-" + repositoryID, TaskID: taskID, RepositoryID: repositoryID,
		CheckoutBranch: checkoutBranch, BaseBranch: baseBranch,
	}); err != nil {
		t.Fatalf("attach repository %s to %s: %v", repositoryID, taskID, err)
	}
}

func getTaskDeleteScope(
	t *testing.T,
	svc *Service,
	taskIDs []string,
	cascade bool,
	options DeleteTaskOptions,
) taskDeleteScopeTestView {
	t.Helper()
	result, err := svc.TaskDeletePreflightWithOptions(taskDeletePreflightHumanContext(), taskIDs, cascade, options)
	if err != nil {
		t.Fatalf("TaskDeletePreflightWithOptions(%v): %v", taskIDs, err)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal preflight result: %v", err)
	}
	var response struct {
		Scope *taskDeleteScopeTestView `json:"scope"`
	}
	if err := json.Unmarshal(encoded, &response); err != nil {
		t.Fatalf("decode preflight result: %v", err)
	}
	if response.Scope == nil {
		t.Fatalf("preflight result has no scope: %s", encoded)
	}
	return *response.Scope
}
