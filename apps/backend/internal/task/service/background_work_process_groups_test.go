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

type mockTurnProcessGroupDispatcher struct {
	mockActionDispatcher
	listRequest  streams.TurnProcessGroupListRequest
	listResponse streams.TurnProcessGroupListResponse
	listErr      error
}

func (m *mockTurnProcessGroupDispatcher) ListTurnProcessGroups(
	_ context.Context,
	_ string,
	req streams.TurnProcessGroupListRequest,
) (streams.TurnProcessGroupListResponse, error) {
	m.listRequest = req
	return m.listResponse, m.listErr
}

func TestListTurnProcessGroupsRequiresActiveHold(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	workspaceID, taskID, sessionID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{
		ID: workspaceID, Name: "Workspace", OwnerID: "owner",
	}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{
		ID: taskID, WorkspaceID: workspaceID, Title: "Task",
	}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: sessionID, TaskID: taskID,
	}))

	dispatcher := &mockTurnProcessGroupDispatcher{
		listResponse: streams.TurnProcessGroupListResponse{
			Status: streams.TurnProcessGroupListKnown,
			Groups: []streams.TurnProcessGroup{{Handle: "opaque", Command: "sleep 30", StopAvailable: true}},
		},
	}
	svc.SetBackgroundWorkActionDispatcher(dispatcher)
	owner := ctxAs("owner")

	result, err := svc.ListTurnProcessGroups(owner, sessionID)
	require.NoError(t, err)
	require.Equal(t, streams.TurnProcessGroupListNotApplicable, result.Status)
	require.Empty(t, dispatcher.listRequest.Candidates)

	startedAt := time.Now().UTC().Add(-time.Minute)
	require.NoError(t, repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyWakeupHold, &models.WakeupHold{
		Revision: "held-revision", TurnID: "turn-1", TurnStartedAt: startedAt, State: models.WakeupHoldStateHeld,
	}))
	workID := uuid.NewString()
	require.NoError(t, svc.RecordBackgroundWorkloadObservation(ctx, streams.WorkloadRunObservation{
		SessionID: sessionID,
		WorkID:    workID,
		Kind:      streams.WorkloadKindShell,
		Title:     "sleep 30",
		Command:   "sleep 30",
		State:     streams.RunStateRunning,
		StartedAt: &startedAt,
	}, taskID, sessionID))
	missingTimestampWorkID := uuid.NewString()
	require.NoError(t, svc.RecordBackgroundWorkloadObservation(ctx, streams.WorkloadRunObservation{
		SessionID:    sessionID,
		WorkID:       missingTimestampWorkID,
		Kind:         streams.WorkloadKindShell,
		Title:        "sleep 31",
		Command:      "sleep 31",
		State:        streams.RunStateRunning,
		OriginTurnID: "turn-1",
	}, taskID, sessionID))
	laterReportedStart := startedAt.Add(time.Second)
	sameTurnWorkID := uuid.NewString()
	require.NoError(t, svc.RecordBackgroundWorkloadObservation(ctx, streams.WorkloadRunObservation{
		SessionID:    sessionID,
		WorkID:       sameTurnWorkID,
		Kind:         streams.WorkloadKindShell,
		Title:        "sleep 32",
		Command:      "sleep 32",
		State:        streams.RunStateRunning,
		StartedAt:    &laterReportedStart,
		OriginTurnID: "turn-1",
	}, taskID, sessionID))

	result, err = svc.ListTurnProcessGroups(owner, sessionID)
	require.NoError(t, err)
	require.Equal(t, streams.TurnProcessGroupListKnown, result.Status)
	require.Equal(t, "held-revision", result.HoldRevision)
	require.Len(t, result.Groups, 1)
	require.Equal(t, startedAt, dispatcher.listRequest.TurnStartedAt)
	require.ElementsMatch(t, []streams.TurnProcessGroupMatchCandidate{
		{WorkID: workID, Command: "sleep 30", StartedAt: startedAt},
		{WorkID: missingTimestampWorkID, Command: "sleep 31", StartedAt: startedAt},
		{WorkID: sameTurnWorkID, Command: "sleep 32", StartedAt: startedAt},
	}, dispatcher.listRequest.Candidates)

	require.NoError(t, repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyWakeupHold, &models.WakeupHold{
		Revision: "new-revision", TurnStartedAt: startedAt, State: models.WakeupHoldStateBlocked,
	}))
	result, err = svc.ListTurnProcessGroups(owner, sessionID)
	require.NoError(t, err)
	require.Equal(t, "new-revision", result.HoldRevision)
}

func TestStopTurnProcessGroupActionRequiresCurrentHoldAndRecordsReceipt(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	workspaceID, taskID, sessionID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{
		ID: workspaceID, Name: "Workspace", OwnerID: "owner",
	}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{
		ID: taskID, WorkspaceID: workspaceID, Title: "Task",
	}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: sessionID, TaskID: taskID,
	}))
	require.NoError(t, repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyWakeupHold, &models.WakeupHold{
		Revision: "current-revision", TurnStartedAt: time.Now().UTC(), State: models.WakeupHoldStateHeld,
	}))

	dispatcher := &mockTurnProcessGroupDispatcher{
		mockActionDispatcher: mockActionDispatcher{
			resp: streams.BackgroundWorkActionResponse{Success: true, Action: streams.WorkloadActionStop},
		},
	}
	svc.SetBackgroundWorkActionDispatcher(dispatcher)
	owner := ctxAs("owner")
	handle := "opaque-handle"
	req := streams.BackgroundWorkActionRequest{
		WorkID:      "turn-process-group:" + handle,
		RunID:       "current-revision",
		Action:      streams.WorkloadActionStop,
		Data:        streams.TurnProcessGroupStopData(handle),
		OperationID: uuid.NewString(),
	}

	stale := req
	stale.RunID = "stale-revision"
	_, err := svc.ExecuteBackgroundWorkAction(owner, sessionID, stale)
	require.ErrorContains(t, err, "hold revision changed")
	require.Empty(t, dispatcher.dispatched)

	response, err := svc.ExecuteBackgroundWorkAction(owner, sessionID, req)
	require.NoError(t, err)
	require.True(t, response.Success)
	require.Equal(t, req, dispatcher.dispatched[0])

	receipt, err := repo.GetBackgroundActionReceipt(ctx, sessionID, req.OperationID)
	require.NoError(t, err)
	require.NotNil(t, receipt)
	require.Equal(t, req.WorkID, receipt.WorkloadID)
	require.Equal(t, string(streams.WorkloadActionStop), receipt.Action)
	require.Equal(t, "success", receipt.Status)
}
