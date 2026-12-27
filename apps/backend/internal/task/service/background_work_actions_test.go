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

type mockWakeupHoldActionDispatcher struct {
	allowed []string
	resumed []string
	err     error
}

func (m *mockWakeupHoldActionDispatcher) ExecuteBackgroundWorkAction(
	context.Context,
	string,
	streams.BackgroundWorkActionRequest,
) (streams.BackgroundWorkActionResponse, error) {
	return streams.BackgroundWorkActionResponse{}, m.err
}

func (m *mockWakeupHoldActionDispatcher) AllowWakeups(
	_ context.Context,
	sessionID, revision string,
) error {
	m.allowed = append(m.allowed, sessionID+":"+revision)
	return m.err
}

func (m *mockWakeupHoldActionDispatcher) ResumeBlockedWakeup(
	_ context.Context,
	sessionID, revision string,
) error {
	m.resumed = append(m.resumed, sessionID+":"+revision)
	return m.err
}

func TestWakeupHoldActions(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := t.Context()
	workspaceID, taskID, sessionID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{
		ID: workspaceID, Name: "Wakeup workspace", OwnerID: "owner",
	}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{
		ID: taskID, WorkspaceID: workspaceID, Title: "Task",
	}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: sessionID, TaskID: taskID, State: models.TaskSessionStateWaitingForInput,
		AgentProfileSnapshot: map[string]interface{}{"agent_name": "custom-acp"},
	}))
	dispatcher := &mockWakeupHoldActionDispatcher{}
	svc.SetWakeupHoldActionDispatcher(dispatcher)
	hold := &models.WakeupHold{Revision: "held-revision", State: models.WakeupHoldStateHeld}
	require.NoError(t, repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyWakeupHold, hold))

	allowReq := streams.BackgroundWorkActionRequest{
		Action: streams.SessionActionWakeups, WorkID: sessionID, RunID: hold.Revision, Data: "allow",
	}
	_, err := svc.ExecuteBackgroundWorkAction(ctxAs("other"), sessionID, allowReq)
	require.Error(t, err)
	owner := ctxAs("owner")
	allowed, err := svc.ExecuteBackgroundWorkAction(owner, sessionID, allowReq)
	require.NoError(t, err)
	require.True(t, allowed.Success)
	require.Equal(t, []string{sessionID + ":" + hold.Revision}, dispatcher.allowed)
	require.Empty(t, dispatcher.resumed)

	staleReq := allowReq
	staleReq.RunID = "stale-revision"
	_, err = svc.ExecuteBackgroundWorkAction(owner, sessionID, staleReq)
	require.ErrorContains(t, err, "revision")

	blockedHold := &models.WakeupHold{
		Revision: "blocked-revision",
		State:    models.WakeupHoldStateBlocked,
		Blocked:  &models.BlockedWakeupInfo{Resumable: false},
	}
	require.NoError(t, repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyWakeupHold, blockedHold))
	resumeReq := streams.BackgroundWorkActionRequest{
		Action: streams.SessionActionWakeups, WorkID: sessionID, RunID: blockedHold.Revision, Data: "resume",
	}
	resumed, err := svc.ExecuteBackgroundWorkAction(owner, sessionID, resumeReq)
	require.NoError(t, err)
	require.True(t, resumed.Success)
	require.Equal(t, []string{sessionID + ":" + blockedHold.Revision}, dispatcher.resumed)
	require.NoError(t, repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyWakeupHold, nil))
	_, err = svc.ExecuteBackgroundWorkAction(owner, sessionID, resumeReq)
	require.NoError(t, err)
	require.Len(t, dispatcher.resumed, 1, "an already-cleared hold must not dispatch a second resume")
}

func TestWakeupHoldActionUsesGenericSessionRoute(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := t.Context()
	workspaceID, taskID, sessionID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{
		ID: workspaceID, Name: "Wakeup hold workspace", OwnerID: "owner",
	}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{
		ID: taskID, WorkspaceID: workspaceID, Title: "Wakeup hold task",
	}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:                   sessionID,
		TaskID:               taskID,
		State:                models.TaskSessionStateWaitingForInput,
		AgentProfileSnapshot: map[string]interface{}{"agent_name": "custom-acp"},
		Metadata: map[string]interface{}{
			models.SessionMetaKeyWakeupHold: &models.WakeupHold{
				Revision: "hold-revision",
				State:    models.WakeupHoldStateHeld,
			},
		},
	}))

	dispatcher := &mockWakeupHoldActionDispatcher{}
	svc.SetWakeupHoldActionDispatcher(dispatcher)
	response, err := svc.ExecuteBackgroundWorkAction(ctxAs("owner"), sessionID, streams.BackgroundWorkActionRequest{
		WorkID: sessionID,
		RunID:  "hold-revision",
		Action: streams.SessionActionWakeups,
		Data:   "allow",
	})
	require.NoError(t, err)
	require.True(t, response.Success)
	require.Equal(t, "hold-revision", response.RunID)
	require.Equal(t, []string{sessionID + ":hold-revision"}, dispatcher.allowed)
}
