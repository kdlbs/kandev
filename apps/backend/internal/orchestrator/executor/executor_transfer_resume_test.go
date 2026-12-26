package executor

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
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
