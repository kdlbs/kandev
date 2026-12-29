package lifecycle

import (
	"context"
	"errors"
	"fmt"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/settings/cliflags"
	"github.com/kandev/kandev/internal/agentctl/server/utility"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/launchwrapper"
)

// resolveSessionInferenceCommand builds a session-bound inference command from
// the same managed runtime selection a task launch on that execution uses.
func (m *Manager) resolveSessionInferenceCommand(ctx context.Context, ia agents.InferenceAgent, execution *AgentExecution) (agents.Command, error) {
	cfg := ia.InferenceConfig()
	ag, ok := ia.(agents.Agent)
	if !ok {
		return cfg.Command, nil
	}
	if _, managed := ag.(agents.ManagedNPMRuntimeAgent); !managed {
		return cfg.Command, nil
	}
	opts, err := m.resolveManagedRuntimeCommandOptions(ctx, execution.RuntimeName, ag)
	if err != nil {
		return agents.Command{}, err
	}
	opts.Runtime = execution.RuntimeName
	opts.PreferNativeBinary = m.preferNativeBinary(ag, execution.RuntimeName, execution.MetadataSnapshot())
	if execution.RuntimeName != "" && execution.RuntimeName != agentruntime.RuntimeStandalone && ag.ID() == agents.OpenCodeACPAgentID {
		opts.PreferNativeBinary = false
	}
	command := ag.BuildCommand(opts)
	if err := cliflags.ValidateCommandArgs(command.Args()); err != nil {
		return agents.Command{}, fmt.Errorf("validate inference command: %w", err)
	}
	return command, nil
}

// ErrInferenceAgentIDRequired is returned when ExecuteInferencePrompt is called
// without an agent ID. Callers should treat this as a client validation error
// (HTTP 400) rather than a server-side failure.
var ErrInferenceAgentIDRequired = errors.New("agent_id is required")

// ExecuteInferencePrompt executes an inference prompt via an active session's agentctl.
// It looks up the inference config from the agent registry and passes it to agentctl.
func (m *Manager) ExecuteInferencePrompt(ctx context.Context, sessionID, agentID, model, prompt string) (*utility.PromptResponse, error) {
	if sessionID == "" {
		return nil, fmt.Errorf("session_id is required")
	}
	if agentID == "" {
		return nil, ErrInferenceAgentIDRequired
	}

	// Get inference agent from registry
	ia, ok := m.registry.GetInferenceAgent(agentID)
	if !ok {
		return nil, fmt.Errorf("agent %q does not support inference", agentID)
	}
	agentConfig, ok := ia.(agents.Agent)
	if !ok || !agentConfig.Enabled() {
		return nil, fmt.Errorf("agent %q is disabled or unavailable", agentID)
	}
	defer m.acquireOpenCodeLaunchAdmission(agentConfig.ID())()

	cfg := ia.InferenceConfig()
	if cfg == nil || !cfg.Supported {
		return nil, fmt.Errorf("agent %q inference not supported", agentID)
	}

	// Get or create execution on-demand (survives backend restart)
	execution, err := m.GetOrEnsureExecution(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("no execution available for session %s: %w", sessionID, err)
	}

	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return nil, fmt.Errorf("agentctl client not available for session %s", sessionID)
	}

	command, err := m.resolveSessionInferenceCommand(ctx, ia, execution)
	if err != nil {
		return nil, fmt.Errorf("resolve inference command: %w", err)
	}

	// Build request with inference config. StripEnv is derived from
	// Runtime().StripEnv via agents.StripEnvFor, not declared separately.
	req := &utility.PromptRequest{
		Prompt:  prompt,
		AgentID: agentID,
		Model:   model,
		InferenceConfig: &utility.InferenceConfigDTO{
			Protocol:        cfg.Protocol,
			Command:         command.Args(),
			ModelFlag:       cfg.ModelFlag.Args(),
			WorkDir:         execution.WorkspacePath,
			StripEnv:        agents.StripEnvFor(ia),
			OperatorDefined: cfg.OperatorDefined,
		},
	}

	return client.InferencePrompt(ctx, req)
}

// ExecuteInferenceProfilePrompt resolves a profile once at dispatch time and
// applies its model, mode, config options, environment, flags, prefix, and
// permission policy to a session-bound utility call.
func (m *Manager) ExecuteInferenceProfilePrompt(ctx context.Context, sessionID, profileID, prompt string) (*utility.PromptResponse, error) {
	return m.ExecuteInferenceProfileModelPrompt(ctx, sessionID, profileID, "", prompt)
}

// ExecuteInferenceProfileModelPrompt is ExecuteInferenceProfilePrompt with an
// explicit model. A non-empty model replaces the profile's model, so a caller
// that already checked a concrete model runs exactly that model.
//
//nolint:cyclop,funlen // profile execution validates several independent runtime inputs.
func (m *Manager) ExecuteInferenceProfileModelPrompt(ctx context.Context, sessionID, profileID, model, prompt string) (*utility.PromptResponse, error) {
	if m.profileResolver == nil {
		return nil, fmt.Errorf("agent profile resolver is not configured")
	}
	profile, err := m.profileResolver.ResolveProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}
	if profile == nil || profile.AgentID == "" {
		return nil, fmt.Errorf("agent profile %q is not executable", profileID)
	}
	if sessionID == "" {
		return nil, fmt.Errorf("session_id is required")
	}
	// The registry is keyed by the agent name (claude-acp, codex-acp, ...),
	// while AgentID is the agents row's generated UUID. AgentName is empty only
	// for resolvers that never populated it, whose AgentID is already a name.
	agentName := profile.AgentName
	if agentName == "" {
		agentName = profile.AgentID
	}
	ia, ok := m.registry.GetInferenceAgent(agentName)
	if !ok {
		return nil, fmt.Errorf("agent %q does not support inference", agentName)
	}
	agentConfig, ok := ia.(agents.Agent)
	if !ok || !agentConfig.Enabled() {
		return nil, fmt.Errorf("agent %q is disabled or unavailable", agentName)
	}
	defer m.acquireOpenCodeLaunchAdmission(agentConfig.ID())()
	cfg := ia.InferenceConfig()
	if cfg == nil || !cfg.Supported {
		return nil, fmt.Errorf("agent %q inference not supported", agentName)
	}
	execution, err := m.GetOrEnsureExecution(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("no execution available for session %s: %w", sessionID, err)
	}
	ctx = m.executionSecretContext(ctx, execution)
	gatewayAuth, providerKeyEnvVar, providerKey, err := m.resolveProviderGatewayAuth(
		ctx, profile, agentConfig, execution.RuntimeName)
	if err != nil {
		return nil, err
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return nil, fmt.Errorf("agentctl client not available for session %s", sessionID)
	}
	flags, err := cliflags.Resolve(profile.CLIFlags)
	if err != nil {
		return nil, fmt.Errorf("resolve profile cli flags: %w", err)
	}
	var prefix []string
	if profile.CommandPrefix != "" {
		if err := cliflags.ValidateCommandPrefix(profile.CommandPrefix); err != nil {
			return nil, err
		}
		prefix, err = cliflags.Tokenise(profile.CommandPrefix)
		if err != nil {
			return nil, err
		}
	}
	env, err := m.ResolveUtilityProfileEnvironment(ctx, agentName, profile.EnvVars)
	if err != nil {
		return nil, err
	}
	if providerKey != "" && providerKeyEnvVar != "" {
		env[providerKeyEnvVar] = providerKey // profile-declared provider key wins
	}
	command, err := m.resolveSessionInferenceCommand(ctx, ia, execution)
	if err != nil {
		return nil, fmt.Errorf("resolve inference command: %w", err)
	}
	if model == "" {
		model = profile.Model
	}
	autoApprove := profile.AutoApprove
	return client.InferencePrompt(ctx, &utility.PromptRequest{
		Prompt: prompt, AgentID: agentName, Model: model, Mode: profile.Mode,
		AutoApprovePermissions: &autoApprove,
		InferenceConfig: &utility.InferenceConfigDTO{
			Protocol: cfg.Protocol,
			Command:  command.Args(), ModelFlag: cfg.ModelFlag.Args(), WorkDir: execution.WorkspacePath,
			Env: env, StripEnv: agents.StripEnvFor(ia), CLIFlags: agents.ChatCLIFlagTokens(agentConfig, flags), LaunchWrapper: launchwrapper.Profile(prefix),
			ProviderGatewayAuth: gatewayAuth, OperatorDefined: cfg.OperatorDefined,
		},
	})
}

// ListInferenceAgents returns agents that support inference with their models.
// Only returns agents that are actually installed on the system.
func (m *Manager) ListInferenceAgents() []InferenceAgentInfo {
	return m.ListInferenceAgentsWithContext(context.Background())
}

// ListInferenceAgentsWithContext returns installed inference agents using the provided context.
func (m *Manager) ListInferenceAgentsWithContext(ctx context.Context) []InferenceAgentInfo {
	release, err := m.executionPolicy.Admit("local")
	if err != nil {
		return nil
	}
	defer release()
	inferenceAgents := m.registry.ListInferenceAgents()
	result := make([]InferenceAgentInfo, 0, len(inferenceAgents))

	for _, ia := range inferenceAgents {
		// Get base agent for metadata
		ag, ok := ia.(agents.Agent)
		if !ok || !ag.Enabled() {
			continue
		}

		// Only include agents that are installed
		installed, err := ag.IsInstalled(ctx)
		if err != nil || installed == nil || !installed.Available {
			continue
		}

		result = append(result, InferenceAgentInfo{
			ID:          ag.ID(),
			Name:        ag.Name(),
			DisplayName: ag.DisplayName(),
		})
	}

	return result
}

// InferenceAgentInfo contains info about an inference-capable agent.
// Models are no longer listed here — consumers should read them from the
// host utility capability cache directly.
type InferenceAgentInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
}
