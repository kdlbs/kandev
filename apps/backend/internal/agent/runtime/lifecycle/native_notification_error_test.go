package lifecycle

import (
	"testing"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func syntheticAsyncErrorEvent(sessionID, streamID string, sequence uint64) agentctl.AgentEvent {
	return agentctl.AgentEvent{
		Type:             streams.EventTypeError,
		SessionID:        sessionID,
		Error:            "ACP v2 agent reported a foreground error",
		PromptGeneration: 0,
		DeliveryStreamID: streamID,
		DeliverySequence: sequence,
		Data: map[string]any{
			"stop_reason":                         "error",
			streams.AgentEventDataSynthetic:       true,
			streams.AgentEventDataSyntheticReason: streams.SyntheticReasonAsyncTurnIdle,
		},
	}
}

func countFailureEvents(bus *MockEventBusWithTracking) int {
	bus.mu.Lock()
	defer bus.mu.Unlock()
	count := 0
	for _, published := range bus.PublishedEvents {
		if published.Subject == events.AgentFailed {
			count++
		}
	}
	return count
}

func failurePayload(t *testing.T, bus *MockEventBusWithTracking) AgentEventPayload {
	t.Helper()
	bus.mu.Lock()
	defer bus.mu.Unlock()
	for _, published := range bus.PublishedEvents {
		if published.Subject == events.AgentFailed {
			payload, ok := published.Event.Data.(AgentEventPayload)
			require.True(t, ok, "unexpected payload %T", published.Event.Data)
			return payload
		}
	}
	t.Fatal("no failure event")
	return AgentEventPayload{}
}

// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.5
func TestNativeAsyncFailureMarksOnlyLiveAgentStartedWork(t *testing.T) {
	cases := map[string]struct {
		mutate func(*agentctl.AgentEvent)
		want   bool
	}{
		"agent-started work": {func(*agentctl.AgentEvent) {}, true},
		"maintenance only": {func(event *agentctl.AgentEvent) {
			event.Data[streams.AgentEventDataMaintenanceOnly] = true
		}, false},
		"recovered terminal":   {func(event *agentctl.AgentEvent) { event.Recovered = true }, false},
		"no delivery identity": {func(event *agentctl.AgentEvent) { event.DeliveryStreamID, event.DeliverySequence = "", 0 }, false},
		"not synthetic idle": {func(event *agentctl.AgentEvent) {
			delete(event.Data, streams.AgentEventDataSyntheticReason)
		}, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			manager, bus := createTestManagerWithTracking()
			execution := createTestExecution("execution-async-marker", "task", "session")
			execution.setACPSessionID("session")
			execution.promptGeneration = 10
			execution.promptCompletionGeneration = 10
			require.NoError(t, manager.executionStore.Add(execution))
			event := syntheticAsyncErrorEvent("session", "stream", 7)
			tc.mutate(&event)
			manager.handleAgentEvent(execution, event)
			require.Equal(t, tc.want, failurePayload(t, bus).NativeAsyncFailure)
		})
	}
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.2
// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.8
func TestNativeAsyncNotificationErrorSafeguards(t *testing.T) {
	t.Run("pending numbered successor blocks generation-zero error", func(t *testing.T) {
		manager, bus := createTestManagerWithTracking()
		execution := createTestExecution("execution-error-pending", "task", "session")
		execution.setPromptTurnID("successor-turn")
		execution.promptGeneration = 11
		execution.promptCompletionGeneration = 10
		execution.dispatchedPromptPending.Store(true)
		require.NoError(t, manager.executionStore.Add(execution))

		manager.handleAgentEvent(execution, syntheticAsyncErrorEvent("session", "stream", 3))
		require.Zero(t, countFailureEvents(bus))
		require.Equal(t, v1.AgentStatusRunning, execution.Status)
		select {
		case signal := <-execution.promptDoneCh:
			t.Fatalf("generation-zero error released pending successor: %+v", signal)
		default:
		}
	})

	t.Run("stale replaced-session and duplicate errors settle failure once", func(t *testing.T) {
		manager, bus := createTestManagerWithTracking()
		execution := createTestExecution("execution-error-once", "task", "session")
		execution.setACPSessionID("session")
		execution.promptGeneration = 10
		execution.promptCompletionGeneration = 10
		require.NoError(t, manager.executionStore.Add(execution))

		manager.handleAgentEvent(execution, agentctl.AgentEvent{
			Type: streams.EventTypeMessageChunk, SessionID: "session", Text: "observed output",
			PromptGeneration: 0, DeliveryStreamID: "stream", DeliverySequence: 5,
		})
		manager.handleAgentEvent(execution, syntheticAsyncErrorEvent("old-session", "stream", 6))
		require.Zero(t, countFailureEvents(bus), "a replaced native session error must not settle this execution")
		require.Equal(t, v1.AgentStatusRunning, execution.Status)

		manager.handleAgentEvent(execution, syntheticAsyncErrorEvent("session", "stream", 5))
		require.Zero(t, countFailureEvents(bus), "an error older than observed output must not settle this execution")
		require.Equal(t, v1.AgentStatusRunning, execution.Status)

		manager.handleAgentEvent(execution, syntheticAsyncErrorEvent("session", "stream", 7))
		require.Equal(t, 1, countFailureEvents(bus))
		require.Equal(t, v1.AgentStatusFailed, execution.Status)

		manager.handleAgentEvent(execution, syntheticAsyncErrorEvent("session", "stream", 7))
		manager.handleAgentEvent(execution, syntheticAsyncErrorEvent("session", "stream", 8))
		require.Equal(t, 1, countFailureEvents(bus), "a duplicate owned failure must settle once")

		manager.handleAgentEvent(execution, syntheticAsyncIdleEvent("session", "stream", 8))
		manager.handleAgentEvent(execution, syntheticAsyncIdleEvent("session", "stream", 9))
		require.Zero(t, countAgentReadyEvents(bus), "stale success after failure must not resurrect the turn")
		require.Equal(t, v1.AgentStatusFailed, execution.Status)
	})
}
