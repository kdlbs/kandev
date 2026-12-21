package sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/analytics/models"
	"github.com/kdlbs/kandev/pluginsdk"
)

func TestLiveUsageSourceSelection(t *testing.T) {
	repo, api := historyRetainedContractFixture(t)
	ctx := context.Background()
	page, err := api.ListUsageCollectionTargets(ctx, "collector-a", pluginsdk.UsageCollectionTargetQueryV1{WorkspaceID: "ws-1", Limit: 10})
	require.NoError(t, err)
	require.NotEmpty(t, page.Targets, "fixture must issue one retained subject binding")
	binding := page.Targets[0].SubjectBinding

	shared := contractObservation(t, binding, "live-shared", 1, "gpt-5", 100)
	shared.WorkIdentity = &pluginsdk.UsageWorkIdentityV1{Scheme: "provider_event", ID: "live-shared-event"}
	shared.Cost = &pluginsdk.UsageCostV1{Amount: models.Int64(40), Currency: stringPtr("USD"), Basis: pluginsdk.UsageCostBasisReported}
	shared.Quality.CostCoverageComplete = true
	sealContractObservation(t, &shared)
	require.Equal(t, "accepted", reportContractObservation(t, api, "collector-a", shared).Status)

	// Replaying the unchanged payload is an explicit no-op.
	require.Equal(t, "unchanged", reportContractObservation(t, api, "collector-a", shared).Status)

	// A known partial cost stays partial instead of becoming fabricated full cost.
	partial := contractObservation(t, binding, "live-partial", 1, "gpt-5", 20)
	partial.WorkIdentity = &pluginsdk.UsageWorkIdentityV1{Scheme: "provider_event", ID: "live-partial-event"}
	partial.Cost = &pluginsdk.UsageCostV1{Amount: models.Int64(5), Currency: stringPtr("USD"), Basis: pluginsdk.UsageCostBasisReported}
	partial.Quality.CostCoverageComplete = false
	sealContractObservation(t, &partial)
	require.Equal(t, "accepted", reportContractObservation(t, api, "collector-a", partial).Status)

	finishFixtureRetention(t, repo)
	completeFixtureProjection(t, repo)
	rows, err := repo.ListCanonicalSessionUsageMeasurements(ctx, models.SessionUsageFilter{WorkspaceID: "ws-1", SessionIDs: []string{"session-1"}})
	require.NoError(t, err)
	var totalTokens, totalCost int64
	partialCostSeen := false
	for _, row := range rows {
		require.NotEqual(t, usageSourceNative, row.Source, "imported plugin evidence must not fabricate native rows")
		require.Equal(t, "plugin:collector-a", row.Source)
		if row.TotalTokens != nil {
			totalTokens += *row.TotalTokens
		}
		if row.CostSubcents != nil {
			totalCost += *row.CostSubcents
		}
		if row.CostCoverage == usageCoveragePartial {
			partialCostSeen = true
		}
	}
	require.EqualValues(t, 120, totalTokens)
	require.EqualValues(t, 45, totalCost)
	require.True(t, partialCostSeen, "known partial cost coverage must survive source selection")

	// Optional history toggle does not change the selected source or fabricate rows.
	repo.SetUsageHistoryEnabled(false)
	withHistoryOff, err := repo.ListCanonicalSessionUsageMeasurements(ctx, models.SessionUsageFilter{WorkspaceID: "ws-1", SessionIDs: []string{"session-1"}})
	require.NoError(t, err)
	var offTokens int64
	for _, row := range withHistoryOff {
		if row.TotalTokens != nil {
			offTokens += *row.TotalTokens
		}
	}
	require.EqualValues(t, 120, offTokens)
	repo.SetUsageHistoryEnabled(true)

	// Only the changed source item is refreshed; unchanged items stay single.
	shared.Tokens.InputTokens, shared.Tokens.TotalTokens = models.Int64(140), models.Int64(140)
	shared.Cost = &pluginsdk.UsageCostV1{Amount: models.Int64(60), Currency: stringPtr("USD"), Basis: pluginsdk.UsageCostBasisReported}
	shared.Revision = 2
	sealContractObservation(t, &shared)
	changed := reportContractObservation(t, api, "collector-a", shared)
	require.Equal(t, "accepted", changed.Status)
	require.Equal(t, "unchanged", reportContractObservation(t, api, "collector-a", partial).Status)
	finishFixtureRetention(t, repo)
	completeFixtureProjection(t, repo)
	refreshed, err := repo.ListCanonicalSessionUsageMeasurements(ctx, models.SessionUsageFilter{WorkspaceID: "ws-1", SessionIDs: []string{"session-1"}})
	require.NoError(t, err)
	var refreshedTokens, refreshedCost int64
	for _, row := range refreshed {
		if row.TotalTokens != nil {
			refreshedTokens += *row.TotalTokens
		}
		if row.CostSubcents != nil {
			refreshedCost += *row.CostSubcents
		}
	}
	require.EqualValues(t, 160, refreshedTokens, "only changed item refreshes 100 -> 140, unchanged 20 stays single")
	require.EqualValues(t, 65, refreshedCost)

	// An erasure fence keeps the retained projection fenced for future live source resolution.
	var fenced int
	_, err = repo.db.Exec(`INSERT INTO usage_scope_fences (fence_kind, fence_id, state, generation, updated_at)
		VALUES ('workspace', 'ws-1', 'erasing', 1, ?)
		ON CONFLICT(fence_kind, fence_id) DO UPDATE SET state='erasing', generation=usage_scope_fences.generation+1, updated_at=excluded.updated_at`,
		"2026-01-02T00:00:00Z")
	require.NoError(t, err)
	require.NoError(t, repo.db.Get(&fenced, `SELECT COUNT(*) FROM usage_scope_fences WHERE fence_kind='workspace' AND fence_id='ws-1' AND state='erasing'`))
	require.Equal(t, 1, fenced)
}
