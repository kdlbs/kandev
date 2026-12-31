package detailpacking

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/system/cleanup"
	"github.com/kandev/kandev/internal/system/maintenance"
	"github.com/kandev/kandev/internal/task/models"
)

type testTimer struct {
	delay time.Duration
	fire  chan time.Time
}

type testClock struct {
	requests chan testTimer
	mu       sync.Mutex
	now      time.Time
}

func newTestClock(now time.Time) *testClock {
	return &testClock{requests: make(chan testTimer, 32), now: now}
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Advance(delay time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(delay)
	c.mu.Unlock()
}

func (c *testClock) After(delay time.Duration) <-chan time.Time {
	timer := testTimer{delay: delay, fire: make(chan time.Time, 1)}
	c.requests <- timer
	return timer.fire
}

func receiveTimer(t *testing.T, clock *testClock) testTimer {
	t.Helper()
	select {
	case timer := <-clock.requests:
		return timer
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for worker timer")
		return testTimer{}
	}
}

type packingTestRepo struct {
	mu     sync.Mutex
	calls  int
	active int
	run    func(context.Context, int) (models.DetailPackingBatchResult, error)
}

func (r *packingTestRepo) RunDetailPackingBatch(ctx context.Context, _ models.DetailPackingBatchOptions) (models.DetailPackingBatchResult, error) {
	r.mu.Lock()
	r.calls++
	call := r.calls
	r.active++
	run := r.run
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.active--
		r.mu.Unlock()
	}()
	if run == nil {
		return models.DetailPackingBatchResult{}, nil
	}
	return run(ctx, call)
}

func (r *packingTestRepo) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

func (r *packingTestRepo) activeCalls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.active
}

type pauseCandidates struct{}

func (pauseCandidates) PreviewPage(context.Context, cleanup.NormalizedSelection, cleanup.Cursor, cleanup.UpperBounds, cleanup.PageLimits) (cleanup.CandidatePage, error) {
	return cleanup.CandidatePage{Done: true, Items: []cleanup.CandidateItem{{
		Category: cleanup.CategoryToolPayloads, Key: "item-1", TaskID: "task-1",
		Owner: "messages", Version: "v1", Bytes: 10,
	}}}, nil
}

func (pauseCandidates) ApplyPage(_ context.Context, _ *sqlx.Tx, approved cleanup.ApprovedPage) (cleanup.ApplyResult, error) {
	return cleanup.ApplyResult{Applied: len(approved.Items), Bytes: 10}, nil
}

func TestDetailPackingYieldsAndPauses(t *testing.T) {
	t.Run("yields between batches and releases admission", testDetailPackingYields)
	t.Run("pauses for cleanup estimate and active cleanup run", testDetailPackingPausesForCleanup)
	t.Run("pauses for backup shrink and restore admission", testDetailPackingPausesForMaintenance)
	t.Run("backs off on errors", testDetailPackingBackoff)
	t.Run("stop joins an in-flight batch", testDetailPackingStopJoins)
}

func testDetailPackingYields(t *testing.T) {
	clock := newTestClock(time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC))
	pool := db.NewPool(nil, nil)
	events := make(chan Snapshot, 4)
	repo := &packingTestRepo{run: func(_ context.Context, call int) (models.DetailPackingBatchResult, error) {
		if _, ok := maintenance.ForPool(pool).TryAcquire(); ok {
			t.Fatal("worker called repository without maintenance admission")
		}
		if call == 1 {
			return models.DetailPackingBatchResult{RowsPacked: 1, Continuation: true}, nil
		}
		return models.DetailPackingBatchResult{}, nil
	}}
	worker := New(repo, pool, Options{
		After: clock.After, Yield: 7 * time.Millisecond, Interval: 11 * time.Second,
		OnSnapshot: func(snapshot Snapshot) { events <- snapshot },
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := worker.Start(ctx); err != nil {
		t.Fatalf("start worker: %v", err)
	}
	timer := receiveTimer(t, clock)
	if timer.delay != 7*time.Millisecond {
		t.Fatalf("yield delay = %s, want %s", timer.delay, 7*time.Millisecond)
	}
	release, ok := maintenance.ForPool(pool).TryAcquire()
	if !ok {
		t.Fatal("maintenance admission remained held while yielding")
	}
	release()
	timer.fire <- time.Now()
	timer = receiveTimer(t, clock)
	if timer.delay != 11*time.Second {
		t.Fatalf("idle delay = %s, want %s", timer.delay, 11*time.Second)
	}
	if repo.callCount() != 2 {
		t.Fatalf("repository calls = %d, want 2", repo.callCount())
	}
	worker.Stop()
}

func newCleanupPauseService(t *testing.T, clock *testClock) (*cleanup.Service, chan struct{}, chan struct{}) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cleanup-pause.db")
	raw, err := db.OpenSQLite(path)
	if err != nil {
		t.Fatalf("open cleanup sqlite: %v", err)
	}
	writer := sqlx.NewDb(raw, "sqlite3")
	if _, err := writer.Exec(`CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY, value TEXT, updated_at TIMESTAMP)`); err != nil {
		t.Fatalf("create settings table: %v", err)
	}
	readerRaw, err := db.OpenSQLiteReader(path)
	if err != nil {
		t.Fatalf("open cleanup reader: %v", err)
	}
	reader := sqlx.NewDb(readerRaw, "sqlite3")
	pool := db.NewPool(writer, reader)
	t.Cleanup(func() { _ = pool.Close() })
	backupStarted := make(chan struct{}, 1)
	backupRelease := make(chan struct{})
	zero := int64(0)
	svc := cleanup.New(pool, cleanup.Options{
		Candidates: pauseCandidates{}, DatabasePath: path, Now: clock.Now,
		RunStepDelay: time.Millisecond,
		CreateBackup: func(ctx context.Context) (string, error) {
			backupStarted <- struct{}{}
			select {
			case <-backupRelease:
				return `{"size_bytes":10}`, nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		},
		VerifyBackup: func(context.Context, string) error { return nil },
		MeasureVolumes: func(context.Context) (cleanup.VolumeMeasurement, error) {
			return cleanup.VolumeMeasurement{
				Database: &zero, WAL: &zero, Backups: &zero, Recovery: &zero,
				DiskFree: &zero, Measured: true,
			}, nil
		},
		FreeSpace:         func(string) (int64, error) { return 1 << 40, nil },
		BackupRequirement: func(context.Context) (int64, error) { return 0, nil },
	})
	return svc, backupStarted, backupRelease
}

func waitForCleanupState(t *testing.T, svc *cleanup.Service, want func(cleanup.Status) bool) cleanup.Status {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		status, err := svc.Get(context.Background(), true)
		if err != nil {
			t.Fatalf("cleanup status: %v", err)
		}
		if want(status) {
			return status
		}
		if time.Now().After(deadline) {
			t.Fatalf("cleanup did not reach expected state: %+v", status)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func testDetailPackingPausesForCleanup(t *testing.T) {
	clock := newTestClock(time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC))
	svc, backupStarted, backupRelease := newCleanupPauseService(t, clock)
	ctx, cancel := context.WithCancel(context.Background())
	selection := cleanup.Selection{
		Age: cleanup.Age{Value: 1, Unit: cleanup.AgeUnitDays},
		Categories: []cleanup.CategorySelection{{
			ID: cleanup.CategoryToolPayloads, Enabled: true,
		}},
	}
	id, err := svc.Analyze(ctx, selection)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if paused, err := svc.DetailPackingPaused(ctx); err != nil || !paused {
		t.Fatalf("active operation pause = (%v, %v), want paused", paused, err)
	}
	svc.Start(ctx)
	t.Cleanup(func() { cancel(); svc.Stop() })
	waitForCleanupState(t, svc, func(status cleanup.Status) bool {
		return status.Last != nil && status.Last.ID == id && status.Last.State == cleanupStateSucceeded
	})
	if paused, err := svc.DetailPackingPaused(ctx); err != nil || !paused {
		t.Fatalf("estimate pause = (%v, %v), want paused", paused, err)
	}
	estimateRepo := &packingTestRepo{}
	estimateWorker := New(estimateRepo, db.NewPool(nil, nil), Options{
		Paused: svc.DetailPackingPaused, PauseInterval: 2 * time.Millisecond, Interval: time.Hour,
	})
	workerCtx, workerCancel := context.WithCancel(context.Background())
	if err := estimateWorker.Start(workerCtx); err != nil {
		t.Fatalf("start estimate worker: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	if calls := estimateRepo.callCount(); calls != 0 {
		t.Fatalf("worker ran %d batches during open estimate", calls)
	}
	clock.Advance(25 * time.Hour)
	if paused, err := svc.DetailPackingPaused(ctx); err != nil || paused {
		t.Fatalf("expired estimate pause = (%v, %v), want unpaused", paused, err)
	}
	waitForPackingCall(t, estimateRepo, 1)
	workerCancel()
	estimateWorker.Stop()

	secondID, err := svc.Analyze(ctx, selection)
	if err != nil {
		t.Fatalf("Analyze second preview: %v", err)
	}
	waitForCleanupState(t, svc, func(status cleanup.Status) bool {
		return status.Last != nil && status.Last.ID == secondID && status.Last.State == cleanupStateSucceeded
	})
	if _, err := svc.Run(ctx, cleanup.RunRequest{PreviewID: secondID, BackupChoice: "backup"}, "tester"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	select {
	case <-backupStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("cleanup did not enter backup phase")
	}
	if paused, err := svc.DetailPackingPaused(ctx); err != nil || !paused {
		t.Fatalf("active cleanup pause = (%v, %v), want paused", paused, err)
	}
	activeRepo := &packingTestRepo{}
	activeWorker := New(activeRepo, db.NewPool(nil, nil), Options{
		Paused: svc.DetailPackingPaused, PauseInterval: 2 * time.Millisecond, Interval: time.Hour,
	})
	activeCtx, activeCancel := context.WithCancel(context.Background())
	if err := activeWorker.Start(activeCtx); err != nil {
		t.Fatalf("start active cleanup worker: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	if calls := activeRepo.callCount(); calls != 0 {
		t.Fatalf("worker ran %d batches during active cleanup", calls)
	}
	close(backupRelease)
	status := waitForCleanupState(t, svc, func(status cleanup.Status) bool {
		return status.Active == nil && status.Run != nil && status.Run.State == cleanupStateSucceeded
	})
	if status.Run == nil || status.Run.Cleanup.State != cleanupStateSucceeded {
		t.Fatalf("cleanup run did not succeed: %+v", status.Run)
	}
	waitForPackingCall(t, activeRepo, 1)
	activeCancel()
	activeWorker.Stop()
	if paused, err := svc.DetailPackingPaused(ctx); err != nil || paused {
		t.Fatalf("finished cleanup pause = (%v, %v), want unpaused", paused, err)
	}
}

const cleanupStateSucceeded = "succeeded"

func waitForPackingCall(t *testing.T, repo *packingTestRepo, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for repo.callCount() < want {
		if time.Now().After(deadline) {
			t.Fatalf("repository calls = %d, want at least %d", repo.callCount(), want)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func testDetailPackingPausesForMaintenance(t *testing.T) {
	for _, operation := range []string{"backup", "shrink", "restore"} {
		t.Run(operation, func(t *testing.T) {
			pool := db.NewPool(nil, nil)
			called := make(chan struct{}, 1)
			repo := &packingTestRepo{run: func(context.Context, int) (models.DetailPackingBatchResult, error) {
				select {
				case called <- struct{}{}:
				default:
				}
				return models.DetailPackingBatchResult{}, nil
			}}
			worker := New(repo, pool, Options{PauseInterval: 2 * time.Millisecond, Interval: time.Hour})
			release, ok := maintenance.ForPool(pool).TryAcquire()
			if !ok {
				t.Fatal("failed to acquire maintenance guard")
			}
			ctx, cancel := context.WithCancel(context.Background())
			if err := worker.Start(ctx); err != nil {
				t.Fatalf("start worker: %v", err)
			}
			time.Sleep(20 * time.Millisecond)
			if repo.callCount() != 0 {
				t.Fatalf("worker ran during %s operation", operation)
			}
			release()
			select {
			case <-called:
			case <-time.After(2 * time.Second):
				t.Fatalf("worker did not resume after %s operation", operation)
			}
			cancel()
			worker.Stop()
		})
	}
}

func testDetailPackingBackoff(t *testing.T) {
	clock := newTestClock(time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC))
	repo := &packingTestRepo{run: func(_ context.Context, call int) (models.DetailPackingBatchResult, error) {
		if call == 1 {
			return models.DetailPackingBatchResult{}, errors.New("storage busy")
		}
		return models.DetailPackingBatchResult{}, nil
	}}
	worker := New(repo, db.NewPool(nil, nil), Options{
		After: clock.After, Interval: 13 * time.Second,
		RetryDelay: func(attempt int) time.Duration { return time.Duration(attempt) * time.Second },
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := worker.Start(ctx); err != nil {
		t.Fatalf("start worker: %v", err)
	}
	timer := receiveTimer(t, clock)
	if timer.delay != time.Second {
		t.Fatalf("retry delay = %s, want 1s", timer.delay)
	}
	timer.fire <- time.Now()
	timer = receiveTimer(t, clock)
	if timer.delay != 13*time.Second {
		t.Fatalf("idle delay after recovery = %s, want 13s", timer.delay)
	}
	worker.Stop()
}

func testDetailPackingStopJoins(t *testing.T) {
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	repo := &packingTestRepo{run: func(context.Context, int) (models.DetailPackingBatchResult, error) {
		started <- struct{}{}
		<-release
		return models.DetailPackingBatchResult{}, nil
	}}
	worker := New(repo, db.NewPool(nil, nil), Options{Interval: time.Hour})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := worker.Start(ctx); err != nil {
		t.Fatalf("start worker: %v", err)
	}
	<-started
	stopped := make(chan struct{})
	go func() {
		worker.Stop()
		close(stopped)
	}()
	select {
	case <-stopped:
		t.Fatal("Stop returned before the in-flight batch finished")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop did not join the worker after batch completion")
	}
	if repo.activeCalls() != 0 {
		t.Fatalf("active calls after Stop = %d", repo.activeCalls())
	}
}
