package backendapp

import (
	"context"
	"testing"

	client "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

type sshObservationManager struct {
	stubAgentManager
	status     *client.GitStatusResult
	duringRead func()
}

func (m *sshObservationManager) GetExecutionIDForSession(context.Context, string) (string, error) {
	return "exec", nil
}
func (m *sshObservationManager) GetGitStatusFresh(ctx context.Context, _ string) (*client.GitStatusResult, error) {
	if m.duringRead != nil {
		m.duringRead()
	}
	return m.status, ctx.Err()
}

// @covers AC-EXECUTORS-REPOSITORY-BRANCH-003.1 AC-EXECUTORS-REPOSITORY-BRANCH-003.3
func TestSSHCloneWiring(t *testing.T) {
	ctx := t.Context()
	repo := newMaterializerRepo(t)
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws", Name: "Workspace"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task", WorkspaceID: "ws", Title: "Task"}))
	require.NoError(t, repo.CreateRepository(ctx, &models.Repository{ID: "repo", WorkspaceID: "ws", Name: "repo"}))
	require.NoError(t, repo.CreateTaskRepository(ctx, &models.TaskRepository{TaskID: "task", RepositoryID: "repo", BaseBranch: "main"}))
	require.NoError(t, repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID:           "env",
		TaskID:       "task",
		ExecutorType: "ssh",
		Status:       models.TaskEnvironmentStatusReady,
		Repos: []*models.TaskEnvironmentRepo{{ID: "slot",
			RepositoryID: "repo",
			BranchSlug:   "main"}},
	}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:                "session",
		TaskID:            "task",
		TaskEnvironmentID: "env",
		State:             models.TaskSessionStateRunning,
	}))
	running := &models.ExecutorRunning{SessionID: "session", TaskID: "task", AgentExecutionID: "exec", Runtime: "ssh", Status: "ready", WorktreeBranch: "intent"}
	require.NoError(t, repo.UpsertExecutorRunning(ctx, running))
	mgr := &sshObservationManager{}
	svc := orchestrator.NewService(orchestrator.DefaultServiceConfig(), nil, mgr, nil, repo, nil, nil, nil, newTestLogger())
	session, err := repo.GetTaskSession(ctx, "session")
	require.NoError(t, err)
	for _, status := range []*client.GitStatusResult{
		nil, {Success: true, Branch: "HEAD", HeadCommit: "head"}, {Success: true, Branch: "other", HeadCommit: "head", IsSubmodule: true},
		{Success: true, Branch: "other", HeadCommit: "head", RepositoryName: "wrong"},
		{Success: true, Branch: "other", HeadCommit: "head", StatusState: "unavailable"},
	} {
		mgr.status = status
		require.Nil(t, svc.RecoverSSHClone(ctx, session))
	}
	mgr.status = &client.GitStatusResult{Success: true, Branch: "feature/actual", HeadCommit: "head", StatusState: "ready", FilesComplete: true, DetailState: "pending"}
	cancelled, cancel := context.WithCancel(ctx)
	mgr.duringRead = cancel
	require.Nil(t, svc.RecoverSSHClone(cancelled, session))
	mgr.duringRead = func() {
		running.AgentExecutionID = "replacement"
		require.NoError(t, repo.UpsertExecutorRunning(ctx, running))
	}
	require.Nil(t, svc.RecoverSSHClone(ctx, session))
	rows, err := repo.ListTaskSessionWorktrees(ctx, "session")
	require.NoError(t, err)
	require.Empty(t, rows[0].WorktreeBranch)
	running.AgentExecutionID = "exec"
	require.NoError(t, repo.UpsertExecutorRunning(ctx, running))
	mgr.duringRead = nil
	recovered := svc.RecoverSSHClone(ctx, session)
	require.NotNil(t, recovered)
	require.Equal(t, "feature/actual", recovered.Worktrees[0].WorktreeBranch)
	require.NoError(t, repo.UpdateTaskSessionWorktreeBranch(ctx, "session", ""))
	session, err = repo.GetTaskSession(ctx, "session")
	require.NoError(t, err)
	mgr.duringRead = func() { require.NoError(t, repo.UpdateTaskSessionWorktreeBranch(ctx, "session", "feature/newer")) }
	current := svc.RecoverSSHClone(ctx, session)
	require.NotNil(t, current)
	require.Equal(t, "feature/newer", current.Worktrees[0].WorktreeBranch)
}
