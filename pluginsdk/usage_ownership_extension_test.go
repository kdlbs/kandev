package pluginsdk

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUsageOwnershipOccurrenceTimesValidationAndRoundTrip(t *testing.T) {
	first, last := "2026-01-02T10:00:00Z", "2026-01-02T10:05:00Z"
	day, timezone := "2026-01-02", "UTC"
	claim := UsageOwnershipClaimV1{
		SourceOrdinal: 1, MessageCount: 2, KeyPresent: false, ModelGroup: "m", RawModelID: "m",
		ModelProvider: "p", Client: "codex", SourceDay: &day, SourceTimezone: timezone,
		Tokens: &UsageTokenAmountsV1{}, Cost: &UsageOwnershipCostV1{Source: UsageOwnershipCostUnknownV1},
		FirstOccurrenceAt: &first, LastOccurrenceAt: &last,
	}
	require.NoError(t, claim.validate())
	require.Equal(t, claim, usageOwnershipClaimV1FromProto(claim.toProto()))
	onlyFirst := claim
	onlyFirst.LastOccurrenceAt = nil
	require.Error(t, onlyFirst.validate())
	reversed := claim
	reversed.FirstOccurrenceAt, reversed.LastOccurrenceAt = &last, &first
	require.Error(t, reversed.validate())
	bad := claim
	bad.FirstOccurrenceAt = stringPointer("not-a-time")
	require.Error(t, bad.validate())
}

func TestUsageOwnershipCapabilitiesAndDeltaRequestRoundTrip(t *testing.T) {
	request := UsageOwnershipGenerationBeginRequestV1{
		RequestID: "00000000-0000-4000-8000-000000000001", WorkspaceID: "ws", TargetSnapshotID: "snapshot",
		TargetSnapshotUpperBound: 7, DeltaGeneration: true,
	}
	require.Equal(t, request, usageOwnershipGenerationBeginRequestV1FromProto(request.toProto()))
	require.True(t, request.toProto().GetDeltaGeneration())
	caps := UsageOwnershipCapabilitiesV1{DeltaGenerations: true, ClaimOccurrenceTimes: true}
	require.Equal(t, caps, usageOwnershipCapabilitiesV1FromProto(caps.toProto()))
}

func TestAgentReportedUsageRoundTripOnTargetAndLiveSource(t *testing.T) {
	reported := &UsageAgentReportedUsageV1{
		Reported:     true,
		Tokens:       &UsageTokenAmountsV1{InputTokens: int64Pointer(10), OutputTokens: int64Pointer(2), TotalTokens: int64Pointer(12)},
		CostSubcents: 42, Currency: "USD",
	}
	target := UsageCollectionTargetV1{SubjectBinding: "binding", AgentReportedUsage: reported}
	require.Equal(t, target.AgentReportedUsage, usageCollectionTargetV1FromProto(target.toProto()).AgentReportedUsage)
	live := LiveUsageSource{Status: LiveUsageSourceEligible, TranscriptID: "local", AgentReportedUsage: reported}
	require.Equal(t, live.AgentReportedUsage, liveUsageSourceFromProto(live.toProto()).AgentReportedUsage)
	require.Nil(t, (*UsageAgentReportedUsageV1)(nil).toProto())
}
