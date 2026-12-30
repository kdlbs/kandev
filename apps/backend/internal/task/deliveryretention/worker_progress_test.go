package deliveryretention

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/system/maintenance"
	"github.com/kandev/kandev/internal/task/models"
)

type progressTestClock struct{ now time.Time }

func (c *progressTestClock) Now() time.Time { return c.now }

func progressStatus(t *testing.T, registry *maintenance.Registry, want maintenance.State) maintenance.Status {
	t.Helper()
	statuses := registry.Statuses()
	if len(statuses) != 1 {
		t.Fatalf("registered operations = %d, want 1", len(statuses))
	}
	if statuses[0].State != want {
		t.Fatalf("state = %q, want %q (status %+v)", statuses[0].State, want, statuses[0])
	}
	return statuses[0]
}

// @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.1
// @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.5
// @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.6
func TestDeliveryRetentionReportsProgress(t *testing.T) {
	clock := &progressTestClock{now: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)}
	registry := maintenance.NewRegistry(clock.Now)
	operation := registry.Register(ProgressKind)

	var backlogCalls int
	var backlogValue int64
	worker := New(nil, db.NewPool(nil, nil), Options{
		Now:      clock.Now,
		Progress: operation,
		Backlog: func(context.Context, models.AgentDeliveryRetentionBatchOptions) (int64, error) {
			backlogCalls++
			return backlogValue, nil
		},
	})
	pass := func(snapshot Snapshot) {
		worker.reportProgress(t.Context(), clock.now, snapshot)
	}
	requireBacklogCalls := func(want int) {
		t.Helper()
		if backlogCalls != want {
			t.Fatalf("backlog calls = %d, want %d", backlogCalls, want)
		}
	}

	// The first pass that leaves work starts the run.
	start := clock.now
	backlogValue = 950
	pass(Snapshot{ContinuationPending: true, EventRowsRetired: 40, EventRowsRetained: models.AgentDeliveryRetainedReceipts{Terminal: 10}})
	status := progressStatus(t, registry, maintenance.StateChecking)
	if status.Processed != 50 || status.Remaining == nil || *status.Remaining != 950 {
		t.Fatalf("first pass status = %+v, want processed 50 and remaining 950", status)
	}
	requireBacklogCalls(1)

	clock.now = start.Add(31 * time.Second)
	backlogValue = 800
	pass(Snapshot{ContinuationPending: true, EventRowsRetired: 150})
	status = progressStatus(t, registry, maintenance.StateRunning)
	if status.Percent == nil || *status.Percent != 20 {
		t.Fatalf("running percent = %v, want 20", status.Percent)
	}
	requireBacklogCalls(2)

	// A failed pass reports, then waits. The start time does not move.
	clock.now = start.Add(36 * time.Second)
	pass(Snapshot{ContinuationPending: true, FailedBatches: 1})
	status = progressStatus(t, registry, maintenance.StateWaiting)
	if status.StartedAt == nil || !status.StartedAt.Equal(start) {
		t.Fatalf("waiting started_at = %v, want %v", status.StartedAt, start)
	}
	requireBacklogCalls(3)

	// A busy pass that leaves work keeps the run going. The loop does not sleep
	// before the next pass, so the operation is not paused.
	clock.now = start.Add(40 * time.Second)
	backlogValue = 400
	pass(Snapshot{ContinuationPending: true, BusyBatches: 1})
	progressStatus(t, registry, maintenance.StateRunning)
	requireBacklogCalls(4)

	// A busy pass with no work left waits, because the loop sleeps before it retries.
	clock.now = start.Add(41 * time.Second)
	pass(Snapshot{BusyBatches: 1})
	progressStatus(t, registry, maintenance.StateWaiting)
	requireBacklogCalls(5)

	// The next report resumes the run with the same start time and a percentage that never falls.
	clock.now = start.Add(42 * time.Second)
	backlogValue = 300
	pass(Snapshot{ContinuationPending: true, EventRowsRetired: 300})
	status = progressStatus(t, registry, maintenance.StateRunning)
	if status.StartedAt == nil || !status.StartedAt.Equal(start) {
		t.Fatalf("resumed started_at = %v, want %v", status.StartedAt, start)
	}
	if status.Percent == nil || *status.Percent != 62 {
		t.Fatalf("resumed percent = %v, want 62", status.Percent)
	}
	requireBacklogCalls(6)

	// A pass with no work left reports once more and finishes the run.
	clock.now = start.Add(50 * time.Second)
	backlogValue = 0
	pass(Snapshot{})
	progressStatus(t, registry, maintenance.StateIdle)
	requireBacklogCalls(7)

	// An ordinary idle pass only marks the operation idle and reads nothing else.
	clock.now = start.Add(60 * time.Second)
	pass(Snapshot{})
	progressStatus(t, registry, maintenance.StateIdle)
	requireBacklogCalls(7)
}

// @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.1
func TestDeliveryRetentionScanOfKeptRowsIsNotARun(t *testing.T) {
	clock := &progressTestClock{now: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)}
	registry := maintenance.NewRegistry(clock.Now)
	backlog := int64(0)
	worker := New(nil, db.NewPool(nil, nil), Options{
		Now:      clock.Now,
		Progress: registry.Register(ProgressKind),
		Backlog: func(context.Context, models.AgentDeliveryRetentionBatchOptions) (int64, error) {
			return backlog, nil
		},
	})
	scan := Snapshot{ContinuationPending: true, DiscoveryBatches: 500}
	pass := func(snapshot Snapshot, after time.Duration) {
		start := clock.now
		clock.now = clock.now.Add(after)
		worker.reportProgress(t.Context(), start, snapshot)
	}

	// Scanning kept rows for longer than the threshold never starts a run.
	for range 8 {
		pass(scan, 5*time.Second)
		progressStatus(t, registry, maintenance.StateIdle)
	}
	if _, finished := registry.LastLongRunFinishedAt(); finished {
		t.Fatal("a scan without work counted as a long run")
	}

	// A scan while expired rows remain belongs to the run.
	backlog = 1000
	pass(scan, 5*time.Second)
	pass(scan, 30*time.Second)
	progressStatus(t, registry, maintenance.StateRunning)

	// A scan tail with no backlog left keeps an active run open, because the
	// sweep can still reach a protected payload that cleanup has to prune.
	backlog = 0
	pass(Snapshot{ContinuationPending: true, EventRowsRetired: 1000}, 5*time.Second)
	progressStatus(t, registry, maintenance.StateRunning)
	pass(scan, 5*time.Second)
	progressStatus(t, registry, maintenance.StateRunning)
	if _, finished := registry.LastLongRunFinishedAt(); finished {
		t.Fatal("a scan tail finished the run before the sweep stopped")
	}

	// The run ends when a pass leaves no continuation.
	pass(Snapshot{}, 5*time.Second)
	progressStatus(t, registry, maintenance.StateIdle)
	if _, finished := registry.LastLongRunFinishedAt(); !finished {
		t.Fatal("the finished run was not recorded as a long run")
	}
}
