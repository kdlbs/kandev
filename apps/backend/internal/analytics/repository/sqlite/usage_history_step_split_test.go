package sqlite

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/analytics/models"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/stepusage"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageStepSplit(t *testing.T) {
	runUsageStepSplit(t, false)
}

func TestUsageStepSplitPostgres(t *testing.T) {
	runUsageStepSplit(t, true)
}

func runUsageStepSplit(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	repo.SetStepUsageSource(tasksqlite.OpenStepUsageSnapshot)
	const transcript = "33333333-3333-4333-8333-333333333333"
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-1", transcriptMetadata(transcript)))
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	addTurn := func(id, step string, start time.Time, closed bool) {
		t.Helper()
		var visit int64
		require.NoError(t, repo.db.QueryRowx(repo.db.Rebind(`INSERT INTO task_step_transitions
			(task_id,to_workflow_id,to_workflow_step_id,to_workspace_id,to_workflow_name,to_workflow_step_name,trigger,actor_kind,contract_version,occurred_at)
			VALUES ('task-1','flow',?,'ws-1','Flow',?,'manual','user',1,?) RETURNING id`), step, step, start).Scan(&visit))
		metadata, err := json.Marshal(map[string]any{
			taskmodels.TurnMetaKeyWorkflowStepIDAtStart:           step,
			taskmodels.TurnMetaKeyWorkflowStepTransitionIDAtStart: visit,
		})
		require.NoError(t, err)
		var completed any = start.Add(10 * time.Minute)
		if !closed {
			completed = nil
		}
		_, err = repo.db.Exec(repo.db.Rebind(`INSERT INTO task_session_turns
			(id,task_session_id,task_id,started_at,completed_at,metadata,created_at,updated_at) VALUES (?,'session-1','task-1',?,?,?,?,?)`),
			id, start, completed, string(metadata), start, start)
		require.NoError(t, err)
	}
	addTurn("turn-analysis", "analysis", day.Add(9*time.Hour), true)
	addTurn("turn-build", "build", day.Add(10*time.Hour), true)
	addTurn("turn-review", "review", day.Add(11*time.Hour), true)

	snapshot := ownershipTargetSnapshotForTest(t, repo, t.Context(), ownershipTestCollector)
	target := ownershipTargetsByTranscript(t, snapshot.Targets)[transcript]
	namespaceKey := []byte("0123456789abcdef0123456789abcdef")
	at := func(hour, minute int) *string {
		value := day.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute).Format(time.RFC3339Nano)
		return &value
	}
	claimInputs := []ownershipClaimInput{
		{key: "analysis", ordinal: 0, tokens: 10, usd: 0.001, day: "2026-01-02"},
		{key: "build", ordinal: 1, tokens: 20, usd: 0.002, day: "2026-01-02"},
		{key: "out-of-turn", ordinal: 2, tokens: 5, usd: 0.0005, day: "2026-01-02"},
		{key: "undated-time", ordinal: 3, tokens: 7, usd: 0.0007, day: "2026-01-02"},
		{key: "merged", ordinal: 4, tokens: 4, usd: 0.0004, day: "2026-01-02", keyless: true},
	}
	claims := ownershipTestClaims(t, namespaceKey, claimInputs)
	claims[0].FirstOccurrenceAt, claims[0].LastOccurrenceAt = at(9, 5), at(9, 5)
	claims[1].FirstOccurrenceAt, claims[1].LastOccurrenceAt = at(10, 5), at(10, 5)
	claims[2].FirstOccurrenceAt, claims[2].LastOccurrenceAt = at(12, 5), at(12, 5)
	claims[4].MessageCount = 2
	claims[4].FirstOccurrenceAt, claims[4].LastOccurrenceAt = at(9, 1), at(10, 1)
	coverage := ownershipTestDayRange("2026-01-02", "2026-01-02", "UTC")
	firstRevision := int64(0)
	first := beginOwnershipTestGeneration(t, repo, t.Context(), snapshot, uuid.NewString(), []ownershipTestSource{{
		target: target, rank: 0, fingerprint: "split-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
		prior: firstRevision, dailyCoverage: coverage, claims: claims,
	}})
	sealOwnershipTestGeneration(t, repo, t.Context(), first)
	publisher := requireOwnershipTestPublisher(t, repo)
	_, err := publisher.PublishUsageOwnershipGeneration(t.Context(), ownershipTestCollector, first.id)
	require.NoError(t, err)
	finishFixtureRetention(t, repo)
	finishUsageFixtureSelection(t, repo)
	completeFixtureProjection(t, repo)
	completeOwnershipReportMigration(t, repo)
	now := day.AddDate(0, 0, 1)
	report, _, err := repo.ReadSelectedTaskWorkflowUsage(t.Context(), "ws-1", "task-1", now)
	require.NoError(t, err)
	require.NotNil(t, report)
	assertStepUsage := func(step string, tokens, cost int64) {
		t.Helper()
		for _, row := range report.Steps {
			if row.Step.Key == step {
				require.EqualValues(t, tokens, row.Measure.Usage.Tokens.Total, step)
				require.EqualValues(t, cost, row.Measure.Usage.CostSum, step)
				return
			}
		}
		t.Fatalf("workflow report omitted step %q", step)
	}
	assertStepUsage("analysis", 10, 10)
	assertStepUsage("build", 20, 20)
	require.NotNil(t, report.Unattributed)
	require.EqualValues(t, 16, report.Unattributed.Usage.Tokens.Total)
	require.EqualValues(t, 16, report.Unattributed.Usage.CostSum)
	require.EqualValues(t, 46, report.Totals.Usage.Tokens.Total)
	require.EqualValues(t, 46, report.Totals.Usage.CostSum)

	var splitTokens, splitCost int64
	require.NoError(t, repo.db.Get(&splitTokens, repo.db.Rebind(`SELECT COALESCE(SUM(COALESCE(input_tokens,0)+COALESCE(output_tokens,0)+COALESCE(cache_read_tokens,0)+COALESCE(cache_write_tokens,0)+COALESCE(reasoning_tokens,0)),0)
		FROM usage_ownership_aggregate_splits WHERE scope_id=? AND collector=?`), usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector))
	require.NoError(t, repo.db.Get(&splitCost, repo.db.Rebind(`SELECT COALESCE(SUM(cost_subcents),0) FROM usage_ownership_aggregate_splits
		WHERE scope_id=? AND collector=?`), usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector))
	require.EqualValues(t, report.Totals.Usage.Tokens.Total, splitTokens)
	require.EqualValues(t, report.Totals.Usage.CostSum, splitCost)

	// Advancing the workflow and appending usage keeps earlier split amounts
	// fixed and puts only new usage on the new step.
	nextClaims := ownershipTestClaims(t, namespaceKey, append(append([]ownershipClaimInput(nil), claimInputs...), ownershipClaimInput{
		key: "review", ordinal: 5, tokens: 3, usd: 0.0003, day: "2026-01-02",
	}))
	for i := range claims {
		nextClaims[i].FirstOccurrenceAt, nextClaims[i].LastOccurrenceAt = claims[i].FirstOccurrenceAt, claims[i].LastOccurrenceAt
		nextClaims[i].MessageCount = claims[i].MessageCount
	}
	nextClaims[5].FirstOccurrenceAt, nextClaims[5].LastOccurrenceAt = at(11, 5), at(11, 5)
	previousRevision := ownershipTestSourceRevision(t, repo, target.SubjectBinding)
	second := beginOwnershipTestGeneration(t, repo, t.Context(), ownershipTargetSnapshotForTest(t, repo, t.Context(), ownershipTestCollector), uuid.NewString(), []ownershipTestSource{{
		target: target, rank: 0, fingerprint: "split-v2", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
		prior: previousRevision, dailyCoverage: coverage, claims: nextClaims,
	}})
	sealOwnershipTestGeneration(t, repo, t.Context(), second)
	_, err = publisher.PublishUsageOwnershipGeneration(t.Context(), ownershipTestCollector, second.id)
	require.NoError(t, err)
	finishFixtureRetention(t, repo)
	finishUsageFixtureSelection(t, repo)
	completeFixtureProjection(t, repo)
	report, _, err = repo.ReadSelectedTaskWorkflowUsage(t.Context(), "ws-1", "task-1", now)
	require.NoError(t, err)
	assertStepUsage("analysis", 10, 10)
	assertStepUsage("build", 20, 20)
	assertStepUsage("review", 3, 3)
	require.EqualValues(t, 16, report.Unattributed.Usage.Tokens.Total)
	require.EqualValues(t, 16, report.Unattributed.Usage.CostSum)
	require.EqualValues(t, 49, report.Totals.Usage.Tokens.Total)
	require.EqualValues(t, 49, report.Totals.Usage.CostSum)

	// Erasing the organization removes split rows with their published aggregates.
	require.NoError(t, repo.EraseOrganizationUsage(t.Context(), "org-a"))
	var remainingSplits int
	require.NoError(t, repo.db.Get(&remainingSplits, `SELECT COUNT(*) FROM usage_ownership_aggregate_splits`))
	require.Zero(t, remainingSplits)

	// A native metric winner never uses a plugin split.
	nativeFact := models.UsageCanonicalFact{
		Measurement: models.SessionUsageMeasurement{SessionID: "session-1", TotalTokens: models.Int64(5), CostSubcents: models.Int64(7), Currency: "USD", CoverageStart: &day},
		TokenSource: &models.UsageMetricSource{Source: "native", ItemID: "native-event"},
		CostSource:  &models.UsageMetricSource{Source: "native", ItemID: "native-event"},
	}
	splitRows := map[string][]usageAggregateSplit{
		usageOwnershipFactSplitKey("native-event", 0): {{Stamp: stepusage.Stamp{StepID: "wrong-split", TransitionID: 9}, TokensPresent: true, InputTokens: models.Int64(5), CostPresent: true, CostAmountPresent: true, CostSubcents: models.Int64(7), CostBasis: "reported"}},
	}
	input := stepusage.Input{Events: []stepusage.Event{{ID: "native-event", SessionID: "session-1", Stamp: stepusage.Stamp{StepID: "recorded", TransitionID: 1}, OccurredAt: day, Tokens: stepusage.Tokens{Total: 5}, Cost: 7, CostSource: models.UsageCostBasisReported}}}
	events := selectedWorkflowEventsWithSplits(input, []models.UsageCanonicalFact{nativeFact}, splitRows)
	for _, event := range events {
		require.Equal(t, "recorded", event.Stamp.StepID)
	}
}

func TestOwnershipSplitCostAllocationUsesLargestRemainderStableOrder(t *testing.T) {
	stamps := []stepusage.Stamp{
		{StepID: "review", TransitionID: 3},
		{StepID: "analysis", TransitionID: 1},
		{StepID: "build", TransitionID: 2},
	}
	usd := 0.00003125
	currency := "USD"
	group := &ownershipUsageAggregate{
		Observation: pluginsdk.UsageObservationV1{Cost: &pluginsdk.UsageCostV1{
			Amount: models.Int64(1), Currency: &currency, Basis: pluginsdk.UsageCostBasisEstimated,
		}},
	}
	for index, stamp := range stamps {
		value := usd
		group.Contributions = append(group.Contributions, ownershipSplitContribution{
			Stamp: stamp, ExactUSD: &value, Rank: int64(index), Ordinal: int64(index), Identity: stamp.StepID,
		})
	}
	rows, err := ownershipSplitRowsForAggregate(group, "item-1", 7)
	require.NoError(t, err)
	require.Len(t, rows, 3)
	allocated := map[string]int64{}
	for _, row := range rows {
		require.True(t, row.CostAmountPresent)
		require.NotNil(t, row.CostSubcents)
		require.Equal(t, "USD", row.Currency)
		require.Equal(t, string(models.UsageCostBasisEstimated), row.CostBasis)
		require.EqualValues(t, 7, row.Revision)
		allocated[row.Stamp.StepID] = *row.CostSubcents
	}
	require.Equal(t, map[string]int64{"analysis": 1, "build": 0, "review": 0}, allocated,
		"remaining subcent allocates to the first stable step")
	var total int64
	for _, value := range allocated {
		total += value
	}
	require.Equal(t, *group.Observation.Cost.Amount, total, "split rows sum to the published aggregate")
}
