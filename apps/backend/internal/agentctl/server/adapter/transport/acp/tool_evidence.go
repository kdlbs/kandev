package acp

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/readselector"
)

func positiveInteger(value any) (int, bool) {
	switch number := value.(type) {
	case int, int8, int16, int32, int64:
		return positiveSignedValue(number)
	case uint, uint8, uint16, uint32, uint64:
		return positiveUnsignedValue(number)
	case float64:
		return positiveIntegralFloat(number)
	case float32:
		return positiveIntegralFloat(float64(number))
	case json.Number:
		parsed, err := strconv.ParseInt(number.String(), 10, 64)
		if err != nil {
			return 0, false
		}
		return positiveSignedInteger(parsed)
	default:
		return 0, false
	}
}

func positiveSignedValue(value any) (int, bool) {
	var number int64
	switch n := value.(type) {
	case int:
		number = int64(n)
	case int8:
		number = int64(n)
	case int16:
		number = int64(n)
	case int32:
		number = int64(n)
	case int64:
		number = n
	}
	return positiveSignedInteger(number)
}

func positiveUnsignedValue(value any) (int, bool) {
	var number uint64
	switch n := value.(type) {
	case uint:
		number = uint64(n)
	case uint8:
		number = uint64(n)
	case uint16:
		number = uint64(n)
	case uint32:
		number = uint64(n)
	case uint64:
		number = n
	}
	return positiveUnsignedInteger(number)
}

func positiveSignedInteger(number int64) (int, bool) {
	if number <= 0 || number > int64(maxIntValue()) {
		return 0, false
	}
	return int(number), true
}

func positiveUnsignedInteger(number uint64) (int, bool) {
	if number == 0 || number > uint64(maxIntValue()) {
		return 0, false
	}
	return int(number), true
}

func maxIntValue() int {
	return int(^uint(0) >> 1)
}

func positiveIntegralFloat(number float64) (int, bool) {
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, false
	}
	if number <= 0 || number != math.Trunc(number) {
		return 0, false
	}
	// Integers at or above 2^53 cannot be offset safely with exact JSON
	// integer arithmetic and are not credible line bounds; reject them as
	// overflow.
	if number >= 1<<53 || number > float64(maxIntValue()) {
		return 0, false
	}
	return int(number), true
}

func nonNegativeIntField(input map[string]any, keys ...string) (int, bool) {
	if input == nil {
		return 0, false
	}
	for _, key := range keys {
		value, exists := input[key]
		if !exists {
			continue
		}
		if number, ok := nonNegativeInteger(value); ok {
			return number, true
		}
	}
	return 0, false
}

func nonNegativeInteger(value any) (int, bool) {
	switch number := value.(type) {
	case int, int8, int16, int32, int64:
		return nonNegativeSignedValue(number)
	case uint, uint8, uint16, uint32, uint64:
		return nonNegativeUnsignedValue(number)
	case float64:
		return nonNegativeIntegralFloat(number)
	case float32:
		return nonNegativeIntegralFloat(float64(number))
	case json.Number:
		parsed, err := strconv.ParseInt(number.String(), 10, 64)
		if err != nil {
			return 0, false
		}
		return nonNegativeInt64(parsed)
	default:
		return 0, false
	}
}

func nonNegativeSignedValue(value any) (int, bool) {
	var number int64
	switch n := value.(type) {
	case int:
		number = int64(n)
	case int8:
		number = int64(n)
	case int16:
		number = int64(n)
	case int32:
		number = int64(n)
	case int64:
		number = n
	}
	return nonNegativeInt64(number)
}

func nonNegativeUnsignedValue(value any) (int, bool) {
	var number uint64
	switch n := value.(type) {
	case uint:
		number = uint64(n)
	case uint8:
		number = uint64(n)
	case uint16:
		number = uint64(n)
	case uint32:
		number = uint64(n)
	case uint64:
		number = n
	}
	if number > uint64(maxIntValue()) {
		return 0, false
	}
	return int(number), true
}

func nonNegativeIntegralFloat(number float64) (int, bool) {
	if math.IsNaN(number) || math.IsInf(number, 0) || number < 0 || number != math.Trunc(number) ||
		number >= 1<<53 || number > float64(maxIntValue()) {
		return 0, false
	}
	return int(number), true
}

func nonNegativeInt64(number int64) (int, bool) {
	if number < 0 || number > int64(maxIntValue()) {
		return 0, false
	}
	return int(number), true
}

func stringField(input map[string]any, keys ...string) (string, bool) {
	if input == nil {
		return "", false
	}
	for _, key := range keys {
		value, exists := input[key]
		if !exists {
			continue
		}
		if text, ok := value.(string); ok {
			return text, true
		}
	}
	return "", false
}

func isMultiFileReadPath(path string) bool {
	return len(readselector.SplitFiles(path)) > 1
}

func applyReadBounds(rf *streams.ReadFilePayload, input map[string]any) {
	applyReadBoundsWithSupplemental(rf, input, nil)
}

func applyReadBoundsWithSupplemental(
	rf *streams.ReadFilePayload, input, supplemental map[string]any,
) {
	if rf == nil || input == nil || isMultiFileReadPath(rf.FilePath) {
		return
	}
	if readBoundsTargetConflict(rf.FilePath, input, supplemental) {
		return
	}
	offset, hasOffset, offsetValid := readBound(input, "offset")
	limit, hasLimit, limitValid := readBound(input, "limit")
	if !hasOffset && !hasLimit {
		return
	}
	if (hasOffset && !offsetValid) || (hasLimit && !limitValid) {
		return
	}
	applyReadRange(rf, offset, hasOffset, limit, hasLimit)
}

func readBoundsTargetConflict(current string, rawInput, supplemental map[string]any) bool {
	if current == "" {
		return false
	}
	for _, input := range []map[string]any{rawInput, supplemental} {
		if input == nil {
			continue
		}
		for _, key := range []string{"Path", "path", "TargetFile", "target_file", "file_path", "filePath"} {
			if incoming, _ := input[key].(string); incoming != "" && !readTargetsMatch(current, incoming) {
				return true
			}
		}
		if incoming := pathFromLocations(input); incoming != "" && !readTargetsMatch(current, incoming) {
			return true
		}
	}
	return false
}

func readTargetsMatch(current, incoming string) bool {
	if current == incoming {
		return true
	}
	currentFiles := readselector.SplitFiles(current)
	incomingFiles := readselector.SplitFiles(incoming)
	return len(currentFiles) == 1 && len(incomingFiles) == 1 &&
		currentFiles[0].Path == incomingFiles[0].Path
}

func applyReadRange(rf *streams.ReadFilePayload, offset int, hasOffset bool, limit int, hasLimit bool) {
	newOffset, newLimit := rf.Offset, rf.Limit
	if hasOffset {
		newOffset = offset
	}
	if hasLimit {
		newLimit = limit
	}
	if newOffset > 0 && newLimit > 0 && !readRangeFits(newOffset, newLimit) {
		return
	}
	if hasOffset {
		rf.Offset = newOffset
	}
	if hasLimit {
		rf.Limit = newLimit
	}
}

func readBound(input map[string]any, key string) (value int, present, valid bool) {
	raw, exists := input[key]
	if !exists {
		return 0, false, false
	}
	parsed, ok := positiveInteger(raw)
	return parsed, true, ok
}

func readRangeFits(offset, limit int) bool {
	if offset <= 0 || limit <= 0 {
		return false
	}
	return offset <= maxIntValue()-limit+1
}

func boundField(input map[string]any, keys ...string) (int, bool) {
	if input == nil {
		return 0, false
	}
	for _, key := range keys {
		value, exists := input[key]
		if !exists {
			continue
		}
		if parsed, ok := positiveInteger(value); ok {
			return parsed, true
		}
		return 0, true
	}
	return 0, false
}

func inclusiveReadRange(start, end int) int {
	if start <= 0 || end <= 0 || end < start {
		return 0
	}
	span := end - start
	if span > maxIntValue()-1 {
		return 0
	}
	return span + 1
}

func applyCodeSearchRawInput(cs *streams.CodeSearchPayload, rawInput map[string]any, path string) {
	if cs == nil || rawInput == nil {
		return
	}
	tool := strings.ToLower(cs.SearchTool())
	pattern := stringFromMap(rawInput, "pattern", "glob", "glob_pattern")
	if pattern != "" {
		cs.SetStructuredPattern(pattern)
	}
	if rawPath := stringFromMap(rawInput, "path", "file_path", "filePath", "Path"); rawPath != "" {
		cs.SetStructuredPath(rawPath)
	} else if path != "" {
		cs.SetStructuredPath(path)
	}
	if tool == toolKindGlob {
		glob := stringFromMap(rawInput, "pattern", "glob", "glob_pattern", "query", "search_term")
		cs.SetStructuredGlob(glob)
		return
	}
	query := stringFromMap(rawInput, "query", "pattern", "search_term", "regex")
	if query != "" {
		cs.SetStructuredQuery(query)
	}
	globFilter := stringFromMap(rawInput, "include", "glob", "glob_pattern")
	if globFilter != "" && globFilter != query {
		cs.SetStructuredGlob(globFilter)
	}
}

// commonKindForToolName maps programmatic file/search tool names when a
// provider leaves the ACP kind absent or generic.
func commonKindForToolName(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "read_file", "read", "view", "readfile", "cat":
		return toolKindRead
	case "write_file", "write", "write_to_file", "writefile", "edit_file", "edit",
		"replace_file_content", "multi_replace_file_content", "create_file", "apply_patch":
		return toolKindEdit
	case "grep", "glob", "search", "grep_search", "search_files", "find_by_name", "text_search":
		return toolKindSearch
	default:
		return ""
	}
}

// searchToolIdentity normalizes programmatic provider tool names that imply a
// discovery glob versus a text search.
func searchToolIdentity(toolName, kind string) string {
	name := strings.ToLower(strings.TrimSpace(toolName))
	switch name {
	case toolKindGlob, toolKindGrep, toolKindSearch, "grep_search", "search_files", "text_search":
		return name
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == toolKindGlob || kind == toolKindGrep || kind == toolKindSearch {
		return kind
	}
	return name
}
