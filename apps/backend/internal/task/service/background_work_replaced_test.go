package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-AGENTS-BACKGROUND-WORK-010.1
func TestSettleBackgroundWorkloadsCreatedBeforeKeepsLaterAndForeignWork(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	wsID, taskID := uuid.NewString(), uuid.NewString()
	sessionID, otherID := uuid.NewString(), uuid.NewString()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "WS"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: wsID, Title: "Task"}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: otherID, TaskID: taskID}))
	record := func(session, workID string) {
		t.Helper()
		require.NoError(t, svc.RecordBackgroundWorkloadObservation(ctx, streams.WorkloadRunObservation{
			WorkID: workID, Kind: streams.WorkloadKindSubagent, State: streams.RunStateRunning,
		}, taskID, session))
	}
	record(sessionID, "old")
	record(otherID, "foreign")
	time.Sleep(10 * time.Millisecond)
	cutoff := time.Now().UTC()
	time.Sleep(10 * time.Millisecond)
	record(sessionID, "new")

	settled, err := svc.SettleBackgroundWorkloadsCreatedBefore(ctx, sessionID, cutoff)

	require.NoError(t, err)
	require.Len(t, settled, 1)
	require.Equal(t, "old", settled[0].WorkID)
	require.Equal(t, streams.RunStateEnded, settled[0].State)
	require.Nil(t, settled[0].ExitCode, "replacement settlement must not fabricate an exit code")
	open, err := svc.SettleOpenBackgroundWorkloads(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, open, 1)
	require.Equal(t, "new", open[0].WorkID)
	foreign, err := svc.SettleOpenBackgroundWorkloads(ctx, otherID)
	require.NoError(t, err)
	require.Len(t, foreign, 1)
}
