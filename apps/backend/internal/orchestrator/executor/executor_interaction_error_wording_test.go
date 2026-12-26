package executor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

func TestSessionStopErrorDescribesRequestedFinalState(t *testing.T) {
	transitionErr := errors.New("state write failed")
	makeExecutor := func() *Executor {
		repo := newMockRepository()
		repo.sessions["session-1"] = &models.TaskSession{
			ID: "session-1", TaskID: "task-1", State: models.TaskSessionStateRunning,
		}
		manager := &mockAgentManager{
			getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
				return "execution-1", nil
			},
		}
		exec := newTestExecutor(t, manager, repo)
		exec.SetOnSessionStateTransition(func(_ context.Context, _, _ string, _ *models.TaskSessionState, _ models.TaskSessionState, _ string, _ func()) (bool, models.TaskSessionState, error) {
			return false, models.TaskSessionStateRunning, transitionErr
		})
		return exec
	}

	_, stopErr := makeExecutor().StopSessionDetailed(context.Background(), &models.TaskSession{
		ID: "session-1", TaskID: "task-1", State: models.TaskSessionStateRunning,
	}, "user stopped", false)
	if stopErr == nil || !strings.Contains(stopErr.Error(), "could not be cancelled") || strings.Contains(stopErr.Error(), "could not be completed") {
		t.Fatalf("cancellation error = %v, want cancel-session wording", stopErr)
	}
	if !errors.Is(stopErr, transitionErr) {
		t.Fatalf("cancellation error = %v, want wrapped transition error", stopErr)
	}

	completeErr := makeExecutor().CompleteSessionSynchronously(context.Background(), "session-1", "completed", false)
	if completeErr == nil || !strings.Contains(completeErr.Error(), "could not be completed") {
		t.Fatalf("completion error = %v, want complete-session wording", completeErr)
	}
}
