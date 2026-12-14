package backendapp

import (
	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/registry"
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
