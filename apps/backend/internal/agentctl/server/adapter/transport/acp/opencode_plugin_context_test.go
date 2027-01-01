package acp

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func contextAdmissionForTurn(turnID string) opencodeplugin.Admission {
	return opencodeplugin.Admission{
		EventID: "ctx-event", BehaviorID: opencodeplugin.BehaviorContextWindow,
		NativeSessionID: "ses-root", NativeGeneration: 1,
		ContextWindow: &opencodeplugin.ContextWindowPayload{
			Kind: opencodeplugin.ContextWindowKind, TurnID: turnID, StepID: "msg-1", StepOrdinal: 1,
			ProviderID: "openai", ModelID: "gpt", Size: 1000, Used: 100,
		},
	}
}

func TestOpenCodePluginContextOwnershipTracksTurnAndNativePrecedence(t *testing.T) {
	adapter := openCodeBackgroundAdapter(t, false)
	adapter.contextWindowOwnership.BindSession("ses-root")
	token := adapter.beginContextWindowTurn("ses-root", 7)
	require.NotZero(t, token)
	binding, ok := adapter.OpenCodePluginContextBinding()
	require.True(t, ok)
	require.Equal(t, "ses-root", binding.NativeSessionID)
	require.Equal(t, "7", binding.TurnID)

	admission := contextAdmissionForTurn("7")
	require.True(t, adapter.ValidateOpenCodePluginAdmission(admission))
	release, ok := adapter.BeginOpenCodePluginAdmission(admission)
	require.True(t, ok)
	release()

	adapter.markNativeContextWindow("ses-root", 7)
	_, ok = adapter.OpenCodePluginContextBinding()
	require.False(t, ok, "native ACP context takes precedence for the active turn")
	_, ok = adapter.BeginOpenCodePluginAdmission(admission)
	require.False(t, ok, "plugin data cannot be admitted after native context")

	adapter.endContextWindowTurn(token)
	nextToken := adapter.beginContextWindowTurn("ses-root", 8)
	require.NotZero(t, nextToken)
	nextBinding, ok := adapter.OpenCodePluginContextBinding()
	require.True(t, ok)
	require.Equal(t, "8", nextBinding.TurnID)
	_, ok = adapter.BeginOpenCodePluginAdmission(contextAdmissionForTurn("7"))
	require.False(t, ok, "old turn observations are fenced from the next turn")
	next := contextAdmissionForTurn("8")
	require.True(t, adapter.ValidateOpenCodePluginAdmission(next))

	adapter.endContextWindowTurnOnTerminal(AgentEvent{
		Type: streams.EventTypeComplete, SessionID: "ses-root", PromptGeneration: 8,
	})
	_, ok = adapter.OpenCodePluginContextBinding()
	require.False(t, ok, "completion revokes sampling before terminal delivery")

	newToken := adapter.beginContextWindowTurn("ses-root", 9)
	require.NotZero(t, newToken)
	adapter.mu.Lock()
	adapter.advanceNativeGenerationLocked("ses-replaced")
	adapter.mu.Unlock()
	_, ok = adapter.OpenCodePluginContextBinding()
	require.False(t, ok, "session replacement detaches the old context binding")
}
