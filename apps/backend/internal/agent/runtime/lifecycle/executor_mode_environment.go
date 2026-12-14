package lifecycle

import (
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
	runtimeenv "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/environment"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func providerKeySet(keys []string) map[string]struct{} {
	if len(keys) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		if key != "" {
			set[key] = struct{}{}
		}
	}
	return set
}

// applyManagedProviderPrecedence gives agent-profile provider literals
// precedence over executor-profile literals while preserving the secret veto.
func applyManagedProviderPrecedence(definitions []runtimeenv.Definition, agentConfig agents.Agent) []runtimeenv.Definition {
	return runtimeenv.PreferAgentProviderLiterals(definitions, providerKeySet(remoteauth.ProviderEnvKeys(agentConfig)))
}

// filterExecutorModeProviderDefinitions removes controller-supplied provider
// bindings before resolution. Repository environment definitions keep their
// existing authority because repository preparation may depend on the same
// name. The destination owns provider authentication in executor mode.
func filterExecutorModeProviderDefinitions(definitions []runtimeenv.Definition, agentConfig agents.Agent) []runtimeenv.Definition {
	filtered := make([]runtimeenv.Definition, 0, len(definitions))
	for _, definition := range definitions {
		if remoteauth.IsProviderEnvKey(agentConfig, definition.Key) && !runtimeenv.IsRepositoryOrigin(definition.Origin) {
			continue
		}
		filtered = append(filtered, definition)
	}
	return filtered
}

// proxyProfileInfo removes the complete proxy provider surface, including
// adapter-only aliases, before a legacy merge can reveal it.
func proxyProfileInfo(profileInfo *AgentProfileInfo, agentConfig agents.Agent) *AgentProfileInfo {
	if profileInfo == nil {
		return nil
	}
	return executorModeProfileInfoByKeys(profileInfo,
		providerKeySet(llmProxyStripKeys(agentConfig, nil)), nil)
}

// filterProxyProviderDefinitions removes every provider definition, including
// repository-origin definitions, because the loopback proxy owns delivery.
func filterProxyProviderDefinitions(
	definitions []runtimeenv.Definition,
	keys []string,
) []runtimeenv.Definition {
	providerKeys := providerKeySet(keys)
	filtered := make([]runtimeenv.Definition, 0, len(definitions))
	for _, definition := range definitions {
		if _, drop := providerKeys[definition.Key]; drop {
			continue
		}
		filtered = append(filtered, definition)
	}
	return filtered
}

// executorModeProfileInfo returns a copy whose provider declarations are
// removed before a legacy merge can reveal them.
func executorModeProfileInfo(profileInfo *AgentProfileInfo, agentConfig agents.Agent) *AgentProfileInfo {
	if profileInfo == nil {
		return nil
	}
	providerKeys := providerKeySet(remoteauth.ProviderEnvKeys(agentConfig))
	prefixes := providerEnvKeyPrefixesForAgent(agentConfig, authmode.Executor)
	return executorModeProfileInfoByKeys(profileInfo, providerKeys, prefixes)
}

func executorModeProfileInfoByKeys(
	profileInfo *AgentProfileInfo,
	providerKeys map[string]struct{},
	prefixes []string,
) *AgentProfileInfo {
	if profileInfo == nil || (len(providerKeys) == 0 && len(prefixes) == 0) {
		return profileInfo
	}
	filtered := *profileInfo
	filtered.EnvVars = make([]models.ProfileEnvVar, 0, len(profileInfo.EnvVars))
	for _, entry := range profileInfo.EnvVars {
		if _, isProvider := providerKeys[entry.Key]; isProvider {
			continue
		}
		if matchesPrefix(entry.Key, prefixes) {
			continue
		}
		filtered.EnvVars = append(filtered.EnvVars, entry)
	}
	return &filtered
}

func filterProviderEnvByKeys(env map[string]string, keys, prefixes []string) {
	providerKeys := providerKeySet(keys)
	for key := range env {
		if _, isProvider := providerKeys[key]; isProvider {
			delete(env, key)
			continue
		}
		if matchesPrefix(key, prefixes) {
			delete(env, key)
		}
	}
}

func matchesPrefix(key string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if prefix != "" && strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}
