package github

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSubscribedPRCheckReadDue(t *testing.T) {
	base := time.Date(2030, 12, 30, 12, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name       string
		head       string
		settlement *CheckSettlement
		now        time.Time
		want       bool
	}{
		{name: "missing settlement", head: "head-a", now: base, want: true},
		{name: "settlement for old head", head: "head-b", settlement: &CheckSettlement{HeadSHA: "head-a", ObservedAt: base}, now: base, want: true},
		{name: "running before two minutes", head: "head-a", settlement: &CheckSettlement{HeadSHA: "head-a", Running: 1, ObservedAt: base}, now: base.Add(2*time.Minute - time.Second)},
		{name: "running at two minutes", head: "head-a", settlement: &CheckSettlement{HeadSHA: "head-a", Running: 1, ObservedAt: base}, now: base.Add(2 * time.Minute), want: true},
		{name: "undecided work every tick", head: "head-a", settlement: &CheckSettlement{HeadSHA: "head-a", Unfinished: 1, ObservedAt: base, UnchangedSince: base}, now: base.Add(time.Minute), want: true},
		{name: "undecided quiet for three minutes still reads each tick", head: "head-a", settlement: &CheckSettlement{HeadSHA: "head-a", Unfinished: 1, ObservedAt: base, UnchangedSince: base.Add(-3 * time.Minute)}, now: base.Add(time.Minute), want: true},
		{name: "undecided ten minute window waits five minutes", head: "head-a", settlement: &CheckSettlement{HeadSHA: "head-a", Unfinished: 1, ObservedAt: base, UnchangedSince: base.Add(-10 * time.Minute)}, now: base.Add(4*time.Minute + 59*time.Second)},
		{name: "undecided ten minute window is due after five minutes", head: "head-a", settlement: &CheckSettlement{HeadSHA: "head-a", Unfinished: 1, ObservedAt: base, UnchangedSince: base.Add(-10 * time.Minute)}, now: base.Add(5 * time.Minute), want: true},
		{name: "empty set before ten minute window reads each tick", head: "head-a", settlement: &CheckSettlement{HeadSHA: "head-a", ObservedAt: base, UnchangedSince: base.Add(-3 * time.Minute)}, now: base.Add(time.Minute), want: true},
		{name: "empty set ten minute window waits five minutes", head: "head-a", settlement: &CheckSettlement{HeadSHA: "head-a", ObservedAt: base, UnchangedSince: base.Add(-10 * time.Minute)}, now: base.Add(4*time.Minute + 59*time.Second)},
		{name: "empty set ten minute window is due after five minutes", head: "head-a", settlement: &CheckSettlement{HeadSHA: "head-a", ObservedAt: base, UnchangedSince: base.Add(-10 * time.Minute)}, now: base.Add(5 * time.Minute), want: true},
		{name: "decided before five minutes", head: "head-a", settlement: &CheckSettlement{HeadSHA: "head-a", Finished: 1, Passed: 1, ObservedAt: base, UnchangedSince: base.Add(-time.Minute)}, now: base.Add(4*time.Minute + 59*time.Second)},
		{name: "decided at five minutes", head: "head-a", settlement: &CheckSettlement{HeadSHA: "head-a", Finished: 1, Passed: 1, ObservedAt: base, UnchangedSince: base.Add(-time.Minute)}, now: base.Add(5 * time.Minute), want: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, subscribedPRCheckReadDue(test.now, test.head, test.settlement))
		})
	}
}

func TestSubscribedPRCheckPassPreservesSettlementAcrossBatchedDisplay(t *testing.T) {
	service, tasks := newInboxTestService(t)
	row := seedInboxRefreshPR(t, service, tasks, "display-only", 42)
	client := &clockedGraphQLMockClient{graphQLMockClient: &graphQLMockClient{MockClient: NewMockClient()}}
	client.AddPR(&PR{Number: 42, State: prStateOpen, HeadSHA: row.HeadSHA, HeadBranch: row.HeadBranch,
		RepoOwner: row.Owner, RepoName: row.Repo})
	client.ReplaceCheckRuns(row.Owner, row.Repo, row.HeadSHA, []CheckRun{{
		Name: "Full CI Gate", Source: checkSourceStatusContext, Status: checkStatusInProgress,
		Output: "Add the run-full-ci label after review.",
	}})
	service.client = client
	configureTestWorkspaceAuth(t, service, client, row.WorkspaceID)
	base := time.Date(2030, 12, 30, 12, 0, 0, 0, time.UTC)
	now := base
	service.SetClock(func() time.Time { return now })
	client.now = func() time.Time { return now }
	service.SetSubscribedPRProvider(subscribedPRTargetsFunc(func(context.Context) ([]SubscribedPRTarget, error) {
		return []SubscribedPRTarget{{WorkspaceID: row.WorkspaceID, TaskID: row.TaskID, GitHubHost: row.GitHubHost,
			Owner: row.Owner, Repo: row.Repo, PRNumber: row.PRNumber, Events: []string{"checks_finished"}}}, nil
	}))
	client.prResponses = []string{replayBatchResponse(row.HeadSHA, "PENDING", map[string]int{"PENDING": 1})}
	service.syncInboxUnwatchedTargets(context.Background(), nil)
	stored, err := service.store.GetTaskPR(context.Background(), row.TaskID)
	require.NoError(t, err)
	require.NotNil(t, stored.CheckSummary)
	require.NotNil(t, stored.CheckSummary.Display, "the batched read stores rollup display evidence")
	require.Nil(t, stored.CheckSummary.Settlement, "the batched read does not store selected check evidence")
	poller := NewPoller(service, nil, testLogger(t))
	poller.clock = func() time.Time { return now }
	require.NoError(t, poller.runSubscribedPRCheckPass(context.Background()))
	stored, err = service.store.GetTaskPR(context.Background(), row.TaskID)
	require.NoError(t, err)
	require.NotNil(t, stored.CheckSummary.Settlement)
	require.Equal(t, base, stored.CheckSummary.Settlement.UnchangedSince)
	require.Equal(t, base, stored.CheckSummary.Settlement.ObservedAt)

	now = base.Add(time.Minute)
	require.NoError(t, poller.runSubscribedPRCheckPass(context.Background()))
	stored, err = service.store.GetTaskPR(context.Background(), row.TaskID)
	require.NoError(t, err)
	require.NotNil(t, stored.CheckSummary.Settlement)
	require.Equal(t, base, stored.CheckSummary.Settlement.UnchangedSince)
	require.Equal(t, now, stored.CheckSummary.Settlement.ObservedAt)
	require.Equal(t, 2, client.statusCalls)
}

type clockedGraphQLMockClient struct {
	*graphQLMockClient
	now func() time.Time
}

func (c *clockedGraphQLMockClient) GetPRStatus(ctx context.Context, owner, repo string, number int) (*PRStatus, error) {
	status, err := c.graphQLMockClient.GetPRStatus(ctx, owner, repo, number)
	if err != nil || status == nil || status.PR == nil || c.now == nil {
		return status, err
	}
	at := c.now().UTC()
	status.ObservedAt = at
	status.PR.ObservedAt = at
	if status.CheckSummary != nil && status.CheckSummary.Settlement != nil {
		status.CheckSummary.Settlement.ObservedAt = at
		status.CheckSummary.Settlement.UnchangedSince = at
	}
	return status, nil
}

func TestSubscribedPRCheckPassUsesSelectedReadWithBatchedClient(t *testing.T) {
	for _, test := range []struct {
		name   string
		events []string
		source string
		want   int
	}{
		{name: "URL-only checks subscription", events: []string{"checks_finished"}, source: TaskPRSourceURLLink, want: 1},
		{name: "watched checks subscription", events: []string{"checks_finished"}, source: TaskPRSourceWatch, want: 1},
		{name: "feedback only subscription", events: []string{"new_feedback"}, source: TaskPRSourceURLLink, want: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			service, tasks := newInboxTestService(t)
			row := seedInboxRefreshPR(t, service, tasks, "selected-check", 42)
			row.Source = test.source
			require.NoError(t, service.store.UpdateTaskPR(context.Background(), row))
			client := &graphQLMockClient{MockClient: NewMockClient()}
			client.AddPR(&PR{Number: 42, State: prStateOpen, HeadSHA: row.HeadSHA, HeadBranch: row.HeadBranch,
				RepoOwner: row.Owner, RepoName: row.Repo})
			service.client = client
			configureTestWorkspaceAuth(t, service, client, row.WorkspaceID)
			service.SetClock(func() time.Time { return time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC) })
			service.SetSubscribedPRProvider(subscribedPRTargetsFunc(func(context.Context) ([]SubscribedPRTarget, error) {
				return []SubscribedPRTarget{{WorkspaceID: row.WorkspaceID, TaskID: row.TaskID,
					GitHubHost: row.GitHubHost, Owner: row.Owner, Repo: row.Repo, PRNumber: row.PRNumber,
					Events: test.events}}, nil
			}))
			require.NoError(t, NewPoller(service, nil, testLogger(t)).runSubscribedPRCheckPass(context.Background()))
			require.Equal(t, test.want, client.statusCalls)
		})
	}
}

func TestSubscribedPRCheckPassCallCountsForDueStates(t *testing.T) {
	service, tasks := newInboxTestService(t)
	client := &graphQLMockClient{MockClient: NewMockClient()}
	service.client = client
	configureTestWorkspaceAuth(t, service, client, "workspace")
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	service.SetClock(func() time.Time { return now })
	settlements := []struct {
		number     int
		settlement *CheckSettlement
	}{
		{number: 1, settlement: &CheckSettlement{HeadSHA: "head", SetDigest: "running-recent", Running: 1,
			ObservedAt: now.Add(-time.Minute), UnchangedSince: now.Add(-time.Minute)}},
		{number: 2, settlement: &CheckSettlement{HeadSHA: "head", SetDigest: "running-due", Running: 1,
			ObservedAt: now.Add(-2 * time.Minute), UnchangedSince: now.Add(-2 * time.Minute)}},
		{number: 3, settlement: &CheckSettlement{HeadSHA: "head", SetDigest: "undecided", Unfinished: 1,
			ObservedAt: now, UnchangedSince: now}},
		{number: 4, settlement: &CheckSettlement{HeadSHA: "head", SetDigest: "decided", Finished: 1, Passed: 1,
			ObservedAt: now.Add(-4 * time.Minute), UnchangedSince: now.Add(-5 * time.Minute)}},
		{number: 5, settlement: &CheckSettlement{HeadSHA: "old-head", SetDigest: "old-head", Finished: 1, Passed: 1,
			ObservedAt: now.Add(-time.Minute), UnchangedSince: now.Add(-time.Minute)}},
	}
	var targets []SubscribedPRTarget
	for _, item := range settlements {
		row := seedInboxRefreshPR(t, service, tasks, fmt.Sprintf("state-%02d", item.number), item.number)
		row.CheckSummary = &CheckSummary{HeadSHA: row.HeadSHA, Settlement: item.settlement}
		require.NoError(t, service.store.UpdateTaskPR(context.Background(), row))
		client.AddPR(&PR{Number: item.number, State: prStateOpen, HeadSHA: row.HeadSHA, HeadBranch: row.HeadBranch,
			RepoOwner: row.Owner, RepoName: row.Repo})
		targets = append(targets, SubscribedPRTarget{WorkspaceID: row.WorkspaceID, TaskID: row.TaskID,
			GitHubHost: row.GitHubHost, Owner: row.Owner, Repo: row.Repo, PRNumber: row.PRNumber,
			Events: []string{"checks_finished"}})
	}
	service.SetSubscribedPRProvider(subscribedPRTargetsFunc(func(context.Context) ([]SubscribedPRTarget, error) {
		return targets, nil
	}))
	poller := NewPoller(service, nil, testLogger(t))
	poller.clock = func() time.Time { return now }
	require.NoError(t, poller.runSubscribedPRCheckPass(context.Background()))
	require.Equal(t, 3, client.statusCalls, "read running-due, undecided, and new-head targets only")
}

func TestSubscribedPRCheckPassWithoutSubscriptionMakesNoStatusCall(t *testing.T) {
	service, tasks := newInboxTestService(t)
	row := seedInboxRefreshPR(t, service, tasks, "unsubscribed", 42)
	client := &graphQLMockClient{MockClient: NewMockClient()}
	client.AddPR(&PR{Number: 42, State: prStateOpen, HeadSHA: row.HeadSHA, HeadBranch: row.HeadBranch,
		RepoOwner: row.Owner, RepoName: row.Repo})
	service.client = client
	configureTestWorkspaceAuth(t, service, client, row.WorkspaceID)
	poller := NewPoller(service, nil, testLogger(t))
	require.NoError(t, poller.runSubscribedPRCheckPass(context.Background()))
	require.Zero(t, client.statusCalls)
}

func TestCheckPRWatchesRunsSubscribedPassWithoutWatches(t *testing.T) {
	service, tasks := newInboxTestService(t)
	row := seedInboxRefreshPR(t, service, tasks, "no-watch", 42)
	client := &graphQLMockClient{MockClient: NewMockClient()}
	client.AddPR(&PR{Number: 42, State: prStateOpen, HeadSHA: row.HeadSHA, HeadBranch: row.HeadBranch,
		RepoOwner: row.Owner, RepoName: row.Repo})
	service.client = client
	configureTestWorkspaceAuth(t, service, client, row.WorkspaceID)
	client.prResponses = []string{`{"data":{"repo0":{"pr0":{
		"state":"OPEN","title":"No watch","url":"https://github.com/acme/app/pull/42",
		"headRefName":"feature","baseRefName":"main","headRefOid":"head",
		"author":{"login":"alice"},"createdAt":"2026-01-01T00:00:00Z",
		"updatedAt":"2026-01-02T00:00:00Z","reviews":{"nodes":[]},
		"reviewRequests":{"totalCount":0},"commits":{"nodes":[]}
	}}}}`}
	service.SetSubscribedPRProvider(subscribedPRTargetsFunc(func(context.Context) ([]SubscribedPRTarget, error) {
		return []SubscribedPRTarget{{WorkspaceID: row.WorkspaceID, TaskID: row.TaskID,
			GitHubHost: row.GitHubHost, Owner: row.Owner, Repo: row.Repo, PRNumber: row.PRNumber,
			Events: []string{"checks_finished"}}}, nil
	}))
	NewPoller(service, nil, testLogger(t)).checkPRWatches(context.Background())
	require.Equal(t, 1, client.statusCalls, "the no-watch early return must still run selected checks")
	require.Len(t, client.prQueries, 1, "the inbox pass should exercise the batched client path first")
}

func TestSubscribedPRCheckPassReadsOnceForSharedProviderTarget(t *testing.T) {
	service, tasks := newInboxTestService(t)
	first := seedInboxRefreshPR(t, service, tasks, "shared-a", 42)
	second := seedInboxRefreshPR(t, service, tasks, "shared-b", 42)
	client := &graphQLMockClient{MockClient: NewMockClient()}
	client.AddPR(&PR{Number: 42, State: prStateOpen, HeadSHA: first.HeadSHA, HeadBranch: first.HeadBranch,
		RepoOwner: first.Owner, RepoName: first.Repo})
	service.client = client
	configureTestWorkspaceAuth(t, service, client, first.WorkspaceID)
	service.SetSubscribedPRProvider(subscribedPRTargetsFunc(func(context.Context) ([]SubscribedPRTarget, error) {
		return []SubscribedPRTarget{
			{WorkspaceID: first.WorkspaceID, TaskID: first.TaskID, GitHubHost: first.GitHubHost,
				Owner: first.Owner, Repo: first.Repo, PRNumber: first.PRNumber, Events: []string{"checks_finished"}},
			{WorkspaceID: second.WorkspaceID, TaskID: second.TaskID, GitHubHost: second.GitHubHost,
				Owner: second.Owner, Repo: second.Repo, PRNumber: second.PRNumber, Events: []string{"checks_finished"}},
		}, nil
	}))
	require.NoError(t, NewPoller(service, nil, testLogger(t)).runSubscribedPRCheckPass(context.Background()))
	require.Equal(t, 1, client.statusCalls)
	for _, taskID := range []string{first.TaskID, second.TaskID} {
		row, err := service.store.GetTaskPR(context.Background(), taskID)
		require.NoError(t, err)
		require.NotNil(t, row.CheckSummary.Settlement)
	}
}

func TestSubscribedPRCheckPassCapsOldestTargetsAtTen(t *testing.T) {
	service, tasks := newInboxTestService(t)
	client := &graphQLMockClient{MockClient: NewMockClient()}
	service.client = client
	configureTestWorkspaceAuth(t, service, client, "workspace")
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	service.SetClock(func() time.Time { return now })
	targets := make([]SubscribedPRTarget, 0, 12)
	for number := 1; number <= 12; number++ {
		row := seedInboxRefreshPR(t, service, tasks, fmt.Sprintf("selected-%02d", number), number)
		observedAt := now.Add(-time.Duration(number) * time.Minute)
		row.CheckSummary = &CheckSummary{HeadSHA: row.HeadSHA, Settlement: &CheckSettlement{
			HeadSHA: row.HeadSHA, SetDigest: fmt.Sprintf("set-%02d", number), Finished: 1, Passed: 1,
			ObservedAt: observedAt, UnchangedSince: observedAt,
		}}
		require.NoError(t, service.store.UpdateTaskPR(context.Background(), row))
		client.AddPR(&PR{Number: number, State: prStateOpen, HeadSHA: row.HeadSHA, HeadBranch: row.HeadBranch,
			RepoOwner: row.Owner, RepoName: row.Repo})
		targets = append(targets, SubscribedPRTarget{WorkspaceID: row.WorkspaceID, TaskID: row.TaskID,
			GitHubHost: row.GitHubHost, Owner: row.Owner, Repo: row.Repo, PRNumber: number,
			Events: []string{"checks_finished"}})
	}
	service.SetSubscribedPRProvider(subscribedPRTargetsFunc(func(context.Context) ([]SubscribedPRTarget, error) {
		return targets, nil
	}))
	poller := NewPoller(service, nil, testLogger(t))
	poller.clock = func() time.Time { return now }
	require.NoError(t, poller.runSubscribedPRCheckPass(context.Background()))
	require.Equal(t, 10, client.statusCalls)
	for _, target := range targets[2:] {
		row, err := service.store.GetTaskPR(context.Background(), target.TaskID)
		require.NoError(t, err)
		require.True(t, row.CheckSummary.Settlement.ObservedAt.After(now.Add(-time.Duration(target.PRNumber)*time.Minute)),
			"oldest due settlement should be refreshed first")
	}
}

func TestSubscribedPRCheckUnreadableTargetsDoNotStarveOthers(t *testing.T) {
	service, tasks := newInboxTestService(t)
	poller := NewPoller(service, nil, testLogger(t))
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	poller.clock = func() time.Time { return now }
	var targets []SubscribedPRTarget
	rowsByTask := map[string][]*TaskPR{}
	for number := 1; number <= subscribedPRChecksPerTick+1; number++ {
		row := seedInboxRefreshPR(t, service, tasks, fmt.Sprintf("selected-%02d", number), number)
		if number > subscribedPRChecksPerTick {
			observedAt := now.Add(-time.Hour)
			row.CheckSummary = &CheckSummary{HeadSHA: row.HeadSHA, Settlement: &CheckSettlement{
				HeadSHA: row.HeadSHA, SetDigest: "set", Running: 1, ObservedAt: observedAt, UnchangedSince: observedAt,
			}}
		}
		targets = append(targets, SubscribedPRTarget{WorkspaceID: row.WorkspaceID, TaskID: row.TaskID,
			GitHubHost: row.GitHubHost, Owner: row.Owner, Repo: row.Repo, PRNumber: number,
			Events: []string{"checks_finished"}})
		rowsByTask[row.TaskID] = []*TaskPR{row}
	}
	healthy := subscribedPRCheckKey(targets[subscribedPRChecksPerTick])

	first := oldestDueSubscribedPRCheckTargets(poller.subscribedPRCheckTargets(context.Background(), targets, rowsByTask))
	for _, target := range first {
		require.NotEqual(t, healthy, target.key)
		poller.recordSubscribedPRCheckAttempt(target.key) // the read fails and stores no observation
	}
	second := oldestDueSubscribedPRCheckTargets(poller.subscribedPRCheckTargets(context.Background(), targets, rowsByTask))
	require.Equal(t, healthy, second[0].key, "a target that was never attempted goes first")
}
