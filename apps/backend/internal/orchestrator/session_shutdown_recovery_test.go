package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3
// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
func TestSessionShutdownInterrupted(t *testing.T) {
	ctx := context.Background()
	const (
		taskID      = "task-interrupted-delete"
		sessionID   = "session-interrupted-delete"
		executionID = "execution-persisted"
	)
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	seedExecutorRunning(t, repo, sessionID, taskID, executionID)
	if err := repo.UpdateExecutorRunningStatus(ctx, sessionID, models.ExecutorRunningStatusRunning); err != nil {
		t.Fatalf("mark persisted runtime active: %v", err)
	}
	newPersistedOnlyManager := func(stopErr error) *mockAgentManager {
		var calls atomic.Int32
		return &mockAgentManager{
			getExecutionIDForSessionFunc: func(_ context.Context, id string) (string, error) {
				return "", fmt.Errorf("%w: %s", lifecycle.ErrNoExecutionForSession, id)
			},
			stopAgentWithReasonFunc: func(context.Context, string, string, bool) error {
				calls.Add(1)
				return stopErr
			},
		}
	}
	manager := newPersistedOnlyManager(fmt.Errorf("load persisted runtime inventory: %w", errors.New("database is locked")))
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
	svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
	if err := svc.DeleteSession(ctx, sessionID); err == nil {
		t.Fatal("DeleteSession succeeded while persisted absence was unconfirmed")
	}
	if _, err := repo.GetTaskSession(ctx, sessionID); err != nil {
		t.Fatalf("failed deletion removed session: %v", err)
	}
	// A failed request releases its claim; a fresh service after restart has no
	// durable pending delete and does not replay automatically.
	manager2 := newPersistedOnlyManager(errors.New("connection refused"))
	restarted := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager2)
	restarted.executor = withTestCapabilities(executor.NewExecutor(manager2, repo, testLogger(), executor.ExecutorConfig{}))
	if _, err := repo.GetTaskSession(ctx, sessionID); err != nil {
		t.Fatal("restart silently replayed deletion")
	}
	if err := restarted.DeleteSession(ctx, sessionID); err == nil {
		t.Fatal("deletion succeeded while persisted runtime remained unreachable")
	}
	if _, err := repo.GetTaskSession(ctx, sessionID); err != nil {
		t.Fatalf("unconfirmed deletion removed session: %v", err)
	}
	// Establishing absence in persisted inventory makes the fresh retry succeed
	// without replaying the previous stop.
	if err := repo.UpdateExecutorRunningStatus(ctx, sessionID, models.ExecutorRunningStatusStopped); err != nil {
		t.Fatalf("establish persisted absence: %v", err)
	}
	manager2.mu.Lock()
	beforeRetry := len(manager2.stopAgentWithReasonArgs)
	manager2.mu.Unlock()
	if err := restarted.DeleteSession(ctx, sessionID); err != nil {
		t.Fatalf("DeleteSession after confirmed absence: %v", err)
	}
	manager2.mu.Lock()
	afterRetry := len(manager2.stopAgentWithReasonArgs)
	manager2.mu.Unlock()
	if afterRetry != beforeRetry {
		t.Fatalf("confirmed absent retry replayed stop: before=%d after=%d", beforeRetry, afterRetry)
	}
	if _, err := repo.GetTaskSession(ctx, sessionID); !errors.Is(err, models.ErrTaskSessionNotFound) {
		t.Fatalf("session lookup after delete = %v, want not found", err)
	}
}

func testSessionShutdownIdentity(queueIncarnation, executionID string) *SessionShutdownIdentity {
	return &SessionShutdownIdentity{
		QueueIncarnationID: &queueIncarnation,
		AgentExecutionID:   &executionID,
	}
}

type executorInventoryReadErrorRepo struct {
	Repository *sqliterepo.Repository
	err        error
}

func (r *executorInventoryReadErrorRepo) GetExecutorRunningBySessionID(
	context.Context,
	string,
) (*models.ExecutorRunning, error) {
	return nil, r.err
}

func seedSessionShutdownExecution(
	t *testing.T,
	repo *sqliterepo.Repository,
	taskID, sessionID, executionID string,
	status string,
) *models.TaskSession {
	t.Helper()
	seedExecutorRunning(t, repo, sessionID, taskID, executionID)
	if err := repo.UpdateExecutorRunningStatus(context.Background(), sessionID, status); err != nil {
		t.Fatalf("update executor running status: %v", err)
	}
	session, err := repo.GetTaskSession(context.Background(), sessionID)
	if err != nil {
		t.Fatalf("get seeded session: %v", err)
	}
	return session
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
func TestSessionShutdownIdentityGuard(t *testing.T) {
	ctx := context.Background()

	t.Run("stale stop rejects replacement execution with unchanged incarnation", func(t *testing.T) {
		const (
			taskID    = "task-stop-identity-stale"
			sessionID = "session-stop-identity-stale"
			oldExec   = "execution-stop-old"
			newExec   = "execution-stop-new"
			queueInc  = "inc-stop-same"
		)
		repo := setupTestRepo(t)
		seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
		seedExecutorRunning(t, repo, sessionID, taskID, oldExec)
		// Pin the queue incarnation so the replacement keeps it unchanged.
		if _, err := repo.DB().ExecContext(ctx,
			`UPDATE task_sessions SET queue_incarnation_id = ? WHERE id = ?`, queueInc, sessionID,
		); err != nil {
			t.Fatalf("pin queue incarnation: %v", err)
		}
		session := seedSessionShutdownExecution(t, repo, taskID, sessionID, oldExec, models.ExecutorRunningStatusRunning)
		if session.QueueIncarnationID != queueInc || session.AgentExecutionID != oldExec {
			t.Fatalf("seed identity = (%q, %q)", session.QueueIncarnationID, session.AgentExecutionID)
		}
		expected := testSessionShutdownIdentity(queueInc, oldExec)
		// Simulate a successor after client validation: same queue incarnation,
		// new execution identity in both persisted and live ownership.
		seedSessionShutdownExecution(t, repo, taskID, sessionID, newExec, models.ExecutorRunningStatusRunning)
		var stops atomic.Int32
		manager := &mockAgentManager{
			getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
				return newExec, nil
			},
			stopAgentWithReasonFunc: func(context.Context, string, string, bool) error {
				stops.Add(1)
				return nil
			},
		}
		svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
		svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))

		err := svc.StopSessionAndWaitWithIdentity(ctx, sessionID, "stale retry", true, expected)
		if !errors.Is(err, ErrSessionTargetChanged) {
			t.Fatalf("stale stop error = %v, want ErrSessionTargetChanged", err)
		}
		if stops.Load() != 0 {
			t.Fatalf("stale stop called successor cleanup %d times", stops.Load())
		}
		current, err := repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			t.Fatalf("stale stop removed session: %v", err)
		}
		if current.State != models.TaskSessionStateWaitingForInput || current.AgentExecutionID != newExec {
			t.Fatalf("stale stop mutated successor: %+v", current)
		}
	})

	t.Run("same-owner stop retry succeeds with captured identity", func(t *testing.T) {
		const (
			taskID    = "task-stop-identity-same"
			sessionID = "session-stop-identity-same"
			execID    = "execution-stop-same"
		)
		repo := setupTestRepo(t)
		seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
		session := seedSessionShutdownExecution(t, repo, taskID, sessionID, execID, models.ExecutorRunningStatusRunning)
		expected := testSessionShutdownIdentity(session.QueueIncarnationID, execID)
		var calls atomic.Int32
		var seenMu sync.Mutex
		var seen []string
		manager := &mockAgentManager{
			getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
				return execID, nil
			},
			stopAgentWithReasonFunc: func(stopCtx context.Context, executionID, _ string, _ bool) error {
				calls.Add(1)
				seenMu.Lock()
				seen = append(seen, executionID)
				seenMu.Unlock()
				if calls.Load() == 1 {
					return errors.New("transport cleanup failure")
				}
				return repo.UpdateExecutorRunningStatus(stopCtx, sessionID, models.ExecutorRunningStatusStopped)
			},
		}
		svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
		svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))

		if err := svc.StopSessionAndWaitWithIdentity(ctx, sessionID, "retry", true, expected); !errors.Is(err, ErrSessionShutdownUnconfirmed) {
			t.Fatalf("first stop error = %v, want unconfirmed", err)
		}
		first, err := repo.GetTaskSession(ctx, sessionID)
		if err != nil || first.State != models.TaskSessionStateCancelled {
			t.Fatalf("first failed stop session = %+v, err=%v", first, err)
		}
		if err := svc.StopSessionAndWaitWithIdentity(ctx, sessionID, "retry", true, expected); err != nil {
			t.Fatalf("same-owner retry error = %v", err)
		}
		if calls.Load() != 2 {
			t.Fatalf("stop calls = %d, want 2", calls.Load())
		}
		seenMu.Lock()
		defer seenMu.Unlock()
		if len(seen) != 2 || seen[0] != execID || seen[1] != execID {
			t.Fatalf("stopped executions = %v, want [%s %s]", seen, execID, execID)
		}
	})

	t.Run("stale eligible delete rejects replacement execution with unchanged incarnation", func(t *testing.T) {
		const (
			taskID    = "task-delete-identity-stale"
			sessionID = "session-delete-identity-stale"
			oldExec   = "execution-delete-old"
			newExec   = "execution-delete-new"
			queueInc  = "inc-delete-same"
		)
		repo := setupTestRepo(t)
		seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
		seedExecutorRunning(t, repo, sessionID, taskID, oldExec)
		if _, err := repo.DB().ExecContext(ctx,
			`UPDATE task_sessions SET queue_incarnation_id = ? WHERE id = ?`, queueInc, sessionID,
		); err != nil {
			t.Fatalf("pin queue incarnation: %v", err)
		}
		session := seedSessionShutdownExecution(t, repo, taskID, sessionID, oldExec, models.ExecutorRunningStatusRunning)
		if session.QueueIncarnationID != queueInc || session.AgentExecutionID != oldExec {
			t.Fatalf("seed identity = (%q, %q)", session.QueueIncarnationID, session.AgentExecutionID)
		}
		expected := testSessionShutdownIdentity(queueInc, oldExec)
		seedSessionShutdownExecution(t, repo, taskID, sessionID, newExec, models.ExecutorRunningStatusRunning)
		var stops atomic.Int32
		manager := &mockAgentManager{
			getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
				return newExec, nil
			},
			stopAgentWithReasonFunc: func(context.Context, string, string, bool) error {
				stops.Add(1)
				return nil
			},
		}
		svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
		svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))

		err := svc.DeleteSessionWithIdentity(ctx, sessionID, expected)
		if !errors.Is(err, ErrSessionTargetChanged) {
			t.Fatalf("stale delete error = %v, want ErrSessionTargetChanged", err)
		}
		if stops.Load() != 0 {
			t.Fatalf("stale delete called successor cleanup %d times", stops.Load())
		}
		current, err := repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			t.Fatalf("stale delete removed successor: %v", err)
		}
		if current.AgentExecutionID != newExec {
			t.Fatalf("stale delete successor execution = %q, want %q", current.AgentExecutionID, newExec)
		}
	})

	t.Run("same-owner eligible delete retry succeeds with captured identity", func(t *testing.T) {
		const (
			taskID    = "task-delete-identity-same"
			sessionID = "session-delete-identity-same"
			execID    = "execution-delete-same"
		)
		repo := setupTestRepo(t)
		seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
		session := seedSessionShutdownExecution(t, repo, taskID, sessionID, execID, models.ExecutorRunningStatusRunning)
		expected := testSessionShutdownIdentity(session.QueueIncarnationID, execID)
		var calls atomic.Int32
		manager := &mockAgentManager{
			getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
				return execID, nil
			},
			stopAgentWithReasonFunc: func(stopCtx context.Context, executionID, _ string, _ bool) error {
				calls.Add(1)
				if executionID != execID {
					t.Errorf("delete stop execution = %q, want %q", executionID, execID)
				}
				if calls.Load() == 1 {
					return errors.New("transport cleanup failure")
				}
				return repo.UpdateExecutorRunningStatus(stopCtx, sessionID, models.ExecutorRunningStatusStopped)
			},
		}
		svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
		svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))

		if err := svc.DeleteSessionWithIdentity(ctx, sessionID, expected); !errors.Is(err, ErrSessionShutdownUnconfirmed) {
			t.Fatalf("first delete error = %v, want unconfirmed", err)
		}
		if _, err := repo.GetTaskSession(ctx, sessionID); err != nil {
			t.Fatalf("failed delete removed session: %v", err)
		}
		if err := svc.DeleteSessionWithIdentity(ctx, sessionID, expected); err != nil {
			t.Fatalf("same-owner delete retry error = %v", err)
		}
		if calls.Load() != 2 {
			t.Fatalf("delete stop calls = %d, want 2", calls.Load())
		}
		if _, err := repo.GetTaskSession(ctx, sessionID); !errors.Is(err, models.ErrTaskSessionNotFound) {
			t.Fatalf("session lookup after delete = %v, want not found", err)
		}
	})
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
func TestSessionShutdownStopRequiresPersistedAbsence(t *testing.T) {
	ctx := context.Background()
	const (
		taskID      = "task-stop-persisted-absence"
		sessionID   = "session-stop-persisted-absence"
		executionID = "execution-stop-persisted"
	)
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	seedExecutorRunning(t, repo, sessionID, taskID, executionID)
	if err := repo.UpdateExecutorRunningStatus(ctx, sessionID, models.ExecutorRunningStatusRunning); err != nil {
		t.Fatalf("mark persisted runtime active: %v", err)
	}
	turns := taskservice.NewService(taskservice.Repos{
		Tasks: repo, TaskRepos: repo, Workspaces: repo, Workflows: repo, Messages: repo,
		Turns: repo, Sessions: repo, Executors: repo, TaskEnvironments: repo,
	}, bus.NewMemoryEventBus(testLogger()), testLogger(), taskservice.RepositoryDiscoveryConfig{})
	turn, err := turns.StartTurn(ctx, sessionID)
	if err != nil {
		t.Fatalf("start open turn: %v", err)
	}
	var lookupErr error
	var stops atomic.Int32
	manager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(_ context.Context, id string) (string, error) {
			if lookupErr != nil {
				return "", lookupErr
			}
			return "", fmt.Errorf("%w: %s", lifecycle.ErrNoExecutionForSession, id)
		},
		stopAgentWithReasonFunc: func(context.Context, string, string, bool) error {
			stops.Add(1)
			return nil
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
	svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
	svc.SetTurnService(turns)

	assertRetained := func(t *testing.T, label string) {
		t.Helper()
		session, readErr := repo.GetTaskSession(ctx, sessionID)
		if readErr != nil || session.State != models.TaskSessionStateWaitingForInput {
			t.Fatalf("%s session = %+v, err=%v", label, session, readErr)
		}
		active, turnErr := turns.GetActiveTurn(ctx, sessionID)
		if turnErr != nil || active == nil || active.ID != turn.ID {
			t.Fatalf("%s settled open turn: active=%+v err=%v", label, active, turnErr)
		}
		running, runErr := repo.GetExecutorRunningBySessionID(ctx, sessionID)
		if runErr != nil || running == nil || running.Status != models.ExecutorRunningStatusRunning {
			t.Fatalf("%s persisted runtime = %+v, err=%v", label, running, runErr)
		}
		if stops.Load() != 0 {
			t.Fatalf("%s stop calls = %d, want 0", label, stops.Load())
		}
	}

	// Inventory errors fail closed without settlement.
	originalRepo := svc.repo
	svc.repo = newRepoDouble(&executorInventoryReadErrorRepo{Repository: repo, err: errors.New("inventory unavailable")})
	err = svc.StopSessionAndWait(ctx, sessionID, "stop with inventory error", false)
	if !errors.Is(err, ErrSessionShutdownUnconfirmed) || !errors.Is(err, lifecycle.ErrExecutionAbsenceUnconfirmed) {
		t.Fatalf("inventory error stop = %v, want unconfirmed absence", err)
	}
	assertRetained(t, "inventory error")

	// An active persisted row blocks settlement even though the registry is empty.
	svc.repo = originalRepo
	err = svc.StopSessionAndWait(ctx, sessionID, "stop with active persisted runtime", false)
	if !errors.Is(err, ErrSessionShutdownUnconfirmed) || !errors.Is(err, lifecycle.ErrExecutionAbsenceUnconfirmed) {
		t.Fatalf("active persisted stop = %v, want unconfirmed absence", err)
	}
	assertRetained(t, "active persisted runtime")

	// An unreachable runtime lookup fails closed as an unconfirmed stop.
	lookupErr = errors.New("registry connection refused")
	err = svc.StopSessionAndWait(ctx, sessionID, "stop with unreachable runtime", false)
	if !errors.Is(err, ErrSessionShutdownUnconfirmed) {
		t.Fatalf("unreachable runtime stop = %v, want unconfirmed", err)
	}
	assertRetained(t, "unreachable runtime")
	lookupErr = nil

	// Establishing persisted absence permits the fresh retry to settle.
	if err := repo.UpdateExecutorRunningStatus(ctx, sessionID, models.ExecutorRunningStatusStopped); err != nil {
		t.Fatalf("establish persisted absence: %v", err)
	}
	if err := svc.StopSessionAndWait(ctx, sessionID, "fresh retry after absence", false); err != nil {
		t.Fatalf("fresh retry after absence error = %v", err)
	}
	if stops.Load() != 0 {
		t.Fatalf("confirmed absent stop called runtime %d times", stops.Load())
	}
	if active, err := repo.GetActiveTurnBySessionID(ctx, sessionID); err == nil && active != nil {
		t.Fatalf("fresh retry did not settle open turn after confirmed absence: %+v", active)
	}
	session, err := repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		t.Fatalf("session after settlement read = %v", err)
	}
	if session.State != models.TaskSessionStateWaitingForInput {
		t.Fatalf("session state after execution-less settlement = %s", session.State)
	}
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.2
// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
func TestSessionShutdownPlanCompletionRequiresPersistedAbsence(t *testing.T) {
	ctx := context.Background()
	const (
		taskID      = "task-stop-plan-persisted-absence"
		sessionID   = "session-stop-plan-persisted-absence"
		executionID = "execution-stop-plan-persisted"
	)
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	seedSessionShutdownExecution(t, repo, taskID, sessionID, executionID, models.ExecutorRunningStatusRunning)

	var stops atomic.Int32
	var persistStopped atomic.Bool
	manager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return executionID, nil
		},
		stopAgentWithReasonFunc: func(stopCtx context.Context, _, _ string, _ bool) error {
			stops.Add(1)
			if persistStopped.Load() {
				return repo.UpdateExecutorRunningStatus(stopCtx, sessionID, models.ExecutorRunningStatusStopped)
			}
			return nil
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
	svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))

	err := svc.StopSessionAndWait(ctx, sessionID, "stop", false)
	if !errors.Is(err, ErrSessionShutdownUnconfirmed) || !errors.Is(err, lifecycle.ErrExecutionAbsenceUnconfirmed) {
		t.Fatalf("stop with active persisted runtime = %v, want unconfirmed absence", err)
	}
	if stops.Load() != 1 {
		t.Fatalf("stop calls = %d, want 1", stops.Load())
	}
	running, err := repo.GetExecutorRunningBySessionID(ctx, sessionID)
	if err != nil || running == nil || running.Status != models.ExecutorRunningStatusRunning {
		t.Fatalf("persisted runtime after unconfirmed stop = %+v, err=%v", running, err)
	}
	session, err := repo.GetTaskSession(ctx, sessionID)
	if err != nil || session.State != models.TaskSessionStateCancelled {
		t.Fatalf("session after unconfirmed stop = %+v, err=%v", session, err)
	}

	persistStopped.Store(true)
	if err := svc.StopSessionAndWait(ctx, sessionID, "retry", false); err != nil {
		t.Fatalf("stop retry after persisted teardown = %v", err)
	}
	if stops.Load() != 2 {
		t.Fatalf("stop retry calls = %d, want 2", stops.Load())
	}
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3
// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
func TestDeleteSessionRefusesActivePersistedRuntimeUntilTeardown(t *testing.T) {
	ctx := context.Background()
	const (
		taskID      = "task-delete-active-persisted"
		sessionID   = "session-delete-active-persisted"
		executionID = "execution-delete-active-persisted"
	)
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	session := seedSessionShutdownExecution(t, repo, taskID, sessionID, executionID, models.ExecutorRunningStatusRunning)
	expected := testSessionShutdownIdentity(session.QueueIncarnationID, executionID)

	var stops atomic.Int32
	var removePersisted atomic.Bool
	manager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return executionID, nil
		},
		stopAgentWithReasonFunc: func(stopCtx context.Context, _, _ string, _ bool) error {
			stops.Add(1)
			if removePersisted.Load() {
				return repo.DeleteExecutorRunningBySessionID(stopCtx, sessionID)
			}
			return nil
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
	svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))

	if err := svc.DeleteSessionWithIdentity(ctx, sessionID, expected); !errors.Is(err, ErrSessionShutdownUnconfirmed) {
		t.Fatalf("delete with active persisted runtime = %v, want unconfirmed", err)
	}
	if stops.Load() != 1 {
		t.Fatalf("stop calls = %d, want 1", stops.Load())
	}
	if _, err := repo.GetTaskSession(ctx, sessionID); err != nil {
		t.Fatalf("unconfirmed delete removed session: %v", err)
	}
	running, err := repo.GetExecutorRunningBySessionID(ctx, sessionID)
	if err != nil || running == nil || running.Status != models.ExecutorRunningStatusRunning {
		t.Fatalf("persisted runtime after refused delete = %+v, err=%v", running, err)
	}

	// Successful teardown removes the runtime row, which clears the session's
	// projected execution identity before commit. Deletion must still complete.
	removePersisted.Store(true)
	if err := svc.DeleteSessionWithIdentity(ctx, sessionID, expected); err != nil {
		t.Fatalf("delete after persisted runtime cleanup = %v", err)
	}
	if stops.Load() != 2 {
		t.Fatalf("delete retry stop calls = %d, want 2", stops.Load())
	}
	if _, err := repo.GetTaskSession(ctx, sessionID); !errors.Is(err, models.ErrTaskSessionNotFound) {
		t.Fatalf("session lookup after confirmed delete = %v, want not found", err)
	}
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3
// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.5
func TestSessionShutdownConfirmedRefusesActiveLaunch(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const (
		taskID    = "task-launch-confirm"
		sessionID = "session-launch-confirm"
	)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	manager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return "", lifecycle.ErrNoExecutionForSession
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)

	releaseLaunch, err := svc.sessionAdmissions.addLaunch(sessionID)
	if err != nil {
		t.Fatalf("add launch admission: %v", err)
	}
	if svc.sessionShutdownConfirmed(ctx, sessionID, nil, models.ErrExecutorRunningNotFound) {
		t.Fatal("shutdown confirmed while an admitted launch remained active")
	}
	releaseLaunch()
	if !svc.sessionShutdownConfirmed(ctx, sessionID, nil, models.ErrExecutorRunningNotFound) {
		t.Fatal("quiescent session was not confirmed after launch admission drained")
	}
}

type sessionShutdownRecordingLSP struct {
	stopCalls atomic.Int32
}

func (*sessionShutdownRecordingLSP) HasActiveLSPLease(string) bool             { return false }
func (*sessionShutdownRecordingLSP) HasActiveLSPLeaseForExecution(string) bool { return false }
func (l *sessionShutdownRecordingLSP) StopLSPLeasesForSession(string)          { l.stopCalls.Add(1) }
func (*sessionShutdownRecordingLSP) StopLSPLeasesForTask(string)               {}
func (*sessionShutdownRecordingLSP) StopLSPLeasesForExecution(string)          {}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.2
// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
func TestSessionShutdownStopPreparationHasServerBudgetAndNoBusySideEffects(t *testing.T) {
	ctx := context.Background()
	const (
		taskID      = "task-stop-server-budget"
		sessionID   = "session-stop-server-budget"
		executionID = "execution-stop-server-budget"
	)
	previousBudget := sessionShutdownOperationBudget
	sessionShutdownOperationBudget = 100 * time.Millisecond
	t.Cleanup(func() { sessionShutdownOperationBudget = previousBudget })

	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	seedSessionShutdownExecution(t, repo, taskID, sessionID, executionID, models.ExecutorRunningStatusRunning)
	var stopCalls atomic.Int32
	manager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return executionID, nil
		},
		stopAgentWithReasonFunc: func(context.Context, string, string, bool) error {
			stopCalls.Add(1)
			return nil
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
	svc.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
	lsp := &sessionShutdownRecordingLSP{}
	svc.SetLSPLeaseLifecycle(lsp)
	var retryCancelled atomic.Bool
	svc.transientRetries.Store(sessionID, &transientRetryEntry{
		taskID: taskID,
		cancel: func() { retryCancelled.Store(true) },
	})

	locked := make(chan struct{})
	release := make(chan struct{})
	holderDone := make(chan struct{})
	go func() {
		defer close(holderDone)
		svc.executor.WithSessionOwnership(sessionID, func() {
			close(locked)
			<-release
		})
	}()
	<-locked

	started := time.Now()
	err := svc.StopSessionAndWait(ctx, sessionID, "busy stop", true)
	elapsed := time.Since(started)
	close(release)
	<-holderDone

	if !errors.Is(err, ErrSessionOperationBusy) {
		t.Fatalf("busy stop error = %v, want ErrSessionOperationBusy", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("busy stop blocked for %s despite server budget %s", elapsed, sessionShutdownOperationBudget)
	}
	if stopCalls.Load() != 0 {
		t.Fatalf("busy stop called runtime %d times", stopCalls.Load())
	}
	if lsp.stopCalls.Load() != 0 {
		t.Fatalf("busy stop stopped LSP leases %d times", lsp.stopCalls.Load())
	}
	if retryCancelled.Load() {
		t.Fatal("busy stop reset transient retry state")
	}
	if _, ok := svc.transientRetries.Load(sessionID); !ok {
		t.Fatal("busy stop removed transient retry ownership")
	}
	session, err := repo.GetTaskSession(ctx, sessionID)
	if err != nil || session.State != models.TaskSessionStateWaitingForInput {
		t.Fatalf("session after busy stop = %+v, err=%v", session, err)
	}
}
