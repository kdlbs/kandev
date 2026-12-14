package agents

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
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

func TestAgentProxyAdapterActivationMatchesQualificationEvidence(t *testing.T) {
	t.Parallel()

	for _, agent := range []Agent{NewCodexACP(), NewClaudeACP(), NewOpenCodeACP()} {
		spec := ProxyAdapterFor(agent)
		require.NotNil(t, spec, agent.ID())
		require.True(t, spec.AnyQualified(), "%s must be qualified by the real-CLI matrix", agent.ID())
	}
	require.False(t, ProxyAdapterFor(NewCodexAppServer(true)).AnyQualified(),
		"codex app-server has no passing real-CLI proxy record")
	require.True(t, ProxyAdapterSpecForID("opencode-acp").Qualified,
		"ID-only consumers must see that at least one OpenCode family qualified")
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

func TestProxyAdapterRuntimeEligibleForFamilyAndPackage(t *testing.T) {
	t.Parallel()

	spec := ProxyAdapterFor(NewOpenCodeACP())
	require.True(t, ProxyAdapterRuntimeEligibleFor(spec, AgentProxyRuntimeEvidence{
		Package: "opencode-ai", Version: "1.19.6", Family: "v1",
	}))
	require.True(t, ProxyAdapterRuntimeEligibleFor(spec, AgentProxyRuntimeEvidence{
		Package: "@opencode/cli", Version: "2.4.2", Family: "v2",
	}))
	require.False(t, ProxyAdapterRuntimeEligibleFor(spec, AgentProxyRuntimeEvidence{
		Package: "@opencode/cli", Version: "1.19.6", Family: "v1",
	}))
	require.False(t, ProxyAdapterRuntimeEligibleFor(spec, AgentProxyRuntimeEvidence{
		Package: "opencode-ai", Version: "1.19.6", Family: "v2",
	}))
	require.False(t, ProxyAdapterRuntimeEligibleFor(spec, AgentProxyRuntimeEvidence{
		Package: "opencode-ai", Version: "1.19.6",
	}))
	require.False(t, ProxyAdapterRuntimeEligibleFor(spec, AgentProxyRuntimeEvidence{
		Package: "opencode-ai", Version: "1.19.5", Family: "v1",
	}))
}

func TestProxyAdapterOMPRequiresNativeEvidence(t *testing.T) {
	t.Parallel()

	spec := ProxyAdapterFor(NewOmpACP())
	require.False(t, spec.Qualified, "OMP remote runtime evidence is not established")
	require.False(t, ProxyAdapterRuntimeEligibleFor(spec, AgentProxyRuntimeEvidence{
		Version: "19.4.7", Native: true,
	}))
	require.False(t, ProxyAdapterRuntimeEligibleFor(spec, AgentProxyRuntimeEvidence{
		Version: "19.4.7",
	}))
	require.False(t, ProxyAdapterRuntimeEligibleFor(spec, AgentProxyRuntimeEvidence{
		Package: "@oh-my-pi/pi-coding-agent", Version: "19.4.7",
	}))
	require.False(t, ProxyAdapterRuntimeEligibleFor(spec, AgentProxyRuntimeEvidence{
		Version: "19.4.6", Native: true,
	}))
}
