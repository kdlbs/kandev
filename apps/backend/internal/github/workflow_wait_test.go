package github

import (
	"github.com/kandev/kandev/internal/task/models"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestTaskPRWorkflowWaitCursorIsOpaqueAndTracksChecks(t *testing.T) {
	updated := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	pr := &TaskPR{
		ID: "candidate-one", State: "open", HeadSHA: "private-head-sha",
		ChecksState: "pending", ChecksTotal: 4, ChecksPassing: 3, UpdatedAt: updated,
	}
	cursor := TaskPRWorkflowWaitCursor(pr)
	require.NotEmpty(t, cursor)
	require.NotContains(t, cursor, pr.HeadSHA)
	require.Equal(t, cursor, TaskPRWorkflowWaitCursor(pr))

	synced := *pr
	syncAt := updated.Add(time.Minute)
	synced.UpdatedAt = syncAt
	synced.LastSyncedAt = &syncAt
	require.Equal(t, cursor, TaskPRWorkflowWaitCursor(&synced),
		"sync timestamps are observation metadata and must not wake a CI wait")

	progress := *pr
	progress.ChecksPassing++
	require.Equal(t, cursor, TaskPRWorkflowWaitCursor(&progress), "passing counts alone must not wake CI")
	progress.ChecksTotal++
	require.Equal(t, cursor, TaskPRWorkflowWaitCursor(&progress))

	changed := *pr
	changed.ChecksState = "success"
	changed.ChecksPassing = 4
	changed.UpdatedAt = updated.Add(time.Minute)
	require.NotEqual(t, cursor, TaskPRWorkflowWaitCursor(&changed))

	// @covers AC-TASKS-STEP-AUTHORITY-006.2
	changed.ChecksState = "failure"
	ambiguous := TaskPRWorkflowWaitObservation(&changed)
	require.Empty(t, ambiguous.State)
	changed.CheckSummary = &CheckSummary{HeadSHA: pr.HeadSHA, Display: &CheckDisplayObservation{
		State: "failure", Source: checkDisplaySourceSelected, ObservedAt: updated, HasActiveChecks: true,
	}}
	failure := TaskPRWorkflowWaitObservation(&changed)
	result, rebase := failure.Compare(cursor)
	require.Equal(t, "ci:updated:failure", result)
	require.False(t, rebase)
	for _, previous := range []string{"legacy", ambiguous.Cursor} {
		result, rebase = failure.Compare(previous)
		require.Empty(t, result)
		require.True(t, rebase)
	}
	result, rebase = failure.Compare(failure.Cursor)
	require.Empty(t, result)
	require.False(t, rebase)
	result, rebase = TaskPRWorkflowWaitObservation(pr).Compare(failure.Cursor)
	require.Empty(t, result)
	require.True(t, rebase)
	changed.ChecksState = "pending"
	require.Equal(t, failure, TaskPRWorkflowWaitObservation(&changed),
		"selected failure with active jobs takes precedence over a pending batch")
	changed.CheckSummary.HeadSHA = "stale"
	require.Empty(t, TaskPRWorkflowWaitObservation(&changed).State)
}

func TestTaskPRWorkflowWaitReportsFailureTwiceWhenOtherChecksKeepRunning(t *testing.T) {
	observedAt := time.Now().UTC()
	pr := &TaskPR{ID: "pr", HeadSHA: "head", ChecksState: "pending"}
	pending := TaskPRWorkflowWaitObservation(pr)
	failed := func(active bool) models.WorkflowWaitCIObservation {
		failing := *pr
		failing.ChecksState = "failure"
		failing.CheckSummary = &CheckSummary{HeadSHA: pr.HeadSHA, Display: &CheckDisplayObservation{
			State: "failure", Source: checkDisplaySourceSelected, ObservedAt: observedAt, HasActiveChecks: active,
		}}
		return TaskPRWorkflowWaitObservation(&failing)
	}
	running, finished := failed(true), failed(false)

	result, rebase := running.Compare(pending.Cursor)
	require.Equal(t, "ci:updated:failure", result)
	require.False(t, rebase)

	result, rebase = finished.Compare(running.Cursor)
	require.Equal(t, "ci:updated:failure", result, "the remaining checks finished")
	require.False(t, rebase)

	result, rebase = running.Compare(finished.Cursor)
	require.Empty(t, result, "a restart under a finished failure must not wake the agent")
	require.True(t, rebase)

	result, _ = finished.Compare(running.Cursor)
	require.Equal(t, "ci:updated:failure", result, "the rerun produced a new outcome")
}
