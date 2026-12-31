package models

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAccountingGuardTreatsAttributableUsageAsCapability(t *testing.T) {
	flag := []byte(`{"capabilities":{"attributable_usage":true}}`)
	nested := []byte(`{"capabilities":{"attributable_usage":{"input_tokens":5}}}`)
	removed := []byte(`{"capabilities":{}}`)

	require.False(t, IsAccountingEvidenceKey("attributable_usage"))
	require.False(t, IsAccountingEvidenceKey(" Attributable_Usage "))
	require.False(t, HasAccountingEvidence(flag))
	require.True(t, HasAccountingEvidence(nested), "usage nested under the flag is still evidence")

	require.True(t, PreservesAccountingUsageEvidence(flag, removed))
	require.False(t, PreservesAccountingUsageEvidence(nested, removed))
	require.False(t, PreservesAccountingEvidence(flag, removed), "the strict guard keeps every matching key")
}

func TestToolPayloadAccountingGuardScopesGitHubOutputAttribution(t *testing.T) {
	before := []byte(`{
		"created_at": "root-time",
		"normalized": {"generic": {"output": {
			"created_at": "item-time",
			"items": [{"created_at": "nested-time", "number": 1}]
		}}}
	}`)
	after := []byte(`{"created_at": "root-time", "normalized": {"generic": {}}}`)
	require.False(t, preservesToolPayloadAccountingEvidence(before, after, false))
	require.True(t, preservesToolPayloadAccountingEvidence(before, after, true))

	withoutRootTime := []byte(`{"normalized": {"generic": {}}}`)
	require.False(t, preservesToolPayloadAccountingEvidence(before, withoutRootTime, true),
		"attribution outside the GitHub output keeps the strict guard")

	for _, field := range []string{
		`"usage": {"input_tokens": 5}`,
		`"token_usage": {"total_tokens": 5}`,
		`"cost_subcents": 4`,
		`"model": "m"`,
		`"provider": "p"`,
	} {
		withEvidence := []byte(`{"normalized": {"generic": {"output": {"created_at": "item-time", ` + field + `}}}}`)
		empty := []byte(`{"normalized": {"generic": {}}}`)
		require.False(t, preservesToolPayloadAccountingEvidence(withEvidence, empty, true), field)
	}
}

func TestToolPayloadAccountingGuardInspectsJSONTextInGitHubOutput(t *testing.T) {
	empty := []byte(`{"normalized": {"generic": {}}}`)
	outputString := []byte(`{"normalized": {"generic": {"output": "{\"token_usage\":{\"total_tokens\":9}}"}}}`)
	require.True(t, preservesToolPayloadAccountingEvidence(outputString, empty, false),
		"the guard outside recognized GitHub output does not inspect strings")
	require.False(t, preservesToolPayloadAccountingEvidence(outputString, empty, true))
	envelope := []byte(`{"normalized": {"generic": {"output": {"content": [{"type": "text", "text": "{\"created_at\":\"2026-12-01T00:00:00Z\"}"}]}}}}`)
	require.True(t, preservesToolPayloadAccountingEvidence(envelope, empty, true))
	prose := []byte(`{"normalized": {"generic": {"output": "token_usage is described here"}}}`)
	require.True(t, preservesToolPayloadAccountingEvidence(prose, empty, true))
	nested := []byte(`{"normalized": {"generic": {"output": "{\"payload\":\"{\\\"token_usage\\\":{\\\"total_tokens\\\":9}}\"}"}}}`)
	require.False(t, preservesToolPayloadAccountingEvidence(nested, empty, true))
}
