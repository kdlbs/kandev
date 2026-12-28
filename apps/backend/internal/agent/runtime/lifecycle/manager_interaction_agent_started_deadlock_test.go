package lifecycle

import (
	"context"
	"sync"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

// blockReadyUntilCancelReturns models the orchestrator's synchronous
// agent.ready subscriber, which waits for the in-flight cancellation.
func blockReadyUntilCancelReturns(t *testing.T, manager *Manager) (entered, release func()) {
	t.Helper()
	enteredCh := make(chan struct{})
	releaseCh := make(chan struct{})
	var enterOnce, releaseOnce sync.Once
	release = func() { releaseOnce.Do(func() { close(releaseCh) }) }
	t.Cleanup(release)
	mockBus, ok := manager.eventBus.(*MockEventBus)
	require.True(t, ok)
	mockBus.OnPublish = func(_ string, event *bus.Event) {
		if event.Type != events.AgentReady {
			return
		}
		enterOnce.Do(func() { close(enteredCh) })
		<-releaseCh
	}
	entered = func() {
		select {
		case <-enteredCh:
		case <-time.After(2 * time.Second):
			t.Fatal("agent.ready was never published")
		}
	}
	return entered, release
}

func startCancel(manager *Manager, executionID string) <-chan error {
	done := make(chan error, 1)
	go func() { done <- manager.CancelAgent(context.Background(), executionID) }()
	return done
}

func requireCancelReturns(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("cancellation deadlocked against the agent.ready publication")
	}
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.12
func TestAgentStartedCancelConfirmsTurnEndWhileReadyPublicationBlocks(t *testing.T) {
	manager, execution, mock := newCopilotAsyncCancelFixture(t, v1.AgentStatusRunning, nil)
	execution.AgentID = claudeACPAgentID
	cancelReceived := make(chan struct{})
	var cancelOnce sync.Once
	fallback := mock.handler
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action != "agent.cancel" {
			return fallback(msg)
		}
		cancelOnce.Do(func() { close(cancelReceived) })
		resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]any{
			"success": true, "provider_turn_end_evidence_supported": true,
		})
		return resp
	}
	_, release := blockReadyUntilCancelReturns(t, manager)

	done := startCancel(manager, execution.ID)
	<-cancelReceived
	go manager.handleCompleteEvent(execution, &agentctl.AgentEvent{
		Type:                    "complete",
		SessionID:               execution.ACPSessionID(),
		ProviderTurnEndEvidence: true,
	})

	requireCancelReturns(t, done)
	release()
	require.NotContains(t, mockHTTPLog(t, mock), "agent-stop",
		"a confirmed turn end must not retire the agent process")
}
