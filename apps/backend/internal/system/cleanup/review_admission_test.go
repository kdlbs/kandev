package cleanup

import (
	"context"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

func TestRetryShrinkRejectsStaleReceipt(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

	createFailedShrink := func(t *testing.T) (*cleanupFixture, *runTestController, *Service, RunView, string) {
		t.Helper()
		f := newCleanupFixture(t)
		seedRunMessages(t, f, now, "retry-task", "retry one", "retry two")
		ctrl := newRunTestController()
		ctrl.free = 100
		ctrl.vacuumResult = VacuumResult{SizeBefore: 10_000, SizeAfter: 6_000, ReclaimedBytes: 4_000}
		opts := ctrl.options()
		opts.Candidates = repoPreviewAdapter{repo: f.tasks}
		svc := startRunService(t, f, opts, now)
		previewID := approveToolSelection(t, svc, 30)
		created, err := svc.Run(ctx, RunRequest{
			PreviewID: previewID, RequestID: "retry-req", BackupChoice: "skip", Shrink: true,
		}, "admin")
		require.NoError(t, err)
		view := waitRun(t, svc, created.ID, 10*time.Second)
		require.Equal(t, "shrink_failed", view.Phase)
		require.Equal(t, "failed", view.Shrink.State)
		require.Equal(t, 0, ctrl.vacuumCalls)
		return f, ctrl, svc, view, created.ID
	}

	t.Run("same generation retry remains allowed", func(t *testing.T) {
		f, ctrl, svc, view, runID := createFailedShrink(t)
		status, err := svc.Get(ctx, true)
		require.NoError(t, err)
		require.NotNil(t, status.Run)
		require.False(t, status.Run.Stale)
		ctrl.free = 100_000
		activated, err := svc.Shrink(ctx, runID)
		require.NoError(t, err)
		require.Equal(t, runID, activated.ID)
		retried := waitRun(t, svc, runID, 10*time.Second)
		require.Equal(t, "succeeded", retried.State)
		require.Equal(t, "succeeded", retried.Shrink.State)
		require.Equal(t, 1, ctrl.vacuumCalls)
		requireReduced(t, f, "retry-task-msg-a", true)
		require.Equal(t, view.ID, runID)
	})

	t.Run("invalidated receipt conflicts without vacuum and is stale", func(t *testing.T) {
		f, ctrl, svc, view, runID := createFailedShrink(t)
		svc.Stop()
		require.NoError(t, svc.InvalidateDatabase())
		ctrl.free = 100_000
		restarted := startRunService(t, f, ctrl.options(), now)
		record, err := readRecord(ctx, f.pool.Reader())
		require.NoError(t, err)
		require.NotNil(t, record.LastRun)
		require.NotEqual(t, record.LastRun.Generation, restarted.currentGeneration())
		status, err := restarted.Get(ctx, true)
		require.NoError(t, err)
		require.NotNil(t, status.Run)
		require.True(t, status.Run.Stale)
		_, err = restarted.Shrink(ctx, runID)
		require.ErrorContains(t, err, "conflict")
		require.Zero(t, ctrl.vacuumCalls)
		after, err := readRecord(ctx, f.pool.Reader())
		require.NoError(t, err)
		require.Nil(t, after.ActiveRun)
		require.NotNil(t, after.LastRun)
		require.Equal(t, "partial", after.LastRun.State)
		require.Equal(t, "shrink_failed", after.LastRun.Phase)
		require.Equal(t, "failed", after.LastRun.Shrink.State)
		require.NotNil(t, view)
	})

	t.Run("active shrink generation is rechecked before vacuum", func(t *testing.T) {
		f, ctrl, svc, _, runID := createFailedShrink(t)
		svc.Stop()
		ctrl.free = 100_000
		_, err := svc.change(ctx, func(r *record, _ *sqlx.Tx) error {
			active := cloneRun(r.LastRun)
			active.State = "running"
			active.Phase = "shrinking"
			active.Error = ""
			active.FinishedAt = nil
			active.Shrink = ShrinkResult{Requested: true, State: "pending"}
			r.ActiveRun = active
			r.LastRun = nil
			return nil
		})
		require.NoError(t, err)
		require.NoError(t, svc.InvalidateDatabase())
		require.NoError(t, svc.shrinkRun(ctx, runID))
		require.Zero(t, ctrl.vacuumCalls)
		record, err := readRecord(ctx, f.pool.Reader())
		require.NoError(t, err)
		require.Nil(t, record.ActiveRun)
		require.NotNil(t, record.LastRun)
		require.Equal(t, "failed", record.LastRun.Shrink.State)
		require.Equal(t, "database_changed", record.LastRun.Shrink.Error)
	})

	_ = createFailedShrink
}

func TestShrinkRechecksCapacityInsideAdmission(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	seedRunMessages(t, f, now, "admission-capacity-task", "payload one")
	ctrl := newRunTestController()
	opts := ctrl.options()
	opts.Candidates = repoPreviewAdapter{repo: f.tasks}
	baseVacuum := opts.Vacuum
	opts.Vacuum = func(vctx context.Context, precheck func(context.Context) error) (VacuumResult, error) {
		ctrl.mu.Lock()
		ctrl.free = 100
		ctrl.mu.Unlock()
		if err := precheck(vctx); err != nil {
			return VacuumResult{}, err
		}
		return baseVacuum(vctx, precheck)
	}
	svc := startRunService(t, f, opts, now)
	previewID := approveToolSelection(t, svc, 30)
	created, err := svc.Run(ctx, RunRequest{
		PreviewID: previewID, RequestID: "admission-capacity", BackupChoice: "skip", Shrink: true,
	}, "admin")
	require.NoError(t, err)
	view := waitRun(t, svc, created.ID, 10*time.Second)
	require.Equal(t, "partial", view.State)
	require.Equal(t, "shrink_failed", view.Phase)
	require.Equal(t, "succeeded", view.Cleanup.State)
	require.NotNil(t, view.Shrink)
	require.Equal(t, "failed", view.Shrink.State)
	require.Equal(t, "insufficient_space", view.Shrink.Error)
	require.Zero(t, ctrl.vacuumCalls, "vacuum must not run after admission capacity recheck fails")
}

func TestStoppedServiceRejectsNewWork(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	messageID, _ := seedRunMessages(t, f, now, "stopped-task", "stopped payload")
	svc := startRunService(t, f, Options{}, now)
	previewID := approveToolSelection(t, svc, 30)
	beforeStop, err := readRecord(ctx, f.pool.Reader())
	require.NoError(t, err)
	require.NotNil(t, beforeStop.Operation)
	svc.Stop()
	require.NoError(t, svc.InvalidateDatabase())

	_, err = svc.Analyze(ctx, Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
	})
	require.ErrorContains(t, err, "quiesced")
	_, err = svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "stopped-run", BackupChoice: "skip"}, "admin")
	require.ErrorContains(t, err, "quiesced")
	_, err = svc.Shrink(ctx, "run-id")
	require.ErrorContains(t, err, "quiesced")
	_, err = svc.SaveSchedule(ctx, ScheduleUpdate{Revision: 1, Enabled: false})
	require.ErrorContains(t, err, "quiesced")
	_, err = svc.Cancel(ctx, previewID)
	require.ErrorContains(t, err, "quiesced")
	require.ErrorContains(t, svc.CheckSchedule(ctx), "quiesced")
	afterStop, err := readRecord(ctx, f.pool.Reader())
	require.NoError(t, err)
	require.NotNil(t, afterStop.Operation)
	require.Equal(t, beforeStop.Operation.ID, afterStop.Operation.ID)
	require.Equal(t, "succeeded", afterStop.Operation.State)
	require.Nil(t, afterStop.ActiveRun)

	svc.Start(ctx)
	_, err = svc.Analyze(ctx, Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
	})
	require.ErrorContains(t, err, "quiesced")
	requireReduced(t, f, messageID, false)

	restarted := startRunService(t, f, Options{}, now)
	freshPreview := approveToolSelection(t, restarted, 30)
	created, err := restarted.Run(ctx, RunRequest{PreviewID: freshPreview, RequestID: "restarted-run", BackupChoice: "skip"}, "admin")
	require.NoError(t, err)
	view := waitRun(t, restarted, created.ID, 10*time.Second)
	require.Equal(t, "succeeded", view.State)
	requireReduced(t, f, messageID, true)
}
