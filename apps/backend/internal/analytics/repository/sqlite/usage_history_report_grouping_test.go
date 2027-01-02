package sqlite_test

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/analytics/models"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageReportCurrencyGroupingFollowsSelectedDimensions(t *testing.T) {
	runUsageReportCurrencyGrouping(t, newProjectionDatabaseFixture(t, false))
}

func TestUsageHistoryPostgresCurrencyGroupingFollowsSelectedDimensions(t *testing.T) {
	runUsageReportCurrencyGrouping(t, newProjectionDatabaseFixture(t, true))
}

func TestUsageReportExplicitUnsplitGroupingKeepsUnpricedModelTokensTogether(t *testing.T) {
	assertExplicitUnsplitGroupingKeepsUnpricedModelTokensTogether(t, newProjectionDatabaseFixture(t, false))
}

func TestUsageHistoryPostgresExplicitUnsplitGroupingKeepsUnpricedModelTokensTogether(t *testing.T) {
	assertExplicitUnsplitGroupingKeepsUnpricedModelTokensTogether(t, newProjectionDatabaseFixture(t, true))
}

func assertExplicitUnsplitGroupingKeepsUnpricedModelTokensTogether(t *testing.T, fixture projectionDatabaseFixture) {
	t.Helper()
	target := createCurrencyReportTarget(t, fixture)
	reportCurrencyItem(t, fixture, target, "item", "model-a", "openai", "codex", "USD", 2, 100, 1_000)
	reportCurrencyItemWithoutCost(t, fixture, target, "unpriced-model", "model-b", "openai", "codex", 3, 50)
	finishProjectionBatches(t, fixture.first)

	for _, test := range []struct{ group, split string }{
		{group: "task", split: "none"},
		{group: "task", split: "agent"},
		{group: "session", split: "none"},
	} {
		report, err := fixture.first.ListSessionUsage(context.Background(), models.SessionUsageFilter{
			WorkspaceID: "projection-ws", GroupBy: test.group, Split: test.split, Timezone: "UTC", Limit: 10,
		})
		require.NoError(t, err)
		require.Len(t, report.Rows, 1, "%s split %s", test.group, test.split)
		require.Equal(t, "USD", report.Rows[0].Currency, "%s split %s", test.group, test.split)
		require.EqualValues(t, 150, *report.Rows[0].TotalTokens, "%s split %s", test.group, test.split)
	}

	unsplit, err := fixture.first.ListSessionUsage(context.Background(), models.SessionUsageFilter{
		WorkspaceID: "projection-ws", GroupBy: "task", Timezone: "UTC", Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, unsplit.Rows, 2)
	byModel := make(map[string]models.TokenUsageRow, len(unsplit.Rows))
	for _, row := range unsplit.Rows {
		byModel[row.Model] = row
	}
	require.Equal(t, "USD", byModel["model-a"].Currency)
	require.EqualValues(t, 100, *byModel["model-a"].TotalTokens)
	require.Empty(t, byModel["model-b"].Currency)
	require.EqualValues(t, 50, *byModel["model-b"].TotalTokens)
}

func TestUsageReportTaskSortUsesTaskTitle(t *testing.T) {
	fixture := newProjectionDatabaseFixture(t, false)
	tasks, err := tasksqlite.NewWithDB(fixture.database, fixture.database, nil)
	require.NoError(t, err)
	tasks.SetUsageHistoryRetainer(fixture.first)
	for _, task := range []struct{ id, title string }{
		{id: "task-zeta", title: "Zeta task"},
		{id: "task-alpha", title: "Alpha task"},
	} {
		require.NoError(t, tasks.CreateTask(context.Background(), &taskmodels.Task{
			ID: task.id, WorkspaceID: "projection-ws", Title: task.title,
		}))
		require.NoError(t, tasks.CreateTaskSession(context.Background(), &taskmodels.TaskSession{
			ID: task.id + "-session", TaskID: task.id, StartedAt: time.Date(2026, 3, 29, 0, 0, 0, 0, time.UTC),
		}))
	}
	targets, err := fixture.first.ListUsageCollectionTargets(context.Background(), "collector", pluginsdk.UsageCollectionTargetQueryV1{
		WorkspaceID: "projection-ws",
	})
	require.NoError(t, err)
	for _, item := range []struct{ id, taskID string }{
		{id: "sort-zeta", taskID: "task-zeta"},
		{id: "sort-alpha", taskID: "task-alpha"},
	} {
		target := usageTargetForTask(t, targets.Targets, item.taskID)
		reportCurrencyItem(t, fixture, target, item.id, "model", "provider", "codex", "USD", 1, 10, 100)
	}
	finishProjectionBatches(t, fixture.first)

	report, err := fixture.first.ListSessionUsage(context.Background(), models.SessionUsageFilter{
		WorkspaceID: "projection-ws", GroupBy: "task", Split: "none", SortBy: "task_title", SortDirection: "asc", Limit: 10,
	})
	require.NoError(t, err)
	require.Equal(t, []string{"Alpha task", "Projection", "Zeta task"}, []string{
		report.Rows[0].TaskTitle,
		report.Rows[1].TaskTitle,
		report.Rows[2].TaskTitle,
	})
}

func usageTargetForTask(t *testing.T, targets []pluginsdk.UsageCollectionTargetV1, taskID string) pluginsdk.UsageCollectionTargetV1 {
	t.Helper()
	for _, target := range targets {
		if target.TaskID == taskID {
			return target
		}
	}
	t.Fatalf("usage target for task %q not found", taskID)
	return pluginsdk.UsageCollectionTargetV1{}
}

func runUsageReportCurrencyGrouping(t *testing.T, fixture projectionDatabaseFixture) {
	t.Helper()
	target := createCurrencyReportTarget(t, fixture)
	for revision, item := range []struct {
		id, model, provider, agent, currency string
		tokens, cost                         int64
	}{
		{id: "item", model: "shared-model", provider: "openai", agent: "codex", currency: "USD", tokens: 100, cost: 1_000},
		{id: "codex-other", model: "other-model", provider: "openai", agent: "codex", currency: "USD", tokens: 50, cost: 500},
		{id: "claude-shared", model: "shared-model", provider: "openai", agent: "claude", currency: "USD", tokens: 80, cost: 800},
	} {
		reportCurrencyItem(t, fixture, target, item.id, item.model, item.provider, item.agent, item.currency, int64(revision+2), item.tokens, item.cost)
	}
	finishProjectionBatches(t, fixture.first)

	combined, err := fixture.first.ListSessionUsage(context.Background(), models.SessionUsageFilter{
		WorkspaceID: "projection-ws", GroupBy: "task", Split: "none", Timezone: "UTC", Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, combined.Rows, 1)
	require.Equal(t, "USD", combined.Rows[0].Currency)
	require.EqualValues(t, 230, *combined.Rows[0].TotalTokens)
	require.EqualValues(t, 2_300, *combined.Rows[0].CostSubcents)

	agents, err := fixture.first.ListSessionUsage(context.Background(), models.SessionUsageFilter{
		WorkspaceID: "projection-ws", GroupBy: "task", Split: "agent", Timezone: "UTC", Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, agents.Rows, 2)
	byAgent := make(map[string]models.TokenUsageRow, len(agents.Rows))
	for _, row := range agents.Rows {
		byAgent[row.Agent] = row
	}
	require.EqualValues(t, 150, *byAgent["codex"].TotalTokens)
	require.Equal(t, "USD", byAgent["codex"].Currency)
	require.EqualValues(t, 80, *byAgent["claude"].TotalTokens)
	require.Equal(t, "USD", byAgent["claude"].Currency)

	modelAgentRows, err := fixture.first.ListSessionUsage(context.Background(), models.SessionUsageFilter{
		WorkspaceID: "projection-ws", GroupBy: "model", Split: "agent", Timezone: "UTC", Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, modelAgentRows.Rows, 3)
	seenKeys := make(map[string]struct{}, len(modelAgentRows.Rows))
	for _, row := range modelAgentRows.Rows {
		seenKeys[row.Key] = struct{}{}
	}
	require.Len(t, seenKeys, 3)

	unsplit, err := fixture.first.ListSessionUsage(context.Background(), models.SessionUsageFilter{
		WorkspaceID: "projection-ws", GroupBy: "task", Timezone: "UTC", Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, unsplit.Rows, 2)

	reportCurrencyItem(t, fixture, target, "claude-eur", "eur-model", "anthropic", "claude", "EUR", 4, 20, 200)
	finishProjectionBatches(t, fixture.first)
	mixed, err := fixture.first.ListSessionUsage(context.Background(), models.SessionUsageFilter{
		WorkspaceID: "projection-ws", GroupBy: "task", Split: "none", Timezone: "UTC", Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, mixed.Rows, 3)
	var unpricedTokens *models.TokenUsageRow
	for i := range mixed.Rows {
		row := &mixed.Rows[i]
		if row.TokenMetricPresent {
			unpricedTokens = row
			break
		}
	}
	require.NotNil(t, unpricedTokens)
	require.Empty(t, unpricedTokens.Currency)
	require.EqualValues(t, 250, *unpricedTokens.TotalTokens)
}

func createCurrencyReportTarget(t *testing.T, fixture projectionDatabaseFixture) pluginsdk.UsageCollectionTargetV1 {
	t.Helper()
	targets, err := fixture.first.ListUsageCollectionTargets(context.Background(), "collector", pluginsdk.UsageCollectionTargetQueryV1{WorkspaceID: "projection-ws"})
	require.NoError(t, err)
	require.Len(t, targets.Targets, 1)
	return targets.Targets[0]
}

func reportCurrencyItem(
	t *testing.T,
	fixture projectionDatabaseFixture,
	target pluginsdk.UsageCollectionTargetV1,
	id, model, provider, agent, currency string,
	revision, tokens, cost int64,
) {
	t.Helper()
	item := fixture.item
	item.SubjectBinding = target.SubjectBinding
	item.ItemID = id
	item.SourceRecordID = id
	item.SourceVersion = "currency-test"
	item.ModelID = &model
	item.ModelProvider = &provider
	item.AgentClient = &agent
	item.WorkIdentity = &pluginsdk.UsageWorkIdentityV1{Scheme: "provider_event", ID: id}
	item.Coverage = &pluginsdk.UsageCoverageV1{OccurrenceAt: ptrString("2026-03-29T12:00:00Z")}
	item.Cost = &pluginsdk.UsageCostV1{
		Amount: models.Int64(cost), Currency: &currency, Basis: pluginsdk.UsageCostBasisReported,
	}
	item.Quality = &pluginsdk.UsageObservationQualityV1{TokenCoverageComplete: true, CostCoverageComplete: true}
	item = sealProjectionItem(t, item, revision, tokens)
	result, err := fixture.first.ReportUsageObservations(context.Background(), "collector", pluginsdk.UsageObservationBatchV1{
		SchemaVersion: 1,
		Observations:  []pluginsdk.UsageObservationV1{item},
	})
	require.NoError(t, err)
	require.Equal(t, "accepted", result.Results[0].Status, result.Results[0].Error)
}

func reportCurrencyItemWithoutCost(
	t *testing.T,
	fixture projectionDatabaseFixture,
	target pluginsdk.UsageCollectionTargetV1,
	id, model, provider, agent string,
	revision, tokens int64,
) {
	t.Helper()
	item := fixture.item
	item.SubjectBinding = target.SubjectBinding
	item.ItemID = id
	item.SourceRecordID = id
	item.SourceVersion = "currency-test"
	item.ModelID = &model
	item.ModelProvider = &provider
	item.AgentClient = &agent
	item.WorkIdentity = &pluginsdk.UsageWorkIdentityV1{Scheme: "provider_event", ID: id}
	item.Coverage = &pluginsdk.UsageCoverageV1{OccurrenceAt: ptrString("2026-03-29T12:00:00Z")}
	item.Cost = nil
	item.Quality = &pluginsdk.UsageObservationQualityV1{TokenCoverageComplete: true, CostCoverageComplete: false}
	item = sealProjectionItem(t, item, revision, tokens)
	result, err := fixture.first.ReportUsageObservations(context.Background(), "collector", pluginsdk.UsageObservationBatchV1{
		SchemaVersion: 1,
		Observations:  []pluginsdk.UsageObservationV1{item},
	})
	require.NoError(t, err)
	require.Equal(t, "accepted", result.Results[0].Status, result.Results[0].Error)
}
