package runtime

import (
	"context"
	"sort"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/dynamic"
	agentsettingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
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
	descriptor := baseCredentialBindingDescriptor(profile)
	if r == nil || r.profiles == nil || profile == nil || profile.Model == "" || r.modelProvider == nil {
		return descriptor
	}
	agentName, err := r.agentNameForProfile(ctx, profile)
	if err != nil || agentName == "" {
		return descriptor
	}
	descriptor.ModelProvider = r.modelProvider(agentName, profile.Model)
	return descriptor
}

func baseCredentialBindingDescriptor(profile *agentsettingsmodels.AgentProfile) dynamic.CredentialBindingDescriptor {
	if profile == nil {
		return dynamic.CredentialBindingDescriptor{}
	}
	descriptor := dynamic.CredentialBindingDescriptor{
		Version:              1,
		AgentFamilyID:        profile.AgentID,
		AuthenticationMethod: strings.TrimSpace(profile.BillingType),
		ExecutorNamespace:    "local",
		AuthorizationScope:   "agent_runtime",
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
