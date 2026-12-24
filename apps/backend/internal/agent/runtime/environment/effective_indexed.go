package environment

import (
	"sort"
	"strconv"
	"strings"
)

const (
	gitConfigKeyPrefix   = "GIT_CONFIG_KEY_"
	gitConfigValuePrefix = "GIT_CONFIG_VALUE_"
)

// EffectiveIndexedDefinitions keeps only indexed Git configuration
// declarations that can contribute to the composed environment. Each source
// block selects one definition per key; when the selected count is known, only
// complete key/value pairs inside that count remain. A secret-backed count is
// unknown before release, so complete pairs stay eligible. Non-indexed
// definitions pass through unchanged.
func EffectiveIndexedDefinitions(definitions []Definition) []Definition {
	ordinary, indexed := splitIndexedDefinitions(definitions)
	if len(indexed) == 0 {
		return definitions
	}
	result := make([]Definition, 0, len(definitions))
	result = append(result, ordinary...)
	result = append(result, effectiveIndexedDefinitions(indexed)...)
	return result
}

func effectiveIndexedDefinitions(indexed []Definition) []Definition {
	result := make([]Definition, 0, len(indexed))
	for _, block := range indexedDefinitionBlocks(indexed) {
		result = append(result, effectiveIndexedBlockDefinitions(block.definitions)...)
	}
	return result
}

func effectiveIndexedBlockDefinitions(definitions []Definition) []Definition {
	selected, _, conflicts := evaluateDefinitions(definitions)
	if len(conflicts) > 0 {
		return definitions
	}
	count, hasCount := selected[gitConfigCountKey]
	if !hasCount {
		return nil
	}
	limit, known := indexedEntryLimit(count)
	result := make([]Definition, 0, len(selected))
	result = append(result, count)
	for key, definition := range selected {
		index, ok := indexedEntryIndex(key)
		if !ok || (known && index >= limit) || !indexedEntryComplete(selected, index) {
			continue
		}
		result = append(result, definition)
	}
	sort.Slice(result, func(i, j int) bool { return definitionLess(result[i], result[j]) })
	return result
}

func indexedEntryLimit(count Definition) (int, bool) {
	if count.IsSecret() {
		return 0, false
	}
	limit, err := strconv.Atoi(count.Literal)
	if err != nil || limit < 0 || limit > 256 {
		return 0, false
	}
	return limit, true
}

func indexedEntryIndex(key string) (int, bool) {
	var suffix string
	switch {
	case strings.HasPrefix(key, gitConfigKeyPrefix):
		suffix = strings.TrimPrefix(key, gitConfigKeyPrefix)
	case strings.HasPrefix(key, gitConfigValuePrefix):
		suffix = strings.TrimPrefix(key, gitConfigValuePrefix)
	default:
		return 0, false
	}
	index, err := strconv.Atoi(suffix)
	if err != nil || index < 0 || strconv.Itoa(index) != suffix {
		return 0, false
	}
	return index, true
}

func indexedEntryComplete(selected map[string]Definition, index int) bool {
	suffix := strconv.Itoa(index)
	keyDefinition, hasKey := selected[gitConfigKeyPrefix+suffix]
	_, hasValue := selected[gitConfigValuePrefix+suffix]
	return hasKey && hasValue && (keyDefinition.IsSecret() || keyDefinition.Literal != "")
}
