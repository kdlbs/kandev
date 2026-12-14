package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
)

func seedExternalLifecycleFenceWorkspace(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	const workspaceID, workflowID, stepID = "ws-lifecycle-fence", "wf-lifecycle-fence", "step-lifecycle-fence"
	seedWorkspace(t, repo, workspaceID)
	if err := repo.CreateWorkflow(ctx, &models.Workflow{ID: workflowID, WorkspaceID: workspaceID, Name: "Lifecycle fence"}); err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}
	if err := newAutoOriginWorkflowStore(t, repo).CreateStep(ctx, &wfmodels.WorkflowStep{
		ID: stepID, WorkflowID: workflowID, Name: "Start", Position: 0,
	}); err != nil {
		t.Fatalf("CreateStep: %v", err)
	}
}

func seedExternalLifecycleFenceTask(t *testing.T, repo *Repository, taskID, parentID string) {
	t.Helper()
	ctx := context.Background()
	const workspaceID, workflowID, stepID = "ws-lifecycle-fence", "wf-lifecycle-fence", "step-lifecycle-fence"
	if err := repo.CreateTask(ctx, &models.Task{
		ID: taskID, ParentID: parentID, WorkspaceID: workspaceID,
		WorkflowID: workflowID, WorkflowStepID: stepID, Title: taskID,
	}); err != nil {
		t.Fatalf("CreateTask(%s): %v", taskID, err)
	}
}

func TestExternalLifecycleTaskWritesRequireAdmittedWorkspace(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "ws-other-lifecycle-fence")
	seedExternalLifecycleFenceWorkspace(t, repo)
	seedExternalLifecycleFenceTask(t, repo, "task-lifecycle-fence", "")

	_, changed, err := repo.ArchiveTaskIfActiveWithVacatedStepInWorkspace(
		ctx, "task-lifecycle-fence", "cascade-lifecycle-fence", "ws-other-lifecycle-fence",
	)
	if !errors.Is(err, repoerrors.ErrTaskNotFound) || changed {
		t.Fatalf("archive with wrong workspace = (%v, %v), want not found and unchanged", changed, err)
	}
	if _, changed, err := repo.ArchiveTaskIfActiveWithVacatedStepInWorkspace(
		ctx, "task-lifecycle-fence", "cascade-lifecycle-fence", "ws-lifecycle-fence",
	); err != nil || !changed {
		t.Fatalf("archive with admitted workspace = (%v, %v), want changed", changed, err)
	}
	if changed, err := repo.UnarchiveTaskByCascadeInWorkspace(
		ctx, "task-lifecycle-fence", "cascade-lifecycle-fence", "ws-other-lifecycle-fence",
	); !errors.Is(err, repoerrors.ErrTaskNotFound) || changed {
		t.Fatalf("cascade restore with wrong workspace = (%v, %v), want not found and unchanged", changed, err)
	}
	if changed, err := repo.UnarchiveTaskByCascadeInWorkspace(
		ctx, "task-lifecycle-fence", "cascade-lifecycle-fence", "ws-lifecycle-fence",
	); err != nil || !changed {
		t.Fatalf("cascade restore with admitted workspace = (%v, %v), want changed", changed, err)
	}
	if err := repo.ArchiveTask(ctx, "task-lifecycle-fence"); err != nil {
		t.Fatalf("ArchiveTask(manual): %v", err)
	}
	if changed, err := repo.UnarchiveTaskInWorkspace(ctx, "task-lifecycle-fence", "ws-other-lifecycle-fence"); !errors.Is(err, repoerrors.ErrTaskNotFound) || changed {
		t.Fatalf("manual restore with wrong workspace = (%v, %v), want not found and unchanged", changed, err)
	}
	if _, err := repo.DeleteTaskWithVacatedStepInWorkspace(ctx, "task-lifecycle-fence", "ws-other-lifecycle-fence"); !errors.Is(err, repoerrors.ErrTaskNotFound) {
		t.Fatalf("delete with wrong workspace = %v, want not found", err)
	}
	if _, err := repo.GetTask(ctx, "task-lifecycle-fence"); err != nil {
		t.Fatalf("task was deleted after wrong-workspace delete: %v", err)
	}
}

func TestExternalNoCascadeReparentChecksAdmittedRootWorkspace(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedExternalLifecycleFenceWorkspace(t, repo)
	seedExternalLifecycleFenceTask(t, repo, "task-lifecycle-parent", "")
	seedExternalLifecycleFenceTask(t, repo, "task-lifecycle-child", "task-lifecycle-parent")

	if _, err := repo.ReparentDirectChildrenInWorkspaceReturningIDsWithExpectedRoot(
		ctx, "task-lifecycle-parent", "", "ws-other-lifecycle-fence", []string{"task-lifecycle-child"},
	); !errors.Is(err, repoerrors.ErrTaskNotFound) {
		t.Fatalf("reparent with wrong root workspace = %v, want not found", err)
	}
	child, err := repo.GetTask(ctx, "task-lifecycle-child")
	if err != nil {
		t.Fatalf("GetTask(child): %v", err)
	}
	if child.ParentID != "task-lifecycle-parent" {
		t.Fatalf("child parent after rejected reparent = %q, want task-lifecycle-parent", child.ParentID)
	}
}
