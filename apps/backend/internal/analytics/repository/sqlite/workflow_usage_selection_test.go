package sqlite

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/stepusage"
	"github.com/stretchr/testify/require"
)

func TestWorkflowUsageSelectedMetricsKeepIndependentAttribution(t *testing.T) {
	at := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	stamp := stepusage.Stamp{StepID: "analysis", TransitionID: 1}
	input := stepusage.Input{
		Now:         at.Add(time.Hour),
		Transitions: []stepusage.Transition{{ID: 1, StepID: "analysis", OccurredAt: at}},
		Events: []stepusage.Event{{
			ID: "native-event", Stamp: stamp, OccurredAt: at,
			Tokens: stepusage.Tokens{Total: 50}, Cost: 300, CostSource: "models_dev_list",
		}},
	}
	facts := []models.UsageCanonicalFact{{
		Measurement: models.SessionUsageMeasurement{
			TotalTokens: models.Int64(50), CostSubcents: models.Int64(12200),
			Currency: "USD", CostBasis: models.UsageCostBasisEstimated,
			CoverageStart: &at,
		},
		TokenSource: &models.UsageMetricSource{Source: "native", ItemID: "native-event"},
		CostSource:  &models.UsageMetricSource{Source: "plugin:session-cost", ItemID: "plugin-day"},
	}}
	selected := selectedWorkflowEvents(input, facts)
	input.Events = selected
	report := stepusage.Build(input, stepusage.Options{})
	require.EqualValues(t, 50, report.Totals.Usage.Tokens.Total)
	require.EqualValues(t, 12200, report.Totals.Usage.CostSum)
	require.Len(t, report.Steps, 1)
	require.EqualValues(t, 50, report.Steps[0].Measure.Usage.Tokens.Total)
	require.False(t, report.Steps[0].Measure.Usage.Cost().Known)
	require.NotNil(t, report.Unattributed)
	require.EqualValues(t, 12200, report.Unattributed.Usage.CostSum)
	require.False(t, report.Unattributed.Usage.HasTokens())
}

func TestSelectedUsageWithoutAPriceStaysUnpriced(t *testing.T) {
	at := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	source := &models.UsageMetricSource{Source: "plugin:session-cost"}
	priced := models.UsageCanonicalFact{
		Measurement: models.SessionUsageMeasurement{TotalTokens: models.Int64(10), CostSubcents: models.Int64(20), Currency: "USD", CoverageStart: &at,
			Coverage: models.UsageCoverageComplete, CostCoverage: models.UsageCoverageComplete},
		TokenSource: source, CostSource: source,
	}
	unpriced := models.UsageCanonicalFact{
		Measurement: models.SessionUsageMeasurement{TotalTokens: models.Int64(30), CoverageStart: &at},
		TokenSource: source,
	}
	events := selectedWorkflowEvents(stepusage.Input{}, []models.UsageCanonicalFact{priced, unpriced})
	report := stepusage.Build(stepusage.Input{Events: events}, stepusage.Options{})
	require.EqualValues(t, 20, report.Totals.Usage.CostSum)
	require.True(t, report.Totals.Usage.Cost().IsPartial())
}

func TestAggregateOverlappingTheWindowStartIsKeptAsPartial(t *testing.T) {
	start := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	from := start.Add(12 * time.Hour)
	events := clampSelectedEvents([]stepusage.Event{
		{OccurredAt: start, CostAbsent: true, Tokens: stepusage.Tokens{Total: 5}},
		{OccurredAt: from.Add(time.Hour), CostAbsent: true, Tokens: stepusage.Tokens{Total: 7}},
	}, from)
	report := stepusage.Build(stepusage.Input{Events: events}, stepusage.Options{Window: stepusage.Window{From: from}})
	require.EqualValues(t, 12, report.Totals.Usage.Tokens.Total)
	require.True(t, events[0].TokensPartial)
	require.False(t, events[1].TokensPartial)
}

func TestSelectionRuleChangeRebuildsPublishedUsageAndNotifies(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		t.Run(fmt.Sprintf("postgres=%t", postgres), func(t *testing.T) {
			repo := segmentContractFixture(t, postgres)
			repo.SetStepUsageSource(tasksqlite.OpenStepUsageSnapshot)
			var notified int
			repo.SetUsagePublishedCallback(func(context.Context, string, string) { notified++ })
			binding := segmentBinding(t, repo, "session-cost", "session-1")
			reportSegmentBatch(t, repo, "session-cost", disjointReviewDay(t, binding, "plugin-day", "daily", "2026-01-02", 122))
			finishFixtureRetention(t, repo)
			completeFixtureProjection(t, repo)
			require.Positive(t, notified, "the first publication changes what open views read")

			var previous, current string
			require.NoError(t, repo.db.Get(&previous, `SELECT active_generation FROM usage_projection_scopes`))
			_, err := repo.db.Exec(`UPDATE usage_projection_generations SET selection_version=0`)
			require.NoError(t, err)
			notified = 0
			completeFixtureProjection(t, repo)
			require.NoError(t, repo.db.Get(&current, `SELECT active_generation FROM usage_projection_scopes`))
			require.NotEqual(t, previous, current)
			require.Positive(t, notified)
		})
	}
}

func TestReadSelectedTaskWorkflowUsagePublishedPlugin(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		t.Run(fmt.Sprintf("postgres=%t", postgres), func(t *testing.T) {
			repo := segmentContractFixture(t, postgres)
			repo.SetStepUsageSource(tasksqlite.OpenStepUsageSnapshot)
			now := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
			report, _, err := repo.ReadSelectedTaskWorkflowUsage(t.Context(), "ws-1", "task-1", now)
			require.NoError(t, err)
			require.Nil(t, report)

			binding := segmentBinding(t, repo, "session-cost", "session-1")
			item := disjointReviewDay(t, binding, "plugin-day", "daily", "2026-01-02", 122)
			reportSegmentBatch(t, repo, "session-cost", item)
			finishFixtureRetention(t, repo)
			completeFixtureProjection(t, repo)

			report, _, err = repo.ReadSelectedTaskWorkflowUsage(t.Context(), "ws-1", "task-1", now)
			require.NoError(t, err)
			require.NotNil(t, report)
			require.Equal(t, "selected", report.UsageSource)
			require.EqualValues(t, 122, report.Totals.Usage.Tokens.Total)
			require.Equal(t, *item.Cost.Amount, report.Totals.Usage.CostSum)
			require.NotNil(t, report.Unattributed)
			require.Equal(t, report.Totals.Usage.CostSum, report.Unattributed.Usage.CostSum)

			session, _, err := repo.ReadSelectedSessionUsage(t.Context(), "ws-1", "task-1", "session-1")
			require.NoError(t, err)
			require.NotNil(t, session)
			require.True(t, session.Display.CostKnown)
			require.Equal(t, report.Totals.Usage.CostSum, session.CostSubcents)

			stats, err := repo.GetWorkflowUsage(t.Context(), models.WorkflowUsageQuery{
				WorkspaceID: "ws-1", Now: now, Scope: stepusage.Scope{TaskStep: stepusage.UnattributedStepKey},
			})
			require.NoError(t, err)
			require.NotNil(t, stats.Aggregate.Unattributed)
			require.Equal(t, session.CostSubcents, stats.Aggregate.Unattributed.Measure.Usage.CostSum)
			require.Len(t, stats.Aggregate.TaskRows, 1)
			require.Equal(t, "task-1", stats.Aggregate.TaskRows[0].ID)

			var notified bool
			repo.SetUsagePublishedCallback(func(ctx context.Context, task, session string) {
				if task != "task-1" || session != "session-1" {
					return
				}
				current, _, err := repo.ReadSelectedSessionUsage(ctx, "ws-1", task, session)
				require.NoError(t, err)
				require.NotNil(t, current)
				notified = notified || current.CostSubcents == *item.Cost.Amount
			})
			item.Revision++
			item.Cost.Amount = models.Int64(*item.Cost.Amount + 200)
			sealContractObservation(t, &item)
			reportSegmentBatch(t, repo, "session-cost", item)
			require.False(t, notified, "admission must not notify before publication")
			completeFixtureProjection(t, repo)
			require.True(t, notified, "the notification can read the newly committed amount")

			_, _, err = repo.ReadSelectedTaskWorkflowUsage(t.Context(), "different-workspace", "task-1", now)
			require.ErrorIs(t, err, repoerrors.ErrTaskNotFound)
			repo.SetUsageHistoryEnabled(false)
			report, _, err = repo.ReadSelectedTaskWorkflowUsage(t.Context(), "ws-1", "task-1", now)
			require.NoError(t, err)
			require.Nil(t, report)
		})
	}
}
