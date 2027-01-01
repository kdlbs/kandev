package database

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/system/jobs"
	"github.com/kandev/kandev/internal/system/maintenance"
)

// A VACUUM request while the previous one is queued or running returns that
// job, so one shrink never queues a second full rewrite behind the first.
func TestVacuum_SecondRequestWhileActiveReturnsSameJob(t *testing.T) {
	svc, tracker, _, _ := newTestService(t)
	ctx := context.Background()

	// Holding the maintenance lease keeps the first job waiting in its active state.
	release, err := maintenance.ForPool(svc.pool).Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire maintenance lease: %v", err)
	}
	first := svc.Vacuum(ctx)
	if second := svc.Vacuum(ctx); second != first {
		t.Fatalf("second Vacuum = %q, want the active job %q", second, first)
	}
	release()
	waitForState(t, tracker, first, jobs.StateSucceeded)

	// Once the job has ended, a new request starts a new job.
	next := svc.Vacuum(ctx)
	if next == first {
		t.Fatalf("Vacuum after the job ended reused %q", first)
	}
	waitForState(t, tracker, next, jobs.StateSucceeded)
}
