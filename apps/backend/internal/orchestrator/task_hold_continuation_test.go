package orchestrator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/automation"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.8

// A resume detaches from the request that asked for it, also when that request
// already holds the task.
func TestResumeAttemptOutlivesTheHoldOfItsCaller(t *testing.T) {
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
	_, err := repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws1' WHERE id = 'task1'`)
	require.NoError(t, err)
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	session, err := repo.GetTaskSession(context.Background(), "session1")
	require.NoError(t, err)

	request, cancelRequest := context.WithCancel(context.Background())
	held, releaseOuter, err := svc.executor.HoldTaskForSession(request, session)
	require.NoError(t, err)
	attempt, started := svc.resumeAttemptStore().begin(held, "task1", "session1")
	require.True(t, started)
	inner, releaseInner, err := svc.executor.HoldTaskForSession(attempt.ctx, session)
	require.NoError(t, err)
	agentStart := executor.UnheldContext(inner)
	releaseInner()
	releaseOuter()
	cancelRequest()
	require.NoError(t, attempt.ctx.Err())
	require.NoError(t, agentStart.Err(), "agent start after the request ended")
	attempt.cancel()
	require.Error(t, agentStart.Err(), "agent start after its attempt was canceled")
}

// A start can name a step that was requested before the task moved.
func TestStartsRefuseAStepOfAnotherWorkflow(t *testing.T) {
	for name, start := range map[string]func(*Service) error{
		"start": func(svc *Service) error {
			_, err := svc.StartTask(context.Background(), "t1", "profile-1", "", "", "", "go", "foreign", false, false, nil)
			return err
		},
		"prepare": func(svc *Service) error {
			_, err := svc.PrepareTaskSession(context.Background(), "t1", "profile-1", "", "", "foreign", false)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			repo := setupTestRepo(t)
			seedSession(t, repo, "t1", "s1", "step1")
			steps := newMockStepGetter()
			steps.steps["foreign"] = &wfmodels.WorkflowStep{ID: "foreign", WorkflowID: "wf-source"}
			tasks := newMockTaskRepo()
			seedMockTaskState(tasks, "t1", "IN_PROGRESS")
			svc := createTestServiceWithScheduler(repo, steps, tasks, &mockAgentManager{})
			require.ErrorIs(t, start(svc), executor.ErrTaskMovedBeforeLaunch)
			task, err := repo.GetTask(context.Background(), "t1")
			require.NoError(t, err)
			require.Equal(t, "step1", task.WorkflowStepID)
			sessions, err := repo.ListTaskSessions(context.Background(), "t1")
			require.NoError(t, err)
			require.Len(t, sessions, 1)
		})
	}
}

func TestAutomationHoldsOnlyTasksOfItsWorkspace(t *testing.T) {
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
	_, err := repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws1' WHERE id = 'task1'`)
	require.NoError(t, err)
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	// Only a task with a repository can use the wrong workspace's authority.
	_, err = repo.DB().Exec(`UPDATE task_sessions SET repository_id = 'repo-1' WHERE id = 'session1'`)
	require.NoError(t, err)
	selected, err := repo.GetTask(context.Background(), "task1")
	require.NoError(t, err)

	_, _, err = svc.holdAutomationTask(context.Background(), &automation.Automation{ID: "a", WorkspaceID: "ws-source"}, selected)
	require.ErrorIs(t, err, executor.ErrTaskMovedBeforeLaunch)
	source := &automation.Automation{ID: "a", WorkspaceID: "ws1"}
	_, release, err := svc.holdAutomationTask(context.Background(), source, selected)
	require.NoError(t, err)
	release()
	_, err = repo.DB().Exec(`UPDATE tasks SET workspace_id = 'ws-destination' WHERE id = 'task1'`)
	require.NoError(t, err)
	_, _, err = svc.holdAutomationTask(context.Background(), source, selected)
	require.Error(t, err, "task that moved after it was selected")
}
