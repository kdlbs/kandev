package sqlite

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageReportTotalsExposeKnownCostSubtotalWithUnknownCost(t *testing.T) {
	for _, unknownCurrency := range []string{"USD", ""} {
		t.Run("unknown_currency_"+unknownCurrency, func(t *testing.T) {
			database := createUsageTestDB(t)
			seedUsageFixtures(t, database)
			repo, err := NewWithDB(database, database)
			require.NoError(t, err)

			observed := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
			known := usageFixtureMeasurement(observed)
			known.Source = "plugin:priced"
			known.SourceRecordID = "priced-record"
			known.UsageIdentity = "lifetime:priced"
			known.PayloadDigest = "priced-digest"
			known.CostSubcents = models.Int64(28798)
			known.Currency = "USD"
			known.CostBasis = models.UsageCostBasisReported
			known.CostCoverage = models.UsageCoverageComplete

			unknown := known
			unknown.Source = "plugin:unpriced"
			unknown.SourceRecordID = "unpriced-record"
			unknown.UsageIdentity = "lifetime:unpriced"
			unknown.PayloadDigest = "unpriced-digest"
			unknown.CostSubcents = nil
			unknown.Currency = unknownCurrency
			unknown.CostBasis = models.UsageCostBasisUnknown
			unknown.CostCoverage = models.UsageCoverageMissing
			_, err = repo.upsertSessionUsageFixture(context.Background(), []models.SessionUsageMeasurement{known, unknown})
			require.NoError(t, err)

			report, err := preparedUsageReport(t, repo, context.Background(), models.SessionUsageFilter{WorkspaceID: "ws-1", GroupBy: "model"})
			require.NoError(t, err)
			require.Equal(t, models.UsageCoveragePartial, report.Totals.CostCoverage)
			require.Equal(t, models.Int64(28798), report.Totals.CostSubcents)
			require.Nil(t, report.Totals.EffectiveCostPerMillion)
		})
	}
}

func TestUsageOwnershipReportTotalsExposeKnownCostSubtotalWithUnknownCost(t *testing.T) {
	runUsageOwnershipReportTotalsExposeKnownCostSubtotalWithUnknownCost(t, false)
}

func TestUsageOwnershipPostgresReportTotalsExposeKnownCostSubtotalWithUnknownCost(t *testing.T) {
	runUsageOwnershipReportTotalsExposeKnownCostSubtotalWithUnknownCost(t, true)
}

func runUsageOwnershipReportTotalsExposeKnownCostSubtotalWithUnknownCost(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	const transcript = "99999999-9999-4999-8999-999999999999"
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(transcript)))
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	targets := ownershipTargetsByTranscript(t, snapshot.Targets)
	claims := ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{
		{key: "priced", ordinal: 0, tokens: 100, usd: 2.8798},
		{key: "unpriced", ordinal: 1, tokens: 50, usd: 0},
	})
	claims[1].Cost.ExactUSD = nil
	claims[1].Cost.PriceCoverageComplete = false
	generation := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{{
		target: targets[transcript], rank: 0, fingerprint: "partial-cost-report-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
		dailyCoverage: ownershipTestDayRange("2026-01-02", "2026-01-02", "UTC"), claims: claims,
	}})
	sealOwnershipTestGeneration(t, repo, ctx, generation)
	_, err := requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
	require.NoError(t, err)

	report := preparedOwnershipTestReport(t, repo, ctx, "model")
	require.Equal(t, "USD", report.Totals.Currency)
	require.Equal(t, models.UsageCostBasisMixed, report.Totals.CostBasis)
	require.Equal(t, models.UsageCoveragePartial, report.Totals.CostCoverage)
	require.Equal(t, models.Int64(28798), report.Totals.CostSubcents)
	require.Nil(t, report.Totals.EffectiveCostPerMillion)
	start := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 1)
	for _, grouping := range []struct {
		name     string
		groupBy  string
		timezone string
	}{{name: "day", groupBy: "day", timezone: "UTC"}, {name: "month_summary", groupBy: "month", timezone: "Europe/Lisbon"}} {
		t.Run(grouping.name, func(t *testing.T) {
			dated, err := repo.ListSessionUsage(ctx, models.SessionUsageFilter{
				WorkspaceID: "ws-1", GroupBy: grouping.groupBy,
				Timezone: grouping.timezone, Start: &start, End: &end, Limit: 100,
			})
			require.NoError(t, err)
			require.Equal(t, "USD", dated.Totals.Currency)
			require.Equal(t, models.UsageCostBasisMixed, dated.Totals.CostBasis)
			require.Equal(t, models.UsageCoveragePartial, dated.Totals.CostCoverage)
			require.Equal(t, models.Int64(28798), dated.Totals.CostSubcents)
			require.Nil(t, dated.Totals.EffectiveCostPerMillion)
		})
	}
}
