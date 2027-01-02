package sqlite_test

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/analytics/models"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageReportAgentGroupReconcilesConnectionVariants(t *testing.T) {
	fixture := newProjectionDatabaseFixture(t, false)
	assertUsageReportAgentGroupReconcilesConnectionVariants(t, fixture)
}

func assertUsageReportAgentGroupReconcilesConnectionVariants(t *testing.T, fixture projectionDatabaseFixture) {
	t.Helper()
	seedUsageReportAgentRows(t, fixture)
	assertUsageReportAgentRows(t, fixture)
	assertUsageReportAgentFilters(t, fixture)
	assertUsageReportAgentCalendars(t, fixture)
	assertUsageReportAgentTaskRows(t, fixture)
}

func seedUsageReportAgentRows(t *testing.T, fixture projectionDatabaseFixture) {
	for i, entry := range []struct {
		id, model, provider, agent string
		tokens                     int64
	}{
		{id: "codex-app-server", model: "model-a", provider: "openai", agent: "codex-app-server", tokens: 20},
		{id: "codex-acp", model: "model-b", provider: "openai", agent: "codex-acp", tokens: 30},
		{id: "claude", model: "model-c", provider: "anthropic", agent: "claude", tokens: 50},
	} {
		item := fixture.item
		item.ItemID = entry.id
		item.SourceRecordID = entry.id
		item.ModelID = &entry.model
		item.ModelProvider = &entry.provider
		item.AgentClient = &entry.agent
		item.WorkIdentity = &pluginsdk.UsageWorkIdentityV1{Scheme: "agent-test", ID: entry.id}
		item.Coverage = &pluginsdk.UsageCoverageV1{OccurrenceAt: ptrString(testUsageAgentOccurrence(i))}
		item.Cost = &pluginsdk.UsageCostV1{Amount: models.Int64(entry.tokens), Currency: ptrString("USD"), Basis: pluginsdk.UsageCostBasisReported}
		item.Quality = &pluginsdk.UsageObservationQualityV1{TokenCoverageComplete: true, CostCoverageComplete: true}
		item = sealProjectionItem(t, item, int64(i+1), entry.tokens)
		projectionReport(t, fixture.first, item)
	}
	finishProjectionBatches(t, fixture.first)
}

func assertUsageReportAgentRows(t *testing.T, fixture projectionDatabaseFixture) {
	report, err := fixture.first.ListSessionUsage(context.Background(), models.SessionUsageFilter{
		WorkspaceID: "projection-ws",
		GroupBy:     "agent",
		Split:       "none",
		Limit:       10,
	})
	require.NoError(t, err)
	require.Equal(t, 3, report.TotalRows)
	require.Len(t, report.Rows, 3)
	require.EqualValues(t, 200, *report.Totals.TotalTokens)
	byAgent := make(map[string]models.TokenUsageRow, len(report.Rows))
	for _, row := range report.Rows {
		byAgent[row.Agent] = row
	}
	require.EqualValues(t, 100, *byAgent[""].TotalTokens)
	require.EqualValues(t, 50, *byAgent["codex"].TotalTokens)
	require.Equal(t, 2, byAgent["codex"].ModelCount)
	require.EqualValues(t, 50, *byAgent["claude"].TotalTokens)
	require.Equal(t, 1, byAgent["claude"].ModelCount)
}

func assertUsageReportAgentFilters(t *testing.T, fixture projectionDatabaseFixture) {
	codex, err := fixture.first.ListSessionUsage(context.Background(), models.SessionUsageFilter{
		WorkspaceID: "projection-ws",
		GroupBy:     "agent",
		Split:       "none",
		Agent:       "codex-acp",
		Limit:       10,
	})
	require.NoError(t, err)
	require.Len(t, codex.Rows, 1)
	require.Equal(t, "codex", codex.Rows[0].Agent)
	require.EqualValues(t, 50, *codex.Totals.TotalTokens)
	require.Equal(t, []string{"openai"}, codex.Providers)
	unknown, err := fixture.first.ListSessionUsage(context.Background(), models.SessionUsageFilter{
		WorkspaceID: "projection-ws",
		GroupBy:     "agent",
		Split:       "none",
		Agent:       "unknown",
		Limit:       10,
	})
	require.NoError(t, err)
	require.Len(t, unknown.Rows, 1)
	require.Empty(t, unknown.Rows[0].Agent)
	require.EqualValues(t, 100, *unknown.Totals.TotalTokens)

	modelsSplit, err := fixture.first.ListSessionUsage(context.Background(), models.SessionUsageFilter{
		WorkspaceID: "projection-ws",
		GroupBy:     "agent",
		Split:       "model",
		Limit:       10,
	})
	require.NoError(t, err)
	require.Len(t, modelsSplit.Rows, 4)
}

func assertUsageReportAgentCalendars(t *testing.T, fixture projectionDatabaseFixture) {
	start := time.Date(2026, 3, 29, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC)
	dailyUTC, err := fixture.first.ListSessionUsage(context.Background(), models.SessionUsageFilter{
		WorkspaceID: "projection-ws",
		GroupBy:     "day",
		Split:       "agent",
		Start:       &start,
		End:         &end,
		Timezone:    "UTC",
		Limit:       1,
	})
	require.NoError(t, err)
	require.EqualValues(t, 100, *dailyUTC.Totals.TotalTokens)
	require.True(t, dailyUTC.HasMore)
	dailyTokyo, err := fixture.first.ListSessionUsage(context.Background(), models.SessionUsageFilter{
		WorkspaceID: "projection-ws",
		GroupBy:     "day",
		Split:       "agent",
		Start:       &start,
		End:         &end,
		Timezone:    "Asia/Tokyo",
		Limit:       10,
	})
	require.NoError(t, err)
	require.EqualValues(t, 100, *dailyTokyo.Totals.TotalTokens)
}

func assertUsageReportAgentTaskRows(t *testing.T, fixture projectionDatabaseFixture) {
	tasks, err := fixture.first.ListSessionUsage(context.Background(), models.SessionUsageFilter{
		WorkspaceID: "projection-ws",
		GroupBy:     "task",
		Split:       "none",
		Limit:       10,
	})
	require.NoError(t, err)
	require.Len(t, tasks.Rows, 2)
	var usdTaskRow *models.TokenUsageRow
	for i := range tasks.Rows {
		row := &tasks.Rows[i]
		require.Equal(t, "Projection", row.TaskTitle)
		if row.Currency == "USD" {
			usdTaskRow = row
		}
	}
	require.NotNil(t, usdTaskRow)
	require.Equal(t, 3, usdTaskRow.ModelCount)
}

func ptrString(value string) *string { return &value }

func testUsageAgentOccurrence(index int) string {
	return []string{
		"2026-03-29T01:00:00Z",
		"2026-03-29T23:00:00Z",
		"2026-03-30T01:00:00Z",
	}[index]
}
