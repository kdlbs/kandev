package environment

// PreferAgentProviderLiterals applies the managed-provider precedence rule:
// for an agent-declared provider key, an agent-profile literal wins over an
// executor-profile literal. Secret-backed groups are left untouched so the
// existing secret veto still fails closed for differing identities and mixed
// secret/literal bindings.
func PreferAgentProviderLiterals(definitions []Definition, providerKeys map[string]struct{}) []Definition {
	if len(definitions) == 0 || len(providerKeys) == 0 {
		return definitions
	}
	drop := make(map[int]struct{})
	byKey := make(map[string][]int)
	for index, definition := range definitions {
		if _, ok := providerKeys[definition.Key]; !ok {
			continue
		}
		byKey[definition.Key] = append(byKey[definition.Key], index)
	}
	for _, indexes := range byKey {
		if !hasAgentLiteralForProviderPrecedence(definitions, indexes) {
			continue
		}
		for _, index := range indexes {
			definition := definitions[index]
			if definition.Origin == OriginExecutorProfile && definition.SecretID == "" {
				drop[index] = struct{}{}
			}
		}
	}
	if len(drop) == 0 {
		return definitions
	}
	filtered := make([]Definition, 0, len(definitions)-len(drop))
	for index, definition := range definitions {
		if _, skip := drop[index]; skip {
			continue
		}
		filtered = append(filtered, definition)
	}
	return filtered
}

func hasAgentLiteralForProviderPrecedence(definitions []Definition, indexes []int) bool {
	hasAgentLiteral := false
	for _, index := range indexes {
		definition := definitions[index]
		if definition.Origin == OriginExecutorProfile && definition.SecretID != "" {
			// A secret-backed executor binding must reach the veto rather
			// than disappear behind an agent literal.
			return false
		}
		if definition.Origin == OriginAgentProfile {
			if definition.SecretID != "" {
				return false
			}
			hasAgentLiteral = true
		}
	}
	return hasAgentLiteral
}
