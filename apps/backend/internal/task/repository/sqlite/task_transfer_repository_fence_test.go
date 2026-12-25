package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/delivery"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/kandev/kandev/internal/worktree"
)

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.8

func TestTransferTaskRepositoryFenceStaleWriters(t *testing.T) {
	runRepositoryStaleWriterScenario(t, newRepoForWorkflowSourceTests)
}

func TestPostgresTransferTaskRepositoryFenceStaleWriters(t *testing.T) {
	testutil.PostgresDSNFromEnv(t)
	runRepositoryStaleWriterScenario(t, newPostgresRepositoryTransferRepo)
}

type staleRepositoryWriter struct {
	name string
	// capture reads source context before the race and returns the write.
	capture func(t *testing.T, f *repositoryTransferFixture) func(context.Context) error
	// blocksTransfer is false when the admitted write leaves an eligible task.
	blocksTransfer bool
}

func staleRepositoryWriters() []staleRepositoryWriter {
	return []staleRepositoryWriter{
		{"attach repository", func(_ *testing.T, f *repositoryTransferFixture) func(context.Context) error {
			return func(ctx context.Context) error {
				return f.repo.CreateTaskRepository(ctx, &models.TaskRepository{
					ID: "tr-stale", TaskID: f.task.ID, RepositoryID: transferRepoSourceLocal, BaseBranch: "stale"})
			}
		}, true},
		{"attach workspace source", func(_ *testing.T, f *repositoryTransferFixture) func(context.Context) error {
			return func(ctx context.Context) error {
				return f.repo.CreateWorkspaceSourceBatch(ctx, &models.WorkspaceSourceBatch{TaskID: f.task.ID,
					Sources: []models.WorkspaceSource{{Repository: &models.TaskRepository{
						ID: "tr-stale", RepositoryID: transferRepoSourceLocal, BaseBranch: "stale"}}}})
			}
		}, true},
		{"replace attachments", func(t *testing.T, f *repositoryTransferFixture) func(context.Context) error {
			rows, err := f.repo.ListTaskRepositories(context.Background(), f.task.ID)
			if err != nil {
				t.Fatal(err)
			}
			return func(ctx context.Context) error {
				_, err := f.repo.ReplaceTaskRepositories(ctx, f.task.ID,
					func(models.TaskRepositoryReplacementSnapshot) ([]*models.TaskRepository, error) { return rows, nil })
				return err
			}
		}, true},
		{"update attachment", func(t *testing.T, f *repositoryTransferFixture) func(context.Context) error {
			row, err := f.repo.GetTaskRepository(context.Background(), "tr-local")
			if err != nil {
				t.Fatal(err)
			}
			return func(ctx context.Context) error { return f.repo.UpdateTaskRepository(ctx, row) }
		}, false},
		{"register worktree under an unused source key", func(t *testing.T, f *repositoryTransferFixture) func(context.Context) error {
			store, err := worktree.NewSQLiteStore(f.repo.db, f.repo.db)
			if err != nil {
				t.Fatal(err)
			}
			return func(ctx context.Context) error {
				return store.CreateWorktree(ctx, &worktree.Worktree{ID: "wt-stale", SessionID: transferRepoSession,
					TaskID: f.task.ID, RepositoryID: transferRepoSourceLocal, BranchSlug: "stale", Branch: "feature/stale",
					Path: filepath.Join(f.gitDir, ".wt-stale"), Status: worktree.StatusActive})
			}
		}, true},
		{"register environment repository", func(_ *testing.T, f *repositoryTransferFixture) func(context.Context) error {
			return func(ctx context.Context) error {
				return f.repo.CreateTaskEnvironmentRepo(ctx, &models.TaskEnvironmentRepo{ID: "slot-stale",
					TaskEnvironmentID: transferRepoEnvironment, RepositoryID: transferRepoSourceLocal, BranchSlug: "stale"})
			}
		}, true},
		{"register runtime", func(_ *testing.T, f *repositoryTransferFixture) func(context.Context) error {
			return func(ctx context.Context) error {
				return f.repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{SessionID: transferRepoSession,
					TaskID: f.task.ID, ExecutorID: "exec", Status: models.ExecutorRunningStatusReady,
					AgentExecutionID: "execution-stale", ExpectedWorkspaceID: "ws-source"})
			}
		}, true},
		{"create session", func(_ *testing.T, f *repositoryTransferFixture) func(context.Context) error {
			return func(ctx context.Context) error {
				return f.repo.CreateTaskSession(ctx, &models.TaskSession{ID: "session-stale", TaskID: f.task.ID,
					RepositoryID: transferRepoSourceLocal, State: models.TaskSessionStateCreated})
			}
		}, true},
		{"update session", func(t *testing.T, f *repositoryTransferFixture) func(context.Context) error {
			session, err := f.repo.GetTaskSession(context.Background(), transferRepoSession)
			if err != nil {
				t.Fatal(err)
			}
			return func(ctx context.Context) error { return f.repo.UpdateTaskSession(ctx, session) }
		}, false},
		{"record review finding", func(_ *testing.T, f *repositoryTransferFixture) func(context.Context) error {
			return func(ctx context.Context) error {
				return f.repo.CreateTaskReviewFindings(ctx, []*models.TaskReviewFinding{{ID: "finding-stale",
					RunID: "review-run", TaskID: f.task.ID, RepositoryID: transferRepoSourceLocal, FilePath: "main.go", Title: "Stale"}})
			}
		}, true},
		{"record delivery", func(t *testing.T, f *repositoryTransferFixture) func(context.Context) error {
			ledger, err := delivery.NewWithDB(f.repo.db, f.repo.db, nil)
			if err != nil {
				t.Fatal(err)
			}
			return func(ctx context.Context) error {
				_, err := ledger.Upsert(ctx, delivery.UpsertInput{TaskID: f.task.ID,
					RepositoryID: transferRepoSourceLocal, WorkspaceID: "ws-source", EvaluatedAt: time.Now().UTC()})
				return err
			}
		}, false},
	}
}

func runRepositoryStaleWriterScenario(t *testing.T, newRepo func(*testing.T) *Repository) {
	t.Helper()
	for _, tc := range staleRepositoryWriters() {
		t.Run(tc.name+"/transfer first", func(t *testing.T) {
			ctx := context.Background()
			fixture := newRepositoryTransferFixture(t, newRepo(t))
			write := tc.capture(t, fixture)
			if _, err := fixture.repo.TransferTask(ctx, fixture.command(t, "transfer-first", forwardRepositoryMapping())); err != nil {
				t.Fatalf("TransferTask: %v", err)
			}
			moved := fixture.bindings(t)
			err := write(ctx)
			if !errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) {
				t.Fatalf("stale write error = %v, want ErrTaskRepositoryPlacementChanged", err)
			}
			after := fixture.bindings(t)
			assertRepositoryBindingsMapped(t, moved, after, map[string]string{
				transferRepoDestinationLocal: transferRepoDestinationLocal, transferRepoDestinationGitHub: transferRepoDestinationGitHub})
			var executors int
			if err := fixture.repo.db.Get(&executors, `SELECT COUNT(*) FROM executors_running`); err != nil || executors != 0 {
				t.Fatalf("executors after stale write = %d, %v; want none", executors, err)
			}
		})
		t.Run(tc.name+"/writer first", func(t *testing.T) {
			ctx := context.Background()
			fixture := newRepositoryTransferFixture(t, newRepo(t))
			write := tc.capture(t, fixture)
			command := fixture.command(t, "writer-first", forwardRepositoryMapping())
			if err := write(ctx); err != nil {
				t.Fatalf("admitted write: %v", err)
			}
			_, err := fixture.repo.TransferTask(ctx, command)
			if !tc.blocksTransfer {
				if err != nil {
					t.Fatalf("TransferTask after a settled write: %v", err)
				}
				return
			}
			if reason, _ := repoerrors.TaskTransferConflictReasonOf(err); reason != repoerrors.TaskTransferRepositoryRuntimeBusy {
				t.Fatalf("TransferTask after an admitted write = %v, want repository_runtime_busy", err)
			}
			if fixture.placement(t) != "ws-source" {
				t.Fatal("transfer committed over an admitted write")
			}
		})
	}
}

// A task moved before repository rebinding existed still names its source
// registrations. The fence must not lock its owner out of that task.
func TestTransferRepositoryFenceKeepsPreviouslyMovedTasksWritable(t *testing.T) {
	ctx := context.Background()
	fixture := newRepositoryTransferFixture(t, newRepoForWorkflowSourceTests(t))
	mustExecTransferTest(t, fixture.repo, `UPDATE tasks SET workspace_id = 'ws-destination' WHERE id = ?`, fixture.task.ID)
	session, err := fixture.repo.GetTaskSession(ctx, transferRepoSession)
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("UpdateTaskSession on a previously moved task: %v", err)
	}
	if err := fixture.repo.CreateTaskEnvironmentRepo(ctx, &models.TaskEnvironmentRepo{ID: "slot-new",
		TaskEnvironmentID: transferRepoEnvironment, RepositoryID: transferRepoSourceLocal, BranchSlug: "new"}); err != nil {
		t.Fatalf("CreateTaskEnvironmentRepo on a previously moved task: %v", err)
	}
}

// A running conversation without repositories may move today; its execution
// keeps persisting under the workspace it was prepared for.
func TestTransferRepositoryFenceLeavesRepositoryFreeExecutionsAlone(t *testing.T) {
	ctx := context.Background()
	fixture := newRepositoryTransferFixture(t, newRepoForWorkflowSourceTests(t))
	mustExecTransferTest(t, fixture.repo, `DELETE FROM task_repositories WHERE task_id = ?`, fixture.task.ID)
	mustExecTransferTest(t, fixture.repo, `UPDATE task_sessions SET repository_id = '' WHERE task_id = ?`, fixture.task.ID)
	mustExecTransferTest(t, fixture.repo, `DELETE FROM task_environment_repos WHERE task_environment_id = ?`, transferRepoEnvironment)
	mustExecTransferTest(t, fixture.repo, `UPDATE tasks SET workspace_id = 'ws-destination' WHERE id = ?`, fixture.task.ID)
	if err := fixture.repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{SessionID: transferRepoSession,
		TaskID: fixture.task.ID, ExecutorID: "exec", Status: models.ExecutorRunningStatusReady,
		AgentExecutionID: "execution", ExpectedWorkspaceID: "ws-source"}); err != nil {
		t.Fatalf("UpsertExecutorRunning: %v", err)
	}
}

// Detaching a repository keeps the session and its checkout bound to it.
func TestTransferRepositoryFenceRefusesStaleExecutionOfDetachedRepository(t *testing.T) {
	ctx := context.Background()
	for name, detach := range map[string]string{
		"session binding": `DELETE FROM task_environment_repos`,
		"checkout slot":   `UPDATE task_sessions SET repository_id = ''`,
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newRepositoryTransferFixture(t, newRepoForWorkflowSourceTests(t))
			mustExecTransferTest(t, fixture.repo, `DELETE FROM task_repositories WHERE task_id = ?`, fixture.task.ID)
			mustExecTransferTest(t, fixture.repo, detach)
			mustExecTransferTest(t, fixture.repo, `UPDATE tasks SET workspace_id = 'ws-destination' WHERE id = ?`, fixture.task.ID)
			err := fixture.repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{SessionID: transferRepoSession,
				TaskID: fixture.task.ID, ExecutorID: "exec", Status: models.ExecutorRunningStatusReady,
				AgentExecutionID: "execution", ExpectedWorkspaceID: "ws-source"})
			if !errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) {
				t.Fatalf("UpsertExecutorRunning error = %v, want ErrTaskRepositoryPlacementChanged", err)
			}
		})
	}
}

// A failed attachment undoes only the rows it wrote. A move that commits first
// owns them.
func TestTransferRepositoryFenceKeepsRowsReboundBeforeCompensation(t *testing.T) {
	ctx := context.Background()
	fixture := newRepositoryTransferFixture(t, newRepoForWorkflowSourceTests(t))
	batch := &models.WorkspaceSourceBatch{TaskID: fixture.task.ID,
		Sources: []models.WorkspaceSource{{Repository: &models.TaskRepository{
			ID: "tr-attached", RepositoryID: transferRepoSourceLocal, BaseBranch: "release"}}},
		RepositoryUpdates: []models.WorkspaceSourceRepositoryUpdate{{TaskRepositoryID: "tr-local",
			RepositoryID: transferRepoSourceLocal, BaseBranch: "develop", PreviousBaseBranch: "main"}}}
	if err := fixture.repo.CreateWorkspaceSourceBatch(ctx, batch); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.repo.TransferTask(ctx, fixture.command(t, "before-compensation", forwardRepositoryMapping())); err != nil {
		t.Fatalf("TransferTask: %v", err)
	}
	moved := fixture.bindings(t)
	if err := fixture.repo.CompensateWorkspaceSourceBatch(ctx, batch); err != nil {
		t.Fatalf("CompensateWorkspaceSourceBatch: %v", err)
	}
	if after := fixture.bindings(t); after["task_repositories/tr-attached"] != moved["task_repositories/tr-attached"] || len(after) != len(moved) {
		t.Fatalf("compensation changed rebound rows: before=%v after=%v", moved, after)
	}
	row, err := fixture.repo.GetTaskRepository(ctx, "tr-local")
	if err != nil || row.BaseBranch != "develop" {
		t.Fatalf("rebound attachment = %+v, %v; want base branch develop", row, err)
	}
}

// Removing a repository that was read before a move must not strip the
// destination of the attachment while its checkout stays active.
func TestTransferRepositoryFenceRefusesStaleDetach(t *testing.T) {
	ctx := context.Background()
	fixture := newRepositoryTransferFixture(t, newRepoForWorkflowSourceTests(t))
	if _, err := fixture.repo.TransferTask(ctx, fixture.command(t, "before-detach", forwardRepositoryMapping())); err != nil {
		t.Fatalf("TransferTask: %v", err)
	}
	moved := fixture.bindings(t)
	for _, slot := range []string{"", "slot-active"} {
		if err := fixture.repo.DetachTaskRepositoryAttachment(ctx, fixture.task.ID, "tr-local", transferRepoSourceLocal, slot, "", false); err == nil {
			t.Fatalf("stale detach with slot %q succeeded", slot)
		}
	}
	if after := fixture.bindings(t); len(after) != len(moved) {
		t.Fatalf("stale detach removed bindings: before=%v after=%v", moved, after)
	}
	assertRepositoryTransferSlots(t, fixture, map[string]string{
		"slot-active": "active|feature/slot-a", "slot-deleted": "deleted|feature/slot-b"})
}
