package cleanup

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

func TestMixedCategoryPagesApplyBothCategories(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	messageID, sessionID := seedRunMessages(t, f, now, "mixed-task", "mixed payload")
	diffID := "mixed-change"
	f.seedHistoryCandidate(diffID, "mixed-task", sessionID, "turn-mixed-task", 3000, 2048, now.AddDate(0, 0, -60))
	svc := startRunService(t, f, Options{PageRows: 200}, now)
	previewID, err := svc.Analyze(ctx, Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{
			{ID: CategoryToolPayloads, Enabled: true},
			{ID: CategoryHistoricalDiffs, Enabled: true},
			{ID: CategoryCleanupJobs, Enabled: true},
		},
	})
	require.NoError(t, err)
	status := waitAnalysis(t, svc, previewID, 10*time.Second)
	require.Equal(t, "succeeded", status.Last.State)
	require.Equal(t, int64(1), estimateRows(status, CategoryToolPayloads))
	require.Equal(t, int64(1), estimateRows(status, CategoryHistoricalDiffs))
	manifest := loadPersistedManifest(t, f, previewID)
	require.Len(t, manifest.Pages, 2)
	for _, page := range manifest.Pages {
		require.NotEmpty(t, page.Category)
		for _, item := range page.Items {
			require.Equal(t, page.Category, item.Category)
		}
	}
	created, err := svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "mixed-run", BackupChoice: "skip"}, "admin")
	require.NoError(t, err)
	view := waitRun(t, svc, created.ID, 10*time.Second)
	require.Equal(t, "succeeded", view.State)
	require.Equal(t, int64(2), view.AppliedRows)
	require.Equal(t, 2, view.PagesCommitted)
	require.Empty(t, view.Skipped["unsupported_category"])
	requireReduced(t, f, messageID, true)
	var availability string
	require.NoError(t, f.pool.Reader().Get(&availability, `SELECT availability FROM turn_change_sets WHERE id=?`, diffID))
	require.Equal(t, "expired", availability)
}

func TestScheduleRunsNewRuleCleanupOnce(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	messageID, _ := seedRunMessages(t, f, now, "scheduled-task", "scheduled payload")
	svc := New(f.pool, Options{
		Candidates: repoPreviewAdapter{repo: f.tasks}, DatabasePath: f.path,
		HomeDir: filepath.Dir(f.path), Now: func() time.Time { return now },
		PageRows: 10, RunStepDelay: time.Millisecond,
	})
	require.NoError(t, svc.AdoptLegacy(ctx))
	status, err := svc.Get(ctx, true)
	require.NoError(t, err)
	saved, err := svc.SaveSchedule(ctx, ScheduleUpdate{
		Revision: status.Schedule.Revision, Enabled: true,
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories:   []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
		BackupChoice: "skip",
	})
	require.NoError(t, err)
	now = saved.NextDueAt.Add(time.Minute)
	for i := 0; i < 20; i++ {
		require.NoError(t, svc.tick(ctx))
	}
	record, err := readRecord(ctx, f.pool.Reader())
	require.NoError(t, err)
	require.Equal(t, "succeeded", record.Schedule.LastOutcome)
	require.NotNil(t, record.Schedule.NextDueAt)
	require.True(t, record.Schedule.NextDueAt.After(now))
	requireReduced(t, f, messageID, true)
	require.NotNil(t, record.LastRun)
	runID := record.LastRun.ID
	for i := 0; i < 20; i++ {
		require.NoError(t, svc.tick(ctx))
	}
	after, err := readRecord(ctx, f.pool.Reader())
	require.NoError(t, err)
	require.NotNil(t, after.LastRun)
	require.Equal(t, runID, after.LastRun.ID)
}

func TestScheduleBackupApprovalRunsCleanupWithoutRecreatingBackup(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	messageID, _ := seedRunMessages(t, f, now, "scheduled-backup-task", "scheduled backup payload")
	ctrl := newRunTestController()
	opts := ctrl.options()
	opts.Candidates = repoPreviewAdapter{repo: f.tasks}
	opts.DatabasePath = f.path
	opts.HomeDir = filepath.Dir(f.path)
	opts.Now = func() time.Time { return now }
	opts.PageRows = 10
	svc := New(f.pool, opts)
	require.NoError(t, svc.AdoptLegacy(ctx))
	status, err := svc.Get(ctx, true)
	require.NoError(t, err)
	_, err = svc.SaveSchedule(ctx, ScheduleUpdate{
		Revision: status.Schedule.Revision, Enabled: true,
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories:   []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
		BackupChoice: "backup",
	})
	require.NoError(t, err)
	require.NoError(t, svc.tick(ctx))
	prepared, err := svc.Get(ctx, true)
	require.NoError(t, err)
	require.Equal(t, "ready", prepared.Schedule.PreparationState)
	require.Equal(t, 1, ctrl.backupCalls)
	require.Equal(t, 1, ctrl.verifyCalls)
	require.NotNil(t, prepared.Schedule.NextDueAt)
	now = prepared.Schedule.NextDueAt.Add(time.Minute)
	for i := 0; i < 20; i++ {
		require.NoError(t, svc.tick(ctx))
	}
	record, err := readRecord(ctx, f.pool.Reader())
	require.NoError(t, err)
	require.Nil(t, record.ActiveRun)
	require.Equal(t, "succeeded", record.Schedule.LastOutcome)
	require.Equal(t, 1, ctrl.backupCalls, "scheduled pass reuses the approved verified backup")
	require.Equal(t, 2, ctrl.verifyCalls, "scheduled pass verifies the approved receipt before deletion")
	requireReduced(t, f, messageID, true)
}

func TestMigratedRulesExecuteTheirOwnCleanup(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	seedLegacyRecords(t, f, legacyToolRecordRaw, legacyArchivedRecordRaw)
	historySession := f.seedTask("migrated-history", "COMPLETED", false)
	f.seedHistoryCandidate("migrated-change", "migrated-history", historySession, "turn-migrated-history", 3000, 2048, now.AddDate(0, 0, -60))
	jobTask := "migrated-job"
	jobSession := f.seedTask(jobTask, "COMPLETED", false)
	f.seedCleanupJob("migrated-job-row", jobTask, `{"workspace_id":"ws-1","status":"done","debug":"`+strings.Repeat("j", 500)+`"}`)
	f.setTaskTimes(jobTask, jobSession, "turn-"+jobTask, now.AddDate(0, 0, -60))
	originalSnapshot := f.cleanupJobSnapshot("migrated-job-row")
	ctrl := newRunTestController()
	opts := ctrl.options()
	opts.Candidates = repoPreviewAdapter{repo: f.tasks}
	opts.DatabasePath = f.path
	opts.HomeDir = filepath.Dir(f.path)
	opts.Now = func() time.Time { return now }
	opts.PageRows = 10
	opts.RunStepDelay = time.Millisecond
	svc := New(f.pool, opts)
	require.NoError(t, svc.AdoptLegacy(ctx))
	for i := 0; i < 200; i++ {
		require.NoError(t, svc.tick(ctx))
		record, readErr := readRecord(ctx, f.pool.Reader())
		require.NoError(t, readErr)
		if record.ActiveRun == nil && migratedRulesSettled(record.Schedule) {
			break
		}
	}
	record, err := readRecord(ctx, f.pool.Reader())
	require.NoError(t, err)
	require.Nil(t, record.ActiveRun)
	require.True(t, migratedRulesSettled(record.Schedule))
	var availability string
	require.NoError(t, f.pool.Reader().Get(&availability, `SELECT availability FROM turn_change_sets WHERE id=?`, "migrated-change"))
	require.Equal(t, "expired", availability)
	require.NotEqual(t, originalSnapshot, f.cleanupJobSnapshot("migrated-job-row"))
	require.GreaterOrEqual(t, ctrl.verifyCalls, 1)
	require.Zero(t, ctrl.backupCalls, "migrated backup rule reuses its preserved receipt")
}

func migratedRulesSettled(schedule *ScheduleState) bool {
	if schedule == nil || len(schedule.Rules) < 2 {
		return false
	}
	for _, rule := range schedule.Rules {
		if rule.LastOutcome != "succeeded" {
			return false
		}
	}
	return true
}

type continuationAdapter struct {
	total       int
	pages       int
	appliedRows int
	appliedPage int
	progress    func(page int)
}

func (a *continuationAdapter) PreviewPage(
	_ context.Context,
	_ NormalizedSelection,
	cursor Cursor,
	upper UpperBounds,
	limits PageLimits,
) (CandidatePage, error) {
	start := 0
	if cursor.KeyAfter != "" {
		if _, err := fmt.Sscanf(cursor.KeyAfter, "item-%d", &start); err != nil {
			return CandidatePage{}, err
		}
		start++
	}
	remaining := a.total - start
	rows := min(limits.MaxRows, max(0, remaining))
	items := make([]CandidateItem, 0, rows)
	for index := 0; index < rows; index++ {
		id := start + index
		items = append(items, CandidateItem{
			Category: CategoryToolPayloads,
			Key:      fmt.Sprintf("item-%06d", id),
			Owner:    "messages", Version: fmt.Sprintf("v-%06d", id), Bytes: 1,
		})
	}
	end := start + rows
	done := end >= a.total
	next := cursor
	if rows > 0 {
		next = Cursor{Category: CategoryToolPayloads, KeyAfter: fmt.Sprintf("item-%06d", end-1)}
	} else if done {
		next = Cursor{Category: CategoryToolPayloads, KeyAfter: fmt.Sprintf("item-%06d", a.total-1)}
	}
	upper.SchemaVersion = 1
	a.pages++
	if a.progress != nil && a.pages == 5 {
		a.progress(a.pages)
	}
	return CandidatePage{Items: items, Next: next, Done: done, Upper: upper}, nil
}

func (a *continuationAdapter) ApplyPage(_ context.Context, _ *sqlx.Tx, page ApprovedPage) (ApplyResult, error) {
	a.appliedRows += len(page.Items)
	a.appliedPage++
	return ApplyResult{Applied: len(page.Items), Bytes: int64(len(page.Items))}, nil
}

func TestAnalysisContinuationBeyondLegacyBudgets(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	var clockMu sync.Mutex
	clock := now
	nowFunc := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		clock = clock.Add(50 * time.Millisecond)
		return clock
	}
	progress := make(chan int, 1)
	adapter := &continuationAdapter{
		total: 200_001,
		progress: func(page int) {
			select {
			case progress <- page:
			default:
			}
		},
	}
	svc := New(f.pool, Options{
		Candidates: adapter, Now: nowFunc, PageRows: 200,
		RunStepDelay: time.Millisecond,
	})
	svc.Start(ctx)
	t.Cleanup(svc.Stop)
	previewID, err := svc.Analyze(ctx, Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
	})
	require.NoError(t, err)
	select {
	case <-progress:
	case <-time.After(10 * time.Second):
		t.Fatal("analysis did not make incremental progress")
	}
	running, err := svc.Get(ctx, true)
	require.NoError(t, err)
	require.NotNil(t, running.Active)
	require.Equal(t, "running", running.Active.State)
	require.Greater(t, running.Active.Checked, int64(0))
	require.Less(t, running.Active.Checked, int64(adapter.total))
	status := waitAnalysis(t, svc, previewID, 60*time.Second)
	require.Equal(t, "succeeded", status.Last.State)
	require.True(t, status.Last.Coverage.Complete)
	require.Equal(t, int64(adapter.total), status.Last.Checked)
	require.Equal(t, int64(adapter.total), estimateRows(status, CategoryToolPayloads))
	require.Greater(t, status.Last.UpdatedAt.Sub(status.Last.StartedAt), 30*time.Second, "injected elapsed progress exceeds the old duration budget")
	manifest := loadPersistedManifest(t, f, previewID)
	require.Equal(t, 1001, manifest.PageCount)
	require.Len(t, manifest.Pages, 1001)
	var headerRaw string
	require.NoError(t, f.pool.Reader().Get(&headerRaw, `SELECT value FROM settings WHERE key=?`, previewManifestKey(previewID)))
	require.NotContains(t, headerRaw, `"items"`, "manifest header stays bounded instead of rewriting pages")
	created, err := svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "continuation-run", BackupChoice: "skip"}, "admin")
	require.NoError(t, err)
	view := waitRun(t, svc, created.ID, 60*time.Second)
	require.Equal(t, "succeeded", view.State)
	require.Equal(t, int64(adapter.total), view.AppliedRows)
	require.Equal(t, 1001, view.PagesCommitted)
	require.Equal(t, adapter.total, adapter.appliedRows)
	require.Equal(t, 1001, adapter.appliedPage)
}

func TestEligibilityBudgetSkipPreventsCompletePreview(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	adapter := &scriptedAdapter{preview: func(context.Context, int, NormalizedSelection, Cursor, UpperBounds, PageLimits) (CandidatePage, error) {
		return CandidatePage{
			Done: true, Skipped: map[string]int64{"eligibility_budget": 1},
			Upper: UpperBounds{SchemaVersion: 1},
		}, nil
	}}
	svc := New(f.pool, Options{Candidates: adapter, Now: func() time.Time { return now }})
	svc.Start(ctx)
	t.Cleanup(svc.Stop)
	previewID, err := svc.Analyze(ctx, Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
	})
	require.NoError(t, err)
	status := waitAnalysis(t, svc, previewID, 10*time.Second)
	require.Equal(t, "partial", status.Last.State)
	require.False(t, status.Last.Coverage.Complete)
	require.True(t, status.Last.Coverage.Partial)
	require.Equal(t, "eligibility_budget", status.Last.Coverage.Reason)
	require.Equal(t, int64(1), status.Last.Skipped["eligibility_budget"])
	_, err = svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "budget-skip", BackupChoice: "skip"}, "admin")
	require.ErrorContains(t, err, "preview_incomplete")
}

type eligibilityBudgetAdapter struct {
	repoPreviewAdapter
}

func (a eligibilityBudgetAdapter) PreviewPage(
	ctx context.Context, selection NormalizedSelection, cursor Cursor, upper UpperBounds, limits PageLimits,
) (CandidatePage, error) {
	page, err := a.repoPreviewAdapter.PreviewPage(ctx, selection, cursor, upper, limits)
	if page.Skipped == nil {
		page.Skipped = map[string]int64{}
	}
	page.Skipped["eligibility_budget"]++
	return page, err
}

type secondPageBudgetAdapter struct {
	repoPreviewAdapter
	pages int
}

func (a *secondPageBudgetAdapter) PreviewPage(
	ctx context.Context, selection NormalizedSelection, cursor Cursor, upper UpperBounds, limits PageLimits,
) (CandidatePage, error) {
	page, err := a.repoPreviewAdapter.PreviewPage(ctx, selection, cursor, upper, limits)
	if err == nil {
		a.pages++
		if a.pages >= 2 {
			if page.Skipped == nil {
				page.Skipped = map[string]int64{}
			}
			page.Skipped["eligibility_budget"]++
		}
	}
	return page, err
}

func TestScheduledIncompleteScanBlocksMutation(t *testing.T) {
	ctx := context.Background()
	baseNow := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

	t.Run("new schedule eligibility budget skips prevent apply", func(t *testing.T) {
		f := newCleanupFixture(t)
		now := baseNow
		messageID, _ := seedRunMessages(t, f, baseNow, "review-old", "payload")
		svc := New(f.pool, Options{
			Candidates:   eligibilityBudgetAdapter{repoPreviewAdapter{repo: f.tasks}},
			DatabasePath: f.path, HomeDir: filepath.Dir(f.path),
			Now: func() time.Time { return now },
		})
		require.NoError(t, svc.AdoptLegacy(ctx))
		status, err := svc.Get(ctx, true)
		require.NoError(t, err)
		saved, err := svc.SaveSchedule(ctx, ScheduleUpdate{
			Revision: status.Schedule.Revision, Enabled: true,
			Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
			Categories:   []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
			BackupChoice: "skip",
		})
		require.NoError(t, err)
		now = saved.NextDueAt.Add(time.Minute)
		for i := 0; i < 20; i++ {
			require.NoError(t, svc.tick(ctx))
		}
		record, err := readRecord(ctx, f.pool.Reader())
		require.NoError(t, err)
		require.NotNil(t, record.LastRun)
		require.Equal(t, "failed", record.Schedule.LastOutcome)
		require.Equal(t, "failed", record.LastRun.State)
		require.Equal(t, "scan_incomplete", record.LastRun.Phase)
		require.Equal(t, "eligibility_budget", record.LastRun.Error)
		require.Zero(t, record.LastRun.AppliedRows)
		require.Equal(t, int64(1), record.LastRun.Skipped["eligibility_budget"])
		require.Equal(t, int64(1), record.LastRun.Coverage.Checked)
		require.True(t, record.LastRun.Coverage.Partial)
		require.False(t, record.LastRun.Coverage.Complete)
		require.Equal(t, "eligibility_budget", record.LastRun.Coverage.Reason)
		require.Equal(t, "not_started", record.LastRun.Cleanup.State)
		requireReduced(t, f, messageID, false)
	})

	t.Run("migrated rules eligibility budget skips prevent apply", func(t *testing.T) {
		f := newCleanupFixture(t)
		seedLegacyRecords(t, f, legacyToolRecordRaw, legacyArchivedRecordRaw)
		messageID, _ := seedRunMessages(t, f, baseNow, "review-old", "payload")
		svc := New(f.pool, Options{
			Candidates:   eligibilityBudgetAdapter{repoPreviewAdapter{repo: f.tasks}},
			DatabasePath: f.path, HomeDir: filepath.Dir(f.path),
			Now: func() time.Time { return baseNow },
		})
		require.NoError(t, svc.AdoptLegacy(ctx))
		for i := 0; i < 40; i++ {
			require.NoError(t, svc.tick(ctx))
		}
		record, err := readRecord(ctx, f.pool.Reader())
		require.NoError(t, err)
		require.NotNil(t, record.Schedule)
		require.Len(t, record.Schedule.Rules, 2)
		for _, rule := range record.Schedule.Rules {
			require.Equal(t, "failed", rule.LastOutcome, rule.ID)
		}
		require.NotNil(t, record.LastRun)
		require.Equal(t, "failed", record.LastRun.State)
		require.Equal(t, "scan_incomplete", record.LastRun.Phase)
		require.Equal(t, "eligibility_budget", record.LastRun.Error)
		require.Zero(t, record.LastRun.AppliedRows)
		require.GreaterOrEqual(t, record.LastRun.Skipped["eligibility_budget"], int64(1))
		require.True(t, record.LastRun.Coverage.Partial)
		requireReduced(t, f, messageID, false)
	})

	t.Run("later page eligibility budget accumulates coverage and blocks prior pages", func(t *testing.T) {
		f := newCleanupFixture(t)
		now := baseNow
		messageID, _ := seedRunMessages(t, f, baseNow, "late-budget-task", "payload one", "payload two")
		adapter := &secondPageBudgetAdapter{repoPreviewAdapter: repoPreviewAdapter{repo: f.tasks}}
		svc := New(f.pool, Options{
			Candidates: adapter, DatabasePath: f.path, HomeDir: filepath.Dir(f.path),
			Now: func() time.Time { return now }, PageRows: 1,
		})
		require.NoError(t, svc.AdoptLegacy(ctx))
		status, err := svc.Get(ctx, true)
		require.NoError(t, err)
		saved, err := svc.SaveSchedule(ctx, ScheduleUpdate{
			Revision: status.Schedule.Revision, Enabled: true,
			Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
			Categories:   []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
			BackupChoice: "skip",
		})
		require.NoError(t, err)
		now = saved.NextDueAt.Add(time.Minute)
		for i := 0; i < 20; i++ {
			require.NoError(t, svc.tick(ctx))
		}
		record, err := readRecord(ctx, f.pool.Reader())
		require.NoError(t, err)
		require.NotNil(t, record.LastRun)
		require.Equal(t, "failed", record.LastRun.State)
		require.Equal(t, "scan_incomplete", record.LastRun.Phase)
		require.Equal(t, "eligibility_budget", record.LastRun.Error)
		require.Zero(t, record.LastRun.AppliedRows)
		require.Equal(t, int64(1), record.LastRun.Skipped["eligibility_budget"])
		require.Equal(t, int64(2), record.LastRun.Coverage.Checked)
		require.True(t, record.LastRun.Coverage.Partial)
		require.Equal(t, "eligibility_budget", record.LastRun.Coverage.Reason)
		requireReduced(t, f, messageID, false)
		require.Zero(t, countPreviewManifests(t, f, record.LastRun.PreviewID))
	})
}

func TestMeasureVolumesKeepsIndependentSourcesWhenWALUnavailable(t *testing.T) {
	f := newCleanupFixture(t)
	f.seedStorageFiles(t)
	require.NoError(t, os.RemoveAll(f.path+"-wal"))
	require.NoError(t, os.Symlink("target", f.path+"-wal"))
	svc := New(f.pool, Options{
		Candidates: repoPreviewAdapter{repo: f.tasks}, DatabasePath: f.path,
		HomeDir: filepath.Dir(f.path),
	})
	measured, err := svc.measureVolumesFromDisk(context.Background())
	require.NoError(t, err)
	require.NotNil(t, measured.Database)
	require.Nil(t, measured.WAL)
	require.Equal(t, "wal_unavailable", measured.Reason)
	require.NotNil(t, measured.Backups)
	require.Equal(t, int64(6144), *measured.Backups)
	require.NotNil(t, measured.Recovery)
	require.Equal(t, int64(768), *measured.Recovery)
	require.NotNil(t, measured.DiskFree)
	require.False(t, measured.Measured)
}

func TestRecoveryMeasurementRequiresExactDatabasePrefixAndHonorsContext(t *testing.T) {
	f := newCleanupFixture(t)
	f.seedStorageFiles(t)
	sibling := f.path + "-other.pre-compact-20261217T010203.000000000Z.bak"
	require.NoError(t, os.WriteFile(sibling, make([]byte, 4096), 0o644))
	svc := New(f.pool, Options{
		Candidates: repoPreviewAdapter{repo: f.tasks}, DatabasePath: f.path,
		HomeDir: filepath.Dir(f.path),
	})
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	measured := svc.measureRecovery(context.Background(), now)
	require.Equal(t, sourceStatusMeasured, measured.Status)
	require.NotNil(t, measured.SizeBytes)
	require.Equal(t, int64(768), *measured.SizeBytes)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	unavailable := svc.measureRecovery(ctx, now)
	require.Equal(t, "unavailable", unavailable.Status)
	require.Equal(t, "measurement_failed", unavailable.Reason)
}

func TestReviewCapacityStatus(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	f.seedStorageFiles(t)
	svc := New(f.pool, Options{
		Candidates: repoPreviewAdapter{repo: f.tasks}, DatabasePath: f.path,
		HomeDir: filepath.Dir(f.path), Now: func() time.Time { return now },
		FreeSpace:         func(string) (int64, error) { return 12_345, nil },
		BackupRequirement: func(context.Context) (int64, error) { return 7_777, nil },
		ShrinkReserve:     100,
	})
	status, err := svc.Get(ctx, true)
	require.NoError(t, err)
	require.NotNil(t, status.Storage.FreeBytes)
	require.Equal(t, int64(12_345), *status.Storage.FreeBytes)
	require.NotNil(t, status.Storage.BackupRequirementBytes)
	require.Equal(t, int64(7_777), *status.Storage.BackupRequirementBytes)
	require.NotNil(t, status.Storage.ShrinkRequirementBytes)
	require.Equal(t, filepath.Join(filepath.Dir(f.path), "backups"), status.Storage.BackupDirectory)
	require.Greater(t, *status.Storage.ShrinkRequirementBytes, int64(100))
	member, err := svc.Get(ctx, false)
	require.NoError(t, err)
	require.Empty(t, member.Storage.BackupDirectory)
	require.Nil(t, member.Storage.FreeBytes)
	require.Nil(t, member.Storage.BackupRequirementBytes)
	require.Nil(t, member.Storage.ShrinkRequirementBytes)
	encoded, err := json.Marshal(member)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), filepath.Join(filepath.Dir(f.path), "backups"))
	require.NotContains(t, string(encoded), "free_bytes")
	require.NotContains(t, string(encoded), "backup_requirement_bytes")
	require.NotContains(t, string(encoded), "12345")
}

type staleGenerationStub struct {
	DatabaseProvider
	generation uint64
}

func (g *staleGenerationStub) Generation() uint64 { return g.generation }

func TestPreviewGenerationAndManifestGuards(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	ctx := context.Background()

	t.Run("generation change rejects preview", func(t *testing.T) {
		f := newCleanupFixture(t)
		seedRunMessages(t, f, now, "stale-generation-task", "stale generation payload")
		svc := startRunService(t, f, Options{}, now)
		previewID := approveToolSelection(t, svc, 30)
		svc.Stop()
		restarted := New(f.pool, Options{
			Candidates: repoPreviewAdapter{repo: f.tasks}, Database: &staleGenerationStub{generation: 1},
			DatabasePath: f.path, HomeDir: filepath.Dir(f.path), Now: func() time.Time { return now },
		})
		_, err := restarted.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "stale-generation", BackupChoice: "skip"}, "admin")
		require.ErrorContains(t, err, "stale_preview")
	})

	t.Run("tampered header pages are rejected", func(t *testing.T) {
		f := newCleanupFixture(t)
		seedRunMessages(t, f, now, "tampered-header-task", "tampered header payload")
		svc := startRunService(t, f, Options{}, now)
		previewID := approveToolSelection(t, svc, 30)
		_, err := f.pool.Writer().Exec(
			"UPDATE settings SET value=json_set(value,'$.pages[0].items[0].bytes',12345678) WHERE key=?",
			previewManifestKey(previewID),
		)
		require.NoError(t, err)
		_, err = svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "tampered-header", BackupChoice: "skip"}, "admin")
		require.ErrorContains(t, err, "stale_preview")
	})

	t.Run("invalidation survives service restart", func(t *testing.T) {
		f := newCleanupFixture(t)
		seedRunMessages(t, f, now, "restart-generation-task", "restart generation payload")
		svc := startRunService(t, f, Options{}, now)
		previewID := approveToolSelection(t, svc, 30)
		svc.Stop()
		require.NoError(t, svc.InvalidateDatabase())
		restarted := New(f.pool, Options{
			Candidates:   repoPreviewAdapter{repo: f.tasks},
			DatabasePath: f.path, HomeDir: filepath.Dir(f.path),
			Now: func() time.Time { return now },
		})
		_, err := restarted.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "restarted", BackupChoice: "skip"}, "admin")
		require.ErrorContains(t, err, "stale_preview")
	})

	t.Run("persistence failure rejects preview across restart", func(t *testing.T) {
		f := newCleanupFixture(t)
		messageID, _ := seedRunMessages(t, f, now, "io-generation-task", "io generation payload")
		svc := startRunService(t, f, Options{}, now)
		previewID := approveToolSelection(t, svc, 30)
		svc.Stop()
		blocker := f.path + ".cleanup-generation.tmp"
		require.NoError(t, os.Mkdir(blocker, 0o700))
		require.Error(t, svc.InvalidateDatabase())

		failed := New(f.pool, Options{
			Candidates: repoPreviewAdapter{repo: f.tasks}, DatabasePath: f.path,
			HomeDir: filepath.Dir(f.path), Now: func() time.Time { return now },
		})
		_, err := failed.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "io-failed", BackupChoice: "skip"}, "admin")
		require.Error(t, err)
		requireReduced(t, f, messageID, false)

		require.NoError(t, os.Remove(blocker))
		recovered := New(f.pool, Options{
			Candidates: repoPreviewAdapter{repo: f.tasks}, DatabasePath: f.path,
			HomeDir: filepath.Dir(f.path), Now: func() time.Time { return now },
		})
		status, err := recovered.Get(ctx, true)
		require.NoError(t, err)
		require.Equal(t, uint64(1), status.Generation)
		_, err = recovered.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "io-recovered", BackupChoice: "skip"}, "admin")
		require.ErrorContains(t, err, "stale_preview")
		requireReduced(t, f, messageID, false)
	})

	t.Run("corrupt sidecar boots invalidated", func(t *testing.T) {
		f := newCleanupFixture(t)
		seedRunMessages(t, f, now, "corrupt-generation-task", "corrupt generation payload")
		svc := startRunService(t, f, Options{}, now)
		previewID := approveToolSelection(t, svc, 30)
		svc.Stop()
		require.NoError(t, os.WriteFile(f.path+".cleanup-generation", []byte("not-a-generation\n"), 0o600))
		restarted := New(f.pool, Options{
			Candidates: repoPreviewAdapter{repo: f.tasks}, DatabasePath: f.path,
			HomeDir: filepath.Dir(f.path), Now: func() time.Time { return now },
		})
		status, err := restarted.Get(ctx, true)
		require.NoError(t, err)
		require.Equal(t, uint64(1), status.Generation)
		_, err = restarted.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "corrupt", BackupChoice: "skip"}, "admin")
		require.ErrorContains(t, err, "stale_preview")
	})

	t.Run("unwritable sidecar path fails closed", func(t *testing.T) {
		f := newCleanupFixture(t)
		messageID, _ := seedRunMessages(t, f, now, "unwritable-generation-task", "unwritable generation payload")
		svc := startRunService(t, f, Options{}, now)
		previewID := approveToolSelection(t, svc, 30)
		svc.Stop()
		sidecar := f.path + ".cleanup-generation"
		require.NoError(t, os.Remove(sidecar))
		require.NoError(t, os.Mkdir(sidecar, 0o700))
		failed := New(f.pool, Options{
			Candidates: repoPreviewAdapter{repo: f.tasks}, DatabasePath: f.path,
			HomeDir: filepath.Dir(f.path), Now: func() time.Time { return now },
		})
		_, err := failed.Get(ctx, true)
		require.ErrorContains(t, err, "generation_unavailable")
		_, err = failed.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "unwritable", BackupChoice: "skip"}, "admin")
		require.ErrorContains(t, err, "generation_unavailable")
		requireReduced(t, f, messageID, false)
	})

	t.Run("stale manifest generation rejected", func(t *testing.T) {
		f := newCleanupFixture(t)
		seedRunMessages(t, f, now, "manifest-generation-task", "manifest generation payload")
		svc := startRunService(t, f, Options{}, now)
		previewID := approveToolSelection(t, svc, 30)
		_, err := f.pool.Writer().Exec(
			"UPDATE settings SET value=json_set(value,'$.generation',99) WHERE key=?",
			previewManifestKey(previewID),
		)
		require.NoError(t, err)
		_, err = svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "manifest-generation", BackupChoice: "skip"}, "admin")
		require.ErrorContains(t, err, "stale_preview")
	})

	t.Run("normal restart keeps approved preview", func(t *testing.T) {
		f := newCleanupFixture(t)
		messageID, _ := seedRunMessages(t, f, now, "normal-restart-task", "normal restart payload")
		svc := startRunService(t, f, Options{}, now)
		previewID := approveToolSelection(t, svc, 30)
		svc.Stop()
		restarted := startRunService(t, f, Options{}, now)
		created, err := restarted.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "normal-restart", BackupChoice: "skip"}, "admin")
		require.NoError(t, err)
		view := waitRun(t, restarted, created.ID, 10*time.Second)
		require.Equal(t, "succeeded", view.State)
		requireReduced(t, f, messageID, true)
	})

	t.Run("tampered page content is rejected before mutation", func(t *testing.T) {
		f := newCleanupFixture(t)
		messageID, _ := seedRunMessages(t, f, now, "tampered-page-task", "tampered page payload")
		svc := startRunService(t, f, Options{}, now)
		previewID := approveToolSelection(t, svc, 30)
		_, err := f.pool.Writer().Exec(
			"UPDATE settings SET value=json_set(value,'$.items[0].bytes',12345678) WHERE key=?",
			previewManifestPageKey(previewID, 0),
		)
		require.NoError(t, err)
		_, err = svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "tampered-page", BackupChoice: "skip"}, "admin")
		require.ErrorContains(t, err, "stale_preview")
		requireReduced(t, f, messageID, false)
	})
}
