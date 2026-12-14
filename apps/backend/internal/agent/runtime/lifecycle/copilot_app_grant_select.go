package lifecycle

import (
	"errors"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	runtimeenv "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/environment"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
)

const copilotTokenEnvKey = "COPILOT_GITHUB_TOKEN"

// selectCopilotAppGrant reads the opt-in selector from the saved concrete
// profile before generic environment resolution. A selector supplied through
// secret reference is rejected in managed mode; explicit executor mode only
// strips it and never resolves it.
func selectCopilotAppGrant(
	req *LaunchRequest,
	agentConfig agents.Agent,
	profileInfo *AgentProfileInfo,
	authConfig map[string]string,
) (string, error) {
	if req == nil {
		return "", nil
	}
	explicitExecutor := explicitExecutorAuthMode(authConfig)
	selector, secretBacked := copilotSelectorFromProfile(profileInfo)
	if selector == "" && !secretBacked {
		return "", nil
	}
	if explicitExecutor {
		return "", nil
	}
	if secretBacked {
		return "", errors.New("copilot App grant selection must be a literal opaque reference")
	}
	if agentConfig == nil || agentConfig.ID() != agents.CopilotACPAgentID {
		return "", errors.New("copilot App grant selection is only supported by the Copilot ACP profile")
	}
	return selector, nil
}

func explicitExecutorAuthMode(config map[string]string) bool {
	mode, present, err := authmode.FromConfig(config)
	return err == nil && present && mode == authmode.Executor
}

func copilotSelectorFromProfile(profileInfo *AgentProfileInfo) (string, bool) {
	if profileInfo == nil {
		return "", false
	}
	for _, envVar := range profileInfo.EnvVars {
		if !strings.EqualFold(strings.TrimSpace(envVar.Key), CopilotAppGrantEnvKey) {
			continue
		}
		if strings.TrimSpace(envVar.SecretID) != "" {
			return "", true
		}
		return strings.TrimSpace(envVar.Value), false
	}
	return "", false
}

// profileWithoutCopilotSelector removes the controller-only selector before
// profile environment resolution, including its secret reference.
func profileWithoutCopilotSelector(profileInfo *AgentProfileInfo) *AgentProfileInfo {
	if profileInfo == nil {
		return nil
	}
	filtered := make([]settingsmodels.ProfileEnvVar, 0, len(profileInfo.EnvVars))
	for _, envVar := range profileInfo.EnvVars {
		if strings.EqualFold(strings.TrimSpace(envVar.Key), CopilotAppGrantEnvKey) {
			continue
		}
		filtered = append(filtered, envVar)
	}
	if len(filtered) == len(profileInfo.EnvVars) {
		return profileInfo
	}
	copy := *profileInfo
	copy.EnvVars = filtered
	return &copy
}

func filterCopilotSelectorDefinitions(definitions []runtimeenv.Definition) []runtimeenv.Definition {
	filtered := definitions[:0]
	for _, definition := range definitions {
		if strings.EqualFold(strings.TrimSpace(definition.Key), CopilotAppGrantEnvKey) {
			continue
		}
		filtered = append(filtered, definition)
	}
	return filtered
}

func stripCopilotSelectorFromMetadata(metadata map[string]interface{}) {
	for key := range metadata {
		if strings.EqualFold(strings.TrimSpace(key), CopilotAppGrantEnvKey) {
			delete(metadata, key)
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(key), runtimeEnvOverlayMetadataKey) {
			continue
		}
		switch values := metadata[key].(type) {
		case map[string]string:
			stripCopilotAppGrantSelector(values)
		case map[string]interface{}:
			for nested := range values {
				if strings.EqualFold(strings.TrimSpace(nested), CopilotAppGrantEnvKey) {
					delete(values, nested)
				}
			}
		}
	}
}

func envWithoutCopilotSelector(env map[string]string) map[string]string {
	if env == nil {
		return nil
	}
	copy := make(map[string]string, len(env))
	for key, value := range env {
		if strings.EqualFold(strings.TrimSpace(key), CopilotAppGrantEnvKey) {
			continue
		}
		copy[key] = value
	}
	return copy
}
