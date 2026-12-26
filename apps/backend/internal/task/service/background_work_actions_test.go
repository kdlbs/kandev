package service

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

type mockActionDispatcher struct {
	mu         sync.Mutex
	dispatched []streams.BackgroundWorkActionRequest
	err        error
	resp       streams.BackgroundWorkActionResponse
}

func (m *mockActionDispatcher) ExecuteBackgroundWorkAction(
	_ context.Context,
	_ string,
	req streams.BackgroundWorkActionRequest,
) (streams.BackgroundWorkActionResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dispatched = append(m.dispatched, req)
	if m.err != nil {
		return m.resp, m.err
	}
	return m.resp, nil
}

func testActionCapabilities(action streams.WorkloadActionKind) streams.WorkloadCapabilities {
	return streams.WorkloadCapabilities{
		Discovery: "snapshot",
		Actions: map[streams.WorkloadActionKind]streams.ActionCapability{
			action: {Supported: true, Available: true},
		},
	}
}

func TestBackgroundWorkActionAuthorization(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	wsID := uuid.New().String()
	taskID := uuid.New().String()
	sessionID := uuid.New().String()
	workID := uuid.New().String()

	_ = repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "A Workspace", OwnerID: "user-a"})
	_ = repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: wsID, Title: "Task"})
	_ = repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID})

	now := time.Now().UTC()
	obs := streams.WorkloadRunObservation{
		SessionID:    sessionID,
		WorkID:       workID,
		Kind:         streams.WorkloadKindShell,
		Title:        "npm test",
		Capabilities: testActionCapabilities(streams.WorkloadActionStop),
		State:        streams.RunStateRunning,
		StartedAt:    &now,
	}
	_ = svc.RecordBackgroundWorkloadObservation(ctx, obs, taskID, sessionID)

	dispatcher := &mockActionDispatcher{
		resp: streams.BackgroundWorkActionResponse{
			Success: true,
			WorkID:  workID,
			Action:  streams.WorkloadActionStop,
		},
	}
	svc.SetBackgroundWorkActionDispatcher(dispatcher)

	// Unauthorized user access is denied
	otherCtx := ctxAs("user-b")
	_, err := svc.ExecuteBackgroundWorkAction(otherCtx, sessionID, streams.BackgroundWorkActionRequest{
		WorkID: workID,
		Action: streams.WorkloadActionStop,
	})
	require.Error(t, err)
	require.Empty(t, dispatcher.dispatched)

	require.NoError(t, repo.UpsertWorkspaceMember(ctx, &models.WorkspaceMember{
		WorkspaceID: wsID, UserID: "reader", Role: "viewer",
	}))
	reader := ctxAs("reader")
	rows, err := svc.ListBackgroundWorkloads(reader, sessionID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	_, err = svc.ExecuteBackgroundWorkAction(reader, sessionID, streams.BackgroundWorkActionRequest{
		WorkID: workID, Action: streams.WorkloadActionStop,
	})
	require.Error(t, err)
	require.Empty(t, dispatcher.dispatched)

	ownerCtx := ctxAs("user-a")
	for _, req := range []streams.BackgroundWorkActionRequest{
		{WorkID: workID, Action: streams.WorkloadActionWriteInput},
		{WorkID: workID, Action: streams.WorkloadActionStop, RunID: "missing"},
	} {
		_, err = svc.ExecuteBackgroundWorkAction(ownerCtx, sessionID, req)
		require.Error(t, err)
		require.Empty(t, dispatcher.dispatched)
	}
	resp, err := svc.ExecuteBackgroundWorkAction(ownerCtx, sessionID, streams.BackgroundWorkActionRequest{
		WorkID: workID,
		Action: streams.WorkloadActionStop,
	})
	require.NoError(t, err)
	require.True(t, resp.Success)
	require.Len(t, dispatcher.dispatched, 1)
}

func TestBackgroundWorkActionStaleRun(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	wsID := uuid.New().String()
	taskID := uuid.New().String()
	sessionID := uuid.New().String()
	workID := uuid.New().String()

	_ = repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "Workspace"})
	_ = repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: wsID, Title: "Task"})
	_ = repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID})

	now := time.Now().UTC()
	obs := streams.WorkloadRunObservation{
		SessionID:  sessionID,
		WorkID:     workID,
		Kind:       streams.WorkloadKindShell,
		Title:      "finished command",
		State:      streams.RunStateCompleted,
		StartedAt:  &now,
		FinishedAt: &now,
	}
	_ = svc.RecordBackgroundWorkloadObservation(ctx, obs, taskID, sessionID)

	dispatcher := &mockActionDispatcher{
		resp: streams.BackgroundWorkActionResponse{
			Success: true,
			WorkID:  workID,
			Action:  streams.WorkloadActionStop,
		},
	}
	svc.SetBackgroundWorkActionDispatcher(dispatcher)

	// Action on completed/stale workload fails
	_, err := svc.ExecuteBackgroundWorkAction(ctx, sessionID, streams.BackgroundWorkActionRequest{
		WorkID: workID,
		Action: streams.WorkloadActionStop,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "not running")
	require.Empty(t, dispatcher.dispatched)
}

func TestBackgroundWorkActionReceiptReplay(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	wsID := uuid.New().String()
	taskID := uuid.New().String()
	sessionID := uuid.New().String()
	workID := uuid.New().String()
	opID := uuid.New().String()

	_ = repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "Workspace"})
	_ = repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: wsID, Title: "Task"})
	_ = repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID})

	now := time.Now().UTC()
	obs := streams.WorkloadRunObservation{
		SessionID:    sessionID,
		WorkID:       workID,
		Kind:         streams.WorkloadKindShell,
		Title:        "running job",
		Capabilities: testActionCapabilities(streams.WorkloadActionStop),
		State:        streams.RunStateRunning,
		StartedAt:    &now,
	}
	_ = svc.RecordBackgroundWorkloadObservation(ctx, obs, taskID, sessionID)

	dispatcher := &mockActionDispatcher{
		resp: streams.BackgroundWorkActionResponse{
			Success: true,
			WorkID:  workID,
			Action:  streams.WorkloadActionStop,
		},
	}
	svc.SetBackgroundWorkActionDispatcher(dispatcher)

	// 1. First execution creates receipt
	resp1, err := svc.ExecuteBackgroundWorkAction(ctx, sessionID, streams.BackgroundWorkActionRequest{
		WorkID:      workID,
		Action:      streams.WorkloadActionStop,
		OperationID: opID,
	})
	require.NoError(t, err)
	require.True(t, resp1.Success)
	require.Len(t, dispatcher.dispatched, 1)

	// 2. Replay with same OperationID returns recorded receipt without redispatching
	resp2, err := svc.ExecuteBackgroundWorkAction(ctx, sessionID, streams.BackgroundWorkActionRequest{
		WorkID:      workID,
		Action:      streams.WorkloadActionStop,
		OperationID: opID,
	})
	require.NoError(t, err)
	require.True(t, resp2.Success)
	require.Len(t, dispatcher.dispatched, 1, "dispatcher should NOT be called again on replay")

	// 3. Conflict: same OperationID with different workID is rejected
	_, err = svc.ExecuteBackgroundWorkAction(ctx, sessionID, streams.BackgroundWorkActionRequest{
		WorkID:      "different-work-id",
		Action:      streams.WorkloadActionStop,
		OperationID: opID,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "conflict")
}

func TestBackgroundWorkInputUncertain(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	wsID := uuid.New().String()
	taskID := uuid.New().String()
	sessionID := uuid.New().String()
	workID := uuid.New().String()

	_ = repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "Workspace"})
	_ = repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: wsID, Title: "Task"})
	_ = repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID})

	now := time.Now().UTC()
	obs := streams.WorkloadRunObservation{
		SessionID:    sessionID,
		WorkID:       workID,
		Kind:         streams.WorkloadKindShell,
		Title:        "stdin job",
		Capabilities: testActionCapabilities(streams.WorkloadActionWriteInput),
		State:        streams.RunStateRunning,
		StartedAt:    &now,
	}
	_ = svc.RecordBackgroundWorkloadObservation(ctx, obs, taskID, sessionID)

	// 1. Input exceeding 64KB is rejected immediately
	largeInput := strings.Repeat("x", 65*1024)
	_, err := svc.ExecuteBackgroundWorkAction(ctx, sessionID, streams.BackgroundWorkActionRequest{
		WorkID: workID,
		Action: streams.WorkloadActionWriteInput,
		Data:   largeInput,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "exceeds 64KB")

	// 2. Timeout marks uncertain receipt
	dispatcher := &mockActionDispatcher{
		err: context.DeadlineExceeded,
	}
	svc.SetBackgroundWorkActionDispatcher(dispatcher)

	opID := uuid.New().String()
	_, err = svc.ExecuteBackgroundWorkAction(ctx, sessionID, streams.BackgroundWorkActionRequest{
		WorkID:      workID,
		Action:      streams.WorkloadActionWriteInput,
		Data:        "normal input",
		OperationID: opID,
	})
	require.Error(t, err)

	receipt, err := repo.GetBackgroundActionReceipt(ctx, sessionID, opID)
	require.NoError(t, err)
	require.NotNil(t, receipt)
	require.True(t, receipt.Uncertain)
	require.Equal(t, "failed", receipt.Status)
}

func TestBackgroundWorkActionWakeupScope(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := t.Context()
	ws, task, id := uuid.NewString(), uuid.NewString(), uuid.NewString()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: ws, Name: "Wakeup workspace", OwnerID: "owner"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: task, WorkspaceID: ws, Title: "Task"}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: id, TaskID: task, State: models.TaskSessionStateWaitingForInput, AgentProfileSnapshot: map[string]interface{}{"agent_name": "opencode-acp"}}))
	dispatch := &mockActionDispatcher{resp: streams.BackgroundWorkActionResponse{Success: true, Wakeups: "available"}}
	svc.SetBackgroundWorkActionDispatcher(dispatch)
	req := streams.BackgroundWorkActionRequest{Action: streams.SessionActionWakeups, WorkID: id, RunID: "stop", Data: "inspect"}
	_, err := svc.ExecuteBackgroundWorkAction(ctxAs("other"), id, req)
	require.Error(t, err)
	owner := ctxAs("owner")
	res, err := svc.ExecuteBackgroundWorkAction(owner, id, req)
	require.NoError(t, err)
	require.Equal(t, "none", res.Wakeups)
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{ID: "turn", TaskID: task, TaskSessionID: id, StartedAt: time.Now()}))
	require.NoError(t, repo.CompleteTurn(ctx, "turn"))
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{ID: "stop", TaskID: task, TaskSessionID: id, TurnID: "turn", AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeStatus, Content: "cancelled", Metadata: map[string]interface{}{"cancelled": true}}))
	res, err = svc.ExecuteBackgroundWorkAction(owner, id, req)
	require.NoError(t, err)
	require.Equal(t, "available", res.Wakeups)
	req.Data = "interrupt"
	_, err = svc.ExecuteBackgroundWorkAction(owner, id, req)
	require.Error(t, err)
	req.Data = "paused"
	req.RunID = "old"
	res, err = svc.ExecuteBackgroundWorkAction(owner, id, req)
	require.NoError(t, err)
	require.False(t, res.Success)
	require.Len(t, dispatch.dispatched, 1)
	req.RunID = "stop"
	dispatch.resp.Wakeups = "paused"
	paused, err := svc.ExecuteBackgroundWorkAction(owner, id, req)
	require.NoError(t, err)
	require.True(t, paused.Success)
	require.NotEqual(t, req.RunID, paused.RunID)
	stale, err := svc.ExecuteBackgroundWorkAction(owner, id, req)
	require.NoError(t, err)
	require.False(t, stale.Success)
	require.Len(t, dispatch.dispatched, 2)
	req.RunID = paused.RunID
	req.Data = "enabled"
	dispatch.resp.Wakeups = "available"
	resumed, err := svc.ExecuteBackgroundWorkAction(owner, id, req)
	require.NoError(t, err)
	require.True(t, resumed.Success)
	require.NotEqual(t, paused.RunID, resumed.RunID)
}
