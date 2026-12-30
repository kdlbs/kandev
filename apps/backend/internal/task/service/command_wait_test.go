package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

func TestCommandWaitOrdering(t *testing.T) {
	for _, state := range []streams.RunState{streams.RunStateCompleted, streams.RunStateFailed, streams.RunStateInterrupted} {
		f := models.CommandFact{}
		exit := streams.WorkloadRunObservation{CommandWait: "exited", State: state}
		require.True(t, advanceCommandFact(&f, exit, 10))
		f.Deadline = 60010
		require.False(t, advanceCommandFact(&f, exit, 11))
		require.False(t, advanceCommandFact(&f, streams.WorkloadRunObservation{CommandWait: "live"}, 12))
		require.EqualValues(t, 60010, f.Deadline)
		consumed := exit
		consumed.CommandWait = "consumed"
		require.True(t, advanceCommandFact(&f, consumed, 60011))
		require.False(t, advanceCommandFact(&f, exit, 60012))
		require.False(t, advanceCommandFact(&f, consumed, 60013))
		require.EqualValues(t, 60011, f.Observed)
	}
}

func TestCommandWaitRejectsReusedIdentity(t *testing.T) {
	f := models.CommandFact{Version: 1, Turn: "original", Call: "call", Generation: 3, Started: 10, Phase: "live"}
	existing := &models.BackgroundRun{CommandWaitJSON: f.Encode()}
	started := time.UnixMilli(10)
	obs := streams.WorkloadRunObservation{CommandWait: "exited", CommandGeneration: 3, Kind: streams.WorkloadKindShell, WorkID: "shell", RunID: "shell", SourceAgentID: "opencode-acp", SourceCallID: "call", OriginTurnID: "other", StartedAt: &started, State: streams.RunStateCompleted}
	s := &Service{}
	save := func() bool {
		return s.recordCommandFact(context.Background(), obs, &models.BackgroundWorkload{}, &models.BackgroundRun{}, existing)
	}
	require.False(t, save())
	obs.OriginTurnID = "original"
	obs.CommandGeneration++
	require.False(t, save())
	obs.CommandGeneration--
	obs.SourceCallID = "other"
	require.False(t, save())
	obs.SourceCallID = "call"
	require.True(t, save())
}

func TestCommandWaitCleanupAndManualTurn(t *testing.T) {
	s := &Service{}
	started := time.UnixMilli(10)
	obs := streams.WorkloadRunObservation{CommandGeneration: 3, Kind: streams.WorkloadKindShell, WorkID: "shell", RunID: "shell", SourceAgentID: "opencode-acp", SourceCallID: "call", StartedAt: &started, State: streams.RunStateUnknown}
	f := models.CommandFact{Version: 1, Call: "call", Generation: 3, Started: 10, Observed: 30, Phase: "live"}
	existing := &models.BackgroundRun{State: "running"}
	save := func() bool {
		existing.CommandWaitJSON = f.Encode()
		run := &models.BackgroundRun{}
		ok := s.recordCommandFact(context.Background(), obs, &models.BackgroundWorkload{}, run, existing)
		if ok && run.CommandWaitJSON != nil {
			f, _ = run.CommandFact()
		}
		return ok
	}
	require.False(t, save(), "prompt cleanup cannot override a live shell")
	f.Phase = "manual"
	obs.CommandWait = "lost"
	require.True(t, save())
	require.Equal(t, "manual", f.Phase)
	obs.CommandWait = "live"
	obs.State = streams.RunStateRunning
	obs.CommandConfirmed = 20
	require.False(t, save())
	obs.CommandConfirmed = time.Now().Add(time.Second).UnixMilli()
	f.Entry += 2
	obs.CommandWait = "confirmed"
	require.False(t, save())
	obs.CommandWait = "live"
	require.True(t, save())
	require.Equal(t, "live", f.Phase)
	f.Phase = "retired"
	obs.CommandWait = "lost"
	obs.State = streams.RunStateUnknown
	require.True(t, save())
	require.Equal(t, "retired", f.Phase)
}

func TestCommandWaitPromptEndAndCoverage(t *testing.T) {
	svc, ctx, taskID, id, repo := newBackgroundWorkSession(t)
	for _, key := range []string{"cleanup-first", "snapshot-first"} {
		launch := unverifiedLaunchObservation(id, key, key+"-call", "turn", "Job")
		launch.SourceAgentID = "opencode-acp"
		record := func(obs streams.WorkloadRunObservation) {
			t.Helper()
			require.NoError(t, svc.RecordBackgroundWorkloadObservation(ctx, obs, taskID, id))
		}
		record(launch)
		cleanup := launch
		cleanup.LaunchOnly = false
		snapshot := cleanup
		started := time.Now().UTC()
		snapshot.StartedAt = &started
		snapshot.State = streams.RunStateRunning
		snapshot.CommandGeneration = 1
		snapshot.CommandWait = "live"
		snapshot.CommandConfirmed = started.UnixMilli()
		if key == "cleanup-first" {
			record(cleanup)
		}
		record(snapshot)
		if key == "snapshot-first" {
			record(cleanup)
		}
		check := func(expected string) {
			t.Helper()
			work, err := repo.GetBackgroundWorkload(ctx, id, key)
			require.NoError(t, err)
			require.Equal(t, expected, work.State)
			run, err := repo.GetBackgroundRun(ctx, id, key)
			require.NoError(t, err)
			require.Equal(t, expected, run.State)
		}
		check("running")
		lost := snapshot
		lost.CommandWait = "lost"
		lost.State = streams.RunStateUnknown
		record(lost)
		check("unknown")
		snapshot.CommandWait = "confirmed"
		snapshot.CommandConfirmed += 30000
		record(snapshot)
		check("running")
		lost.CommandWait = "reset"
		lost.StartedAt = nil
		record(lost)
		record(snapshot)
		check("unknown")
	}
}
