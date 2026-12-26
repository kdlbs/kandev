package executor

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/task/models"
)

func TestCompleteSessionSynchronouslyRecordsCompletedWithoutError(t *testing.T) {
	repo := newMockRepository()
	repo.sessions["session-complete"] = &models.TaskSession{
		ID: "session-complete", TaskID: "task-complete",
		State: models.TaskSessionStateRunning, ErrorMessage: "stale failure",
	}
	stopCalls := make(chan string, 1)
	manager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return "execution-complete", nil
		},
		stopAgentWithReasonFunc: func(_ context.Context, executionID, _ string, _ bool) error {
			stopCalls <- executionID
			return nil
		},
	}
	exec := newTestExecutor(t, manager, repo)

	if err := exec.CompleteSessionSynchronously(
		context.Background(), "session-complete", "environment setup saved", true,
	); err != nil {
		t.Fatalf("CompleteSessionSynchronously: %v", err)
	}
	select {
	case executionID := <-stopCalls:
		if executionID != "execution-complete" {
			t.Fatalf("stopped execution = %q, want execution-complete", executionID)
		}
	default:
		t.Fatal("CompleteSessionSynchronously returned before agent teardown ran")
	}
	session := repo.sessions["session-complete"]
	if session.State != models.TaskSessionStateCompleted {
		t.Fatalf("session state = %q, want COMPLETED", session.State)
	}
	if session.ErrorMessage != "" {
		t.Fatalf("session error message = %q, want empty", session.ErrorMessage)
	}
}

func TestCompleteSessionSynchronouslyTransitionsWithoutLiveExecution(t *testing.T) {
	repo := newMockRepository()
	repo.sessions["session-complete-idle"] = &models.TaskSession{
		ID: "session-complete-idle", TaskID: "task-complete-idle",
		State: models.TaskSessionStateRunning,
	}
	manager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return "", lifecycle.ErrNoExecutionForSession
		},
	}
	exec := newTestExecutor(t, manager, repo)

	if err := exec.CompleteSessionSynchronously(
		context.Background(), "session-complete-idle", "environment setup saved", true,
	); err != nil {
		t.Fatalf("CompleteSessionSynchronously: %v", err)
	}
	session := repo.sessions["session-complete-idle"]
	if session.State != models.TaskSessionStateCompleted || session.ErrorMessage != "" {
		t.Fatalf("session = %q/%q, want COMPLETED with empty error", session.State, session.ErrorMessage)
	}
}
