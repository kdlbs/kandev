package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
)

func TestResumeTaskSession_CleanupAdmissionReturnsArchivedConflict(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	taskRepo := newMockTaskRepo()
	agentMgr := &mockAgentManager{
		launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			return nil, lifecycle.ErrTaskCleanupActive
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	now := time.Now().UTC()
	seedTaskAndSession(t, repo, "task-cleanup-conflict", "session-cleanup-conflict", models.TaskSessionStateWaitingForInput)
	session, err := repo.GetTaskSession(ctx, "session-cleanup-conflict")
	if err != nil {
		t.Fatal(err)
	}
	session.AgentProfileID = "profile-1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "er-cleanup-conflict", SessionID: session.ID, TaskID: session.TaskID,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	_, err = svc.ResumeTaskSession(ctx, session.TaskID, session.ID)
	if !errors.Is(err, executor.ErrTaskArchived) {
		t.Fatalf("cleanup admission error = %v, want the archived task conflict", err)
	}
	current, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current.State != models.TaskSessionStateWaitingForInput {
		t.Fatalf("session state after cleanup conflict = %q, want the pre-resume state", current.State)
	}
	if _, found := models.LoadLastAgentError(current.Metadata); found {
		t.Fatalf("cleanup admission conflict was recorded as an agent failure: %+v", current.Metadata)
	}
	if _, updated := taskRepo.updatedStates[session.TaskID]; updated {
		t.Fatal("cleanup admission conflict wrote task failure state")
	}
}
