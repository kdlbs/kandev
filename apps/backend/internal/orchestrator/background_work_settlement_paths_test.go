package orchestrator

import (
	"context"
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	agentruntime "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/stretchr/testify/require"
)

// TestOwnedTeardownSettlesOpenBackgroundWork covers the replacement path: the
// process that owned the workloads ended, so the rows settle before the
// successor can take over.
func TestOwnedTeardownSettlesOpenBackgroundWork(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const (
		taskID      = "task-owned-teardown"
		sessionID   = "session-owned-teardown"
		executionID = "execution-owned-teardown"
	)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateStarting)

	svc := newCoordinatorStopTestService(repo, newMockTaskRepo(), &mockAgentManager{})
	observer := &settlingBackgroundWorkObserver{}
	svc.SetBackgroundWorkObserver(observer)
	svc.RegisterExecutionStopOwner(sessionID, executionID, true)

	svc.handleAgentStopped(ctx, watcher.AgentEventData{
		TaskID:           taskID,
		SessionID:        sessionID,
		AgentExecutionID: executionID,
	})

	require.Equal(t, []string{sessionID}, observer.settledSessions())
}

// TestOwnedTeardownSettlementDoesNotWaitForHeldLifecycleLock reproduces the
// incident's replacement path: the resume owner holds the session lifecycle
// lock across a prompt-readiness reap, and the reap's StopExecution publishes
// agent.stopped synchronously on the same goroutine. Settlement must not wait
// for the lock the caller already holds, and the rows must settle in place
// before the caller can launch a successor.
func TestOwnedTeardownSettlementDoesNotWaitForHeldLifecycleLock(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const (
		taskID      = "task-reap-held-lock"
		sessionID   = "session-reap-held-lock"
		executionID = "execution-reap-held-lock"
	)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)

	observer := &settlingBackgroundWorkObserver{}
	published := make(chan struct{})
	var stopCalls atomic.Int32
	var svc *Service
	manager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return executionID, nil
		},
		stopAgentWithReasonFunc: func(stopCtx context.Context, execID, _ string, _ bool) error {
			stopCalls.Add(1)
			// MemoryEventBus runs this handler synchronously on the stop
			// publisher's goroutine, exactly as the prompt-readiness stop does.
			svc.handleAgentStopped(stopCtx, watcher.AgentEventData{
				TaskID: taskID, SessionID: sessionID, AgentExecutionID: execID,
			})
			close(published)
			return nil
		},
	}
	svc = newCoordinatorStopTestService(repo, newMockTaskRepo(), manager)
	svc.SetBackgroundWorkObserver(observer)

	type reapResult struct {
		err     error
		settled []string
	}
	done := make(chan reapResult, 1)
	go func() {
		// Mirror ensureSessionRunningWithAttemptAndBinding and the resume
		// pipeline, which hold this lock across the reap and the relaunch.
		release := svc.acquireSessionLifecycleLock(sessionID)
		defer release()
		err := svc.reapPromptUnreadyExecution(ctx, sessionID, errors.New("agent never became prompt-ready"))
		done <- reapResult{err: err, settled: observer.settledSessions()}
	}()

	select {
	case result := <-done:
		require.NoError(t, result.err)
		require.Equal(t, []string{sessionID}, result.settled,
			"rows must settle before the lifecycle owner can relaunch")
	case <-time.After(5 * time.Second):
		t.Fatal("prompt-readiness reclaim waited for the lifecycle lock it already held")
	}
	select {
	case <-published:
	default:
		t.Fatal("the prompt-readiness stop did not publish agent.stopped")
	}
	require.EqualValues(t, 1, stopCalls.Load())
}

// TestOwnedTeardownKeepsWorkWithLiveSuccessorOpen covers the retained-successor
// boundary: a live process still owns its workloads.
func TestOwnedTeardownKeepsWorkWithLiveSuccessorOpen(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const (
		taskID      = "task-live-successor"
		sessionID   = "session-live-successor"
		executionID = "execution-live-successor"
	)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateRunning)
	seedExecutorRunning(t, repo, sessionID, taskID, executionID)

	agentManager := &mockAgentManager{
		isAgentRunningFn: func(context.Context, string) bool { return true },
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return executionID, nil
		},
		rowLivenessFn: func(*models.ExecutorRunning) models.ProcessLiveness {
			return models.ProcessLivenessAlive
		},
	}
	svc := newCoordinatorStopTestService(repo, newMockTaskRepo(), agentManager)
	observer := &settlingBackgroundWorkObserver{}
	svc.SetBackgroundWorkObserver(observer)

	svc.settleBackgroundWorkAfterTeardown(ctx, sessionID, executionID)

	require.Empty(t, observer.settledSessions())
}

// TestOwnedTeardownKeepsWorkWhenLivenessProbeFails keeps an uncertain probe on
// the safe side: only verified process death settles a workload.
func TestOwnedTeardownKeepsWorkWhenLivenessProbeFails(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const (
		taskID      = "task-probe-failure"
		sessionID   = "session-probe-failure"
		executionID = "execution-probe-failure"
	)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateRunning)

	agentManager := &failingAgentLivenessProbe{mockAgentManager: &mockAgentManager{}}
	svc := newCoordinatorStopTestService(repo, newMockTaskRepo(), agentManager)
	observer := &settlingBackgroundWorkObserver{}
	svc.SetBackgroundWorkObserver(observer)

	svc.settleBackgroundWorkAfterTeardown(ctx, sessionID, executionID)

	require.Empty(t, observer.settledSessions())
}

type idleCleanupResultManager struct {
	*mockAgentManager
	cleanup func() bool
}

func (m *idleCleanupResultManager) CleanupStaleExecutionBySessionIDIfCurrentResult(
	context.Context, string, string, time.Time,
) (bool, error) {
	return m.cleanup(), nil
}

// @covers AC-AGENTS-BACKGROUND-WORK-010.1
func TestIdleReclaimSettlesOpenBackgroundWork(t *testing.T) {
	for _, name := range []string{"tracked", "untracked", "rotated", "refreshed", "alive", "unknown", "recovery", "repair failure"} {
		t.Run(name, func(t *testing.T) { checkIdleSettlement(t, name) })
	}
}

func checkIdleSettlement(t *testing.T, name string) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	const taskID, sessionID = "task-reclaim-settle", "session-reclaim-settle"
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	row := &models.ExecutorRunning{
		ID: sessionID, SessionID: sessionID, TaskID: taskID, AgentExecutionID: "exec",
		ResumeToken: "resume-keep", Runtime: agentruntime.RuntimeStandalone,
		Status: models.ExecutorRunningStatusRunning, LocalPID: 4242,
	}
	require.NoError(t, repo.UpsertExecutorRunning(ctx, row))
	for _, id := range []string{"one", "two"} {
		seedStartupLaunchWorkload(t, repo, taskID, sessionID, id, id, "running")
	}
	seedStartupLaunchWorkload(t, repo, taskID, sessionID, "done", "done", "completed")
	recovery := false
	manager := idleSettlementManager(t, repo, row, name, &recovery)
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
	svc.turnService = &inactiveTurnService{}
	svc.SetPendingRemoteRecoveryChecker(func(string, string) bool { return recovery })
	svc.SetBackgroundWorkObserver(taskservice.NewService(taskservice.Repos{BackgroundWork: repo}, nil, testLogger(), taskservice.RepositoryDiscoveryConfig{}))
	recorded := &recordingEventBus{}
	svc.eventBus = recorded
	err := svc.reclaimIdleSession(ctx, sessionID)
	if name == "repair failure" {
		require.ErrorContains(t, err, "repair rejected")
	} else {
		require.NoError(t, err)
	}
	released := name == "tracked" || name == "untracked"
	if released {
		require.NoError(t, svc.reclaimIdleSession(ctx, sessionID))
	}
	stored, err := repo.GetExecutorRunningBySessionID(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, row.AgentExecutionID, stored.AgentExecutionID)
	require.Equal(t, "resume-keep", stored.ResumeToken)
	want := "running"
	if released {
		require.Equal(t, models.ExecutorRunningStatusStopped, stored.Status)
		require.Zero(t, stored.LocalPID)
		want = "ended"
	} else {
		require.Equal(t, models.ExecutorRunningStatusRunning, stored.Status)
	}
	for id, state := range map[string]string{"one": want, "two": want, "done": "completed"} {
		work, err := repo.GetBackgroundWorkload(ctx, sessionID, id)
		require.NoError(t, err)
		require.Equal(t, state, work.State)
		require.Nil(t, work.ExitCode)
	}
	var published []string
	for _, update := range backgroundWorkUpdates(recorded) {
		published = append(published, update.WorkID)
	}
	if released {
		require.ElementsMatch(t, []string{"one", "two"}, published)
	} else {
		require.Empty(t, published)
	}
}

func idleSettlementManager(t *testing.T, repo *sqliterepo.Repository, row *models.ExecutorRunning, name string, recovery *bool) *idleCleanupResultManager {
	t.Helper()
	ctx := t.Context()
	return &idleCleanupResultManager{mockAgentManager: &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) { return "", nil },
		rowLivenessFn: func(*models.ExecutorRunning) models.ProcessLiveness {
			switch name {
			case "alive":
				return models.ProcessLivenessAlive
			case "unknown":
				return models.ProcessLivenessUnknown
			default:
				return models.ProcessLivenessDead
			}
		},
	}, cleanup: func() bool {
		switch name {
		case "rotated", "refreshed":
			if name == "rotated" {
				row.AgentExecutionID = "successor"
			}
			_, err := repo.DB().ExecContext(ctx, `UPDATE executors_running SET agent_execution_id = ?, updated_at = ? WHERE session_id = ?`, row.AgentExecutionID, row.UpdatedAt.Add(time.Second), row.SessionID)
			require.NoError(t, err)
		case "recovery":
			*recovery = true
		case "repair failure":
			_, err := repo.DB().ExecContext(ctx, "CREATE TRIGGER reject_repair BEFORE UPDATE ON executors_running BEGIN SELECT RAISE(FAIL, 'repair rejected'); END")
			require.NoError(t, err)
		}
		return name == "tracked"
	}}
}

// @covers AC-AGENTS-BACKGROUND-WORK-010.1
func TestIdleReaperRetriesBackgroundSettlement(t *testing.T) {
	for _, successor := range []bool{false, true} {
		name := "same execution"
		if successor {
			name = "successor"
		}
		t.Run(name, func(t *testing.T) { checkIdleSettlementRetry(t, successor) })
	}
}

func checkIdleSettlementRetry(t *testing.T, successor bool) {
	t.Helper()
	ctx := t.Context()
	repo := setupTestRepo(t)
	const taskID, sessionID = "task-retry", "session-retry"
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	row := &models.ExecutorRunning{SessionID: sessionID, TaskID: taskID, AgentExecutionID: "original",
		ResumeToken: "resume", Runtime: agentruntime.RuntimeStandalone, Status: models.ExecutorRunningStatusRunning, LocalPID: 4242}
	require.NoError(t, repo.UpsertExecutorRunning(ctx, row))
	seedStartupLaunchWorkload(t, repo, taskID, sessionID, "shell", "call", "running")
	manager := &idleCleanupResultManager{mockAgentManager: &mockAgentManager{
		rowLivenessFn: func(row *models.ExecutorRunning) models.ProcessLiveness {
			if row.LocalPID == 0 {
				return models.ProcessLivenessUnknown
			}
			return models.ProcessLivenessDead
		},
	}, cleanup: func() bool { return false }}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
	svc.turnService = &inactiveTurnService{}
	svc.idleReaper = newIdleSessionReaper()
	svc.SetBackgroundWorkObserver(taskservice.NewService(taskservice.Repos{BackgroundWork: repo}, nil, testLogger(), taskservice.RepositoryDiscoveryConfig{}))
	recorded := &recordingEventBus{}
	svc.eventBus = recorded
	_, err := repo.DB().ExecContext(ctx, "CREATE TRIGGER reject_settle BEFORE UPDATE ON task_session_background_work BEGIN SELECT RAISE(FAIL, 'settlement unavailable'); END")
	require.NoError(t, err)
	require.NoError(t, svc.reclaimIdleSession(ctx, sessionID))
	stopped, err := repo.GetExecutorRunningBySessionID(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, models.ExecutorRunningStatusStopped, stopped.Status)
	require.Zero(t, stopped.LocalPID)
	work, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell")
	require.NoError(t, err)
	require.Equal(t, "running", work.State)
	require.Empty(t, backgroundWorkUpdates(recorded))
	_, err = repo.DB().ExecContext(ctx, "DROP TRIGGER reject_settle")
	require.NoError(t, err)
	if successor {
		stopped.AgentExecutionID = "successor"
		require.NoError(t, repo.UpsertExecutorRunning(ctx, stopped))
	}
	svc.reclaimIdleSessionsOnce(ctx)
	svc.reclaimIdleSessionsOnce(ctx)
	work, err = repo.GetBackgroundWorkload(ctx, sessionID, "shell")
	require.NoError(t, err)
	if successor {
		require.Equal(t, "running", work.State)
		require.Empty(t, backgroundWorkUpdates(recorded))
	} else {
		require.Equal(t, "ended", work.State)
		require.Len(t, backgroundWorkUpdates(recorded), 1)
	}
}

func TestDeferredBackgroundWorkSettlementStopsWithService(t *testing.T) {
	repo := setupTestRepo(t)
	const (
		taskID    = "task-deferred-settle-stop"
		sessionID = "session-deferred-settle-stop"
	)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	svc := newCoordinatorStopTestService(repo, newMockTaskRepo(), &mockAgentManager{})
	observer := &settlingBackgroundWorkObserver{}
	svc.SetBackgroundWorkObserver(observer)

	release := svc.acquireSessionLifecycleLock(sessionID)
	svc.settleBackgroundWorkWithoutWaiting(context.Background(), sessionID, "execution-ended")
	svc.stopBackgroundWorkSettleWorkers()
	release()

	require.Eventually(t, func() bool {
		svc.backgroundWorkSettleMu.Lock()
		defer svc.backgroundWorkSettleMu.Unlock()
		if svc.backgroundWorkSettleDrain == nil {
			return false
		}
		select {
		case <-svc.backgroundWorkSettleDrain:
			return true
		default:
			return false
		}
	}, time.Second, 10*time.Millisecond)
	require.Empty(t, observer.settledSessions(), "shutdown must cancel deferred settlement before it acquires the lifecycle lock")
}

// TestStartupSettlementSettlesReconciledDeadProcess covers the real startup
// shape recorded in the incident: reconciliation terminalizes the row and
// clears its local PID before settlement runs, so the real liveness classifier
// answers Unknown. The ended row status is the surviving stop evidence.
func TestStartupSettlementSettlesReconciledDeadProcess(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	now := time.Now().UTC()
	const (
		taskID      = "task-startup-settle"
		sessionID   = "session-startup-settle"
		executionID = "exec-startup-settle"
	)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:               sessionID,
		SessionID:        sessionID,
		TaskID:           taskID,
		AgentExecutionID: executionID,
		ResumeToken:      "resume-keep",
		Runtime:          agentruntime.RuntimeStandalone,
		Status:           models.ExecutorRunningStatusFailed,
		LocalPID:         0,
		CreatedAt:        now,
		UpdatedAt:        now,
	}))

	agentManager := &mockAgentManager{
		isAgentRunning: false,
		// Production has no in-memory execution after the restart; only the
		// persisted row remains.
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return "", lifecycle.ErrNoExecutionForSession
		},
		// The real classifier: Unknown for a standalone row whose PID was cleared.
		rowLivenessFn: lifecycle.RowProcessLiveness,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentManager)
	svc.turnService = &inactiveTurnService{}
	observer := &settlingBackgroundWorkObserver{open: []string{sessionID}}
	svc.SetBackgroundWorkObserver(observer)

	svc.settleOrphanedBackgroundWorkOnStartup(ctx)

	require.Equal(t, []string{sessionID}, observer.settledSessions())
}

// TestStartupSettlementKeepsLiveRowOpen uses the real classifier for a row
// whose recorded process is alive, and asserts startup leaves its work open.
func TestStartupSettlementKeepsLiveRowOpen(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	now := time.Now().UTC()
	const (
		taskID      = "task-startup-live"
		sessionID   = "session-startup-live"
		executionID = "exec-startup-live"
	)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:               sessionID,
		SessionID:        sessionID,
		TaskID:           taskID,
		AgentExecutionID: executionID,
		ResumeToken:      "resume-keep",
		Runtime:          agentruntime.RuntimeStandalone,
		Status:           models.ExecutorRunningStatusRunning,
		LocalPID:         os.Getpid(),
		CreatedAt:        now,
		UpdatedAt:        now,
	}))

	agentManager := &mockAgentManager{
		isAgentRunningFn: func(context.Context, string) bool { return true },
		rowLivenessFn:    lifecycle.RowProcessLiveness,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentManager)
	svc.turnService = &inactiveTurnService{}
	observer := &settlingBackgroundWorkObserver{open: []string{sessionID}}
	svc.SetBackgroundWorkObserver(observer)

	svc.settleOrphanedBackgroundWorkOnStartup(ctx)

	require.Empty(t, observer.settledSessions())
}

func seedStartupLaunchMessage(
	t *testing.T,
	repo *sqliterepo.Repository,
	taskID, sessionID, callID string,
	payload *streams.NormalizedPayload,
) {
	t.Helper()
	require.NoError(t, repo.CreateMessage(context.Background(), &models.Message{
		ID:            "message-" + callID,
		TaskSessionID: sessionID,
		TaskID:        taskID,
		TurnID:        "turn-startup-repair",
		AuthorType:    models.MessageAuthorAgent,
		Type:          models.MessageTypeToolCall,
		Metadata: map[string]interface{}{
			"tool_call_id": callID,
			"normalized":   payload,
		},
	}))
}

func seedStartupLaunchWorkload(
	t *testing.T,
	repo *sqliterepo.Repository,
	taskID, sessionID, shellID, callID, state string,
) {
	t.Helper()
	require.NoError(t, repo.UpsertBackgroundWorkloadAndRun(context.Background(), &models.BackgroundWorkload{
		ID: shellID, TaskID: taskID, SessionID: sessionID, Kind: "shell",
		State: state, SourceCallID: callID, Revision: 1,
	}, &models.BackgroundRun{
		ID: shellID, WorkloadID: shellID, SessionID: sessionID,
		ProviderRunKey: callID, State: state,
	}))
}

// TestStartupReconcilesUnverifiedBackgroundLaunches covers a retained runtime:
// startup repairs only the matched unverified launch, preserves verified and
// terminal siblings, leaves marker-less rows to normal reconciliation, and
// converges on a second pass.
func TestStartupReconcilesUnverifiedBackgroundLaunches(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const taskID, sessionID = "task-startup-repair", "session-startup-repair"
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: "turn-startup-repair", TaskSessionID: sessionID, TaskID: taskID,
	}))

	matchPayload := streams.NewShellExec("gh pr checks --watch", "", "", 0, true)
	matchPayload.SetUnverifiedBackgroundWorkIdentity(streams.BackgroundWorkKindShell, "shell-match", true, false)
	matchPayload.SetBackgroundWorkRunID("shell-match")
	seedStartupLaunchMessage(t, repo, taskID, sessionID, "call-match", matchPayload)
	seedStartupLaunchWorkload(t, repo, taskID, sessionID, "shell-match", "call-match", "running")

	verifiedPayload := streams.NewShellExec("go test ./...", "", "", 0, true)
	verifiedPayload.SetBackgroundWorkIdentity(streams.BackgroundWorkKindShell, "shell-verified", true, false)
	verifiedPayload.SetBackgroundWorkRunID("shell-verified")
	seedStartupLaunchMessage(t, repo, taskID, sessionID, "call-verified", verifiedPayload)
	seedStartupLaunchWorkload(t, repo, taskID, sessionID, "shell-verified", "call-verified", "running")

	markerlessPayload := streams.NewShellExec("unproven shell", "", "", 0, true)
	seedStartupLaunchMessage(t, repo, taskID, sessionID, "call-markerless", markerlessPayload)
	seedStartupLaunchWorkload(t, repo, taskID, sessionID, "shell-markerless", "call-markerless", "running")

	seedStartupLaunchWorkload(t, repo, taskID, sessionID, "shell-terminal", "call-terminal", "completed")

	taskService := taskservice.NewService(
		taskservice.Repos{BackgroundWork: repo}, nil, testLogger(), taskservice.RepositoryDiscoveryConfig{},
	)
	agentManager := &mockAgentManager{
		isAgentRunningFn: func(context.Context, string) bool { return true },
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentManager)
	svc.turnService = &inactiveTurnService{}
	svc.backgroundWorkObserver = taskService
	recorded := &recordingEventBus{}
	svc.eventBus = recorded

	svc.settleOrphanedBackgroundWorkOnStartup(ctx)

	match, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-match")
	require.NoError(t, err)
	require.Equal(t, "unknown", match.State)
	require.Equal(t, int64(2), match.Revision)
	require.Equal(t, "gh pr checks --watch", match.Title)
	matchRun, err := repo.GetBackgroundRun(ctx, sessionID, "shell-match")
	require.NoError(t, err)
	require.Equal(t, "unknown", matchRun.State)

	for _, shellID := range []string{"shell-verified", "shell-markerless"} {
		work, err := repo.GetBackgroundWorkload(ctx, sessionID, shellID)
		require.NoError(t, err)
		require.Equal(t, "running", work.State, "%s must wait for provider evidence", shellID)
	}
	terminal, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-terminal")
	require.NoError(t, err)
	require.Equal(t, "completed", terminal.State)
	updates := backgroundWorkUpdates(recorded)
	require.Len(t, updates, 1)
	require.Equal(t, streams.RunStateUnknown, updates[0].State)
	require.Equal(t, "shell-match", updates[0].WorkID)

	svc.settleOrphanedBackgroundWorkOnStartup(ctx)
	matchAgain, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-match")
	require.NoError(t, err)
	require.Equal(t, int64(2), matchAgain.Revision)
	require.Len(t, backgroundWorkUpdates(recorded), 1, "a second startup must not duplicate the repair")
}

// TestStartupRepairsBackgroundWorkAfterRemoteReattach covers a preserved
// pending remote owner: startup defers the repair, and the exact reattached
// execution triggers it without launching a new agent.
func TestStartupRepairsBackgroundWorkAfterRemoteReattach(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const taskID, sessionID, executionID = "task-remote-repair", "session-remote-repair", "exec-remote-repair"
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: "turn-startup-repair", TaskSessionID: sessionID, TaskID: taskID,
	}))
	payload := streams.NewShellExec("gh pr checks --watch", "", "", 0, true)
	payload.SetUnverifiedBackgroundWorkIdentity(streams.BackgroundWorkKindShell, "shell-remote", true, false)
	payload.SetBackgroundWorkRunID("shell-remote")
	seedStartupLaunchMessage(t, repo, taskID, sessionID, "call-remote", payload)
	seedStartupLaunchWorkload(t, repo, taskID, sessionID, "shell-remote", "call-remote", "running")
	seedExecutorRunning(t, repo, sessionID, taskID, executionID)

	taskService := taskservice.NewService(
		taskservice.Repos{BackgroundWork: repo}, nil, testLogger(), taskservice.RepositoryDiscoveryConfig{},
	)
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	svc.turnService = &inactiveTurnService{}
	svc.backgroundWorkObserver = taskService
	recorded := &recordingEventBus{}
	svc.eventBus = recorded
	svc.SetPendingRemoteRecoveryChecker(func(id, execution string) bool {
		return id == sessionID && execution == executionID
	})

	svc.settleOrphanedBackgroundWorkOnStartup(ctx)
	work, err := repo.GetBackgroundWorkload(ctx, sessionID, "shell-remote")
	require.NoError(t, err)
	require.Equal(t, "running", work.State, "startup must defer a pending remote owner")
	require.Empty(t, backgroundWorkUpdates(recorded))

	_, err = repo.DB().Exec(`CREATE TRIGGER reject_deferred_repair BEFORE UPDATE ON task_session_background_runs
		BEGIN SELECT RAISE(ABORT, 'injected deferred repair failure'); END`)
	require.NoError(t, err)
	svc.handleAgentRunning(ctx, watcher.AgentEventData{
		TaskID: taskID, SessionID: sessionID, AgentExecutionID: executionID,
	})
	work, err = repo.GetBackgroundWorkload(ctx, sessionID, "shell-remote")
	require.NoError(t, err)
	require.Equal(t, "running", work.State, "a failed repair must keep the pending entry")
	_, pending := svc.deferredBackgroundWorkRepair.Load(sessionID)
	require.True(t, pending, "transient repair failure must remain retryable")

	_, err = repo.DB().Exec(`DROP TRIGGER reject_deferred_repair`)
	require.NoError(t, err)
	svc.handleAgentRunning(ctx, watcher.AgentEventData{
		TaskID: taskID, SessionID: sessionID, AgentExecutionID: executionID,
	})
	work, err = repo.GetBackgroundWorkload(ctx, sessionID, "shell-remote")
	require.NoError(t, err)
	require.Equal(t, "unknown", work.State)
	require.Equal(t, int64(2), work.Revision)
	updates := backgroundWorkUpdates(recorded)
	require.Len(t, updates, 1)
	require.Equal(t, "shell-remote", updates[0].WorkID)
	_, pending = svc.deferredBackgroundWorkRepair.Load(sessionID)
	require.False(t, pending, "successful repair clears the pending entry")
}
