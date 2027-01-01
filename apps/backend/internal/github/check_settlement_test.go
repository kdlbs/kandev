package github

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPRStatusIncludesCheckSettlementClasses(t *testing.T) {
	observedAt := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	status := newPRStatusWithCheckState(
		&PR{Number: 42, State: "open", HeadSHA: "head-a", ObservedAt: observedAt},
		nil,
		[]CheckRun{
			{ID: 1, Name: "unit", Source: checkSourceCheckRun, Status: checkStatusInProgress},
			{ID: 2, Name: "Full CI Gate", Source: checkSourceStatusContext, Status: checkStatusInProgress,
				Output: "Add the run-full-ci label after review."},
			{ID: 3, Name: "Approval", Source: checkSourceCheckRun, Status: checkStatusCompleted,
				Conclusion: "action_required"},
			{ID: 4, Name: "lint", Source: checkSourceCheckRun, Status: checkStatusCompleted,
				Conclusion: checkConclusionFail},
		}, nil, nil, 1,
	)

	var summary map[string]any
	require.NoError(t, json.Unmarshal(mustMarshal(t, status.CheckSummary), &summary))
	settlement, ok := summary["settlement"].(map[string]any)
	require.True(t, ok, "complete selected reads must retain settlement evidence")
	require.Equal(t, "head-a", settlement["head_sha"])
	require.Equal(t, float64(1), settlement["running"])
	require.Equal(t, float64(2), settlement["unfinished"])
	require.Equal(t, float64(1), settlement["finished"])
	require.Equal(t, float64(1), settlement["failed"])
	require.Equal(t, observedAt.Format(time.RFC3339Nano), settlement["observed_at"])
	require.NotEmpty(t, settlement["set_digest"])
}

func TestCheckSettlementClassifiesCompletedConclusions(t *testing.T) {
	for _, test := range []struct {
		conclusion string
		passed     int
		failed     int
		skipped    int
		failedName string
	}{
		{conclusion: checkConclusionSuccess, passed: 1},
		{conclusion: checkConclusionSkipped, skipped: 1},
		{conclusion: "neutral", skipped: 1},
		{conclusion: checkConclusionFail, failed: 1, failedName: "build"},
		{conclusion: "cancelled", failed: 1, failedName: "build (cancelled)"},
		{conclusion: "startup_failure", failed: 1, failedName: "build (startup_failure)"},
		{conclusion: "stale", failed: 1, failedName: "build (stale)"},
		{conclusion: "unknown", failed: 1, failedName: "build (unknown)"},
	} {
		t.Run(test.conclusion, func(t *testing.T) {
			settlement := summarizeCheckSettlement("head-a", []CheckRun{{
				Name: "build", Source: checkSourceCheckRun,
				Status: checkStatusCompleted, Conclusion: test.conclusion,
			}}, time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC))
			require.Equal(t, 1, settlement.Finished)
			require.Equal(t, test.passed, settlement.Passed)
			require.Equal(t, test.failed, settlement.Failed)
			require.Equal(t, test.skipped, settlement.Skipped)
			if test.failedName == "" {
				require.Empty(t, settlement.FailedNames)
			} else {
				require.Equal(t, []string{test.failedName}, settlement.FailedNames)
			}
		})
	}
}

func TestObserveCheckSettlementKeepsQuietWindowAndRejectsOlderObservation(t *testing.T) {
	base := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	checks := []CheckRun{{ID: 42, Name: "GitLab pipeline", Source: "gitlab_pipeline", Status: "queued"}}
	first := ObserveCheckSettlement(nil, "head-a", checks, base)
	later := ObserveCheckSettlement(first, "head-a", checks, base.Add(10*time.Minute))
	require.Equal(t, base, later.UnchangedSince)
	require.Equal(t, base.Add(10*time.Minute), later.ObservedAt)

	stale := ObserveCheckSettlement(later, "head-a", []CheckRun{{
		ID: 41, Name: "GitLab pipeline", Source: "gitlab_pipeline", Status: "completed", Conclusion: "success",
	}}, base.Add(9*time.Minute))
	require.Equal(t, later.SetDigest, stale.SetDigest)
	require.Equal(t, later.ObservedAt, stale.ObservedAt)
}

func TestSyncTaskPRPersistsSettlementObservationWithoutRepublishingUnchangedEvidence(t *testing.T) {
	svc, store, eventBus := setupSyncTest(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	taskPR := &TaskPR{
		TaskID: "task-settlement", Owner: "owner", Repo: "repo", PRNumber: 42,
		PRURL: "https://github.com/owner/repo/pull/42", PRTitle: "settlement", State: "open",
		HeadSHA: "head-a", CreatedAt: base,
	}
	require.NoError(t, store.CreateTaskPR(ctx, taskPR))
	checks := []CheckRun{{
		ID: 11, Name: "Full CI Gate", Source: checkSourceStatusContext,
		Status: checkStatusInProgress, Output: "Add run-full-ci after review.",
	}}
	statusAt := func(observedAt time.Time, current []CheckRun) *PRStatus {
		observedPR := &PR{
			Number: 42, State: "open", HeadSHA: "head-a", RepoOwner: "owner", RepoName: "repo",
			ObservedAt: observedAt,
		}
		return newPRStatusWithCheckState(observedPR, nil, current, nil, nil, 0)
	}
	readSettlement := func() map[string]any {
		stored := mustGetTaskPR(t, store, ctx, taskPR.ID)
		var summary map[string]any
		require.NoError(t, json.Unmarshal([]byte(stored.CheckSummaryJSON), &summary))
		settlement, ok := summary["settlement"].(map[string]any)
		require.True(t, ok, "settlement evidence must be persisted")
		return settlement
	}

	require.NoError(t, svc.SyncTaskPR(ctx, taskPR.TaskID, statusAt(base, checks)))
	firstEventCount := eventBus.publishedCount()
	first := readSettlement()
	firstDigest, _ := first["set_digest"].(string)
	require.NotEmpty(t, firstDigest)
	require.Equal(t, base.Format(time.RFC3339Nano), first["observed_at"])
	require.Equal(t, base.Format(time.RFC3339Nano), first["unchanged_since"])

	later := base.Add(10 * time.Minute)
	require.NoError(t, svc.SyncTaskPR(ctx, taskPR.TaskID, statusAt(later, checks)))
	second := readSettlement()
	require.Equal(t, later.Format(time.RFC3339Nano), second["observed_at"])
	require.Equal(t, base.Format(time.RFC3339Nano), second["unchanged_since"])
	require.Equal(t, firstDigest, second["set_digest"])
	require.Equal(t, firstEventCount, eventBus.publishedCount(),
		"advancing provider observation time must not publish an unchanged PR event")

	changed := later.Add(time.Minute)
	updatedChecks := []CheckRun{{
		ID: 12, Name: "Full CI Gate", Source: checkSourceStatusContext,
		Status: checkStatusInProgress, Output: "Add run-full-ci after review.",
	}}
	require.NoError(t, svc.SyncTaskPR(ctx, taskPR.TaskID, statusAt(changed, updatedChecks)))
	third := readSettlement()
	require.NotEqual(t, firstDigest, third["set_digest"], "a rerun on the same head is a different check set")
	require.Equal(t, changed.Format(time.RFC3339Nano), third["unchanged_since"])
}

func mustMarshal(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	require.NoError(t, err)
	return data
}
