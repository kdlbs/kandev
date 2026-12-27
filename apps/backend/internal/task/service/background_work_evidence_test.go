package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
)

func unverifiedLaunchObservation(
	sessionID, workID, sourceCallID, originTurnID, title string,
) streams.WorkloadRunObservation {
	return streams.WorkloadRunObservation{
		SessionID:    sessionID,
		WorkID:       workID,
		RunID:        workID,
		Kind:         streams.WorkloadKindShell,
		Title:        title,
		State:        streams.RunStateUnknown,
		SourceCallID: sourceCallID,
		OriginTurnID: originTurnID,
		LaunchOnly:   true,
	}
}

// TestUnverifiedBackgroundLaunchDoesNotReplaceRunEvidence covers the writer
// precedence: a launch creates Unknown history once, duplicate cleanup keeps
// the revision, a late outcome refines the same run, and owned evidence loss
// moves only that run.
func TestUnverifiedBackgroundLaunchDoesNotReplaceRunEvidence(t *testing.T) {
	svc, ctx, taskID, sessionID, repo := newBackgroundWorkSession(t)

	launch := unverifiedLaunchObservation(sessionID, "shell-a", "call-a", "turn-launch", "PR poller")
	committed, changed, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, launch, taskID, sessionID)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, streams.RunStateUnknown, committed.State)
	require.Equal(t, int64(1), committed.Revision)

	_, changed, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, launch, taskID, sessionID)
	require.NoError(t, err)
	require.False(t, changed, "a duplicate launch must preserve the committed revision")
	stored, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-a")
	require.NoError(t, err)
	require.Equal(t, int64(1), stored.Revision)

	cleanup := launch
	cleanup.LaunchOnly = false
	cleanup.SourceCallID = ""
	cleanup.OriginTurnID = ""
	committed, changed, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, cleanup, taskID, sessionID)
	require.NoError(t, err)
	require.False(t, changed, "identical cleanup must not republish the unknown row")
	require.Equal(t, int64(1), committed.Revision)
	require.Equal(t, "call-a", committed.SourceCallID)
	require.Equal(t, "turn-launch", committed.OriginTurnID)

	sibling := streams.WorkloadRunObservation{
		SessionID:    sessionID,
		WorkID:       "shell-b",
		RunID:        "shell-b",
		Kind:         streams.WorkloadKindShell,
		Title:        "Local tests",
		State:        streams.RunStateRunning,
		SourceCallID: "call-b",
		OriginTurnID: "turn-launch",
	}
	_, changed, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, sibling, taskID, sessionID)
	require.NoError(t, err)
	require.True(t, changed)

	exitCode := 0
	finishedAt := time.Now().UTC()
	completed := launch
	completed.LaunchOnly = false
	completed.State = streams.RunStateCompleted
	completed.ExitCode = &exitCode
	completed.FinishedAt = &finishedAt
	committed, changed, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, completed, taskID, sessionID)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, streams.RunStateCompleted, committed.State)
	require.NotNil(t, committed.ExitCode)
	require.Equal(t, 0, *committed.ExitCode)
	require.Equal(t, "call-a", committed.SourceCallID)
	require.Equal(t, "turn-launch", committed.OriginTurnID)

	run, err := repo.GetBackgroundRun(ctx, sessionID, "shell-a")
	require.NoError(t, err)
	require.NotNil(t, run)
	require.Equal(t, string(streams.RunStateCompleted), run.State)
	require.Equal(t, &exitCode, run.ExitCode)

	replay := launch
	replay.OriginTurnID = ""
	committed, changed, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, replay, taskID, sessionID)
	require.NoError(t, err)
	require.False(t, changed, "launch replay must not replace a terminal outcome")
	require.Equal(t, streams.RunStateCompleted, committed.State)
	require.NotNil(t, committed.ExitCode)
	require.Equal(t, 0, *committed.ExitCode)
	require.Equal(t, "turn-launch", committed.OriginTurnID)

	loss := sibling
	loss.State = streams.RunStateUnknown
	_, changed, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, loss, taskID, sessionID)
	require.NoError(t, err)
	require.True(t, changed)
	storedSibling, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-b")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateUnknown), storedSibling.State)
	storedA, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-a")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateCompleted), storedA.State,
		"evidence loss for one run must not move its terminal sibling")
}

// TestLaunchOnlyFillsHistoryWithoutReplacingLiveState pins that a launch adds
// missing metadata and never downgrades a verified live run.
func TestLaunchOnlyFillsHistoryWithoutReplacingLiveState(t *testing.T) {
	svc, ctx, taskID, sessionID, repo := newBackgroundWorkSession(t)

	live := streams.WorkloadRunObservation{
		SessionID: sessionID,
		WorkID:    "shell-live",
		RunID:     "shell-live",
		Kind:      streams.WorkloadKindShell,
		State:     streams.RunStateRunning,
	}
	_, changed, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, live, taskID, sessionID)
	require.NoError(t, err)
	require.True(t, changed)

	launch := unverifiedLaunchObservation(sessionID, "shell-live", "call-live", "turn-live", "watch checks")
	committed, changed, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, launch, taskID, sessionID)
	require.NoError(t, err)
	require.True(t, changed, "filling missing launch metadata advances the revision")
	require.Equal(t, streams.RunStateRunning, committed.State,
		"a launch must not replace verified live state")
	require.Equal(t, "watch checks", committed.Title)
	require.Equal(t, "call-live", committed.SourceCallID)
	require.Equal(t, int64(2), committed.Revision)

	_, changed, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, launch, taskID, sessionID)
	require.NoError(t, err)
	require.False(t, changed)
	stored, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-live")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateRunning), stored.State)
	require.Equal(t, int64(2), stored.Revision)

	// A launch replay never replaces metadata or controls already established
	// by a stronger live observation.
	populated := streams.WorkloadRunObservation{
		SessionID:    sessionID,
		WorkID:       "shell-populated",
		RunID:        "shell-populated",
		Kind:         streams.WorkloadKindShell,
		Title:        "live watcher",
		State:        streams.RunStateRunning,
		SourceCallID: "call-live",
		OriginTurnID: "turn-live",
		Output:       "live output",
		Capabilities: streams.WorkloadCapabilities{
			Discovery: "snapshot",
			Output:    "stream",
			Actions: map[streams.WorkloadActionKind]streams.ActionCapability{
				streams.WorkloadActionStop: {Supported: true, Available: true},
			},
		},
	}
	_, changed, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, populated, taskID, sessionID)
	require.NoError(t, err)
	require.True(t, changed)

	replay := unverifiedLaunchObservation(sessionID, "shell-populated", "call-launch", "turn-launch", "launch title")
	replay.Output = "launch output"
	replay.Capabilities = streams.InspectionOnlyWorkloadCapabilities()
	committed, changed, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, replay, taskID, sessionID)
	require.NoError(t, err)
	require.False(t, changed, "a launch replay must not rewrite accepted live metadata")
	require.Equal(t, streams.RunStateRunning, committed.State)
	require.Equal(t, "live watcher", committed.Title)
	require.Equal(t, "call-live", committed.SourceCallID)
	require.Equal(t, "live output", committed.Output)
	require.Equal(t, "snapshot", committed.Capabilities.Discovery)
	require.Equal(t, "stream", committed.Capabilities.Output)
	require.True(t, committed.Capabilities.Actions[streams.WorkloadActionStop].Available)
	stored, err = repo.GetBackgroundWorkload(ctx, sessionID, "shell-populated")
	require.NoError(t, err)
	require.Equal(t, "live watcher", stored.Title)
	require.Equal(t, "live output", stored.Output)
	require.Equal(t, int64(1), stored.Revision)
}

// TestBackgroundWorkRunKeepsItsOwnOutcome pins that a delayed nonterminal
// observation for one run cannot inherit another run's terminal outcome.
func TestBackgroundWorkRunKeepsItsOwnOutcome(t *testing.T) {
	svc, ctx, taskID, sessionID, repo := newBackgroundWorkSession(t)

	exitCode := 0
	finishedAt := time.Now().UTC()
	runA := streams.WorkloadRunObservation{
		SessionID:    sessionID,
		WorkID:       "shell-shared",
		RunID:        "run-a",
		Kind:         streams.WorkloadKindShell,
		Title:        "first run",
		State:        streams.RunStateCompleted,
		SourceCallID: "call-a",
		ExitCode:     &exitCode,
		FinishedAt:   &finishedAt,
	}
	_, changed, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, runA, taskID, sessionID)
	require.NoError(t, err)
	require.True(t, changed)

	runB := streams.WorkloadRunObservation{
		SessionID:    sessionID,
		WorkID:       "shell-shared",
		RunID:        "run-b",
		Kind:         streams.WorkloadKindShell,
		Title:        "second run",
		State:        streams.RunStateRunning,
		SourceCallID: "call-b",
	}
	_, changed, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, runB, taskID, sessionID)
	require.NoError(t, err)
	require.True(t, changed)
	storedB, err := repo.GetBackgroundRun(ctx, sessionID, "run-b")
	require.NoError(t, err)
	require.NotNil(t, storedB)
	require.NotEqual(t, string(streams.RunStateCompleted), storedB.State,
		"run B must not inherit run A's terminal outcome")
	require.Nil(t, storedB.ExitCode)

	failedExit := 2
	runBFailed := runB
	runBFailed.State = streams.RunStateFailed
	runBFailed.ExitCode = &failedExit
	runBFailed.FinishedAt = &finishedAt
	_, changed, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, runBFailed, taskID, sessionID)
	require.NoError(t, err)
	require.True(t, changed)
	storedB, err = repo.GetBackgroundRun(ctx, sessionID, "run-b")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateFailed), storedB.State)
	require.Equal(t, &failedExit, storedB.ExitCode)

	delayedStart := runB
	delayedStart.State = streams.RunStateRunning
	_, changed, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, delayedStart, taskID, sessionID)
	require.NoError(t, err)
	require.False(t, changed, "a delayed start must not reopen its own terminal run")
	storedB, err = repo.GetBackgroundRun(ctx, sessionID, "run-b")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateFailed), storedB.State)
	require.Equal(t, &failedExit, storedB.ExitCode)

	storedA, err := repo.GetBackgroundRun(ctx, sessionID, "run-a")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateCompleted), storedA.State)
	require.Equal(t, &exitCode, storedA.ExitCode)
}

func TestBackgroundWorkCommandBelongsToCurrentRun(t *testing.T) {
	svc, ctx, taskID, sessionID, repo := newBackgroundWorkSession(t)
	firstRun := streams.WorkloadRunObservation{
		SessionID: sessionID,
		WorkID:    "shell-reused",
		RunID:     "run-first",
		Kind:      streams.WorkloadKindShell,
		Title:     "First execution",
		Command:   "npm run build --watch",
		State:     streams.RunStateRunning,
		Revision:  1,
	}
	_, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, firstRun, taskID, sessionID)
	require.NoError(t, err)

	sameRunUpdate := firstRun
	sameRunUpdate.Title = "First execution metadata refreshed"
	sameRunUpdate.Command = ""
	sameRunUpdate.Revision = 2
	committed, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, sameRunUpdate, taskID, sessionID)
	require.NoError(t, err)
	require.Equal(t, firstRun.Command, committed.Command, "same-run metadata refresh keeps its established command")

	replacement := sameRunUpdate
	replacement.RunID = "run-next"
	replacement.Title = "Replacement execution"
	replacement.Command = ""
	replacement.Revision = 3
	committed, _, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, replacement, taskID, sessionID)
	require.NoError(t, err)
	require.Empty(t, committed.Command, "replacement run without command must not inherit the previous command")
	require.Equal(t, "run-next", committed.RunID)

	stored, err := repo.GetBackgroundWorkload(ctx, sessionID, replacement.WorkID)
	require.NoError(t, err)
	require.Empty(t, stored.Command, "replacement command must be durably cleared")

	reloaded, err := svc.GetBackgroundWorkload(ctx, sessionID, replacement.WorkID)
	require.NoError(t, err)
	require.Empty(t, reloaded.Command)
	require.Equal(t, "run-next", reloaded.RunID, "API reload projection identifies the replacement run")

	staleUpdate := firstRun
	staleUpdate.Title = "Delayed first execution metadata"
	staleUpdate.State = streams.RunStateCompleted
	staleUpdate.Command = firstRun.Command
	staleUpdate.Revision = 4
	committed, _, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, staleUpdate, taskID, sessionID)
	require.NoError(t, err)
	require.Empty(t, committed.Command, "an older run must not restore its command on the current projection")
	require.Equal(t, "Replacement execution", committed.Title, "an older run must not replace the current title")
	require.Equal(t, streams.RunStateRunning, committed.State, "an older run must not replace the current state")
	require.Equal(t, "run-next", committed.RunID)
}

type conflictOnceBackgroundWorkRepository struct {
	repository.BackgroundWorkRepository
	calls int
}

func (r *conflictOnceBackgroundWorkRepository) CompareAndSwapBackgroundWorkloadAndRun(
	ctx context.Context,
	workload *models.BackgroundWorkload,
	run *models.BackgroundRun,
	expectedRevision *int64,
) (*models.BackgroundWorkload, *models.BackgroundRun, error) {
	r.calls++
	if r.calls == 1 {
		return nil, nil, repository.ErrBackgroundWorkVersionConflict
	}
	return r.BackgroundWorkRepository.CompareAndSwapBackgroundWorkloadAndRun(
		ctx, workload, run, expectedRevision,
	)
}

// TestRecordBackgroundWorkRetriesStalePairWrite pins the optimistic retry:
// a writer that loses the revision race rebuilds from the current row before
// committing the paired projection.
func TestRecordBackgroundWorkRetriesStalePairWrite(t *testing.T) {
	svc, ctx, taskID, sessionID, repoLister := newBackgroundWorkSession(t)
	repo := repoLister.(repository.BackgroundWorkRepository)
	wrapped := &conflictOnceBackgroundWorkRepository{BackgroundWorkRepository: repo}
	svc.backgroundWork = wrapped

	obs := streams.WorkloadRunObservation{
		SessionID: sessionID,
		WorkID:    "shell-retry",
		RunID:     "shell-retry",
		Kind:      streams.WorkloadKindShell,
		Title:     "retry writer",
		State:     streams.RunStateRunning,
	}
	_, changed, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, obs, taskID, sessionID)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, 2, wrapped.calls, "the stale compare-and-set must retry once")

	stored, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-retry")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateRunning), stored.State)
	require.Equal(t, int64(1), stored.Revision)
	run, err := repo.GetBackgroundRun(ctx, sessionID, "shell-retry")
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateRunning), run.State)
}
