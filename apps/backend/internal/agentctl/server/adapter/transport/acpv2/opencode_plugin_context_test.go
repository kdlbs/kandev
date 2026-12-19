package acpv2

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
)

func contextV2Admission(turnID string, ordinal uint64) opencodeplugin.Admission {
	return opencodeplugin.Admission{
		EventID: "ctx-v2-event", BehaviorID: opencodeplugin.BehaviorContextWindow,
		NativeSessionID: "ses-v2", NativeGeneration: 1,
		ContextWindow: &opencodeplugin.ContextWindowPayload{
			Kind: opencodeplugin.ContextWindowKind, TurnID: turnID,
			StepID: "msg-1", StepOrdinal: ordinal,
			ProviderID: "openai", ModelID: "gpt", Size: 1000, Used: 100,
		},
	}
}

func TestOpenCodeACPv2ContextBindingAndNativePrecedence(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.adapter.cfg.AgentID = openCodeAgentID
	fixture.initialize()
	fixture.newSession("ses-v2")

	_, ok := fixture.adapter.OpenCodePluginContextBinding()
	require.False(t, ok, "no foreground turn is bound before a prompt")
	token := fixture.adapter.beginContextWindowTurn("ses-v2", 7)
	require.NotZero(t, token)
	binding, ok := fixture.adapter.OpenCodePluginContextBinding()
	require.True(t, ok)
	require.Equal(t, "ses-v2", binding.NativeSessionID)
	require.Equal(t, "7", binding.TurnID)
	require.Equal(t, uint64(1), binding.NativeGeneration)

	admission := contextV2Admission("7", 1)
	require.True(t, fixture.adapter.ValidateOpenCodePluginAdmission(admission))
	release, ok := fixture.adapter.BeginOpenCodePluginAdmission(admission)
	require.True(t, ok)
	release()

	fixture.adapter.markNativeContextWindow("ses-v2", 7)
	_, ok = fixture.adapter.OpenCodePluginContextBinding()
	require.False(t, ok, "native ACP v2 usage takes precedence for the turn")
	_, ok = fixture.adapter.BeginOpenCodePluginAdmission(contextV2Admission("7", 2))
	require.False(t, ok)

	fixture.adapter.endContextWindowTurn(token)
	replaceV2Session(t, fixture, "ses-v2-next")
	oldBinding, ok := fixture.adapter.OpenCodePluginContextBinding()
	require.False(t, ok)
	require.Empty(t, oldBinding.TurnID)
	nextToken := fixture.adapter.beginContextWindowTurn("ses-v2-next", 8)
	require.NotZero(t, nextToken)
	nextBinding, ok := fixture.adapter.OpenCodePluginContextBinding()
	require.True(t, ok)
	require.Equal(t, "ses-v2-next", nextBinding.NativeSessionID)
	require.NotEqual(t, binding.NativeGeneration, nextBinding.NativeGeneration)
	require.Equal(t, "8", nextBinding.TurnID)
}
