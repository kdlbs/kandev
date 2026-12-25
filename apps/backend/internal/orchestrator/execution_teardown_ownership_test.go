package orchestrator

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	orchestratorexec "github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestClaimForcedExecutionCleanup_UsesExactExecutionClaim(t *testing.T) {
	svc := newCoordinatorStopTestService(
		setupTestRepo(t),
		newMockTaskRepo(),
		&mockAgentManager{},
	)
	guard, release := svc.acquireCancelInFlightGuard("session-claim")
	guard.Lock()
	require.True(t, svc.claimExecutionTeardown(
		"session-claim",
		"execution-old",
		executionTeardownIntentGraceful,
	))
	guard.Unlock()
	release()

	require.True(t, svc.claimForcedExecutionCleanup("session-claim", "execution-new"))
	require.False(t, svc.claimForcedExecutionCleanup("session-claim", "execution-new"))
	require.False(t, svc.claimForcedExecutionCleanup("session-claim", "execution-old"))
}

func TestRegisterExecutionStopOwner_SuppressesOrphanCleanupAndRecordsForceEscalation(t *testing.T) {
	svc := newCoordinatorStopTestService(
		setupTestRepo(t),
		newMockTaskRepo(),
		&mockAgentManager{},
	)

	svc.RegisterExecutionStopOwner("session-owner", "execution-owner", false)
	require.False(t, svc.claimForcedExecutionCleanup("session-owner", "execution-owner"))

	svc.RegisterExecutionStopOwner("session-owner", "execution-owner", true)
	value, ok := svc.executionTeardownClaims.Load(
		terminalExecutionKey("session-owner", "execution-owner"),
	)
	require.True(t, ok)
	claim, ok := value.(executionTeardownClaim)
	require.True(t, ok)
	require.Equal(t, executionTeardownIntentForce, claim.intent)
}

func TestRegisterExecutionReplacementStopOwner_AcceptsHeldSessionGuard(t *testing.T) {
	svc := newCoordinatorStopTestService(
		setupTestRepo(t),
		newMockTaskRepo(),
		&mockAgentManager{},
	)
	const (
		sessionID   = "session-replacement-owner"
		executionID = "execution-replacement-owner"
	)
	guard, release := svc.acquireCancelInFlightGuard(sessionID)
	guard.Lock()
	ctx := withCancelInFlightGuardHeldForSession(context.Background(), sessionID)
	registered := svc.RegisterExecutionReplacementStopOwner(ctx, sessionID, executionID)
	preservesTurn := svc.executionTeardownPreservesActiveTurn(sessionID, executionID)
	guard.Unlock()
	release()

	require.True(t, registered, "a launch holding the session guard must still claim stop ownership")
	require.True(t, preservesTurn, "replacement teardown must preserve the active turn")
}

func TestRegisterExecutionReplacementStopOwner_AcceptsReplacementGuardMarker(t *testing.T) {
	const (
		taskID      = "task-replacement-owner-resume"
		sessionID   = "session-replacement-owner-resume"
		executionID = "execution-replacement-owner-resume"
	)
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateCreated)
	svc := newCoordinatorStopTestService(
		repo,
		newMockTaskRepo(),
		&mockAgentManager{},
	)
	guard, release := svc.acquireCancelInFlightGuard(sessionID)
	guard.Lock()
	ctx := withCancelInFlightGuardHeldForSession(context.Background(), sessionID)
	ctx = withExecutionReplacementStopOwnerGuardHeldForSession(ctx, sessionID)
	attempt, owner, err := svc.beginResumeAttempt(ctx, taskID, sessionID)
	require.NoError(t, err)
	require.True(t, owner)
	defer attempt.finish(svc.resumeAttemptStore())
	launchCtx := cancellableResumeContext(attempt)
	require.False(t, cancelInFlightGuardHeldForSession(launchCtx, sessionID),
		"resume attempts must not carry general session-guard ownership into lifecycle work")
	registered := svc.RegisterExecutionReplacementStopOwner(launchCtx, sessionID, executionID)
	preservesTurn := svc.executionTeardownPreservesActiveTurn(sessionID, executionID)
	guard.Unlock()
	release()

	require.True(t, registered, "resume launch must claim stop ownership while its caller holds the session guard")
	require.True(t, preservesTurn, "replacement teardown must preserve the active turn")
}

// @covers AC-TASKS-RUNTIME-CLEANUP-001.1
func TestRegisterExecutionStopOwner_ContendedGuardDoesNotBlock(t *testing.T) {
	svc := newCoordinatorStopTestService(
		setupTestRepo(t),
		newMockTaskRepo(),
		&mockAgentManager{},
	)
	const (
		sessionID   = "session-contended"
		executionID = "execution-contended"
	)
	guard, release := svc.acquireCancelInFlightGuard(sessionID)
	guardLocked := false
	t.Cleanup(func() {
		if guardLocked {
			guard.Unlock()
		}
		release()
	})
	guard.Lock()
	guardLocked = true

	started := make(chan struct{})
	done := make(chan struct{})
	go func() {
		close(started)
		svc.RegisterExecutionStopOwner(sessionID, executionID, false)
		close(done)
	}()
	<-started

	select {
	case <-done:
		_, claimed := svc.executionTeardownClaims.Load(terminalExecutionKey(sessionID, executionID))
		require.False(t, claimed)
	case <-time.After(time.Second):
		guard.Unlock()
		guardLocked = false
		<-done
		t.Fatal("advisory stop-owner registration blocked on the session guard")
	}
}

func TestHandleAgentStopped_OwnedPredecessorDoesNotCancelStartingReplacement(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const (
		taskID         = "task-stale-stop"
		sessionID      = "session-stale-stop"
		oldExecutionID = "execution-stale-stop"
	)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateStarting)

	svc := newCoordinatorStopTestService(repo, newMockTaskRepo(), &mockAgentManager{})
	svc.RegisterExecutionStopOwner(sessionID, oldExecutionID, true)

	svc.handleAgentStopped(ctx, watcher.AgentEventData{
		TaskID:           taskID,
		SessionID:        sessionID,
		AgentExecutionID: oldExecutionID,
	})

	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateStarting, session.State)
}

func TestCleanupAgentExecution_CancelledSessionUsesExactExecutionOwnership(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-cleanup-claim", "session-cleanup-claim", models.TaskSessionStateRunning)
	require.NoError(t, repo.UpdateTaskSessionState(
		ctx,
		"session-cleanup-claim",
		models.TaskSessionStateCancelled,
		"task archived",
	))

	stopCalls := make(chan stopAgentCall, 2)
	manager := &mockAgentManager{
		stopAgentWithReasonFunc: func(_ context.Context, executionID, reason string, force bool) error {
			stopCalls <- stopAgentCall{ExecutionID: executionID, Reason: reason, Force: force}
			return nil
		},
	}
	svc := newCoordinatorStopTestService(repo, newMockTaskRepo(), manager)
	svc.RegisterExecutionStopOwner("session-cleanup-claim", "execution-snapshot", true)

	svc.cleanupAgentExecution("execution-snapshot", "task-cleanup-claim", "session-cleanup-claim")
	svc.cleanupAgentExecution("execution-late", "task-cleanup-claim", "session-cleanup-claim")

	select {
	case call := <-stopCalls:
		require.Equal(t, "execution-late", call.ExecutionID)
		require.True(t, call.Force)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for unclaimed execution cleanup")
	}
	select {
	case duplicate := <-stopCalls:
		t.Fatalf("claimed snapshot execution was stopped twice: %#v", duplicate)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestReapPromptUnreadyExecution_StopsOnlyWhenRecoveryOwnsExecution(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-recovery-owner", "session-recovery-owner", models.TaskSessionStateWaitingForInput)

	var stopCalls atomic.Int32
	manager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return "execution-recovery-owner", nil
		},
		stopAgentWithReasonFunc: func(context.Context, string, string, bool) error {
			stopCalls.Add(1)
			return nil
		},
	}
	svc := newCoordinatorStopTestService(repo, newMockTaskRepo(), manager)
	svc.RegisterExecutionStopOwner("session-recovery-owner", "execution-recovery-owner", true)

	err := svc.reapPromptUnreadyExecution(
		ctx,
		"session-recovery-owner",
		errors.New("agent never became prompt-ready"),
	)

	require.Error(t, err)
	require.Zero(t, stopCalls.Load(), "recovery must not duplicate coordinator-owned teardown")
}

func TestReapPromptUnreadyExecution_RetiresActivityAfterForcedStop(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const (
		taskID      = "task-recovery-activity"
		sessionID   = "session-recovery-activity"
		executionID = "execution-recovery-activity"
	)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)

	manager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return executionID, nil
		},
		stopAgentWithReasonFunc: func(context.Context, string, string, bool) error {
			return nil
		},
	}
	svc := newCoordinatorStopTestService(repo, newMockTaskRepo(), manager)
	svc.registerBackgroundWork(sessionID, "orphaned-work", executionID, "work")
	svc.markForegroundIdle(sessionID)

	require.NoError(t, svc.reapPromptUnreadyExecution(
		ctx,
		sessionID,
		errors.New("agent never became prompt-ready"),
	))
	_, ok := turnActivityRecord(t, svc, sessionID)
	require.False(t, ok, "forced prompt-readiness teardown retained activity")
}

func TestReapPromptUnreadyExecution_DoesNotResumeAfterConcurrentCancellation(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-recovery-race", "session-recovery-race", models.TaskSessionStateWaitingForInput)

	stopEntered := make(chan struct{})
	releaseStop := make(chan struct{})
	manager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return "execution-recovery-race", nil
		},
		stopAgentWithReasonFunc: func(context.Context, string, string, bool) error {
			close(stopEntered)
			<-releaseStop
			return nil
		},
	}
	svc := newCoordinatorStopTestService(repo, newMockTaskRepo(), manager)
	reapDone := make(chan error, 1)
	go func() {
		reapDone <- svc.reapPromptUnreadyExecution(
			ctx,
			"session-recovery-race",
			errors.New("agent never became prompt-ready"),
		)
	}()

	coordinatorStopAwaitSignal(t, stopEntered, "prompt recovery stop")
	svc.RegisterExecutionStopOwner("session-recovery-race", "execution-recovery-race", true)
	require.NoError(t, repo.UpdateTaskSessionState(
		ctx,
		"session-recovery-race",
		models.TaskSessionStateCancelled,
		"stopped by parent task via MCP",
	))
	close(releaseStop)

	err := <-reapDone
	require.ErrorIs(t, err, orchestratorexec.ErrSessionStateSuperseded)
}

func TestStopSession_GracefulTeardownClaimSuppressesLateForceCleanup(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-legacy-stop", "session-legacy-stop", models.TaskSessionStateRunning)

	stopCalls := make(chan stopAgentCall, 2)
	allowGracefulStop := make(chan struct{})
	gracefulStopDone := make(chan struct{})
	manager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return "execution-legacy-stop", nil
		},
		stopAgentWithReasonFunc: func(_ context.Context, executionID, reason string, force bool) error {
			stopCalls <- stopAgentCall{ExecutionID: executionID, Reason: reason, Force: force}
			if !force {
				<-allowGracefulStop
				close(gracefulStopDone)
			}
			return nil
		},
	}
	svc := newCoordinatorStopTestService(repo, newMockTaskRepo(), manager)

	require.NoError(t, svc.StopSession(ctx, "session-legacy-stop", "legacy graceful stop", false))
	first := <-stopCalls
	require.Equal(t, "execution-legacy-stop", first.ExecutionID)
	require.False(t, first.Force)

	svc.cleanupAgentExecution("execution-legacy-stop", "task-legacy-stop", "session-legacy-stop")
	close(allowGracefulStop)
	coordinatorStopAwaitSignal(t, gracefulStopDone, "legacy graceful teardown")
	select {
	case duplicate := <-stopCalls:
		t.Fatalf("late terminal cleanup duplicated legacy teardown: %#v", duplicate)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestSessionShutdownStopOwnerRollbackRemovesOnlyOwnClaim(t *testing.T) {
	const (
		sessionID   = "session-rollback-owner"
		executionID = "execution-rollback-owner"
	)
	key := terminalExecutionKey(sessionID, executionID)
	newService := func() *Service {
		return newCoordinatorStopTestService(
			setupTestRepo(t),
			newMockTaskRepo(),
			&mockAgentManager{},
		)
	}

	t.Run("removes the exact claim installed by this registration", func(t *testing.T) {
		svc := newService()
		rollback := svc.registerExecutionStopOwnerWithRollback(sessionID, executionID, false)
		require.NotNil(t, rollback)
		value, ok := svc.executionTeardownClaims.Load(key)
		require.True(t, ok)
		installed, ok := value.(executionTeardownClaim)
		require.True(t, ok)
		require.Equal(t, executionTeardownIntentGraceful, installed.intent)

		rollback()
		_, exists := svc.executionTeardownClaims.Load(key)
		require.False(t, exists)
	})

	t.Run("does not remove a newer claim after installing its own", func(t *testing.T) {
		svc := newService()
		rollback := svc.registerExecutionStopOwnerWithRollback(sessionID, executionID, false)
		require.NotNil(t, rollback)

		newer := executionTeardownClaim{
			intent:    executionTeardownIntentForce,
			expiresAt: time.Now().Add(time.Minute),
		}
		svc.executionTeardownClaims.Store(key, newer)
		rollback()

		value, ok := svc.executionTeardownClaims.Load(key)
		require.True(t, ok)
		current, ok := value.(executionTeardownClaim)
		require.True(t, ok)
		require.Equal(t, newer, current)
	})

	t.Run("restores the previous graceful claim after a failed force upgrade", func(t *testing.T) {
		svc := newService()
		existing := executionTeardownClaim{
			intent:    executionTeardownIntentGraceful,
			expiresAt: time.Now().Add(time.Minute),
		}
		svc.executionTeardownClaims.Store(key, existing)

		rollback := svc.registerExecutionStopOwnerWithRollback(sessionID, executionID, true)
		require.NotNil(t, rollback)
		value, ok := svc.executionTeardownClaims.Load(key)
		require.True(t, ok)
		upgraded, ok := value.(executionTeardownClaim)
		require.True(t, ok)
		require.Equal(t, executionTeardownIntentForce, upgraded.intent)

		rollback()
		value, ok = svc.executionTeardownClaims.Load(key)
		require.True(t, ok)
		restored, ok := value.(executionTeardownClaim)
		require.True(t, ok)
		require.Equal(t, existing, restored)
	})
}

func TestRegisterExecutionReplacementStopOwner_TakesOverOnlyFailureCleanup(t *testing.T) {
	const sessionID, executionID = "session-takeover", "execution-takeover"
	ctx := context.Background()
	cleanup := func(svc *Service, reason string) bool {
		return svc.cleanupAgentExecutionWithReason(ctx, executionID, "task-takeover", sessionID, reason)
	}
	t.Run("finished failure cleanup", func(t *testing.T) {
		svc := newCoordinatorStopTestService(setupTestRepo(t), newMockTaskRepo(), &mockAgentManager{})
		require.True(t, cleanup(svc, agentruntime.StopReasonRecoverableAgentFailure))
		require.True(t, svc.RegisterExecutionReplacementStopOwner(ctx, sessionID, executionID))
		require.True(t, svc.executionTeardownPreservesActiveTurn(sessionID, executionID))
	})
	t.Run("failure cleanup still stopping", func(t *testing.T) {
		manager := &mockAgentManager{}
		svc := newCoordinatorStopTestService(setupTestRepo(t), newMockTaskRepo(), manager)
		var registered bool
		manager.stopAgentWithReasonFunc = func(context.Context, string, string, bool) error {
			registered = svc.RegisterExecutionReplacementStopOwner(ctx, sessionID, executionID)
			return errors.New("stop acknowledgment unavailable")
		}
		require.False(t, cleanup(svc, agentruntime.StopReasonRecoverableAgentFailure))
		require.True(t, registered)
		require.True(t, svc.executionTeardownPreservesActiveTurn(sessionID, executionID),
			"a failed cleanup must not release the replacement's claim")
	})
	t.Run("other cleanup", func(t *testing.T) {
		svc := newCoordinatorStopTestService(setupTestRepo(t), newMockTaskRepo(), &mockAgentManager{})
		require.True(t, cleanup(svc, "task stopped"))
		require.False(t, svc.RegisterExecutionReplacementStopOwner(ctx, sessionID, executionID))
	})
	t.Run("requested stop", func(t *testing.T) {
		svc := newCoordinatorStopTestService(setupTestRepo(t), newMockTaskRepo(), &mockAgentManager{})
		svc.RegisterExecutionStopOwner(sessionID, executionID, true)
		require.False(t, svc.RegisterExecutionReplacementStopOwner(ctx, sessionID, executionID))
		require.False(t, svc.executionTeardownPreservesActiveTurn(sessionID, executionID))
	})
	t.Run("requested stop joining failure cleanup blocks takeover", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			force bool
		}{
			{name: "graceful", force: false},
			{name: "forced", force: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				svc := newCoordinatorStopTestService(setupTestRepo(t), newMockTaskRepo(), &mockAgentManager{})
				claim, claimed := svc.claimExecutionCleanup(sessionID, executionID, agentruntime.StopReasonRecoverableAgentFailure)
				require.True(t, claimed)
				require.True(t, claim.failureCleanup)

				rollback := svc.registerExecutionStopOwnerWithRollback(sessionID, executionID, tc.force)
				require.NotNil(t, rollback)
				require.False(t, svc.RegisterExecutionReplacementStopOwner(ctx, sessionID, executionID))
				require.False(t, svc.executionTeardownPreservesActiveTurn(sessionID, executionID))

				// Rolling back the stop registration restores takeover eligibility only when unmodified.
				rollback()
				require.True(t, svc.RegisterExecutionReplacementStopOwner(ctx, sessionID, executionID))
				require.True(t, svc.executionTeardownPreservesActiveTurn(sessionID, executionID))
			})
		}
	})
	t.Run("claim token prevents rollback from deleting takeover and preserves completion", func(t *testing.T) {
		svc := newCoordinatorStopTestService(setupTestRepo(t), newMockTaskRepo(), &mockAgentManager{})
		claim, claimed := svc.claimExecutionCleanup(sessionID, executionID, agentruntime.StopReasonRecoverableAgentFailure)
		require.True(t, claimed)
		require.True(t, claim.failureCleanup)
		require.False(t, claim.preserveActiveTurn)

		// Replacement takes over before cleanup completes or rolls back.
		require.True(t, svc.RegisterExecutionReplacementStopOwner(ctx, sessionID, executionID))

		// Rollback with the returned marked token leaves the replacement claim intact.
		svc.executionTeardownClaims.CompareAndDelete(terminalExecutionKey(sessionID, executionID), claim)
		require.True(t, svc.executionTeardownPreservesActiveTurn(sessionID, executionID))

		// Successful stop completion records cleanupCompleted without clearing preserveActiveTurn.
		svc.completeExecutionTeardownClaim(sessionID, executionID, claim)
		after, ok := svc.executionTeardownClaimFor(sessionID, executionID)
		require.True(t, ok)
		require.True(t, after.preserveActiveTurn)
		require.True(t, after.cleanupCompleted)
	})
}
