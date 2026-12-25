package lifecycle

import (
	"context"
	"net/http"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-PLATFORM-DURABLE-AGENT-DELIVERY-006.1
func TestSSHStreamDropRecoversOriginalSubmission(t *testing.T) {
	for _, tc := range []struct {
		name      string
		lostAfter time.Duration
		competing bool
	}{
		{"watchdog reports loss after first retry budget", 15 * time.Second, false},
		{"long outage", 90 * time.Second, false},
		{"another caller replaced client during backoff", time.Second, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mgr, rt, execution, old, _ := newSSHDeliveryManager(t)
			require.NoError(t, old.client.Close())
			clock := newReconciliationTestClock()
			start := clock.Now()
			sm := mgr.streamManager
			sm.reconciliationNow = clock.Now
			if tc.lostAfter == 90*time.Second {
				// The first terminal lookup precedes projection of the offline answer.
				settle := sm.deliverySubmissionSettler
				sm.deliverySubmissionSettler = func(context.Context, *AgentExecution, DeliveryReconciliationIdentity, *journal.Submission) (bool, error) {
					sm.deliverySubmissionSettler = settle
					return false, ErrUncertainPromptDelivery
				}
			}
			replaced := false
			sm.reconciliationWait = func(ctx context.Context, d time.Duration) error {
				require.NoError(t, clock.Wait(ctx, d))
				if !replaced && clock.Now().Sub(start) >= tc.lostAfter {
					rt.transportTeardown(execution.ID, old, "test_disconnect", 0)
					if tc.competing {
						require.NoError(t, mgr.reconnectSSHDelivery(ctx, execution))
					}
					replaced = true
				}
				return nil
			}
			result := sm.reconcileDisconnectedSubmission(t.Context(), execution)
			require.Equal(t, DeliveryReconciliationTerminalSettled, result.Outcome, "%+v", result)
			require.True(t, replaced)
			require.Equal(t, "prompt-ssh", result.Identity.SubmissionID)
		})
	}
}

func TestSSHStreamDropStopsBeforeSuccessor(t *testing.T) {
	mgr, _, execution, old, _ := newSSHDeliveryManager(t)
	require.NoError(t, old.client.Close())
	sm := mgr.streamManager
	sm.reconciliationWait = func(context.Context, time.Duration) error {
		execution.setDeliverySubmissionID("successor")
		return nil
	}
	result := sm.reconcileDisconnectedSubmission(t.Context(), execution)
	require.Equal(t, DeliveryReconciliationOwnerMismatch, result.Outcome)
	require.Equal(t, "successor", execution.deliverySubmissionIDSnapshot())
}

func TestSSHRecoveryOmittedTerminalEvidence(t *testing.T) {
	mgr := newTestManager(t)
	snapshot := &RemoteRecoverySnapshot{
		RecoverySourcePresent: true, RecoveryPhase: models.AgentDeliveryRecoveryUncertain,
		SessionID: "session-ssh", RecoverySubmissionID: "prompt-ssh", RecoveryStreamID: "stream-ssh",
		RecoveryIncarnationID: "incarnation-ssh", RecoveryHarnessGeneration: 1,
	}
	for _, tc := range []struct {
		name   string
		change func(*journal.Submission)
	}{
		{"retained", nil},
		{"foreign incarnation", func(s *journal.Submission) { s.IncarnationID = "other" }},
		{"foreign stream", func(s *journal.Submission) { s.StreamID = "other" }},
		{"missing terminal", func(s *journal.Submission) { s.TerminalEventRetained = false }},
		{"beyond high water", func(s *journal.Submission) { s.TerminalSequence = 2 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			submission := sshDeliveryRecoveryTerminalSubmission()
			if tc.change != nil {
				tc.change(&submission)
			}
			rt, record, _ := sshDeliveryRecoveryFixtureWithAgentStreamAndSubmission(t, "native-execution-id", http.NotFound, submission)
			instances, _, err := rt.RecoverInstancesDetailed(t.Context(), []*models.ExecutorRunning{record})
			require.NoError(t, err)
			require.Len(t, instances, 1)
			instance := instances[0]
			status, err := instance.Client.GetDeliveryStatus(t.Context(), "stream-ssh")
			require.NoError(t, err)
			status.Stream = &journal.Stream{StreamID: status.StreamID, SessionID: status.SessionID, IncarnationID: status.IncarnationID, HarnessGeneration: 1, HighWater: 1, FirstRetained: 1}
			instance.DeliveryStatus = status
			require.Empty(t, status.Submissions)
			err = mgr.settledRemoteRecoveryDeliveryEvidence(t.Context(), snapshot, instance)
			if tc.change == nil {
				require.NoError(t, err)
				status.SubmissionsTruncated = true
				require.Error(t, mgr.settledRemoteRecoveryDeliveryEvidence(t.Context(), snapshot, instance))
				status.SubmissionsTruncated = false
				status.Submissions = []journal.SubmissionSummary{{ID: "successor"}}
				require.Error(t, mgr.settledRemoteRecoveryDeliveryEvidence(t.Context(), snapshot, instance))
			} else {
				require.Error(t, err)
			}
		})
	}
}

func TestSSHStreamDropBoundsTransportRetries(t *testing.T) {
	mgr, _, execution, old, _ := newSSHDeliveryManager(t)
	require.NoError(t, old.client.Close())
	clock := newReconciliationTestClock()
	start := clock.Now()
	sm := mgr.streamManager
	sm.reconciliationNow, sm.reconciliationWait = clock.Now, clock.Wait
	result := sm.reconcileDisconnectedSubmission(t.Context(), execution)
	require.Equal(t, DeliveryReconciliationTransportUnavailable, result.Outcome)
	require.GreaterOrEqual(t, clock.Now().Sub(start), 290*time.Second)
	require.LessOrEqual(t, clock.Now().Sub(start), 5*time.Minute)
	require.Less(t, result.Attempts, 60)
}

func TestSSHStreamDropSharesReconnectAndCancelsOnStop(t *testing.T) {
	mgr, _, execution, _, _ := newSSHDeliveryManager(t)
	sm := mgr.streamManager
	entered := make(chan struct{}, 2)
	sm.restoreSSHDelivery = func(ctx context.Context, _ *AgentExecution) error {
		entered <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}
	done := make(chan DeliveryReconciliationResult, 2)
	reconnect := func() { done <- sm.reconcileDisconnectedSubmission(t.Context(), execution) }
	go reconnect()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("restore did not start")
	}
	go reconnect()
	waitForReconciliationJoin(t, sm, execution.ID)
	sm.cancelDeliveryReconciliation(execution.ID)
	for range 2 {
		select {
		case result := <-done:
			require.ErrorIs(t, result.Err, context.Canceled)
		case <-time.After(5 * time.Second):
			t.Fatal("Stop did not cancel reconnect")
		}
	}
	require.Empty(t, entered)
}

func TestSSHDeliveryRecoveryKeepsOwnerAfterReplay(t *testing.T) {
	f := newSettledHistoricalFixture(t)
	f.row.Runtime = agentruntime.RuntimeSSH
	f.snapshot.Runtime = string(agentruntime.RuntimeSSH)
	f.snapshot.EnvironmentExecutorType = string(models.ExecutorTypeSSH)
	f.snapshot.SessionState = models.TaskSessionStateWaitingForInput
	mgr := f.manager(t)
	initial := *f.snapshot
	initial.SessionState = models.TaskSessionStateRunning
	initial.RecoveryPhase = models.AgentDeliveryRecoveryUncertain
	initial.RecoveryRevision--
	initial.RecoverableDeliveryPending = true
	entry := &remoteRecoveryRetry{record: f.row, snapshot: &initial}
	stream := &journal.Stream{
		SessionID: f.sessionID, StreamID: f.streamID, IncarnationID: f.incarnationID,
		HarnessGeneration: 2, HighWater: 1, FirstRetained: 1,
	}
	ri := &ExecutorInstance{
		RuntimeName:             agentruntime.RuntimeSSH,
		agentSessionAssociation: &agentctl.AgentSessionAssociation{AgentStatus: agentProcessStatusRunning},
		DeliveryStatus: &agentctl.DeliveryStatus{
			StorageCapability: journal.StorageCapability{Version: journal.CurrentVersion, Durable: true},
			SessionID:         f.sessionID, StreamID: f.streamID, IncarnationID: f.incarnationID,
			HarnessGeneration: 2, Stream: stream,
		},
	}
	check := func() error {
		pinned, err := mgr.verifyReplayedSSHDelivery(t.Context(), entry, ri)
		if err != nil {
			return err
		}
		return mgr.validatePinnedRemoteRecoveryDelivery(t.Context(), entry, pinned)
	}
	require.NoError(t, check())
	initial.RecoveryPhase = models.AgentDeliveryRecoveryReconnecting
	require.NoError(t, check())
	stream.HighWater++
	require.Error(t, check(), "SQL must prove projection through the authenticated high-water")
	pending := mgr.queueRemoteRecovery(f.row, &initial)
	require.True(t, mgr.beginRemoteRecovery(pending))
	candidate := &AgentExecution{ID: f.executionID, SessionID: f.sessionID, TaskID: f.row.TaskID}
	require.NoError(t, mgr.registerRecoveredRemoteExecution(pending, candidate))
	mgr.removeFailedRemoteReplay(pending, candidate)
	mgr.finishRemoteRecoveryAttempt(pending)
	_, err := mgr.pinForegroundRemoteRecoveryOwner(t.Context(), pending)
	require.NoError(t, err)
	require.NoError(t, mgr.validatePendingRemoteStopOwner(t.Context(), pending))
	require.True(t, mgr.beginRemoteRecovery(pending))
	defer mgr.finishRemoteRecoveryAttempt(pending)
	current, ready := mgr.currentRemoteRecoveryOwner(t.Context(), pending)
	require.True(t, ready)
	require.Same(t, pending, mgr.pendingRemoteRecoveryForSession(f.sessionID))
	require.ErrorIs(t, mgr.recoveryGuard.CheckLaunchAllowed(f.sessionID), ErrSessionRecoveryGuarded)
	require.Equal(t, current, pending.snapshot)
	require.Error(t, mgr.settledRemoteRecoveryDeliveryEvidence(t.Context(), pending.snapshot, ri))
	stream.HighWater--
	require.NoError(t, mgr.settledRemoteRecoveryDeliveryEvidence(t.Context(), pending.snapshot, ri))
	require.NoError(t, mgr.registerRecoveredRemoteExecution(pending, candidate))
	cycle, _ := mgr.streamManager.beginDeliveryReconciliation(t.Context(), DeliveryReconciliationIdentity{ExecutionID: f.executionID})
	require.NotNil(t, cycle)
	mgr.streamManager.finishDeliveryReconciliation(cycle, DeliveryReconciliationResult{})
	mgr.removeFailedRemoteReplay(pending, candidate)
	initial.RecoveryRevision--
	require.ErrorIs(t, check(), errRemoteRecoveryFenced)
	initial.RecoveryRevision++
	initial.RecoverySubmissionID = "prior"
	require.ErrorIs(t, check(), errRemoteRecoveryFenced)
	initial.RecoverySubmissionID = f.submissionID
	initial.RouteGeneration++
	require.ErrorIs(t, check(), errRemoteRecoveryFenced)
}

func TestSSHDeliveryRecoveryRetryWaitsForTransport(t *testing.T) {
	mgr, rt, execution, old, writer := newSSHDeliveryManager(t)
	rt.transportTeardown(execution.ID, old, "test_disconnect", 0)
	sm := mgr.streamManager
	rt.mu.Lock()
	delete(rt.sessions, execution.ID)
	rt.mu.Unlock()
	clock := newReconciliationTestClock()
	start := clock.Now()
	sm.reconciliationNow = clock.Now
	sm.reconciliationWait = func(ctx context.Context, delay time.Duration) error {
		require.NoError(t, clock.Wait(ctx, delay))
		if clock.Now().Sub(start) >= 90*time.Second {
			rt.mu.Lock()
			rt.sessions[execution.ID] = old
			rt.mu.Unlock()
		}
		return nil
	}
	result := mgr.RecoverAgentPromptStreamWithIdentity(t.Context(), sshDeliveryRecoveryIdentity(writer.prior))
	require.Equal(t, DeliveryReconciliationTerminalSettled, result.Outcome)
	require.GreaterOrEqual(t, clock.Now().Sub(start), 90*time.Second)
	require.Equal(t, "prompt-ssh", result.Identity.SubmissionID)
}

func TestSSHDeliveryRecoveryCancelsWhileStopHoldsLock(t *testing.T) {
	mgr, _, execution, _, _ := newSSHDeliveryManager(t)
	execution.remoteInstanceLifecycleMu.Lock()
	defer execution.remoteInstanceLifecycleMu.Unlock()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- mgr.reconnectSSHDelivery(ctx, execution) }()
	cancel()
	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("canceled reconnect waited for Stop to release the lifecycle lock")
	}
}
