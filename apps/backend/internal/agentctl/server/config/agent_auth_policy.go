package config

import "strings"

// applyInstanceAgentEnvAuthPolicy applies the resolved agent authentication
// mode to one child environment composition.
//
// Managed mode clears inherited provider values before the resolved block is
// merged, so a shell-exported or image-baked value cannot shadow Kandev's
// credential. Executor mode leaves the destination's own inherited values in
// place and drops controller-supplied values, including values a container
// parent inherited from the launch request.
func applyInstanceAgentEnvAuthPolicy(
	inherited map[string]string,
	additional map[string]string,
	policy InstanceAgentEnvPolicy,
) map[string]string {
	if policy.AuthMode == "" || (len(policy.ProviderEnvKeys) == 0 && len(policy.ProviderEnvKeyPrefixes) == 0) {
		return additional
	}
	switch policy.AuthMode {
	case "managed":
		if policy.AuthModeExplicit {
			removeInheritedProviderKeys(inherited, policy)
		}
		return additional
	case "executor":
		removeInheritedControllerProviderKeys(inherited, policy)
		return filterProviderValues(additional, policy)
	default:
		return additional
	}
}

func removeInheritedProviderKeys(inherited map[string]string, policy InstanceAgentEnvPolicy) {
	for key := range inherited {
		if policy.matchesProviderKey(key) {
			delete(inherited, key)
		}
	}
}

func removeInheritedControllerProviderKeys(inherited map[string]string, policy InstanceAgentEnvPolicy) {
	controllerKeys := make(map[string]struct{}, len(policy.ControllerEnvKeys))
	for _, key := range policy.ControllerEnvKeys {
		controllerKeys[key] = struct{}{}
	}
	for key, value := range inherited {
		if _, controller := controllerKeys[key]; !controller || !policy.matchesProviderKey(key) {
			continue
		}
		if controllerValue, known := policy.ControllerEnv[key]; !known || controllerValue == value {
			delete(inherited, key)
		}
	}
}

func filterProviderValues(additional map[string]string, policy InstanceAgentEnvPolicy) map[string]string {
	filtered := make(map[string]string, len(additional))
	for key, value := range additional {
		if policy.matchesProviderKey(key) {
			continue
		}
		filtered[key] = value
	}
	return filtered
}

func (p InstanceAgentEnvPolicy) matchesProviderKey(key string) bool {
	for _, providerKey := range p.ProviderEnvKeys {
		if providerKey == key {
			return true
		}
	}
	for _, prefix := range p.ProviderEnvKeyPrefixes {
		if prefix != "" && strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}
