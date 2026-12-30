package sqlite

import (
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

// One transcript window has an agent report and a transcript estimate. Exactly
// one of them supplies each metric.
func TestUsageHistoryAgentReportedAndTranscriptUsageNeverSum(t *testing.T) {
	const native, plugin = "native", "plugin"
	cases := []struct {
		name                     string
		tokens, cost             int64
		basis                    string
		missingTurn, costOnly    bool
		turnStart                time.Time
		pluginTokens, pluginCost int64
		wantTokens, wantCost     string
		partial                  bool
	}{
		{name: "reported cost beats a larger estimate", tokens: 100, cost: 777, basis: usageCostSourceReported, pluginTokens: 150, pluginCost: 900, wantTokens: native, wantCost: native},
		{name: "unreported turn needs the transcript", tokens: 100, cost: 777, basis: usageCostSourceReported, missingTurn: true, pluginTokens: 150, pluginCost: 900, wantTokens: plugin, wantCost: plugin, partial: true},
		{name: "zero cost is not a report", tokens: 100, basis: usageCostSourceReported, pluginTokens: 100, pluginCost: 900, wantTokens: native, wantCost: plugin},
		{name: "zero tokens and cost fall back", basis: usageCostSourceReported, pluginTokens: 150, pluginCost: 900, wantTokens: plugin, wantCost: plugin},
		{name: "fewer tokens without a reported cost fall back", tokens: 100, cost: 777, basis: usageCostSourceEstimated, pluginTokens: 150, pluginCost: 900, wantTokens: plugin, wantCost: plugin, partial: true},
		{name: "unreported turn that ends inside the window", tokens: 100, cost: 777, basis: usageCostSourceReported, missingTurn: true, turnStart: time.Date(2026, 1, 1, 23, 59, 30, 0, time.UTC), pluginTokens: 150, pluginCost: 900, wantTokens: plugin, wantCost: plugin, partial: true},
		{name: "reported cost beats a cost-only estimate", tokens: 100, cost: 777, basis: usageCostSourceReported, costOnly: true, pluginCost: 900, wantTokens: native, wantCost: native},
		{name: "complete list price keeps one source", tokens: 150, cost: 777, basis: usageCostSourceEstimated, pluginTokens: 150, pluginCost: 900, wantTokens: native, wantCost: native},
	}
	for _, postgres := range []bool{false, true} {
		for _, label := range []string{"Sonnet", "claude-renamed"} {
			for _, tc := range cases {
				t.Run(fmt.Sprintf("postgres=%t/%s/%s", postgres, label, tc.name), func(t *testing.T) {
					repo := segmentContractFixture(t, postgres)
					binding := segmentBinding(t, repo, "session-cost", "session-1")
					retainSegmentNative(t, repo, tc.tokens, func(n *usagehistory.NativeUsage) {
						n.CostPresent, n.CostSubcents, n.CostSource, n.Estimated = true, tc.cost, tc.basis, tc.basis == usageCostSourceEstimated
					})
					if tc.missingTurn {
						at := time.Date(2026, 1, 2, 13, 0, 0, 0, time.UTC)
						if !tc.turnStart.IsZero() {
							at = tc.turnStart
						}
						_, err := repo.db.Exec(repo.db.Rebind(`INSERT INTO task_session_turns
							(id,task_session_id,task_id,started_at,completed_at,created_at,updated_at) VALUES ('unreported','session-1','task-1',?,?,?,?)`), at, at.Add(time.Minute), at, at)
						require.NoError(t, err)
					}
					day := disjointReviewDay(t, binding, "plugin-day", "daily", "2026-01-02", tc.pluginTokens)
					day.ModelID, day.Cost.Amount, day.Cost.Basis = &label, models.Int64(tc.pluginCost), pluginsdk.UsageCostBasisEstimated
					if tc.costOnly {
						day.Tokens = nil
					}
					sealContractObservation(t, &day)
					reportSegmentBatch(t, repo, "session-cost", day)
					finishFixtureRetention(t, repo)
					completeFixtureProjection(t, repo)

					usage, _, err := repo.ReadSelectedSessionUsage(t.Context(), "ws-1", "task-1", "session-1")
					require.NoError(t, err)
					require.NotNil(t, usage)
					amounts := map[string][2]int64{native: {tc.tokens, tc.cost}, plugin: {tc.pluginTokens, tc.pluginCost}}
					require.Equal(t, amounts[tc.wantTokens][0], usage.TokensTotal)
					require.Equal(t, amounts[tc.wantCost][1], usage.CostSubcents)
					require.Equal(t, tc.partial, usage.Display.CostPartial, "only positive evidence that the transcript exceeds stays disclosed")

					tx, err := repo.db.BeginTxx(t.Context(), nil)
					require.NoError(t, err)
					defer func() { _ = tx.Rollback() }()
					var partition models.UsagePartition
					require.NoError(t, tx.QueryRowx(`SELECT scope_id,subject_id,selection_partition FROM session_usage_buckets WHERE source<>'native'
						UNION SELECT scope_id,subject_id,selection_partition FROM session_usage_measurements WHERE source<>'native'`).
						Scan(&partition.ScopeID, &partition.SubjectID, &partition.WorkKey))
					bounded, err := repo.SelectUsagePartitionTx(t.Context(), tx, models.UsageSelectionQuery{Partition: partition, Limit: 100})
					require.NoError(t, err)
					var tokens, cost int64
					for _, fact := range bounded.Facts {
						if !fact.TokenMetricAbsent {
							tokens += selectedUsageAmount(fact.Measurement.TotalTokens)
						}
						if !fact.CostMetricAbsent {
							cost += selectedUsageAmount(fact.Measurement.CostSubcents)
						}
					}
					require.Equal(t, usage.TokensTotal, tokens, "bounded and paged selection agree")
					require.Equal(t, usage.CostSubcents, cost)
				})
			}
		}
	}
}
