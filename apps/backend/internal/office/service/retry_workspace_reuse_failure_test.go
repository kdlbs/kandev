package service_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/office/service"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/worktree"
)

// A launch refused because the inherited workspace cannot be safely reused
// is a deterministic ownership verdict, not a transient fault: retrying it on
// the 2m-2h backoff only hides it. The run fails at once and escalates, so the
// reason reaches the run, activity, and inbox surfaces.
func TestHandleRunFailure_PermanentWorkspaceReuseRefusalDoesNotRetry(t *testing.T) {
	svc, _ := newTestServiceWithBus(t)
	ctx := context.Background()

	createTestAgent(t, svc, "ws-1", "agent-reuse-unsafe")
	taskID := "task-reuse-unsafe"
	insertSyntheticTask(t, svc, taskID, "ws-1", "agent-reuse-unsafe")
	run := queueAndReadRun(t, svc, "agent-reuse-unsafe", taskID)

	launchErr := taskmodels.PermanentWorkspaceReuseError(
		"inherited task environment is unavailable: parent task p1 workspace could not be resolved")
	if err := svc.HandleRunFailure(ctx, run, launchErr); err != nil {
		t.Fatalf("handle failure: %v", err)
	}

	refreshed, err := svc.GetRun(ctx, run.ID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	if refreshed.Status != service.RunStatusFailed {
		t.Fatalf("run status = %q, want %q (permanent workspace refusal must fail immediately)",
			refreshed.Status, service.RunStatusFailed)
	}
	if refreshed.RetryCount != 0 || refreshed.ScheduledRetryAt != nil {
		t.Fatalf("retry_count = %d scheduled_retry_at = %v, want no retry scheduled",
			refreshed.RetryCount, refreshed.ScheduledRetryAt)
	}
}

func TestHandleRunFailure_InconclusiveWorkspaceReadRetries(t *testing.T) {
	svc, _ := newTestServiceWithBus(t)
	ctx := context.Background()
	createTestAgent(t, svc, "ws-1", "agent-reuse-read-error")
	taskID := "task-reuse-read-error"
	insertSyntheticTask(t, svc, taskID, "ws-1", "agent-reuse-read-error")
	run := queueAndReadRun(t, svc, "agent-reuse-read-error", taskID)

	launchErr := fmt.Errorf("%w: load parent task environment: temporary database read error: %w",
		worktree.ErrReuseWorktreeUnavailable, errors.New("database read failed"))
	if err := svc.HandleRunFailure(ctx, run, launchErr); err != nil {
		t.Fatalf("handle failure: %v", err)
	}

	refreshed, err := svc.GetRun(ctx, run.ID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	if refreshed.Status != service.RunStatusQueued || refreshed.RetryCount != 1 || refreshed.ScheduledRetryAt == nil {
		t.Fatalf("run status=%q retry_count=%d scheduled_retry_at=%v, want one retry for an inconclusive read",
			refreshed.Status, refreshed.RetryCount, refreshed.ScheduledRetryAt)
	}
}

// A child launched before its live parent materialized a workspace keeps the
// normal retry backoff, and the first deferral records why on the run.
func TestHandleRunFailure_PendingInheritedWorkspaceRetriesVisibly(t *testing.T) {
	svc, _ := newTestServiceWithBus(t)
	ctx := context.Background()

	createTestAgent(t, svc, "ws-1", "agent-reuse-pending")
	taskID := "task-reuse-pending"
	insertSyntheticTask(t, svc, taskID, "ws-1", "agent-reuse-pending")
	run := queueAndReadRun(t, svc, "agent-reuse-pending", taskID)

	launchErr := fmt.Errorf("%w: %w: %s", taskmodels.ErrWorkspaceReuseUnsafe, taskmodels.ErrInheritedWorkspacePending,
		taskmodels.DescribeInheritedEnvironmentPending("p1"))
	if err := svc.HandleRunFailure(ctx, run, launchErr); err != nil {
		t.Fatalf("handle failure: %v", err)
	}

	refreshed, err := svc.GetRun(ctx, run.ID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	if refreshed.Status != service.RunStatusQueued || refreshed.RetryCount != 1 {
		t.Fatalf("run status = %q retry_count = %d, want queued with one retry", refreshed.Status, refreshed.RetryCount)
	}
	events, err := svc.ListRunEventsForTest(ctx, run.ID)
	if err != nil {
		t.Fatalf("list run events: %v", err)
	}
	found := false
	for _, event := range events {
		if event.EventType == "workspace.inheritance_pending" && strings.Contains(event.Payload, "has not materialized a workspace yet") {
			found = true
		}
	}
	if !found {
		t.Fatalf("run events = %v, want a workspace.inheritance_pending event naming the reason", events)
	}
	activity, err := svc.ListActivity(ctx, "ws-1", 50)
	if err != nil {
		t.Fatalf("list activity: %v", err)
	}
	for _, entry := range activity {
		if string(entry.Action) == "agent.error" {
			t.Fatalf("pending inheritance must not escalate; found agent.error activity %v", entry)
		}
	}
}
