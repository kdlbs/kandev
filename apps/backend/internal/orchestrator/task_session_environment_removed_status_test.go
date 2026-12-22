package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// A reset deletes the environment an idle session is bound to. Opening that
// session must not try to resume or restore it into the deleted environment.
func TestGetTaskSessionStatus_RemovedEnvironmentDisablesRecovery(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-reset", "session-reset", models.TaskSessionStateWaitingForInput)
	session, err := repo.GetTaskSession(ctx, "session-reset")
	require.NoError(t, err)
	session.TaskEnvironmentID = "env-deleted-by-reset"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	now := time.Now().UTC()
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "running-reset", SessionID: session.ID, TaskID: session.TaskID,
		Status: "ready", Resumable: true, ResumeToken: "acp-session",
		CreatedAt: now, UpdatedAt: now,
	}))

	manager := &archiveRestoreProbe{mockAgentManager: &mockAgentManager{repoForExecutionLookup: repo}}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
	svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))

	resp, err := svc.GetTaskSessionStatus(ctx, "task-reset", "session-reset")
	require.NoError(t, err)
	require.False(t, resp.AutoResumeAllowed)
	require.Equal(t, autoResumeBlockedEnvironmentRemoved, resp.AutoResumeBlockedReason)
	require.False(t, resp.NeedsResume)
	require.False(t, resp.NeedsWorkspaceRestore)
	require.Equal(t, int32(0), manager.restoreCalls.Load())
}
