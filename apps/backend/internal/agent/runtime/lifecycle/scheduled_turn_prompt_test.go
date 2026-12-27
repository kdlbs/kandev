package lifecycle

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/common/logger"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestSessionPromptRetriesWhileScheduledTurnOwnsAgentCtl(t *testing.T) {
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)
	var prompts atomic.Int32
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.prompt" && prompts.Add(1) == 1 {
			resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict,
				"scheduled turn in progress", map[string]interface{}{"kind": "scheduled_turn_active"})
			return resp
		}
		return mock.defaultHandler(msg)
	}
	sm := NewSessionManager(logger.Default(), nil)
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	streamCtx, streamCancel := context.WithCancel(context.Background())
	t.Cleanup(streamCancel)
	if err := client.StreamUpdates(streamCtx, func(agentctl.AgentEvent) {}, nil, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-mock.wsConnected:
	case <-time.After(2 * time.Second):
		t.Fatal("mock server did not see the agent stream connection")
	}
	execution := &AgentExecution{
		ID: "execution-scheduled-prompt", TaskID: "task-1", SessionID: "session-1",
		Status: v1.AgentStatusReady, agentctl: client,
		promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	execution.SetACPSessionIDForTesting("test-session-123")
	if _, err := sm.sendPrompt(
		context.Background(), execution, "queued foreground prompt", false, nil, true,
		sendPromptCallbacks{}, false,
	); err != nil {
		t.Fatalf("sendPrompt after scheduled refusal: %v", err)
	}
	if got := prompts.Load(); got != 2 {
		t.Fatalf("prompt attempts = %d, want conflict refusal then one accepted retry", got)
	}
}

func TestSessionPromptScheduledWaitFailurePreservesRefusal(t *testing.T) {
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)
	execution := &AgentExecution{
		ID: "execution-scheduled-wait-failure", TaskID: "task-1", SessionID: "session-1",
		Status:       v1.AgentStatusReady,
		promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.prompt" {
			resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict,
				"scheduled turn in progress", map[string]interface{}{"kind": "scheduled_turn_active"})
			return resp
		}
		return mock.defaultHandler(msg)
	}
	mock.afterResponse = func(msg ws.Message) {
		if msg.Action != "agent.prompt" {
			return
		}
		execution.promptDoneCh <- PromptCompletionSignal{
			IsError:          true,
			Error:            "cancel escalated: agent did not complete turn within timeout",
			PromptGeneration: 1,
		}
	}
	sm := NewSessionManager(logger.Default(), nil)
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	execution.agentctl = client
	streamCtx, streamCancel := context.WithCancel(context.Background())
	t.Cleanup(streamCancel)
	if err := client.StreamUpdates(streamCtx, func(agentctl.AgentEvent) {}, nil, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-mock.wsConnected:
	case <-time.After(2 * time.Second):
		t.Fatal("mock server did not see the agent stream connection")
	}
	execution.SetACPSessionIDForTesting("test-session-123")
	execution.promptLifecycleMu.Lock()
	beginScheduledTurnLocked(execution, recoveredScheduledOperationID)
	execution.promptLifecycleMu.Unlock()
	_, err := sm.sendPrompt(context.Background(), execution, "queued foreground prompt", false, nil, true, sendPromptCallbacks{}, false)
	if err == nil {
		t.Fatal("sendPrompt succeeded after cancelled scheduled wait")
	}
	var notSent *agentctl.RequestNotSentError
	if !errors.As(err, &notSent) {
		t.Fatalf("sendPrompt error = %v, want RequestNotSentError", err)
	}
	if !errors.Is(err, ErrCancelEscalated) || !errors.Is(err, agentctl.ErrScheduledTurnActive) {
		t.Fatalf("sendPrompt error = %v, want both refusal and escalation", err)
	}
}
