package backendapp

import (
	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/registry"
)

// providerModelResolver qualifies a credential binding with the inference
// provider named by a provider-qualified harness model. Harnesses without the
// capability, and unknown agent names, return "" and keep their existing
// shared credential keys.
func providerModelResolver(registry *registry.Registry) func(agentName, model string) string {
	return func(agentName, model string) string {
		if registry == nil {
			return ""
		}
		agent, ok := registry.Get(agentName)
		if !ok {
			return ""
		}
		providerAgent, ok := agent.(agents.ProviderQualifiedModelAgent)
		if !ok {
			return ""
		}
		return providerAgent.ModelProvider(model)
	}
}

// agentBillingTypeResolver reads the registered adapter's authentication
// mechanism without touching credential files or raw secret values. Unknown
// agents return the empty string so their binding stays profile-scoped.
func agentBillingTypeResolver(registry *registry.Registry) func(agentName string) string {
	return func(agentName string) string {
		if registry == nil {
			return ""
		}
		agent, ok := registry.Get(agentName)
		if !ok || agent == nil {
			return ""
		}
		return string(agent.BillingType())
	}
}
