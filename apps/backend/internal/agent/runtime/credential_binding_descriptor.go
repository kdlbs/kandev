package runtime

import (
	"context"
	"sort"
	"strings"

	"github.com/kandev/kandev/internal/agent/runtime/dynamic"
	agentsettingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
)

// profileCredentialBindingDescriptor names the resources a profile's launches
// share. It adds the provider named by a provider-qualified harness model so
// profiles that use the same harness and secrets but different providers keep
// separate circuits. An unknown agent name leaves the descriptor unqualified
// and therefore on the legacy shared key.
func (r *ProfileExecutionResolver) profileCredentialBindingDescriptor(
	ctx context.Context,
	profile *agentsettingsmodels.AgentProfile,
) dynamic.CredentialBindingDescriptor {
	if r == nil || r.profiles == nil || profile == nil {
		return baseCredentialBindingDescriptor(profile)
	}
	agentName, err := r.agentNameForProfile(ctx, profile)
	if err != nil || agentName == "" {
		return baseCredentialBindingDescriptor(profile)
	}
	effective := *profile
	// The canonical family name is stable across database rebuilds; the
	// profile's agent row ID is installation-local.
	effective.AgentID = agentName
	if strings.TrimSpace(effective.BillingType) == "" && r.billingType != nil {
		effective.BillingType = strings.TrimSpace(r.billingType(agentName))
	}
	descriptor := baseCredentialBindingDescriptor(&effective)
	if descriptor.AgentFamilyID != "" && profile.Model != "" && r.modelProvider != nil {
		descriptor.ModelProvider = r.modelProvider(agentName, profile.Model)
	}
	return descriptor
}

// credentialOverrideEnvKeys are literal environment values that can change
// which credential a profile uses. They cannot enter an opaque fingerprint,
// so a profile carrying one stays on the conservative profile-scoped fallback.
var credentialOverrideEnvKeys = map[string]struct{}{
	"HOME": {}, "USERPROFILE": {}, "CLAUDE_CONFIG_DIR": {}, "CODEX_HOME": {},
	"OMP_PROFILE": {}, "OPENCODE_DB": {}, "XDG_DATA_HOME": {}, "PI_PROFILE": {}, "PI_CONFIG_DIR": {},
	"ANTHROPIC_API_KEY": {}, "ANTHROPIC_AUTH_TOKEN": {}, "CLAUDE_CODE_OAUTH_TOKEN": {},
	"OPENAI_API_KEY": {}, "CODEX_API_KEY": {}, "COPILOT_GITHUB_TOKEN": {}, "CURSOR_API_KEY": {},
}

func hasUnverifiableCredentialEnv(profile *agentsettingsmodels.AgentProfile) bool {
	if profile == nil {
		return false
	}
	for _, envVar := range profile.EnvVars {
		if strings.TrimSpace(envVar.SecretID) != "" || strings.TrimSpace(envVar.Value) == "" {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(envVar.Key))
		if _, ok := credentialOverrideEnvKeys[key]; ok || strings.HasSuffix(key, "_API_KEY") ||
			strings.HasSuffix(key, "_AUTH_TOKEN") || strings.HasSuffix(key, "_OAUTH_TOKEN") {
			return true
		}
	}
	return false
}

func baseCredentialBindingDescriptor(profile *agentsettingsmodels.AgentProfile) dynamic.CredentialBindingDescriptor {
	if profile == nil || hasUnverifiableCredentialEnv(profile) {
		return dynamic.CredentialBindingDescriptor{}
	}
	descriptor := dynamic.CredentialBindingDescriptor{
		Version:              1,
		AgentFamilyID:        profile.AgentID,
		AuthenticationMethod: strings.TrimSpace(profile.BillingType),
		ExecutorNamespace:    "local",
		AuthorizationScope:   "agent_runtime",
	}
	if strings.TrimSpace(profile.ProviderKind) == "openai-compatible" {
		locator := strings.TrimSpace(profile.ProviderAPIKeySecretID)
		if locator == "" {
			locator = strings.TrimSpace(profile.ProviderAPIKeyWorkspaceSlotID)
		}
		if locator == "" {
			return dynamic.CredentialBindingDescriptor{}
		}
		descriptor.CredentialSourceKind = "provider_secret"
		descriptor.CredentialLocator = locator
		if descriptor.AuthenticationMethod == "" {
			descriptor.AuthenticationMethod = "api_key"
		}
		return descriptor
	}
	secretIDs := make([]string, 0, len(profile.EnvVars))
	for _, envVar := range profile.EnvVars {
		if strings.TrimSpace(envVar.SecretID) != "" {
			secretIDs = append(secretIDs, strings.TrimSpace(envVar.SecretID))
		}
	}
	if len(secretIDs) > 0 {
		sort.Strings(secretIDs)
		descriptor.CredentialSourceKind = "profile_secret"
		descriptor.CredentialLocator = strings.Join(secretIDs, ",")
		// BillingType is a controller-only projection, absent on store reads.
		// An explicit secret binding already supplies its authentication scope.
		if descriptor.AuthenticationMethod == "" {
			descriptor.AuthenticationMethod = "profile_secret"
		}
	} else if descriptor.AuthenticationMethod != "" {
		descriptor.CredentialSourceKind = "agent_credentials"
		descriptor.CredentialLocator = profile.AgentID + ":" + descriptor.AuthenticationMethod
	}
	return descriptor
}
