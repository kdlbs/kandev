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
