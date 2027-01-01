package cleanup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/system/database"
)

type runTestController struct {
	mu           sync.Mutex
	volumes      VolumeMeasurement
	free         int64
	freeErr      error
	requirement  int64
	reqErr       error
	backupErr    error
	verifyErr    error
	vacuumErr    error
	vacuumResult VacuumResult
	backupCalls  int
	verifyCalls  int
	vacuumCalls  int
	vacuumHook   func()
}

func newRunTestController() *runTestController {
	databaseBytes := int64(10_000)
	walBytes := int64(1_000)
	backupBytes := int64(2_000)
	recoveryBytes := int64(0)
	freeBytes := int64(1_000_000)
	return &runTestController{
		volumes: VolumeMeasurement{
			Database: &databaseBytes, WAL: &walBytes, Backups: &backupBytes,
			Recovery: &recoveryBytes, DiskFree: &freeBytes, Measured: true,
		},
		free: freeBytes, requirement: 5_000,
	}
}

func (c *runTestController) options() Options {
	return Options{
		MeasureVolumes: func(context.Context) (VolumeMeasurement, error) {
			c.mu.Lock()
			defer c.mu.Unlock()
			copy := c.volumes
			copy.Database = cloneInt64(c.volumes.Database)
			copy.WAL = cloneInt64(c.volumes.WAL)
			copy.Backups = cloneInt64(c.volumes.Backups)
			copy.Recovery = cloneInt64(c.volumes.Recovery)
			copy.DiskFree = cloneInt64(c.volumes.DiskFree)
			return copy, nil
		},
		FreeSpace: func(string) (int64, error) {
			c.mu.Lock()
			defer c.mu.Unlock()
			return c.free, c.freeErr
		},
		BackupRequirement: func(context.Context) (int64, error) {
			c.mu.Lock()
			defer c.mu.Unlock()
			return c.requirement, c.reqErr
		},
		CreateBackup: func(context.Context) (string, error) {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.backupCalls++
			if c.backupErr != nil {
				return "", c.backupErr
			}
			return `{"name":"backup-1.db","size_bytes":2048}`, nil
		},
		VerifyBackup: func(context.Context, string) error {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.verifyCalls++
			return c.verifyErr
		},
		Vacuum: func(ctx context.Context, precheck func(context.Context) error) (VacuumResult, error) {
			if precheck != nil {
				if err := precheck(ctx); err != nil {
					return VacuumResult{}, err
				}
			}
			c.mu.Lock()
			defer c.mu.Unlock()
			c.vacuumCalls++
			if c.vacuumHook != nil {
				c.vacuumHook()
			}
			if c.vacuumErr != nil {
				return VacuumResult{}, c.vacuumErr
			}
			return c.vacuumResult, nil
		},
	}
}

func seedRunMessages(t *testing.T, f *cleanupFixture, now time.Time, taskID string, labels ...string) (string, string) {
	t.Helper()
	sessionID := f.seedTask(taskID, "COMPLETED", false)
	turnID := "turn-" + taskID
	for index, label := range labels {
		f.seedMessage(taskID+"-msg-"+string(rune('a'+index)), taskID, sessionID, turnID, "tool_execute", shellPayload(label))
	}
	f.setTaskTimes(taskID, sessionID, turnID, now.AddDate(0, 0, -60))
	return taskID + "-msg-a", sessionID
}

func startRunService(t *testing.T, f *cleanupFixture, options Options, now time.Time) *Service {
	t.Helper()
	if options.Candidates == nil {
		options.Candidates = repoPreviewAdapter{repo: f.tasks}
	}
	options.DatabasePath = f.path
	options.HomeDir = filepath.Dir(f.path)
	options.Now = func() time.Time { return now }
	if options.PageRows == 0 {
		options.PageRows = 1
	}
	if options.RunStepDelay == 0 {
		options.RunStepDelay = time.Millisecond
	}
	svc := New(f.pool, options)
	svc.Start(context.Background())
	t.Cleanup(svc.Stop)
	return svc
}

func approveToolSelection(t *testing.T, svc *Service, ageDays int) string {
	t.Helper()
	id, err := svc.Analyze(context.Background(), Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: ageDays, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
	})
	require.NoError(t, err)
	status := waitAnalysis(t, svc, id, 10*time.Second)
	require.Equal(t, "succeeded", status.Last.State, "state=%s coverage=%+v", status.Last.State, status.Last.Coverage)
	return id
}

func waitRun(t *testing.T, svc *Service, runID string, timeout time.Duration) RunView {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		status, err := svc.Get(context.Background(), true)
		require.NoError(t, err)
		if status.Run != nil && status.Run.ID == runID && status.Run.State != "running" {
			return *status.Run
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("run %s did not finish", runID)
	return RunView{}
}

func requireReduced(t *testing.T, f *cleanupFixture, messageID string, reduced bool) {
	t.Helper()
	raw := f.messageMetadata(messageID)
	if reduced {
		require.Contains(t, raw, "payload_retention", messageID)
	} else {
		require.NotContains(t, raw, "payload_retention", messageID)
	}
}

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.1
func TestApprovalReplay(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	ctx := context.Background()

	t.Run("single use approval and duplicate request", func(t *testing.T) {
		f := newCleanupFixture(t)
		seedRunMessages(t, f, now, "run-task", "run one", "run two")
		ctrl := newRunTestController()
		svc := startRunService(t, f, ctrl.options(), now)
		previewID := approveToolSelection(t, svc, 30)
		beforeRecord, err := readRecord(ctx, f.pool.Reader())
		require.NoError(t, err)

		created, err := svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "req-1", BackupChoice: "backup"}, "admin-1")
		require.NoError(t, err)
		view := waitRun(t, svc, created.ID, 10*time.Second)
		require.Equal(t, "succeeded", view.State)
		require.Equal(t, "complete", view.Phase)
		require.Equal(t, int64(2), view.AppliedRows)
		require.Greater(t, view.AppliedBytes, int64(0))
		require.Equal(t, 2, view.PagesCommitted)
		require.NotNil(t, view.Backup)
		require.True(t, view.Backup.Verified)
		require.Equal(t, "verified", view.Backup.State)
		require.Equal(t, int64(2048), view.Backup.SizeBytes)
		require.Equal(t, 1, ctrl.backupCalls)
		require.Equal(t, 1, ctrl.verifyCalls)
		requireReduced(t, f, "run-task-msg-a", true)
		requireReduced(t, f, "run-task-msg-b", true)
		afterRecord, err := readRecord(ctx, f.pool.Reader())
		require.NoError(t, err)
		require.Equal(t, beforeRecord.Revision, afterRecord.Revision, "manual run must not change recurrence")
		require.NotNil(t, afterRecord.LastRun)
		require.NotNil(t, view.Measurements)
		require.True(t, view.Measurements.Available)
		require.NotNil(t, view.Measurements.DatabaseDelta)
		require.NotNil(t, view.Measurements.NetDiskDelta)
		manifestCount := countPreviewManifests(t, f, previewID)
		require.Zero(t, manifestCount)

		replay, err := svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "req-1", BackupChoice: "backup"}, "admin-1")
		require.NoError(t, err)
		require.Equal(t, created.ID, replay.ID)
		require.Equal(t, 1, ctrl.backupCalls)
		_, err = svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "req-2", BackupChoice: "backup"}, "admin-1")
		require.ErrorContains(t, err, "preview_consumed")
	})

	t.Run("failed backup blocks mutation", func(t *testing.T) {
		f := newCleanupFixture(t)
		seedRunMessages(t, f, now, "backup-task", "backup one", "backup two")
		ctrl := newRunTestController()
		svc := startRunService(t, f, ctrl.options(), now)
		previewID := approveToolSelection(t, svc, 30)

		ctrl.backupErr = errors.New("disk full")
		created, err := svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "backup-req", BackupChoice: "backup"}, "admin-1")
		require.NoError(t, err)
		view := waitRun(t, svc, created.ID, 10*time.Second)
		require.Equal(t, "failed", view.State)
		require.Equal(t, "backup_failed", view.Phase)
		require.Equal(t, "backup_failed", view.Error)
		require.Equal(t, "failed", view.Backup.State)
		require.False(t, view.Backup.Verified)
		require.Zero(t, view.AppliedRows)
		requireReduced(t, f, "backup-task-msg-a", false)
		requireReduced(t, f, "backup-task-msg-b", false)
		require.Zero(t, countPreviewManifests(t, f, previewID))
		_, err = svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "backup-req-2", BackupChoice: "backup"}, "admin-1")
		require.ErrorContains(t, err, "preview_consumed")
	})

	t.Run("unverified backup blocks mutation", func(t *testing.T) {
		f := newCleanupFixture(t)
		seedRunMessages(t, f, now, "verify-task", "verify one")
		ctrl := newRunTestController()
		ctrl.verifyErr = errors.New("digest mismatch")
		svc := startRunService(t, f, ctrl.options(), now)
		previewID := approveToolSelection(t, svc, 30)
		created, err := svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "verify-req", BackupChoice: "backup"}, "admin-1")
		require.NoError(t, err)
		view := waitRun(t, svc, created.ID, 10*time.Second)
		require.Equal(t, "failed", view.State)
		require.Equal(t, "backup_failed", view.Phase)
		require.Equal(t, "backup_unverified", view.Error)
		require.False(t, view.Backup.Verified)
		require.Equal(t, 1, ctrl.verifyCalls)
		requireReduced(t, f, "verify-task-msg-a", false)
	})

	t.Run("insufficient backup space blocks before backup", func(t *testing.T) {
		f := newCleanupFixture(t)
		seedRunMessages(t, f, now, "space-task", "space one")
		ctrl := newRunTestController()
		ctrl.free = 10
		svc := startRunService(t, f, ctrl.options(), now)
		previewID := approveToolSelection(t, svc, 30)
		created, err := svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "space-req", BackupChoice: "backup"}, "admin-1")
		require.NoError(t, err)
		view := waitRun(t, svc, created.ID, 10*time.Second)
		require.Equal(t, "failed", view.State)
		require.Equal(t, "backup_failed", view.Phase)
		require.Equal(t, "insufficient_space", view.Error)
		require.Zero(t, ctrl.backupCalls)
		requireReduced(t, f, "space-task-msg-a", false)
	})

	// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.3
	t.Run("repository content counts against backup space", func(t *testing.T) {
		f := newCleanupFixture(t)
		seedRunMessages(t, f, now, "content-task", "content one")
		ctrl := newRunTestController()
		options := ctrl.options()
		options.BackupContentBytes = func(context.Context) (int64, error) { return ctrl.free, nil }
		svc := startRunService(t, f, options, now)
		previewID := approveToolSelection(t, svc, 30)
		created, err := svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "content-req", BackupChoice: "backup"}, "admin-1")
		require.NoError(t, err)
		view := waitRun(t, svc, created.ID, 10*time.Second)
		require.Equal(t, "insufficient_space", view.Error)
		require.Zero(t, ctrl.backupCalls)
		requireReduced(t, f, "content-task-msg-a", false)
	})

	t.Run("changed candidate and new message are never admitted", func(t *testing.T) {
		f := newCleanupFixture(t)
		firstID, sessionID := seedRunMessages(t, f, now, "stale-task", "stale one", "stale two")
		ctrl := newRunTestController()
		svc := startRunService(t, f, ctrl.options(), now)
		oldPreview := approveToolSelection(t, svc, 30)

		changed := shellPayload("changed after analysis")
		_, err := f.pool.Writer().Exec(f.pool.Writer().Rebind(`UPDATE task_session_messages SET metadata=? WHERE id=?`),
			mustJSON(t, changed), firstID)
		require.NoError(t, err)
		f.seedMessage("stale-task-msg-c", "stale-task", sessionID, "turn-stale-task", "tool_execute", shellPayload("new after analysis"))
		f.setTaskTimes("stale-task", sessionID, "turn-stale-task", now.AddDate(0, 0, -60))
		previewID := approveToolSelection(t, svc, 30)
		require.NotEqual(t, oldPreview, previewID)
		_, err = svc.Run(ctx, RunRequest{PreviewID: oldPreview, RequestID: "old", BackupChoice: "skip"}, "admin-1")
		require.ErrorContains(t, err, "stale_preview")

		changedAgain := shellPayload("changed after approval")
		_, err = f.pool.Writer().Exec(f.pool.Writer().Rebind(`UPDATE task_session_messages SET metadata=? WHERE id=?`),
			mustJSON(t, changedAgain), firstID)
		require.NoError(t, err)
		f.seedMessage("stale-task-msg-d", "stale-task", sessionID, "turn-stale-task", "tool_execute", shellPayload("newer after approval"))
		f.setTaskTimes("stale-task", sessionID, "turn-stale-task", now.AddDate(0, 0, -60))
		created, err := svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "changed-req", BackupChoice: "skip"}, "admin-1")
		require.NoError(t, err)
		view := waitRun(t, svc, created.ID, 10*time.Second)
		require.Equal(t, "succeeded", view.State)
		require.Equal(t, int64(2), view.AppliedRows)
		require.GreaterOrEqual(t, view.Skipped["changed"], int64(1))
		requireReduced(t, f, firstID, false)
		requireReduced(t, f, "stale-task-msg-b", true)
		requireReduced(t, f, "stale-task-msg-c", true)
		requireReduced(t, f, "stale-task-msg-d", false)
	})
}

func countPreviewManifests(t *testing.T, f *cleanupFixture, previewID string) int {
	t.Helper()
	var count int
	require.NoError(t, f.pool.Reader().Get(&count, `SELECT COUNT(*) FROM settings WHERE key=?`, previewManifestKey(previewID)))
	return count
}

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.2
func TestShrinkRecovery(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	ctx := context.Background()

	t.Run("shrink measures file sizes and reports separately", func(t *testing.T) {
		f := newCleanupFixture(t)
		writer := f.pool.Writer()
		_, err := writer.Exec(`CREATE TABLE shrink_frag (id INTEGER PRIMARY KEY, value BLOB)`)
		require.NoError(t, err)
		for i := 0; i < 300; i++ {
			_, err = writer.Exec(`INSERT INTO shrink_frag(value) VALUES (?)`, make([]byte, 8192))
			require.NoError(t, err)
		}
		_, err = writer.Exec(`DELETE FROM shrink_frag WHERE id <= 250`)
		require.NoError(t, err)
		_, _ = writer.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
		seedRunMessages(t, f, now, "shrink-task", "shrink one", "shrink two")

		dbSvc := database.NewService(f.pool, f.path, database.ResetDirs{}, nil, nil)
		t.Cleanup(dbSvc.StopBackground)
		options := Options{
			Database: dbSvc, FreeSpace: func(string) (int64, error) { return 1 << 40, nil },
			Vacuum: func(vctx context.Context, precheck func(context.Context) error) (VacuumResult, error) {
				before, after, reclaimed, vacuumErr := dbSvc.VacuumNow(vctx, precheck)
				return VacuumResult{SizeBefore: before, SizeAfter: after, ReclaimedBytes: reclaimed}, vacuumErr
			},
		}
		svc := startRunService(t, f, options, now)
		previewID := approveToolSelection(t, svc, 30)
		created, err := svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "shrink-req", BackupChoice: "skip", Shrink: true}, "admin-1")
		require.NoError(t, err)
		view := waitRun(t, svc, created.ID, 20*time.Second)
		require.Equal(t, "succeeded", view.State)
		require.NotNil(t, view.Cleanup)
		require.Equal(t, "succeeded", view.Cleanup.State)
		require.Equal(t, int64(2), view.Cleanup.AppliedRows)
		require.NotNil(t, view.Shrink)
		require.Equal(t, "succeeded", view.Shrink.State)
		require.NotNil(t, view.Shrink.SizeBefore)
		require.NotNil(t, view.Shrink.SizeAfter)
		require.NotNil(t, view.Shrink.ReclaimedBytes)
		require.LessOrEqual(t, *view.Shrink.SizeAfter, *view.Shrink.SizeBefore)
		require.Equal(t, *view.Shrink.SizeBefore-*view.Shrink.SizeAfter, *view.Shrink.ReclaimedBytes)
		require.NotNil(t, view.Measurements)
		require.True(t, view.Measurements.Available)
		require.NotNil(t, view.Measurements.Database.Before)
		require.NotNil(t, view.Measurements.Database.After)
		require.NotNil(t, view.Measurements.DatabaseDelta)
		require.NotNil(t, view.Measurements.NetDiskDelta)
		requireReduced(t, f, "shrink-task-msg-a", true)
		requireReduced(t, f, "shrink-task-msg-b", true)
		info, err := os.Stat(f.path)
		require.NoError(t, err)
		require.Greater(t, info.Size(), int64(0))
	})

	t.Run("failed shrink retries alone without repeating deletion", func(t *testing.T) {
		f := newCleanupFixture(t)
		seedRunMessages(t, f, now, "retry-task", "retry one", "retry two")
		ctrl := newRunTestController()
		ctrl.free = 100
		ctrl.vacuumResult = VacuumResult{SizeBefore: 10_000, SizeAfter: 6_000, ReclaimedBytes: 4_000}
		ctrl.vacuumHook = func() {
			value := int64(6_000)
			ctrl.volumes.Database = &value
		}
		adapter := &countingApplyAdapter{repoPreviewAdapter: repoPreviewAdapter{repo: f.tasks}}
		options := ctrl.options()
		options.Candidates = adapter
		svc := startRunService(t, f, options, now)
		previewID := approveToolSelection(t, svc, 30)
		created, err := svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "retry-req", BackupChoice: "skip", Shrink: true}, "admin-1")
		require.NoError(t, err)
		view := waitRun(t, svc, created.ID, 10*time.Second)
		require.Equal(t, "partial", view.State)
		require.Equal(t, "shrink_failed", view.Phase)
		require.Equal(t, "shrink_failed", view.Error)
		require.Equal(t, "succeeded", view.Cleanup.State)
		require.Equal(t, int64(2), view.Cleanup.AppliedRows)
		require.Equal(t, "failed", view.Shrink.State)
		require.Equal(t, "insufficient_space", view.Shrink.Error)
		require.Equal(t, 2, adapter.calls)
		requireReduced(t, f, "retry-task-msg-a", true)
		requireReduced(t, f, "retry-task-msg-b", true)

		ctrl.free = 100_000
		activated, err := svc.Shrink(ctx, created.ID)
		require.NoError(t, err)
		require.Equal(t, created.ID, activated.ID)
		retried := waitRun(t, svc, created.ID, 10*time.Second)
		require.Equal(t, "succeeded", retried.State)
		require.Equal(t, "succeeded", retried.Cleanup.State)
		require.Equal(t, int64(2), retried.Cleanup.AppliedRows)
		require.Equal(t, "succeeded", retried.Shrink.State)
		require.NotNil(t, retried.Shrink.SizeBefore)
		require.Equal(t, int64(10_000), *retried.Shrink.SizeBefore)
		require.NotNil(t, retried.Shrink.SizeAfter)
		require.Equal(t, int64(6_000), *retried.Shrink.SizeAfter)
		require.NotNil(t, retried.Shrink.ReclaimedBytes)
		require.Equal(t, int64(4_000), *retried.Shrink.ReclaimedBytes)
		require.Equal(t, 1, ctrl.vacuumCalls)
		require.Equal(t, 2, adapter.calls, "shrink retry must not call owner deletion again")
		requireReduced(t, f, "retry-task-msg-a", true)
		requireReduced(t, f, "retry-task-msg-b", true)

		replayed, err := svc.Shrink(ctx, created.ID)
		require.NoError(t, err)
		require.Equal(t, created.ID, replayed.ID)
		require.Equal(t, "succeeded", replayed.State)
		require.NotNil(t, replayed.Shrink)
		require.Equal(t, "succeeded", replayed.Shrink.State)
		require.NotNil(t, replayed.Shrink.ReclaimedBytes)
		require.Equal(t, int64(4_000), *replayed.Shrink.ReclaimedBytes)
		require.Equal(t, 1, ctrl.vacuumCalls, "completed shrink replay must not vacuum again")
		afterReplay, readErr := readRecord(ctx, f.pool.Reader())
		require.NoError(t, readErr)
		require.Nil(t, afterReplay.ActiveRun)
		require.NotNil(t, afterReplay.LastRun)
		require.Equal(t, created.ID, afterReplay.LastRun.ID)
	})

	t.Run("cancel preserves committed progress", func(t *testing.T) {
		f := newCleanupFixture(t)
		seedRunMessages(t, f, now, "cancel-task", "cancel one", "cancel two", "cancel three")
		ctrl := newRunTestController()
		options := ctrl.options()
		options.RunStepDelay = 60 * time.Millisecond
		svc := startRunService(t, f, options, now)
		previewID := approveToolSelection(t, svc, 30)
		created, err := svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "cancel-req", BackupChoice: "skip"}, "admin-1")
		require.NoError(t, err)
		waitActiveRunPage(t, f, created.ID, 1, 5*time.Second)
		_, err = svc.Cancel(ctx, created.ID)
		require.NoError(t, err)
		view := waitRun(t, svc, created.ID, 10*time.Second)
		require.Equal(t, "cancelled", view.State)
		require.Equal(t, "cancelled", view.Phase)
		require.Equal(t, int64(1), view.AppliedRows)
		require.Equal(t, 1, view.PagesCommitted)
		require.Equal(t, "cancelled", view.Cleanup.State)
		requireReduced(t, f, "cancel-task-msg-a", true)
		requireReduced(t, f, "cancel-task-msg-b", false)
		requireReduced(t, f, "cancel-task-msg-c", false)
	})

	t.Run("restart resumes committed cleanup pages", func(t *testing.T) {
		f := newCleanupFixture(t)
		seedRunMessages(t, f, now, "resume-task", "resume one", "resume two", "resume three")
		ctrl := newRunTestController()
		options := ctrl.options()
		options.RunStepDelay = 60 * time.Millisecond
		first := startRunService(t, f, options, now)
		previewID := approveToolSelection(t, first, 30)
		created, err := first.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "resume-req", BackupChoice: "skip"}, "admin-1")
		require.NoError(t, err)
		waitActiveRunPage(t, f, created.ID, 1, 5*time.Second)
		first.Stop()
		record, err := readRecord(ctx, f.pool.Reader())
		require.NoError(t, err)
		require.NotNil(t, record.ActiveRun)
		require.Equal(t, 1, record.ActiveRun.PageIndex)

		restarted := startRunService(t, f, ctrl.options(), now)
		view := waitRun(t, restarted, created.ID, 10*time.Second)
		require.Equal(t, "succeeded", view.State)
		require.Equal(t, int64(3), view.AppliedRows)
		require.Equal(t, 3, view.PagesCommitted)
		requireReduced(t, f, "resume-task-msg-a", true)
		requireReduced(t, f, "resume-task-msg-b", true)
		requireReduced(t, f, "resume-task-msg-c", true)
	})
}

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.3
func TestCleanupRunRemovesGitHubReads(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	sessionID := f.seedTask("github-task", "COMPLETED", false)
	turnID := "turn-github-task"
	type githubRunRow struct {
		id      string
		name    string
		secret  string
		output  map[string]any
		removed bool
	}
	rows := []githubRunRow{
		{"github-fetch", "codex_apps/github.fetch", "fetch-secret", githubResultOutput("fetch-secret", nil), true},
		{"github-list", "codex_apps/github.list_issues", "list-secret", githubResultOutput("list-secret", nil), true},
		{"github-get", "codex_apps/github.get_pull_request", "get-secret", githubResultOutput("get-secret", nil), true},
		{"github-search", "codex_apps/github.search_code", "search-secret", githubResultOutput("search-secret", nil), true},
		{"github-create", "codex_apps/github.create_issue", "create-secret", githubResultOutput("create-secret", nil), false},
		{"github-update", "codex_apps/github.update_pull_request", "update-secret", githubResultOutput("update-secret", nil), false},
		{"github-prefetch", "codex_apps/github.prefetch_issues", "prefetch-secret", githubResultOutput("prefetch-secret", nil), false},
		{"github-fetching", "codex_apps/github.fetching_issues", "fetching-secret", githubResultOutput("fetching-secret", nil), false},
		{"github-kandev", "codex_apps/github.get_kandev_issue", "kandev-secret", githubResultOutput("kandev-secret", nil), false},
		{"github-unknown", "codex_apps/other.list_issues", "unknown-secret", githubResultOutput("unknown-secret", nil), false},
		{"github-token", "codex_apps/github.get_issue", "token-secret", githubResultOutput("token-secret", map[string]any{
			"token_usage": map[string]any{"input_tokens": 3, "total_tokens": 9},
		}), false},
	}
	originals := map[string]string{}
	for _, row := range rows {
		metadata := githubResultMetadata(row.name, row.output)
		originals[row.id] = mustJSON(t, seededMetadata(row.id, metadata))
		f.seedMessage(row.id, "github-task", sessionID, turnID, "tool_call", metadata)
	}
	f.setTaskTimes("github-task", sessionID, turnID, now.AddDate(0, 0, -60))
	svc := startRunService(t, f, Options{PageRows: 10}, now)
	previewID, err := svc.Analyze(ctx, Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
	})
	require.NoError(t, err)
	status := waitAnalysis(t, svc, previewID, 10*time.Second)
	require.Equal(t, "succeeded", status.Last.State)
	estimate := estimateFor(status, CategoryToolPayloads)
	require.Equal(t, int64(4), estimate.Rows)
	require.Greater(t, estimate.LogicalBytes, int64(0))
	require.GreaterOrEqual(t, status.Last.Skipped["protected_usage"], int64(1))

	created, err := svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "github-run", BackupChoice: "skip"}, "admin")
	require.NoError(t, err)
	view := waitRun(t, svc, created.ID, 10*time.Second)
	require.Equal(t, "succeeded", view.State)
	require.Equal(t, int64(4), view.AppliedRows)
	require.Equal(t, estimate.LogicalBytes, view.AppliedBytes)
	for _, row := range rows {
		raw := f.messageMetadata(row.id)
		if !row.removed {
			require.Equal(t, originals[row.id], raw, row.id)
			require.NotContains(t, raw, "payload_retention", row.id)
			requireGitHubToolIdentity(t, raw, row.name)
			continue
		}
		require.Contains(t, raw, "payload_retention", row.id)
		require.NotContains(t, raw, row.secret, row.id)
		requireGitHubToolIdentity(t, raw, row.name)
		metadata := messageMetadataObject(t, raw)
		normalized := metadata["normalized"].(map[string]any)
		generic := normalized["generic"].(map[string]any)
		_, hasOutput := generic["output"]
		require.False(t, hasOutput, row.id)
		_, hasResult := metadata["result"]
		require.False(t, hasResult, row.id)
	}
}

func waitActiveRunPage(t *testing.T, f *cleanupFixture, runID string, page int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		record, err := readRecord(context.Background(), f.pool.Reader())
		if err == nil && record.ActiveRun != nil && record.ActiveRun.ID == runID && record.ActiveRun.PageIndex >= page {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("run %s did not commit page %d", runID, page)
}

type countingApplyAdapter struct {
	repoPreviewAdapter
	mu    sync.Mutex
	calls int
}

func (a *countingApplyAdapter) ApplyPage(ctx context.Context, tx *sqlx.Tx, approved ApprovedPage) (ApplyResult, error) {
	a.mu.Lock()
	a.calls++
	a.mu.Unlock()
	return a.repoPreviewAdapter.ApplyPage(ctx, tx, approved)
}
