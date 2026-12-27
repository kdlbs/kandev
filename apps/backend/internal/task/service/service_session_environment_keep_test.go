package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestKeepSessionEnvironmentRequiresTaskWriteAccess(t *testing.T) {
	svc, _, repo := createTestService(t)
	svc.SetSessionEnvironmentKeptStore(repo)
	ctx := context.Background()
	mustNoErr := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	mustNoErr(repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-keep", Name: "Keep", OwnerID: "user-b"}))
	mustNoErr(repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-keep", WorkspaceID: "ws-keep", Name: "Keep"}))
	mustNoErr(repo.CreateTask(ctx, &models.Task{
		ID: "task-keep", WorkspaceID: "ws-keep", WorkflowID: "wf-keep", WorkflowStepID: "step-keep",
		Title: "Keep", State: v1.TaskStateCreated, Priority: "medium",
	}))
	mustNoErr(repo.CreateTaskSession(ctx, &models.TaskSession{ID: "session-keep", TaskID: "task-keep", State: models.TaskSessionStateWaitingForInput}))
	mustNoErr(repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "session-keep", SessionID: "session-keep", TaskID: "task-keep",
		AgentExecutionID: "execution-keep", Status: models.ExecutorRunningStatusRunning,
	}))
	if _, err := repo.PutSessionLaunchEnvironment(ctx, "session-keep", "execution-keep", []byte(`{"version":4}`)); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.KeepSessionEnvironment(ctxAs("user-a"), "session-keep", "revision-1"); !errors.Is(err, repoerrors.ErrTaskNotFound) {
		t.Fatalf("foreign keep error = %v, want task not found", err)
	}
	if kept, _ := repo.GetSessionLaunchEnvironmentKept(ctx, "session-keep"); kept != "" {
		t.Fatalf("foreign keep stored %q", kept)
	}

	stored, err := svc.KeepSessionEnvironment(ctxAs("user-b"), "session-keep", "revision-1")
	if err != nil || !stored {
		t.Fatalf("owner keep = %v, %v; want stored", stored, err)
	}
	kept, err := svc.SessionEnvironmentKeptRevision(ctxAs("user-b"), "session-keep")
	if err != nil || kept != "revision-1" {
		t.Fatalf("kept revision = %q, %v; want revision-1", kept, err)
	}
}
