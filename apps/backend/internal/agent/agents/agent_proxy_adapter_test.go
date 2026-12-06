package agents

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/llmproxy"
)

func TestAgentProxyAdapterDeclarations(t *testing.T) {
	t.Parallel()

	cases := []struct {
		agent Agent
		id    llmproxy.AdapterID
		route string
	}{
		{NewCodexACP(), llmproxy.AdapterCodexACP, "/openai"},
		{NewCodexAppServer(true), llmproxy.AdapterCodexAppServe, "/openai"},
		{NewClaudeACP(), llmproxy.AdapterClaude, "/anthropic"},
		{NewOpenCodeACP(), llmproxy.AdapterOpenCode, "/opencode/openai"},
		{NewOmpACP(), llmproxy.AdapterOMP, "/anthropic"},
	}
	for _, tc := range cases {
		spec := ProxyAdapterFor(tc.agent)
		require.NotNil(t, spec, tc.agent.ID())
		require.Equal(t, tc.id, spec.ID)
		require.True(t, ProxyAdapterSupportsRoute(spec, tc.route), "%s route %s", tc.id, tc.route)
	}
	require.True(t, ProxyAdapterSupportsRoute(ProxyAdapterFor(NewCodexACP()), "/gateway/admin"))
	require.False(t, ProxyAdapterSupportsRoute(ProxyAdapterFor(NewClaudeACP()), "/gateway/admin"))
	require.Nil(t, ProxyAdapterFor(NewGemini()))
}

func TestProxyAdapterSpecForID(t *testing.T) {
	t.Parallel()

	require.Equal(t, llmproxy.AdapterOpenCode, ProxyAdapterSpecForID("opencode-acp").ID)
	require.Nil(t, ProxyAdapterSpecForID("unknown"))
}

func TestOpenCodeProxyAdapterStripsConfigEnvironment(t *testing.T) {
	t.Parallel()

	spec := ProxyAdapterFor(NewOpenCodeACP())
	require.NotNil(t, spec)
	require.Contains(t, spec.CredentialEnvKeys, "OPENCODE_CONFIG_CONTENT")
	require.Contains(t, spec.BaseURLEnvKeys, "OPENCODE_CONFIG")
}

func TestProxyAdapterRuntimeEligibility(t *testing.T) {
	t.Parallel()

	spec := &AgentProxyAdapterSpec{Qualified: true, MinRuntimeVersion: "2.12.1"}
	require.True(t, ProxyAdapterRuntimeEligible(spec, "2.12.1"))
	require.True(t, ProxyAdapterRuntimeEligible(spec, "v2.13.0"))
	require.False(t, ProxyAdapterRuntimeEligible(spec, "2.11.9"))
	require.False(t, ProxyAdapterRuntimeEligible(spec, ""))
	require.False(t, ProxyAdapterRuntimeEligible(&AgentProxyAdapterSpec{MinRuntimeVersion: "2.12.1"}, "2.12.1"))
	require.False(t, ProxyAdapterRuntimeEligible(&AgentProxyAdapterSpec{Qualified: true}, "2.12.1"))
}
