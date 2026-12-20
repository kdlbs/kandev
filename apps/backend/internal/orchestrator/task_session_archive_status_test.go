package orchestrator

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

type archiveRestoreProbe struct {
	*mockAgentManager
	restoreCalls atomic.Int32
	restoreErr   error
}

func (p *archiveRestoreProbe) EnsureWorkspaceExecutionForSession(context.Context, string, string) error {
	p.restoreCalls.Add(1)
	return p.restoreErr
}

func TestGetTaskSessionStatus_ArchivedTaskDisablesRecovery(t *testing.T) {
	for _, test := range []struct {
		name          string
		sessionState  models.TaskSessionState
		errorMessage  string
		resumeToken   string
		resumable     bool
		runningStatus string
	}{
		{
			name: "archive cancelled without runtime row", sessionState: models.TaskSessionStateCancelled,
			errorMessage: models.SessionArchiveCancelReason,
		},
		{
			name: "retained resumable runtime", sessionState: models.TaskSessionStateWaitingForInput,
			resumeToken: "acp-session", resumable: true, runningStatus: "ready",
		},
		{
			name: "ordinary cancellation", sessionState: models.TaskSessionStateCancelled,
			errorMessage: "user stopped the session",
		},
		{name: "completed session", sessionState: models.TaskSessionStateCompleted},
		{
			name: "stopping runtime", sessionState: models.TaskSessionStateStarting,
			runningStatus: "stopping",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedTaskAndSession(t, repo, "task-archive", "session-archive", test.sessionState)

			if err := repo.ArchiveTask(ctx, "task-archive"); err != nil {
				t.Fatalf("archive task: %v", err)
			}
			session, err := repo.GetTaskSession(ctx, "session-archive")
			require.NoError(t, err)
			session.ErrorMessage = test.errorMessage
			require.NoError(t, repo.UpdateTaskSession(ctx, session))
			if test.resumeToken != "" || test.runningStatus != "" {
				now := time.Now().UTC()
				require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
					ID: "running-archive", SessionID: session.ID, TaskID: session.TaskID,
					Status: test.runningStatus, Resumable: test.resumable, ResumeToken: test.resumeToken,
					CreatedAt: now, UpdatedAt: now,
				}))
			}

			manager := &archiveRestoreProbe{mockAgentManager: &mockAgentManager{repoForExecutionLookup: repo}}
			svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
			svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))

			resp, err := svc.GetTaskSessionStatus(ctx, "task-archive", "session-archive")
			require.NoError(t, err)
			require.Equal(t, string(test.sessionState), resp.State)
			require.False(t, resp.IsAgentRunning)
			require.False(t, resp.IsResumable)
			require.False(t, resp.NeedsResume)
			require.False(t, resp.NeedsWorkspaceRestore)
			require.Equal(t, resumeReasonTaskArchived, resp.ResumeReason)
			require.Equal(t, int32(0), manager.restoreCalls.Load())
		})
	}
}

func TestRecoverSession_ArchivedTaskDoesNotClearResumeToken(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-archive", "session-archive", models.TaskSessionStateWaitingForInput)
	now := time.Now().UTC()
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "running-archive", SessionID: "session-archive", TaskID: "task-archive",
		Status: "ready", Resumable: true, ResumeToken: "acp-session",
		CreatedAt: now, UpdatedAt: now,
	}))
	require.NoError(t, repo.ArchiveTask(ctx, "task-archive"))

	manager := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
	svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))

	_, err := svc.RecoverSession(ctx, "task-archive", "session-archive", "fresh_start")
	require.Error(t, err)
	require.True(t, errors.Is(err, executor.ErrTaskArchived), "expected archived sentinel, got %v", err)

	running, err := repo.GetExecutorRunningBySessionID(ctx, "session-archive")
	require.NoError(t, err)
	require.NotNil(t, running)
	require.Equal(t, "acp-session", running.ResumeToken)
}

func TestLaunchRestoreWorkspace_ArchivedTask(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-archive", "session-archive", models.TaskSessionStateCompleted)
	require.NoError(t, repo.ArchiveTask(ctx, "task-archive"))

	manager := &archiveRestoreProbe{mockAgentManager: &mockAgentManager{}}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)

	_, err := svc.launchRestoreWorkspace(ctx, &LaunchSessionRequest{
		TaskID: "task-archive", SessionID: "session-archive", Intent: IntentRestoreWorkspace,
	})
	require.Error(t, err)
	require.True(t, errors.Is(err, executor.ErrTaskArchived), "expected archived sentinel, got %v", err)
	require.Equal(t, int32(0), manager.restoreCalls.Load())
}

func TestLaunchRestoreWorkspace_CleanupAdmissionReturnsArchivedConflict(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-cleanup-conflict", "session-cleanup-conflict", models.TaskSessionStateCompleted)
	manager := &archiveRestoreProbe{
		mockAgentManager: &mockAgentManager{},
		restoreErr:       executor.ErrTaskCleanupActive,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)

	_, err := svc.launchRestoreWorkspace(ctx, &LaunchSessionRequest{
		TaskID: "task-cleanup-conflict", SessionID: "session-cleanup-conflict", Intent: IntentRestoreWorkspace,
	})
	if !errors.Is(err, executor.ErrTaskArchived) {
		t.Fatalf("cleanup admission error = %v, want the archived task conflict", err)
	}
	if manager.restoreCalls.Load() != 1 {
		t.Fatalf("workspace restore calls = %d, want 1", manager.restoreCalls.Load())
	}
}

func TestEnsureWorkspaceExecutionForRestore_PreservesProjectionErrorAfterArchive(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-projection-conflict", "session-projection-conflict", models.TaskSessionStateCompleted)
	require.NoError(t, repo.ArchiveTask(ctx, "task-projection-conflict"))

	projectionErr := &agentruntime.WorkspaceRecoveryProjectionError{Stamp: "recovery-stamp", Stale: true}
	manager := &archiveRestoreProbe{
		mockAgentManager: &mockAgentManager{},
		restoreErr:       projectionErr,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)

	err := svc.ensureWorkspaceExecutionForRestore(ctx, "task-projection-conflict", "session-projection-conflict")
	var recoveryErr *ManagedCloneRelocationRecoveryError
	require.ErrorAs(t, err, &recoveryErr)
	require.Equal(t, projectionErr.Stamp, recoveryErr.Stamp)
	require.Equal(t, projectionErr.Stale, recoveryErr.Stale)
	require.False(t, errors.Is(err, executor.ErrTaskArchived), "projection failure must not be hidden as an archived conflict")
}
