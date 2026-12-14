package service_test

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/office/service"
)

func TestHandleRunFailure_UnconfirmedRunSessionSettlementKeepsClaim(t *testing.T) {
	svc, _ := newTestServiceWithBus(t)
	ctx := context.Background()
	createTestAgent(t, svc, "ws-1", "agent-run-session-settlement")
	if _, err := svc.QueueRun(ctx, "agent-run-session-settlement", service.RunReasonRoutineTrigger, `{}`, "settlement-unconfirmed"); err != nil {
		t.Fatalf("queue run: %v", err)
	}
	run, err := svc.ClaimNextRun(ctx)
	if err != nil || run == nil {
		t.Fatalf("claim run: run=%#v err=%v", run, err)
	}

	if err := svc.HandleRunFailure(ctx, run, service.ErrRunSessionSettlementUnconfirmed); err != nil {
		t.Fatalf("handle unconfirmed settlement: %v", err)
	}
	stored, err := svc.GetRun(ctx, run.ID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	if stored.Status != service.RunStatusClaimed || stored.RetryCount != 0 || stored.ScheduledRetryAt != nil {
		t.Fatalf("run state = status %q, retry %d, retry_at %v; want claimed with no retry", stored.Status, stored.RetryCount, stored.ScheduledRetryAt)
	}
}
