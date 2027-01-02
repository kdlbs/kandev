package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/events"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func newCopilotAsyncCancelFixture(t *testing.T, status v1.AgentStatus, barrier chan struct{}) (*Manager, *AgentExecution, *mockAgentServer) {
	t.Helper()
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)
	mock.handler = func(msg ws.Message) *ws.Message {
		switch msg.Action {
		case "agent.cancel":
			resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]any{"success": true})
			return resp
		case "agent.session.load":
			resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]any{
				"success":    true,
				"session_id": "native-copilot-session",
			})
			return resp
		default:
			return mock.defaultHandler(msg)
		}
	}

	manager := newTestManager(t)
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	streamCtx, streamCancel := context.WithCancel(context.Background())
	t.Cleanup(streamCancel)
	require.NoError(t, client.StreamUpdates(streamCtx, func(agentctl.AgentEvent) {}, nil, nil))
	waitForWSConnected(t, mock)

	execution := &AgentExecution{
		ID:             "exec-copilot-async",
		TaskID:         "task-copilot-async",
		SessionID:      "session-copilot-async",
		AgentID:        agents.CopilotACPAgentID,
		AgentProfileID: "profile-copilot",
		Status:         status,
		WorkspacePath:  t.TempDir(),
		agentctl:       client,
		promptDoneCh:   make(chan PromptCompletionSignal, 1),
	}
	execution.setACPSessionID("native-copilot-session")
	execution.setSessionInitialized(true)
	execution.beginStartupAttempt()
	if barrier != nil {
		execution.promptFinishedMu.Lock()
		execution.promptFinished = barrier
		execution.promptFinishedMu.Unlock()
	}
	require.NoError(t, manager.executionStore.Add(execution))
	return manager, execution, mock
}

func shortenAgentStartedCancelWait(t *testing.T) {
	t.Helper()
	previousCancelWait := cancelWaitTimeout
	cancelWaitTimeout = 50 * time.Millisecond
	t.Cleanup(func() { cancelWaitTimeout = previousCancelWait })
}

func mockHTTPStopState(t *testing.T, mock *mockAgentServer, status string) {
	t.Helper()
	mock.mu.Lock()
	mock.agentStatus = status
	mock.stopAgentProcessFails = false
	mock.stopAgentProcessRunning = false
	mock.mu.Unlock()
}

func mockHTTPStopFailure(t *testing.T, mock *mockAgentServer) {
	t.Helper()
	mock.mu.Lock()
	mock.stopAgentProcessFails = true
	mock.stopAgentProcessRunning = false
	mock.agentStatus = "running"
	mock.mu.Unlock()
}

func mockHTTPLog(t *testing.T, mock *mockAgentServer) []string {
	t.Helper()
	mock.mu.Lock()
	defer mock.mu.Unlock()
	return append([]string(nil), mock.httpActionLog...)
}

func mockStatusCallCount(t *testing.T, mock *mockAgentServer) int {
	t.Helper()
	mock.mu.Lock()
	defer mock.mu.Unlock()
	return mock.statusCalls
}

func mockActionLog(t *testing.T, mock *mockAgentServer) []string {
	t.Helper()
	mock.mu.Lock()
	defer mock.mu.Unlock()
	return append([]string(nil), mock.actionLog...)
}

type agentStartedProfileResolver struct {
	nativeResume bool
}

func (r agentStartedProfileResolver) ResolveProfile(context.Context, string) (*AgentProfileInfo, error) {
	return &AgentProfileInfo{
		ProfileID:           "profile-copilot",
		AgentID:             agents.CopilotACPAgentID,
		AgentName:           agents.CopilotACPAgentID,
		Model:               "copilot-test-model",
		NativeSessionResume: r.nativeResume,
	}, nil
}

func TestCopilotAsyncCancel(t *testing.T) {
	shortenAgentStartedCancelWait(t)
	for _, scenario := range []struct {
		name    string
		barrier bool
	}{
		{name: "nil waiter"},
		{name: "closed waiter", barrier: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var barrier chan struct{}
			if scenario.barrier {
				closed := make(chan struct{})
				close(closed)
				barrier = closed
			}
			manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusRunning, barrier)
			mockHTTPStopState(t, mock, "running")

			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			t.Cleanup(cancel)
			err := manager.CancelAgent(ctx, execution.ID)
			require.NoError(t, err)

			log := mockHTTPLog(t, mock)
			require.Contains(t, log, "agent-stop")
			require.Greater(t, mockStatusCallCount(t, mock), 0)
			require.Equal(t, v1.AgentStatusReady, execution.Status)
		})
	}
}

func TestCopilotAsyncCancelUnconfirmedStopFails(t *testing.T) {
	shortenAgentStartedCancelWait(t)
	manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusRunning, nil)
	mockHTTPStopFailure(t, mock)

	err := manager.CancelAgent(context.Background(), execution.ID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "exit is unconfirmed")
	require.Contains(t, mockHTTPLog(t, mock), "agent-stop")
	require.Equal(t, v1.AgentStatusRunning, execution.Status)
	require.True(t, execution.agentctl.HasAgentStream(), "a denied stop must leave the live process observable")
	mock.mu.Lock()
	mock.stopAgentProcessFails = false
	mock.mu.Unlock()
	require.NoError(t, manager.CancelAgent(t.Context(), execution.ID))
	require.Equal(t, v1.AgentStatusReady, execution.Status)
}

func TestCopilotAsyncCancelDoesNotConfirmRunningExit(t *testing.T) {
	shortenAgentStartedCancelWait(t)
	previousExitTimeout := agentStartedInterruptExitTimeout
	previousExitPoll := agentStartedInterruptExitPoll
	agentStartedInterruptExitTimeout = 40 * time.Millisecond
	agentStartedInterruptExitPoll = 5 * time.Millisecond
	t.Cleanup(func() {
		agentStartedInterruptExitTimeout = previousExitTimeout
		agentStartedInterruptExitPoll = previousExitPoll
	})

	manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusRunning, nil)
	mock.mu.Lock()
	mock.stopAgentProcessRunning = true
	mock.agentStatus = "running"
	mock.mu.Unlock()

	err := manager.CancelAgent(context.Background(), execution.ID)
	require.ErrorIs(t, err, ErrAgentStartedInterruptUnconfirmed)
	require.False(t, execution.agentStartedTurnRetired.Load())
	require.Equal(t, v1.AgentStatusRunning, execution.Status)
	require.Contains(t, mockHTTPLog(t, mock), "agent-stop")
}

func TestCopilotAsyncCancelRejectsSuccessorBeforeExitConfirmation(t *testing.T) {
	shortenAgentStartedCancelWait(t)
	manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusRunning, nil)
	gate := make(chan struct{})
	mock.mu.Lock()
	mock.statusGate = gate
	mock.stopAgentProcessFails = false
	mock.stopAgentProcessRunning = false
	mock.agentStatus = "running"
	mock.mu.Unlock()

	done := make(chan error, 1)
	go func() {
		done <- manager.CancelAgent(context.Background(), execution.ID)
	}()
	require.Eventually(t, func() bool {
		return mockStatusCallCount(t, mock) > 0
	}, time.Second, time.Millisecond)

	generation, err := manager.executionStore.BeginPrompt(execution.ID)
	require.NoError(t, err)
	manager.executionStore.MarkPromptDispatched(execution.ID, generation)
	close(gate)

	require.ErrorIs(t, <-done, ErrPromptActivityNotOwned)
	require.False(t, execution.agentStartedTurnRetired.Load())
	require.Equal(t, v1.AgentStatusRunning, execution.Status)
}

func TestCopilotAsyncCancelStaleRestartCannotIssueStop(t *testing.T) {
	manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusRunning, nil)
	mockHTTPStopState(t, mock, "running")

	execution.remoteInstanceLifecycleMu.Lock()
	released := false
	t.Cleanup(func() {
		if !released {
			execution.remoteInstanceLifecycleMu.Unlock()
		}
	})

	done := make(chan error, 1)
	go func() {
		done <- manager.CancelAgent(context.Background(), execution.ID)
	}()
	require.Eventually(t, func() bool {
		return goroutineParkedIn("cancelAgentExecution", "ctxmutex.(*Mutex).LockContext")
	}, time.Second, time.Millisecond,
		"cancellation did not fence process replacement before acquiring the stop client")

	execution.beginStartupAttempt()
	execution.remoteInstanceLifecycleMu.Unlock()
	released = true

	require.ErrorIs(t, <-done, ErrPromptActivityNotOwned)
	require.False(t, execution.agentStartedTurnRetired.Load())
	require.NotContains(t, mockHTTPLog(t, mock), "agent-stop")
	require.NotContains(t, mockActionLog(t, mock), "agent.cancel", "the replacement must not receive the old cancellation")
}

func TestCopilotAsyncCancelReplacementResumesNativeSession(t *testing.T) {
	shortenAgentStartedCancelWait(t)
	manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusRunning, nil)
	manager.profileResolver = agentStartedProfileResolver{nativeResume: true}
	retainSuccessfulDeliveryStartup(execution)

	require.NoError(t, manager.CancelAgent(context.Background(), execution.ID))
	require.True(t, execution.agentStartedTurnRetired.Load())
	require.Equal(t, v1.AgentStatusReady, execution.Status)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	result, err := manager.PromptAgent(ctx, execution.ID, "replacement prompt", nil, true)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.False(t, execution.agentStartedTurnRetired.Load())
	require.Equal(t, "native-copilot-session", execution.ACPSessionID())

	log := mockHTTPLog(t, mock)
	require.Contains(t, log, "configure")
	require.Contains(t, log, "start")
	actions := mockActionLog(t, mock)
	require.Contains(t, actions, "agent.session.load")
	require.Contains(t, actions, "agent.prompt")

	require.False(t, manager.handleCompleteEvent(execution, &agentctl.AgentEvent{
		Type:             "complete",
		SessionID:        execution.SessionID,
		PromptGeneration: 99,
	}), "a stale callback must not settle the replacement prompt")
}

func TestCopilotAsyncCancelCompletedNumberedPromptThenAsyncWake(t *testing.T) {
	shortenAgentStartedCancelWait(t)
	manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusRunning, nil)
	manager.profileResolver = agentStartedProfileResolver{nativeResume: true}

	generation, err := manager.executionStore.BeginPrompt(execution.ID)
	require.NoError(t, err)
	execution.setPromptTurnID("numbered-turn")
	manager.executionStore.MarkPromptDispatched(execution.ID, generation)
	require.True(t, manager.handleCompleteEvent(execution, &agentctl.AgentEvent{
		Type:             "complete",
		SessionID:        execution.SessionID,
		PromptGeneration: generation,
		TurnID:           "numbered-turn",
	}))
	require.Equal(t, v1.AgentStatusReady, execution.Status)

	manager.handleAgentEvent(execution, agentctl.AgentEvent{
		Type:             "tool_call",
		SessionID:        execution.SessionID,
		PromptGeneration: 0,
		ToolCallID:       "async-wake-tool",
	})
	require.Equal(t, v1.AgentStatusRunning, execution.Status,
		"async tool activity must wake the completed numbered prompt")

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	t.Cleanup(cancel)
	require.NoError(t, manager.CancelAgent(ctx, execution.ID))
	require.True(t, execution.agentStartedTurnRetired.Load())
	require.Contains(t, mockHTTPLog(t, mock), "agent-stop")

	execution.setPromptTurnID("replacement-turn")
	require.Equal(t, "replacement-turn", execution.promptTurnIDSnapshot(),
		"replacement turn must be bound before resume")
	require.NoError(t, manager.ensureAgentStartedTurnResumed(context.Background(), execution),
		"native resume should not require a cold replacement")
	require.Equal(t, "replacement-turn", execution.promptTurnIDSnapshot(),
		"native resume must preserve the replacement turn ID")
	result, err := manager.PromptAgent(context.Background(), execution.ID, "replacement prompt", nil, true)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.False(t, execution.agentStartedTurnRetired.Load())
	require.Equal(t, "replacement-turn", execution.promptTurnIDSnapshot(),
		"native replacement must preserve the replacement turn ID")
	require.Greater(t, execution.promptGeneration, generation, "a resumed prompt must not reuse the previous generation")
	require.False(t, manager.handleCompleteEvent(execution, &agentctl.AgentEvent{
		Type: "complete", SessionID: execution.SessionID, PromptGeneration: generation,
	}))
	require.Equal(t, "native-copilot-session", execution.ACPSessionID())

	mockBus, ok := manager.eventBus.(*MockEventBus)
	require.True(t, ok)
	require.Eventually(t, func() bool {
		mockBus.mu.Lock()
		defer mockBus.mu.Unlock()
		for _, event := range mockBus.PublishedEvents {
			if event.Type == events.AgentBootReady {
				return true
			}
		}
		return false
	}, time.Second, time.Millisecond,
		"native replacement must publish boot-ready asynchronously after prompt ownership is released")
}

func TestCopilotAsyncCancelDoesNotRetireControlCases(t *testing.T) {
	t.Run("idle Copilot", func(t *testing.T) {
		manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusReady, nil)
		require.NoError(t, manager.CancelAgent(context.Background(), execution.ID))
		require.NotContains(t, mockHTTPLog(t, mock), "agent-stop")
	})

	t.Run("numbered Copilot prompt", func(t *testing.T) {
		manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusRunning, make(chan struct{}))
		generation, err := manager.executionStore.BeginPrompt(execution.ID)
		require.NoError(t, err)
		manager.executionStore.MarkPromptDispatched(execution.ID, generation)

		done := make(chan error, 1)
		go func() {
			done <- manager.CancelAgent(context.Background(), execution.ID)
		}()
		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(100 * time.Millisecond):
			execution.promptFinishedMu.Lock()
			finished := execution.promptFinished
			execution.promptFinishedMu.Unlock()
			close(finished)
			require.NoError(t, <-done)
		}
		require.NotContains(t, mockHTTPLog(t, mock), "agent-stop")
	})

	t.Run("dispatch-only Copilot prompt", func(t *testing.T) {
		manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusRunning, make(chan struct{}))
		generation, err := manager.executionStore.BeginPrompt(execution.ID)
		require.NoError(t, err)
		manager.executionStore.MarkPromptDispatched(execution.ID, generation)
		execution.dispatchedPromptPending.Store(true)
		require.NoError(t, manager.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
			current.promptCompletionGeneration = generation
		}))

		require.NoError(t, manager.CancelAgent(context.Background(), execution.ID))
		require.NotContains(t, mockHTTPLog(t, mock), "agent-stop")
	})

	t.Run("other provider agent-started turn", func(t *testing.T) {
		shortenAgentStartedCancelWait(t)
		manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusRunning, nil)
		execution.AgentID = "claude-acp"
		require.NoError(t, manager.CancelAgent(context.Background(), execution.ID))
		require.Contains(t, mockHTTPLog(t, mock), "agent-stop")
		require.Equal(t, v1.AgentStatusReady, execution.Status)
	})
}
