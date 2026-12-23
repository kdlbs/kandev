package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/executor"
	agentruntime "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
)

func seedStoppedRemoteInspectionFixture(t *testing.T) (*Manager, *tasksqlite.Repository) {
	t.Helper()
	repo, _ := runOwnerTestRepository(t)
	ctx := context.Background()
	const (
		taskID        = "task-stopped-inspection"
		workspaceID   = "workspace-stopped-inspection"
		environmentID = "environment-stopped-inspection"
		sessionID     = "session-stopped-inspection"
		executionID   = "execution-stopped-inspection"
		incarnationID = "incarnation-stopped-inspection"
		streamID      = "stream-stopped-inspection"
		submissionID  = "submission-stopped-inspection"
	)
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: workspaceID, Name: "Stopped"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: workspaceID, Title: "Stopped"}))
	require.NoError(t, repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: environmentID, TaskID: taskID, OwnershipGeneration: 1,
		ExecutorType: string(models.ExecutorTypeSSH), ExecutorID: "executor-stopped",
		WorkspacePath: "/workspace/stopped", Status: models.TaskEnvironmentStatusReady,
	}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: sessionID, TaskID: taskID, TaskEnvironmentID: environmentID,
		QueueIncarnationID: incarnationID, AgentExecutionID: executionID,
		State: models.TaskSessionStateWaitingForInput, StartedAt: time.Now().UTC(),
	}))
	require.NoError(t, repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyAgentDeliveryRecovery,
		models.AgentDeliveryRecovery{
			Phase: models.AgentDeliveryRecoveryReconnecting, Revision: 2,
			SessionID: sessionID, AgentExecutionID: executionID,
			SubmissionID: submissionID, StreamID: streamID, IncarnationID: incarnationID,
			HarnessGeneration: 2, PromptGeneration: 1,
		}))
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: sessionID, SessionID: sessionID, TaskID: taskID, AgentExecutionID: executionID,
		Runtime: agentruntime.RuntimeSSH, Status: models.ExecutorRunningStatusStopped,
		Metadata: map[string]interface{}{
			MetadataKeyTaskEnvironmentID:         environmentID,
			MetadataKeyDeliveryStreamID:          streamID,
			MetadataKeyDeliveryIncarnationID:     incarnationID,
			MetadataKeyDeliveryHarnessGeneration: int64(2),
		},
	}))
	mgr, _ := task08ManagerWithBackend(t, &MockExecutor{name: executor.NameSSH})
	mgr.SetExecutorRunningWriter(repo)
	return mgr, repo
}

func TestStoppedRemoteOwnerInspectionRequiresIntactBindings(t *testing.T) {
	mgr, _ := seedStoppedRemoteInspectionFixture(t)
	rows, err := mgr.ListLiveRemoteExecutorsRunning(context.Background())
	require.NoError(t, err)
	require.Len(t, rows, 1, "a stopped row with pending recovery and intact bindings must be inspectable")
	row := rows[0]
	session := &models.TaskSession{
		ID: row.SessionID, TaskID: row.TaskID, TaskEnvironmentID: "environment-stopped-inspection",
	}
	recovery := models.AgentDeliveryRecovery{
		Phase: models.AgentDeliveryRecoveryReconnecting, Revision: 2,
		SessionID: row.SessionID, AgentExecutionID: row.AgentExecutionID,
		SubmissionID: "submission-stopped-inspection", StreamID: "stream-stopped-inspection",
		IncarnationID: "incarnation-stopped-inspection", HarnessGeneration: 2, PromptGeneration: 1,
	}
	require.True(t, stoppedRemoteIntactBindings(row, session, recovery))

	for _, mutate := range []struct {
		name string
		edit func(*models.ExecutorRunning)
	}{
		{name: "missing environment binding", edit: func(r *models.ExecutorRunning) {
			delete(r.Metadata, MetadataKeyTaskEnvironmentID)
		}},
		{name: "changed stream binding", edit: func(r *models.ExecutorRunning) {
			r.Metadata[MetadataKeyDeliveryStreamID] = "foreign-stream"
		}},
		{name: "changed incarnation binding", edit: func(r *models.ExecutorRunning) {
			r.Metadata[MetadataKeyDeliveryIncarnationID] = "foreign-incarnation"
		}},
		{name: "changed generation binding", edit: func(r *models.ExecutorRunning) {
			r.Metadata[MetadataKeyDeliveryHarnessGeneration] = int64(9)
		}},
	} {
		t.Run(mutate.name, func(t *testing.T) {
			edited := cloneRemoteRecoveryRecord(row)
			mutate.edit(edited)
			require.False(t, stoppedRemoteIntactBindings(edited, session, recovery),
				"mutated binding must not be inspectable")
		})
	}
}

func TestStoppedRemoteOwnerInspectionAcceptsSettledPhase(t *testing.T) {
	for _, state := range []models.TaskSessionState{
		models.TaskSessionStateWaitingForInput,
		models.TaskSessionStateRunning,
	} {
		t.Run(string(state), func(t *testing.T) {
			mgr, repo := seedStoppedRemoteInspectionFixture(t)
			ctx := context.Background()
			const (
				sessionID     = "session-stopped-inspection"
				executionID   = "execution-stopped-inspection"
				incarnationID = "incarnation-stopped-inspection"
				streamID      = "stream-stopped-inspection"
				submissionID  = "submission-stopped-inspection"
			)
			require.NoError(t, repo.SetSessionMetadataKey(ctx, sessionID,
				models.SessionMetaKeyAgentDeliveryRecovery, models.AgentDeliveryRecovery{
					Phase: models.AgentDeliveryRecoverySettled, Revision: 3,
					SessionID: sessionID, AgentExecutionID: executionID,
					SubmissionID: submissionID, StreamID: streamID, IncarnationID: incarnationID,
					HarnessGeneration: 2, PromptGeneration: 1,
				}))
			require.NoError(t, repo.UpdateTaskSessionState(ctx, sessionID, state, ""))
			rows, err := mgr.ListLiveRemoteExecutorsRunning(ctx)
			require.NoError(t, err)
			require.Len(t, rows, 1,
				"a stopped row with a settled retained owner and intact bindings must stay inspectable")
		})
	}
}

func TestCleanupStaleExecutionSkipsPendingRemoteOwner(t *testing.T) {
	repo, _ := runOwnerTestRepository(t)
	ctx := context.Background()
	row := seedRemoteAbsenceRecord(t, repo, agentruntime.RuntimeSprites, "cleanup-pending")
	backend := &MockExecutor{name: executor.NameSprites}
	mgr, _ := task08ManagerWithBackend(t, backend)
	mgr.SetExecutorRunningWriter(repo)
	t.Cleanup(func() { require.NoError(t, mgr.Stop()) })
	execution := &AgentExecution{
		ID: row.AgentExecutionID, SessionID: row.SessionID, TaskID: row.TaskID,
		RuntimeName: agentruntime.RuntimeSprites,
	}
	require.NoError(t, mgr.executionStore.Add(execution))
	mgr.queueRemoteRecovery(row, task08RemoteSnapshot(row))

	cleaned, err := mgr.CleanupStaleExecutionBySessionIDIfCurrentResult(
		ctx, row.SessionID, row.AgentExecutionID, row.UpdatedAt,
	)
	require.NoError(t, err)
	require.False(t, cleaned, "pending remote owner must not be released by stale cleanup")
	require.Empty(t, backend.stopInstanceCalls)
	_, tracked := mgr.executionStore.Get(row.AgentExecutionID)
	require.True(t, tracked, "pending owner execution handle stays tracked")
}
