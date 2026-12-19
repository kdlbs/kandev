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

// PreservesAccountingEvidence reports whether two JSON documents carry the
// same protected accounting fields. It compares structured paths with exact
// JSON values (numbers stay lossless), so removing, adding, or rewriting any
// accounting field is rejected. Differences outside protected accounting
// fields, including the payload_retention marker, are allowed.
func PreservesAccountingEvidence(before, after []byte) bool {
	beforeFields, ok := accountingFields(before)
	if !ok {
		return false
	}
	afterFields, ok := accountingFields(after)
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
	collectAccountingFieldsWith(value, "$", fields, accountingEvidenceKey)
	return len(fields) > 0
}

func accountingFields(raw []byte) (map[string]string, bool) {
	value, ok := decodeLosslessJSON(raw)
	if !ok {
		return nil, false
	}
	fields := map[string]string{}
	collectAccountingFields(value, "$", fields)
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

func collectAccountingFields(value any, path string, fields map[string]string) {
	collectAccountingFieldsWith(value, path, fields, protectedAccountingKey)
}

func collectAccountingFieldsWith(value any, path string, fields map[string]string, protected func(string) bool) {
	switch node := value.(type) {
	case map[string]any:
		for key, child := range node {
			childPath := path + "." + key
			if path == "$" && key == payloadRetentionPath {
				continue
			}
			if protected(key) {
				fields[childPath] = canonicalJSON(child)
				continue
			}
			collectAccountingFieldsWith(child, childPath, fields, protected)
		}
	case []any:
		for index, child := range node {
			collectAccountingFieldsWith(child, path+"["+jsonNumber(index)+"]", fields, protected)
		}
	}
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
}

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
	var tokens []string
	var current strings.Builder
	flush := func() {
		if current.Len() == 0 {
			return
		}
		tokens = append(tokens, strings.ToLower(current.String()))
		current.Reset()
	}
	runes := []rune(key)
	for index, r := range runes {
		switch {
		case r == '_' || r == '-' || r == ' ' || r == '.' || r == '/':
			flush()
		case r >= 'A' && r <= 'Z':
			if index > 0 && runes[index-1] >= 'a' && runes[index-1] <= 'z' {
				flush()
			}
			current.WriteRune(r)
		default:
			current.WriteRune(r)
		}
	}
	flush()
	return tokens
}
