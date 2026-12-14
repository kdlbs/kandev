package executor

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	kandevdb "github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	tasksqlite "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/worktree"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type interruptedWorktreeStore struct {
	*inheritedTransitionIntegrationStore
	worktreePreparationRootStore
}

type interruptedWorktreeAgent struct {
	*mockAgentManager
	worktrees *worktree.Manager
}

func (a *interruptedWorktreeAgent) WorktreePreparationRoot(name string) (string, error) {
	return a.worktrees.TaskRoot(name)
}

type worktreeInterruptionFixture struct {
	databasePath string
	config       worktree.Config
	task         *v1.Task
	repository   *models.Repository
	attachment   *models.TaskRepository
}

// @covers AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-004.15
func TestLaunchPreparedSession_RetriesInterruptedWorktreeRoot(t *testing.T) {
	ctx := t.Context()
	f := newWorktreeInterruptionFixture(t)
	database, store := f.open(t)
	first := &models.TaskSession{ID: "initial-launch", TaskID: f.task.ID, State: models.TaskSessionStateCreated}
	require.NoError(t, store.CreateTaskSessionWithWorkspaceBinding(ctx, first, f.candidate()))
	launcher, agent := f.launcher(t, store)
	var checkout *worktree.Worktree
	agent.launchAgentFunc = func(ctx context.Context, req *LaunchAgentRequest) (*LaunchAgentResponse, error) {
		active, err := store.GetTaskEnvironment(ctx, first.TaskEnvironmentID)
		require.NoError(t, err)
		expectedRoot, err := agent.WorktreePreparationRoot(req.TaskDirName)
		require.NoError(t, err)
		require.Equal(t, expectedRoot, active.WorktreePreparationRoot)
		checkout = agent.checkout(t, ctx, req)
		panic("interrupted before inventory publication")
	}
	require.PanicsWithValue(t, "interrupted before inventory publication", func() {
		_, _ = launcher.LaunchPreparedSession(ctx, f.task, first.ID, worktreeInterruptionLaunchOptions())
	})
	require.NotNil(t, checkout)
	assertInterruptedCheckoutContents(t, checkout)
	head := gitOutputInTest(t, checkout.Path, "rev-parse", "HEAD")
	require.NoError(t, database.Close())

	reopenedDB, reopened := f.open(t)
	retry := &models.TaskSession{ID: "retry-launch", TaskID: f.task.ID, State: models.TaskSessionStateCreated}
	require.ErrorIs(t, reopened.CreateTaskSessionWithWorkspaceBinding(ctx, retry, f.candidate()), models.ErrWorkspacePreparing)
	require.NoError(t, reopened.UpdateTaskSessionState(ctx, first.ID, models.TaskSessionStateFailed, "interrupted"))
	retry = f.bindOneWorktreeRetry(t, reopened, retry)
	require.NotEqual(t, first.TaskEnvironmentID, retry.TaskEnvironmentID)

	retryLauncher, retryAgent := f.launcher(t, reopened)
	retryAgent.launchAgentFunc = func(ctx context.Context, req *LaunchAgentRequest) (*LaunchAgentResponse, error) {
		wt := retryAgent.checkout(t, ctx, req)
		return &LaunchAgentResponse{AgentExecutionID: "retry-execution", WorktreeID: wt.ID,
			WorktreePath: wt.Path, WorktreeBranch: wt.Branch, WorkspacePath: wt.Path}, nil
	}
	_, err := retryLauncher.LaunchPreparedSession(ctx, f.task, retry.ID, worktreeInterruptionLaunchOptions())
	require.NoError(t, err)
	old, err := reopened.GetTaskEnvironment(ctx, first.TaskEnvironmentID)
	require.NoError(t, err)
	require.True(t, old.IsRetired())
	worktreeStore, err := worktree.NewSQLiteStore(reopenedDB, reopenedDB)
	require.NoError(t, err)
	require.ErrorIs(t, worktreeStore.CreateWorktree(ctx, checkout), models.ErrWorkspaceReuseUnsafe)

	require.Empty(t, old.Repos)
	require.DirExists(t, old.WorktreePreparationRoot)
	fresh, err := reopened.GetTaskEnvironment(ctx, retry.TaskEnvironmentID)
	require.NoError(t, err)
	require.Equal(t, models.TaskEnvironmentStatusReady, fresh.Status)
	require.Empty(t, fresh.WorktreePreparationRoot)
	require.Len(t, fresh.Repos, 1)
	require.NotEqual(t, checkout.Path, fresh.Repos[0].WorktreePath)
	require.Equal(t, checkout.Branch, gitOutputInTest(t, checkout.Path, "symbolic-ref", "--short", "HEAD"))
	require.Equal(t, head, gitOutputInTest(t, checkout.Path, "rev-parse", "HEAD"))
	for name, content := range map[string]string{"tracked": "original", "untracked": "unique", "ignored": "private"} {
		value, err := os.ReadFile(filepath.Join(checkout.Path, name))
		require.NoError(t, err)
		require.Equal(t, content, string(value))
	}
}

func worktreeInterruptionLaunchOptions() LaunchOptions {
	return LaunchOptions{AgentProfileID: "profile", ExecutorID: models.ExecutorIDWorktree}
}

func newWorktreeInterruptionFixture(t *testing.T) worktreeInterruptionFixture {
	t.Helper()
	root := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo := t.TempDir()
	gitOutputInTest(t, repo, "init", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "tracked"), []byte("original"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("ignored\n"), 0o600))
	gitOutputInTest(t, repo, "add", ".")
	gitOutputInTest(t, repo, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-m", "root")
	return worktreeInterruptionFixture{
		databasePath: filepath.Join(root, "store.db"),
		config:       worktree.Config{Enabled: true, TasksBasePath: filepath.Join(root, "tasks"), BranchPrefix: "kandev/"},
		task:         &v1.Task{ID: "interrupted-task", WorkspaceID: "workspace", Title: "Interrupted"},
		repository:   &models.Repository{ID: "repo", WorkspaceID: "workspace", Name: "repo", SourceType: sourceTypeLocal, LocalPath: repo, DefaultBranch: "main"},
		attachment:   &models.TaskRepository{ID: "attachment", TaskID: "interrupted-task", RepositoryID: "repo", BaseBranch: "main"},
	}
}

func (f worktreeInterruptionFixture) open(t *testing.T) (*sqlx.DB, *tasksqlite.Repository) {
	t.Helper()
	_, statErr := os.Stat(f.databasePath)
	connection, err := kandevdb.OpenSQLite(f.databasePath)
	require.NoError(t, err)
	database := sqlx.NewDb(connection, "sqlite3")
	t.Cleanup(func() { _ = database.Close() })
	store, err := tasksqlite.NewWithDB(database, database, nil)
	require.NoError(t, err)
	if os.IsNotExist(statErr) {
		ctx := t.Context()
		require.NoError(t, store.CreateWorkspace(ctx, &models.Workspace{ID: f.task.WorkspaceID, Name: "Workspace"}))
		require.NoError(t, store.CreateTask(ctx, &models.Task{ID: f.task.ID, WorkspaceID: f.task.WorkspaceID, Title: f.task.Title}))
		require.NoError(t, store.CreateRepository(ctx, f.repository))
		require.NoError(t, store.CreateTaskRepository(ctx, f.attachment))
	}
	return database, store
}

func (f worktreeInterruptionFixture) candidate() *models.TaskEnvironment {
	return &models.TaskEnvironment{TaskID: f.task.ID, ExecutorType: string(models.ExecutorTypeWorktree),
		ExecutorID: models.ExecutorIDWorktree, TaskDirName: "interrupted"}
}

func (f worktreeInterruptionFixture) launcher(t *testing.T, store *tasksqlite.Repository) (*Executor, *interruptedWorktreeAgent) {
	t.Helper()
	mock := newMockRepository()
	mock.tasks[f.task.ID] = &models.Task{ID: f.task.ID, WorkspaceID: f.task.WorkspaceID, Title: f.task.Title}
	mock.executors[models.ExecutorIDWorktree] = &models.Executor{
		ID: models.ExecutorIDWorktree, Type: models.ExecutorTypeWorktree, Status: models.ExecutorStatusActive,
	}
	mock.repositories[f.repository.ID] = f.repository
	mock.taskRepositories[f.attachment.ID] = f.attachment
	repo := &interruptedWorktreeStore{
		inheritedTransitionIntegrationStore: &inheritedTransitionIntegrationStore{mockRepository: mock, database: store},
		worktreePreparationRootStore:        store,
	}
	manager, err := worktree.NewManager(f.config, nil, logger.Default())
	require.NoError(t, err)
	agent := &interruptedWorktreeAgent{worktrees: manager, mockAgentManager: &mockAgentManager{}}
	return newTestExecutor(t, agent, repo), agent
}

func (a *interruptedWorktreeAgent) checkout(t *testing.T, ctx context.Context, req *LaunchAgentRequest) *worktree.Worktree {
	t.Helper()
	wt, err := a.worktrees.Create(ctx, worktree.CreateRequest{
		TaskID: req.TaskID, SessionID: req.SessionID, TaskEnvironmentID: req.TaskEnvironmentID, WorkspaceID: req.WorkspaceID,
		TaskDirName: req.TaskDirName, RepoName: req.RepoName, RepositoryID: req.RepositoryID,
		RepositoryPath: req.RepositoryPath, BaseBranch: req.BaseBranch,
	})
	require.NoError(t, err)
	return wt
}

func assertInterruptedCheckoutContents(t *testing.T, checkout *worktree.Worktree) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(checkout.Path, "untracked"), []byte("unique"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(checkout.Path, "ignored"), []byte("private"), 0o600))
}

func (f worktreeInterruptionFixture) bindOneWorktreeRetry(
	t *testing.T, store *tasksqlite.Repository, retry *models.TaskSession,
) *models.TaskSession {
	t.Helper()
	ctx := t.Context()
	type result struct {
		session *models.TaskSession
		err     error
	}
	alternate := *retry
	alternate.ID = "alternate-retry"
	results := make(chan result, 2)
	start := make(chan struct{})
	for _, session := range []*models.TaskSession{retry, &alternate} {
		go func() {
			<-start
			err := store.CreateTaskSessionWithWorkspaceBinding(ctx, session, f.candidate())
			results <- result{session: session, err: err}
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first.err != nil {
		first, second = second, first
	}
	require.NoError(t, first.err)
	require.ErrorIs(t, second.err, models.ErrWorkspacePreparing)
	return first.session
}
