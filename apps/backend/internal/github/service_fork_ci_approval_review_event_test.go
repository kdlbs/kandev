package github

import (
	"context"
	"errors"
	"testing"
)

func reviewEventHoldPR() *TaskPR {
	pr := newForkCITestPR()
	pr.WorkflowAttention.Runs[0].RunID = 500
	// The monitored workflow phase stores no run attempt for check-suite runs.
	pr.WorkflowAttention.Runs[0].RunAttempt = 0
	return pr
}

func reviewEventHoldRun(pr *TaskPR) WorkflowRun {
	return WorkflowRun{
		ID: 500, RunAttempt: 1, WorkflowID: 77, Name: "Claude Code",
		Event: workflowEventPullRequestReviewComment, Status: workflowStatusCompleted,
		Conclusion: workflowConclusionActionRequired,
		HeadSHA:    pr.HeadSHA, HeadBranch: pr.HeadBranch,
		// REST reports the base repository as the source for review-event runs.
		HeadRepoOwner: pr.Owner, HeadRepoName: pr.Repo,
		HTMLURL: "https://github.com/acme/widget/actions/runs/500",
	}
}

func TestApproveForkCI_ApprovesBaseSourcedReviewEventRun(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	stored := seedForkCITestPR(t, store, reviewEventHoldPR())
	client := newForkCITestMockClient(t, stored)
	client.ReplaceWorkflowRuns(
		stored.Owner, stored.Repo, stored.HeadSHA, []WorkflowRun{reviewEventHoldRun(stored)},
	)
	svc, _ := newForkCITestService(t, store)
	resolved := &resolvedServiceClient{Client: client, CacheScope: "scope"}

	if err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored); err != nil {
		t.Fatalf("approve review-event hold: %v", err)
	}
	calls := client.ForkApprovalCalls()
	if len(calls) != 1 || calls[0].RunID != 500 {
		t.Fatalf("approval calls = %#v, want one call for run 500", calls)
	}
	claimed, err := store.HasForkCIApprovalClaim(
		ctx, stored.WorkspaceID, stored.Owner, stored.Repo, 500, 1,
	)
	if err != nil || !claimed {
		t.Fatalf("review-event claim = %v, err = %v, want the re-read attempt", claimed, err)
	}
}

type incompleteForkHeadLister struct {
	*MockClient
}

func (c *incompleteForkHeadLister) ListPRsByHeadAllStates(
	context.Context, string, string, string, string, string,
) ([]*PR, bool, error) {
	return nil, false, nil
}

func TestApproveForkCI_RecordsAmbiguousReviewEventRun(t *testing.T) {
	tests := []struct {
		name      string
		mutateRun func(*WorkflowRun)
		build     func(*MockClient, *TaskPR) Client
	}{
		{
			name: "two pull requests map",
			build: func(client *MockClient, pr *TaskPR) Client {
				client.AddPR(&PR{
					Number: 8, State: "open", HeadSHA: pr.HeadSHA, HeadBranch: pr.HeadBranch,
					RepoOwner: pr.Owner, RepoName: pr.Repo,
					HeadRepoOwner: "contributor", HeadRepoName: "widget",
				})
				return client
			},
		},
		{
			name: "listing is incomplete",
			build: func(client *MockClient, _ *TaskPR) Client {
				return &incompleteForkHeadLister{MockClient: client}
			},
		},
		{
			name: "matching association still needs a complete listing",
			mutateRun: func(run *WorkflowRun) {
				run.PullRequests = []WorkflowRunPullRequest{{
					Number: 7, HeadSHA: run.HeadSHA, HeadBranch: run.HeadBranch,
					HeadRepoOwner: "contributor", HeadRepoName: "widget",
				}}
			},
			build: func(client *MockClient, _ *TaskPR) Client {
				return &incompleteForkHeadLister{MockClient: client}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			store := newTestStore(t)
			stored := seedForkCITestPR(t, store, reviewEventHoldPR())
			base := newForkCITestMockClient(t, stored)
			run := reviewEventHoldRun(stored)
			if test.mutateRun != nil {
				test.mutateRun(&run)
			}
			base.ReplaceWorkflowRuns(stored.Owner, stored.Repo, stored.HeadSHA, []WorkflowRun{run})
			client := test.build(base, stored)
			svc, _ := newForkCITestService(t, store)
			resolved := &resolvedServiceClient{Client: client, CacheScope: "scope"}

			err := svc.approveForkCIRunsForPR(ctx, resolved, base, stored)
			var approvalErr *ForkCIApprovalError
			if !errors.As(err, &approvalErr) || approvalErr.Code != ForkCIApprovalErrorAmbiguous {
				t.Fatalf("ambiguous review-event error = %v, want ambiguous", err)
			}
			if calls := base.ForkApprovalCalls(); len(calls) != 0 {
				t.Fatalf("approval calls = %#v, want no provider write", calls)
			}
			state, err := store.GetTaskCIPRState(ctx, stored.TaskID, stored.RepositoryID, stored.PRNumber)
			if err != nil || state == nil {
				t.Fatalf("load CI state: state=%v err=%v", state, err)
			}
			if state.ForkCIApprovalErrorCode != ForkCIApprovalErrorAmbiguous ||
				state.ForkCIApprovalRunID != 500 {
				t.Fatalf("recorded approval error = %#v, want ambiguous for run 500", state)
			}
		})
	}
}
