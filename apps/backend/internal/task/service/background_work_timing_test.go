package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// @covers AC-AGENTS-BACKGROUND-WORK-TIMING-001.5
func TestBackgroundWorkReplacementRunOwnsStartTime(t *testing.T) {
	launched := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	replacedAt := launched.Add(2 * time.Hour)
	for _, tc := range []struct {
		name             string
		replacementStart *time.Time
	}{
		{name: "replacement with a start", replacementStart: &replacedAt},
		{name: "replacement without a start"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, ctx, taskID, sessionID, _ := newBackgroundWorkSession(t)
			record := func(runID string, startedAt, want *time.Time) {
				t.Helper()
				committed, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, streams.WorkloadRunObservation{
					SessionID: sessionID, WorkID: "poller", RunID: runID, Kind: streams.WorkloadKindShell,
					Title: "CI poller", State: streams.RunStateRunning, StartedAt: startedAt,
				}, taskID, sessionID)
				require.NoError(t, err)
				detail, err := svc.GetBackgroundWorkload(ctx, sessionID, "poller")
				require.NoError(t, err)
				list, err := svc.ListBackgroundWorkloads(ctx, sessionID)
				require.NoError(t, err)
				require.Len(t, list, 1)
				for source, got := range map[string]*time.Time{
					"write": committed.StartedAt, "detail": detail.StartedAt, "list": list[0].StartedAt,
				} {
					requireSameTime(t, want, got, source)
				}
			}
			after := func(d time.Duration) *time.Time {
				at := launched.Add(d)
				return &at
			}

			record("", &launched, &launched)
			record("run-1", after(time.Minute), &launched)
			record("run-1", after(2*time.Minute), &launched)
			record("run-2", tc.replacementStart, tc.replacementStart)
			record("run-1", after(3*time.Hour), tc.replacementStart)
		})
	}
}

// @covers AC-AGENTS-BACKGROUND-WORK-TIMING-001.3
// @covers AC-AGENTS-BACKGROUND-WORK-TIMING-001.4
func TestBackgroundWorkLateOutcomeHasNoFinishTime(t *testing.T) {
	svc, ctx, taskID, sessionID, _ := newBackgroundWorkSession(t)
	const replayedID = `"native":shell:replayed`
	const lateID, observedID, endedID = "late", "observed", "ended"
	started := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	finished := started.Add(3 * time.Minute)
	record := func(workID string, state streams.RunState, finishedAt *time.Time) {
		t.Helper()
		_, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, streams.WorkloadRunObservation{
			SessionID: sessionID, WorkID: workID, Kind: streams.WorkloadKindShell, Title: workID,
			State: state, StartedAt: &started, FinishedAt: finishedAt,
		}, taskID, sessionID)
		require.NoError(t, err)
	}
	requireFinish := func(workID string, state streams.RunState, want *time.Time) {
		t.Helper()
		detail, err := svc.GetBackgroundWorkload(ctx, sessionID, workID)
		require.NoError(t, err)
		require.Equal(t, string(state), detail.State)
		requireSameTime(t, want, detail.FinishedAt, workID)
		requireSameTime(t, &started, detail.StartedAt, workID)
	}

	for _, workID := range []string{lateID, observedID, endedID} {
		record(workID, streams.RunStateRunning, nil)
	}
	record(observedID, streams.RunStateCompleted, &finished)
	settled, err := svc.SettleOpenBackgroundWorkloads(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, settled, 2)
	require.NotNil(t, settled[0].FinishedAt)
	record(replayedID, streams.RunStateRunning, nil)

	replayed, err := svc.ReconcileReplayShellExits(ctx, taskID, sessionID, "native",
		map[string]streams.ReplayShellExit{replayedID: {State: streams.RunStateFailed}})
	require.NoError(t, err)
	require.Len(t, replayed, 1)
	require.Nil(t, replayed[0].FinishedAt)
	record(lateID, streams.RunStateCompleted, &finished)
	requireFinish(replayedID, streams.RunStateFailed, nil)
	requireFinish(lateID, streams.RunStateCompleted, nil)

	repeated := finished.Add(time.Hour)
	record(replayedID, streams.RunStateFailed, &repeated)
	record(lateID, streams.RunStateCompleted, &repeated)
	record(observedID, streams.RunStateCompleted, &repeated)
	record(endedID, streams.RunStateEnded, &repeated)
	requireFinish(replayedID, streams.RunStateFailed, nil)
	requireFinish(lateID, streams.RunStateCompleted, nil)
	requireFinish(observedID, streams.RunStateCompleted, &finished)
	requireFinish(endedID, streams.RunStateEnded, settled[0].FinishedAt)
}

func requireSameTime(t *testing.T, want, got *time.Time, source string) {
	t.Helper()
	if want == nil {
		require.Nil(t, got, source)
		return
	}
	require.NotNil(t, got, source)
	require.WithinDuration(t, *want, *got, time.Microsecond, source)
}
