package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/testutil"
)

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.8

func TestTransferRefusesStaleTaskWrites(t *testing.T) {
	runStaleTaskWriteScenario(t, newRepoForWorkflowSourceTests)
}

func TestPostgresTransferRefusesStaleTaskWrites(t *testing.T) {
	testutil.PostgresDSNFromEnv(t)
	runStaleTaskWriteScenario(t, newPostgresRepositoryTransferRepo)
}

// runStaleTaskWriteScenario writes a snapshot read before the move. It names the
// source workspace and workflow, which would undo half of the transfer.
func runStaleTaskWriteScenario(t *testing.T, newRepo func(*testing.T) *Repository) {
	t.Helper()
	for name, write := range map[string]func(context.Context, *Repository, *models.Task) error{
		"task": func(ctx context.Context, repo *Repository, task *models.Task) error {
			return repo.UpdateTask(ctx, task)
		},
		"task keeping its deferred launch": func(ctx context.Context, repo *Repository, task *models.Task) error {
			return repo.UpdateTaskPreservingDeferredLaunch(ctx, task)
		},
		"move to a step": func(ctx context.Context, repo *Repository, task *models.Task) error {
			_, err := repo.UpdateTaskWithWorkflowStepAdmission(ctx, task, task.WorkflowStepID, task.WorkflowStepID, 0)
			return err
		},
		"move to a limited step": func(ctx context.Context, repo *Repository, task *models.Task) error {
			return repo.UpdateTaskIfWorkflowStepHasCapacity(ctx, task, task.WorkflowStepID, task.ID, 10)
		},
		"workflow": func(ctx context.Context, repo *Repository, task *models.Task) error {
			return repo.AddTaskToWorkflow(ctx, task.ID, task.WorkflowID, task.WorkflowStepID, 0)
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			fixture := newRepositoryTransferFixture(t, newRepo(t))
			stale, err := fixture.repo.GetTask(ctx, fixture.task.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := fixture.repo.TransferTask(ctx, fixture.command(t, "stale-write", forwardRepositoryMapping())); err != nil {
				t.Fatal(err)
			}
			moved, err := fixture.repo.GetTask(ctx, fixture.task.ID)
			if err != nil {
				t.Fatal(err)
			}

			if err := write(ctx, fixture.repo, stale); !errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) {
				t.Fatalf("stale write = %v, want ErrTaskRepositoryPlacementChanged", err)
			}
			current, err := fixture.repo.GetTask(ctx, fixture.task.ID)
			if err != nil {
				t.Fatal(err)
			}
			if current.WorkspaceID != moved.WorkspaceID || current.WorkflowID != moved.WorkflowID || current.WorkflowStepID != moved.WorkflowStepID {
				t.Fatalf("task is in %s/%s/%s after a stale write, want %s/%s/%s", current.WorkspaceID, current.WorkflowID,
					current.WorkflowStepID, moved.WorkspaceID, moved.WorkflowID, moved.WorkflowStepID)
			}
			if err := write(ctx, fixture.repo, moved); err != nil {
				t.Fatalf("write of a current snapshot: %v", err)
			}
		})
	}
}
