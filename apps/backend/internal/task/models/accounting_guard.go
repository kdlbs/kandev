package models

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

// PayloadReasonProtectedUsage is the shared skip reason for payloads that
// carry recorded accounting evidence the reducer may not remove. Callers
// aggregate the reason without exposing payload content.
const PayloadReasonProtectedUsage = "protected_usage"

const payloadRetentionPath = "payload_retention"

type accountingScope uint8

const (
	accountingScopeRoot accountingScope = iota
	accountingScopeNormalized
	accountingScopeGeneric
	accountingScopeGitHubOutput
	accountingScopeOther
)

type accountingKeyFilter func(accountingScope, string) bool

type accountingFieldRules struct {
	protected   accountingKeyFilter
	inspectJSON bool
}

// PreservesAccountingEvidence reports whether two JSON documents carry the
// same protected accounting fields. It compares structured paths with exact
// JSON values (numbers stay lossless), so removing, adding, or rewriting any
// accounting field is rejected. Differences outside protected accounting
// fields, including the payload_retention marker, are allowed.
func PreservesAccountingEvidence(before, after []byte) bool {
	return preservesAccountingFields(before, after, accountingFieldRules{protected: strictAccountingKey})
}

// PreservesAccountingUsageEvidence compares only fields that carry actual
// accounting evidence, ignoring attribution-only metadata such as task_id
// and session_id. Cleanup snapshots may remove attribution without dropping
// usage evidence.
func PreservesAccountingUsageEvidence(before, after []byte) bool {
	return preservesAccountingFields(before, after, accountingFieldRules{protected: usageAccountingKey})
}

// PreservesUsageEvidence is the compatibility name for cleanup snapshot
// retention, which protects usage evidence but may drop attribution keys.
func PreservesUsageEvidence(before, after []byte) bool {
	return PreservesAccountingUsageEvidence(before, after)
}

func preservesToolPayloadAccountingEvidence(before, after []byte, githubOutput bool) bool {
	return preservesAccountingFields(before, after, accountingFieldRules{
		protected: toolPayloadAccountingKey(githubOutput), inspectJSON: githubOutput,
	})
}

func strictAccountingKey(_ accountingScope, key string) bool {
	return protectedAccountingKey(key)
}

func usageAccountingKey(_ accountingScope, key string) bool {
	return accountingEvidenceKey(key)
}

func toolPayloadAccountingKey(githubOutput bool) accountingKeyFilter {
	return func(scope accountingScope, key string) bool {
		if githubOutput && scope == accountingScopeGitHubOutput {
			return accountingEvidenceKey(key)
		}
		return protectedAccountingKey(key)
	}
}

func preservesAccountingFields(before, after []byte, rules accountingFieldRules) bool {
	beforeFields, ok := accountingFieldsWith(before, rules)
	if !ok {
		return false
	}
	afterFields, ok := accountingFieldsWith(after, rules)
	if !ok {
		return false
	}
	if len(beforeFields) != len(afterFields) {
		return false
	}
	for path, value := range beforeFields {
		other, exists := afterFields[path]
		if !exists || other != value {
			return false
		}
	}
	return true
}

// HasAccountingEvidence reports whether a structured JSON document carries
// any protected accounting field. It never inspects prose strings, and it
// ignores attribution-only keys such as session_id because every delivery
// event carries those without recording usage.
func HasAccountingEvidence(raw []byte) bool {
	value, ok := decodeLosslessJSON(raw)
	if !ok {
		return false
	}
	fields := map[string]string{}
	collectAccountingFieldsWith(value, "$", accountingScopeRoot, fields, accountingFieldRules{protected: usageAccountingKey})
	return len(fields) > 0
}

func accountingFieldsWith(raw []byte, rules accountingFieldRules) (map[string]string, bool) {
	value, ok := decodeLosslessJSON(raw)
	if !ok {
		return nil, false
	}
	fields := map[string]string{}
	collectAccountingFieldsWith(value, "$", accountingScopeRoot, fields, rules)
	return fields, true
}

func decodeLosslessJSON(raw []byte) (any, bool) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, false
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, false
	}
	return value, true
}

func collectAccountingFieldsWith(
	value any, path string, scope accountingScope, fields map[string]string,
	rules accountingFieldRules,
) {
	switch node := value.(type) {
	case map[string]any:
		for key, child := range node {
			childPath := path + "." + key
			if path == "$" && key == payloadRetentionPath {
				continue
			}
			if rules.protected(scope, key) {
				fields[childPath] = canonicalJSON(child)
				continue
			}
			collectAccountingFieldsWith(child, childPath, nextAccountingScope(scope, key), fields, rules)
		}
	case []any:
		for index, child := range node {
			collectAccountingFieldsWith(child, path+"["+jsonNumber(index)+"]", scope, fields, rules)
		}
	case string:
		collectAccountingJSONString(node, path, scope, fields, rules)
	}
}

func collectAccountingJSONString(
	text, path string, scope accountingScope, fields map[string]string, rules accountingFieldRules,
) {
	if !rules.inspectJSON || scope != accountingScopeGitHubOutput {
		return
	}
	value, ok := decodeLosslessJSON([]byte(text))
	if !ok {
		return
	}
	switch value.(type) {
	case map[string]any, []any:
		collectAccountingFieldsWith(value, path+"[\"json\"]", accountingScopeGitHubOutput, fields, rules)
	}
}

func nextAccountingScope(scope accountingScope, key string) accountingScope {
	switch scope {
	case accountingScopeRoot:
		switch key {
		case "normalized":
			return accountingScopeNormalized
		case "result":
			return accountingScopeGitHubOutput
		default:
			return accountingScopeOther
		}
	case accountingScopeNormalized:
		if key == "generic" {
			return accountingScopeGeneric
		}
	case accountingScopeGeneric:
		if key == "output" {
			return accountingScopeGitHubOutput
		}
	case accountingScopeGitHubOutput:
		return accountingScopeGitHubOutput
	}
	return accountingScopeOther
}

func jsonNumber(value int) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func canonicalJSON(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(encoded)
}

var protectedAccountingKeys = map[string]struct{}{
	"usage":                           {},
	"token_usage":                     {},
	"usage_event":                     {},
	"usage_event_id":                  {},
	"model":                           {},
	"provider":                        {},
	"cost":                            {},
	"cost_subcents":                   {},
	"cost_source":                     {},
	"cost_basis":                      {},
	"cost_coverage":                   {},
	"currency":                        {},
	"estimated":                       {},
	"tokens":                          {},
	"tokens_in":                       {},
	"tokens_out":                      {},
	"tokens_total":                    {},
	"tokens_cached_read":              {},
	"tokens_cached_write":             {},
	"tokens_thought":                  {},
	"input_tokens":                    {},
	"output_tokens":                   {},
	"output_tokens_present":           {},
	"cached_read_tokens":              {},
	"cached_write_tokens":             {},
	"thought_tokens":                  {},
	"total_tokens":                    {},
	"cache_read_tokens":               {},
	"cache_write_tokens":              {},
	"reasoning_tokens":                {},
	"reasoning_output_tokens":         {},
	"reported_total_tokens":           {},
	"reported_cache_write_tokens":     {},
	"provider_reported_cost":          {},
	"provider_reported_cost_subcents": {},
	"provider_reported_cost_present":  {},
	"source_total_tokens":             {},
	"price_suppressed":                {},
	"rate_input_per_million":          {},
	"rate_cached_read_per_million":    {},
	"rate_cached_write_per_million":   {},
	"rate_output_per_million":         {},
	"pricing_catalog_version":         {},
	"contract_version":                {},
	"usage_schema_version":            {},
	"usage_completeness":              {},
	"measurement_source":              {},
	"native_scope":                    {},
	"provider_thread_id":              {},
	"provider_turn_id":                {},
	"provider_response_id":            {},
	"usage_binding_id":                {},
	"task_id":                         {},
	"session_id":                      {},
	"turn_id":                         {},
	"agent_profile_id":                {},
	"agent_type":                      {},
	"occurred_at":                     {},
	"created_at":                      {},
	"collected_at":                    {},
	"token_semantics_version":         {},
	"tokens_in_complete":              {},
	"tokens_out_complete":             {},
	"usage_observation":               {},
	"native_usage":                    {},
	"usage_record":                    {},
	"usage_records":                   {},
	"usage_events":                    {},
	"accounting":                      {},
}

var protectedAccountingTokens = map[string]struct{}{
	"usage":    {},
	"token":    {},
	"tokens":   {},
	"cost":     {},
	"costs":    {},
	"price":    {},
	"pricing":  {},
	"billing":  {},
	"bill":     {},
	"billed":   {},
	"currency": {},
	"rate":     {},
	"rates":    {},
	"quota":    {},
	"quotas":   {},
	"credit":   {},
	"credits":  {},
	"subcent":  {},
	"subcents": {},
	"model":    {},
	"provider": {},
}

var accountingAttributionOnlyKeys = map[string]struct{}{
	"task_id":          {},
	"session_id":       {},
	"turn_id":          {},
	"usage_binding_id": {},
	"agent_profile_id": {},
	"agent_type":       {},
	"occurred_at":      {},
	"created_at":       {},
	"collected_at":     {},
	// A workload capability flag, not recorded usage.
	"attributable_usage": {},
}

// IsAccountingEvidenceKey reports whether a JSON object key names stored
// accounting evidence rather than attribution-only delivery metadata.
func IsAccountingEvidenceKey(key string) bool { return accountingEvidenceKey(key) }

func accountingEvidenceKey(key string) bool {
	if _, attributionOnly := accountingAttributionOnlyKeys[strings.ToLower(strings.TrimSpace(key))]; attributionOnly {
		return false
	}
	return protectedAccountingKey(key)
}

func protectedAccountingKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	if _, ok := protectedAccountingKeys[lower]; ok {
		return true
	}
	for _, token := range accountingKeyTokens(key) {
		if _, ok := protectedAccountingTokens[token]; ok {
			return true
		}
	}
	return false
}

func accountingKeyTokens(key string) []string {
	runes := []rune(key)
	tokens := make([]string, 0, 4)
	start := 0
	for index, r := range runes {
		if strings.ContainsRune("_- ./", r) {
			tokens = appendAccountingToken(tokens, runes, start, index)
			start = index + 1
			continue
		}
		if accountingTokenBoundary(runes, index) {
			tokens = appendAccountingToken(tokens, runes, start, index)
			start = index
		}
	}
	return appendAccountingToken(tokens, runes, start, len(runes))
}

func appendAccountingToken(tokens []string, runes []rune, start, end int) []string {
	if start >= end {
		return tokens
	}
	return append(tokens, strings.ToLower(string(runes[start:end])))
}

func accountingTokenBoundary(runes []rune, index int) bool {
	if index == 0 || runes[index] < 'A' || runes[index] > 'Z' {
		return false
	}
	prev := runes[index-1]
	if prev >= 'a' && prev <= 'z' {
		return true
	}
	if prev < 'A' || prev > 'Z' {
		return false
	}
	return index+1 < len(runes) && runes[index+1] >= 'a' && runes[index+1] <= 'z'
}
