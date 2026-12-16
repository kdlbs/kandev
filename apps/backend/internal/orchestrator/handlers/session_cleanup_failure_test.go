package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	runtimeapi "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

type cleanupResponseAgentManager struct{ executor.AgentManagerClient }

func (cleanupResponseAgentManager) CleanupStaleExecutionBySessionID(context.Context, string) error {
	return errors.New("proxy 192.0.2.10:10250 failed /private/path token=secret")
}

// @covers AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002.13
func TestSessionCleanupFailureResponse(t *testing.T) {
	for _, action := range []string{ws.ActionSessionLaunch, ws.ActionSessionRecover} {
		t.Run(action, func(t *testing.T) {
			ctx := context.Background()
			dbConn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "test.db"))
			require.NoError(t, err)
			database := sqlx.NewDb(dbConn, "sqlite3")
			t.Cleanup(func() { _ = database.Close() })
			repo, cleanup, err := repository.Provide(database, database, nil)
			require.NoError(t, err)
			t.Cleanup(func() { _ = cleanup() })
			now := time.Now().UTC()
			require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "w", Name: "Test", CreatedAt: now, UpdatedAt: now}))
			require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf", WorkspaceID: "w", Name: "Test", CreatedAt: now, UpdatedAt: now}))
			require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "t", WorkspaceID: "w", WorkflowID: "wf", Title: "Cleanup failure", State: v1.TaskStateFailed, CreatedAt: now, UpdatedAt: now}))
			require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: "s", TaskID: "t", State: models.TaskSessionStateFailed, AgentProfileID: "p", StartedAt: now, UpdatedAt: now}))
			log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console", OutputPath: "stderr"})
			require.NoError(t, err)
			service := orchestrator.NewService(orchestrator.ServiceConfig{}, bus.NewMemoryEventBus(log), cleanupResponseAgentManager{}, nil, repo, nil, nil, nil, log)
			handler := NewHandlers(service, log)
			request := createTestMessage(t, action, map[string]interface{}{"task_id": "t", "session_id": "s", "action": "resume", "intent": "resume"})
			var response *ws.Message
			if action == ws.ActionSessionRecover {
				response, err = handler.wsRecoverSession(ctx, request)
			} else {
				response, err = handler.wsLaunchSession(ctx, request)
			}
			require.NoError(t, err)
			payload := parseError(t, response)
			require.Equal(t, "runtime_cleanup_failed", payload.Details["kind"])
			require.Equal(t, "s", payload.Details["session_id"])
			require.NotEmpty(t, payload.Details["attempt_id"])
			require.NotEmpty(t, payload.Details["error_stamp"])
			require.NotContains(t, string(response.Payload), "192.0.2.")
			require.NotContains(t, string(response.Payload), "secret")
		})
	}
}

type sessionShutdownAgentManager struct {
	executor.AgentManagerClient
	mu              sync.Mutex
	getExecutionID  func(context.Context, string) (string, error)
	stopWithReason  func(context.Context, string, string, bool) error
	stopCallCount   int
	stopExecutionID string
}

func (m *sessionShutdownAgentManager) GetExecutionIDForSession(ctx context.Context, sessionID string) (string, error) {
	m.mu.Lock()
	lookup := m.getExecutionID
	m.mu.Unlock()
	if lookup != nil {
		return lookup(ctx, sessionID)
	}
	return "", fmt.Errorf("%w: %s", lifecycle.ErrNoExecutionForSession, sessionID)
}

func (m *sessionShutdownAgentManager) StopAgentWithReason(
	ctx context.Context,
	executionID, reason string,
	force bool,
) error {
	m.mu.Lock()
	m.stopCallCount++
	m.stopExecutionID = executionID
	stop := m.stopWithReason
	m.mu.Unlock()
	if stop != nil {
		return stop(ctx, executionID, reason, force)
	}
	return nil
}

func (m *sessionShutdownAgentManager) calls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stopCallCount
}

func (m *sessionShutdownAgentManager) setStop(fn func(context.Context, string, string, bool) error) {
	m.mu.Lock()
	m.stopWithReason = fn
	m.mu.Unlock()
}

func newSessionShutdownHandlerFixture(
	t *testing.T,
	sessionID string,
	state models.TaskSessionState,
	manager *sessionShutdownAgentManager,
) (*Handlers, *orchestrator.Service, *sqliterepo.Repository) {
	t.Helper()
	ctx := context.Background()
	dbConn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	database := sqlx.NewDb(dbConn, "sqlite3")
	t.Cleanup(func() { _ = database.Close() })
	repo, cleanup, err := repository.Provide(database, database, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cleanup() })
	now := time.Now().UTC()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "workspace-shutdown", Name: "Test", CreatedAt: now, UpdatedAt: now}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "workflow-shutdown", WorkspaceID: "workspace-shutdown", Name: "Test", CreatedAt: now, UpdatedAt: now}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{
		ID: "task-shutdown", WorkspaceID: "workspace-shutdown", WorkflowID: "workflow-shutdown",
		Title: "Shutdown", State: v1.TaskStateInProgress, CreatedAt: now, UpdatedAt: now,
	}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: sessionID, TaskID: "task-shutdown", State: state,
		AgentProfileID: "profile-1", StartedAt: now, UpdatedAt: now,
	}))
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console", OutputPath: "stderr"})
	require.NoError(t, err)
	service := orchestrator.NewService(
		orchestrator.ServiceConfig{}, bus.NewMemoryEventBus(log), manager, nil, repo, nil, nil, nil, log,
	)
	return NewHandlers(service, log), service, repo
}

func requireSuccessPayload(t *testing.T, response *ws.Message) {
	t.Helper()
	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Equal(t, true, payload["success"])
	require.Empty(t, payload["code"])
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.2
// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
func TestSessionShutdownStopResult(t *testing.T) {
	ctx := context.Background()

	t.Run("blocked teardown settles only after release and retains history", func(t *testing.T) {
		const sessionID = "session-stop-blocked"
		manager := &sessionShutdownAgentManager{
			getExecutionID: func(context.Context, string) (string, error) {
				return "execution-stop-blocked", nil
			},
		}
		entered := make(chan struct{})
		release := make(chan error, 1)
		manager.setStop(func(context.Context, string, string, bool) error {
			close(entered)
			return <-release
		})
		handler, _, repo := newSessionShutdownHandlerFixture(t, sessionID, models.TaskSessionStateRunning, manager)
		responseDone := make(chan *ws.Message, 1)
		go func() {
			response, err := handler.wsStopSession(ctx, createTestMessage(t, ws.ActionSessionStop, map[string]interface{}{
				"session_id": sessionID,
			}))
			require.NoError(t, err)
			responseDone <- response
		}()
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("stop teardown did not start")
		}
		select {
		case response := <-responseDone:
			t.Fatalf("stop returned before teardown completed: %s", string(response.Payload))
		default:
		}
		release <- nil
		select {
		case response := <-responseDone:
			requireSuccessPayload(t, response)
		case <-time.After(time.Second):
			t.Fatal("stop did not return after teardown completion")
		}
		session, err := repo.GetTaskSession(ctx, sessionID)
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateCancelled, session.State,
			"stop retains the session and its history")
		require.Equal(t, 1, manager.calls())
		require.Equal(t, "execution-stop-blocked", manager.stopExecutionID)
	})

	t.Run("late failure reports recoverable failure and allows authorized retry", func(t *testing.T) {
		const sessionID = "session-stop-failure"
		manager := &sessionShutdownAgentManager{
			getExecutionID: func(context.Context, string) (string, error) {
				return "execution-stop-failure", nil
			},
		}
		release := make(chan error, 1)
		manager.setStop(func(context.Context, string, string, bool) error {
			return <-release
		})
		handler, _, repo := newSessionShutdownHandlerFixture(t, sessionID, models.TaskSessionStateRunning, manager)
		responseDone := make(chan *ws.Message, 1)
		go func() {
			response, err := handler.wsStopSession(ctx, createTestMessage(t, ws.ActionSessionStop, map[string]interface{}{
				"session_id": sessionID,
			}))
			require.NoError(t, err)
			responseDone <- response
		}()
		release <- errors.New("internal transport detail token=secret")
		response := <-responseDone
		payload := parseError(t, response)
		require.Equal(t, ws.ErrorCodeSessionShutdownUnconfirmed, payload.Code)
		require.Equal(t, "shutdown_unconfirmed", payload.Details["kind"])
		require.Equal(t, sessionID, payload.Details["session_id"])
		require.NotContains(t, string(response.Payload), "secret")
		require.NotContains(t, string(response.Payload), "transport detail")
		session, err := repo.GetTaskSession(ctx, sessionID)
		require.NoError(t, err, "failed stop must retain the session")
		require.NotEmpty(t, session.ID)

		manager.setStop(func(context.Context, string, string, bool) error { return nil })
		retry, err := handler.wsStopSession(ctx, createTestMessage(t, ws.ActionSessionStop, map[string]interface{}{
			"session_id": sessionID,
		}))
		require.NoError(t, err)
		requireSuccessPayload(t, retry)
		require.Equal(t, 2, manager.calls())
	})

	t.Run("disconnected waiter does not block or duplicate cleanup", func(t *testing.T) {
		const sessionID = "session-stop-disconnected"
		manager := &sessionShutdownAgentManager{
			getExecutionID: func(context.Context, string) (string, error) {
				return "execution-stop-disconnected", nil
			},
		}
		entered := make(chan struct{})
		release := make(chan struct{})
		manager.setStop(func(context.Context, string, string, bool) error {
			close(entered)
			<-release
			return nil
		})
		handler, service, _ := newSessionShutdownHandlerFixture(t, sessionID, models.TaskSessionStateRunning, manager)
		waitCtx, cancel := context.WithCancel(ctx)
		responseDone := make(chan *ws.Message, 1)
		go func() {
			response, err := handler.wsStopSession(waitCtx, createTestMessage(t, ws.ActionSessionStop, map[string]interface{}{
				"session_id": sessionID,
			}))
			require.NoError(t, err)
			responseDone <- response
		}()
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("stop teardown did not start")
		}
		cancel()
		select {
		case response := <-responseDone:
			payload := parseError(t, response)
			require.Equal(t, ws.ErrorCodeSessionShutdownUnconfirmed, payload.Code)
		case <-time.After(time.Second):
			t.Fatal("disconnected waiter did not release")
		}
		require.Equal(t, 1, manager.calls(), "disconnect must not start another stop")
		close(release)
		status, err := service.GetTaskSessionStatus(ctx, "task-shutdown", sessionID)
		require.NoError(t, err)
		require.Eventually(t, func() bool {
			status, err = service.GetTaskSessionStatus(ctx, "task-shutdown", sessionID)
			return err == nil && !status.ShutdownPending
		}, time.Second, time.Millisecond)
		require.Equal(t, 1, manager.calls())
	})

	t.Run("absent idle target settles turn without deleting history", func(t *testing.T) {
		const sessionID = "session-stop-idle"
		manager := &sessionShutdownAgentManager{}
		handler, _, repo := newSessionShutdownHandlerFixture(t, sessionID, models.TaskSessionStateWaitingForInput, manager)
		response, err := handler.wsStopSession(ctx, createTestMessage(t, ws.ActionSessionStop, map[string]interface{}{
			"session_id": sessionID,
		}))
		require.NoError(t, err)
		requireSuccessPayload(t, response)
		require.Equal(t, 0, manager.calls())
		session, err := repo.GetTaskSession(ctx, sessionID)
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
	})
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
func TestSessionShutdownRefusal(t *testing.T) {
	ctx := context.Background()
	t.Run("denied request is immediate and starts no cleanup", func(t *testing.T) {
		manager := &sessionShutdownAgentManager{
			getExecutionID: func(context.Context, string) (string, error) {
				return "execution-denied", nil
			},
		}
		handler, service, repo := newSessionShutdownHandlerFixture(t, "session-denied", models.TaskSessionStateWaitingForInput, manager)
		service.SetSessionAccessChecker(func(context.Context, string) error {
			return taskservice.ErrForbidden
		})
		response, err := handler.wsDeleteSession(ctx, createTestMessage(t, ws.ActionSessionDelete, map[string]interface{}{
			"session_id": "session-denied",
		}))
		require.NoError(t, err)
		require.Equal(t, ws.ErrorCodeForbidden, parseError(t, response).Code)
		require.Equal(t, 0, manager.calls())
		_, repoErr := repo.GetTaskSession(ctx, "session-denied")
		require.NoError(t, repoErr)
	})

	for _, state := range []models.TaskSessionState{
		models.TaskSessionStateStarting,
		models.TaskSessionStateRunning,
	} {
		t.Run("ineligible "+string(state), func(t *testing.T) {
			const sessionID = "session-ineligible"
			manager := &sessionShutdownAgentManager{}
			handler, _, repo := newSessionShutdownHandlerFixture(t, sessionID, state, manager)
			response, err := handler.wsDeleteSession(ctx, createTestMessage(t, ws.ActionSessionDelete, map[string]interface{}{
				"session_id": sessionID,
			}))
			require.NoError(t, err)
			payload := parseError(t, response)
			require.Equal(t, ws.ErrorCodeConflict, payload.Code)
			require.Equal(t, "ineligible", payload.Details["kind"])
			require.Equal(t, 0, manager.calls())
			_, repoErr := repo.GetTaskSession(ctx, sessionID)
			require.NoError(t, repoErr)
		})
	}

	for _, tc := range []struct {
		name    string
		stopErr error
	}{
		{"transport", errors.New("connection refused")},
		{"joined cleanup", errors.Join(errors.New("primary cleanup failed"), errors.New("auxiliary cleanup failed"))},
	} {
		t.Run(tc.name+" preserves session", func(t *testing.T) {
			const sessionID = "session-delete-fault"
			manager := &sessionShutdownAgentManager{
				getExecutionID: func(context.Context, string) (string, error) {
					return "execution-delete-fault", nil
				},
				stopWithReason: func(context.Context, string, string, bool) error {
					return tc.stopErr
				},
			}
			handler, _, repo := newSessionShutdownHandlerFixture(t, sessionID, models.TaskSessionStateWaitingForInput, manager)
			response, err := handler.wsDeleteSession(ctx, createTestMessage(t, ws.ActionSessionDelete, map[string]interface{}{
				"session_id": sessionID,
			}))
			require.NoError(t, err)
			payload := parseError(t, response)
			require.Equal(t, ws.ErrorCodeSessionShutdownUnconfirmed, payload.Code)
			require.Equal(t, "shutdown_unconfirmed", payload.Details["kind"])
			require.Equal(t, 1, manager.calls())
			_, repoErr := repo.GetTaskSession(ctx, sessionID)
			require.NoError(t, repoErr, "ordinary stop failure must retain the session")
			require.NotContains(t, string(response.Payload), "cleanup failed")
			require.NotContains(t, string(response.Payload), "connection refused")
		})
	}

	t.Run("confirmed absence permits deletion once", func(t *testing.T) {
		const sessionID = "session-delete-absent"
		manager := &sessionShutdownAgentManager{
			getExecutionID: func(context.Context, string) (string, error) {
				return "execution-delete-absent", nil
			},
			stopWithReason: func(context.Context, string, string, bool) error {
				return fmt.Errorf("%w: wrapped %w", runtimeapi.ErrNotFound, lifecycle.ErrExecutionNotFound)
			},
		}
		handler, _, repo := newSessionShutdownHandlerFixture(t, sessionID, models.TaskSessionStateWaitingForInput, manager)
		response, err := handler.wsDeleteSession(ctx, createTestMessage(t, ws.ActionSessionDelete, map[string]interface{}{
			"session_id": sessionID,
		}))
		require.NoError(t, err)
		requireSuccessPayload(t, response)
		require.Equal(t, 1, manager.calls())
		_, repoErr := repo.GetTaskSession(ctx, sessionID)
		require.ErrorIs(t, repoErr, models.ErrTaskSessionNotFound)
	})
}

func sessionShutdownPayload(
	sessionID, expectedQueueIncarnation, expectedExecution string,
) map[string]interface{} {
	return map[string]interface{}{
		"session_id":                    sessionID,
		"expected_queue_incarnation_id": expectedQueueIncarnation,
		"expected_agent_execution_id":   expectedExecution,
	}
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
func TestSessionShutdownPersistedStopAbsence(t *testing.T) {
	ctx := context.Background()
	const (
		sessionID   = "session-stop-persisted-handler"
		executionID = "execution-stop-persisted-handler"
	)
	manager := &sessionShutdownAgentManager{}
	handler, _, repo := newSessionShutdownHandlerFixture(
		t, sessionID, models.TaskSessionStateWaitingForInput, manager,
	)
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:               sessionID,
		SessionID:        sessionID,
		TaskID:           "task-shutdown",
		AgentExecutionID: executionID,
		Status:           models.ExecutorRunningStatusRunning,
	}))
	payload := sessionShutdownPayload(sessionID, session.QueueIncarnationID, executionID)

	response, err := handler.wsStopSession(ctx, createTestMessage(t, ws.ActionSessionStop, payload))
	require.NoError(t, err)
	errorPayload := parseError(t, response)
	require.Equal(t, ws.ErrorCodeSessionShutdownUnconfirmed, errorPayload.Code)
	require.Equal(t, "shutdown_unconfirmed", errorPayload.Details["kind"])
	require.Equal(t, 0, manager.calls())
	retained, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, retained.State)
	running, err := repo.GetExecutorRunningBySessionID(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, models.ExecutorRunningStatusRunning, running.Status)
	require.Equal(t, executionID, running.AgentExecutionID)

	// A disconnected/expired waiter or handler response does not settle the
	// active persisted execution; only proven absence permits a fresh retry.
	require.NoError(t, repo.UpdateExecutorRunningStatus(ctx, sessionID, models.ExecutorRunningStatusStopped))
	response, err = handler.wsStopSession(ctx, createTestMessage(t, ws.ActionSessionStop, payload))
	require.NoError(t, err)
	requireSuccessPayload(t, response)
	require.Equal(t, 0, manager.calls())
	retained, err = repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, retained.State)
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3
// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
func TestSessionShutdownIdentityRefusal(t *testing.T) {
	ctx := context.Background()
	const (
		sessionID = "session-identity-refusal"
		oldExec   = "execution-identity-old"
		newExec   = "execution-identity-new"
	)
	manager := &sessionShutdownAgentManager{
		getExecutionID: func(context.Context, string) (string, error) {
			return newExec, nil
		},
	}
	handler, _, repo := newSessionShutdownHandlerFixture(
		t, sessionID, models.TaskSessionStateWaitingForInput, manager,
	)
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:               sessionID,
		SessionID:        sessionID,
		TaskID:           "task-shutdown",
		AgentExecutionID: newExec,
		Status:           models.ExecutorRunningStatusRunning,
	}))
	stalePayload := sessionShutdownPayload(sessionID, session.QueueIncarnationID, oldExec)

	stopResponse, err := handler.wsStopSession(ctx, createTestMessage(t, ws.ActionSessionStop, stalePayload))
	require.NoError(t, err)
	stopError := parseError(t, stopResponse)
	require.Equal(t, ws.ErrorCodeConflict, stopError.Code)
	require.Equal(t, "changed", stopError.Details["kind"])
	require.Equal(t, 0, manager.calls())
	retained, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, retained.State)

	deleteResponse, err := handler.wsDeleteSession(ctx, createTestMessage(t, ws.ActionSessionDelete, stalePayload))
	require.NoError(t, err)
	deleteError := parseError(t, deleteResponse)
	require.Equal(t, ws.ErrorCodeConflict, deleteError.Code)
	require.Equal(t, "changed", deleteError.Details["kind"])
	require.Equal(t, 0, manager.calls())
	retained, err = repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, newExec, retained.AgentExecutionID)

	// The current owner identity still succeeds once persisted teardown finishes.
	manager.setStop(func(stopCtx context.Context, _, _ string, _ bool) error {
		return repo.UpdateExecutorRunningStatus(stopCtx, sessionID, models.ExecutorRunningStatusStopped)
	})
	currentPayload := sessionShutdownPayload(sessionID, session.QueueIncarnationID, newExec)
	successResponse, err := handler.wsStopSession(ctx, createTestMessage(t, ws.ActionSessionStop, currentPayload))
	require.NoError(t, err)
	requireSuccessPayload(t, successResponse)
	require.Equal(t, 1, manager.calls())
	require.Equal(t, newExec, manager.stopExecutionID)
}
