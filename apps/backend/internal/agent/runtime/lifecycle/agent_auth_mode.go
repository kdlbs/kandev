package lifecycle

import (
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// hydrateExecutionAgentAuthPolicy restores the server-owned policy on a
// recovered execution before configure or passthrough composition.
func hydrateExecutionAgentAuthPolicy(execution *AgentExecution) error {
	if execution == nil {
		return nil
	}
	metadata := execution.MetadataSnapshot()
	if execution.AgentAuthMode == "" {
		raw, _ := metadata[MetadataKeyAgentAuthMode].(string)
		if raw == "" {
			return nil
		}
		mode, err := authmode.Parse(raw)
		if err != nil {
			return fmt.Errorf("%w: recorded agent authentication mode is invalid", ErrExecutorRuntimeMismatch)
		}
		execution.AgentAuthMode = mode
	}
	if explicit, ok := metadata[MetadataKeyAgentAuthModeExplicit].(bool); ok {
		execution.AgentAuthModeExplicit = explicit
	}
	if execution.AgentAuthMode == authmode.Executor && len(execution.AgentProviderEnvKeys) == 0 {
		execution.AgentProviderEnvKeys = remoteauth.DefaultProviderEnvKeys()
	}
	return nil
}

func recoveryAuthConfig(metadata map[string]interface{}) (map[string]string, error) {
	recorded, _ := metadata[MetadataKeyAgentAuthMode].(string)
	if recorded != "" {
		mode, err := authmode.Parse(recorded)
		if err != nil {
			return nil, fmt.Errorf("recorded agent authentication mode is invalid: %w", err)
		}
		return map[string]string{authmode.ConfigKey: string(mode)}, nil
	}
	config := make(map[string]string, 2)
	for _, key := range []string{"remote_credentials", "remote_auth_secrets"} {
		if raw, ok := metadata[key].(string); ok && raw != "" {
			config[key] = raw
		}
	}
	return config, nil
}

// cloneLaunchMetadata copies the top-level metadata map so launch-time
// governance keys never mutate the persisted source map.
func cloneLaunchMetadata(metadata map[string]interface{}) map[string]interface{} {
	if metadata == nil {
		return nil
	}
	cloned := make(map[string]interface{}, len(metadata))
	for key, value := range metadata {
		cloned[key] = value
	}
	return cloned
}

// resolveAgentAuthMode resolves the final mode from the authorized executor
// profile plus the selected agent's provider declarations. It writes the
// result to both the typed launch request and the server-owned metadata key.
func (m *Manager) resolveAgentAuthMode(req *LaunchRequest, agentConfig agents.Agent, profileInfo *AgentProfileInfo) error {
	if req == nil {
		return nil
	}
	if !models.IsRemoteExecutorType(models.ExecutorType(req.ExecutorType)) {
		selector, err := selectCopilotAppGrant(req, agentConfig, profileInfo, req.ExecutorProfileConfig)
		if err != nil {
			return err
		}
		req.CopilotAppGrantID = selector
		req.AgentAuthMode = ""
		req.AgentAuthModeExplicit = false
		if req.Metadata != nil {
			delete(req.Metadata, MetadataKeyAgentAuthMode)
			delete(req.Metadata, MetadataKeyAgentAuthModeExplicit)
		}
		return nil
	}
	input := authmode.Input{
		ExecutorType: req.ExecutorType,
		Config:       req.ExecutorProfileConfig,
	}
	if profileInfo != nil {
		input.AgentDeclaresProviderEnv = remoteauth.DeclaresProviderEnv(agentConfig, profileInfo.EnvVars)
	}
	if !input.AgentDeclaresProviderEnv {
		input.AgentDeclaresProviderEnv = remoteauth.DeclaresProviderEnv(agentConfig, req.ExecutorProfileEnvVars)
	}
	recovered := false
	if !req.ExecutorProfileResolved {
		// Recovery evidence is authoritative only when no authorized profile
		// supplied inputs. A resolved profile with an empty config must still
		// resolve from the final agent's declarations.
		config, err := recoveryAuthConfig(req.Metadata)
		if err != nil {
			return err
		}
		if len(config) > 0 {
			input.Config = config
			recovered = true
		}
	}
	selector, err := selectCopilotAppGrant(req, agentConfig, profileInfo, input.Config)
	if err != nil {
		return err
	}
	req.CopilotAppGrantID = selector
	input.AgentProfileManagedIntent = selector != ""
	mode, explicit, resolveErr := authmode.ResolveDetails(input)
	if resolveErr != nil {
		return fmt.Errorf("resolve agent authentication mode: %w", resolveErr)
	}
	if recovered {
		// Recorded evidence cannot distinguish an explicit profile selection
		// from the legacy implicit default; only the explicit marker can.
		recordedExplicit, _ := req.Metadata[MetadataKeyAgentAuthModeExplicit].(bool)
		explicit = recordedExplicit
	}
	req.AgentAuthMode = mode
	req.AgentAuthModeExplicit = explicit
	if req.Metadata == nil {
		req.Metadata = make(map[string]interface{})
	}
	req.Metadata[MetadataKeyAgentAuthMode] = string(mode)
	if explicit {
		req.Metadata[MetadataKeyAgentAuthModeExplicit] = true
	} else {
		delete(req.Metadata, MetadataKeyAgentAuthModeExplicit)
	}
	return nil
}
