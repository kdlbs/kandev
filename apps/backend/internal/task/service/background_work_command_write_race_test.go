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

type backgroundWorkWriteGate struct {
	repository.BackgroundWorkRepository
	prepared chan int64
	resume   <-chan struct{}
}

func (r *backgroundWorkWriteGate) CompareAndSwapBackgroundWorkloadAndRun(
	ctx context.Context,
	workload *models.BackgroundWorkload,
	run *models.BackgroundRun,
	expectedRevision *int64,
) (*models.BackgroundWorkload, *models.BackgroundRun, error) {
	if run != nil && run.ID == "first-run" && workload.Command != "" && expectedRevision != nil {
		select {
		case r.prepared <- *expectedRevision:
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
		select {
		case <-r.resume:
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
	return r.BackgroundWorkRepository.CompareAndSwapBackgroundWorkloadAndRun(ctx, workload, run, expectedRevision)
}

// AC-AGENTS-BACKGROUND-WORK-005.11: a delayed command from an older run must
// not attach executable evidence to a command-less replacement run.
func TestBackgroundWorkLateCommandCannotOverwriteCommandlessReplacement(t *testing.T) {
	svc, seedCtx, taskID, sessionID, repo := newBackgroundWorkSession(t)
	ctx, cancel := context.WithTimeout(seedCtx, 10*time.Second)
	defer cancel()

	first := streams.WorkloadRunObservation{
		SessionID: sessionID, WorkID: "inventory", RunID: "first-run",
		Kind: streams.WorkloadKindShell, State: streams.RunStateRunning,
		Title: "Inventory", Revision: 1,
	}
	initial, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, first, taskID, sessionID)
	require.NoError(t, err)
	require.Empty(t, initial.Command)

	resume := make(chan struct{})
	gate := &backgroundWorkWriteGate{
		BackgroundWorkRepository: repo.(repository.BackgroundWorkRepository),
		prepared:                 make(chan int64),
		resume:                   resume,
	}
	svc.backgroundWork = gate

	lateCommand := first
	lateCommand.Revision = 0
	lateCommand.Command = "  printf '%s' 'earlier inventory run'  "
	type result struct {
		observation streams.WorkloadRunObservation
		err         error
	}
	finished := make(chan result, 1)
	go func() {
		committed, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, lateCommand, taskID, sessionID)
		finished <- result{observation: committed, err: err}
	}()

	var preparedRevision int64
	select {
	case preparedRevision = <-gate.prepared:
	case <-ctx.Done():
		t.Fatal("older command never reached the revision guard")
	}
	require.Equal(t, int64(1), preparedRevision)
	replacement := first
	replacement.RunID = "replacement-run"
	replacement.Revision = 0
	second, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, replacement, taskID, sessionID)
	require.NoError(t, err)
	require.Equal(t, replacement.RunID, second.RunID)
	require.Equal(t, int64(2), second.Revision)
	require.Empty(t, second.Command)
	before, err := svc.GetBackgroundWorkload(ctx, sessionID, first.WorkID)
	require.NoError(t, err)
	require.NotNil(t, before)
	t.Logf("old command prepared with revision %d, replacement committed as %q at revision %d, command %q", preparedRevision, before.RunID, before.Revision, before.Command)
	close(resume)

	select {
	case result := <-finished:
		require.NoError(t, result.err)
	case <-ctx.Done():
		t.Fatal("older command writer never finished")
	}
	detail, err := svc.GetBackgroundWorkload(ctx, sessionID, first.WorkID)
	require.NoError(t, err)
	require.NotNil(t, detail)
	workloads, err := svc.ListBackgroundWorkloads(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, workloads, 1)
	require.Equal(t, replacement.RunID, detail.RunID)
	require.Equal(t, replacement.RunID, workloads[0].RunID)
	require.Equal(t, second.Revision, detail.Revision)
	require.Empty(t, detail.Command, "replacement must not expose executable evidence from its predecessor")
	require.Empty(t, workloads[0].Command, "replacement must not expose executable evidence from its predecessor")
}
