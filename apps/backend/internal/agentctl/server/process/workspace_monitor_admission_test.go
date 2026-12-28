package process

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/subproc"
)

// Admission timeouts are queue pressure, not Git failures. Counting them
// against the failure budget permanently stops monitoring a healthy workspace.
func TestMonitorTickAdmissionPressureDoesNotConsumeFailureBudget(t *testing.T) {
	wt, _ := newSlowPollTracker(t)
	t.Cleanup(subproc.Git().SetCapForTest(1))
	hold, err := subproc.AcquireGit(context.Background(), subproc.GitInteractive)
	if err != nil {
		t.Fatalf("hold Git slot: %v", err)
	}
	defer hold()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	var last workspaceState
	failures := maxConsecutiveGitFailures - 1
	if stop := wt.monitorTick(ctx, &last, &failures); stop {
		t.Fatal("admission pressure stopped the workspace monitor")
	}
	if failures != 0 {
		t.Fatalf("consecutiveFailures = %d, want 0 after admission pressure", failures)
	}
}
