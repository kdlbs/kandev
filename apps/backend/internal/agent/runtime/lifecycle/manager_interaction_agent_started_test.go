package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestAgentStartedCancelRetiresCustomACPProcess(t *testing.T) {
	shortenAgentStartedCancelWait(t)
	manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusRunning, nil)
	execution.AgentID = "custom-acp"
	mockHTTPStopState(t, mock, "running")

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	t.Cleanup(cancel)
	require.NoError(t, manager.CancelAgent(ctx, execution.ID))

	require.Contains(t, mockActionLog(t, mock), "agent.cancel")
	require.Contains(t, mockHTTPLog(t, mock), "agent-stop")
	require.Greater(t, mockStatusCallCount(t, mock), 0)
	require.Equal(t, v1.AgentStatusReady, execution.Status)
}

func TestAgentStartedCancelKeepsOpenCodeProcessAfterTurnEnd(t *testing.T) {
	shortenAgentStartedCancelWait(t)
	manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusRunning, nil)
	execution.AgentID = agents.OpenCodeACPAgentID
	mockHTTPStopState(t, mock, "running")
	mock.mu.Lock()
	handler := mock.handler
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.cancel" {
			response, _ := ws.NewResponse(msg.ID, msg.Action, map[string]any{
				"success":                              true,
				"provider_turn_end_evidence_supported": true,
			})
			return response
		}
		return handler(msg)
	}
	mock.mu.Unlock()

	done := make(chan error, 1)
	go func() {
		done <- manager.CancelAgent(context.Background(), execution.ID)
	}()
	require.Eventually(t, func() bool {
		return actionLogContains(mockActionLog(t, mock), "agent.cancel")
	}, time.Second, time.Millisecond)

	require.True(t, manager.handleCompleteEvent(execution, &agentctl.AgentEvent{
		Type:                    "complete",
		SessionID:               execution.ACPSessionID(),
		ProviderTurnEndEvidence: true,
	}))
	require.NoError(t, <-done)
	require.NotContains(t, mockHTTPLog(t, mock), "agent-stop")
	require.Equal(t, v1.AgentStatusReady, execution.Status)
}

func TestAgentStartedCancelKeepsOpenCodeProcessAfterNativeInterrupt(t *testing.T) {
	manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusRunning, nil)
	execution.AgentID = agents.OpenCodeACPAgentID
	mockHTTPStopState(t, mock, "running")
	mock.mu.Lock()
	handler := mock.handler
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.cancel" {
			response, _ := ws.NewResponse(msg.ID, msg.Action, map[string]any{
				"success":                              true,
				"native_interruption_confirmed":        true,
				"provider_turn_end_evidence_supported": false,
			})
			return response
		}
		return handler(msg)
	}
	mock.mu.Unlock()

	require.NoError(t, manager.CancelAgent(context.Background(), execution.ID))
	require.NotContains(t, mockHTTPLog(t, mock), "agent-stop")
	require.Equal(t, v1.AgentStatusReady, execution.Status)
}

func TestAgentStartedCancelRetiresAfterSyntheticCompletion(t *testing.T) {
	shortenAgentStartedCancelWait(t)
	manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusRunning, nil)
	mockHTTPStopState(t, mock, "running")
	activityEpoch := execution.promptActivityEpochSnapshot()
	execution.providerTurnEndSequence.Store(7)
	cancelEntered := make(chan struct{})
	releaseCancel := make(chan struct{})
	cancelReleased := false
	t.Cleanup(func() {
		if !cancelReleased {
			close(releaseCancel)
		}
	})
	mock.mu.Lock()
	handler := mock.handler
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.cancel" {
			close(cancelEntered)
			<-releaseCancel
			response, _ := ws.NewResponse(msg.ID, msg.Action, map[string]any{
				"success":                              true,
				"provider_turn_end_evidence_supported": true,
			})
			return response
		}
		return handler(msg)
	}
	mock.mu.Unlock()

	done := make(chan error, 1)
	go func() {
		done <- manager.CancelAgent(context.Background(), execution.ID)
	}()
	select {
	case <-cancelEntered:
	case <-time.After(time.Second):
		t.Fatal("cancellation did not reach the agentctl peer")
	}

	manager.handleAgentEvent(execution, agentctl.AgentEvent{
		Type:      "message_chunk",
		SessionID: execution.SessionID,
		Text:      "late output before synthetic idle completion",
	})
	require.True(t, manager.handleCompleteEvent(execution, &agentctl.AgentEvent{
		Type:      "complete",
		SessionID: execution.ACPSessionID(),
		Data: map[string]any{
			"synthetic":        true,
			"synthetic_reason": "async_turn_idle",
		},
	}), "the synthetic completion must settle the execution state")
	require.Greater(t, execution.promptActivityEpochSnapshot(), activityEpoch,
		"the post-snapshot output must reach lifecycle")
	require.Equal(t, v1.AgentStatusReady, execution.Status,
		"the synthetic completion must settle the execution state")
	close(releaseCancel)
	cancelReleased = true

	require.NoError(t, <-done)
	require.Contains(t, mockHTTPLog(t, mock), "agent-stop",
		"a silence-based synthetic completion cannot confirm Stop")
	require.Equal(t, v1.AgentStatusReady, execution.Status)
}

func TestAgentStartedCancelUsesFreshConversationWithoutNativeResume(t *testing.T) {
	shortenAgentStartedCancelWait(t)
	manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusRunning, nil)
	manager.profileResolver = agentStartedProfileResolver{}
	mockHTTPStopState(t, mock, "running")
	previousSessionID := execution.ACPSessionID()

	require.NoError(t, manager.CancelAgent(context.Background(), execution.ID))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	result, err := manager.PromptAgent(ctx, execution.ID, "continue", nil, true)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotEqual(t, previousSessionID, execution.ACPSessionID())
	actions := mockActionLog(t, mock)
	require.Contains(t, actions, "agent.session.new")
	require.NotContains(t, actions, "agent.session.load")
	require.Equal(t, 1, actionCount(actions, "agent.prompt"))
}

func actionLogContains(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func actionCount(values []string, expected string) int {
	count := 0
	for _, value := range values {
		if value == expected {
			count++
		}
	}
	return count
}
