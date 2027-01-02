package executor

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/worktree"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestLaunchPreparedSessionRefreshesFirstStartBeforeAgentAndPrompt(t *testing.T) {
	for _, sessionMode := range []string{"prepared session", "new session in prepared environment"} {
		t.Run(sessionMode, func(t *testing.T) {
			fixture := newExecutorFirstStartRefreshFixture(t, sessionMode == "new session in prepared environment")
			const initialTurnID = "turn-initial-start"
			if err := fixture.repo.CreateTurn(context.Background(), &models.Turn{
				ID: initialTurnID, TaskID: fixture.taskID, TaskSessionID: fixture.sessionID,
			}); err != nil {
				t.Fatalf("create admitted initial turn: %v", err)
			}
			wantHead := pushExecutorFirstStartRemoteCommit(t, fixture)
			var launchSawFreshBase, requestCarriesPrompt bool
			fixture.agent.launchAgentFunc = func(_ context.Context, req *LaunchAgentRequest) (*LaunchAgentResponse, error) {
				launchSawFreshBase = executorFirstStartHead(t, fixture.worktreePath) == wantHead
				requestCarriesPrompt = req.StartAgent && strings.Contains(req.TaskDescription, "start")
				if !launchSawFreshBase {
					t.Errorf("LaunchAgent saw stale worktree HEAD before startup")
				}
				if !requestCarriesPrompt {
					t.Errorf("LaunchAgent did not receive the initial prompt with StartAgent")
				}
				return &LaunchAgentResponse{
					AgentExecutionID: "execution-first-start", Status: v1.AgentStatusStarting,
					WorktreeID: fixture.worktreeID, WorktreePath: fixture.worktreePath,
					WorktreeBranch: fixture.branch, WorktreeBranchOwner: worktree.BranchOwnerManaged,
					WorktreeIntegrationRef: "main", WorkspacePath: fixture.taskRoot, BaseBranch: "main",
				}, nil
			}
			executor := newTestExecutor(t, fixture.agent, fixture.repo)
			_, err := executor.LaunchPreparedSession(context.Background(),
				&v1.Task{ID: fixture.taskID, WorkspaceID: fixture.workspaceID, Title: "First start"}, fixture.sessionID,
				LaunchOptions{
					AgentProfileID: "profile", ExecutorID: models.ExecutorIDWorktree,
					StartAgent: true, Prompt: "start", TurnID: initialTurnID, FirstStartTurnID: initialTurnID,
				},
			)
			if err != nil {
				t.Fatalf("LaunchPreparedSession() error = %v", err)
			}
			if !launchSawFreshBase || !requestCarriesPrompt || fixture.agent.launchAgentCallCount != 1 {
				t.Fatalf("launch/prompt order not satisfied: launchFresh=%t requestCarriesPrompt=%t launches=%d",
					launchSawFreshBase, requestCarriesPrompt, fixture.agent.launchAgentCallCount)
			}
		})
	}
}

func TestLaunchPreparedSessionRefreshesEveryRepositoryBeforeAgent(t *testing.T) {
	fixture := newExecutorFirstStartRefreshFixture(t, false)
	second := addExecutorFirstStartRepository(t, fixture, "repository-second", "task-repository-second", "widget-two")
	wantFirstHead := pushExecutorFirstStartRemoteCommit(t, fixture)
	wantSecondHead := pushFirstStartRemoteCommitForPath(t, second.originPath, t.TempDir())
	launchSawFreshBases := false
	fixture.agent.launchAgentFunc = func(_ context.Context, req *LaunchAgentRequest) (*LaunchAgentResponse, error) {
		launchSawFreshBases = executorFirstStartHead(t, fixture.worktreePath) == wantFirstHead &&
			executorFirstStartHead(t, second.worktreePath) == wantSecondHead
		if !launchSawFreshBases {
			t.Errorf("LaunchAgent saw stale worktree base(s): first=%s second=%s",
				executorFirstStartHead(t, fixture.worktreePath), executorFirstStartHead(t, second.worktreePath))
		}
		return &LaunchAgentResponse{
			AgentExecutionID: "execution-first-start", Status: v1.AgentStatusStarting,
			WorktreeID: fixture.worktreeID, WorktreePath: fixture.worktreePath,
			WorktreeBranch: fixture.branch, WorktreeBranchOwner: worktree.BranchOwnerManaged,
			WorktreeIntegrationRef: "main", WorkspacePath: fixture.taskRoot, BaseBranch: "main",
		}, nil
	}

	executor := newTestExecutor(t, fixture.agent, fixture.repo)
	_, err := executor.LaunchPreparedSession(context.Background(),
		&v1.Task{ID: fixture.taskID, WorkspaceID: fixture.workspaceID, Title: "First start"}, fixture.sessionID,
		LaunchOptions{AgentProfileID: "profile", ExecutorID: models.ExecutorIDWorktree, StartAgent: true, Prompt: "start"},
	)
	if err != nil {
		t.Fatalf("LaunchPreparedSession() error = %v", err)
	}
	if !launchSawFreshBases || fixture.agent.launchAgentCallCount != 1 {
		t.Fatalf("launch did not see every refreshed base: fresh=%t launches=%d", launchSawFreshBases, fixture.agent.launchAgentCallCount)
	}
}

func TestRefreshFirstStartWorktreesSkipsUsedAndExplicitTargets(t *testing.T) {
	for _, test := range []struct {
		name         string
		turnSession  string
		liveSibling  bool
		probeFailure bool
		checkout     string
		inherited    bool
	}{
		{name: "earlier turn in launch session", turnSession: "launch"},
		{name: "turn in sibling session", turnSession: "sibling"},
		{name: "live sibling agent", liveSibling: true},
		{name: "agent liveness probe failed", probeFailure: true},
		{name: "explicit checkout branch", checkout: "feature/requested"},
		{name: "inherited environment", inherited: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newExecutorFirstStartRefreshFixture(t, true)
			wantHead := pushExecutorFirstStartRemoteCommit(t, fixture)
			if test.turnSession != "" {
				turnSessionID := fixture.sessionID
				if test.turnSession == "sibling" {
					turnSessionID = fixture.siblingSessionID
				}
				if err := fixture.repo.CreateTurn(context.Background(), &models.Turn{
					ID: "turn-existing", TaskID: fixture.taskID, TaskSessionID: turnSessionID,
				}); err != nil {
					t.Fatalf("create recorded turn: %v", err)
				}
			}
			if test.checkout != "" {
				taskRepositories, err := fixture.repo.ListTaskRepositories(context.Background(), fixture.taskID)
				if err != nil || len(taskRepositories) != 1 {
					t.Fatalf("list task repositories: rows=%+v error=%v", taskRepositories, err)
				}
				taskRepositories[0].CheckoutBranch = test.checkout
				if err := fixture.repo.UpdateTaskRepository(context.Background(), taskRepositories[0]); err != nil {
					t.Fatalf("set explicit checkout branch: %v", err)
				}
			}
			fixture.agent.isAgentRunningForSessionFunc = func(_ context.Context, sessionID string) bool {
				return test.liveSibling && sessionID == fixture.siblingSessionID
			}
			if test.probeFailure {
				fixture.agent.probeAgentRunningForSessionFunc = func(context.Context, string) (bool, error) {
					return false, errors.New("probe unavailable")
				}
			}
			fixture.agent.launchAgentFunc = func(context.Context, *LaunchAgentRequest) (*LaunchAgentResponse, error) {
				if got := executorFirstStartHead(t, fixture.worktreePath); got != fixture.initialHead {
					t.Errorf("unused guard failed for %s: HEAD = %s, want %s", test.name, got, fixture.initialHead)
				}
				return &LaunchAgentResponse{AgentExecutionID: "execution-first-start", Status: v1.AgentStatusStarting,
					WorktreeID: fixture.worktreeID, WorktreePath: fixture.worktreePath,
					WorktreeBranch: fixture.branch, WorkspacePath: fixture.taskRoot, BaseBranch: "main"}, nil
			}

			// Used-session checks are isolated through the same executor helper that
			// the launch route calls after selected-worktree admission.
			executor := newTestExecutor(t, fixture.agent, fixture.repo)
			env, err := fixture.repo.GetTaskEnvironment(context.Background(), fixture.environmentID)
			if err != nil || env == nil {
				t.Fatalf("load environment: env=%+v error=%v", env, err)
			}
			if test.inherited {
				env.TaskID = "parent-task"
			}
			launchSession, err := fixture.repo.GetTaskSession(context.Background(), fixture.sessionID)
			if err != nil || launchSession == nil {
				t.Fatalf("load launch session: session=%+v error=%v", launchSession, err)
			}
			info := &repoInfo{
				RepositoryID: fixture.repositoryID, RepositoryPath: fixture.repositoryPath,
				BaseBranch: "main", CheckoutBranch: test.checkout, PullBeforeWorktree: true,
				Repository: &models.Repository{ID: fixture.repositoryID, Name: "widget"},
			}
			if err := executor.refreshFirstStartWorktrees(context.Background(),
				&v1.Task{ID: fixture.taskID}, launchSession, "", env, []*repoInfo{info},
			); err != nil {
				t.Fatalf("refreshFirstStartWorktrees() error = %v", err)
			}
			if got := executorFirstStartHead(t, fixture.worktreePath); got != fixture.initialHead {
				t.Fatalf("HEAD = %s after ineligible %s, want unchanged %s (remote %s)", got, test.name, fixture.initialHead, wantHead)
			}
		})
	}
}

type executorFirstStartRefreshFixture struct {
	repo             *tasksqlite.Repository
	agent            *executorFirstStartAgentManager
	worktreeManager  *worktree.Manager
	taskID           string
	workspaceID      string
	environmentID    string
	repositoryID     string
	taskRepositoryID string
	taskDirName      string
	sessionID        string
	siblingSessionID string
	worktreeID       string
	branch           string
	repositoryPath   string
	worktreePath     string
	taskRoot         string
	originPath       string
	initialHead      string
}

type executorFirstStartAdditionalRepository struct {
	originPath   string
	worktreePath string
}

func addExecutorFirstStartRepository(
	t *testing.T,
	fixture *executorFirstStartRefreshFixture,
	repositoryID, taskRepositoryID, name string,
) executorFirstStartAdditionalRepository {
	t.Helper()
	ctx := context.Background()
	originPath := initBareOriginWithMain(t)
	repositoryPath := filepath.Join(t.TempDir(), "repository")
	runGitInTest(t, "", "clone", originPath, repositoryPath)
	runGitInTest(t, repositoryPath, "config", "user.email", "test@example.com")
	runGitInTest(t, repositoryPath, "config", "user.name", "Test User")
	if err := fixture.repo.CreateRepository(ctx, &models.Repository{
		ID: repositoryID, WorkspaceID: fixture.workspaceID, Name: name,
		SourceType: "local", LocalPath: repositoryPath, DefaultBranch: "main", PullBeforeWorktree: true,
	}); err != nil {
		t.Fatalf("create second repository: %v", err)
	}
	if err := fixture.repo.CreateTaskRepository(ctx, &models.TaskRepository{
		ID: taskRepositoryID, TaskID: fixture.taskID, RepositoryID: repositoryID,
		BaseBranch: "main", Position: 1,
	}); err != nil {
		t.Fatalf("attach second task repository: %v", err)
	}
	config := worktree.Config{Enabled: true, TasksBasePath: filepath.Dir(fixture.taskRoot), BranchPrefix: "kandev/"}
	worktreePath, err := config.TaskWorktreePath(fixture.taskDirName, name, "main")
	if err != nil {
		t.Fatalf("build second worktree path: %v", err)
	}
	branch := "kandev/" + strings.ReplaceAll(name, " ", "-")
	runGitInTest(t, repositoryPath, "worktree", "add", "-b", branch, worktreePath, "main")
	worktreeID := "worktree-" + repositoryID
	if err := fixture.repo.CreateTaskEnvironmentRepo(ctx, &models.TaskEnvironmentRepo{
		ID: "environment-repository-" + repositoryID, TaskEnvironmentID: fixture.environmentID,
		RepositoryID: repositoryID, BranchSlug: "main", WorktreeID: worktreeID,
		WorktreePath: worktreePath, WorktreeBranch: branch,
		WorktreeBranchOwner: worktree.BranchOwnerManaged, WorktreeIntegrationRef: "main",
		WorktreeOrigin: models.WorktreeOriginKandev, Position: 1,
		Status: models.TaskEnvironmentRepoStatusActive,
	}); err != nil {
		t.Fatalf("create second environment repository: %v", err)
	}
	database := sqlx.NewDb(fixture.repo.DB(), "sqlite3")
	store, err := worktree.NewSQLiteStore(database, database)
	if err != nil {
		t.Fatalf("open shared worktree store: %v", err)
	}
	if err := store.CreateWorktree(ctx, &worktree.Worktree{
		ID: worktreeID, SessionID: fixture.sessionID, TaskID: fixture.taskID,
		TaskDirName: fixture.taskDirName, TaskEnvironmentID: fixture.environmentID,
		RepositoryID: repositoryID, BranchSlug: "main", RepositoryPath: repositoryPath,
		Path: worktreePath, Branch: branch, BaseBranch: "main",
		BranchOwner: worktree.BranchOwnerManaged, IntegrationRef: "main", Status: worktree.StatusActive,
	}); err != nil {
		t.Fatalf("persist second worktree: %v", err)
	}
	return executorFirstStartAdditionalRepository{originPath: originPath, worktreePath: worktreePath}
}

func pushFirstStartRemoteCommitForPath(t *testing.T, originPath, root string) string {
	t.Helper()
	remoteClone := filepath.Join(root, "remote-clone")
	runGitInTest(t, "", "clone", originPath, remoteClone)
	runGitInTest(t, remoteClone, "config", "user.email", "remote@example.com")
	runGitInTest(t, remoteClone, "config", "user.name", "Remote User")
	if err := os.WriteFile(filepath.Join(remoteClone, "fresh-second.txt"), []byte("new base\n"), 0644); err != nil {
		t.Fatalf("write second remote update: %v", err)
	}
	runGitInTest(t, remoteClone, "add", "fresh-second.txt")
	runGitInTest(t, remoteClone, "commit", "-m", "remote update")
	wantHead := strings.TrimSpace(executorFirstStartGit(t, remoteClone, "rev-parse", "HEAD"))
	runGitInTest(t, remoteClone, "push", "origin", "main")
	return wantHead
}

type executorFirstStartAgentManager struct {
	*mockAgentManager
	manager                         *worktree.Manager
	probeAgentRunningForSessionFunc func(context.Context, string) (bool, error)
}

func (m *executorFirstStartAgentManager) WorktreeManager() *worktree.Manager {
	return m.manager
}

func (m *executorFirstStartAgentManager) ProbeAgentRunningForSession(ctx context.Context, sessionID string) (bool, error) {
	if m.probeAgentRunningForSessionFunc != nil {
		return m.probeAgentRunningForSessionFunc(ctx, sessionID)
	}
	return m.IsAgentRunningForSession(ctx, sessionID), nil
}

func newExecutorFirstStartRefreshFixture(t *testing.T, addPreparedSibling bool) *executorFirstStartRefreshFixture {
	t.Helper()
	ctx := context.Background()
	fixture := &executorFirstStartRefreshFixture{
		taskID: "task-first-start", workspaceID: "workspace-first-start",
		environmentID: "environment-first-start", repositoryID: "repository-first-start",
		taskRepositoryID: "task-repository-first-start", taskDirName: "task-first-start-root",
		worktreeID: "worktree-first-start", branch: "kandev/task-first-start",
		sessionID: "session-first-start", siblingSessionID: "session-prepared",
	}
	db, _ := remoteSelectionSQLiteTemplate.Open(t)
	repo := tasksqlite.NewWithInitializedDB(db, db, nil)
	fixture.repo = repo
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: fixture.workspaceID, Name: "Workspace"}); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	fixture.originPath = initBareOriginWithMain(t)
	fixture.repositoryPath = filepath.Join(t.TempDir(), "repository")
	runGitInTest(t, "", "clone", fixture.originPath, fixture.repositoryPath)
	runGitInTest(t, fixture.repositoryPath, "config", "user.email", "test@example.com")
	runGitInTest(t, fixture.repositoryPath, "config", "user.name", "Test User")
	if err := repo.CreateRepository(ctx, &models.Repository{
		ID: fixture.repositoryID, WorkspaceID: fixture.workspaceID, Name: "widget",
		SourceType: "local", LocalPath: fixture.repositoryPath, DefaultBranch: "main", PullBeforeWorktree: true,
	}); err != nil {
		t.Fatalf("create repository: %v", err)
	}
	if err := repo.CreateTask(ctx, &models.Task{ID: fixture.taskID, WorkspaceID: fixture.workspaceID, Title: "First start"}); err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := repo.CreateTaskRepository(ctx, &models.TaskRepository{
		ID: fixture.taskRepositoryID, TaskID: fixture.taskID, RepositoryID: fixture.repositoryID,
		BaseBranch: "main", Position: 0,
	}); err != nil {
		t.Fatalf("create task repository: %v", err)
	}
	tasksBase := filepath.Join(t.TempDir(), "tasks")
	config := worktree.Config{Enabled: true, TasksBasePath: tasksBase, BranchPrefix: "kandev/"}
	var err error
	fixture.worktreePath, err = config.TaskWorktreePath(fixture.taskDirName, "widget", "main")
	if err != nil {
		t.Fatalf("build worktree path: %v", err)
	}
	fixture.taskRoot = filepath.Dir(fixture.worktreePath)
	if err := os.MkdirAll(fixture.taskRoot, 0755); err != nil {
		t.Fatalf("create task root: %v", err)
	}
	if err := workspaces.WriteOwnershipMarker(fixture.taskRoot, workspaces.OwnershipMarker{
		TaskID: fixture.taskID, TaskDirName: fixture.taskDirName, LayoutVersion: workspaces.LayoutVersionSemantic,
	}); err != nil {
		t.Fatalf("write task root ownership marker: %v", err)
	}
	runGitInTest(t, fixture.repositoryPath, "worktree", "add", "-b", fixture.branch, fixture.worktreePath, "main")
	fixture.initialHead = strings.TrimSpace(executorFirstStartGit(t, fixture.worktreePath, "rev-parse", "HEAD"))
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: fixture.environmentID, TaskID: fixture.taskID, TaskDirName: fixture.taskDirName,
		ExecutorType: string(models.ExecutorTypeWorktree), ExecutorID: models.ExecutorIDWorktree,
		Status: models.TaskEnvironmentStatusReady, WorkspacePath: fixture.taskRoot,
		Repos: []*models.TaskEnvironmentRepo{{
			ID: "environment-repository-first-start", TaskEnvironmentID: fixture.environmentID,
			RepositoryID: fixture.repositoryID, BranchSlug: "main", WorktreeID: fixture.worktreeID,
			WorktreePath: fixture.worktreePath, WorktreeBranch: fixture.branch,
			WorktreeBranchOwner: worktree.BranchOwnerManaged, WorktreeIntegrationRef: "main",
			WorktreeOrigin: models.WorktreeOriginKandev, Position: 0,
			Status: models.TaskEnvironmentRepoStatusActive,
		}},
	}); err != nil {
		t.Fatalf("create task environment: %v", err)
	}
	if addPreparedSibling {
		if err := repo.CreateTaskSession(ctx, &models.TaskSession{
			ID: fixture.siblingSessionID, TaskID: fixture.taskID, TaskEnvironmentID: fixture.environmentID,
			ExecutorID: models.ExecutorIDWorktree, AgentProfileID: "profile", State: models.TaskSessionStateCreated,
			StartedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
		}); err != nil {
			t.Fatalf("create prepared sibling session: %v", err)
		}
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: fixture.sessionID, TaskID: fixture.taskID, TaskEnvironmentID: fixture.environmentID,
		ExecutorID: models.ExecutorIDWorktree, AgentProfileID: "profile", State: models.TaskSessionStateCreated,
		StartedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("create launch session: %v", err)
	}
	worktreeSessionID := fixture.sessionID
	if addPreparedSibling {
		worktreeSessionID = fixture.siblingSessionID
	}
	store, err := worktree.NewSQLiteStore(db, db)
	if err != nil {
		t.Fatalf("create worktree store: %v", err)
	}
	if err := store.CreateWorktree(ctx, &worktree.Worktree{
		ID: fixture.worktreeID, SessionID: worktreeSessionID, TaskID: fixture.taskID,
		TaskDirName: fixture.taskDirName, TaskEnvironmentID: fixture.environmentID,
		RepositoryID: fixture.repositoryID, BranchSlug: "main", RepositoryPath: fixture.repositoryPath,
		Path: fixture.worktreePath, Branch: fixture.branch, BaseBranch: "main",
		BranchOwner: worktree.BranchOwnerManaged, IntegrationRef: "main", Status: worktree.StatusActive,
	}); err != nil {
		t.Fatalf("persist worktree: %v", err)
	}
	manager, err := worktree.NewManager(config, store, logger.Default())
	if err != nil {
		t.Fatalf("create worktree manager: %v", err)
	}
	fixture.worktreeManager = manager
	fixture.agent = &executorFirstStartAgentManager{mockAgentManager: &mockAgentManager{}, manager: manager}
	return fixture
}

func pushExecutorFirstStartRemoteCommit(t *testing.T, fixture *executorFirstStartRefreshFixture) string {
	t.Helper()
	remoteClone := filepath.Join(t.TempDir(), "remote-clone")
	runGitInTest(t, "", "clone", fixture.originPath, remoteClone)
	runGitInTest(t, remoteClone, "config", "user.email", "remote@example.com")
	runGitInTest(t, remoteClone, "config", "user.name", "Remote User")
	if err := os.WriteFile(filepath.Join(remoteClone, "fresh.txt"), []byte("new base\n"), 0644); err != nil {
		t.Fatalf("write remote update: %v", err)
	}
	runGitInTest(t, remoteClone, "add", "fresh.txt")
	runGitInTest(t, remoteClone, "commit", "-m", "remote update")
	wantHead := strings.TrimSpace(executorFirstStartGit(t, remoteClone, "rev-parse", "HEAD"))
	runGitInTest(t, remoteClone, "push", "origin", "main")
	return wantHead
}

func executorFirstStartHead(t *testing.T, path string) string {
	t.Helper()
	return strings.TrimSpace(executorFirstStartGit(t, path, "rev-parse", "HEAD"))
}

func executorFirstStartGit(t *testing.T, path string, args ...string) string {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = path
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, path, err, output)
	}
	return string(output)
}
