package gitlab

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestTaskMRCheckSettlementClassifiesPipelineAndBlockingJobs(t *testing.T) {
	observedAt := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name           string
		pipeline       *Pipeline
		running        int
		unfinished     int
		finished       int
		failed         int
		passed         int
		skipped        int
		failedNames    []string
		unfinishedRuns []struct{ name, description string }
	}{
		{
			name: "blocking manual job is first among unfinished checks",
			pipeline: &Pipeline{ID: 42, Status: "success", Jobs: []PipelineJob{
				{ID: 2, Name: "queued build", Status: "pending"},
				{ID: 1, Name: "review gate", Status: "manual", AllowFailure: false},
			}},
			unfinished:     2,
			unfinishedRuns: []struct{ name, description string }{{name: "review gate", description: "manual job"}, {name: "queued build"}},
		},
		{name: "pipeline manual status", pipeline: &Pipeline{ID: 43, Status: "manual"}, unfinished: 1},
		{name: "running pipeline", pipeline: &Pipeline{ID: 44, Status: "running"}, running: 1},
		{name: "scheduled pipeline", pipeline: &Pipeline{ID: 48, Status: "scheduled"}, unfinished: 1},
		{name: "pending pipeline", pipeline: &Pipeline{ID: 49, Status: "pending"}, unfinished: 1},
		{
			name:     "running job hidden by pending pipeline",
			pipeline: &Pipeline{ID: 45, Status: "pending", Jobs: []PipelineJob{{Status: "running"}}},
			running:  1,
		},
		{
			name: "allowed failure is skipped and optional manual is omitted",
			pipeline: &Pipeline{ID: 46, Status: "success", Jobs: []PipelineJob{
				{ID: 1, Name: "lint", Status: "failed", AllowFailure: true},
				{ID: 2, Name: "build", Status: "success"},
				{ID: 3, Name: "optional gate", Status: "manual", AllowFailure: true},
			}},
			finished: 2, passed: 1, skipped: 1,
		},
		{
			name:     "finished jobs do not hide an unfinished pipeline",
			pipeline: &Pipeline{ID: 52, Status: "running", Jobs: []PipelineJob{{ID: 1, Name: "build", Status: "success"}}},
			running:  1, finished: 1, passed: 1,
		},
		{
			name: "downstream pipeline failure is counted when returned jobs succeeded",
			pipeline: &Pipeline{ID: 54, Status: "failed", Jobs: []PipelineJob{{
				ID: 1, Name: "trigger downstream", Status: "success",
			}}},
			finished: 2, failed: 1, passed: 1, failedNames: []string{"GitLab pipeline"},
		},
		{
			name: "canceled pipeline result is counted when returned jobs succeeded",
			pipeline: &Pipeline{ID: 55, Status: "canceled", Jobs: []PipelineJob{{
				ID: 1, Name: "build", Status: "success",
			}}},
			finished: 2, failed: 1, passed: 1, failedNames: []string{"GitLab pipeline (canceled)"},
		},
		{
			name: "successful pipeline with only optional manual jobs is not empty",
			pipeline: &Pipeline{ID: 56, Status: "success", Jobs: []PipelineJob{{
				ID: 1, Name: "optional deploy", Status: "manual", AllowFailure: true,
			}}},
			finished: 1, passed: 1,
		},
		{
			name:     "failed job has its own check name",
			pipeline: &Pipeline{ID: 53, Status: "failed", Jobs: []PipelineJob{{ID: 1, Name: "lint", Status: "failed"}}},
			finished: 1, failed: 1, failedNames: []string{"lint"},
		},
		{
			name: "failed pipeline", pipeline: &Pipeline{ID: 47, Status: "failed"},
			finished: 1, failed: 1, failedNames: []string{"GitLab pipeline"},
		},
		{
			name: "canceled pipeline", pipeline: &Pipeline{ID: 50, Status: "canceled"},
			finished: 1, failed: 1, failedNames: []string{"GitLab pipeline (canceled)"},
		},
		{name: "skipped pipeline", pipeline: &Pipeline{ID: 51, Status: "skipped"}, finished: 1, skipped: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := &MRStatus{
				MR: &MR{HeadSHA: "head-a"}, LatestPipeline: tc.pipeline, ObservedAt: observedAt,
			}
			settlement := taskMRCheckSettlement(nil, status)
			require.NotNil(t, settlement)
			require.Equal(t, tc.running, settlement.Running)
			require.Equal(t, tc.unfinished, settlement.Unfinished)
			require.Equal(t, tc.finished, settlement.Finished)
			require.Equal(t, tc.failed, settlement.Failed)
			require.Equal(t, tc.passed, settlement.Passed)
			require.Equal(t, tc.skipped, settlement.Skipped)
			require.Equal(t, tc.failedNames, settlement.FailedNames)
			if tc.unfinishedRuns != nil {
				require.Len(t, settlement.UnfinishedRuns, len(tc.unfinishedRuns))
				for i, want := range tc.unfinishedRuns {
					require.Equal(t, want.name, settlement.UnfinishedRuns[i].Name)
					require.Equal(t, want.description, settlement.UnfinishedRuns[i].Description)
				}
			}
			require.Equal(t, observedAt, settlement.UnchangedSince)
		})
	}
}

func TestNormalizeTaskMRUpdatedAtMatchesDatabasePrecision(t *testing.T) {
	input := time.Date(2026, 12, 30, 12, 0, 0, 123456789, time.FixedZone("offset", 3600))
	require.Equal(t, time.Date(2026, 12, 30, 11, 0, 0, 123456000, time.UTC), normalizeTaskMRUpdatedAt(input))
}

func TestTaskMRCheckSettlementChangesWhenRetriedJobGetsNewID(t *testing.T) {
	observedAt := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	status := func(jobID int64) *MRStatus {
		return &MRStatus{
			MR: &MR{HeadSHA: "head-a"}, ObservedAt: observedAt,
			LatestPipeline: &Pipeline{ID: 700, Status: "failed", Jobs: []PipelineJob{{
				ID: jobID, Name: "lint", Status: "failed",
			}}},
		}
	}
	first := taskMRCheckSettlement(nil, status(11))
	retry := taskMRCheckSettlement(first, status(12))

	require.NotEqual(t, first.SetDigest, retry.SetDigest)
	require.Equal(t, 1, first.Failed)
	require.Equal(t, 1, retry.Failed)
	require.Equal(t, []string{"lint"}, retry.FailedNames)
}

func TestServiceUpdateTaskMRUnresolvedDiscussionsPersistsFeedbackCount(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	row := newTestMR("task-1", "", "group/project", 7)
	require.NoError(t, store.UpsertTaskMR(ctx, row))
	service := NewService("https://gitlab.example.com", NewMockClient("https://gitlab.example.com"), AuthMethodPAT, nil, nil)
	service.SetStore(store)

	updatedAt, err := service.UpdateTaskMRUnresolvedDiscussionsAt(ctx, row.ID, 2)
	require.NoError(t, err)
	stored, err := store.GetTaskMR(ctx, "task-1", "", "group/project", 7)
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.Equal(t, 2, stored.UnresolvedDiscussions)
	require.Zero(t, updatedAt.Nanosecond()%int(time.Microsecond), "source version must match database precision")
	require.Equal(t, stored.UpdatedAt, updatedAt, "the evaluated row version must be the persisted version")
}
