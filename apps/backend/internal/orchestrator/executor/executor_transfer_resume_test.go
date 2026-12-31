package executor

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	runtimeapi "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.7

// The first normal resume after a repository-backed move launches the same
// conversation on the same checkout under the destination registration.
func TestTransferResumeLaunchesWithDestinationContext(t *testing.T) {
	const (
		destinationWorkspace  = "workspace-destination"
		destinationRepository = "repo-destination"
		nativeHandle          = "native-conversation"
		owner                 = "owner-1"
	)
	fixture := newExecutorMissingCheckoutRecoveryFixture(t, "resume")
	runExecutorRecoveryGit(t, fixture.repositoryPath, "worktree", "add", fixture.worktreePath, fixture.branch)
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: owner, Role: authn.RoleMember})
	repo := fixture.taskRepo
	seed := func(query string, args ...any) {
		t.Helper()
		_, err := repo.DB().ExecContext(ctx, query, args...)
		require.NoError(t, err, query)
	}

	seed(`UPDATE workspaces SET owner_id = ? WHERE id = ?`, owner, fixture.workspaceID)
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: destinationWorkspace, Name: "Destination", OwnerID: owner}))
	require.NoError(t, repo.CreateRepository(ctx, &models.Repository{
		ID: destinationRepository, WorkspaceID: destinationWorkspace, Name: "repository",
		SourceType: "local", LocalPath: fixture.repositoryPath,
	}))
	for workflowID, workspaceID := range map[string]string{
		"workflow-source": fixture.workspaceID, "workflow-destination": destinationWorkspace,
	} {
		require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: workflowID, WorkspaceID: workspaceID, Name: "Board"}))
		seed(`INSERT INTO workflow_steps (id, workflow_id, name, position) VALUES (?, ?, 'Work', 0)`, "step-"+workflowID, workflowID)
	}
	seed(`UPDATE tasks SET workflow_id = 'workflow-source', workflow_step_id = 'step-workflow-source' WHERE id = ?`, fixture.taskID)

	session, err := repo.GetTaskSession(ctx, fixture.sessionID)
	require.NoError(t, err)
	session.AgentProfileID = "profile-recovery"
	session.ExecutorID = models.ExecutorIDWorktree
	session.RepositoryID = fixture.repositoryID
	session.BaseBranch = "main"
	session.State = models.TaskSessionStateWaitingForInput
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: fixture.sessionID, SessionID: fixture.sessionID, TaskID: fixture.taskID, ExecutorID: models.ExecutorIDWorktree,
		ExecutionProfileID: session.AgentProfileID, Status: models.ExecutorRunningStatusStopped,
		Resumable: true, ResumeToken: nativeHandle, WorktreeID: fixture.worktreeID, WorktreePath: fixture.worktreePath,
	}))

	task, err := repo.GetTask(ctx, fixture.taskID)
	require.NoError(t, err)
	svc := taskservice.NewService(taskservice.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo, WorkspaceFolders: repo, Workflows: repo, Messages: repo,
		Turns: repo, Sessions: repo, RepoEntities: repo, Executors: repo, Environments: repo, TaskEnvironments: repo,
	}, nil, logger.Default(), taskservice.RepositoryDiscoveryConfig{})
	_, err = svc.TransferTask(ctx, models.TaskTransferCommand{
		TaskID: task.ID, ExpectedSourceWorkspaceID: fixture.workspaceID,
		ExpectedSourceWorkflowID: "workflow-source", ExpectedSourceStepID: "step-workflow-source",
		ExpectedTaskUpdatedAt: task.UpdatedAt, DestinationWorkspaceID: destinationWorkspace,
		DestinationWorkflowID: "workflow-destination", DestinationStepID: "step-workflow-destination",
		IdempotencyKey: "transfer-then-resume", PreservationPolicy: models.TaskTransferPreservationPolicyV1,
		Actor: models.TaskTransferActor{Kind: models.TaskTransferActorHuman, ID: owner},
	})
	require.NoError(t, err)

	var launched *LaunchAgentRequest
	exec := newTestExecutor(t, &mockAgentManager{
		launchAgentFunc: func(_ context.Context, req *LaunchAgentRequest) (*LaunchAgentResponse, error) {
			launched = req
			return &LaunchAgentResponse{AgentExecutionID: "execution-after-transfer", Status: v1.AgentStatusStarting}, nil
		},
	}, repo)
	exec.SetSelectedWorktreeRecoveryAdmission(fixture.manager.AdmitRecovery)
	moved, err := repo.GetTaskSession(ctx, fixture.sessionID)
	require.NoError(t, err)
	_, err = exec.ResumeSession(ctx, moved, true)
	require.NoError(t, err)

	require.NotNil(t, launched)
	require.Equal(t, destinationWorkspace, launched.WorkspaceID)
	require.Equal(t, nativeHandle, launched.ACPSessionID)
	require.Equal(t, fixture.environmentID, launched.TaskEnvironmentID)
	require.Equal(t, destinationRepository, launched.RepositoryID)
	require.Equal(t, fixture.worktreeID, launched.WorktreeID)
	require.Equal(t, fixture.repositoryPath, launched.RepositoryPath)
}

// moveOnTaskLoadRepository moves the task right after its first read.
type moveOnTaskLoadRepository struct {
	*sqliterepo.Repository
	move            func()
	repositoryReads int
}

func (r *moveOnTaskLoadRepository) GetTask(ctx context.Context, id string) (*models.Task, error) {
	task, err := r.Repository.GetTask(ctx, id)
	if move := r.move; move != nil {
		r.move = nil
		move()
	}
	return task, err
}

func (r *moveOnTaskLoadRepository) ListTaskRepositories(ctx context.Context, taskID string) ([]*models.TaskRepository, error) {
	r.repositoryReads++
	return r.Repository.ListTaskRepositories(ctx, taskID)
}

// Resolving a repository can use source credentials and clone. A resume that
// loaded the task before a move must stop before that.
func TestTransferResumeRefusesTaskMovedAfterLoad(t *testing.T) {
	ctx := context.Background()
	fixture := newExecutorMissingCheckoutRecoveryFixture(t, "stale-resume")
	repo := &moveOnTaskLoadRepository{Repository: fixture.taskRepo, move: func() {
		require.NoError(t, fixture.taskRepo.CreateWorkspace(ctx, &models.Workspace{ID: "workspace-moved", Name: "Moved"}))
		_, err := fixture.taskRepo.DB().ExecContext(ctx, `UPDATE tasks SET workspace_id = 'workspace-moved' WHERE id = ?`, fixture.taskID)
		require.NoError(t, err)
	}}
	exec := newTestExecutor(t, &mockAgentManager{
		launchAgentFunc: func(context.Context, *LaunchAgentRequest) (*LaunchAgentResponse, error) {
			t.Error("agent launched for a workspace the task has left")
			return nil, errors.New("unexpected launch")
		},
	}, repo)
	session, err := fixture.taskRepo.GetTaskSession(ctx, fixture.sessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateWaitingForInput
	session.AgentProfileID, session.ExecutorID = "profile-recovery", models.ExecutorIDWorktree
	require.NoError(t, fixture.taskRepo.UpdateTaskSession(ctx, session))
	_, err = exec.ResumeSession(ctx, session, true)
	require.ErrorIs(t, err, repoerrors.ErrTaskRepositoryPlacementChanged)
	require.ErrorIs(t, err, ErrTaskMovedBeforeLaunch)
	after, err := fixture.taskRepo.GetTaskSession(ctx, fixture.sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, after.State)
	require.Zero(t, repo.repositoryReads, "repositories were resolved after the move")
}

// A caller that read the session before a move still names the source
// repository, whose credentials must not be used in the destination.
func TestTransferResumeRefusesSessionReadBeforeMove(t *testing.T) {
	ctx := context.Background()
	fixture := newExecutorMissingCheckoutRecoveryFixture(t, "stale-session")
	session, err := fixture.taskRepo.GetTaskSession(ctx, fixture.sessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateWaitingForInput
	session.AgentProfileID, session.ExecutorID = "profile-recovery", models.ExecutorIDWorktree
	session.RepositoryID = fixture.repositoryID
	require.NoError(t, fixture.taskRepo.UpdateTaskSession(ctx, session))
	_, err = fixture.taskRepo.DB().ExecContext(ctx, `UPDATE task_sessions SET repository_id = 'repo-moved' WHERE id = ?`, fixture.sessionID)
	require.NoError(t, err)
	repo := &moveOnTaskLoadRepository{Repository: fixture.taskRepo}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	_, err = exec.ResumeSession(ctx, session, true)
	require.ErrorIs(t, err, ErrTaskMovedBeforeLaunch)
	require.Zero(t, repo.repositoryReads, "repositories were resolved for a stale session")

	_, _, err = exec.HoldTaskForSession(ctx, session)
	require.ErrorIs(t, err, ErrTaskMovedBeforeLaunch)
	reservations := func() (count int) {
		require.NoError(t, fixture.taskRepo.DB().QueryRow(`SELECT COUNT(*) FROM task_runtime_creations`).Scan(&count))
		return count
	}
	require.Zero(t, reservations(), "a refused session kept its reservation")
	current, err := fixture.taskRepo.GetTaskSession(ctx, fixture.sessionID)
	require.NoError(t, err)
	_, release, err := exec.HoldTaskForSession(ctx, current)
	require.NoError(t, err)
	require.Equal(t, 1, reservations())
	release()
	require.Zero(t, reservations())
}

// A session prepared from a task read before a move would join the destination
// with the source workspace's credentials.
func TestTransferPrepareSessionRefusesTaskReadBeforeMove(t *testing.T) {
	ctx := context.Background()
	fixture := newExecutorMissingCheckoutRecoveryFixture(t, "stale-prepare")
	model, err := fixture.taskRepo.GetTask(ctx, fixture.taskID)
	require.NoError(t, err)
	stale := model.ToAPI()
	require.NoError(t, fixture.taskRepo.CreateWorkspace(ctx, &models.Workspace{ID: "workspace-moved", Name: "Moved"}))
	_, err = fixture.taskRepo.DB().ExecContext(ctx, `UPDATE tasks SET workspace_id = 'workspace-moved' WHERE id = ?`, fixture.taskID)
	require.NoError(t, err)
	before, err := fixture.taskRepo.ListTaskSessions(ctx, fixture.taskID)
	require.NoError(t, err)
	exec := newTestExecutor(t, &mockAgentManager{}, fixture.taskRepo)
	_, err = exec.PrepareSession(ctx, stale, "profile-recovery", "", "", "")
	require.ErrorIs(t, err, ErrTaskMovedBeforeLaunch)
	after, err := fixture.taskRepo.ListTaskSessions(ctx, fixture.taskID)
	require.NoError(t, err)
	require.Len(t, after, len(before))
}

// Only the resume attempt may cancel an agent start that outlives the resume.
func TestUnheldContextOutlivesNestedHolds(t *testing.T) {
	attempt, cancelAttempt := context.WithCancel(context.Background())
	outer, releaseOuter := context.WithCancel(attempt)
	outer = withUnheldContext(outer, attempt)
	inner, releaseInner := context.WithCancel(outer)
	type key struct{}
	inner = context.WithValue(withUnheldContext(inner, outer), key{}, "kept")
	releaseInner()
	releaseOuter()
	require.Error(t, inner.Err())
	unheld, cancelUnheld := context.WithCancel(UnheldContext(inner))
	defer cancelUnheld()
	require.NoError(t, unheld.Err())
	require.Equal(t, "kept", unheld.Value(key{}))
	cancelAttempt()
	<-unheld.Done()
}

// History continuation and fresh starts commit the generation of the new
// conversation after the launch has returned.
func TestLaunchOwnerOutlivesTheHoldOfItsResume(t *testing.T) {
	attempt, cancelAttempt := context.WithCancel(context.Background())
	fixture := newExecutorMissingCheckoutRecoveryFixture(t, "launch-owner")
	runExecutorRecoveryGit(t, fixture.repositoryPath, "worktree", "add", fixture.worktreePath, fixture.branch)
	session, err := fixture.taskRepo.GetTaskSession(attempt, fixture.sessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateWaitingForInput
	session.AgentProfileID, session.ExecutorID = "profile-recovery", models.ExecutorIDWorktree
	require.NoError(t, fixture.taskRepo.UpdateTaskSession(attempt, session))
	var launch context.Context
	exec := newTestExecutor(t, &mockAgentManager{
		launchAgentFunc: func(ctx context.Context, _ *LaunchAgentRequest) (*LaunchAgentResponse, error) {
			launch = ctx
			return &LaunchAgentResponse{AgentExecutionID: "execution", Status: v1.AgentStatusStarting}, nil
		},
	}, fixture.taskRepo)
	exec.SetSelectedWorktreeRecoveryAdmission(fixture.manager.AdmitRecovery)
	_, err = exec.ResumeSession(attempt, session, true)
	require.NoError(t, err)
	require.NotNil(t, launch)
	require.Error(t, launch.Err(), "the hold has ended")
	require.NoError(t, runtimeapi.LaunchOwner(launch).Err())
	cancelAttempt()
	require.Error(t, runtimeapi.LaunchOwner(launch).Err(), "the attempt still ends its launch")
}
