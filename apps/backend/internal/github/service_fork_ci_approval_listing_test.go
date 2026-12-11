package github

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
)

func hiddenRunFixture(t *testing.T, client *MockClient, pr *TaskPR) WorkflowRun {
	t.Helper()
	run := WorkflowRun{
		ID: 100, RunAttempt: 1, WorkflowID: 9, Name: "CI", Event: workflowEventPullRequest,
		Status: workflowStatusCompleted, Conclusion: workflowConclusionActionRequired,
		HeadSHA: pr.HeadSHA, HeadBranch: pr.HeadBranch,
		HeadRepoOwner: "contributor", HeadRepoName: "widget",
		HTMLURL: "https://github.com/acme/widget/actions/runs/100",
	}
	client.ReplaceWorkflowRuns(pr.Owner, pr.Repo, pr.HeadSHA, []WorkflowRun{run})
	return run
}

func TestApproveForkCI_ApprovesObservedRunMissingFromListing(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	stored := seedForkCITestPR(t, store, newForkCITestPR())
	client := newForkCITestMockClient(t, stored)
	hiddenRunFixture(t, client, stored)
	client.HideWorkflowRunFromListing(100)
	svc, _ := newForkCITestService(t, store)
	resolved := &resolvedServiceClient{Client: client, CacheScope: "scope"}

	if err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored); err != nil {
		t.Fatalf("approve observed run missing from the listing: %v", err)
	}
	calls := client.ForkApprovalCalls()
	if len(calls) != 1 || calls[0].RunID != 100 {
		t.Fatalf("approval calls = %#v, want one call for run 100", calls)
	}
	claimed, err := store.HasForkCIApprovalClaim(
		ctx, stored.WorkspaceID, stored.Owner, stored.Repo, 100, 1,
	)
	if err != nil || !claimed {
		t.Fatalf("approved claim = %v, err = %v, want true", claimed, err)
	}
}

func TestApproveForkCI_RecordsErrorWhenObservedRunUnreadable(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	stored := seedForkCITestPR(t, store, newForkCITestPR())
	client := newForkCITestMockClient(t, stored)
	client.ReplaceWorkflowRuns(stored.Owner, stored.Repo, stored.HeadSHA, nil)
	svc, _ := newForkCITestService(t, store)
	resolved := &resolvedServiceClient{Client: client, CacheScope: "scope"}

	err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored)
	var approvalErr *ForkCIApprovalError
	if !errors.As(err, &approvalErr) || approvalErr.Code != ForkCIApprovalErrorRejected {
		t.Fatalf("unreadable observed run error = %v, want rejected ForkCIApprovalError", err)
	}
	if calls := client.ForkApprovalCalls(); len(calls) != 0 {
		t.Fatalf("approval calls = %#v, want no provider write", calls)
	}
	state, err := store.GetTaskCIPRState(ctx, stored.TaskID, stored.RepositoryID, stored.PRNumber)
	if err != nil || state == nil {
		t.Fatalf("load CI state: state=%v err=%v", state, err)
	}
	if state.ForkCIApprovalErrorCode != ForkCIApprovalErrorRejected ||
		state.ForkCIApprovalRunID != 100 {
		t.Fatalf("recorded approval error = %#v, want rejected for run 100", state)
	}
}

func TestApproveForkCI_SkipsObservedRunNoLongerHeld(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*MockClient, *TaskPR)
	}{
		{
			name: "conclusion changed",
			mutate: func(client *MockClient, pr *TaskPR) {
				run := hiddenRunFixture(t, client, pr)
				run.Conclusion = "success"
				client.ReplaceWorkflowRuns(pr.Owner, pr.Repo, pr.HeadSHA, []WorkflowRun{run})
			},
		},
		{
			name: "run now has jobs",
			mutate: func(client *MockClient, pr *TaskPR) {
				hiddenRunFixture(t, client, pr)
				client.ReplaceWorkflowRunJobs(
					pr.Owner, pr.Repo, 100, 1, []WorkflowJob{{ID: 7, Name: "test"}},
				)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			store := newTestStore(t)
			stored := seedForkCITestPR(t, store, newForkCITestPR())
			client := newForkCITestMockClient(t, stored)
			test.mutate(client, stored)
			svc, _ := newForkCITestService(t, store)
			resolved := &resolvedServiceClient{Client: client, CacheScope: "scope"}

			if err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored); err != nil {
				t.Fatalf("approve no-longer-held run: %v", err)
			}
			if calls := client.ForkApprovalCalls(); len(calls) != 0 {
				t.Fatalf("approval calls = %#v, want none", calls)
			}
			state, err := store.GetTaskCIPRState(ctx, stored.TaskID, stored.RepositoryID, stored.PRNumber)
			if err != nil {
				t.Fatalf("load CI state: %v", err)
			}
			if state != nil && state.ForkCIApprovalErrorCode != "" {
				t.Fatalf("recorded approval error = %q, want none", state.ForkCIApprovalErrorCode)
			}
		})
	}
}

type cancelledForkRunReader struct {
	*MockClient
	cancelRunID int64
	calls       atomic.Int64
}

func (c *cancelledForkRunReader) GetWorkflowRun(
	ctx context.Context, owner, repo string, runID int64,
) (*WorkflowRun, error) {
	c.calls.Add(1)
	if runID == c.cancelRunID {
		return nil, context.Canceled
	}
	return c.MockClient.GetWorkflowRun(ctx, owner, repo, runID)
}

func TestApproveForkCI_ReturnsLaterStopReasonAfterEarlierFailure(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	pr := newForkCITestPR()
	pr.WorkflowAttention.Runs = append(pr.WorkflowAttention.Runs, WorkflowAttentionRun{
		RunID: 101, RunAttempt: 1, Name: "Lint",
		Reason: workflowAttentionApprovalRequiredReason,
	})
	stored := seedForkCITestPR(t, store, pr)
	base := newForkCITestMockClient(t, stored)
	// Run 100 is no longer readable, so it records a real rejection first.
	base.ReplaceWorkflowRuns(stored.Owner, stored.Repo, stored.HeadSHA, nil)
	client := &cancelledForkRunReader{MockClient: base, cancelRunID: 101}
	svc, _ := newForkCITestService(t, store)
	resolved := &resolvedServiceClient{Client: client, CacheScope: "scope"}

	err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("stop error = %v, want the later context.Canceled", err)
	}
	if calls := client.calls.Load(); calls != 2 {
		t.Fatalf("candidate reads = %d, want both attempts before the loop stops", calls)
	}
	state, stateErr := store.GetTaskCIPRState(ctx, stored.TaskID, stored.RepositoryID, stored.PRNumber)
	if stateErr != nil || state == nil {
		t.Fatalf("load CI state: state=%v err=%v", state, stateErr)
	}
	if state.ForkCIApprovalErrorCode != ForkCIApprovalErrorRejected || state.ForkCIApprovalRunID != 100 {
		t.Fatalf("recorded approval error = %#v, want the earlier rejected run", state)
	}
}

func TestApproveForkCI_ClearsUnknownAttemptErrorAfterRetry(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	pr := newForkCITestPR()
	pr.WorkflowAttention.Runs[0].RunAttempt = 0
	stored := seedForkCITestPR(t, store, pr)
	client := newForkCITestMockClient(t, stored)
	client.ReplaceWorkflowRuns(stored.Owner, stored.Repo, stored.HeadSHA, nil)
	svc, _ := newForkCITestService(t, store)
	resolved := &resolvedServiceClient{Client: client, CacheScope: "scope"}

	err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored)
	var approvalErr *ForkCIApprovalError
	if !errors.As(err, &approvalErr) || approvalErr.Code != ForkCIApprovalErrorRejected {
		t.Fatalf("unreadable hold error = %v, want rejected", err)
	}
	state, stateErr := store.GetTaskCIPRState(ctx, stored.TaskID, stored.RepositoryID, stored.PRNumber)
	if stateErr != nil || state == nil {
		t.Fatalf("load failed CI state: state=%v err=%v", state, stateErr)
	}
	if state.ForkCIApprovalErrorCode != ForkCIApprovalErrorRejected ||
		state.ForkCIApprovalRunAttempt != 0 {
		t.Fatalf("failed attempt feedback = %#v, want rejected attempt 0", state)
	}

	hiddenRunFixture(t, client, stored)
	if err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored); err != nil {
		t.Fatalf("retry approval: %v", err)
	}
	if calls := client.ForkApprovalCalls(); len(calls) != 1 || calls[0].RunID != 100 {
		t.Fatalf("approval calls = %#v, want one call for run 100", calls)
	}
	state, stateErr = store.GetTaskCIPRState(ctx, stored.TaskID, stored.RepositoryID, stored.PRNumber)
	if stateErr != nil || state == nil {
		t.Fatalf("load cleared CI state: state=%v err=%v", state, stateErr)
	}
	if state.ForkCIApprovalErrorCode != "" || state.ForkCIApprovalRunID != 0 {
		t.Fatalf("approval feedback after retry = %#v, want cleared", state)
	}
}
