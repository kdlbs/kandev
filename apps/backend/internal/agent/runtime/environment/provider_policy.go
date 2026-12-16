package environment

import "strings"

// Provider policy modes. Each mirrors one provider-credential filter that a
// launch applies to its definitions before resolution.
const (
	// ProviderPolicyAgentLiteralsFirst drops executor-profile provider
	// literals when the agent profile defines the same key as a literal.
	ProviderPolicyAgentLiteralsFirst = "agent_literals_first"
	// ProviderPolicyExecutorOwned drops provider definitions that do not come
	// from a repository binding: the destination owns provider auth.
	ProviderPolicyExecutorOwned = "executor_owned"
	// ProviderPolicyProxy drops every provider definition: the LLM proxy
	// supplies provider credentials.
	ProviderPolicyProxy = "proxy"
)

// ProviderPolicy is the provider-credential filter a launch applied. A
// LaunchRecord stores it so the reset-needed comparison shapes current
// definitions the same way the launch did.
type ProviderPolicy struct {
	Mode     string   `json:"mode"`
	Keys     []string `json:"keys,omitempty"`
	Prefixes []string `json:"prefixes,omitempty"`
}

// Apply returns definitions filtered as the policy's launch filtered them. A
// nil policy returns definitions unchanged.
func (p *ProviderPolicy) Apply(definitions []Definition) []Definition {
	if p == nil {
		return definitions
	}
	keys := make(map[string]struct{}, len(p.Keys))
	for _, key := range p.Keys {
		keys[key] = struct{}{}
	}
	switch p.Mode {
	case ProviderPolicyAgentLiteralsFirst:
		return PreferAgentProviderLiterals(definitions, keys)
	case ProviderPolicyExecutorOwned:
		return p.drop(definitions, keys, func(definition Definition) bool {
			return !IsRepositoryOrigin(definition.Origin)
		})
	case ProviderPolicyProxy:
		return p.drop(definitions, keys, func(Definition) bool { return true })
	default:
		return definitions
	}
}

func (p *ProviderPolicy) drop(definitions []Definition, keys map[string]struct{}, eligible func(Definition) bool) []Definition {
	filtered := make([]Definition, 0, len(definitions))
	for _, definition := range definitions {
		if eligible(definition) && p.matches(definition.Key, keys) {
			continue
		}
		filtered = append(filtered, definition)
	}
	return filtered
}

func (p *ProviderPolicy) matches(key string, keys map[string]struct{}) bool {
	if _, ok := keys[key]; ok {
		return true
	}
	for _, prefix := range p.Prefixes {
		if prefix != "" && strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}
