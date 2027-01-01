package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	"github.com/stretchr/testify/require"
)

type monitoringTurnReader struct {
	repository.TurnRepository
	calls       int
	singleCalls int
	ids         []string
	err         error
}

type monitoringReloadReader struct {
	repository.SessionRepository
	current *models.TaskSession
	calls   int
}

type monitoringTaskFailureReader struct {
	repository.SessionRepository
	reader repository.ActiveSessionMonitoringReader
}

func (r *monitoringTaskFailureReader) ListActiveSessionMonitoring(ctx context.Context, taskID string) ([]*models.ActiveSessionMonitoring, error) {
	if taskID == "task-1" {
		return nil, errors.New("task projection unavailable")
	}
	return r.reader.ListActiveSessionMonitoring(ctx, taskID)
}

func TestMonitoringProjectionFailureIsIsolatedPerTask(t *testing.T) {
	fixture := newSweepFixture(t, 3*time.Hour)
	ctx := t.Context()
	require.NoError(t, fixture.rawRepo.CreateTask(ctx, &models.Task{
		ID: "task-2", WorkspaceID: "ws-1", WorkflowID: "wf-1", WorkflowStepID: "step-1", Title: "second task",
	}))
	require.NoError(t, fixture.rawRepo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-2", TaskID: "task-2", State: models.TaskSessionStateRunning, UpdatedAt: fixture.now.Add(-3 * time.Hour),
	}))
	fixture.svc.sessions = &monitoringTaskFailureReader{SessionRepository: fixture.svc.sessions, reader: fixture.rawRepo}
	fixture.svc.runActiveSessionSweep(ctx, fixture.now)
	events := findTaskStalledEvents(fixture.eventBus)
	require.Len(t, events, 1)
	payload, ok := events[0].Data.(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, "task-2", payload["task_id"])
}

func TestMonitoringProjectionCorruptSnapshotDoesNotNotify(t *testing.T) {
	fixture := newSweepFixture(t, 3*time.Hour)
	ctx := t.Context()
	_, err := fixture.rawRepo.DB().ExecContext(ctx,
		`UPDATE task_sessions SET agent_profile_snapshot = ? WHERE id = ?`, "[]", "session-1")
	require.NoError(t, err)
	_, err = fixture.rawRepo.ListActiveTaskSessionsByTaskID(ctx, "task-1")
	require.Error(t, err, "the full-session baseline rejects this snapshot")
	fixture.svc.runActiveSessionSweep(ctx, fixture.now)
	require.Empty(t, findTaskStalledEvents(fixture.eventBus))
}

func TestMonitoringProjectionCorruptSnapshotPreservesStallEpisode(t *testing.T) {
	fixture := newSweepFixture(t, 3*time.Hour)
	ctx := t.Context()
	fixture.svc.runActiveSessionSweep(ctx, fixture.now)
	require.Len(t, findTaskStalledEvents(fixture.eventBus), 1)
	_, err := fixture.rawRepo.DB().ExecContext(ctx,
		`UPDATE task_sessions SET agent_profile_snapshot = ? WHERE id = ?`, "[]", "session-1")
	require.NoError(t, err)
	fixture.registry.liveSessions = []string{"session-1"}
	fixture.svc.runActiveSessionSweep(ctx, fixture.now)
	fixture.registry.liveSessions = nil
	_, err = fixture.rawRepo.DB().ExecContext(ctx,
		`UPDATE task_sessions SET agent_profile_snapshot = ? WHERE id = ?`, "{}", "session-1")
	require.NoError(t, err)
	fixture.svc.runActiveSessionSweep(ctx, fixture.now)
	require.Len(t, findTaskStalledEvents(fixture.eventBus), 1)
}

func (r *monitoringReloadReader) GetTaskSession(context.Context, string) (*models.TaskSession, error) {
	r.calls++
	return r.current, nil
}

func TestMonitoringProjectionRejectsChangedSettlementOnReload(t *testing.T) {
	fixture := newSweepFixture(t, 3*time.Hour)
	now := time.Now().UTC()
	marker := models.InterruptedRecoverySettlement{Token: "original", ExpectedState: models.TaskSessionStateRunning, RecoveredUpdatedAt: now}
	replacement := marker
	replacement.Token = "replacement"
	projected := &models.ActiveSessionMonitoring{
		ID: "session-1", TaskID: "task-1", State: models.TaskSessionStateWaitingForInput, UpdatedAt: now,
		Metadata: map[string]interface{}{models.SessionMetaKeyRecoverySettlementPending: marker},
	}
	reader := &monitoringReloadReader{SessionRepository: fixture.svc.sessions, current: &models.TaskSession{
		ID: projected.ID, TaskID: projected.TaskID, State: projected.State, UpdatedAt: now,
		Metadata: map[string]interface{}{models.SessionMetaKeyRecoverySettlementPending: replacement},
	}}
	fixture.svc.sessions = reader
	fixture.svc.retryPendingRecoverySettlements(t.Context(), &models.Task{ID: "task-1"},
		[]*models.ActiveSessionMonitoring{projected}, nil)
	require.Equal(t, 1, reader.calls)
	require.Zero(t, fixture.registry.calls, "a changed marker must stop before settlement ownership checks")
}

func (r *monitoringTurnReader) GetActiveTurnBySessionID(_ context.Context, id string) (*models.Turn, error) {
	r.singleCalls++
	return &models.Turn{TaskSessionID: id}, nil
}

func (r *monitoringTurnReader) ActiveTurnSessionIDs(_ context.Context, ids []string) (map[string]bool, error) {
	r.calls++
	r.ids = append([]string(nil), ids...)
	return map[string]bool{"active": true}, r.err
}

func TestMonitoringReadInventoryWaitingTurns(t *testing.T) {
	svc, _, _ := createTestService(t)
	reader := &monitoringTurnReader{TurnRepository: svc.turns}
	svc.turns = reader
	candidates := []*models.ActiveSessionMonitoring{
		{ID: "active", State: models.TaskSessionStateWaitingForInput},
		{ID: "idle", State: models.TaskSessionStateWaitingForInput},
		{ID: "idle-2", State: models.TaskSessionStateWaitingForInput},
		{ID: "running", State: models.TaskSessionStateRunning},
	}
	got, err := svc.excludeIdleWaitingSessions(t.Context(), candidates)
	require.NoError(t, err)
	require.Equal(t, []*models.ActiveSessionMonitoring{candidates[0], candidates[3]}, got)
	require.Equal(t, 1, reader.calls)
	require.Equal(t, []string{"active", "idle", "idle-2"}, reader.ids)
	single, err := svc.excludeIdleWaitingSessions(t.Context(), candidates[:1])
	require.NoError(t, err)
	require.Equal(t, candidates[:1], single)
	require.Equal(t, 1, reader.singleCalls)
	require.Equal(t, 1, reader.calls)
	pair, err := svc.excludeIdleWaitingSessions(t.Context(), candidates[:2])
	require.NoError(t, err)
	require.Equal(t, candidates[:2], pair)
	require.Equal(t, 3, reader.singleCalls)
	require.Equal(t, 1, reader.calls)

	reader.err = errors.New("database failure")
	got, err = svc.excludeIdleWaitingSessions(t.Context(), candidates)
	require.ErrorIs(t, err, reader.err)
	require.Nil(t, got)
}
