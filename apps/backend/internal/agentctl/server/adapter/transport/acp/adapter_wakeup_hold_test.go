package acp

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestClaudeScheduleWakeupReportsNativeHoldWithoutPrompt(t *testing.T) {
	adapter := newTestAdapter()
	t.Cleanup(func() { _ = adapter.Close() })
	adapter.mu.Lock()
	adapter.agentID = claudeAgentID
	adapter.sessionID = "native-session"
	adapter.pendingContext = "prompt-canary"
	adapter.mu.Unlock()

	require.True(t, adapter.SetWakeupHoldPaused(true))
	adapter.fireWakeup("native-session", "private scheduled prompt")

	events := drainEvents(adapter)
	require.Len(t, events, 1)
	require.Equal(t, streams.EventTypeWakeupHoldBlocked, events[0].Type)
	require.Equal(t, "native-session", events[0].SessionID)
	require.Equal(t, map[string]any{"cause": "scheduled_prompt"}, events[0].Data)
	adapter.mu.Lock()
	pendingContext := adapter.pendingContext
	adapter.mu.Unlock()
	require.Equal(t, "prompt-canary", pendingContext)
}

func TestWakeupHoldNativeControlIsUnavailableForOtherAgents(t *testing.T) {
	adapter := newTestAdapter()
	t.Cleanup(func() { _ = adapter.Close() })

	require.False(t, adapter.SetWakeupHoldPaused(true))
	adapter.mu.RLock()
	paused := adapter.wakeupHoldPaused
	adapter.mu.RUnlock()
	require.False(t, paused)
}
