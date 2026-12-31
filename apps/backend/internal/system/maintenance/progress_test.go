package maintenance

import (
	"testing"
	"time"
)

// fakeClock is a settable clock for the registry's state and estimate rules.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) advance(d time.Duration) { c.now = c.now.Add(d) }

func statusOf(t *testing.T, registry *Registry, kind string) Status {
	t.Helper()
	for _, status := range registry.Statuses() {
		if status.Kind == kind {
			return status
		}
	}
	t.Fatalf("operation %q is not registered", kind)
	return Status{}
}

func requireState(t *testing.T, registry *Registry, kind string, want State) Status {
	t.Helper()
	status := statusOf(t, registry, kind)
	if status.State != want {
		t.Fatalf("%s state = %q, want %q (status %+v)", kind, status.State, want, status)
	}
	return status
}

// @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.1
// @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.5
// @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.8
func TestProgressStates(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)}
	registry := NewRegistry(clock.Now)
	cleanup := registry.Register("delivery_cleanup")
	other := registry.Register("second_operation")

	// Nil operations ignore every call, so unwired callers need no guard.
	var missing *Operation
	missing.Start(clock.now)
	missing.Report(1, nil)
	missing.Wait()
	missing.Finish()

	requireState(t, registry, "delivery_cleanup", StateChecking)

	start := clock.now
	cleanup.Start(start)
	requireState(t, registry, "delivery_cleanup", StateChecking)

	clock.advance(29 * time.Second)
	requireState(t, registry, "delivery_cleanup", StateChecking)

	clock.advance(time.Second)
	running := requireState(t, registry, "delivery_cleanup", StateRunning)
	if running.StartedAt == nil || !running.StartedAt.Equal(start) {
		t.Fatalf("running started_at = %v, want %v", running.StartedAt, start)
	}

	// A retry that starts while a run is active keeps the first start time.
	cleanup.Start(clock.now.Add(time.Minute))
	cleanup.Wait()
	waiting := requireState(t, registry, "delivery_cleanup", StateWaiting)
	if waiting.StartedAt == nil || !waiting.StartedAt.Equal(start) {
		t.Fatalf("waiting started_at = %v, want %v", waiting.StartedAt, start)
	}

	clock.advance(time.Second)
	cleanup.Report(10, nil)
	requireState(t, registry, "delivery_cleanup", StateRunning)

	clock.advance(5 * time.Second)
	cleanup.Finish()
	idle := requireState(t, registry, "delivery_cleanup", StateIdle)
	if idle.StartedAt != nil {
		t.Fatalf("idle started_at = %v, want nil", idle.StartedAt)
	}

	// A short run never reports running, even after the threshold has passed.
	short := clock.now.Add(time.Minute)
	clock.now = short
	cleanup.Start(short)
	clock.advance(5 * time.Second)
	requireState(t, registry, "delivery_cleanup", StateChecking)
	cleanup.Finish()
	requireState(t, registry, "delivery_cleanup", StateIdle)

	// The other operation keeps its own state.
	requireState(t, registry, "second_operation", StateChecking)
	other.Start(clock.now)
	clock.advance(30 * time.Second)
	requireState(t, registry, "second_operation", StateRunning)
	requireState(t, registry, "delivery_cleanup", StateIdle)
}

// @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.2
func TestProgressEstimate(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)}
	registry := NewRegistry(clock.Now)
	operation := registry.Register("delivery_cleanup")
	count := func(n int64) *int64 { return &n }

	operation.Start(clock.now)
	clock.advance(10 * time.Second)
	operation.Report(100, count(300))
	status := statusOf(t, registry, "delivery_cleanup")
	requirePercent(t, status, 25)
	requireEstimate(t, status, 30)

	// The remaining count falls: 200 processed of 300 total is 66 percent.
	clock.advance(10 * time.Second)
	operation.Report(100, count(100))
	status = statusOf(t, registry, "delivery_cleanup")
	requirePercent(t, status, 66)
	requireEstimate(t, status, 10)

	// An unmeasured report subtracts its processed items from the previous count.
	clock.advance(time.Second)
	operation.Report(0, nil)
	status = statusOf(t, registry, "delivery_cleanup")
	if status.Remaining == nil || *status.Remaining != 100 {
		t.Fatalf("remaining after unmeasured report = %v, want 100", status.Remaining)
	}
	requirePercent(t, status, 66)

	// A growing remaining count never lowers the percentage.
	clock.advance(time.Second)
	operation.Report(0, count(500))
	status = statusOf(t, registry, "delivery_cleanup")
	requirePercent(t, status, 66)

	// The percentage stays below 100 until the run finishes.
	clock.advance(time.Second)
	operation.Report(500, count(0))
	status = statusOf(t, registry, "delivery_cleanup")
	requirePercent(t, status, 99)

	operation.Finish()
	operation.Start(clock.now)
	clock.advance(time.Second)
	operation.Report(5, nil)
	status = statusOf(t, registry, "delivery_cleanup")
	if status.Remaining != nil || status.Percent != nil || status.EstimatedSecondsRemaining != nil {
		t.Fatalf("first unmeasured report must give null values, got %+v", status)
	}
	if status.Processed != 5 {
		t.Fatalf("processed = %d, want 5", status.Processed)
	}

	// Nothing processed and nothing remaining says nothing about the progress.
	operation.Finish()
	operation.Start(clock.now)
	operation.Report(0, count(0))
	status = statusOf(t, registry, "delivery_cleanup")
	if status.Remaining != nil || status.Percent != nil {
		t.Fatalf("an empty count must give null values, got %+v", status)
	}
}

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-004.4
func TestRegistryChangeCallbackFiresOncePerRunOutsideMutex(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)}
	registry := NewRegistry(clock.Now)
	operation := registry.Register("delivery_cleanup")
	calls := 0
	registry.SetOnChange(func() {
		calls++
		_ = registry.Statuses()
	})

	var missing *Operation
	missing.Start(clock.now)
	missing.Report(1, nil)
	missing.Wait()
	missing.Finish()
	if calls != 0 {
		t.Fatalf("nil operation fired %d callbacks, want 0", calls)
	}

	done := make(chan struct{})
	go func() {
		operation.Start(clock.now)
		operation.Start(clock.now.Add(time.Minute))
		operation.Report(10, nil)
		operation.Wait()
		if calls != 1 {
			t.Errorf("calls after start/report/wait = %d, want 1", calls)
		}
		operation.Finish()
		operation.Finish()
		if calls != 2 {
			t.Errorf("calls after finish = %d, want 2", calls)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("registry change callback deadlocked while reading the registry")
	}
}

func requirePercent(t *testing.T, status Status, want int) {
	t.Helper()
	if status.Percent == nil || *status.Percent != want {
		t.Fatalf("percent = %v, want %d (status %+v)", status.Percent, want, status)
	}
}

func requireEstimate(t *testing.T, status Status, want int64) {
	t.Helper()
	if status.EstimatedSecondsRemaining == nil || *status.EstimatedSecondsRemaining != want {
		t.Fatalf("estimate = %v, want %d (status %+v)", status.EstimatedSecondsRemaining, want, status)
	}
}
