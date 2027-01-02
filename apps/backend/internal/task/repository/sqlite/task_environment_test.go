package sqlite

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
)

func TestSpriteNamesInUseIgnoresRetiredTaskEnvironments(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	workspaceID := "workspace-sprite-use"
	seedWorkspace(t, repo, workspaceID)
	for _, taskID := range []string{"task-sprite-active", "task-sprite-retired"} {
		if err := repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: workspaceID, Title: taskID}); err != nil {
			t.Fatalf("CreateTask: %v", err)
		}
	}
	for _, env := range []*models.TaskEnvironment{
		{ID: "env-sprite-active", TaskID: "task-sprite-active", ExecutorType: string(models.ExecutorTypeSprites), Status: models.TaskEnvironmentStatusReady, SandboxID: "kandev-active"},
		{ID: "env-sprite-retired", TaskID: "task-sprite-retired", ExecutorType: string(models.ExecutorTypeSprites), Status: models.TaskEnvironmentStatusReady, SandboxID: "kandev-retired"},
	} {
		if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
			t.Fatalf("CreateTaskEnvironment: %v", err)
		}
	}
	retiredAt := time.Now().UTC()
	if _, err := repo.db.ExecContext(ctx, `UPDATE task_environments SET retired_at = ? WHERE id = ?`, retiredAt, "env-sprite-retired"); err != nil {
		t.Fatalf("retire task environment: %v", err)
	}

	got, err := repo.SpriteNamesInUse(ctx, []string{"kandev-active", "kandev-retired", "kandev-absent"})
	if err != nil {
		t.Fatalf("SpriteNamesInUse: %v", err)
	}
	if !got["kandev-active"] || got["kandev-retired"] || got["kandev-absent"] {
		t.Fatalf("SpriteNamesInUse = %#v, want only active task environment", got)
	}

	empty, err := repo.SpriteNamesInUse(ctx, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("SpriteNamesInUse(empty) = %#v, %v, want empty map and nil error", empty, err)
	}
}

func TestTaskEnvironmentSpritesTokenSecretReferencePersists(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-sprites-secret")
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-sprites-secret", WorkspaceID: "workspace-sprites-secret", Title: "Task"}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	env := &models.TaskEnvironment{
		ID: "env-sprites-secret", TaskID: "task-sprites-secret",
		ExecutorType: string(models.ExecutorTypeSprites), Status: models.TaskEnvironmentStatusCreating,
		MaterializationSessionID: "session-sprites-secret", SpritesTokenSecretID: "launch-secret",
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}
	assertSpritesTokenSecretID := func(want string) {
		t.Helper()
		got, err := repo.GetTaskEnvironment(ctx, env.ID)
		if err != nil {
			t.Fatalf("GetTaskEnvironment: %v", err)
		}
		if got.SpritesTokenSecretID != want {
			t.Fatalf("SpritesTokenSecretID = %q, want %q", got.SpritesTokenSecretID, want)
		}
	}
	assertSpritesTokenSecretID("launch-secret")

	env.SpritesTokenSecretID = "materialized-secret"
	if err := repo.FinalizeTaskEnvironmentMaterialization(ctx, env, nil, env.MaterializationSessionID); err != nil {
		t.Fatalf("FinalizeTaskEnvironmentMaterialization: %v", err)
	}
	assertSpritesTokenSecretID("materialized-secret")

	env, err := repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment before update: %v", err)
	}
	env.SpritesTokenSecretID = "updated-secret"
	if err := repo.UpdateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("UpdateTaskEnvironment: %v", err)
	}
	assertSpritesTokenSecretID("updated-secret")
}

func TestTaskEnvironmentSpritesTokenSecretReferencePostgres(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init postgres schema: %v", err)
	}
	ctx := context.Background()
	seedPostgresTask(t, repo, "task-sprites-secret-pg")
	env := &models.TaskEnvironment{
		ID: "env-sprites-secret-pg", TaskID: "task-sprites-secret-pg",
		ExecutorType: string(models.ExecutorTypeSprites), Status: models.TaskEnvironmentStatusReady,
		SpritesTokenSecretID: "launch-secret-pg",
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}
	got, err := repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment: %v", err)
	}
	if got.SpritesTokenSecretID != env.SpritesTokenSecretID {
		t.Fatalf("SpritesTokenSecretID = %q, want %q", got.SpritesTokenSecretID, env.SpritesTokenSecretID)
	}
}

func TestTaskEnvironmentsAgentExecutionIDMigrationPreservesSpritesTokenSecretID(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-sprites-secret-rebuild")
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-sprites-secret-rebuild", WorkspaceID: "workspace-sprites-secret-rebuild", Title: "Task"}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	env := &models.TaskEnvironment{
		ID: "env-sprites-secret-rebuild", TaskID: "task-sprites-secret-rebuild",
		ExecutorType: string(models.ExecutorTypeSprites), Status: models.TaskEnvironmentStatusReady,
		SpritesTokenSecretID: "rebuild-secret",
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}
	for _, column := range []string{
		"repository_id TEXT DEFAULT ''",
		"worktree_id TEXT DEFAULT ''",
		"worktree_path TEXT DEFAULT ''",
		"worktree_branch TEXT DEFAULT ''",
	} {
		if _, err := repo.db.Exec(`ALTER TABLE task_environments ADD COLUMN ` + column); err != nil {
			t.Fatalf("restore legacy %s column: %v", column, err)
		}
	}
	if _, err := repo.db.Exec(`ALTER TABLE task_environments ADD COLUMN agent_execution_id TEXT DEFAULT ''`); err != nil {
		t.Fatalf("restore legacy agent_execution_id column: %v", err)
	}
	if err := repo.migrateTaskEnvironmentsRemoveAgentExecutionID(); err != nil {
		t.Fatalf("migrateTaskEnvironmentsRemoveAgentExecutionID: %v", err)
	}
	got, err := repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment after migration: %v", err)
	}
	if got.SpritesTokenSecretID != env.SpritesTokenSecretID {
		t.Fatalf("SpritesTokenSecretID after migration = %q, want %q", got.SpritesTokenSecretID, env.SpritesTokenSecretID)
	}
}

func TestDeleteTaskEnvironmentMissingReturnsSentinel(t *testing.T) {
	repo := newRepoForHealTests(t)

	err := repo.DeleteTaskEnvironment(context.Background(), "missing-environment")

	if !errors.Is(err, ErrTaskEnvironmentNotFound) {
		t.Fatalf("DeleteTaskEnvironment error = %v, want ErrTaskEnvironmentNotFound", err)
	}
}

func TestTaskEnvironmentRepoUpdateDeleteAndBulkCleanup(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-task-environment-crud")
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-environment-crud", WorkspaceID: "workspace-task-environment-crud", Title: "Task"}); err != nil {
		t.Fatal(err)
	}
	for _, repositoryID := range []string{"environment-repo-one", "environment-repo-two"} {
		if err := repo.CreateRepository(ctx, &models.Repository{ID: repositoryID, WorkspaceID: "workspace-task-environment-crud", Name: repositoryID}); err != nil {
			t.Fatal(err)
		}
	}
	environment := &models.TaskEnvironment{ID: "task-environment-crud", TaskID: "task-environment-crud", ExecutorType: string(models.ExecutorTypeLocal), Status: models.TaskEnvironmentStatusReady}
	if err := repo.CreateTaskEnvironment(ctx, environment); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}
	seedForMsgTest(t, repo, "task-environment-crud", "session-environment-crud", "turn-environment-crud")
	if _, err := repo.db.Exec(`UPDATE task_sessions SET task_environment_id = ? WHERE id = ?`, environment.ID, "session-environment-crud"); err != nil {
		t.Fatal(err)
	}
	for index, repositoryID := range []string{"environment-repo-one", "environment-repo-two"} {
		if err := repo.CreateTaskEnvironmentRepo(ctx, &models.TaskEnvironmentRepo{
			ID: "env-link-" + repositoryID, TaskEnvironmentID: environment.ID, RepositoryID: repositoryID,
			Position: index, WorktreeBranch: "main", WorktreeSourceClonePath: "/managed/source",
			WorktreeSourceCommonDir: "/managed/source/.git",
		}); err != nil {
			t.Fatalf("CreateTaskEnvironmentRepo: %v", err)
		}
	}
	links, err := repo.ListTaskEnvironmentRepos(ctx, environment.ID)
	if err != nil || len(links) != 2 {
		t.Fatalf("ListTaskEnvironmentRepos = %+v, %v", links, err)
	}
	if links[0].WorktreeSourceClonePath != "/managed/source" || links[0].WorktreeSourceCommonDir != "/managed/source/.git" {
		t.Fatalf("source clone metadata was not persisted: %+v", links[0])
	}
	mergedAt := time.Date(2026, time.July, 8, 9, 10, 11, 0, time.UTC)
	links[0].BranchSlug = "feature"
	links[0].WorktreeBranch = "feature/updated"
	links[0].Status = "merged"
	links[0].MergedAt = &mergedAt
	if err := repo.UpdateTaskEnvironmentRepo(ctx, links[0]); err != nil {
		t.Fatalf("UpdateTaskEnvironmentRepo: %v", err)
	}
	if err := repo.UpdateTaskEnvironmentRepo(ctx, &models.TaskEnvironmentRepo{ID: "missing"}); err == nil {
		t.Fatal("UpdateTaskEnvironmentRepo accepted missing row")
	}
	links, err = repo.ListTaskEnvironmentRepos(ctx, environment.ID)
	if err != nil || links[0].WorktreeBranch != "feature/updated" || links[0].MergedAt == nil {
		t.Fatalf("updated environment repo = %+v, %v", links, err)
	}
	if err := repo.UpdateTaskSessionWorktreeBranch(ctx, "session-environment-crud", "feature/all"); err != nil {
		t.Fatalf("UpdateTaskSessionWorktreeBranch: %v", err)
	}
	branches, err := repo.ListSessionsWithBranches(ctx)
	if err != nil || len(branches) != 1 || branches[0].SessionID != "session-environment-crud" || branches[0].Branch != "feature/all" {
		t.Fatalf("ListSessionsWithBranches = %+v, %v", branches, err)
	}
	if err := repo.DeleteTaskEnvironmentRepo(ctx, links[0].ID); err != nil {
		t.Fatalf("DeleteTaskEnvironmentRepo: %v", err)
	}
	if err := repo.DeleteTaskEnvironmentRepo(ctx, links[0].ID); err == nil {
		t.Fatal("second DeleteTaskEnvironmentRepo returned nil")
	}
	if err := repo.DeleteTaskEnvironmentReposByEnv(ctx, environment.ID); err != nil {
		t.Fatalf("DeleteTaskEnvironmentReposByEnv: %v", err)
	}
	links, err = repo.ListTaskEnvironmentRepos(ctx, environment.ID)
	if err != nil || len(links) != 0 {
		t.Fatalf("links after bulk cleanup = %+v, %v", links, err)
	}
	if err := repo.DeleteTaskEnvironmentsByTask(ctx, environment.TaskID); err != nil {
		t.Fatalf("DeleteTaskEnvironmentsByTask: %v", err)
	}
	if got, err := repo.GetTaskEnvironmentByTaskID(ctx, environment.TaskID); err != nil || got != nil {
		t.Fatalf("environment after bulk delete = %+v, %v", got, err)
	}
}

func TestGetTaskEnvironmentMissingReturnsSentinel(t *testing.T) {
	repo := newRepoForHealTests(t)

	_, err := repo.GetTaskEnvironment(context.Background(), "missing-environment")

	if !errors.Is(err, ErrTaskEnvironmentNotFound) {
		t.Fatalf("GetTaskEnvironment error = %v, want ErrTaskEnvironmentNotFound", err)
	}
}

func TestSetTaskEnvironmentTaskDirNameIfEmptyClaimsOnce(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	workspaceID := "workspace-task-environment-task-dir"
	taskID := "task-environment-task-dir"
	seedWorkspace(t, repo, workspaceID)
	if err := repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: workspaceID, Title: "Task"}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	env := &models.TaskEnvironment{
		ID:           "env-task-dir",
		TaskID:       taskID,
		ExecutorType: string(models.ExecutorTypeWorktree),
		Status:       models.TaskEnvironmentStatusCreating,
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}

	claimed, err := repo.SetTaskEnvironmentTaskDirNameIfEmpty(ctx, env.ID, "task-root_abc")
	if err != nil {
		t.Fatalf("SetTaskEnvironmentTaskDirNameIfEmpty: %v", err)
	}
	if !claimed {
		t.Fatal("first task directory claim = false, want true")
	}
	claimed, err = repo.SetTaskEnvironmentTaskDirNameIfEmpty(ctx, env.ID, "other-root_def")
	if err != nil {
		t.Fatalf("second SetTaskEnvironmentTaskDirNameIfEmpty: %v", err)
	}
	if claimed {
		t.Fatal("second task directory claim = true, want false")
	}
	persisted, err := repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment: %v", err)
	}
	if persisted.TaskDirName != "task-root_abc" {
		t.Fatalf("persisted TaskDirName = %q, want task-root_abc", persisted.TaskDirName)
	}
}

func TestUpdateTaskEnvironmentDoesNotClearTaskDirNameFromStaleWriter(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	workspaceID := "workspace-task-environment-stale-task-dir"
	taskID := "task-environment-stale-task-dir"
	seedWorkspace(t, repo, workspaceID)
	if err := repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: workspaceID, Title: "Task"}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	env := &models.TaskEnvironment{
		ID:           "env-stale-task-dir",
		TaskID:       taskID,
		ExecutorType: string(models.ExecutorTypeLocal),
		Status:       models.TaskEnvironmentStatusReady,
		TaskDirName:  "canonical-root_abc",
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}

	stale := *env
	stale.TaskDirName = ""
	stale.WorkspacePath = "/workspace/canonical-root_abc/repo"
	if err := repo.UpdateTaskEnvironment(ctx, &stale); err != nil {
		t.Fatalf("UpdateTaskEnvironment: %v", err)
	}
	persisted, err := repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment: %v", err)
	}
	if persisted.TaskDirName != env.TaskDirName {
		t.Fatalf("stale update cleared TaskDirName = %q, want %q", persisted.TaskDirName, env.TaskDirName)
	}

	later := *persisted
	later.TaskDirName = "later-root_def"
	if err := repo.UpdateTaskEnvironment(ctx, &later); err != nil {
		t.Fatalf("UpdateTaskEnvironment with later name: %v", err)
	}
	persisted, err = repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment after later update: %v", err)
	}
	if persisted.TaskDirName != env.TaskDirName {
		t.Fatalf("later update replaced TaskDirName = %q, want %q", persisted.TaskDirName, env.TaskDirName)
	}
}

// @covers AC-TASKS-DETACHED-WORKSPACE-CONTINUITY-001.4
func TestTransferTaskEnvironmentAdvancesGenerationAndHonorsCleanupBarrier(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-environment-transfer")
	for _, taskID := range []string{"owner-a", "owner-b", "owner-c"} {
		if err := repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: "workspace-environment-transfer", Title: taskID}); err != nil {
			t.Fatalf("CreateTask(%s): %v", taskID, err)
		}
	}
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: "environment-transfer", TaskID: "owner-a", ExecutorType: string(models.ExecutorTypeLocal),
		Status: models.TaskEnvironmentStatusReady,
	}); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}

	if err := repo.TransferTaskEnvironmentOwnership(ctx, "environment-transfer", "owner-a", 1, "owner-b"); err != nil {
		t.Fatalf("TransferTaskEnvironmentOwnership: %v", err)
	}
	transferred, err := repo.GetTaskEnvironment(ctx, "environment-transfer")
	if err != nil {
		t.Fatalf("GetTaskEnvironment: %v", err)
	}
	if transferred.TaskID != "owner-b" || transferred.OwnershipGeneration != 2 {
		t.Fatalf("transferred environment = owner %q generation %d; want owner-b, 2", transferred.TaskID, transferred.OwnershipGeneration)
	}
	if err := repo.TransferTaskEnvironmentOwnership(ctx, "environment-transfer", "owner-a", 1, "owner-c"); err == nil {
		t.Fatal("stale ownership retry transferred the current generation")
	}

	if err := repo.CreateTaskResourceCleanupJob(ctx, &models.TaskResourceCleanupJob{
		ID: "cleanup-owner-b", OperationID: "delete:owner-b", TaskID: "owner-b",
		Trigger: models.TaskResourceCleanupTriggerDelete, State: models.TaskResourceCleanupStatePending,
	}); err != nil {
		t.Fatalf("CreateTaskResourceCleanupJob: %v", err)
	}
	if err := repo.TransferTaskEnvironmentOwnership(ctx, "environment-transfer", "owner-b", 2, "owner-c"); err == nil {
		t.Fatal("TransferTaskEnvironmentOwnership succeeded through active cleanup barrier")
	}
	current, err := repo.GetTaskEnvironment(ctx, "environment-transfer")
	if err != nil {
		t.Fatalf("GetTaskEnvironment after rejected transfer: %v", err)
	}
	if current.TaskID != "owner-b" || current.OwnershipGeneration != 2 {
		t.Fatalf("environment after rejected transfer = owner %q generation %d; want owner-b, 2", current.TaskID, current.OwnershipGeneration)
	}
}

func TestClaimTaskEnvironmentResetBlocksOwnershipTransferUntilReleased(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-environment-reset-claim")
	for _, taskID := range []string{"reset-owner", "reset-borrower"} {
		if err := repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: "workspace-environment-reset-claim", Title: taskID}); err != nil {
			t.Fatalf("CreateTask(%s): %v", taskID, err)
		}
	}
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: "environment-reset-claim", TaskID: "reset-owner", ExecutorType: string(models.ExecutorTypeLocal),
		Status: models.TaskEnvironmentStatusReady,
	}); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}

	jobID, err := repo.ClaimTaskEnvironmentReset(ctx, "reset-owner", "environment-reset-claim", 1, "reset:operation")
	if err != nil {
		t.Fatalf("ClaimTaskEnvironmentReset: %v", err)
	}
	if err := repo.TransferTaskEnvironmentOwnership(ctx, "environment-reset-claim", "reset-owner", 1, "reset-borrower"); err == nil {
		t.Fatal("TransferTaskEnvironmentOwnership succeeded while reset claim was active")
	}
	if err := repo.ReleaseTaskEnvironmentReset(ctx, jobID, models.TaskResourceCleanupStateSucceeded, ""); err != nil {
		t.Fatalf("ReleaseTaskEnvironmentReset: %v", err)
	}
	if err := repo.TransferTaskEnvironmentOwnership(ctx, "environment-reset-claim", "reset-owner", 1, "reset-borrower"); err != nil {
		t.Fatalf("TransferTaskEnvironmentOwnership after release: %v", err)
	}
}

func TestTaskEnvironment_PersistsDockerBootstrapNonceReference(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-docker-bootstrap")
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-docker-bootstrap", WorkspaceID: "workspace-docker-bootstrap", Title: "Docker bootstrap"}); err != nil {
		t.Fatal(err)
	}
	env := &models.TaskEnvironment{
		ID:                                "env-docker-bootstrap",
		TaskID:                            "task-docker-bootstrap",
		ExecutorType:                      string(models.ExecutorTypeLocalDocker),
		Status:                            models.TaskEnvironmentStatusReady,
		ContainerID:                       "container-1",
		ContainerBootstrapNonceSecretID:   "bootstrap-secret-1",
		ContainerControlAuthTokenSecretID: "container-control-secret-1",
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}

	got, err := repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment: %v", err)
	}
	if got.ContainerBootstrapNonceSecretID != "bootstrap-secret-1" {
		t.Fatalf("bootstrap nonce secret = %q, want bootstrap-secret-1", got.ContainerBootstrapNonceSecretID)
	}
	if got.ContainerControlAuthTokenSecretID != "container-control-secret-1" {
		t.Fatalf("container control secret = %q, want container-control-secret-1", got.ContainerControlAuthTokenSecretID)
	}

	got.ContainerBootstrapNonceSecretID = "bootstrap-secret-2"
	got.ContainerControlAuthTokenSecretID = "container-control-secret-2"
	if err := repo.UpdateTaskEnvironment(ctx, got); err != nil {
		t.Fatalf("UpdateTaskEnvironment: %v", err)
	}
	got, err = repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment after update: %v", err)
	}
	if got.ContainerBootstrapNonceSecretID != "bootstrap-secret-2" {
		t.Fatalf("updated bootstrap nonce secret = %q, want bootstrap-secret-2", got.ContainerBootstrapNonceSecretID)
	}
	if got.ContainerControlAuthTokenSecretID != "container-control-secret-2" {
		t.Fatalf("updated container control secret = %q, want container-control-secret-2", got.ContainerControlAuthTokenSecretID)
	}
}

func TestFinalizeTaskEnvironmentMaterializationPublishesInventoryAtomically(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-finalize-environment")
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-finalize-environment", WorkspaceID: "workspace-finalize-environment", Title: "Finalize environment"}); err != nil {
		t.Fatal(err)
	}
	env := &models.TaskEnvironment{
		ID:                       "env-finalize",
		TaskID:                   "task-finalize-environment",
		ExecutorType:             string(models.ExecutorTypeWorktree),
		Status:                   models.TaskEnvironmentStatusCreating,
		MaterializationSessionID: "session-materializer",
		TaskDirName:              "claimed-root_abc",
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}
	env.Status = models.TaskEnvironmentStatusReady
	env.MaterializationSessionID = ""
	env.WorkspacePath = "/tasks/task-finalize/repo"
	env.TaskDirName = "stale-materializer-root_def"
	if err := repo.FinalizeTaskEnvironmentMaterialization(ctx, env, []*models.TaskEnvironmentRepo{{
		RepositoryID: "repository-1", WorktreeID: "worktree-1", WorktreePath: env.WorkspacePath, WorktreeBranch: "feature/finalize",
	}}, "session-materializer"); err != nil {
		t.Fatalf("FinalizeTaskEnvironmentMaterialization: %v", err)
	}

	persisted, err := repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment: %v", err)
	}
	if persisted.Status != models.TaskEnvironmentStatusReady || persisted.MaterializationSessionID != "" {
		t.Fatalf("environment = status %q owner %q, want ready with no owner", persisted.Status, persisted.MaterializationSessionID)
	}
	if persisted.TaskDirName != "claimed-root_abc" {
		t.Fatalf("finalize replaced claimed TaskDirName = %q, want claimed-root_abc", persisted.TaskDirName)
	}
	if len(persisted.Repos) != 1 || persisted.Repos[0].WorktreeID != "worktree-1" {
		t.Fatalf("canonical inventory = %#v, want one finalized repository", persisted.Repos)
	}
}

func TestFinalizeTaskEnvironmentMaterializationAllowsEmptyInventoryForRepoLessTask(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-finalize-repoless")
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-finalize-repoless", WorkspaceID: "workspace-finalize-repoless", Title: "Repo-less"}); err != nil {
		t.Fatal(err)
	}
	env := &models.TaskEnvironment{
		ID:                       "env-finalize-repoless",
		TaskID:                   "task-finalize-repoless",
		ExecutorType:             string(models.ExecutorTypeLocal),
		Status:                   models.TaskEnvironmentStatusCreating,
		MaterializationSessionID: "session-materializer-repoless",
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}

	env.Status = models.TaskEnvironmentStatusReady
	env.MaterializationSessionID = ""
	if err := repo.FinalizeTaskEnvironmentMaterialization(ctx, env, nil, "session-materializer-repoless"); err != nil {
		t.Fatalf("FinalizeTaskEnvironmentMaterialization: %v", err)
	}

	persisted, err := repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment: %v", err)
	}
	if persisted.Status != models.TaskEnvironmentStatusReady || persisted.MaterializationSessionID != "" {
		t.Fatalf("environment = status %q owner %q, want ready with no owner", persisted.Status, persisted.MaterializationSessionID)
	}
	if len(persisted.Repos) != 0 {
		t.Fatalf("canonical inventory = %#v, want empty for repo-less task", persisted.Repos)
	}
}

func TestPersistTaskEnvironmentTransitionReconcilesInventoryAtomically(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-transition")
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-transition", WorkspaceID: "workspace-transition", Title: "transition"}); err != nil {
		t.Fatal(err)
	}
	env := &models.TaskEnvironment{
		ID: "env-transition", TaskID: "task-transition", ExecutorType: string(models.ExecutorTypeLocal),
		Status: models.TaskEnvironmentStatusReady, WorkspacePath: "/workspace/old", TaskDirName: "claimed-transition-root",
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}
	for _, row := range []*models.TaskEnvironmentRepo{
		{ID: "keep", TaskEnvironmentID: env.ID, RepositoryID: "repo-keep", BranchSlug: "main", WorktreeID: "wt-old"},
		{ID: "remove", TaskEnvironmentID: env.ID, RepositoryID: "repo-remove", BranchSlug: "old", WorktreeID: "wt-remove"},
	} {
		if err := repo.CreateTaskEnvironmentRepo(ctx, row); err != nil {
			t.Fatalf("CreateTaskEnvironmentRepo: %v", err)
		}
	}

	env.ExecutorType = string(models.ExecutorTypeWorktree)
	env.WorkspacePath = "/workspace/new"
	env.TaskDirName = "stale-transition-root"
	if err := repo.PersistTaskEnvironmentTransition(ctx, env, []*models.TaskEnvironmentRepo{{
		RepositoryID: "repo-keep", BranchSlug: "main", WorktreeID: "wt-new", WorktreePath: "/workspace/new/repo",
		WorktreeBranchOwner: "kandev", WorktreeIntegrationRef: "develop",
	}}, true); err != nil {
		t.Fatalf("PersistTaskEnvironmentTransition: %v", err)
	}

	persisted, err := repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment: %v", err)
	}
	if persisted.ExecutorType != string(models.ExecutorTypeWorktree) || persisted.WorkspacePath != "/workspace/new" {
		t.Fatalf("environment = %#v, want rebound executor and path", persisted)
	}
	if persisted.TaskDirName != "claimed-transition-root" {
		t.Fatalf("transition replaced claimed TaskDirName = %q, want claimed-transition-root", persisted.TaskDirName)
	}
	if len(persisted.Repos) != 2 {
		t.Fatalf("repository inventory = %#v, want active row plus tombstone", persisted.Repos)
	}
	for _, row := range persisted.Repos {
		if row.ID == "keep" && (row.WorktreeID != "wt-new" || row.WorktreeBranchOwner != "kandev" || row.WorktreeIntegrationRef != "develop") {
			t.Fatalf("kept row = %#v, want refreshed worktree safety metadata", row)
		}
		if row.ID == "remove" && (row.Status != worktreeRepoStatusDeleted || row.DeletedAt == nil) {
			t.Fatalf("removed row = %#v, want deleted tombstone", row)
		}
	}

	env.ExecutorType = string(models.ExecutorTypeLocal)
	env.WorkspacePath = "/workspace/recreated"
	if err := repo.PersistTaskEnvironmentTransition(ctx, env, []*models.TaskEnvironmentRepo{{
		RepositoryID: "repo-remove", BranchSlug: "old", WorktreeID: "wt-recreated",
	}}, true); err != nil {
		t.Fatalf("PersistTaskEnvironmentTransition recreate: %v", err)
	}
	persisted, err = repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment after recreate: %v", err)
	}
	for _, row := range persisted.Repos {
		if row.ID == "remove" && (row.Status != worktreeRepoStatusActive || row.DeletedAt != nil || row.WorktreeID != "wt-recreated") {
			t.Fatalf("recreated row = %#v, want active row", row)
		}
	}
}

func TestPersistTaskEnvironmentTransitionClearsCompactionMetadataOnPhysicalReplacement(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-transition-compaction")
	archivedAt := time.Now().UTC().Add(-time.Hour)
	if err := repo.CreateTask(ctx, &models.Task{
		ID:          "task-transition-compaction",
		WorkspaceID: "workspace-transition-compaction",
		Title:       "transition compaction",
		ArchivedAt:  &archivedAt,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(`UPDATE tasks SET archived_at = ? WHERE id = ?`), archivedAt, "task-transition-compaction"); err != nil {
		t.Fatalf("archive task: %v", err)
	}
	env := &models.TaskEnvironment{
		ID: "env-transition-compaction", TaskID: "task-transition-compaction", ExecutorType: string(models.ExecutorTypeLocal),
		Status: models.TaskEnvironmentStatusReady, WorkspacePath: "/workspace/old",
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}
	compactedAt := time.Now().UTC().Add(-30 * time.Minute)
	if err := repo.CreateTaskEnvironmentRepo(ctx, &models.TaskEnvironmentRepo{
		ID: "compacted-repo", TaskEnvironmentID: env.ID, RepositoryID: "repo-compacted", BranchSlug: "main",
		WorktreeID: "wt-old", WorktreeBranch: "feature/old", WorktreeBranchOwner: "kandev",
		WorktreeIntegrationRef: "main", WorktreeRecoveryHeadSHA: strings.Repeat("a", 40),
		WorktreeBranchCompactedAt: &compactedAt, Status: worktreeRepoStatusDeleted, DeletedAt: &compactedAt,
	}); err != nil {
		t.Fatalf("CreateTaskEnvironmentRepo: %v", err)
	}

	if err := repo.PersistTaskEnvironmentTransition(ctx, env, []*models.TaskEnvironmentRepo{{
		RepositoryID: "repo-compacted", BranchSlug: "main", WorktreeID: "wt-new",
		WorktreePath: "/workspace/new/repo", WorktreeBranch: "feature/new",
		WorktreeBranchOwner: "kandev", WorktreeIntegrationRef: "main",
	}}, true); err != nil {
		t.Fatalf("PersistTaskEnvironmentTransition: %v", err)
	}

	persisted, err := repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment after replacement: %v", err)
	}
	if len(persisted.Repos) != 1 {
		t.Fatalf("repository inventory after replacement = %#v, want one row", persisted.Repos)
	}
	replaced := persisted.Repos[0]
	if replaced.Status != worktreeRepoStatusActive || replaced.DeletedAt != nil || replaced.WorktreeID != "wt-new" {
		t.Fatalf("replaced row = %#v, want active replacement worktree", replaced)
	}
	if replaced.WorktreeRecoveryHeadSHA != "" || replaced.WorktreeBranchCompactedAt != nil {
		t.Fatalf("replaced row kept stale compaction metadata: head=%q compacted_at=%v", replaced.WorktreeRecoveryHeadSHA, replaced.WorktreeBranchCompactedAt)
	}

	if err := repo.PersistTaskEnvironmentTransition(ctx, env, nil, true); err != nil {
		t.Fatalf("PersistTaskEnvironmentTransition tombstone replacement: %v", err)
	}
	var candidateCount int
	if err := repo.db.QueryRowContext(ctx, repo.db.Rebind(`
		SELECT COUNT(1)
		FROM task_environment_repos ter
		INNER JOIN task_environments te ON ter.task_environment_id = te.id
		INNER JOIN tasks t ON te.task_id = t.id
		WHERE ter.worktree_id = ?
		  AND t.archived_at IS NOT NULL
		  AND ter.status = ?
		  AND ter.deleted_at IS NOT NULL
		  AND ter.worktree_branch_owner = ?
		  AND ter.worktree_branch_compacted_at IS NULL
	`), "wt-new", worktreeRepoStatusDeleted, "kandev").Scan(&candidateCount); err != nil {
		t.Fatalf("query archived maintenance candidate predicate: %v", err)
	}
	if candidateCount != 1 {
		t.Fatalf("archived maintenance candidates for replacement = %d, want 1", candidateCount)
	}
}

func TestPersistTaskEnvironmentTransitionUntrackedBranchResumeUpdatesSoleRowInPlace(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	workspaceID := "workspace-untracked-resume"
	taskID := "task-untracked-resume"
	repositoryID := "repo-untracked-resume"
	seedWorkspace(t, repo, workspaceID)
	if err := repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: workspaceID, Title: "untracked-resume"}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := repo.CreateRepository(ctx, &models.Repository{ID: repositoryID, WorkspaceID: workspaceID, Name: "repository"}); err != nil {
		t.Fatalf("CreateRepository: %v", err)
	}
	if err := repo.CreateTaskRepository(ctx, &models.TaskRepository{TaskID: taskID, RepositoryID: repositoryID, BaseBranch: "main"}); err != nil {
		t.Fatalf("CreateTaskRepository: %v", err)
	}
	env := &models.TaskEnvironment{
		ID:            "env-untracked-resume",
		TaskID:        taskID,
		ExecutorType:  string(models.ExecutorTypeLocal),
		Status:        models.TaskEnvironmentStatusReady,
		WorkspacePath: "/workspace/untracked-resume",
		Repos: []*models.TaskEnvironmentRepo{{
			ID:           "canonical",
			RepositoryID: repositoryID,
			BranchSlug:   "main",
			Position:     0,
		}},
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}

	for resume := 0; resume < 2; resume++ {
		if err := repo.PersistTaskEnvironmentTransition(ctx, env, []*models.TaskEnvironmentRepo{{
			RepositoryID: repositoryID,
			Position:     0,
		}}, false); err != nil {
			t.Fatalf("PersistTaskEnvironmentTransition resume %d: %v", resume+1, err)
		}
		persisted, err := repo.GetTaskEnvironment(ctx, env.ID)
		if err != nil {
			t.Fatalf("GetTaskEnvironment resume %d: %v", resume+1, err)
		}
		if len(persisted.Repos) != 1 {
			t.Fatalf("resume %d repos = %#v, want a single canonical row, not a duplicate", resume+1, persisted.Repos)
		}
		row := persisted.Repos[0]
		if row.ID != "canonical" || row.RepositoryID != repositoryID || row.BranchSlug != "main" || row.Status != worktreeRepoStatusActive || row.DeletedAt != nil {
			t.Fatalf("resume %d row = %#v, want the active canonical row with branch preserved", resume+1, row)
		}
	}
}

func TestCreateTaskSessionWithWorkspaceBindingElectsAndAttaches(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-binding")
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-binding", WorkspaceID: "workspace-binding", Title: "binding"}); err != nil {
		t.Fatal(err)
	}

	first := &models.TaskSession{ID: "session-owner", TaskID: "task-binding"}
	candidate := &models.TaskEnvironment{TaskID: "task-binding", ExecutorType: string(models.ExecutorTypeLocal)}
	if err := repo.CreateTaskSessionWithWorkspaceBinding(ctx, first, candidate); err != nil {
		t.Fatalf("bind first session: %v", err)
	}
	if first.TaskEnvironmentID == "" || first.TaskEnvironmentID != candidate.ID {
		t.Fatalf("first binding = %q, candidate = %q", first.TaskEnvironmentID, candidate.ID)
	}
	env, err := repo.GetTaskEnvironment(ctx, first.TaskEnvironmentID)
	if err != nil {
		t.Fatal(err)
	}
	if env.Status != models.TaskEnvironmentStatusCreating || env.MaterializationSessionID != first.ID {
		t.Fatalf("creating environment = %+v", env)
	}

	blocked := &models.TaskSession{ID: "session-blocked", TaskID: "task-binding"}
	err = repo.CreateTaskSessionWithWorkspaceBinding(ctx, blocked, &models.TaskEnvironment{TaskID: "task-binding"})
	if !errors.Is(err, models.ErrWorkspacePreparing) {
		t.Fatalf("second bind error = %v, want preparing", err)
	}
	var preparing *models.WorkspacePreparingError
	if !errors.As(err, &preparing) || preparing.EnvironmentID != first.TaskEnvironmentID {
		t.Fatalf("second bind error = %#v, want the elected environment %q", err, first.TaskEnvironmentID)
	}
	sessions, err := repo.ListTaskSessions(ctx, "task-binding")
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions after blocked bind = %+v, %v", sessions, err)
	}

	env.Status = models.TaskEnvironmentStatusReady
	env.MaterializationSessionID = ""
	if err := repo.UpdateTaskEnvironment(ctx, env); err != nil {
		t.Fatal(err)
	}
	attached := &models.TaskSession{ID: "session-attached", TaskID: "task-binding"}
	if err := repo.CreateTaskSessionWithWorkspaceBinding(ctx, attached, &models.TaskEnvironment{TaskID: "task-binding"}); err != nil {
		t.Fatalf("attach ready environment: %v", err)
	}
	if attached.TaskEnvironmentID != env.ID {
		t.Fatalf("attached environment = %q, want %q", attached.TaskEnvironmentID, env.ID)
	}
}

func TestCreateTaskSessionWithWorkspaceBindingConcurrentElectionHasOneOwner(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-binding-race")
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-binding-race", WorkspaceID: "workspace-binding-race", Title: "binding"}); err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, id := range []string{"session-race-a", "session-race-b"} {
		wg.Add(1)
		go func(sessionID string) {
			defer wg.Done()
			<-start
			errs <- repo.CreateTaskSessionWithWorkspaceBinding(ctx,
				&models.TaskSession{ID: sessionID, TaskID: "task-binding-race"},
				&models.TaskEnvironment{TaskID: "task-binding-race", ExecutorType: string(models.ExecutorTypeLocal)})
		}(id)
	}
	close(start)
	wg.Wait()
	close(errs)

	var succeeded, preparing int
	for err := range errs {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, models.ErrWorkspacePreparing):
			preparing++
		default:
			t.Fatalf("concurrent binding error = %v", err)
		}
	}
	if succeeded != 1 || preparing != 1 {
		t.Fatalf("election results: success=%d preparing=%d, want one each", succeeded, preparing)
	}
	sessions, err := repo.ListTaskSessions(ctx, "task-binding-race")
	if err != nil || len(sessions) != 1 {
		t.Fatalf("persisted sessions = %+v, %v", sessions, err)
	}
}

func TestCreateTaskSessionWithSharedGroupWorkspaceBindingElectsOneMaterializer(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-group-binding")
	for _, taskID := range []string{"task-group-a", "task-group-b"} {
		if err := repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: "workspace-group-binding", Title: taskID}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := repo.db.Exec(`
		CREATE TABLE task_workspace_groups (
			id TEXT PRIMARY KEY,
			materialized_environment_id TEXT NOT NULL DEFAULT '',
			updated_at TIMESTAMP NOT NULL
		);
		CREATE TABLE task_workspace_group_members (
			workspace_group_id TEXT NOT NULL,
			task_id TEXT NOT NULL,
			released_at TIMESTAMP NULL
		);
		INSERT INTO task_workspace_groups (id, updated_at) VALUES ('group-binding', CURRENT_TIMESTAMP);
		INSERT INTO task_workspace_group_members (workspace_group_id, task_id) VALUES
			('group-binding', 'task-group-a'), ('group-binding', 'task-group-b');
	`); err != nil {
		t.Fatalf("seed workspace group: %v", err)
	}

	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, taskID := range []string{"task-group-a", "task-group-b"} {
		wg.Add(1)
		go func(taskID string) {
			defer wg.Done()
			<-start
			errs <- repo.CreateTaskSessionWithSharedGroupWorkspaceBinding(ctx,
				&models.TaskSession{ID: "session-" + taskID, TaskID: taskID},
				&models.TaskEnvironment{TaskID: taskID, ExecutorType: string(models.ExecutorTypeLocal)},
				"group-binding")
		}(taskID)
	}
	close(start)
	wg.Wait()
	close(errs)

	var succeeded, preparing int
	var preparingErr error
	for err := range errs {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, models.ErrWorkspacePreparing):
			preparing++
			preparingErr = err
		default:
			t.Fatalf("concurrent group binding error = %v", err)
		}
	}
	if succeeded != 1 || preparing != 1 {
		t.Fatalf("group election results: success=%d preparing=%d, want one each", succeeded, preparing)
	}
	var environmentID string
	if err := repo.db.Get(&environmentID, `SELECT materialized_environment_id FROM task_workspace_groups WHERE id = 'group-binding'`); err != nil {
		t.Fatal(err)
	}
	if environmentID == "" {
		t.Fatal("shared group has no elected environment")
	}
	// The losing member's refusal names the environment elected for the group,
	// which belongs to the other member task.
	var refusal *models.WorkspacePreparingError
	if !errors.As(preparingErr, &refusal) || refusal.EnvironmentID != environmentID {
		t.Fatalf("losing group bind error = %#v, want the elected environment %q", preparingErr, environmentID)
	}
	var sessionCount int
	if err := repo.db.Get(&sessionCount, `SELECT COUNT(*) FROM task_sessions WHERE task_id IN ('task-group-a', 'task-group-b')`); err != nil {
		t.Fatal(err)
	}
	if sessionCount != 1 {
		t.Fatalf("group sessions = %d, want 1", sessionCount)
	}
	environment, err := repo.GetTaskEnvironment(ctx, environmentID)
	if err != nil {
		t.Fatal(err)
	}
	environment.Status = models.TaskEnvironmentStatusReady
	environment.MaterializationSessionID = ""
	if err := repo.UpdateTaskEnvironment(ctx, environment); err != nil {
		t.Fatal(err)
	}
	follower := &models.TaskSession{ID: "session-group-follower", TaskID: "task-group-b"}
	if err := repo.CreateTaskSessionWithSharedGroupWorkspaceBinding(ctx, follower, &models.TaskEnvironment{
		TaskID: "task-group-b", ExecutorType: string(models.ExecutorTypeLocal),
	}, "group-binding"); err != nil {
		t.Fatalf("bind shared group follower: %v", err)
	}
	if follower.TaskEnvironmentID != environmentID {
		t.Fatalf("follower environment = %q, want %q", follower.TaskEnvironmentID, environmentID)
	}
}

func TestCreateTaskSessionWithSharedGroupWorkspaceBindingDefersEligibleExecutorTransition(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-group-transition")
	for _, taskID := range []string{"task-group-owner", "task-group-child", "task-group-sibling"} {
		if err := repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: "workspace-group-transition", Title: taskID}); err != nil {
			t.Fatalf("create task %s: %v", taskID, err)
		}
	}
	seedSharedWorkspaceGroup(t, repo, "group-transition", "task-group-owner", "task-group-child", "task-group-sibling")

	owner := &models.TaskSession{ID: "session-group-owner", TaskID: "task-group-owner"}
	if err := repo.CreateTaskSession(ctx, owner); err != nil {
		t.Fatalf("create group owner session: %v", err)
	}
	foreign := &models.TaskEnvironment{
		ID:                       "environment-group-owner",
		TaskID:                   owner.TaskID,
		ExecutorType:             "",
		Status:                   models.TaskEnvironmentStatusCreating,
		MaterializationSessionID: owner.ID,
	}
	if err := repo.CreateTaskEnvironment(ctx, foreign); err != nil {
		t.Fatalf("create foreign materialization: %v", err)
	}
	if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(`
		UPDATE task_workspace_groups SET materialized_environment_id = ? WHERE id = ?
	`), foreign.ID, "group-transition"); err != nil {
		t.Fatalf("bind group environment: %v", err)
	}
	sibling := &models.TaskSession{
		ID: "session-group-sibling", TaskID: "task-group-sibling",
		TaskEnvironmentID: foreign.ID, WorkspacePath: "/group/workspace",
	}
	if err := repo.CreateTaskSession(ctx, sibling); err != nil {
		t.Fatalf("create sibling group session: %v", err)
	}

	child := &models.TaskSession{ID: "session-group-child", TaskID: "task-group-child"}
	err := repo.CreateTaskSessionWithSharedGroupWorkspaceBinding(ctx, child, &models.TaskEnvironment{
		TaskID: child.TaskID, ExecutorType: string(models.ExecutorTypeLocalDocker),
	}, "group-transition")
	if err != nil {
		t.Fatalf("create inherited child session before its executor transition: %v", err)
	}
	if child.TaskEnvironmentID != foreign.ID {
		t.Fatalf("child session environment = %q, want inherited %q until launch claims its own environment", child.TaskEnvironmentID, foreign.ID)
	}
	var pointer string
	if err := repo.db.Get(&pointer, `SELECT materialized_environment_id FROM task_workspace_groups WHERE id = 'group-transition'`); err != nil {
		t.Fatal(err)
	}
	if pointer != foreign.ID {
		t.Fatalf("group pointer = %q, want unchanged inherited environment %q", pointer, foreign.ID)
	}
	if environment, err := repo.GetTaskEnvironmentByTaskID(ctx, child.TaskID); err != nil || environment != nil {
		t.Fatalf("child task environment before launch claim = %+v, %v, want none", environment, err)
	}
	childEnvironment, handled, rebound, err := repo.ClaimInheritedTaskEnvironmentTransition(
		ctx, child.TaskID, child.ID, foreign.ID,
		string(models.ExecutorTypeLocalDocker), "docker-child", "profile-child",
	)
	if err != nil || !handled || !rebound || childEnvironment == nil {
		t.Fatalf("claim detached group-member environment = %+v, handled %v rebound %v error %v", childEnvironment, handled, rebound, err)
	}
	if err := repo.db.Get(&pointer, `SELECT materialized_environment_id FROM task_workspace_groups WHERE id = 'group-transition'`); err != nil {
		t.Fatal(err)
	}
	if pointer != foreign.ID {
		t.Fatalf("group pointer after child detach = %q, want unchanged inherited environment %q", pointer, foreign.ID)
	}
	siblingAfter, err := repo.GetTaskSession(ctx, sibling.ID)
	if err != nil {
		t.Fatal(err)
	}
	if siblingAfter.TaskEnvironmentID != foreign.ID || siblingAfter.WorkspacePath != sibling.WorkspacePath {
		t.Fatalf("other group member binding after detach = env %q path %q, want original group environment and path", siblingAfter.TaskEnvironmentID, siblingAfter.WorkspacePath)
	}
}

// @covers AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004.2
func TestCreateTaskSessionWithWorkspaceBindingTakesOverAbandonedCreatingClaim(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-binding-abandoned")
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-binding-abandoned", WorkspaceID: "workspace-binding-abandoned", Title: "binding"}); err != nil {
		t.Fatal(err)
	}

	environment := &models.TaskEnvironment{
		ID:                       "environment-abandoned",
		TaskID:                   "task-binding-abandoned",
		ExecutorType:             string(models.ExecutorTypeLocal),
		Status:                   models.TaskEnvironmentStatusCreating,
		MaterializationSessionID: "missing-owner",
	}
	if err := repo.CreateTaskEnvironment(ctx, environment); err != nil {
		t.Fatalf("create abandoned environment: %v", err)
	}

	retry := &models.TaskSession{ID: "session-retry", TaskID: "task-binding-abandoned"}
	if err := repo.CreateTaskSessionWithWorkspaceBinding(ctx, retry,
		&models.TaskEnvironment{TaskID: "task-binding-abandoned", ExecutorType: string(models.ExecutorTypeLocal)}); err != nil {
		t.Fatalf("bind after abandoned claim: %v", err)
	}
	assertTakenOverMaterialization(t, repo, environment.ID, retry)
}

// @covers AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004.2
func TestCreateTaskSessionWithWorkspaceBindingTakesOverOwnerlessCreatingClaim(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-binding-ownerless")
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-binding-ownerless", WorkspaceID: "workspace-binding-ownerless", Title: "binding"}); err != nil {
		t.Fatal(err)
	}

	environment := &models.TaskEnvironment{
		ID:           "environment-ownerless",
		TaskID:       "task-binding-ownerless",
		ExecutorType: string(models.ExecutorTypeLocal),
		Status:       models.TaskEnvironmentStatusCreating,
	}
	if err := repo.CreateTaskEnvironment(ctx, environment); err != nil {
		t.Fatalf("create ownerless environment: %v", err)
	}

	retry := &models.TaskSession{ID: "session-after-ownerless", TaskID: environment.TaskID}
	if err := repo.CreateTaskSessionWithWorkspaceBinding(ctx, retry,
		&models.TaskEnvironment{TaskID: environment.TaskID, ExecutorType: string(models.ExecutorTypeLocal)}); err != nil {
		t.Fatalf("bind after ownerless claim: %v", err)
	}
	assertTakenOverMaterialization(t, repo, environment.ID, retry)
}

// @covers AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004.2
func TestCreateTaskSessionWithWorkspaceBindingTakesOverTerminalCreatingOwner(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "workspace-binding-terminal-owner")
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-binding-terminal-owner", WorkspaceID: "workspace-binding-terminal-owner", Title: "binding"}); err != nil {
		t.Fatal(err)
	}

	owner := &models.TaskSession{ID: "terminal-owner", TaskID: "task-binding-terminal-owner"}
	if err := repo.CreateTaskSessionWithWorkspaceBinding(ctx, owner, &models.TaskEnvironment{
		TaskID:       owner.TaskID,
		ExecutorType: string(models.ExecutorTypeLocal),
	}); err != nil {
		t.Fatalf("create materialization owner: %v", err)
	}
	if err := repo.UpdateTaskSessionState(ctx, owner.ID, models.TaskSessionStateFailed, "launch failed"); err != nil {
		t.Fatal(err)
	}

	retry := &models.TaskSession{ID: "session-after-terminal-owner", TaskID: owner.TaskID}
	if err := repo.CreateTaskSessionWithWorkspaceBinding(ctx, retry,
		&models.TaskEnvironment{TaskID: owner.TaskID, ExecutorType: string(models.ExecutorTypeLocal)}); err != nil {
		t.Fatalf("bind after terminal owner: %v", err)
	}
	assertTakenOverMaterialization(t, repo, owner.TaskEnvironmentID, retry)
}

func assertTakenOverMaterialization(t *testing.T, repo *Repository, environmentID string, session *models.TaskSession) {
	t.Helper()
	ctx := context.Background()
	if session.TaskEnvironmentID != environmentID {
		t.Fatalf("session environment = %q, want the existing environment %q", session.TaskEnvironmentID, environmentID)
	}
	environment, err := repo.GetTaskEnvironment(ctx, environmentID)
	if err != nil {
		t.Fatal(err)
	}
	if environment.Status != models.TaskEnvironmentStatusCreating || environment.MaterializationSessionID != session.ID {
		t.Fatalf("environment = status %q owner %q, want creating owned by %q",
			environment.Status, environment.MaterializationSessionID, session.ID)
	}
	stored, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("new owner session was not persisted: %v", err)
	}
	if stored.TaskEnvironmentID != environmentID {
		t.Fatalf("stored session environment = %q, want %q", stored.TaskEnvironmentID, environmentID)
	}
}

func TestUpdateTaskEnvironmentMissingReturnsSentinel(t *testing.T) {
	repo := newRepoForHealTests(t)

	err := repo.UpdateTaskEnvironment(context.Background(), &models.TaskEnvironment{ID: "missing-environment"})

	if !errors.Is(err, ErrTaskEnvironmentNotFound) {
		t.Fatalf("UpdateTaskEnvironment error = %v, want ErrTaskEnvironmentNotFound", err)
	}
}

// @covers AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-001.2
// @covers AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-001.8
func TestUpdateTaskEnvironmentAllowsFailedMaterializationWithoutWorkspacePath(t *testing.T) {
	repo := newRepoForHealTests(t)
	ctx := context.Background()
	insertTask(t, repo.db, "task-pathless-failed-materialization")

	environment := &models.TaskEnvironment{
		ID:                       "env-pathless-failed-materialization",
		TaskID:                   "task-pathless-failed-materialization",
		ExecutorType:             string(models.ExecutorTypeWorktree),
		Status:                   models.TaskEnvironmentStatusCreating,
		MaterializationSessionID: "session-materializer",
	}
	if err := repo.CreateTaskEnvironment(ctx, environment); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}

	environment.Status = models.TaskEnvironmentStatusFailed
	environment.MaterializationSessionID = ""
	if err := repo.UpdateTaskEnvironment(ctx, environment); err != nil {
		t.Fatalf("UpdateTaskEnvironment: %v", err)
	}

	persisted, err := repo.GetTaskEnvironment(ctx, environment.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment: %v", err)
	}
	if persisted.Status != models.TaskEnvironmentStatusFailed ||
		persisted.WorkspacePath != "" || persisted.MaterializationSessionID != "" {
		t.Fatalf("persisted environment = %+v, want pathless failed state without materialization claim", persisted)
	}
}

func TestTransferTaskEnvironmentMissingReturnsSentinel(t *testing.T) {
	repo := newRepoForHealTests(t)

	err := repo.TransferTaskEnvironmentOwnership(context.Background(), "missing-environment", "task-1", 1, "task-2")

	if !errors.Is(err, ErrTaskEnvironmentNotFound) {
		t.Fatalf("TransferTaskEnvironmentOwnership error = %v, want ErrTaskEnvironmentNotFound", err)
	}
}

// seedRepoBackedTask creates a task with one linked task_repositories row, so
// the task reads as repo-backed to the ready-requires-inventory guards below.
func seedRepoBackedTask(t *testing.T, repo *Repository, workspaceID, taskID string) {
	t.Helper()
	ctx := context.Background()
	seedWorkspace(t, repo, workspaceID)
	if err := repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: workspaceID, Title: taskID}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := repo.CreateRepository(ctx, &models.Repository{ID: taskID + "-repo", WorkspaceID: workspaceID, Name: taskID + "-repo"}); err != nil {
		t.Fatalf("CreateRepository: %v", err)
	}
	if err := repo.CreateTaskRepository(ctx, &models.TaskRepository{TaskID: taskID, RepositoryID: taskID + "-repo", BaseBranch: "main"}); err != nil {
		t.Fatalf("CreateTaskRepository: %v", err)
	}
}

// Regression test for the "failed prepare leaves a permanently bricked
// workspace" defect: a launch whose prepare step fails produces an empty
// repos slice, and the materializer must not be allowed to publish that as
// ready inventory for a repo-backed task. FinalizeTaskEnvironmentMaterialization
// hardcodes the ready status in its UPDATE, so this must be enforced inside
// the function itself, not by the caller.
func TestFinalizeTaskEnvironmentMaterializationRefusesEmptyInventoryForRepoBackedTask(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedRepoBackedTask(t, repo, "workspace-finalize-empty-inventory", "task-finalize-empty-inventory")

	env := &models.TaskEnvironment{
		ID:                       "env-finalize-empty-inventory",
		TaskID:                   "task-finalize-empty-inventory",
		ExecutorType:             string(models.ExecutorTypeSSH),
		Status:                   models.TaskEnvironmentStatusCreating,
		MaterializationSessionID: "session-materializer-empty",
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}

	env.Status = models.TaskEnvironmentStatusReady
	env.MaterializationSessionID = ""
	if err := repo.FinalizeTaskEnvironmentMaterialization(ctx, env, nil, "session-materializer-empty"); err == nil {
		t.Fatal("FinalizeTaskEnvironmentMaterialization published ready with empty inventory for a repo-backed task, want error")
	}

	persisted, err := repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment: %v", err)
	}
	if persisted.Status != models.TaskEnvironmentStatusCreating {
		t.Fatalf("environment after refused finalize = status %q, want unchanged creating", persisted.Status)
	}
	if len(persisted.Repos) != 0 {
		t.Fatalf("environment after refused finalize has inventory = %#v, want none", persisted.Repos)
	}
}

func TestUpdateTaskEnvironmentRefusesReadyWithEmptyInventoryForRepoBackedTask(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedRepoBackedTask(t, repo, "workspace-update-empty-inventory", "task-update-empty-inventory")

	env := &models.TaskEnvironment{
		ID:           "env-update-empty-inventory",
		TaskID:       "task-update-empty-inventory",
		ExecutorType: string(models.ExecutorTypeSSH),
		Status:       models.TaskEnvironmentStatusCreating,
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}

	env.Status = models.TaskEnvironmentStatusReady
	if err := repo.UpdateTaskEnvironment(ctx, env); err == nil {
		t.Fatal("UpdateTaskEnvironment published ready with empty inventory for repo-backed task, want error")
	}

	persisted, err := repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment: %v", err)
	}
	if persisted.Status != models.TaskEnvironmentStatusCreating {
		t.Fatalf("environment after refused update = status %q, want unchanged creating", persisted.Status)
	}
}

func TestUpdateTaskEnvironmentAllowsExistingReadyEnvironmentWithoutInventory(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	workspaceID := "workspace-update-existing-ready"
	taskID := "task-update-existing-ready"
	seedWorkspace(t, repo, workspaceID)
	if err := repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: workspaceID, Title: taskID}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	env := &models.TaskEnvironment{
		ID:           "env-update-existing-ready",
		TaskID:       taskID,
		ExecutorType: string(models.ExecutorTypeSSH),
		Status:       models.TaskEnvironmentStatusReady,
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}
	if err := repo.CreateRepository(ctx, &models.Repository{ID: taskID + "-repo", WorkspaceID: workspaceID, Name: taskID + "-repo"}); err != nil {
		t.Fatalf("CreateRepository: %v", err)
	}
	if err := repo.CreateTaskRepository(ctx, &models.TaskRepository{TaskID: taskID, RepositoryID: taskID + "-repo", BaseBranch: "main"}); err != nil {
		t.Fatalf("CreateTaskRepository: %v", err)
	}
	env.WorkspacePath = "/workspace/task-update-existing-ready"
	if err := repo.UpdateTaskEnvironment(ctx, env); err != nil {
		t.Fatalf("UpdateTaskEnvironment on existing ready environment: %v", err)
	}

	persisted, err := repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil {
		t.Fatalf("GetTaskEnvironment: %v", err)
	}
	if persisted.Status != models.TaskEnvironmentStatusReady || persisted.WorkspacePath != env.WorkspacePath {
		t.Fatalf("persisted environment = %+v, want ready with updated workspace path", persisted)
	}
}

// Same defect, direct-create path: CreateTaskEnvironment must not persist a
// ready environment with zero repo rows for a repo-backed task either.
func TestCreateTaskEnvironmentRefusesReadyWithEmptyInventoryForRepoBackedTask(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedRepoBackedTask(t, repo, "workspace-create-empty-inventory", "task-create-empty-inventory")

	env := &models.TaskEnvironment{
		ID:           "env-create-empty-inventory",
		TaskID:       "task-create-empty-inventory",
		ExecutorType: string(models.ExecutorTypeSSH),
		Status:       models.TaskEnvironmentStatusReady,
	}
	if err := repo.CreateTaskEnvironment(ctx, env); err == nil {
		t.Fatal("CreateTaskEnvironment published ready with empty inventory for a repo-backed task, want error")
	}

	if _, err := repo.GetTaskEnvironment(ctx, env.ID); !errors.Is(err, ErrTaskEnvironmentNotFound) {
		t.Fatalf("GetTaskEnvironment after refused create = %v, want ErrTaskEnvironmentNotFound", err)
	}
}
