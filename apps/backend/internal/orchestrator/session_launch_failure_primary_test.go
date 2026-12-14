package orchestrator

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

// A refused secondary session must keep its own error without failing the
// primary session's task state.
func TestLaunchSession_SecondaryRefusalPreservesPrimaryTask(t *testing.T) {
	const taskID = "task-secondary-refusal"
	const primarySessionID = "session-secondary-primary"

	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, primarySessionID, models.TaskSessionStateWaitingForInput)
	require.NoError(t, repo.SetSessionPrimary(ctx, primarySessionID))

	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	launchErr := models.ErrExecutionRotated
	agentMgr := &mockAgentManager{
		launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			return nil, launchErr
		},
	}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.taskRepo = newTaskServiceStateRepository(repo, bus.NewMemoryEventBus(testLogger()))
	svc.executor.SetOnSessionStateChange(func(
		callbackCtx context.Context, callbackTaskID, callbackSessionID string,
		state models.TaskSessionState, errorMessage string,
	) error {
		svc.updateTaskSessionState(callbackCtx, callbackTaskID, callbackSessionID, state, errorMessage, true)
		return nil
	})
	svc.executor.SetOnEarlyLaunchTaskStateReconcile(svc.reconcileTaskStateForEarlyLaunchFailure)

	_, err := svc.LaunchSession(ctx, &LaunchSessionRequest{
		TaskID: taskID, Intent: IntentStart, AgentProfileID: "profile-1", Prompt: "start the work",
	})
	require.ErrorIs(t, err, launchErr)

	sessions, err := repo.ListTaskSessions(ctx, taskID)
	require.NoError(t, err)
	require.Len(t, sessions, 2)
	var failedSecondary *models.TaskSession
	for _, session := range sessions {
		if session.ID == primarySessionID {
			require.Equal(t, models.TaskSessionStateWaitingForInput, session.State,
				"the primary session must keep waiting")
			require.True(t, session.IsPrimary)
			continue
		}
		failedSecondary = session
	}
	require.NotNil(t, failedSecondary, "a secondary session was created")
	require.Equal(t, models.TaskSessionStateFailed, failedSecondary.State)
	require.False(t, failedSecondary.IsPrimary)
	require.NotEmpty(t, failedSecondary.ErrorMessage)

	task, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	require.Equal(t, v1.TaskStateInProgress, task.State,
		"a secondary launch refusal must not fail the task")
}

// A prepared secondary session follows the same ownership rule: its refusal
// must not schedule or fail the primary session's task card.
func TestLaunchSession_PreparedSecondaryRefusalPreservesPrimaryTask(t *testing.T) {
	const taskID = "task-prepared-secondary-refusal"
	const primarySessionID = "session-prepared-primary"
	const secondarySessionID = "session-prepared-secondary"

	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, primarySessionID, models.TaskSessionStateWaitingForInput)
	require.NoError(t, repo.SetSessionPrimary(ctx, primarySessionID))
	now := time.Now().UTC()
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: secondarySessionID, TaskID: taskID, State: models.TaskSessionStateCreated,
		AgentProfileID: "profile-1", StartedAt: now, UpdatedAt: now,
	}))

	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	launchErr := models.ErrExecutionRotated
	agentMgr := &mockAgentManager{
		launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			return nil, launchErr
		},
	}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.taskRepo = newTaskServiceStateRepository(repo, bus.NewMemoryEventBus(testLogger()))
	svc.executor.SetOnSessionStateChange(func(
		callbackCtx context.Context, callbackTaskID, callbackSessionID string,
		state models.TaskSessionState, errorMessage string,
	) error {
		svc.updateTaskSessionState(callbackCtx, callbackTaskID, callbackSessionID, state, errorMessage, true)
		return nil
	})
	svc.executor.SetOnEarlyLaunchTaskStateReconcile(svc.reconcileTaskStateForEarlyLaunchFailure)

	_, err := svc.LaunchSession(ctx, &LaunchSessionRequest{
		TaskID: taskID, SessionID: secondarySessionID, Intent: IntentStartCreated,
		AgentProfileID: "profile-1", Prompt: "start the prepared work",
	})
	require.ErrorIs(t, err, launchErr)

	primary, err := repo.GetTaskSession(ctx, primarySessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, primary.State)
	require.True(t, primary.IsPrimary)

	secondary, err := repo.GetTaskSession(ctx, secondarySessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateFailed, secondary.State)
	require.False(t, secondary.IsPrimary)
	require.NotEmpty(t, secondary.ErrorMessage)

	task, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	require.Equal(t, v1.TaskStateInProgress, task.State,
		"a refused prepared secondary start must keep the prior card state")
}

// A prepared secondary start must still respect terminal task eligibility.
// Skipping the SCHEDULING write for a secondary session must not skip the
// completed-task refusal.
func TestLaunchSession_PreparedSecondaryCannotStartCompletedTask(t *testing.T) {
	const taskID = "task-completed-prepared-secondary"
	const primarySessionID = "session-completed-primary"
	const secondarySessionID = "session-completed-secondary"

	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, primarySessionID, models.TaskSessionStateWaitingForInput)
	require.NoError(t, repo.SetSessionPrimary(ctx, primarySessionID))
	require.NoError(t, repo.UpdateTaskState(ctx, taskID, v1.TaskStateCompleted))
	now := time.Now().UTC()
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: secondarySessionID, TaskID: taskID, State: models.TaskSessionStateCreated,
		AgentProfileID: "profile-1", StartedAt: now, UpdatedAt: now,
	}))

	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateCompleted)
	var launches atomic.Int32
	agentMgr := &mockAgentManager{
		launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			launches.Add(1)
			return nil, nil
		},
	}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.taskRepo = newTaskServiceStateRepository(repo, bus.NewMemoryEventBus(testLogger()))

	_, err := svc.LaunchSession(ctx, &LaunchSessionRequest{
		TaskID: taskID, SessionID: secondarySessionID, Intent: IntentStartCreated,
		AgentProfileID: "profile-1", Prompt: "start the prepared work",
	})
	require.ErrorContains(t, err, "cannot schedule session")
	require.Zero(t, launches.Load(), "a completed task must not launch an agent")

	task, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	require.Equal(t, v1.TaskStateCompleted, task.State)
}
