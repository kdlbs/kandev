package orchestrator

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func newBusyResumeService(t *testing.T, state models.TaskSessionState) (*Service, *sqliterepo.Repository, *mockAgentManager) {
	t.Helper()
	old := constants.AgentLaunchTimeout
	constants.AgentLaunchTimeout = 2 * time.Second
	t.Cleanup(func() { constants.AgentLaunchTimeout = old })
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", state)
	session, err := repo.GetTaskSession(ctx, "session1")
	require.NoError(t, err)
	session.AgentExecutionID = "exec-old"
	session.AgentProfileID = "profile1"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	seedExecutorRunning(t, repo, "session1", "task1", "exec-old")
	manager := &mockAgentManager{
		isAgentRunning: state == models.TaskSessionStateRunning,
		isAgentReadyFn: func(context.Context, string) bool { return false },
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
	svc.executor = withTestExecutorActor(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
	return svc, repo, manager
}

// @covers AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.12
func TestRepeatedResumeOfAWorkingSessionSucceeds(t *testing.T) {
	ctx := context.Background()
	svc, repo, manager := newBusyResumeService(t, models.TaskSessionStateRunning)
	eb := &mockEventBus{}
	svc.eventBus = eb
	svc.taskRepo = newTaskServiceStateRepository(repo, eb)
	manager.launchAgentFunc = func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		t.Error("unexpected launch")
		return nil, context.Canceled
	}
	execution, err := svc.ResumeTaskSessionWithOptions(ctx, "task1", "session1", executor.ResumeOptions{StartAgentSynchronously: true})
	require.NoError(t, err)
	require.Equal(t, "exec-old", execution.AgentExecutionID)
	require.Equal(t, v1.TaskSessionStateRunning, execution.SessionState)
	session, err := repo.GetTaskSession(ctx, "session1")
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateRunning, session.State)
	task, err := repo.GetTask(ctx, "task1")
	require.NoError(t, err)
	require.Equal(t, v1.TaskStateInProgress, task.State)
	require.Empty(t, manager.stopAgentArgs)
	require.Empty(t, manager.stopAgentWithReasonArgs)
	require.Empty(t, manager.capturedPrompts)
	for _, published := range eb.published() {
		if published.Subject == events.TaskSessionStateChanged {
			require.NotEqual(t, string(models.TaskSessionStateFailed), published.Event.Data.(map[string]any)[metaKeyNewState])
		}
	}
}

// @covers AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.12
func TestResumeTaskSessionSucceedsWhileQueuedTurnIsRunning(t *testing.T) {
	for _, timing := range []string{"before first poll", "during idle probe"} {
		t.Run(timing, func(t *testing.T) {
			ctx := context.Background()
			svc, repo, manager := newBusyResumeService(t, models.TaskSessionStateWaitingForInput)
			svc.turnService = &repoTurnService{repo: repo}
			var running atomic.Bool
			var launches atomic.Int32
			manager.isAgentRunningFn = func(context.Context, string) bool { return running.Load() }
			manager.launchAgentFunc = func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
				launches.Add(1)
				return &executor.LaunchAgentResponse{AgentExecutionID: "exec-new", Status: v1.AgentStatusStarting}, nil
			}
			var turnID string
			startTurn := func() {
				turn, err := svc.turnService.StartTurn(ctx, "session1")
				require.NoError(t, err)
				turnID = turn.ID
				require.NoError(t, repo.UpdateTaskSessionState(ctx, "session1", models.TaskSessionStateRunning, ""))
			}
			manager.startAgentProcessFunc = func(context.Context, string) error {
				running.Store(true)
				if timing == "before first poll" {
					startTurn()
					return nil
				}
				return repo.UpdateTaskSessionState(ctx, "session1", models.TaskSessionStateWaitingForInput, "")
			}
			manager.isAgentReadyFn = func(context.Context, string) bool {
				if running.Load() && turnID == "" {
					startTurn()
				}
				return false
			}
			execution, err := svc.ResumeTaskSessionWithOptions(ctx, "task1", "session1", executor.ResumeOptions{StartAgentSynchronously: true})
			require.NoError(t, err)
			require.Equal(t, v1.TaskSessionStateRunning, execution.SessionState)
			require.Equal(t, "exec-new", execution.AgentExecutionID)
			active, err := repo.GetActiveTurnBySessionID(ctx, "session1")
			require.NoError(t, err)
			require.NotNil(t, active)
			require.Equal(t, turnID, active.ID)
			require.EqualValues(t, 1, launches.Load())
			require.Empty(t, manager.stopAgentArgs)
			require.Empty(t, manager.stopAgentWithReasonArgs)
			require.Empty(t, manager.capturedPrompts)
		})
	}
}

// @covers AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.13
func TestResumeWithContinuationStillWaitsForAnIdleAgent(t *testing.T) {
	svc, _, _ := newBusyResumeService(t, models.TaskSessionStateRunning)
	continued := false
	_, err := svc.resumeTaskSessionWithContinuation(context.Background(), "task1", "session1", executor.ResumeOptions{},
		func(context.Context, *resumeAttempt, *executor.TaskExecution) error { continued = true; return nil })
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.False(t, continued)
}

// @covers AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.13
func TestResumeStartedGuards(t *testing.T) {
	for _, tc := range []struct {
		state   models.TaskSessionState
		message string
	}{
		{models.TaskSessionStateRunning, "deadline exceeded"},
		{models.TaskSessionStateWaitingForInput, ErrAgentNotReadyForPrompt.Error()},
		{models.TaskSessionStateFailed, "session failed"},
		{models.TaskSessionStateCancelled, "unexpected state"},
		{models.TaskSessionStateCompleted, "unexpected state"},
	} {
		t.Run(string(tc.state), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				repo := setupTestRepo(t)
				seedTaskAndSession(t, repo, "task1", "session1", tc.state)
				svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
				session, err := svc.waitForResumedSessionStarted(context.Background(), "session1")
				require.Nil(t, session)
				require.ErrorContains(t, err, tc.message)
				if tc.state == models.TaskSessionStateRunning || tc.state == models.TaskSessionStateWaitingForInput {
					var expiry *sessionRuntimeWaitExpiry
					require.ErrorAs(t, err, &expiry)
				}
			})
		})
	}
}

// @covers AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.13
func TestResumedIdlePromptReadinessKeepsItsOwnTimeout(t *testing.T) {
	oldLaunchTimeout := constants.AgentLaunchTimeout
	oldPromptTimeout := agentPromptReadyTimeout
	oldPromptInterval := agentPromptReadyInterval
	constants.AgentLaunchTimeout = 700 * time.Millisecond
	agentPromptReadyTimeout = 500 * time.Millisecond
	agentPromptReadyInterval = 10 * time.Millisecond
	t.Cleanup(func() {
		constants.AgentLaunchTimeout = oldLaunchTimeout
		agentPromptReadyTimeout = oldPromptTimeout
		agentPromptReadyInterval = oldPromptInterval
	})

	synctest.Test(t, func(t *testing.T) {
		repo := setupTestRepo(t)
		seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
		manager := &mockAgentManager{isAgentReadyFn: func(context.Context, string) bool { return false }}
		svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)

		_, err := svc.waitForResumedSessionStarted(context.Background(), "session1")

		require.ErrorIs(t, err, ErrAgentNotReadyForPrompt,
			"prompt readiness must retain its timeout after the launch wait expires")
		require.ErrorIs(t, err, context.DeadlineExceeded)
	})
}

// @covers AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.12
func TestResumedSessionReloadsStateAfterLivenessProbe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo := setupTestRepo(t)
		seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateRunning)
		manager := &mockAgentManager{
			isAgentRunningFn: func(ctx context.Context, sessionID string) bool {
				return repo.UpdateTaskSessionState(ctx, sessionID, models.TaskSessionStateWaitingForInput, "") == nil
			},
			isAgentReadyFn: func(context.Context, string) bool { return true },
		}
		svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)

		session, err := svc.waitForResumedSessionStarted(context.Background(), "session1")

		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
	})
}
