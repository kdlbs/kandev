package github

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

func TestForkCIApprovalWakesUnchangedUnclaimedHold(t *testing.T) {
	store := newTestStore(t)
	svc := &Service{store: store, logger: testLogger(t)}
	ctx := context.Background()
	attention := &WorkflowAttention{
		State: WorkflowAttentionApprovalRequired, HeadSHA: "head-1", ObservedAt: time.Now().UTC(),
		Runs: []WorkflowAttentionRun{{
			RunID: 77, RunAttempt: 1, Name: "CI",
			Reason: workflowAttentionApprovalRequiredReason,
		}},
	}

	if !svc.workflowAttentionPublicationNeeded(
		ctx, attention, attention, "workspace-1", "acme", "widget",
	) {
		t.Fatal("an unchanged held run without a claim must wake the worker")
	}

	claimed, err := store.ClaimForkCIApproval(ctx, ForkCIApprovalClaim{
		WorkspaceID: "workspace-1", Owner: "acme", Repo: "widget",
		RunID: 77, RunAttempt: 1, HeadSHA: "head-1", TaskID: "task-1", PRNumber: 1,
	})
	if err != nil || !claimed {
		t.Fatalf("claim: claimed=%v err=%v", claimed, err)
	}
	if svc.workflowAttentionPublicationNeeded(
		ctx, attention, attention, "workspace-1", "acme", "widget",
	) {
		t.Fatal("an unchanged claimed run must not keep waking the worker")
	}
}

func TestForkCIPolicyChangePublishesLinkedTaskOptions(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Now().UTC()
	if err := store.CreateTaskPR(ctx, &TaskPR{
		TaskID: "task-1", WorkspaceID: "workspace-1", RepositoryID: "repo-1",
		Owner: "acme", Repo: "widget", PRNumber: 7,
		PRURL: "https://github.com/acme/widget/pull/7", PRTitle: "PR",
		HeadBranch: "feature", BaseBranch: "main", HeadSHA: "head-1", State: "open", CreatedAt: now,
	}); err != nil {
		t.Fatalf("CreateTaskPR: %v", err)
	}
	eventBus := bus.NewMemoryEventBus(testLogger(t))
	t.Cleanup(eventBus.Close)
	var published atomic.Int32
	if _, err := eventBus.Subscribe(events.GitHubTaskCIOptionsUpdated, func(context.Context, *bus.Event) error {
		published.Add(1)
		return nil
	}); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	svc := &Service{store: store, eventBus: eventBus, logger: testLogger(t)}
	svc.SetTaskIssueStore(forkCITestTaskStore{task: &taskmodels.Task{
		ID: "task-1", WorkspaceID: "workspace-1", WorkflowID: "workflow-1",
	}})
	svc.SetWorkflowPolicyReader(&forkCITestPolicyReader{
		workflow: &taskmodels.Workflow{ID: "workflow-1", Name: "PR Review"},
		tasks:    []*taskmodels.Task{{ID: "task-1", WorkspaceID: "workspace-1", WorkflowID: "workflow-1"}},
	})

	svc.RefreshForkCIApprovalPolicyForWorkflow(ctx, "workflow-1", false)
	if published.Load() == 0 {
		t.Fatal("a workflow policy change must publish linked task CI options")
	}
}
