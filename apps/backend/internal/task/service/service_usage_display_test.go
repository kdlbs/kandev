package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/task/stepusage"
)

func TestGetTaskSessionUsageDisplay_ScopingAndNativeFallback(t *testing.T) {
	svc, _, repo := createTestService(t)
	seedScopedWorkspaces(t, repo)
	seedUsageEvent(t, repo, "evt-priced", "task-b", "sess-b")
	if _, err := svc.GetTaskSessionUsageDisplay(ctxAs("user-a"), "task-b", "sess-b"); !errors.Is(err, repoerrors.ErrTaskNotFound) {
		t.Fatalf("foreign GetTaskSessionUsageDisplay: %v", err)
	}
	totals, err := svc.GetTaskSessionUsageDisplay(ctxAs("user-b"), "task-b", "sess-b")
	if err != nil {
		t.Fatal(err)
	}
	if got := *totals.Display; got.Source != "native" || !got.CostKnown || got.CostPartial || got.Pending {
		t.Fatalf("priced display = %+v", got)
	}
	if err := repo.CreateTaskUsageEvent(context.Background(), &models.TaskUsageEvent{
		UsageEventID: "evt-unpriced", TaskID: "task-b", SessionID: "sess-b", AgentType: "claude",
		Model: "new-model", TokensIn: 10, TokensTotal: 10, CostSource: "unpriced", ContractVersion: 1,
	}); err != nil {
		t.Fatal(err)
	}
	totals, err = svc.GetTaskSessionUsageDisplay(ctxAs("user-b"), "task-b", "sess-b")
	if err != nil {
		t.Fatal(err)
	}
	if got := *totals.Display; !got.CostKnown || !got.CostPartial {
		t.Fatalf("an unpriced turn must leave a known but partial cost: %+v", got)
	}
}

type uncapturedUsageReader struct{ pending bool }

func (r uncapturedUsageReader) ReadSelectedSessionUsage(context.Context, string, string, string) (*models.TaskUsageTotals, bool, error) {
	return nil, r.pending, nil
}

func (r uncapturedUsageReader) ReadSelectedTaskWorkflowUsage(context.Context, string, string, time.Time) (*stepusage.Report, bool, error) {
	return nil, r.pending, nil
}

func TestNativeFallbackReportsOnlyAnExpectedPublicationAsPending(t *testing.T) {
	svc, _, repo := createTestService(t)
	seedScopedWorkspaces(t, repo)
	seedUsageEvent(t, repo, "evt-priced", "task-b", "sess-b")
	for _, pending := range []bool{false, true} {
		svc.SetSelectedWorkflowUsage(uncapturedUsageReader{pending: pending})
		totals, err := svc.GetTaskSessionUsageDisplay(ctxAs("user-b"), "task-b", "sess-b")
		if err != nil {
			t.Fatal(err)
		}
		if totals.Display.Pending != pending {
			t.Fatalf("display pending = %v, want %v", totals.Display.Pending, pending)
		}
	}
}
