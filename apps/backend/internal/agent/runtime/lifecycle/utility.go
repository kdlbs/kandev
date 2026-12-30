package lifecycle

import (
	"context"
	"errors"
	"fmt"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/settings/cliflags"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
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

// buildProfileInferencePromptRequest builds the one-shot utility request from
// an already resolved profile. It applies the agent profile environment, the
// executor profile environment and selected executor authentication methods so
// checking a different agent on a remote profile uses the credentials a launch
// of that agent would receive.
func (m *Manager) buildProfileInferencePromptRequest(
	ctx context.Context,
	execution *AgentExecution,
	profile *AgentProfileInfo,
	agentName string,
	agentConfig agents.Agent,
	ia agents.InferenceAgent,
	prompt string,
	executorProfileConfig map[string]string,
	workspaceID string,
	executorEnvVars []settingsmodels.ProfileEnvVar,
) (*utility.PromptRequest, error) {
	cfg := ia.InferenceConfig()
	gatewayAuth, providerKeyEnvVar, providerKey, err := m.resolveProviderGatewayAuth(
		ctx, profile, agentConfig, execution.RuntimeName)
	if err != nil {
		return nil, err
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
	envVars := mergeUtilityProfileEnvVars(executorEnvVars, profile.EnvVars)
	env, err := m.ResolveUtilityProfileEnvironment(ctx, agentName, envVars)
	if err != nil {
		return nil, err
	}
	if providerKey != "" && providerKeyEnvVar != "" {
		env[providerKeyEnvVar] = providerKey // profile-declared provider key wins
	}
	selectedAuthEnv, err := m.resolveExecutorSelectedAuthEnv(ctx, agentConfig, executorProfileConfig, workspaceID)
	if err != nil {
		return nil, err
	}
	for key, value := range selectedAuthEnv {
		env[key] = value
	}
	command, err := m.resolveSessionInferenceCommand(ctx, ia, execution)
	if err != nil {
		return nil, fmt.Errorf("resolve inference command: %w", err)
	}
	autoApprove := profile.AutoApprove
	workDir := execution.WorkspacePath
	return &utility.PromptRequest{
		Prompt: prompt, AgentID: agentName, Model: profile.Model, Mode: profile.Mode,
		AutoApprovePermissions: &autoApprove,
		InferenceConfig: &utility.InferenceConfigDTO{
			Protocol: cfg.Protocol, Command: command.Args(), ModelFlag: cfg.ModelFlag.Args(), WorkDir: workDir,
			Env: env, StripEnv: agents.StripEnvFor(ia), CLIFlags: agents.ChatCLIFlagTokens(agentConfig, flags), LaunchWrapper: launchwrapper.Profile(prefix),
			ProviderGatewayAuth: gatewayAuth, OperatorDefined: cfg.OperatorDefined,
		},
	}, nil
}

func mergeUtilityProfileEnvVars(base, override []settingsmodels.ProfileEnvVar) []settingsmodels.ProfileEnvVar {
	if len(base) == 0 {
		return override
	}
	if len(override) == 0 {
		return base
	}
	byKey := make(map[string]settingsmodels.ProfileEnvVar, len(base)+len(override))
	order := make([]string, 0, len(base)+len(override))
	add := func(value settingsmodels.ProfileEnvVar) {
		if _, exists := byKey[value.Key]; !exists {
			order = append(order, value.Key)
		}
		byKey[value.Key] = value
	}
	for _, value := range base {
		add(value)
	}
	for _, value := range override {
		add(value)
	}
	merged := make([]settingsmodels.ProfileEnvVar, 0, len(order))
	for _, key := range order {
		merged = append(merged, byKey[key])
	}
	return merged
}

// ExecuteInferenceProfilePrompt resolves a profile once at dispatch time and
// applies its model, mode, config options, environment, flags, prefix, and
// permission policy to a session-bound utility call.
//
//nolint:cyclop // profile execution validates several independent runtime inputs.
func (m *Manager) ExecuteInferenceProfilePrompt(ctx context.Context, sessionID, profileID, prompt string) (*utility.PromptResponse, error) {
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
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return nil, fmt.Errorf("agentctl client not available for session %s", sessionID)
	}
	req, err := m.buildProfileInferencePromptRequest(
		ctx, execution, profile, agentName, agentConfig, ia, prompt,
		nil, execution.WorkspaceID, nil,
	)
	if err != nil {
		return nil, err
	}
	return client.InferencePrompt(ctx, req)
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
