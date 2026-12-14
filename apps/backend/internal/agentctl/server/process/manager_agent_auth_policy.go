package process

import (
	"sort"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/config"
	"github.com/kdlbs/kandev/apps/backend/internal/githubauth"
)

const (
	agentAuthModeExecutor = "executor"
	agentAuthModeManaged  = "managed"
)

// configuredAgentAuthBase recomposes the base environment under the current
// policy. It restores destination provider values and removes controller
// values, so switching modes on a reused worker cannot retain an old overlay.
func configuredAgentAuthBase(cfg *config.InstanceConfig, previousMode string) []string {
	if cfg == nil {
		return nil
	}
	if cfg.AgentAuthMode == "" {
		return cfg.AgentEnv
	}
	base := environmentMapFromSlice(cfg.AgentEnv)
	destination := environmentMapFromSlice(cfg.DestinationEnv)
	if cfg.LLMProxy != nil {
		for key := range base {
			if configuredAgentAuthMatchesProvider(cfg, key) {
				delete(base, key)
			}
		}
		return sortedEnvironmentSlice(base)
	}
	controllerKeys := make(map[string]struct{}, len(cfg.ControllerEnvKeys))
	for _, key := range cfg.ControllerEnvKeys {
		controllerKeys[key] = struct{}{}
	}
	for key := range base {
		if !configuredAgentAuthMatchesProvider(cfg, key) {
			continue
		}
		if cfg.AgentAuthMode == agentAuthModeExecutor {
			applyExecutorBaseProviderValue(base, destination, controllerKeys, cfg, key)
			continue
		}
		// Switching from executor mode to managed replaces destination values
		// with the configure overlay. A same-mode managed configure keeps its
		// existing managed values and overlays only changed ones.
		if cfg.AgentAuthModeExplicit && previousMode != agentAuthModeManaged {
			delete(base, key)
		}
	}
	if cfg.AgentAuthMode == agentAuthModeExecutor {
		restoreDestinationProviderValues(base, destination, cfg)
	}
	return sortedEnvironmentSlice(base)
}

// restoreDestinationProviderValues re-adds destination provider keys that
// managed collection removed because it used a different key name.
func restoreDestinationProviderValues(base, destination map[string]string, cfg *config.InstanceConfig) {
	for key, value := range destination {
		if !configuredAgentAuthMatchesProvider(cfg, key) {
			continue
		}
		if _, exists := base[key]; exists {
			continue
		}
		if controllerValue, known := cfg.ControllerEnv[key]; known && controllerValue == value {
			continue
		}
		base[key] = value
	}
}

func applyExecutorBaseProviderValue(
	base, destination map[string]string,
	controllerKeys map[string]struct{},
	cfg *config.InstanceConfig,
	key string,
) {
	if _, controller := controllerKeys[key]; !controller {
		return
	}
	delete(base, key)
	value, ok := destination[key]
	if !ok {
		return
	}
	if controllerValue, known := cfg.ControllerEnv[key]; !known || controllerValue != value {
		base[key] = value
	}
}

func configuredAgentAuthMatchesProvider(cfg *config.InstanceConfig, key string) bool {
	for _, providerKey := range cfg.AgentProviderEnvKeys {
		if providerKey == key {
			return true
		}
	}
	for _, prefix := range cfg.AgentProviderEnvKeyPrefixes {
		if prefix != "" && strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

func sortedEnvironmentSlice(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make([]string, 0, len(keys))
	for _, key := range keys {
		result = append(result, key+"="+values[key])
	}
	return result
}

// filterConfiguredAgentAuthOverlay keeps a reconfigure from reintroducing a
// controller-managed provider value into an executor-mode child. The base
// environment was already composed under the same policy at instance creation;
// this pass covers the configure overlay.
func filterConfiguredAgentAuthOverlay(env map[string]string, cfg *config.InstanceConfig) map[string]string {
	if env == nil || cfg == nil {
		return env
	}
	if cfg.AgentAuthMode != agentAuthModeExecutor && cfg.LLMProxy == nil {
		return env
	}
	for key := range env {
		if configuredAgentAuthMatchesProvider(cfg, key) {
			delete(env, key)
		}
	}
	return env
}

// isolateConfiguredAgentGitPolicy removes the managed gh shim from a Copilot
// child in executor mode while leaving the broker credential helper for task
// Git operations intact.
func isolateConfiguredAgentGitPolicy(env []string, cfg *config.InstanceConfig) []string {
	if cfg == nil || !cfg.CopilotGitIsolated || len(env) == 0 {
		return env
	}
	values := environmentMapFromSlice(env)
	config.DeactivateManagedGitTools(
		values,
		values[githubauth.CredentialCLIShimDirEnv],
		values[githubauth.CredentialCLIBashEnvEnv],
	)
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make([]string, 0, len(keys))
	for _, key := range keys {
		result = append(result, key+"="+values[key])
	}
	return result
}
