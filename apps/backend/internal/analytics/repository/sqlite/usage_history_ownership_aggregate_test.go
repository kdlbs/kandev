package sqlite

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageOwnershipAggregateAccumulatesExactCostBeforeRounding(t *testing.T) {
	runUsageOwnershipAggregateAccumulatesExactCostBeforeRounding(t, false)
}

func TestUsageOwnershipPostgresAggregateAccumulatesExactCostBeforeRounding(t *testing.T) {
	runUsageOwnershipAggregateAccumulatesExactCostBeforeRounding(t, true)
}

func TestUsageOwnershipAggregateSelectsOneTranscriptTokenSource(t *testing.T) {
	runUsageOwnershipAggregateSelectsOneTranscriptTokenSource(t, false)
}

func TestUsageOwnershipPostgresAggregateSelectsOneTranscriptTokenSource(t *testing.T) {
	runUsageOwnershipAggregateSelectsOneTranscriptTokenSource(t, true)
}

func runUsageOwnershipAggregateSelectsOneTranscriptTokenSource(t *testing.T, postgres bool) {
	t.Helper()
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	transcript := uuid.NewString()
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(transcript)))

	at := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	tx, err := repo.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	require.NoError(t, repo.RetainNativeUsageTx(ctx, tx, usagehistory.NativeUsage{
		UsageEventID: "native-overlap", TaskID: "task-1", SessionID: "session-1",
		ProviderThreadID: transcript, ProviderResponseID: "recorded-response",
		Model: "fixture-model", Provider: "fixture-provider", UsageCompleteness: "complete",
		InputTokens: 150, TotalTokens: 150, OccurredAt: at, CollectedAt: at,
	}))
	require.NoError(t, tx.Commit())
	assertOwnershipReportInputTokens(t, preparedOwnershipTestReport(t, repo, ctx, "model"), 150)

	const collector = "kandev-session-cost"
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, collector)
	target := ownershipTargetsByTranscript(t, snapshot.Targets)[transcript]
	claims := ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{
		{key: "recorded-response", ordinal: 0, tokens: 150, timezone: "Europe/Lisbon"},
	})
	claims[0].Cost = &pluginsdk.UsageOwnershipCostV1{Source: pluginsdk.UsageOwnershipCostUnknownV1}
	generation := beginOwnershipTestGenerationForCollector(t, repo, ctx, collector, snapshot, uuid.NewString(), []ownershipTestSource{{
		target: target, rank: 0, fingerprint: "aggregate-native-overlap", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
		dailyCoverage: ownershipTestDayRange("2026-01-02", "2026-01-02", "Europe/Lisbon"), claims: claims,
	}})
	sealOwnershipTestGenerationForCollector(t, repo, ctx, collector, generation)
	receipt, err := repo.PublishUsageOwnershipGeneration(ctx, collector, generation.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)

	for _, group := range []string{"model", "session", "task", "day"} {
		assertOwnershipReportInputTokens(t, preparedOwnershipTestReport(t, repo, ctx, group), 150)
	}
}

func TestUsageOwnershipAggregateCostUsesSourceOrder(t *testing.T) {
	amount := int64(0)
	aggregate := ownershipUsageAggregate{
		CostAmountPresent: true,
		Observation: pluginsdk.UsageObservationV1{
			Cost: &pluginsdk.UsageCostV1{Amount: &amount, Currency: stringPointer("USD")},
		},
		CostContributions: []ownershipCostContribution{
			{Rank: 0, Ordinal: 2, Identity: "second-small", ExactUSD: 0.00006},
			{Rank: 0, Ordinal: 1, Identity: "first-small", ExactUSD: 0.00006},
			{Rank: 0, Ordinal: 0, Identity: "large", ExactUSD: 1_000_000_000_000},
		},
	}

	require.NoError(t, finalizeOwnershipAggregateCost(&aggregate))
	require.EqualValues(t, 10_000_000_000_000_000, *aggregate.Observation.Cost.Amount,
		"exact contributions are accumulated in source ordinal order before rounding")
}

func TestUsageOwnershipAggregateMissingCostKeepsUnknownBasis(t *testing.T) {
	claims := ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{
		{key: "missing-estimate", ordinal: 1, tokens: 1},
		{key: "known-zero", ordinal: 2, tokens: 1, usd: 0},
	})
	claims[0].Cost.ExactUSD = nil
	claims[0].Cost.PriceCoverageComplete = false

	groups := make(map[string]*ownershipUsageAggregate)
	for index, claim := range claims {
		winner := ownershipPublishWinner{
			IdentityKey:   fmt.Sprintf("winner-%d", index),
			SourceHandle:  "source-handle",
			BindingID:     "binding",
			Semantics:     ownershipReaderSemantics,
			SourceOrdinal: int64(claim.SourceOrdinal),
			KeyPresent:    1,
			KeyDigest:     string(claim.KeyDigest),
			DailyCoverage: "[]",
		}
		require.NoError(t, addOwnershipWinnerToAggregate(groups, winner, claim, fmt.Sprintf("item-%d", index)))
	}

	var foundMissing, foundKnownZero bool
	for _, aggregate := range groups {
		require.NotNil(t, aggregate.Observation.Cost)
		if !aggregate.CostAmountPresent {
			foundMissing = true
			require.Equal(t, pluginsdk.UsageCostBasisUnknown, aggregate.Observation.Cost.Basis)
			require.Nil(t, aggregate.Observation.Cost.PricingProvenance)
			continue
		}
		foundKnownZero = true
		require.Equal(t, pluginsdk.UsageCostBasisEstimated, aggregate.Observation.Cost.Basis)
		require.Equal(t, "fixture-price-v1", *aggregate.Observation.Cost.PricingProvenance)
		require.NoError(t, finalizeOwnershipAggregateCost(aggregate))
		require.NotNil(t, aggregate.Observation.Cost.Amount)
		require.Zero(t, *aggregate.Observation.Cost.Amount)
	}
	require.True(t, foundMissing)
	require.True(t, foundKnownZero)
}

func runUsageOwnershipAggregateAccumulatesExactCostBeforeRounding(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	transcript := uuid.NewString()
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(transcript)))
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	target := ownershipTargetsByTranscript(t, snapshot.Targets)[transcript]

	inputs := make([]ownershipClaimInput, 101)
	for ordinal := range inputs[:100] {
		inputs[ordinal] = ownershipClaimInput{
			key: fmt.Sprintf("fractional-cost-%03d", ordinal), ordinal: uint64(ordinal), tokens: 1, usd: 0.000006,
		}
	}
	inputs[100] = ownershipClaimInput{key: "positive-cost", ordinal: 100, tokens: 1, usd: 0.00325}
	claims := ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), inputs)
	oneClaimCost, err := ownershipClaimCost(claims[0].Cost)
	require.NoError(t, err)
	require.NotNil(t, oneClaimCost.Amount)
	require.Zero(t, *oneClaimCost.Amount, "each contribution rounds to zero on its own")

	knownZero := ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{
		{key: "known-zero", ordinal: 101, tokens: 1, usd: 0},
	})[0]
	serviceTier := "known-zero"
	knownZero.ServiceTier = &serviceTier
	claims = append(claims, knownZero)
	unknownCost := ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{
		{key: "unknown-cost", ordinal: 102, tokens: 1, usd: 0},
	})[0]
	unknownCost.Cost.ExactUSD = nil
	unknownCost.Cost.PriceCoverageComplete = false
	claims = append(claims, unknownCost)

	generation := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{{
		target: target, rank: 0, fingerprint: "aggregate-cost-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, claims: claims,
	}})
	sealOwnershipTestGeneration(t, repo, ctx, generation)
	_, err = requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
	require.NoError(t, err)
	assertOwnershipReportInputTokens(t, preparedOwnershipTestReport(t, repo, ctx, "model"), 103)

	var outputCount, itemCount, roundedGroupCount, zeroGroupCount, unknownGroupCount int64
	var unknownCostBasis string
	scope, source := usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector
	require.NoError(t, repo.db.GetContext(ctx, &outputCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_outputs WHERE scope_id=? AND collector=?`), scope, source))
	require.NoError(t, repo.db.GetContext(ctx, &itemCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_observation_items WHERE scope_id=? AND source=? AND retired=0`), scope, source))
	require.NoError(t, repo.db.GetContext(ctx, &roundedGroupCount, repo.db.Rebind(`SELECT COUNT(*) FROM session_usage_measurements WHERE scope_id=? AND source=? AND cost_subcents=39`), scope, source))
	require.NoError(t, repo.db.GetContext(ctx, &zeroGroupCount, repo.db.Rebind(`SELECT COUNT(*) FROM session_usage_measurements WHERE scope_id=? AND source=? AND cost_subcents=0`), scope, source))
	require.NoError(t, repo.db.GetContext(ctx, &unknownGroupCount, repo.db.Rebind(`SELECT COUNT(*) FROM session_usage_measurements WHERE scope_id=? AND source=? AND cost_subcents IS NULL`), scope, source))
	require.NoError(t, repo.db.GetContext(ctx, &unknownCostBasis, repo.db.Rebind(`SELECT cost_basis FROM session_usage_measurements WHERE scope_id=? AND source=? AND cost_subcents IS NULL LIMIT 1`), scope, source))
	require.EqualValues(t, 3, outputCount)
	require.EqualValues(t, 3, itemCount)
	require.EqualValues(t, 1, roundedGroupCount, "fractional costs accumulate before one fixed-point rounding")
	require.EqualValues(t, 1, zeroGroupCount, "known zero remains a present amount")
	require.EqualValues(t, 1, unknownGroupCount, "unknown cost remains absent")
	require.Equal(t, models.UsageCostBasisUnknown, unknownCostBasis, "an unpriced estimated contribution remains unknown")
}

func assertOwnershipReportInputTokens(t *testing.T, report *models.TokenUsageReport, expected int64) {
	t.Helper()
	require.NotNil(t, report.Totals.InputTokens)
	require.EqualValues(t, expected, *report.Totals.InputTokens)
}
