package lifecycle

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/agent/agents"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/mcpmode"
	"github.com/kandev/kandev/pkg/agent"
)

var errACPV2ReconnectRequired = errors.New("ACP v2 is disabled. Reconnect this session to send new prompts over ACP v1")

// SetACPV2Enabled binds the effective startup flag to launch and dispatch.
func (m *Manager) SetACPV2Enabled(enabled bool) {
	m.sessionManager.acpV2Enabled = enabled
}

func (m *Manager) prefersACPV2(req *LaunchRequest, launch *ExecutorCreateRequest, runtime agentruntime.Runtime) bool {
	if launch.ProviderGatewayAuth != nil || launch.AuthPolicy != nil || launch.AgentConfig == nil {
		return false
	}
	return m.canLaunchACPV2(req, launch.AgentConfig, runtime)
}

func (m *Manager) canLaunchACPV2(req *LaunchRequest, agentConfig agents.Agent, runtime agentruntime.Runtime) bool {
	if m.sessionManager == nil || !m.sessionManager.acpV2Enabled || runtime != agentruntime.RuntimeStandalone ||
		!req.StartAgent || req.IsPassthrough || req.TaskID == "" || req.SessionID == "" ||
		req.DeliveryStreamID == "" || protocolForAgent(agentConfig) != string(agent.ProtocolACP) {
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

func (sm *SessionManager) acpPromptAdmission(execution *AgentExecution) error {
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	return sm.acpClientPromptAdmission(client)
}

func (sm *SessionManager) acpClientPromptAdmission(client *agentctl.Client) error {
	if !sm.acpV2Enabled && client != nil && client.ACPProtocolVersion() == 2 {
		return errACPV2ReconnectRequired
	}
	return nil
}
