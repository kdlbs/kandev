package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const (
	resetPromptTaskID    = "task-reset-prompt"
	resetPromptSessionID = "session-reset-prompt"
	resetPromptEnvID     = "env-reset-prompt"
	resetPromptExecID    = "exec-reset-prompt"
)

// seedIdleSessionForReset creates a task whose only session waits for input
// with a live agent execution in a worktree environment.
func seedIdleSessionForReset(t *testing.T) (*Service, *sqliterepo.Repository) {
	t.Helper()
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-reset-prompt", Name: "Reset prompt"}); err != nil {
		t.Fatalf("CreateWorkspace(): %v", err)
	}
	if err := repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-reset-prompt", WorkspaceID: "ws-reset-prompt", Name: "Flow"}); err != nil {
		t.Fatalf("CreateWorkflow(): %v", err)
	}
	if err := repo.CreateTask(ctx, &models.Task{
		ID: resetPromptTaskID, WorkspaceID: "ws-reset-prompt", WorkflowID: "wf-reset-prompt",
		WorkflowStepID: "step-reset-prompt", Title: "Reset prompt", State: v1.TaskStateReview, Priority: "medium",
	}); err != nil {
		t.Fatalf("CreateTask(): %v", err)
	}
	workspacePath := t.TempDir()
	environment := &models.TaskEnvironment{
		ID: resetPromptEnvID, TaskID: resetPromptTaskID, ExecutorType: string(models.ExecutorTypeWorktree), WorkspacePath: workspacePath,
	}
	if err := repo.CreateTaskEnvironment(ctx, environment); err != nil {
		t.Fatalf("CreateTaskEnvironment(): %v", err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: resetPromptSessionID, TaskID: resetPromptTaskID, TaskEnvironmentID: environment.ID,
		WorkspacePath: workspacePath, State: models.TaskSessionStateWaitingForInput,
	}); err != nil {
		t.Fatalf("CreateTaskSession(): %v", err)
	}
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "running-reset-prompt", SessionID: resetPromptSessionID, TaskID: resetPromptTaskID,
		Status: models.ExecutorRunningStatusRunning, AgentExecutionID: resetPromptExecID,
	}); err != nil {
		t.Fatalf("UpsertExecutorRunning(): %v", err)
	}
	svc.SetSessionRunningChecker(&stubRunningChecker{running: false})
	svc.SetEnvironmentDestroyer(&stubDestroyer{})
	return svc, repo
}

func TestPromptAccessAfterEnvironmentReset(t *testing.T) {
	svc, _ := seedIdleSessionForReset(t)
	svc.SetExecutionStopper(newRecordingTaskExecutionStopper())
	ctx := context.Background()
	if err := svc.ResetTaskEnvironment(ctx, resetPromptTaskID, ResetOptions{}); err != nil {
		t.Fatalf("ResetTaskEnvironment(): %v", err)
	}

	if err := svc.AuthorizeTaskSessionPromptAccess(ctx, resetPromptTaskID, resetPromptSessionID); err != nil {
		t.Fatalf("AuthorizeTaskSessionPromptAccess() after reset = %v, want the next message accepted", err)
	}
}

func TestResetEnvironmentStopsIdleAgentAndDetachesSession(t *testing.T) {
	svc, repo := seedIdleSessionForReset(t)
	stopper := newRecordingTaskExecutionStopper()
	svc.SetExecutionStopper(stopper)
	ctx := context.Background()

	if err := svc.ResetTaskEnvironment(ctx, resetPromptTaskID, ResetOptions{}); err != nil {
		t.Fatalf("ResetTaskEnvironment(): %v", err)
	}

	select {
	case call := <-stopper.stopExecutionCh:
		if call.executionID != resetPromptExecID {
			t.Fatalf("stopped execution %q, want %q", call.executionID, resetPromptExecID)
		}
	default:
		t.Fatal("reset did not stop the idle agent execution")
	}
	session, err := repo.GetTaskSession(ctx, resetPromptSessionID)
	if err != nil {
		t.Fatalf("GetTaskSession(): %v", err)
	}
	if session.TaskEnvironmentID != "" || session.WorkspacePath != "" {
		t.Fatalf("session still bound to the deleted environment: env=%q path=%q",
			session.TaskEnvironmentID, session.WorkspacePath)
	}
}

func TestResetEnvironmentKeepsEnvironmentWhenAgentStopFails(t *testing.T) {
	svc, repo := seedIdleSessionForReset(t)
	stopper := newRecordingTaskExecutionStopper()
	stopper.stopExecutionErr = errors.New("agentctl unreachable")
	svc.SetExecutionStopper(stopper)
	ctx := context.Background()

	if err := svc.ResetTaskEnvironment(ctx, resetPromptTaskID, ResetOptions{}); err == nil {
		t.Fatal("ResetTaskEnvironment() = nil, want an error when the idle agent cannot be stopped")
	}
	if _, err := repo.GetTaskEnvironment(ctx, resetPromptEnvID); err != nil {
		t.Fatalf("environment removed after a failed agent stop: %v", err)
	}
}
