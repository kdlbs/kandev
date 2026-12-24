package lifecycle

import (
	"context"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestInitialPromptWorkEvidenceRequiresProviderWork(t *testing.T) {
	tests := []struct {
		name  string
		event agentctl.AgentEvent
		want  bool
	}{
		{name: "assistant output", event: agentctl.AgentEvent{Type: "message_chunk", Text: "answer"}, want: true},
		{name: "reasoning", event: agentctl.AgentEvent{Type: "reasoning", ReasoningText: "thinking"}, want: true},
		{name: "tool start", event: agentctl.AgentEvent{Type: "tool_call", ToolCallID: "tool-1"}, want: true},
		{name: "tool result", event: agentctl.AgentEvent{Type: "tool_update", ToolCallID: "tool-1", ToolStatus: "complete"}, want: true},
		{name: "plan", event: agentctl.AgentEvent{Type: "plan", Text: "steps"}, want: true},
		{name: "permission", event: agentctl.AgentEvent{Type: "permission_request", PendingID: "permission-1"}, want: true},
		{name: "user message", event: agentctl.AgentEvent{Type: "message_chunk", Role: "user", Text: "input"}},
		{name: "diagnostic candidate", event: agentctl.AgentEvent{Type: "message_chunk", Text: "candidate", ProviderDiagnosticCandidate: true}},
		{name: "empty update", event: agentctl.AgentEvent{Type: "message_chunk"}},
		{name: "recovered output", event: agentctl.AgentEvent{Type: "message_chunk", Text: "replay", Recovered: true}},
		{name: "settled tool update", event: agentctl.AgentEvent{Type: "tool_update", ToolCallID: "tool-1", ToolStatus: "complete", SettledToolUpdate: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, isInitialPromptWorkEvidence(tt.event))
		})
	}
}

func TestInitialPromptCompletionCallbackRunsOnWorkBeforeTurnEnds(t *testing.T) {
	fixture := setupDispatchCompletionFixture(t, nil, nil)
	accepted := make(chan struct{}, 1)
	failures := make(chan InitialPromptFailure, 1)
	fixture.manager.sessionManager.SetInitialPromptFailureHandler(func(failure InitialPromptFailure) {
		failures <- failure
	})
	fixture.execution.setInitialPromptCompletionCallback(func() { accepted <- struct{}{} })

	config, ok := newTestRegistry().Get("claude-acp")
	require.True(t, ok)
	fixture.manager.sessionManager.dispatchInitialTaskPrompt(
		context.Background(), fixture.execution, config, "saved instruction", nil, func() {},
	)
	generation := receiveDispatchPromptGeneration(t, fixture.promptGenerations)
	select {
	case failure := <-failures:
		t.Fatalf("initial prompt failed before provider output: %v", failure.Err)
	default:
	}

	fixture.manager.handleAgentEvent(fixture.execution, agentctl.AgentEvent{
		Type: "message_chunk", Text: "The first answer line.\n", PromptGeneration: generation,
	})
	acceptedBeforeCompletion := false
	select {
	case <-accepted:
		acceptedBeforeCompletion = true
	default:
	}
	fixture.manager.handleAgentEvent(fixture.execution, agentctl.AgentEvent{
		Type: "message_chunk", Text: "A partial second line", PromptGeneration: generation,
	})
	require.Equal(t, v1.AgentStatusRunning, fixture.execution.Status,
		"provider output must not settle the still-running turn")

	fixture.manager.handleAgentEvent(fixture.execution, agentctl.AgentEvent{
		Type: "complete", SessionID: fixture.execution.SessionID, PromptGeneration: generation,
		Data: map[string]any{"stop_reason": "end_turn"},
	})
	waitForInitialPromptFinished(t, fixture.execution)
	require.True(t, acceptedBeforeCompletion,
		"initial prompt callback must run before terminal completion when provider output arrives")
	select {
	case <-accepted:
		t.Fatal("initial prompt callback ran more than once")
	default:
	}
}

func TestInitialPromptCompletionCallbackIgnoresCancellationBeforeOutput(t *testing.T) {
	fixture := setupDispatchCompletionFixture(t, nil, nil)
	accepted := make(chan struct{}, 1)
	failures := make(chan InitialPromptFailure, 1)
	fixture.manager.sessionManager.SetInitialPromptFailureHandler(func(failure InitialPromptFailure) {
		failures <- failure
	})
	fixture.execution.setInitialPromptCompletionCallback(func() { accepted <- struct{}{} })

	config, ok := newTestRegistry().Get("claude-acp")
	require.True(t, ok)
	fixture.manager.sessionManager.dispatchInitialTaskPrompt(
		context.Background(), fixture.execution, config, "saved instruction", nil, func() {},
	)
	generation := receiveDispatchPromptGeneration(t, fixture.promptGenerations)
	fixture.manager.handleAgentEvent(fixture.execution, agentctl.AgentEvent{
		Type: "complete", SessionID: fixture.execution.SessionID, PromptGeneration: generation,
		Data: map[string]any{"stop_reason": "cancelled"},
	})
	waitForInitialPromptFinished(t, fixture.execution)
	select {
	case <-accepted:
		t.Fatal("cancelled initial prompt without output was accepted")
	default:
	}
}

func TestInitialPromptCompletionCallbackUsesSuccessfulSilentTerminalFallback(t *testing.T) {
	fixture := setupDispatchCompletionFixture(t, nil, nil)
	accepted := make(chan struct{}, 1)
	fixture.execution.setInitialPromptCompletionCallback(func() { accepted <- struct{}{} })

	config, ok := newTestRegistry().Get("claude-acp")
	require.True(t, ok)
	fixture.manager.sessionManager.dispatchInitialTaskPrompt(
		context.Background(), fixture.execution, config, "saved instruction", nil, func() {},
	)
	generation := receiveDispatchPromptGeneration(t, fixture.promptGenerations)
	fixture.manager.handleAgentEvent(fixture.execution, agentctl.AgentEvent{
		Type: "complete", SessionID: fixture.execution.SessionID, PromptGeneration: generation,
		Data: map[string]any{"stop_reason": "end_turn"},
	})
	waitForInitialPromptFinished(t, fixture.execution)
	select {
	case <-accepted:
	default:
		t.Fatal("successful prompt without output did not use terminal acceptance fallback")
	}
}

func TestInitialPromptWorkAcceptanceRequiresPromptAndStartupIdentity(t *testing.T) {
	fixture := setupDispatchCompletionFixture(t, nil, nil)
	oldStartupGeneration := fixture.execution.beginStartupAttemptWithID("attempt-old")
	currentStartupGeneration := fixture.execution.beginStartupAttemptWithID("attempt-current")
	fixture.execution.promptGeneration = 7
	accepted := make(chan struct{}, 1)
	startupGeneration, attemptID := fixture.execution.armInitialPromptWorkAcceptance(
		7, func() { accepted <- struct{}{} },
	)
	require.Equal(t, currentStartupGeneration, startupGeneration)
	require.Equal(t, "attempt-current", attemptID)

	fixture.manager.handleAgentEventWithStartupGeneration(fixture.execution, agentctl.AgentEvent{
		Type: "message_chunk", Text: "stale startup output", PromptGeneration: 7,
	}, oldStartupGeneration)
	fixture.manager.handleAgentEvent(fixture.execution, agentctl.AgentEvent{
		Type: "message_chunk", Text: "stale prompt output", PromptGeneration: 6,
	})
	select {
	case <-accepted:
		t.Fatal("stale startup or prompt generation accepted the instruction")
	default:
	}

	fixture.manager.handleAgentEvent(fixture.execution, agentctl.AgentEvent{
		Type: "message_chunk", Text: "owned output", PromptGeneration: 7,
	})
	select {
	case <-accepted:
	default:
		t.Fatal("the matching startup attempt and prompt generation were not accepted")
	}
}

func waitForInitialPromptFinished(t *testing.T, execution *AgentExecution) {
	t.Helper()
	execution.promptFinishedMu.Lock()
	finished := execution.promptFinished
	execution.promptFinishedMu.Unlock()
	require.NotNil(t, finished, "initial prompt must install its completion barrier")
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("initial prompt did not leave its completion barrier")
	}
}
