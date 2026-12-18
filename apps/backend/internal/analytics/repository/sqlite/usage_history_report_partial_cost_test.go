package sqlite

import (
	"bytes"
	"context"
	"database/sql"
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

func TestUsageReportTotalsKeepKnownCostAfterSummaryCombinesMissingAmount(t *testing.T) {
	runUsageReportTotalsKeepKnownCostAfterSummaryCombinesMissingAmount(t, false)
}

func TestUsagePostgresReportTotalsKeepKnownCostAfterSummaryCombinesMissingAmount(t *testing.T) {
	runUsageReportTotalsKeepKnownCostAfterSummaryCombinesMissingAmount(t, true)
}

func runUsageReportTotalsKeepKnownCostAfterSummaryCombinesMissingAmount(t *testing.T, postgres bool) {
	var repo *Repository
	ctx := context.Background()
	if postgres {
		repo, _ = currentTargetDatabaseFixture(t, true)
		ctx = usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	} else {
		database := createUsageTestDB(t)
		seedUsageFixtures(t, database)
		var err error
		repo, err = NewWithDB(database, database)
		require.NoError(t, err)
	}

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
	coverageEnd := observed.Add(24 * time.Hour)
	known.CoverageStart, known.CoverageEnd = &observed, &coverageEnd
	known.SourceDate, known.SourceTimezone = observed.Format(time.DateOnly), "UTC"
	known.CoverageKey, known.Coverage = known.SourceDate, models.UsageCoverageComplete
	_, err := repo.upsertSessionUsageFixture(ctx, []models.SessionUsageMeasurement{known})
	require.NoError(t, err)
	end := observed.AddDate(0, 0, 1)
	filter := models.SessionUsageFilter{WorkspaceID: "ws-1", GroupBy: "model", Timezone: "UTC", Start: &observed, End: &end}
	_, err = preparedUsageReport(t, repo, ctx, filter)
	require.NoError(t, err)
	var summary struct {
		Scope      string `db:"scope_id"`
		Generation string `db:"generation"`
		Key        string `db:"summary_key"`
		CostCount  int64  `db:"cost_count"`
	}
	require.NoError(t, repo.db.Get(&summary, repo.db.Rebind(`SELECT scope_id,generation,summary_key,cost_count FROM usage_daily_summaries
		WHERE model=? AND provider=? AND currency='USD' AND usage_date=? AND cost_subcents=28798`), known.Model, known.Provider, known.SourceDate))
	require.Equal(t, int64(1), summary.CostCount)

	tx, err := repo.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, repo.db.Rebind(`INSERT INTO usage_projection_contributions
		(scope_id,generation,build_id,fact_key,work_key,summary_key,coverage_kind,coverage_start,coverage_end,
		metric_kind,actor_id,actor_status,actor_kind,source,model,provider,agent_client,semantics,currency,calendar,usage_date,
		input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,reasoning_tokens,total_tokens,source_total_tokens,turns,
		cost_subcents,rate_tokens,partial,estimated,stale,cost_basis)
		SELECT scope_id,generation,build_id,?,work_key,summary_key,coverage_kind,coverage_start,coverage_end,
		metric_kind,actor_id,actor_status,actor_kind,source,model,provider,agent_client,semantics,currency,calendar,usage_date,
		NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,NULL,1,0,0,'unknown'
		FROM usage_projection_contributions WHERE scope_id=? AND generation=? AND summary_key=? AND metric_kind='cost' AND cost_subcents=28798`),
		uuid.NewString(), summary.Scope, summary.Generation, summary.Key)
	require.NoError(t, err)
	inserted, err := result.RowsAffected()
	require.NoError(t, err)
	require.Equal(t, int64(1), inserted)
	_, err = tx.ExecContext(ctx, repo.db.Rebind(`INSERT INTO usage_projection_summary_queue(scope_id,generation,summary_key) VALUES(?,?,?) ON CONFLICT(scope_id,generation,summary_key) DO NOTHING`), summary.Scope, summary.Generation, summary.Key)
	require.NoError(t, err)
	require.NoError(t, repo.rebuildUsageProjectionSummariesTx(ctx, tx, summary.Scope, summary.Generation))
	require.NoError(t, tx.Commit())

	var rebuilt struct {
		CostCount    int64         `db:"cost_count"`
		CostMissing  int64         `db:"cost_missing"`
		CostSubcents sql.NullInt64 `db:"cost_subcents"`
		Currency     string        `db:"currency"`
	}
	require.NoError(t, repo.db.Get(&rebuilt, repo.db.Rebind(`SELECT cost_count,cost_missing,cost_subcents,currency FROM usage_daily_summaries
		WHERE scope_id=? AND generation=? AND summary_key=?`), summary.Scope, summary.Generation, summary.Key))
	require.Equal(t, int64(2), rebuilt.CostCount)
	require.Equal(t, int64(1), rebuilt.CostMissing)
	require.True(t, rebuilt.CostSubcents.Valid)
	require.Equal(t, int64(28798), rebuilt.CostSubcents.Int64)
	require.Equal(t, "USD", rebuilt.Currency)

	report, err := repo.ListSessionUsage(ctx, filter)
	require.NoError(t, err)
	require.Equal(t, "USD", report.Totals.Currency)
	require.Equal(t, models.UsageCoveragePartial, report.Totals.CostCoverage)
	require.Equal(t, models.Int64(28798), report.Totals.CostSubcents)
	require.Nil(t, report.Totals.EffectiveCostPerMillion)
}

func TestUsageOwnershipReportTotalsExposeKnownCostSubtotalWithUnknownCost(t *testing.T) {
	runUsageOwnershipReportTotalsExposeKnownCostSubtotalWithUnknownCost(t, false)
}

func TestUsageOwnershipPostgresReportTotalsExposeKnownCostSubtotalWithUnknownCost(t *testing.T) {
	runUsageOwnershipReportTotalsExposeKnownCostSubtotalWithUnknownCost(t, true)
}

func TestUsageOwnershipReportTotalsKeepKnownCostWhenRateIsMissing(t *testing.T) {
	runUsageOwnershipReportTotalsExposeKnownCostSubtotalWithUnknownCostCase(t, false, true)
}

func TestUsageOwnershipPostgresReportTotalsKeepKnownCostWhenRateIsMissing(t *testing.T) {
	runUsageOwnershipReportTotalsExposeKnownCostSubtotalWithUnknownCostCase(t, true, true)
}

func runUsageOwnershipReportTotalsExposeKnownCostSubtotalWithUnknownCost(t *testing.T, postgres bool) {
	runUsageOwnershipReportTotalsExposeKnownCostSubtotalWithUnknownCostCase(t, postgres, false)
}

func runUsageOwnershipReportTotalsExposeKnownCostSubtotalWithUnknownCostCase(t *testing.T, postgres, missingRate bool) {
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
	if missingRate {
		claims[0].Tokens.TotalTokens = nil
	}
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
