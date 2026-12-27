package acp

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-001.3
func TestSessionLoadHonoursDeadlineWhileWorkerIsBlocked(t *testing.T) {
	a, _ := newSessionResumeAdapter(t, true, false)
	a.sessionID = "s1"
	a.openCodeChildDispatchMu.Lock()
	release := sync.OnceFunc(a.openCodeChildDispatchMu.Unlock)
	defer release()
	a.enqueueACPUpdate(makeNotification("s1", acpsdk.UpdateAgentMessageText("busy")), 0)

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	loaded := make(chan error, 1)
	go func() { loaded <- a.LoadSession(ctx, "s1", nil) }()
	select {
	case err := <-loaded:
		require.ErrorIs(t, err, context.DeadlineExceeded)
	case <-time.After(cancelPeerWait):
		t.Fatal("session load ignored its deadline")
	}

	release()
	a.syncNotifQueue()
	a.mu.RLock()
	defer a.mu.RUnlock()
	require.False(t, a.isLoadingSession)
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-001.4
func TestDelayedCancelCleanupLeavesSuccessorCalls(t *testing.T) {
	a := newTestAdapter()
	t.Cleanup(func() { _ = a.Close() })
	a.sessionID = "s1"
	open := func(id string) {
		a.enqueueACPUpdate(openToolCall("s1", id, acpsdk.ToolKindRead), 0)
		a.syncNotifQueue()
	}

	_, stopped := a.registerPromptTurn(t.Context(), 1)
	open("stopped-call")
	a.clearPromptTurn(stopped)
	_, successor := a.registerPromptTurn(t.Context(), 2)
	defer a.clearPromptTurn(successor)
	open("successor-call")
	drainEvents(a)

	a.waitForCancelCleanup(t.Context(), "s1", stopped)

	events := drainEvents(a)
	require.Equal(t, []string{toolStatusCancelled}, toolStatuses(events, "stopped-call"))
	require.Empty(t, toolStatuses(events, "successor-call"))
	require.True(t, isActiveToolCall(a, "successor-call"))
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-002.2
func TestLateLaunchResultDoesNotRegisterShell(t *testing.T) {
	a := newCopilotShellTestAdapter(t)
	t.Cleanup(func() { _ = a.Close() })
	a.sessionID = "s1"
	call := openToolCall("s1", "launch", acpsdk.ToolKindExecute)
	call.Update.ToolCall.RawInput = map[string]any{"command": "serve"}
	a.enqueueACPUpdate(call, 0)
	a.syncNotifQueue()
	a.cancelActiveToolCalls("s1")
	drainEvents(a)

	const output = "<command started in background with shellId: server>"
	a.enqueueACPUpdate(finishToolCall("s1", "launch", acpsdk.ToolCallStatusCompleted,
		map[string]any{"content": output, "structuredContent": map[string]any{"shellId": "server"}}), 0)
	a.syncNotifQueue()

	events := drainEvents(a)
	require.Equal(t, []string{toolStatusComplete}, toolStatuses(events, "launch"))
	require.Nil(t, events[0].NormalizedPayload.BackgroundWork())
	a.mu.RLock()
	defer a.mu.RUnlock()
	require.Empty(t, a.copilotShells)
}

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-002.2
func TestRetainedCancelledPayloadsAreBounded(t *testing.T) {
	a := newTestAdapter()
	t.Cleanup(func() { _ = a.Close() })
	const calls = maxRetiredPayloads + 5

	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range calls {
		a.retireCancelledToolCallLocked("s1", fmt.Sprint(i), streams.NewGeneric("tool", nil))
	}
	retained := 0
	for i := range calls {
		require.True(t, a.isRetiredToolCallLocked("s1", fmt.Sprint(i)))
		if a.takeCancelledToolPayloadLocked("s1", fmt.Sprint(i)) != nil {
			retained++
		}
	}
	require.Equal(t, maxRetiredPayloads, retained)
}
