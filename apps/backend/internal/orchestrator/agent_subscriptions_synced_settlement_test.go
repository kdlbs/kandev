package orchestrator

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/github"
	"github.com/stretchr/testify/require"
)

func TestAgentSubscriptionStallFromSyncedPendingStatusContext(t *testing.T) {
	rawDB, err := sql.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	rawDB.SetMaxOpenConns(1)
	rawDB.SetMaxIdleConns(1)
	db := sqlx.NewDb(rawDB, "sqlite3")
	t.Cleanup(func() { _ = db.Close() })

	store, err := github.NewStore(db, db)
	require.NoError(t, err)
	client := &graphQLCapableSubscriptionClient{MockClient: github.NewMockClient()}
	service := github.NewService(client, "pat", nil, store, nil, testLogger())
	t.Cleanup(service.Stop)
	require.NoError(t, store.UpsertWorkspaceConnection(context.Background(), &github.WorkspaceConnection{
		WorkspaceID: "ws1", GitHubHost: "github.com", Source: github.ConnectionSourcePAT,
		Login: "alice", Status: github.ConnectionStatusActive, CredentialGeneration: 1,
	}))

	const taskID = "task-stall-sync"
	const prNumber = 482
	base := time.Date(2030, 12, 30, 12, 0, 0, 0, time.UTC)
	require.NoError(t, store.CreateTaskPR(context.Background(), &github.TaskPR{
		TaskID: taskID, WorkspaceID: "ws1", GitHubHost: "github.com", Owner: "acme", Repo: "app",
		PRNumber: prNumber, PRURL: "https://github.com/acme/app/pull/482", PRTitle: "CI gate",
		HeadBranch: "feature", BaseBranch: "main", State: "open", HeadSHA: "head-a", CreatedAt: base,
	}))
	rollupDisplay := &github.CheckDisplayObservation{State: "pending", ObservedAt: base, Source: "rollup"}
	require.NoError(t, service.SyncTaskPR(context.Background(), taskID, &github.PRStatus{
		ObservedAt: base,
		PR: &github.PR{
			Number: prNumber, State: "open", HeadSHA: "head-a", HeadBranch: "feature", BaseBranch: "main",
			RepoOwner: "acme", RepoName: "app", ObservedAt: base,
		},
		ChecksState: "pending", CheckDisplay: rollupDisplay,
		CheckSummary: &github.CheckSummary{HeadSHA: "head-a", Display: rollupDisplay},
	}))
	client.AddPR(&github.PR{
		Number: prNumber, State: "open", HeadSHA: "head-a", HeadBranch: "feature", BaseBranch: "main",
		RepoOwner: "acme", RepoName: "app", HTMLURL: "https://github.com/acme/app/pull/482",
	})
	client.ReplaceCheckRuns("acme", "app", "head-a", []github.CheckRun{{
		Name: "Full CI Gate", Source: "status_context", Status: "in_progress",
		Output: "Add the run-full-ci label after review.",
	}})

	statusAt := func(observedAt time.Time) *github.PRStatus {
		t.Helper()
		status, statusErr := client.GetPRStatus(context.Background(), "acme", "app", prNumber)
		require.NoError(t, statusErr)
		require.NotNil(t, status)
		require.NotNil(t, status.CheckSummary)
		require.NotNil(t, status.CheckSummary.Settlement)
		require.Equal(t, 1, status.CheckSummary.Settlement.Unfinished)
		require.Equal(t, "Full CI Gate", status.CheckSummary.Settlement.UnfinishedRuns[0].Name)
		status.ObservedAt = observedAt
		status.PR.ObservedAt = observedAt
		status.CheckSummary.Settlement.ObservedAt = observedAt
		status.CheckSummary.Settlement.UnchangedSince = observedAt
		return status
	}

	require.NoError(t, service.SyncTaskPR(context.Background(), taskID, statusAt(base)))
	first, err := store.GetTaskPR(context.Background(), taskID)
	require.NoError(t, err)
	require.NotNil(t, first.CheckSummary.Settlement)
	require.Equal(t, base, first.CheckSummary.Settlement.UnchangedSince)

	secondObservedAt := base.Add(10 * time.Minute)
	require.NoError(t, service.SyncTaskPR(context.Background(), taskID, statusAt(secondObservedAt)))
	stored, err := store.GetTaskPR(context.Background(), taskID)
	require.NoError(t, err)
	require.NotNil(t, stored.CheckSummary.Settlement)
	require.Equal(t, base, stored.CheckSummary.Settlement.UnchangedSince)
	require.Equal(t, secondObservedAt, stored.CheckSummary.Settlement.ObservedAt)

	snapshot := agentSubscriptionGitHubCheckSnapshot(stored.CheckSummary.Settlement)
	event := agentSubscriptionCheckEvent(snapshot)
	require.Equal(t, agentSubscriptionEventChecksStalled, event)
	wake := agentSubscriptionCheckWakeSummary(snapshot, event,
		snapshot.ObservedAt.Sub(snapshot.UnchangedSince))
	require.Equal(t, 10, wake.Minutes)
	require.Equal(t, "Full CI Gate", wake.UnfinishedRuns[0].Name)
	require.Equal(t, "Add the run-full-ci label after review.", wake.UnfinishedRuns[0].Description)
}

type graphQLCapableSubscriptionClient struct {
	*github.MockClient
}

func (*graphQLCapableSubscriptionClient) ExecuteGraphQL(context.Context, string, map[string]any, any) error {
	return nil
}
