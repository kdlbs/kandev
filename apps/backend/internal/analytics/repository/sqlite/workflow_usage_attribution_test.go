package sqlite

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/analytics/models"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/stepusage"
	"github.com/stretchr/testify/require"
)

func TestSavedPluginUsageLandsOnlyOnAProvenStep(t *testing.T) {
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	next := day.AddDate(0, 0, 1)
	turn := func(session, step string, visit int64, hour int, open bool) stepusage.Turn {
		start := day.Add(time.Duration(hour) * time.Hour)
		end := start.Add(time.Minute)
		out := stepusage.Turn{SessionID: session, ProfileID: "agent", Stamp: stepusage.Stamp{StepID: step, TransitionID: visit}, StartedAt: start, EndedAt: &end}
		if open {
			out.EndedAt = nil
		}
		return out
	}
	cases := []struct {
		name  string
		turns []stepusage.Turn
		want  stepusage.Stamp
	}{
		{"every turn on one visit", []stepusage.Turn{turn("s", "analysis", 1, 9, false), turn("s", "analysis", 1, 10, true)}, stepusage.Stamp{StepID: "analysis", TransitionID: 1}},
		{"same step revisited", []stepusage.Turn{turn("s", "analysis", 1, 9, false), turn("s", "analysis", 3, 10, false)}, stepusage.Stamp{StepID: "analysis"}},
		{"two steps on the day", []stepusage.Turn{turn("s", "analysis", 1, 9, false), turn("s", "build", 2, 10, false)}, stepusage.Stamp{}},
		{"turn without a step", []stepusage.Turn{turn("s", "analysis", 1, 9, false), turn("s", "", 0, 10, false)}, stepusage.Stamp{}},
		{"other session and other days", []stepusage.Turn{turn("s", "analysis", 1, -5, false), turn("other", "build", 2, 9, false), turn("s", "build", 2, 30, false)}, stepusage.Stamp{}},
		{"turn running over midnight", []stepusage.Turn{turn("s", "analysis", 1, -1, true)}, stepusage.Stamp{StepID: "analysis", TransitionID: 1}},
		{"unclosed turn ends at the next one", []stepusage.Turn{turn("s", "analysis", 1, -5, true), turn("s", "build", 2, -1, false), turn("s", "build", 2, 9, false)}, stepusage.Stamp{StepID: "build", TransitionID: 2}},
	}
	t.Run("undated amount", func(t *testing.T) {
		fact := models.UsageCanonicalFact{Measurement: models.SessionUsageMeasurement{SessionID: "s"}}
		stamp, _ := indexWorkflowTurns([]stepusage.Turn{turn("s", "analysis", 1, 9, false)}).attribute(fact.Measurement)
		require.Zero(t, stamp)
	})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fact := models.UsageCanonicalFact{
				Measurement: models.SessionUsageMeasurement{SessionID: "s", CoverageStart: &day, CoverageEnd: &next, TotalTokens: models.Int64(10), CostSubcents: models.Int64(20), Currency: "USD"},
				TokenSource: &models.UsageMetricSource{Source: "plugin:session-cost"},
				CostSource:  &models.UsageMetricSource{Source: "plugin:session-cost"},
			}
			events := selectedWorkflowEvents(stepusage.Input{Turns: tc.turns}, []models.UsageCanonicalFact{fact})
			require.Len(t, events, 2)
			for _, event := range events {
				require.Equal(t, tc.want, event.Stamp)
			}
		})
	}
}

func TestSavedPluginUsageReachesTheStepInReportAndStatistics(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		t.Run(fmt.Sprintf("postgres=%t", postgres), func(t *testing.T) {
			repo := segmentContractFixture(t, postgres)
			repo.SetStepUsageSource(tasksqlite.OpenStepUsageSnapshot)
			at := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
			now := at.AddDate(0, 0, 1)
			addTurn := func(id, step string, start time.Time) {
				var visit int64
				require.NoError(t, repo.db.QueryRow(repo.db.Rebind(`INSERT INTO task_step_transitions
					(task_id,to_workflow_id,to_workflow_step_id,to_workspace_id,to_workflow_name,to_workflow_step_name,trigger,actor_kind,contract_version,occurred_at)
					VALUES ('task-1','flow',?,'ws-1','Flow',?,'manual','user',1,?) RETURNING id`), step, step, start).Scan(&visit))
				metadata, err := json.Marshal(map[string]any{
					taskmodels.TurnMetaKeyWorkflowStepIDAtStart: step, taskmodels.TurnMetaKeyWorkflowStepTransitionIDAtStart: visit,
				})
				require.NoError(t, err)
				_, err = repo.db.Exec(repo.db.Rebind(`INSERT INTO task_session_turns
					(id,task_session_id,task_id,started_at,completed_at,metadata,created_at,updated_at) VALUES (?,'session-1','task-1',?,?,?,?,?)`),
					id, start, start.Add(time.Minute), string(metadata), start, start)
				require.NoError(t, err)
			}
			addTurn("turn-1", "analysis", at)
			item := disjointReviewDay(t, segmentBinding(t, repo, "session-cost", "session-1"), "plugin-day", "daily", "2026-01-02", 122)
			reportSegmentBatch(t, repo, "session-cost", item)
			finishFixtureRetention(t, repo)
			completeFixtureProjection(t, repo)

			report, _, err := repo.ReadSelectedTaskWorkflowUsage(t.Context(), "ws-1", "task-1", now)
			require.NoError(t, err)
			require.Nil(t, report.Unattributed)
			require.Len(t, report.Steps, 1)
			require.Equal(t, "analysis", report.Steps[0].Step.Key)
			require.Equal(t, *item.Cost.Amount, report.Steps[0].Measure.Usage.CostSum)
			require.EqualValues(t, 122, report.Steps[0].Measure.Usage.Tokens.Total)
			query := models.WorkflowUsageQuery{WorkspaceID: "ws-1", Now: now}
			stats, err := repo.GetWorkflowUsage(t.Context(), query)
			require.NoError(t, err)
			require.Nil(t, stats.Aggregate.Unattributed)

			addTurn("turn-2", "build", at.Add(time.Hour))
			report, _, err = repo.ReadSelectedTaskWorkflowUsage(t.Context(), "ws-1", "task-1", now)
			require.NoError(t, err)
			require.NotNil(t, report.Unattributed, "a daily amount that spans steps is not divided")
			require.Equal(t, *item.Cost.Amount, report.Unattributed.Usage.CostSum)
			require.Equal(t, *item.Cost.Amount, report.Totals.Usage.CostSum)
			stats, err = repo.GetWorkflowUsage(t.Context(), query)
			require.NoError(t, err)
			require.NotNil(t, stats.Aggregate.Unattributed)
		})
	}
}
