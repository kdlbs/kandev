package environmentsetup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	taskmodels "github.com/kandev/kandev/internal/task/models"
)

// agentConfigFingerprint hashes the credential-relevant agent and executor
// profile fields and secret identifiers. Secret values never enter it.
func (s *Service) agentConfigFingerprint(ctx context.Context, profile *taskmodels.ExecutorProfile, agentProfileID string) string {
	payload := map[string]interface{}{
		"executor_profile_id": "",
		"agent_profile_id":    agentProfileID,
	}
	if profile != nil {
		payload["executor_profile_id"] = profile.ID
		payload["executor_config"] = sortedStringMap(profile.Config)
		env := make([]map[string]string, 0, len(profile.EnvVars))
		for _, entry := range profile.EnvVars {
			env = append(env, map[string]string{
				"key": entry.Key, "secret_id": entry.SecretID, "workspace_slot": entry.WorkspaceSecretSlotID,
				"has_value": boolString(entry.Value != ""),
			})
		}
		payload["executor_env"] = env
	}
	if s.agentProfiles != nil {
		if agent, err := s.agentProfiles.GetAgentProfile(ctx, agentProfileID); err == nil && agent != nil {
			env := make([]map[string]string, 0, len(agent.EnvVars))
			for _, entry := range agent.EnvVars {
				env = append(env, map[string]string{
					"key": entry.Key, "secret_id": entry.SecretID, "workspace_slot": entry.WorkspaceSecretSlotID,
					"has_value": boolString(entry.Value != ""),
				})
			}
			payload["agent"] = map[string]interface{}{
				"agent_id": agent.AgentID, "model": agent.Model, "mode": agent.Mode,
				"config_options":             sortedStringMap(agent.ConfigOptions),
				"provider_kind":              agent.ProviderKind,
				"provider_base_url":          agent.ProviderBaseURL,
				"provider_api_key_secret_id": agent.ProviderAPIKeySecretID,
				"command_prefix":             agent.CommandPrefix,
				"cli_passthrough":            agent.CLIPassthrough,
				"cli_flags":                  agent.CLIFlags,
				"env_vars":                   env,
			}
		}
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func sortedStringMap(values map[string]string) map[string]string {
	if len(values) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(values))
	for key, value := range values {
		out[key] = value
	}
	return out
}

func boolString(value bool) string {
	if value {
		return "true"
	}
	return "false"
}
