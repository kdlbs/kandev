//go:build unix

package orchestrator

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type firstStartServiceAgent struct {
	*mockAgentManager
	manager *worktree.Manager
}

func (m *firstStartServiceAgent) WorktreeManager() *worktree.Manager { return m.manager }

func (m *firstStartServiceAgent) ProbeAgentRunningForSession(ctx context.Context, sessionID string) (bool, error) {
	return m.IsAgentRunningForSession(ctx, sessionID), nil
}

// @covers AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.1, AC-WORKSPACES-WORKTREE-BASE-REFRESH-002.6
func TestServiceFirstStartRefreshesPreparedEnvironment(t *testing.T) {
	for _, mode := range []string{"prepared session", "new session in prepared environment"} {
		t.Run(mode, func(t *testing.T) {
			fixture, wantHead, agent := newServiceFirstStartRefreshFixture(t)
			var launchSawFreshBase bool
			launchCalls := 0
			agent.launchAgentFunc = func(_ context.Context, request *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
				launchCalls++
				launchSawFreshBase = sessionRecoveryGit(t, fixture.slots[0].worktreePath, "rev-parse", "HEAD") == wantHead
				require.True(t, request.StartAgent)
				require.NotEmpty(t, request.TaskDescription)
				return &executor.LaunchAgentResponse{
					AgentExecutionID: "execution-service-first-start", Status: v1.AgentStatusStarting,
					WorktreeID: fixture.slots[0].worktreeID, WorktreePath: fixture.slots[0].worktreePath,
					WorktreeBranch: fixture.slots[0].branch, WorktreeBranchOwner: worktree.BranchOwnerManaged,
					WorktreeIntegrationRef: "main", WorkspacePath: filepath.Dir(fixture.slots[0].worktreePath), BaseBranch: "main",
				}, nil
			}

			if mode == "prepared session" {
				const sessionID = "session-first-start-prepared"
				require.NoError(t, fixture.repo.CreateTaskSession(context.Background(), &models.TaskSession{
					ID: sessionID, TaskID: fixture.taskID, TaskEnvironmentID: fixture.environmentID,
					State: models.TaskSessionStateCreated, ExecutorID: models.ExecutorIDWorktree,
					AgentProfileID: "profile-first-start", RepositoryID: fixture.slots[0].repositoryID,
					BaseBranch: "main", StartedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
				}))
				_, err := fixture.svc.StartCreatedSession(context.Background(), fixture.taskID, sessionID,
					"profile-first-start", "start first turn", false, false, false, nil, nil)
				require.NoError(t, err)
			} else {
				_, err := fixture.svc.StartTask(context.Background(), fixture.taskID,
					"profile-first-start", models.ExecutorIDWorktree, "", "", "start first turn", "", false, false, nil)
				require.NoError(t, err)
			}

			require.True(t, launchSawFreshBase, "LaunchAgent must see the remote commit fetched after environment preparation")
			require.Equal(t, 1, launchCalls)
		})
	}
}

func newServiceFirstStartRefreshFixture(t *testing.T) (*completedRelocationServiceFixture, string, *firstStartServiceAgent) {
	t.Helper()
	fixture := newCompletedRelocationServiceFixture(t, 1)
	slot := fixture.slots[0]
	ctx := context.Background()
	oldEnvironment, err := fixture.repo.GetTaskEnvironment(ctx, fixture.environmentID)
	require.NoError(t, err)
	oldEnvironment.Status = models.TaskEnvironmentStatusFailed
	require.NoError(t, fixture.repo.UpdateTaskEnvironment(ctx, oldEnvironment))

	root := t.TempDir()
	originPath := filepath.Join(root, "origin.git")
	seedPath := filepath.Join(root, "seed")
	repositoryPath := filepath.Join(root, "repository")
	sessionRecoveryGitRaw(t, root, "init", "--bare", "-b", "main", originPath)
	sessionRecoveryGitRaw(t, root, "init", "-b", "main", seedPath)
	sessionRecoveryGit(t, seedPath, "config", "user.email", "first-start@example.test")
	sessionRecoveryGit(t, seedPath, "config", "user.name", "First Start Test")
	require.NoError(t, os.WriteFile(filepath.Join(seedPath, "README.md"), []byte("base\n"), 0o644))
	sessionRecoveryGit(t, seedPath, "add", "README.md")
	sessionRecoveryGit(t, seedPath, "commit", "-m", "initial base")
	sessionRecoveryGit(t, seedPath, "remote", "add", "origin", originPath)
	sessionRecoveryGit(t, seedPath, "push", "origin", "main")
	sessionRecoveryGitRaw(t, root, "clone", originPath, repositoryPath)
	sessionRecoveryGit(t, repositoryPath, "config", "user.email", "first-start@example.test")
	sessionRecoveryGit(t, repositoryPath, "config", "user.name", "First Start Test")

	repository, err := fixture.repo.GetRepository(context.Background(), slot.repositoryID)
	require.NoError(t, err)
	repository.SourceType = "local"
	repository.LocalPath = repositoryPath
	repository.PullBeforeWorktree = true
	require.NoError(t, fixture.repo.UpdateRepository(context.Background(), repository))
	const (
		taskID        = "task-service-first-start"
		environmentID = "environment-service-first-start"
		taskDirName   = "task-service-first-start-root"
		worktreeID    = "worktree-service-first-start"
		branch        = "kandev/service-first-start"
	)
	require.NoError(t, fixture.repo.CreateTask(ctx, &models.Task{
		ID: taskID, WorkspaceID: repository.WorkspaceID, Title: "Service first start refresh",
	}))
	require.NoError(t, fixture.repo.CreateTaskRepository(ctx, &models.TaskRepository{
		ID: "task-repository-service-first-start", TaskID: taskID,
		RepositoryID: slot.repositoryID, BaseBranch: "main", Position: 0,
	}))
	fixture.taskID = taskID
	worktreePath, err := fixture.config.TaskWorktreePath(taskDirName, repository.Name, "main")
	require.NoError(t, err)
	taskRoot := filepath.Dir(worktreePath)
	require.NoError(t, os.MkdirAll(taskRoot, 0o755))
	require.NoError(t, workspaces.WriteOwnershipMarker(taskRoot, workspaces.OwnershipMarker{
		TaskID: taskID, TaskDirName: taskDirName, LayoutVersion: workspaces.LayoutVersionSemantic,
	}))
	sessionRecoveryGit(t, repositoryPath, "worktree", "add", "-b", branch, worktreePath, "main")
	environmentRepo := &models.TaskEnvironmentRepo{
		ID: "environment-repository-service-first-start", TaskEnvironmentID: environmentID,
		RepositoryID: slot.repositoryID, BranchSlug: "main", WorktreeID: worktreeID,
		WorktreePath: worktreePath, WorktreeBranch: branch, WorktreeBranchOwner: worktree.BranchOwnerManaged,
		WorktreeOrigin: models.WorktreeOriginKandev, WorktreeSourceClonePath: repositoryPath,
		WorktreeSourceCommonDir: filepath.Join(repositoryPath, ".git"), Position: 0,
		Status: models.TaskEnvironmentRepoStatusActive,
	}
	require.NoError(t, fixture.repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: environmentID, TaskID: taskID, ExecutorType: string(models.ExecutorTypeWorktree),
		ExecutorID: models.ExecutorIDWorktree, Status: models.TaskEnvironmentStatusReady,
		WorkspacePath: taskRoot, TaskDirName: taskDirName, Repos: []*models.TaskEnvironmentRepo{environmentRepo},
	}))
	const inventorySessionID = "session-service-first-start-inventory"
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: inventorySessionID, TaskID: taskID, TaskEnvironmentID: environmentID,
		State: models.TaskSessionStateCompleted, ExecutorID: models.ExecutorIDWorktree,
		AgentProfileID: "profile-first-start", RepositoryID: slot.repositoryID, BaseBranch: "main",
		StartedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}))
	require.NoError(t, fixture.store.CreateWorktree(ctx, &worktree.Worktree{
		ID: worktreeID, SessionID: inventorySessionID, TaskID: taskID,
		TaskEnvironmentID: environmentID, TaskDirName: taskDirName, RepositoryID: slot.repositoryID,
		BranchSlug: "main", RepositoryPath: repositoryPath, Path: worktreePath, Branch: branch,
		BaseBranch: "main", BranchOwner: worktree.BranchOwnerManaged, Status: worktree.StatusActive,
		SourceClonePath: repositoryPath, SourceCommonDir: filepath.Join(repositoryPath, ".git"),
	}))
	manager, err := worktree.NewManager(fixture.config, fixture.store, testLogger())
	require.NoError(t, err)
	fixture.manager = manager
	fixture.environmentID = environmentID
	slot.worktreeID = worktreeID
	slot.worktreePath = worktreePath
	fixture.slots[0] = slot

	remoteClone := filepath.Join(root, "remote-clone")
	sessionRecoveryGitRaw(t, root, "clone", originPath, remoteClone)
	sessionRecoveryGit(t, remoteClone, "config", "user.email", "remote@example.test")
	sessionRecoveryGit(t, remoteClone, "config", "user.name", "Remote Test")
	freshFile := filepath.Join(remoteClone, "after-preparation.txt")
	require.NoError(t, os.WriteFile(freshFile, []byte("new base\n"), 0o644))
	sessionRecoveryGit(t, remoteClone, "add", "after-preparation.txt")
	sessionRecoveryGit(t, remoteClone, "commit", "-m", "base advanced after preparation")
	wantHead := sessionRecoveryGit(t, remoteClone, "rev-parse", "HEAD")
	sessionRecoveryGit(t, remoteClone, "push", "origin", "main")

	taskRepo := newMockTaskRepo()
	dbTask, err := fixture.repo.GetTask(ctx, fixture.taskID)
	require.NoError(t, err)
	apiTask := dbTask.ToAPI()
	apiTask.State = v1.TaskStateInProgress
	taskRepo.tasks[fixture.taskID] = apiTask
	agent := &firstStartServiceAgent{
		mockAgentManager: &mockAgentManager{isAgentReadyFn: func(context.Context, string) bool { return true }},
		manager:          fixture.manager,
	}
	fixture.svc = NewService(DefaultServiceConfig(), nil, agent, taskRepo, fixture.repo, nil, nil, nil, testLogger())
	fixture.svc.executor.SetRepoCloner(fixture.cloner, nil)
	fixture.svc.executor.SetSelectedWorktreeRecoveryAdmission(manager.AdmitRecovery)
	fixture.svc.SetTurnService(&repoTurnService{repo: fixture.repo})
	seedExecutorRow(t, fixture.repo, models.ExecutorIDWorktree, models.ExecutorTypeWorktree)
	return fixture, wantHead, agent
}
