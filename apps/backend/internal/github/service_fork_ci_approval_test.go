package github

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type forkCITestTaskStore struct {
	task *taskmodels.Task
}

func (s forkCITestTaskStore) GetTask(context.Context, string) (*taskmodels.Task, error) {
	return s.task, nil
}
func (s forkCITestTaskStore) ListTaskRepositories(context.Context, string) ([]*taskmodels.TaskRepository, error) {
	return nil, nil
}
func (s forkCITestTaskStore) GetRepository(context.Context, string) (*taskmodels.Repository, error) {
	return nil, nil
}
func (s forkCITestTaskStore) UpdateTaskGitHubIssue(context.Context, string, *taskmodels.TaskGitHubIssueLink) (*taskmodels.Task, error) {
	return s.task, nil
}

type forkCITestPolicyReader struct {
	workflow *taskmodels.Workflow
	tasks    []*taskmodels.Task
}

func (r forkCITestPolicyReader) GetWorkflow(context.Context, string) (*taskmodels.Workflow, error) {
	return r.workflow, nil
}
func (r forkCITestPolicyReader) ListTasks(context.Context, string) ([]*taskmodels.Task, error) {
	return r.tasks, nil
}

func newForkCITestPR() *TaskPR {
	now := time.Now().UTC()
	return &TaskPR{
		TaskID: "task-1", WorkspaceID: "workspace-1", RepositoryID: "repo-1",
		Owner: "acme", Repo: "widget", PRNumber: 7,
		PRURL: "https://github.com/acme/widget/pull/7", PRTitle: "Fork change",
		HeadBranch: "feature", BaseBranch: "main", HeadSHA: "head-1",
		State: "open", CreatedAt: now,
		WorkflowAttention: &WorkflowAttention{
			State: WorkflowAttentionApprovalRequired, HeadSHA: "head-1", ObservedAt: now,
			Runs: []WorkflowAttentionRun{{
				RunID: 100, RunAttempt: 1, WorkflowID: 9, Name: "CI",
				URL:    "https://github.com/acme/widget/actions/runs/100",
				Reason: workflowAttentionApprovalRequiredReason,
			}},
		},
	}
}

func newForkCITestService(t *testing.T, store *Store) (*Service, *forkCITestPolicyReader) {
	t.Helper()
	reader := &forkCITestPolicyReader{workflow: &taskmodels.Workflow{
		ID: "workflow-1", Name: "PR Review", AutoApproveForkCI: true,
	}}
	svc := &Service{store: store, logger: testLogger(t)}
	svc.SetTaskIssueStore(forkCITestTaskStore{task: &taskmodels.Task{ID: "task-1", WorkflowID: "workflow-1"}})
	svc.SetWorkflowPolicyReader(reader)
	return svc, reader
}

func newForkCITestMockClient(t *testing.T, pr *TaskPR) *MockClient {
	t.Helper()
	client := NewMockClient()
	client.AddPR(&PR{
		Number: pr.PRNumber, State: "open", HeadSHA: pr.HeadSHA, HeadBranch: pr.HeadBranch,
		RepoOwner: pr.Owner, RepoName: pr.Repo,
		HeadRepoOwner: "contributor", HeadRepoName: "widget",
	})
	client.AddWorkflowRuns(pr.Owner, pr.Repo, pr.HeadSHA, []WorkflowRun{{
		ID: 100, RunAttempt: 1, WorkflowID: 9, Name: "CI", Event: workflowEventPullRequest,
		Status: workflowStatusCompleted, Conclusion: workflowConclusionActionRequired,
		HeadSHA: pr.HeadSHA, HeadBranch: pr.HeadBranch,
		HeadRepoOwner: "contributor", HeadRepoName: "widget",
		HTMLURL: "https://github.com/acme/widget/actions/runs/100",
	}})
	return client
}

func seedForkCITestPR(t *testing.T, store *Store, pr *TaskPR) *TaskPR {
	t.Helper()
	if err := store.CreateTaskPR(context.Background(), pr); err != nil {
		t.Fatalf("CreateTaskPR: %v", err)
	}
	stored, err := store.GetTaskPRByRepoAndNumber(context.Background(), pr.TaskID, pr.RepositoryID, pr.PRNumber)
	if err != nil || stored == nil {
		t.Fatalf("load seeded PR: %v", err)
	}
	return stored
}

func TestForkCIApprovalApprovesHeldRunOnce(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	stored := seedForkCITestPR(t, store, newForkCITestPR())
	client := newForkCITestMockClient(t, stored)
	svc, _ := newForkCITestService(t, store)
	resolved := &resolvedServiceClient{Client: client, CacheScope: "scope"}

	if err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored); err != nil {
		t.Fatalf("approve fork CI runs: %v", err)
	}
	if calls := client.ForkApprovalCalls(); len(calls) != 1 || calls[0].RunID != 100 {
		t.Fatalf("approval calls = %#v, want one call for run 100", calls)
	}

	// Restore the same held run so only the durable claim can suppress the
	// second request.
	client.ReplaceWorkflowRuns(stored.Owner, stored.Repo, stored.HeadSHA, []WorkflowRun{{
		ID: 100, RunAttempt: 1, WorkflowID: 9, Name: "CI", Event: workflowEventPullRequest,
		Status: workflowStatusCompleted, Conclusion: workflowConclusionActionRequired,
		HeadSHA: stored.HeadSHA, HeadBranch: stored.HeadBranch,
		HeadRepoOwner: "contributor", HeadRepoName: "widget",
		HTMLURL: "https://github.com/acme/widget/actions/runs/100",
	}})
	if err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored); err != nil {
		t.Fatalf("repeat approval: %v", err)
	}
	if calls := client.ForkApprovalCalls(); len(calls) != 1 {
		t.Fatalf("repeat approval calls = %#v, want the durable claim to suppress a second request", calls)
	}
}

func TestForkCIApprovalClaimsOnlyCurrentRunAttempt(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	stored := seedForkCITestPR(t, store, newForkCITestPR())
	client := newForkCITestMockClient(t, stored)
	client.AddWorkflowRuns(stored.Owner, stored.Repo, stored.HeadSHA, []WorkflowRun{{
		ID: 100, RunAttempt: 2, WorkflowID: 9, Name: "CI", Event: workflowEventPullRequest,
		Status: workflowStatusCompleted, Conclusion: workflowConclusionActionRequired,
		HeadSHA: stored.HeadSHA, HeadBranch: stored.HeadBranch,
		HeadRepoOwner: "contributor", HeadRepoName: "widget",
		HTMLURL: "https://github.com/acme/widget/actions/runs/100",
	}})
	svc, _ := newForkCITestService(t, store)
	resolved := &resolvedServiceClient{Client: client, CacheScope: "scope"}

	if err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored); err != nil {
		t.Fatalf("approve fork CI runs: %v", err)
	}
	if calls := client.ForkApprovalCalls(); len(calls) != 1 || calls[0].RunID != 100 {
		t.Fatalf("approval calls = %#v, want one call for run 100", calls)
	}
	current, err := store.HasForkCIApprovalClaim(ctx, stored.WorkspaceID, stored.Owner, stored.Repo, 100, 2)
	if err != nil || !current {
		t.Fatalf("current attempt claim = %v, err = %v, want true", current, err)
	}
	stale, err := store.HasForkCIApprovalClaim(ctx, stored.WorkspaceID, stored.Owner, stored.Repo, 100, 1)
	if err != nil || stale {
		t.Fatalf("stale attempt claim = %v, err = %v, want false", stale, err)
	}
}

func TestForkCIApprovalRejectsAmbiguousUnassociatedRun(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	stored := seedForkCITestPR(t, store, newForkCITestPR())
	client := newForkCITestMockClient(t, stored)
	client.AddPR(&PR{
		Number: 8, State: "open", HeadSHA: "head-1", HeadBranch: "feature",
		RepoOwner: "acme", RepoName: "widget", HeadRepoOwner: "contributor", HeadRepoName: "widget",
	})
	svc, _ := newForkCITestService(t, store)
	resolved := &resolvedServiceClient{Client: client, CacheScope: "scope"}

	err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored)
	if !errors.Is(err, ErrForkCIApprovalIneligible) {
		t.Fatalf("ambiguous approval error = %v, want ErrForkCIApprovalIneligible", err)
	}
	if calls := client.ForkApprovalCalls(); len(calls) != 0 {
		t.Fatalf("approval calls = %#v, want no provider write", calls)
	}
}

func TestForkCIApprovalKeepsFailedClaim(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	stored := seedForkCITestPR(t, store, newForkCITestPR())
	client := newForkCITestMockClient(t, stored)
	client.SetForkWorkflowApprovalError(100, "Actions permission denied")
	svc, _ := newForkCITestService(t, store)
	resolved := &resolvedServiceClient{Client: client, CacheScope: "scope"}

	err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored)
	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("approval error = %v, want provider denial", err)
	}
	if calls := client.ForkApprovalCalls(); len(calls) != 1 {
		t.Fatalf("approval calls = %#v, want one failed request", calls)
	}
	if err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored); err != nil {
		t.Fatalf("repeat failed approval: %v", err)
	}
	if calls := client.ForkApprovalCalls(); len(calls) != 1 {
		t.Fatalf("repeat failed approval calls = %#v, want the failed claim retained", calls)
	}
}

func TestForkCIApprovalOptionsFollowTaskWorkflow(t *testing.T) {
	svc := &Service{}
	svc.SetTaskIssueStore(forkCITestTaskStore{task: &taskmodels.Task{ID: "task-1", WorkflowID: "workflow-1"}})
	svc.SetWorkflowPolicyReader(forkCITestPolicyReader{workflow: &taskmodels.Workflow{
		ID: "workflow-1", Name: "PR Review", AutoApproveForkCI: true,
	}})

	got := svc.forkCIApprovalOptions(context.Background(), "task-1")
	if got == nil || !got.Enabled || got.WorkflowName != "PR Review" {
		t.Fatalf("fork CI policy = %#v, want enabled PR Review", got)
	}
}

type blockingForkRunClient struct {
	*MockClient
	entered chan struct{}
	release chan struct{}
}

func (c *blockingForkRunClient) GetWorkflowRun(
	ctx context.Context, owner, repo string, runID int64,
) (*WorkflowRun, error) {
	close(c.entered)
	<-c.release
	return c.MockClient.GetWorkflowRun(ctx, owner, repo, runID)
}

type wrongNumberForkHeadLister struct {
	*MockClient
}

func (c *wrongNumberForkHeadLister) ListPRsByHeadAllStates(
	context.Context, string, string, string, string, string,
) ([]*PR, bool, error) {
	return []*PR{{
		Number: 8, State: "open", HeadSHA: "head-1", HeadBranch: "feature",
		HeadRepoOwner: "contributor", HeadRepoName: "widget",
	}}, true, nil
}

func TestForkCIApprovalRejectsClosedSiblingForUnassociatedRun(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	stored := seedForkCITestPR(t, store, newForkCITestPR())
	client := newForkCITestMockClient(t, stored)
	client.AddPR(&PR{
		Number: 8, State: "closed", HeadSHA: stored.HeadSHA, HeadBranch: stored.HeadBranch,
		RepoOwner: stored.Owner, RepoName: stored.Repo,
		HeadRepoOwner: "contributor", HeadRepoName: "widget",
	})
	svc, _ := newForkCITestService(t, store)
	resolved := &resolvedServiceClient{Client: client, CacheScope: "scope"}

	err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored)
	if !errors.Is(err, ErrForkCIApprovalIneligible) {
		t.Fatalf("closed sibling error = %v, want ErrForkCIApprovalIneligible", err)
	}
	if calls := client.ForkApprovalCalls(); len(calls) != 0 {
		t.Fatalf("approval calls = %#v, want none", calls)
	}
}

func TestForkCIApprovalRejectsSoleUnassociatedMatchWithWrongNumber(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	stored := seedForkCITestPR(t, store, newForkCITestPR())
	base := newForkCITestMockClient(t, stored)
	client := &wrongNumberForkHeadLister{MockClient: base}
	svc, _ := newForkCITestService(t, store)
	resolved := &resolvedServiceClient{Client: client, CacheScope: "scope"}

	err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored)
	if !errors.Is(err, ErrForkCIApprovalIneligible) {
		t.Fatalf("wrong-number error = %v, want ErrForkCIApprovalIneligible", err)
	}
	if calls := base.ForkApprovalCalls(); len(calls) != 0 {
		t.Fatalf("approval calls = %#v, want none", calls)
	}
}

func TestForkCIApprovalRevalidatesAfterBlockedProviderRead(t *testing.T) {
	for _, testCase := range []struct {
		name   string
		mutate func(*Store, *forkCITestPolicyReader, *TaskPR) error
	}{
		{
			name: "disable workflow",
			mutate: func(_ *Store, reader *forkCITestPolicyReader, _ *TaskPR) error {
				reader.workflow.AutoApproveForkCI = false
				return nil
			},
		},
		{
			name: "unlink PR",
			mutate: func(store *Store, _ *forkCITestPolicyReader, pr *TaskPR) error {
				_, _, err := store.DetachTaskPR(context.Background(), pr.ID)
				return err
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			ctx := context.Background()
			store := newTestStore(t)
			stored := seedForkCITestPR(t, store, newForkCITestPR())
			client := newForkCITestMockClient(t, stored)
			blocking := &blockingForkRunClient{MockClient: client, entered: make(chan struct{}), release: make(chan struct{})}
			svc, reader := newForkCITestService(t, store)
			resolved := &resolvedServiceClient{Client: blocking, CacheScope: "scope"}
			done := make(chan error, 1)
			go func() {
				done <- svc.approveForkCIRunsForPR(ctx, resolved, blocking, stored)
			}()
			<-blocking.entered
			if err := testCase.mutate(store, reader, stored); err != nil {
				t.Fatalf("mutate: %v", err)
			}
			close(blocking.release)
			if err := <-done; err != nil && !errors.Is(err, errForkCIApprovalNotAuthorized) {
				t.Fatalf("approval error = %v", err)
			}
			if calls := client.ForkApprovalCalls(); len(calls) != 0 {
				t.Fatalf("approval calls = %#v, want none after revalidation", calls)
			}
		})
	}
}

func TestForkCIApprovalBoundaryRejectsHostChange(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	stored := seedForkCITestPR(t, store, newForkCITestPR())
	client := newForkCITestMockClient(t, stored)
	svc, _ := newForkCITestService(t, store)
	resolved := &resolvedServiceClient{
		Client: client, CacheScope: "scope",
		Principal: AuthPrincipal{GitHubHost: "github.enterprise.test"},
	}
	fenced := withGitHubOperationFence(ctx, svc, stored.WorkspaceID, resolved)

	err := svc.revalidateForkCIApproval(fenced, stored, stored.HeadSHA)
	if !errors.Is(err, ErrForkCIApprovalDeferred) {
		t.Fatalf("host-change error = %v, want ErrForkCIApprovalDeferred", err)
	}
}

func TestForkCIApprovalApproachesRequirePublicHostAndWorkspaceScope(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	stored := seedForkCITestPR(t, store, newForkCITestPR())
	svc, _ := newForkCITestService(t, store)

	enterprise := *stored
	enterprise.GitHubHost = "github.enterprise.test"
	if _, _, _, err := svc.forkCIApprover(ctx, &enterprise); !errors.Is(err, errForkCIApprovalHostUnsupported) {
		t.Fatalf("enterprise host error = %v, want errForkCIApprovalHostUnsupported", err)
	}

	settings := &WorkspaceSettings{
		WorkspaceID: stored.WorkspaceID, RepoScopeMode: RepoScopeModeSelected,
	}
	if err := store.UpsertWorkspaceSettings(ctx, settings); err != nil {
		t.Fatalf("upsert settings: %v", err)
	}
	if _, _, _, err := svc.forkCIApprover(ctx, stored); !errors.Is(err, ErrRepoOutsideWorkspaceScope) {
		t.Fatalf("scope error = %v, want ErrRepoOutsideWorkspaceScope", err)
	}
}

func TestForkCIApprovalReleasesDeferredClaim(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	stored := seedForkCITestPR(t, store, newForkCITestPR())
	client := newForkCITestMockClient(t, stored)
	svc, _ := newForkCITestService(t, store)
	resolved := &resolvedServiceClient{Client: client, CacheScope: "scope"}

	client.SetForkWorkflowApprovalFailure(100, fmt.Errorf("%w: local admission", ErrForkCIApprovalDeferred))
	if err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored); !errors.Is(err, ErrForkCIApprovalDeferred) {
		t.Fatalf("deferred error = %v", err)
	}
	client.ClearForkWorkflowApprovalFailure(100)
	if err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored); err != nil {
		t.Fatalf("retry after deferred claim: %v", err)
	}
	if calls := client.ForkApprovalCalls(); len(calls) != 2 {
		t.Fatalf("deferred retry calls = %#v, want two", calls)
	}
}

func TestForkCIApprovalKeepsUncertainClaim(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	stored := seedForkCITestPR(t, store, newForkCITestPR())
	client := newForkCITestMockClient(t, stored)
	svc, _ := newForkCITestService(t, store)
	resolved := &resolvedServiceClient{Client: client, CacheScope: "scope"}

	client.SetForkWorkflowApprovalFailure(100, errors.New("provider rejected"))
	if err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored); err == nil {
		t.Fatal("expected uncertain provider failure")
	}
	if err := svc.approveForkCIRunsForPR(ctx, resolved, client, stored); err != nil {
		t.Fatalf("repeat uncertain approval: %v", err)
	}
	if calls := client.ForkApprovalCalls(); len(calls) != 1 {
		t.Fatalf("uncertain claim calls = %#v, want one", calls)
	}
}

func TestForkCIApprovalMixedReasonPRAndIndependentLinkedPRs(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	first := newForkCITestPR()
	first.WorkflowAttention.State = WorkflowAttentionActionRequired
	first.WorkflowAttention.Runs = append(first.WorkflowAttention.Runs, WorkflowAttentionRun{
		RunID: 99, RunAttempt: 1, Name: "Other", Reason: workflowAttentionActionRequiredReason,
	})
	storedFirst := seedForkCITestPR(t, store, first)
	if !HasForkCIApprovalHold(storedFirst) {
		t.Fatal("mixed-reason PR must still expose an approval hold")
	}

	client := newForkCITestMockClient(t, storedFirst)
	second := newForkCITestPR()
	second.PRNumber = 8
	second.PRURL = "https://github.com/acme/widget/pull/8"
	second.HeadSHA = "head-2"
	second.HeadBranch = "feature-2"
	second.WorkflowAttention = &WorkflowAttention{
		State: WorkflowAttentionApprovalRequired, HeadSHA: "head-2", ObservedAt: time.Now().UTC(),
		Runs: []WorkflowAttentionRun{{RunID: 200, RunAttempt: 1, Name: "CI 2", Reason: workflowAttentionApprovalRequiredReason}},
	}
	storedSecond := seedForkCITestPR(t, store, second)
	client.AddPR(&PR{
		Number: 8, State: "open", HeadSHA: "head-2", HeadBranch: "feature-2",
		RepoOwner: "acme", RepoName: "widget", HeadRepoOwner: "contributor", HeadRepoName: "widget",
	})
	client.AddWorkflowRuns("acme", "widget", "head-2", []WorkflowRun{{
		ID: 200, RunAttempt: 1, WorkflowID: 9, Name: "CI 2", Event: workflowEventPullRequest,
		Status: workflowStatusCompleted, Conclusion: workflowConclusionActionRequired,
		HeadSHA: "head-2", HeadBranch: "feature-2",
		HeadRepoOwner: "contributor", HeadRepoName: "widget",
	}})

	svc, _ := newForkCITestService(t, store)
	resolved := &resolvedServiceClient{Client: client, CacheScope: "scope"}
	if err := svc.approveForkCIRunsForPR(ctx, resolved, client, storedFirst); err != nil {
		t.Fatalf("approve first: %v", err)
	}
	if err := svc.approveForkCIRunsForPR(ctx, resolved, client, storedSecond); err != nil {
		t.Fatalf("approve second: %v", err)
	}
	calls := client.ForkApprovalCalls()
	if len(calls) != 2 || calls[0].RunID != 100 || calls[1].RunID != 200 {
		t.Fatalf("approval calls = %#v, want both linked PRs", calls)
	}
}

func TestForkCIApprovalRequiresActionsWriteForAppInstallations(t *testing.T) {
	resolved := &resolvedServiceClient{
		Principal:    AuthPrincipal{Kind: AuthPrincipalApp},
		Capabilities: map[GitHubAppCapability]bool{CapabilityActionsRead: true},
	}
	err := requireGitHubCapability(resolved, CapabilityActionsWrite)
	if !errors.Is(err, ErrGitHubCapabilityDenied) {
		t.Fatalf("app capability error = %v, want ErrGitHubCapabilityDenied", err)
	}
}

func TestForkCIApprovalFeedbackTracksLatestFailedRunPerPR(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	svc := &Service{store: store, logger: testLogger(t)}
	pr := newForkCITestPR()
	first := WorkflowAttentionRun{
		RunID: 100, RunAttempt: 1, Name: "CI", Reason: workflowAttentionApprovalRequiredReason,
	}
	second := WorkflowAttentionRun{
		RunID: 101, RunAttempt: 1, Name: "Lint", Reason: workflowAttentionApprovalRequiredReason,
	}
	if err := svc.RecordTaskCIForkCIApprovalError(ctx, TaskCIForkCIApprovalError{
		TaskID: pr.TaskID, RepositoryID: pr.RepositoryID, PRNumber: pr.PRNumber,
		RunID: first.RunID, RunAttempt: first.RunAttempt, HeadSHA: pr.HeadSHA,
		Code: ForkCIApprovalErrorRejected,
	}); err != nil {
		t.Fatalf("record first failure: %v", err)
	}
	_ = svc.recordForkCIApprovalFailure(ctx, pr, ForkCIApprovalErrorRejected, second, errors.New("rejected"))
	state, err := store.GetTaskCIPRState(ctx, pr.TaskID, pr.RepositoryID, pr.PRNumber)
	if err != nil || state == nil {
		t.Fatalf("load CI state: state=%v err=%v", state, err)
	}
	if state.ForkCIApprovalRunID != second.RunID || state.ForkCIApprovalRunAttempt != second.RunAttempt {
		t.Fatalf("feedback run = %d/%d, want %d/%d",
			state.ForkCIApprovalRunID, state.ForkCIApprovalRunAttempt, second.RunID, second.RunAttempt)
	}
}
