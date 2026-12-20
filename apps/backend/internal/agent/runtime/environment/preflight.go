package environment

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// PreflightSecretFunc checks a selected secret. known is false when the
// callback proves eligibility/readability without returning plaintext.
type PreflightSecretFunc func(context.Context, Definition) (value string, known bool, err error)

// Preflight checks selected references and known values, returning availability
// rather than an executable environment. Unknown secret values retain shape-only
// validation; Resolve must still validate actual values at runtime.
func Preflight(ctx context.Context, definitions []Definition, check PreflightSecretFunc) (map[string]bool, error) {
	selected, err := preflightDefinitions(definitions)
	if err != nil {
		return nil, err
	}
	defer clear(selected)
	available := make(map[string]bool, len(selected))
	for i, definition := range selected {
		value, known := definition.Literal, true
		if definition.IsSecret() {
			if check == nil {
				return nil, &SecretError{Key: definition.Key, Origin: definition.Origin, err: fmt.Errorf("secret validator unavailable")}
			}
			value, known, err = check(ctx, definition)
			if err != nil {
				return nil, &SecretError{Key: definition.Key, Origin: definition.Origin, err: err}
			}
			if known {
				selected[i].SecretID = ""
				selected[i].WorkspaceSecretSlotID = ""
				selected[i].Literal = value
			}
		}
		available[definition.Key] = !known || strings.TrimSpace(value) != ""
	}
	if err := Validate(selected); err != nil {
		return nil, err
	}
	return available, nil
}

func preflightDefinitions(definitions []Definition) ([]Definition, error) {
	ordinary, indexed := splitIndexedDefinitions(definitions)
	indexedSelections, err := prepareIndexedDefinitions(effectiveIndexedDefinitions(indexed))
	if err != nil {
		return nil, err
	}
	selected, _, err := selectDefinitions(ordinary)
	if err != nil {
		return nil, err
	}
	result := make([]Definition, 0, len(definitions))
	for _, definition := range selected {
		result = append(result, definition)
	}
	for _, selection := range indexedSelections {
		for _, definition := range selection.selected {
			result = append(result, definition)
		}
	}
	sort.Slice(result, func(i, j int) bool { return definitionLess(result[i], result[j]) })
	return result, nil
}
