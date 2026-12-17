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
	filtered, _ := p.Filter(definitions)
	return filtered
}

// Filter returns the definitions that survive the launch policy and the
// definitions the policy excluded, preserving source identity in both lists.
func (p *ProviderPolicy) Filter(definitions []Definition) (filtered, excluded []Definition) {
	if p == nil {
		return definitions, nil
	}
	keys := make(map[string]struct{}, len(p.Keys))
	for _, key := range p.Keys {
		keys[key] = struct{}{}
	}
	switch p.Mode {
	case ProviderPolicyAgentLiteralsFirst:
		return preferAgentProviderLiterals(definitions, keys)
	case ProviderPolicyExecutorOwned:
		return p.partition(definitions, func(definition Definition) bool {
			return !IsRepositoryOrigin(definition.Origin)
		}, keys)
	case ProviderPolicyProxy:
		return p.partition(definitions, func(Definition) bool { return true }, keys)
	default:
		return definitions, nil
	}
}

func (p *ProviderPolicy) partition(
	definitions []Definition,
	eligible func(Definition) bool,
	keys map[string]struct{},
) (filtered, excluded []Definition) {
	filtered = make([]Definition, 0, len(definitions))
	excluded = make([]Definition, 0)
	for _, definition := range definitions {
		if eligible(definition) && p.matches(definition.Key, keys) {
			excluded = append(excluded, definition)
			continue
		}
		filtered = append(filtered, definition)
	}
	return filtered, excluded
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
