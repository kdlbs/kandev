package lifecycle

import (
	"context"

	"github.com/kandev/kandev/internal/agent/agents"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/mcpmode"
	"github.com/kandev/kandev/pkg/agent"
)

func (m *Manager) prefersACPV2(req *LaunchRequest, launch *ExecutorCreateRequest, runtime agentruntime.Runtime) bool {
	if launch.ProviderGatewayAuth != nil || launch.AuthPolicy != nil || launch.AgentConfig == nil {
		return false
	}
	return m.canLaunchACPV2(req, launch.AgentConfig, runtime)
}

// canLaunchACPV2 reports whether an execution's agent connection may offer v2.
// It does not depend on whether this launch starts the agent: a prepared
// workspace keeps the answer for the agent that starts on it later.
func (m *Manager) canLaunchACPV2(req *LaunchRequest, agentConfig agents.Agent, runtime agentruntime.Runtime) bool {
	if m.sessionManager == nil ||
		req.IsPassthrough || req.TaskID == "" || req.SessionID == "" ||
		req.DeliveryStreamID == "" || protocolForAgent(agentConfig) != string(agent.ProtocolACP) ||
		acpcompat.IsAntigravity(agentConfig.ID()) {
		return false
	}
	switch runtime {
	case agentruntime.RuntimeStandalone, agentruntime.RuntimeSSH, agentruntime.RuntimeRemoteDocker:
	default:
		return false
	}
	switch req.McpMode {
	case "", mcpmode.Task, mcpmode.TaskTitlePending:
	default:
		return false
	}
	return true
}

func (m *Manager) buildPromotedAgentCommand(
	ctx context.Context, req *LaunchRequest, profile *AgentProfileInfo, agentConfig agents.Agent, execution *AgentExecution,
) (agentCommands, bool, error) {
	runtime := execution.RuntimeName
	preferNative := m.preferNativeBinary(agentConfig, runtime, execution.MetadataSnapshot())
	options, err := m.resolveManagedRuntimeCommandOptions(ctx, runtime, agentConfig)
	if err != nil {
		return agentCommands{}, false, err
	}
	if err := validateLLMProxyAdapterRuntime(req.LLMProxy, agentConfig, proxyRuntimeEvidence(agentConfig, options, runtime)); err != nil {
		return agentCommands{}, false, err
	}
	if req.LLMProxy != nil {
		if err := validateLLMProxyBinaryOverride(
			agentConfig, nil, m.profileLaunchWrapper(profile, agentConfig.ID()), execution.MetadataSnapshot(),
		); err != nil {
			return agentCommands{}, false, err
		}
	}
	cmds, err := m.buildAgentCommandWithRuntimeOptions(ctx, req, profile, agentConfig, runtime, preferNative, options)
	if err != nil {
		return agentCommands{}, false, err
	}
	ordinaryAuth := req.AuthPolicy == nil && execution.AuthPolicy == nil &&
		(profile == nil || profile.ProviderKind != settingsmodels.ProviderKindOpenAICompatible)
	preferV2 := ordinaryAuth && m.canLaunchACPV2(req, agentConfig, runtime)
	return cmds, preferV2, nil
}
