package github

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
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
		ctx, attention, attention, &TaskPR{}, false, "workspace-1", "acme", "widget",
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
		ctx, attention, attention, &TaskPR{}, false, "workspace-1", "acme", "widget",
	) {
		t.Fatal("an unchanged claimed run must not keep waking the worker")
	}
}

func TestForkCIApprovalWakesMixedStateUnclaimedHold(t *testing.T) {
	store := newTestStore(t)
	svc := &Service{store: store, logger: testLogger(t)}
	ctx := context.Background()
	attention := &WorkflowAttention{
		State: WorkflowAttentionActionRequired, HeadSHA: "head-1", ObservedAt: time.Now().UTC(),
		Runs: []WorkflowAttentionRun{
			{
				RunID: 76, RunAttempt: 1, Name: "Other",
				Reason: workflowAttentionActionRequiredReason,
			},
			{
				RunID: 77, RunAttempt: 1, Name: "CI",
				Reason: workflowAttentionApprovalRequiredReason,
			},
		},
	}

	if !svc.workflowAttentionPublicationNeeded(
		ctx, attention, attention, &TaskPR{}, false, "workspace-1", "acme", "widget",
	) {
		t.Fatal("an unclaimed approval hold must wake the worker even when another run makes the state action_required")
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
	var publishedOptions *TaskCIOptionsResponse
	if _, err := eventBus.Subscribe(events.GitHubTaskCIOptionsUpdated, func(_ context.Context, event *bus.Event) error {
		options, ok := event.Data.(*TaskCIOptionsResponse)
		if !ok || options == nil || options.TaskID != "task-1" {
			t.Errorf("unexpected CI options event payload: %#v", event.Data)
			return nil
		}
		publishedOptions = options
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
	if publishedOptions == nil || publishedOptions.WorkspaceID != "workspace-1" {
		t.Fatalf("published workspace = %#v, want workspace-1", publishedOptions)
	}
	saved, err := store.UpdateTaskCIOptions(ctx, "task-1", TaskCIOptionsPatch{
		AutoFixPromptOverride: stringPtr("saved after publish"),
	})
	if err != nil {
		t.Fatalf("update CI options: %v", err)
	}
	if !saved.UpdatedAt.After(publishedOptions.UpdatedAt) {
		t.Fatalf("saved version %s must be newer than published snapshot %s",
			saved.UpdatedAt, publishedOptions.UpdatedAt)
	}
}

func TestForkCIUnchangedHoldRepublishesThroughWorkflowStorage(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Now().UTC()
	attention := &WorkflowAttention{
		State: WorkflowAttentionApprovalRequired, HeadSHA: "head-1", ObservedAt: now,
		Runs: []WorkflowAttentionRun{{
			RunID: 77, RunAttempt: 1, Name: "CI",
			Reason: workflowAttentionApprovalRequiredReason,
		}},
	}
	pr := &TaskPR{
		TaskID: "task-1", WorkspaceID: "workspace-1", RepositoryID: "repo-1",
		Owner: "acme", Repo: "widget", PRNumber: 7,
		PRURL: "https://github.com/acme/widget/pull/7", PRTitle: "PR",
		HeadBranch: "feature", BaseBranch: "main", HeadSHA: "head-1", State: "open",
		CreatedAt: now, WorkflowAttention: attention,
	}
	if err := store.CreateTaskPR(ctx, pr); err != nil {
		t.Fatalf("CreateTaskPR: %v", err)
	}
	eventBus := bus.NewMemoryEventBus(testLogger(t))
	t.Cleanup(eventBus.Close)
	var published atomic.Int32
	if _, err := eventBus.Subscribe(events.GitHubTaskPRUpdated, func(context.Context, *bus.Event) error {
		published.Add(1)
		return nil
	}); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	svc := &Service{store: store, eventBus: eventBus, logger: testLogger(t)}
	target := &workflowPhaseTarget{
		owner: "acme", repo: "widget", number: 7, headSHA: "head-1",
		rows: []workflowPhaseRow{{
			TaskID: "task-1", WorkspaceID: "workspace-1", RepositoryID: "repo-1",
			Previous: attention,
		}},
	}

	// The first observation may publish; the second is identical and must still
	// wake the worker while the run attempt has no durable claim.
	svc.storeWorkflowPhaseAttention(ctx, target, attention)
	published.Store(0)
	svc.storeWorkflowPhaseAttention(ctx, target, attention)
	if published.Load() != 1 {
		t.Fatalf("unchanged unclaimed hold published %d events, want 1", published.Load())
	}

	claimed, err := store.ClaimForkCIApproval(ctx, ForkCIApprovalClaim{
		WorkspaceID: "workspace-1", Owner: "acme", Repo: "widget",
		RunID: 77, RunAttempt: 1, HeadSHA: "head-1", TaskID: "task-1", PRNumber: 7,
	})
	if err != nil || !claimed {
		t.Fatalf("claim: claimed=%v err=%v", claimed, err)
	}
	published.Store(0)
	svc.storeWorkflowPhaseAttention(ctx, target, attention)
	if published.Load() != 0 {
		t.Fatalf("claimed unchanged hold published %d events, want 0", published.Load())
	}
}
