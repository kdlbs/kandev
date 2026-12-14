package lifecycle

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/managedruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/common/launchwrapper"
)

func proxyStateRequest(agent agents.Agent, adapter llmproxy.AdapterID) *ExecutorCreateRequest {
	req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
	req.AgentConfig = agent
	req.Env = map[string]string{}
	req.LLMProxy = &llmproxy.Intent{Adapter: adapter}
	return req
}

type proxyDurableStateCase struct {
	name    string
	request func() *ExecutorCreateRequest
	want    bool
}

func proxyDurableStateCases() []proxyDurableStateCase {
	return []proxyDurableStateCase{
		{"codex proxy", func() *ExecutorCreateRequest {
			req := proxyStateRequest(agents.NewCodexACP(), llmproxy.AdapterCodexACP)
			req.ManagedRuntimeVersion = "2.12.1"
			return req
		}, true},
		{"claude proxy", func() *ExecutorCreateRequest {
			req := proxyStateRequest(agents.NewClaudeACP(), llmproxy.AdapterClaude)
			req.ManagedRuntimeVersion = "0.109.0"
			return req
		}, true},
		{"omp native runtime remains gated", func() *ExecutorCreateRequest {
			req := proxyStateRequest(agents.NewOmpACP(), llmproxy.AdapterOMP)
			req.NativeRuntimeVersion = "19.4.7"
			req.NativeRuntimeVersionEvidence = "19.4.7"
			return req
		}, false},
		{"unsupported adapter intent", func() *ExecutorCreateRequest {
			req := proxyStateRequest(agents.NewCodexACP(), llmproxy.AdapterClaude)
			req.ManagedRuntimeVersion = "2.12.1"
			return req
		}, false},
		{"legacy Codex Core intent keeps ephemeral layout", func() *ExecutorCreateRequest {
			req := proxyStateRequest(agents.NewCodexACP(), "")
			req.ManagedRuntimeVersion = "2.12.1"
			return req
		}, false},
		{"legacy Claude Core intent", func() *ExecutorCreateRequest {
			req := proxyStateRequest(agents.NewClaudeACP(), "")
			req.ManagedRuntimeVersion = "0.109.0"
			return req
		}, false},
		{"unqualified app-server adapter", func() *ExecutorCreateRequest {
			req := proxyStateRequest(agents.NewCodexAppServer(true), llmproxy.AdapterCodexAppServe)
			req.ManagedRuntimeVersion = "0.172.0"
			return req
		}, false},
		{"claude direct API key remains ephemeral", func() *ExecutorCreateRequest {
			req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
			req.AgentConfig = agents.NewClaudeACP()
			req.Env = map[string]string{"ANTHROPIC_API_KEY": "sk-test"}
			req.ManagedRuntimeVersion = "0.109.0"
			return req
		}, false},
		{"omp missing native evidence", func() *ExecutorCreateRequest {
			return proxyStateRequest(agents.NewOmpACP(), llmproxy.AdapterOMP)
		}, false},
	}
}

func TestProxyDurableStateUsesTypedIntentAndProvenDelivery(t *testing.T) {
	t.Parallel()

	for _, tc := range proxyDurableStateCases() {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			plan, ok := kubernetesResolveAgentState(tc.request())
			require.Equal(t, tc.want, ok)
			if tc.want {
				require.Equal(t, agents.StateDeliveryLLMProxy, plan.Delivery)
			}
		})
	}
}

func TestProxyDurableStateSeparatesOpenCodeFamilies(t *testing.T) {
	t.Parallel()

	v1 := proxyStateRequest(agents.NewOpenCodeACP(), llmproxy.AdapterOpenCode)
	v1.ManagedRuntimeFamily = managedruntime.OpenCodeFamilyV1
	v1.ManagedRuntimeVersion = "1.19.6"
	v1.ManagedRuntimeSource = managedruntime.OpenCodeSourceManaged
	_, ok := kubernetesResolveAgentState(v1)
	require.False(t, ok, "OpenCode durable state is gated pending an MCP OAuth control")

	v2 := proxyStateRequest(agents.NewOpenCodeACP(), llmproxy.AdapterOpenCode)
	v2.ManagedRuntimeFamily = managedruntime.OpenCodeFamilyV2
	v2.ManagedRuntimeVersion = "2.4.2"
	v2.ManagedRuntimeSource = managedruntime.OpenCodeSourceManaged
	_, ok = kubernetesResolveAgentState(v2)
	require.False(t, ok, "OpenCode durable state is gated pending an MCP OAuth control")

	crossFamily := proxyStateRequest(agents.NewOpenCodeACP(), llmproxy.AdapterOpenCode)
	crossFamily.ManagedRuntimeFamily = managedruntime.OpenCodeFamilyV2
	crossFamily.ManagedRuntimeVersion = "1.19.6"
	crossFamily.ManagedRuntimeSource = managedruntime.OpenCodeSourceManaged
	_, ok = kubernetesResolveAgentState(crossFamily)
	require.False(t, ok, "V1 version cannot satisfy the V2 family")

	lowerFloor := proxyStateRequest(agents.NewOpenCodeACP(), llmproxy.AdapterOpenCode)
	lowerFloor.ManagedRuntimeFamily = managedruntime.OpenCodeFamilyV1
	lowerFloor.ManagedRuntimeVersion = "1.18.0"
	lowerFloor.ManagedRuntimeSource = managedruntime.OpenCodeSourceManaged
	_, ok = kubernetesResolveAgentState(lowerFloor)
	require.False(t, ok)

	missingFamily := proxyStateRequest(agents.NewOpenCodeACP(), llmproxy.AdapterOpenCode)
	missingFamily.ManagedRuntimeVersion = "1.19.6"
	missingFamily.ManagedRuntimeSource = managedruntime.OpenCodeSourceManaged
	_, ok = kubernetesResolveAgentState(missingFamily)
	require.False(t, ok, "an absent family must not inherit either floor")

	nativeSource := proxyStateRequest(agents.NewOpenCodeACP(), llmproxy.AdapterOpenCode)
	nativeSource.ManagedRuntimeFamily = managedruntime.OpenCodeFamilyV1
	nativeSource.ManagedRuntimeVersion = "1.19.6"
	nativeSource.ManagedRuntimeSource = managedruntime.OpenCodeSourceNative
	nativeSource.NativeRuntimeVersion = "1.19.6"
	nativeSource.NativeRuntimeVersionEvidence = "1.19.6"
	_, ok = kubernetesResolveAgentState(nativeSource)
	require.False(t, ok, "OpenCode durable state is gated pending an MCP OAuth control")
}

func TestProxyRuntimeEvidenceUsesEffectivePackageOrNativeIdentity(t *testing.T) {
	t.Parallel()

	openCodeEvidence := proxyRuntimeEvidence(agents.NewOpenCodeACP(), agents.CommandOptions{
		ManagedRuntimeFamily:  managedruntime.OpenCodeFamilyV2,
		ManagedRuntimeSource:  managedruntime.OpenCodeSourceManaged,
		ManagedRuntimeVersion: "2.4.2",
	}, agentruntime.RuntimeDocker)
	require.Equal(t, agents.AgentProxyRuntimeEvidence{
		Package: "@opencode/cli", Version: "2.4.2", Family: "v2",
	}, openCodeEvidence)

	nativeEvidence := proxyRuntimeEvidence(agents.NewOpenCodeACP(), agents.CommandOptions{
		ManagedRuntimeFamily:         managedruntime.OpenCodeFamilyV1,
		ManagedRuntimeSource:         managedruntime.OpenCodeSourceNative,
		NativeRuntimeVersion:         "1.19.6",
		NativeRuntimeVersionEvidence: "",
	}, agentruntime.RuntimeStandalone)
	require.True(t, nativeEvidence.Native)
	require.Empty(t, nativeEvidence.Version, "a fallback native version is not observed evidence")

	ompEvidence := proxyRuntimeEvidence(agents.NewOmpACP(), agents.CommandOptions{
		NativeRuntimeVersion:         "19.4.7",
		NativeRuntimeVersionEvidence: "19.4.7",
	}, agentruntime.RuntimeStandalone)
	require.Equal(t, agents.AgentProxyRuntimeEvidence{Version: "19.4.7", Native: true}, ompEvidence)
}

func TestBuildExecutionAgentCommandUsesAdmittedRuntimeSelection(t *testing.T) {
	t.Parallel()

	agent := agents.NewCodexACP()
	manager := &Manager{commandBuilder: NewCommandBuilder(), logger: newSeederTestLogger(t)}
	execReq := &ExecutorCreateRequest{
		AgentConfig:           agent,
		Protocol:              "acp",
		ManagedRuntimeVersion: "9.9.9",
		Metadata:              map[string]interface{}{},
	}
	commands, err := manager.buildExecutionAgentCommand(
		context.Background(), &LaunchRequest{}, execReq, nil, agent,
		agentruntime.RuntimeStandalone, false,
	)
	require.NoError(t, err)
	require.Contains(t, strings.Join(commands.args, " "), "codex-acp@9.9.9",
		"startup must use the version admission validated")
}

func TestProxyBinaryOverrideRejectsWrapperAndWorkerEnv(t *testing.T) {
	t.Parallel()

	agent := agents.NewCodexACP()
	require.Error(t, validateLLMProxyBinaryOverride(
		agent, nil,
		launchwrapper.Profile([]string{"env", "CODEX_PATH=/opt/unqualified"}),
		map[string]interface{}{},
	))
	require.Error(t, validateLLMProxyBinaryOverride(
		agent, map[string]string{"CODEX_PATH": "/opt/unqualified"}, launchwrapper.Spec{},
		map[string]interface{}{},
	))
	require.NoError(t, validateLLMProxyBinaryOverride(agent, nil, launchwrapper.Spec{}, map[string]interface{}{}))
}

func TestProxyRuntimeEvidenceUsesManagedFallbackForRemoteNativeSelection(t *testing.T) {
	t.Parallel()

	evidence := proxyRuntimeEvidence(agents.NewOpenCodeACP(), agents.CommandOptions{
		ManagedRuntimeFamily:  managedruntime.OpenCodeFamilyV2,
		ManagedRuntimeSource:  managedruntime.OpenCodeSourceNative,
		ManagedRuntimeVersion: "2.4.2",
	}, agentruntime.RuntimeDocker)
	require.Equal(t, agents.AgentProxyRuntimeEvidence{
		Package: "@opencode/cli", Version: "2.4.2", Family: "v2",
	}, evidence)
}
