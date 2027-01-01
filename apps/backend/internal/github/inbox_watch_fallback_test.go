package github

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInboxAttentionWatchFallbackHealthFollowsPersistence(t *testing.T) {
	for _, tc := range []struct {
		name          string
		failWrite     bool
		expectedState string
	}{
		{"persisted observation clears failure", false, inboxHealthReady},
		{"failed write retains degraded health", true, "degraded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			service, tasks := newInboxTestService(t)
			row := seedInboxTestPR(t, service, tasks, "watched", 1)
			sibling := seedInboxTestPR(t, service, tasks, "sibling", 1)
			watch := &PRWatch{
				WorkspaceID: row.WorkspaceID, GitHubHost: row.GitHubHost,
				TaskID: row.TaskID, SessionID: "session", RepositoryID: row.RepositoryID,
				Owner: row.Owner, Repo: row.Repo, PRNumber: row.PRNumber, Branch: "feature",
			}
			require.NoError(t, service.store.CreatePRWatch(ctx, watch))
			siblingWatch := *watch
			siblingWatch.ID, siblingWatch.TaskID, siblingWatch.SessionID = "", sibling.TaskID, "sibling-session"
			require.NoError(t, service.store.CreatePRWatch(ctx, &siblingWatch))
			client := &graphQLMockClient{MockClient: NewMockClient(), prErr: errors.New("batch unavailable")}
			client.AddPR(&PR{
				Number: row.PRNumber, RepoOwner: row.Owner, RepoName: row.Repo, State: prStateOpen,
				HeadSHA: row.HeadSHA, HeadBranch: watch.Branch, BaseBranch: row.BaseBranch,
				Title: "REST fallback title", HTMLURL: row.PRURL,
			})
			configureTestWorkspaceAuth(t, service, client, row.WorkspaceID)
			if tc.failWrite {
				_, err := service.store.db.Exec(`CREATE TRIGGER fail_watch_fallback BEFORE UPDATE OF pr_title ON github_task_prs
					WHEN NEW.task_id = 'watched' BEGIN SELECT RAISE(FAIL, 'write failed'); END`)
				require.NoError(t, err)
			}
			fingerprint, err := service.WorkspaceConnectionFingerprint(ctx, row.WorkspaceID)
			require.NoError(t, err)

			poller := NewPoller(service, nil, testLogger(t))
			outcomes := poller.tryBatchedPRWatchCheck(ctx, []*PRWatch{watch, &siblingWatch})
			require.Equal(t, "degraded", service.inboxHealthSnapshot(row.WorkspaceID, fingerprint).State)
			poller.runPRWatchFallback(ctx, fallbackEligiblePRWatches(outcomes))
			require.Equal(t, 1, client.statusCalls)

			stored, err := service.store.GetTaskPRByID(ctx, row.ID)
			require.NoError(t, err)
			if tc.failWrite {
				require.Equal(t, row.PRTitle, stored.PRTitle)
			} else {
				require.Equal(t, "REST fallback title", stored.PRTitle)
			}
			storedSibling, err := service.store.GetTaskPRByID(ctx, sibling.ID)
			require.NoError(t, err)
			require.Equal(t, "REST fallback title", storedSibling.PRTitle)
			require.Equal(t, tc.expectedState, service.inboxHealthSnapshot(row.WorkspaceID, fingerprint).State)
		})
	}
}
