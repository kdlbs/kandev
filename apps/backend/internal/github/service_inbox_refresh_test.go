package github

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

type inboxRefreshClient struct {
	*MockClient
	calls int
	fetch func(context.Context, string, string, int) (*PRStatus, error)
}

type subscribedPRTargetsFunc func(context.Context) ([]SubscribedPRTarget, error)

func (f subscribedPRTargetsFunc) ListSubscribedPRTargets(ctx context.Context) ([]SubscribedPRTarget, error) {
	return f(ctx)
}

func (c *inboxRefreshClient) GetPRStatus(ctx context.Context, owner, repo string, number int) (*PRStatus, error) {
	c.calls++
	return c.fetch(ctx, owner, repo, number)
}

func installInboxRefreshClient(t *testing.T, s *Service, fetch func(context.Context, string, string, int) (*PRStatus, error)) *inboxRefreshClient {
	t.Helper()
	client := &inboxRefreshClient{MockClient: NewMockClient(), fetch: fetch}
	configureTestWorkspaceAuth(t, s, client, "workspace")
	return client
}

func seedInboxRefreshPR(t *testing.T, s *Service, tasks inboxTestTasks, task string, number int) *TaskPR {
	t.Helper()
	row := seedInboxTestPR(t, s, tasks, task, number)
	stored, err := s.store.GetTaskPRByID(context.Background(), row.ID)
	require.NoError(t, err)
	return stored
}

func inboxRefreshStatus(owner, repo string, number int) *PRStatus {
	return &PRStatus{PR: &PR{RepoOwner: owner, RepoName: repo, Number: number, State: prStateClosed, HeadSHA: "next-head", BaseBranch: "main"}, OutcomeFieldsPopulated: true}
}

func TestInboxAttentionMonitorWithoutWatchesPersistsCanonicalStatus(t *testing.T) {
	s, tasks := newInboxTestService(t)
	row := seedInboxRefreshPR(t, s, tasks, "url-only", 1)
	client := installInboxRefreshClient(t, s, func(_ context.Context, owner, repo string, number int) (*PRStatus, error) {
		return inboxRefreshStatus(owner, repo, number), nil
	})
	NewPoller(s, nil, testLogger(t)).checkPRWatches(context.Background())
	require.Equal(t, 1, client.calls)
	stored, err := s.store.GetTaskPRByID(context.Background(), row.ID)
	require.NoError(t, err)
	require.Equal(t, prStateClosed, stored.State)
	require.Equal(t, "next-head", stored.HeadSHA)
	require.NotNil(t, stored.LastSyncedAt)
	s.syncInboxUnwatchedTargets(context.Background(), nil)
	require.Equal(t, 1, client.calls, "terminal associations leave the monitor")
}

func TestUnwatchedSubscribedPRUsesFullStatus(t *testing.T) {
	s, tasks := newInboxTestService(t)
	var rows []*TaskPR
	for index := 1; index <= 60; index++ {
		rows = append(rows, seedInboxRefreshPR(t, s, tasks, fmt.Sprintf("subscribed-%02d", index), index))
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	target := rows[len(rows)-1]
	s.inboxHealthMu.Lock()
	s.inboxMonitorCursor = rows[19].ID
	s.inboxHealthMu.Unlock()
	s.SetSubscribedPRProvider(subscribedPRTargetsFunc(func(context.Context) ([]SubscribedPRTarget, error) {
		return []SubscribedPRTarget{{
			WorkspaceID: target.WorkspaceID, TaskID: target.TaskID, GitHubHost: target.GitHubHost,
			Owner: target.Owner, Repo: target.Repo, PRNumber: target.PRNumber,
		}}, nil
	}))

	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	client := installInboxRefreshClient(t, s, func(_ context.Context, owner, repo string, number int) (*PRStatus, error) {
		pr := &PR{Number: number, State: prStateOpen, HeadSHA: fmt.Sprintf("head-%d", number),
			RepoOwner: owner, RepoName: repo, ObservedAt: now}
		return newPRStatusWithCheckState(pr, nil, []CheckRun{{
			ID: int64(number), Name: "unit", Source: checkSourceCheckRun,
			Status: checkStatusCompleted, Conclusion: checkConclusionSuccess,
		}}, nil, nil, 0), nil
	})

	s.syncInboxUnwatchedTargets(context.Background(), nil)
	require.Equal(t, inboxMonitorBatchLimit, client.calls)
	stored, err := s.store.GetTaskPRByID(context.Background(), target.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.CheckSummary)
	require.NotNil(t, stored.CheckSummary.Settlement,
		"subscribed URL-only PR should take the full selected status path")
	require.Equal(t, fmt.Sprintf("head-%d", target.PRNumber), stored.HeadSHA)
}

func TestInboxAttentionMonitorDeduplicatesActiveWatchByScope(t *testing.T) {
	for _, tc := range []struct {
		name, workspace, host string
		calls                 int
	}{
		{"matching watch", "workspace", defaultGitHubHost, 0},
		{"different workspace", "other", defaultGitHubHost, 1},
		{"different host", "workspace", "https://github.example.com", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, tasks := newInboxTestService(t)
			seedInboxRefreshPR(t, s, tasks, "linked", 1)
			client := installInboxRefreshClient(t, s, func(_ context.Context, owner, repo string, number int) (*PRStatus, error) {
				return inboxRefreshStatus(owner, repo, number), nil
			})
			s.syncInboxUnwatchedTargets(context.Background(), []*PRWatch{{WorkspaceID: tc.workspace, GitHubHost: tc.host, Owner: "acme", Repo: "app", PRNumber: 1}})
			require.Equal(t, tc.calls, client.calls)
		})
	}
}

func TestInboxAttentionRefreshDeduplicatesProviderTargetAndUpdatesSiblings(t *testing.T) {
	s, tasks := newInboxTestService(t)
	a := seedInboxRefreshPR(t, s, tasks, "a", 1)
	b := seedInboxRefreshPR(t, s, tasks, "b", 1)
	client := installInboxRefreshClient(t, s, func(_ context.Context, owner, repo string, number int) (*PRStatus, error) {
		return inboxRefreshStatus(owner, repo, number), nil
	})
	require.NoError(t, s.refreshInboxAssociations(context.Background(), "workspace", []*TaskPR{a, b}))
	require.Equal(t, 1, client.calls)
	for _, row := range []*TaskPR{a, b} {
		stored, err := s.store.GetTaskPRByID(context.Background(), row.ID)
		require.NoError(t, err)
		require.Equal(t, prStateClosed, stored.State)
	}
}

func TestInboxAttentionRefreshConfirmsSelectedCheckActivity(t *testing.T) {
	ctx := t.Context()
	s, tasks := newInboxTestService(t)
	row := seedInboxRefreshPR(t, s, tasks, "url-mixed", 1)
	client := &graphQLMockClient{MockClient: NewMockClient()}
	configureTestWorkspaceAuth(t, s, client, "workspace")
	client.AddPR(&PR{Number: 1, State: prStateOpen, RepoOwner: row.Owner, RepoName: row.Repo, HeadSHA: row.HeadSHA, HeadBranch: row.HeadBranch, BaseBranch: row.BaseBranch})
	client.ReplaceCheckRuns(row.Owner, row.Repo, row.HeadSHA, []CheckRun{
		{Name: "lint", Status: checkStatusCompleted, Conclusion: checkConclusionFail},
		{Name: "test", Status: checkStatusInProgress},
	})
	failures := 1
	client.prResponses = []string{escalationBatchResponseWithCounts(t, &failures, 1, []escalationBatchPR{
		{Number: 1, Head: row.HeadSHA, Branch: row.HeadBranch, Title: row.PRTitle},
	})}
	require.NoError(t, s.refreshInboxAssociations(ctx, "workspace", []*TaskPR{row}))
	require.Equal(t, 1, client.statusCalls)
	stored := mustGetTaskPR(t, s.store, ctx, row.ID)
	require.True(t, stored.CheckSummary.Display.IsFailureWithActiveChecks())
	require.Equal(t, row.ChecksTotal, stored.ChecksTotal)
}

type inboxSlowConfirmationClient struct {
	*graphQLMockClient
}

func (c *inboxSlowConfirmationClient) GetPRStatus(ctx context.Context, _, _ string, _ int) (*PRStatus, error) {
	c.statusCalls++
	<-ctx.Done()
	return nil, ctx.Err()
}

// @covers AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.21
func TestInboxAttentionRefreshPersistsBatchAfterConfirmationTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, tasks := newInboxTestService(t)
		first := seedInboxRefreshPR(t, s, tasks, "slow-confirmation", 1)
		second := seedInboxRefreshPR(t, s, tasks, "other-pr", 2)
		failures := 1
		client := &inboxSlowConfirmationClient{graphQLMockClient: &graphQLMockClient{
			MockClient: NewMockClient(),
			prResponses: []string{escalationBatchResponseWithCounts(t, &failures, 1, []escalationBatchPR{
				{Number: 1, Head: first.HeadSHA, Branch: first.HeadBranch, Title: "Batch PR one"},
				{Number: 2, Head: second.HeadSHA, Branch: second.HeadBranch, Title: "Batch PR two"},
			})},
		}}
		configureTestWorkspaceAuth(t, s, client, "workspace")

		ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
		defer cancel()
		require.NoError(t, s.refreshInboxAssociations(ctx, "workspace", []*TaskPR{first, second}))
		require.Equal(t, 1, client.statusCalls)
		for i, row := range []*TaskPR{first, second} {
			stored := mustGetTaskPR(t, s.store, t.Context(), row.ID)
			require.Equal(t, []string{"Batch PR one", "Batch PR two"}[i], stored.PRTitle)
			require.Equal(t, checkDisplaySourceRollup, stored.CheckSummary.Display.Source)
			require.Equal(t, checkConclusionFail, stored.CheckSummary.Display.State)
			require.False(t, stored.CheckSummary.Display.HasActiveChecks)
		}
	})
}

func TestInboxAttentionRefreshFailedAttemptCannotStaleNewerObservation(t *testing.T) {
	s, tasks := newInboxTestService(t)
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	s.SetClock(func() time.Time { return now })
	row := seedInboxRefreshPR(t, s, tasks, "a", 1)
	attemptedAt := now.Add(time.Minute)
	now = attemptedAt
	installInboxRefreshClient(t, s, func(ctx context.Context, _, _ string, _ int) (*PRStatus, error) {
		newer, err := s.store.GetTaskPRByID(ctx, row.ID)
		require.NoError(t, err)
		for _, group := range []*InboxEvidenceGroup{newer.InboxEvidence.Reviews, newer.InboxEvidence.ReviewHistory, newer.InboxEvidence.ReviewPolicy, newer.InboxEvidence.Checks, newer.InboxEvidence.Threads, newer.InboxEvidence.Mergeability, newer.InboxEvidence.Queue, newer.InboxEvidence.AutoMerge} {
			group.Scope = inboxEvidenceScope(ctx)
		}
		newer.InboxEvidence.Reviews.ObservedAt = attemptedAt.Add(time.Minute)
		require.NoError(t, s.store.UpdateTaskPR(ctx, newer))
		now = attemptedAt.Add(2 * time.Minute)
		return nil, errors.New("failed old attempt")
	})
	require.Error(t, s.refreshInboxAssociations(context.Background(), "workspace", []*TaskPR{row}))
	stored, err := s.store.GetTaskPRByID(context.Background(), row.ID)
	require.NoError(t, err)
	require.False(t, stored.InboxEvidence.Reviews.Stale, "a later successful observation survives")
	require.True(t, stored.InboxEvidence.Checks.Stale, "facts preceding the failed attempt become stale")
}

func TestInboxAttentionRefreshHonorsRetirementBeforeAndDuringFetch(t *testing.T) {
	for _, duringFetch := range []bool{false, true} {
		name := "before admission"
		if duringFetch {
			name = "during fetch"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			s, tasks := newInboxTestService(t)
			row := seedInboxRefreshPR(t, s, tasks, "a", 1)
			watch := &PRWatch{WorkspaceID: "workspace", SessionID: "session", TaskID: row.TaskID, RepositoryID: row.RepositoryID, Owner: row.Owner, Repo: row.Repo, PRNumber: row.PRNumber, Branch: row.HeadBranch}
			require.NoError(t, s.store.CreatePRWatch(ctx, watch))
			retire := func() { _, err := s.store.RetirePRWatch(ctx, watch.ID, time.Now().UTC()); require.NoError(t, err) }
			if !duringFetch {
				retire()
			}
			client := installInboxRefreshClient(t, s, func(_ context.Context, owner, repo string, number int) (*PRStatus, error) {
				retire()
				return inboxRefreshStatus(owner, repo, number), nil
			})
			require.ErrorIs(t, s.refreshInboxAssociations(ctx, "workspace", []*TaskPR{row}), errInboxNoObservation)
			expectedCalls := 0
			if duringFetch {
				expectedCalls = 1
			}
			require.Equal(t, expectedCalls, client.calls)
			stored, err := s.store.GetTaskPRByID(ctx, row.ID)
			require.NoError(t, err)
			require.Equal(t, prStateOpen, stored.State)
			require.Equal(t, row.HeadSHA, stored.HeadSHA)
		})
	}
}

func TestInboxAttentionRefreshCollectsCachedWorkflowEvidence(t *testing.T) {
	s, tasks := newInboxTestService(t)
	row := seedInboxRefreshPR(t, s, tasks, "a", 1)
	client := &workflowAttentionCacheClient{MockClient: NewMockClient()}
	client.AddPR(&PR{Number: 1, State: prStateOpen, RepoOwner: row.Owner, RepoName: row.Repo, HeadSHA: row.HeadSHA, HeadBranch: row.HeadBranch, BaseBranch: row.BaseBranch})
	configureTestWorkspaceAuth(t, s, client, "workspace")
	for range 2 {
		require.NoError(t, s.refreshInboxAssociations(context.Background(), "workspace", []*TaskPR{row}))
	}
	stored, err := s.store.GetTaskPRByID(context.Background(), row.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.WorkflowAttention)
	require.Equal(t, WorkflowAttentionNone, stored.WorkflowAttention.State)
	require.Equal(t, int32(1), client.runCalls.Load(), "service cache owns repeated Actions reads")
}

func TestInboxAttentionRefreshWithoutObservationDoesNotClearFailure(t *testing.T) {
	s, _ := newInboxTestService(t)
	s.recordInboxSyncOutcome(t.Context(), "workspace", errors.New("provider unavailable"))
	err := s.refreshInboxAssociations(t.Context(), "workspace", nil)
	require.ErrorIs(t, err, errInboxNoObservation)
	s.recordInboxSyncOutcome(t.Context(), "workspace", err)
	fp, err := s.WorkspaceConnectionFingerprint(t.Context(), "workspace")
	require.NoError(t, err)
	require.Equal(t, "degraded", s.inboxHealthSnapshot("workspace", fp).State)
}

func TestInboxAttentionRefreshMockProviderRequestedReviewReachesProjection(t *testing.T) {
	s, tasks := newInboxTestService(t)
	row := seedInboxRefreshPR(t, s, tasks, "a", 1)
	client := NewMockClient()
	client.AddPR(&PR{IsDraftObserved: true, Number: row.PRNumber, State: prStateOpen, RepoOwner: row.Owner, RepoName: row.Repo, HeadSHA: row.HeadSHA, HeadBranch: row.HeadBranch, BaseBranch: row.BaseBranch, RequestedReviewers: []RequestedReviewer{{Login: "reviewer", Type: "User"}}})
	configureTestWorkspaceAuth(t, s, client, "workspace")
	require.NoError(t, s.refreshInboxAssociations(t.Context(), "workspace", []*TaskPR{row}))
	stored, err := s.store.GetTaskPRByID(t.Context(), row.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.InboxEvidence)
	require.NotNil(t, stored.InboxEvidence.Reviews)
	require.Equal(t, 1, *stored.InboxEvidence.Reviews.RequestedReviewCount)
	page, err := s.ListInboxAttention(t.Context(), "workspace", 50, "")
	require.NoError(t, err)
	require.Len(t, page.Tasks, 1, "persisted=%+v evidence=%+v", stored, stored.InboxEvidence)
	require.Equal(t, "review_requested", page.Tasks[0].PRs[0].Reasons[0].Kind)
}
