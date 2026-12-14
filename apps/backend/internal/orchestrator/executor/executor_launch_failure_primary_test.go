package executor

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

// A synchronous runtime launch failure belongs to the session that failed.
// When another session owns the primary role at the task-state write, the
// failed session keeps its own error and the healthy task state survives.
func TestExecuteWithProfile_LaunchFailureRequiresCurrentPrimary(t *testing.T) {
	const taskID = "task-launch-secondary"
	const promotedSessionID = "session-launch-promoted"

	ctx := context.Background()
	repo := newMockRepository()
	repo.sessions["session-launch-primary"] = &models.TaskSession{
		ID: "session-launch-primary", TaskID: taskID,
		State: models.TaskSessionStateWaitingForInput, IsPrimary: true,
	}
	launchErr := errors.New("plugin executor retained environment identity changed")
	agentManager := &mockAgentManager{
		launchAgentFunc: func(callCtx context.Context, _ *LaunchAgentRequest) (*LaunchAgentResponse, error) {
			repo.mu.Lock()
			repo.sessions[promotedSessionID] = &models.TaskSession{
				ID: promotedSessionID, TaskID: taskID, State: models.TaskSessionStateRunning,
			}
			repo.mu.Unlock()
			if err := repo.SetSessionPrimary(callCtx, promotedSessionID); err != nil {
				t.Fatalf("SetSessionPrimary: %v", err)
			}
			return nil, launchErr
		},
	}
	executor := newTestExecutor(t, agentManager, repo)
	task := &v1.Task{
		ID: taskID, WorkspaceID: "workspace-123",
		Title: "Secondary launch", Description: "test",
	}
	repo.tasks[taskID] = &models.Task{
		ID: taskID, WorkspaceID: task.WorkspaceID, State: v1.TaskStateInProgress,
	}

	_, err := executor.ExecuteWithProfile(ctx, task, "profile-123", "", "test prompt", "")
	if !errors.Is(err, launchErr) {
		t.Fatalf("ExecuteWithProfile() error = %v, want %v", err, launchErr)
	}

	failedSessionID := repo.createTaskSessionCalls[0].ID
	failedSession := repo.sessions[failedSessionID]
	if failedSession.State != models.TaskSessionStateFailed {
		t.Fatalf("failed session state = %s, want FAILED", failedSession.State)
	}
	if failedSession.ErrorMessage == "" {
		t.Fatal("failed session did not record its launch error")
	}
	if promoted := repo.sessions[promotedSessionID]; promoted.State != models.TaskSessionStateRunning {
		t.Fatalf("promoted primary state = %s, want RUNNING", promoted.State)
	}
	if repo.tasks[taskID].State != v1.TaskStateInProgress {
		t.Fatalf("task state = %s, want IN_PROGRESS", repo.tasks[taskID].State)
	}
}
