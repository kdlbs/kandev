package orchestrator

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

const (
	pluginTag  = "kdlbs-kandev-plugin-session-cost-feature-investigate-token-co-9dc"
	liveBranch = "fix/session-cost-import-recovery"
	pluginRepo = "kandev-plugin-session-cost"
)

func checkoutPushService(t *testing.T) *Service {
	t.Helper()
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	root := t.TempDir()
	require.NoError(t, repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: "env", TaskID: "t1", ExecutorType: "worktree", WorkspacePath: root, Status: models.TaskEnvironmentStatusReady,
	}))
	seedGitHubPushAssocFixture(t, repo, liveBranch)
	require.NoError(t, repo.CreateRepository(ctx, &models.Repository{
		ID: "plugin", WorkspaceID: "ws1", Name: "kdlbs/" + pluginRepo, Provider: "github", ProviderOwner: "kdlbs", ProviderName: pluginRepo, SourceType: "provider",
	}))
	require.NoError(t, repo.CreateTaskRepository(ctx, &models.TaskRepository{ID: "tr2", TaskID: "t1", RepositoryID: "plugin", Position: 1}))
	session, err := repo.GetTaskSession(ctx, "s1")
	require.NoError(t, err)
	session.TaskEnvironmentID = "env"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	for pos, checkout := range []struct{ id, name string }{{"repo1", "kandev"}, {"plugin", pluginTag}} {
		id, name := checkout.id, checkout.name
		require.NoError(t, repo.CreateTaskEnvironmentRepo(ctx, &models.TaskEnvironmentRepo{
			ID: "env-" + id, TaskEnvironmentID: "env", RepositoryID: id, WorktreeID: "wt-" + id,
			WorktreePath: filepath.Join(root, name), WorktreeBranch: liveBranch, Position: pos,
		}))
	}
	return createTestService(repo, newMockStepGetter(), newMockTaskRepo())
}

func TestDetectPushAndAssociatePR_SecondaryCheckout(t *testing.T) {
	ctx := t.Context()
	svc := checkoutPushService(t)
	store := newReviewWatchGitHubStore(t)
	require.NoError(t, store.UpsertWorkspaceConnection(ctx, &github.WorkspaceConnection{
		WorkspaceID: "ws1", Source: github.ConnectionSourcePAT, GitHubHost: "github.com", Login: "alice", Status: github.ConnectionStatusActive,
	}))
	client := github.NewMockClient()
	events := &recordingEventBus{}
	gh := github.NewService(client, github.AuthMethodPAT, nil, store, events, testLogger())
	t.Cleanup(gh.Stop)
	github.NewMockController(client, store, events, gh, testLogger())
	svc.SetGitHubService(gh)
	require.NoError(t, store.CreateTaskPR(ctx, &github.TaskPR{
		TaskID: "t1", WorkspaceID: "ws1", RepositoryID: "repo1", Owner: "myorg", Repo: "kandev", PRNumber: 6103, HeadBranch: liveBranch,
	}))
	old, err := gh.CreatePRWatchForWorkspace(ctx, "ws1", "old-session", "t1", "plugin", "kdlbs", pluginRepo, 0, "old")
	require.NoError(t, err)
	svc.prDiscoveryWait = func(_ context.Context, delay time.Duration) bool {
		require.Equal(t, 30*time.Second, delay)
		client.AddPR(&github.PR{
			Number: 26, Title: "Plugin", RepoOwner: "kdlbs", RepoName: pluginRepo,
			HeadBranch: liveBranch, BaseBranch: "main", HTMLURL: "https://github.com/kdlbs/kandev-plugin-session-cost/pull/26",
		})
		return true
	}
	for range 2 {
		svc.detectPushAndAssociatePR(ctx, "s1", "t1", pluginTag, liveBranch)
	}
	require.Equal(t, 2, client.FindPRByBranchCallCount())
	rows, err := store.ListTaskPRsByTask(ctx, "t1")
	require.NoError(t, err)
	got := map[string]int{}
	for _, row := range rows {
		got[row.RepositoryID] = row.PRNumber
	}
	require.Equal(t, map[string]int{"repo1": 6103, "plugin": 26}, got)
	require.Len(t, rows, 2)
	unchanged, err := store.GetPRWatch(ctx, old.ID)
	require.NoError(t, err)
	require.Equal(t, "old", unchanged.Branch)
}

type checkoutInventory struct {
	repoStore
	rows []*models.TaskEnvironmentRepo
	err  error
}

func (c checkoutInventory) ListTaskSessionWorktrees(context.Context, string) ([]*models.TaskEnvironmentRepo, error) {
	return c.rows, c.err
}

func TestResolvePushRepo_CheckoutIdentity(t *testing.T) {
	ctx := t.Context()
	svc := checkoutPushService(t)
	store, ok := svc.repo.(repoStore)
	require.True(t, ok)
	const tag = "kandev-old"
	row := func(id string) *models.TaskEnvironmentRepo {
		return &models.TaskEnvironmentRepo{RepositoryID: id, WorktreePath: tag}
	}
	for _, tc := range []struct {
		name string
		rows []*models.TaskEnvironmentRepo
		err  error
		want string
	}{
		{"checkout precedes legacy prefix", []*models.TaskEnvironmentRepo{row("plugin")}, nil, "plugin"},
		{"ambiguous checkout", []*models.TaskEnvironmentRepo{row("plugin"), row("repo1")}, nil, ""},
		{"detached checkout", []*models.TaskEnvironmentRepo{row("other")}, nil, ""},
		{"inventory failure", nil, context.Canceled, ""},
		{"legacy prefix", nil, nil, "repo1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc.repo = checkoutInventory{store, tc.rows, tc.err}
			_, _, id := svc.resolvePushRepo(ctx, "s1", "t1", tag)
			require.Equal(t, tc.want, id)
			if tc.want == "" {
				gh := &mockGitHubService{prWatch: &github.PRWatch{ID: "legacy", Branch: "old"}}
				svc.SetGitHubService(gh)
				svc.resetPRWatchForBranchSwitch(ctx, "t1", "s1", tag, liveBranch)
				svc.syncPRWatchBranch(ctx, "t1", "s1", tag, liveBranch)
				require.Zero(t, gh.resetWatchCalls)
			}
		})
	}
}

func TestResolvePushRepo_CheckoutWatch(t *testing.T) {
	svc := checkoutPushService(t)
	ctx := t.Context()
	gh := &mockGitHubService{sessionWatches: []*github.PRWatch{
		{ID: "core", RepositoryID: "repo1", Branch: "main"},
		{ID: "secondary", RepositoryID: "plugin", Branch: "old"},
	}}
	svc.SetGitHubService(gh)
	svc.resetPRWatchForBranchSwitch(ctx, "t1", "s1", pluginTag, liveBranch)
	require.Equal(t, 1, gh.resetWatchCalls)
	require.Equal(t, liveBranch, gh.resetWatchBranch)
	gh.sessionWatches[1].Branch = liveBranch
	svc.syncPRWatchBranch(ctx, "t1", "s1", pluginTag, liveBranch)
	require.Equal(t, 1, gh.resetWatchCalls)
	svc.syncPRWatchBranch(ctx, "t1", "s1", pluginTag, "new")
	require.Equal(t, 2, gh.resetWatchCalls)
}

func TestResolvePushRepo_LegacyPrefixCollision(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	seedGitHubPushAssocFixture(t, repo, "main")
	require.NoError(t, repo.CreateRepository(ctx, &models.Repository{
		ID: "tools", WorkspaceID: "ws1", Name: "kandev-tools", Provider: "github", ProviderOwner: "myorg", ProviderName: "kandev-tools", SourceType: "provider",
	}))
	require.NoError(t, repo.CreateTaskRepository(ctx, &models.TaskRepository{ID: "tr2", TaskID: "t1", RepositoryID: "tools", Position: 1}))
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	_, _, exact := svc.resolvePushRepo(ctx, "s1", "t1", "kandev-tools")
	require.Equal(t, "tools", exact)
	_, _, ambiguous := svc.resolvePushRepo(ctx, "s1", "t1", "kandev-tools-old")
	require.Empty(t, ambiguous)
}
