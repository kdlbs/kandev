package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

type countingBlockerTaskRepo struct {
	taskrepo.TaskRepository
	calls int
	tasks []models.WorkflowSyncBlockerTask
}

func (r *countingBlockerTaskRepo) ListWorkflowBlockerTasks(
	context.Context,
	string,
	[]string,
) ([]models.WorkflowSyncBlockerTask, error) {
	r.calls++
	return r.tasks, nil
}

type noBlockerCapabilityRepo struct {
	taskrepo.TaskRepository
}

func TestListWorkflowBlockerTasksAuthorizedDelegates(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	workflowID := seedOwnedWorkspaceForCreate(t, ctx, repo, "ws-blockers", "user-a")
	if err := repo.CreateTask(ctx, &models.Task{
		ID: "blocker-task", WorkspaceID: "ws-blockers", WorkflowID: workflowID, Title: "Review logs",
	}); err != nil {
		t.Fatalf("create task: %v", err)
	}
	wrapped := &countingBlockerTaskRepo{
		TaskRepository: svc.tasks,
		tasks:          []models.WorkflowSyncBlockerTask{{ID: "blocker-task", WorkflowID: workflowID, Title: "Review logs"}},
	}
	svc.tasks = wrapped

	got, err := svc.ListWorkflowBlockerTasks(ctxAs("user-a"), "ws-blockers", []string{workflowID})
	if err != nil {
		t.Fatalf("ListWorkflowBlockerTasks: %v", err)
	}
	if wrapped.calls != 1 {
		t.Fatalf("repository calls = %d, want 1", wrapped.calls)
	}
	if len(got) != 1 || got[0].ID != "blocker-task" {
		t.Fatalf("tasks = %+v", got)
	}
}

func TestListWorkflowBlockerTasksDeniedWorkspaceDoesNotRead(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	workflowID := seedOwnedWorkspaceForCreate(t, ctx, repo, "ws-blockers-denied", "user-a")
	wrapped := &countingBlockerTaskRepo{TaskRepository: svc.tasks}
	svc.tasks = wrapped

	_, err := svc.ListWorkflowBlockerTasks(ctxAs("user-b"), "ws-blockers-denied", []string{workflowID})
	if !errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
		t.Fatalf("error = %v, want workspace not found", err)
	}
	if wrapped.calls != 0 {
		t.Fatalf("repository calls = %d, want 0 after denied authorization", wrapped.calls)
	}
}

func TestListWorkflowBlockerTasksUnavailableCapability(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	workflowID := seedOwnedWorkspaceForCreate(t, ctx, repo, "ws-blockers-capability", "user-a")
	svc.tasks = &noBlockerCapabilityRepo{TaskRepository: svc.tasks}

	_, err := svc.ListWorkflowBlockerTasks(ctxAs("user-a"), "ws-blockers-capability", []string{workflowID})
	if err == nil {
		t.Fatal("expected unavailable capability error")
	}
}
