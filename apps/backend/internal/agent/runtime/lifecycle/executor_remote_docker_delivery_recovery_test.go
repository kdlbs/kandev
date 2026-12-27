package lifecycle

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentruntime "github.com/kandev/kandev/internal/agentruntime"
)

func TestRemoteDockerReconnectsDeliveryAfterTransportLoss(t *testing.T) {
	setup := func(t *testing.T) (*remoteDockerRecoveryFixture, *ExecutorInstance) {
		fixture := newRemoteDockerRecoveryFixture(t, "running", remoteDockerRecoveryInstance{})
		record := fixture.record("saved-token", "")
		return fixture, &ExecutorInstance{
			InstanceID: record.AgentExecutionID, SessionID: record.SessionID, TaskID: record.TaskID,
			RuntimeName: agentruntime.RuntimeRemoteDocker, ContainerID: record.ContainerID,
			Metadata: record.Metadata, AuthToken: "saved-token",
		}
	}
	var reconnector deliveryInstanceReconnector
	lose := func(fixture *remoteDockerRecoveryFixture, instance *ExecutorInstance) {
		fixture.executor.targets[instance.InstanceID] = map[string]interface{}{MetadataKeySSHHost: "build-box"}
		delete(fixture.executor.sessions, instance.InstanceID)
	}

	t.Run("adopts the running container", func(t *testing.T) {
		fixture, instance := setup(t)
		reconnector, _ = any(fixture.executor).(deliveryInstanceReconnector)
		require.NotNil(t, reconnector)
		lose(fixture, instance)
		refresh, err := reconnector.ReconnectDeliveryInstance(t.Context(), instance)
		require.NoError(t, err)
		require.Empty(t, fixture.executor.sessions, "a staged connection is not visible yet")
		published := false
		require.NoError(t, refresh.Commit(func() { published = true }))
		require.True(t, published)
		require.Same(t, fixture.remoteSession, fixture.executor.sessions[instance.InstanceID])
		refresh.Abort()
		_, err = refresh.Instance.Client.GetStatus(t.Context())
		require.NoError(t, err, "a late abort must not close the committed connection")
		require.Zero(t, fixture.createInstanceCalls())
		require.Zero(t, fixture.engineMutationCalls())
	})
	t.Run("leaves a live connection alone", func(t *testing.T) {
		fixture, instance := setup(t)
		reconnector, _ = any(fixture.executor).(deliveryInstanceReconnector)
		require.NotNil(t, reconnector)
		lose(fixture, instance)
		fixture.executor.sessions[instance.InstanceID] = &remoteDockerSession{}
		refresh, err := reconnector.ReconnectDeliveryInstance(t.Context(), instance)
		require.NoError(t, err)
		require.Nil(t, refresh)
	})
	t.Run("does not revive a stopped instance", func(t *testing.T) {
		fixture, instance := setup(t)
		reconnector, _ = any(fixture.executor).(deliveryInstanceReconnector)
		require.NotNil(t, reconnector)
		_, err := reconnector.ReconnectDeliveryInstance(t.Context(), instance)
		require.ErrorIs(t, err, ErrDeliveryTransportUnavailable)

		reconnector, _ = any(fixture.executor).(deliveryInstanceReconnector)
		require.NotNil(t, reconnector)
		lose(fixture, instance)
		refresh, err := reconnector.ReconnectDeliveryInstance(t.Context(), instance)
		require.NoError(t, err)
		fixture.executor.forgetTarget(instance.InstanceID)
		require.ErrorIs(t, refresh.Commit(func() { t.Fatal("published after stop") }), ErrDeliveryOwnerMismatch)
		refresh.Abort()
		require.Empty(t, fixture.executor.sessions)
	})
}

func TestRemoteDockerDeliveryRefreshRejectsCancelledAndCompetingOwners(t *testing.T) {
	for _, competing := range []bool{false, true} {
		t.Run(map[bool]string{false: "cancelled", true: "competing"}[competing], func(t *testing.T) {
			fixture := newRemoteDockerRecoveryFixture(t, "running", remoteDockerRecoveryInstance{})
			record := fixture.record("saved-token", "")
			instance := &ExecutorInstance{InstanceID: record.AgentExecutionID, SessionID: record.SessionID, TaskID: record.TaskID, RuntimeName: agentruntime.RuntimeRemoteDocker, ContainerID: record.ContainerID, Metadata: record.Metadata, AuthToken: "saved-token"}
			fixture.executor.targets[instance.InstanceID] = map[string]interface{}{MetadataKeySSHHost: "build-box"}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			refresh, err := fixture.executor.ReconnectDeliveryInstance(ctx, instance)
			require.NoError(t, err)
			winner := &remoteDockerSession{}
			if competing {
				fixture.executor.sessions[instance.InstanceID] = winner
			} else {
				cancel()
			}
			require.Error(t, refresh.Commit(func() { t.Fatal("published stale connection") }))
			refresh.Abort()
			refresh.Abort()
			if competing {
				require.Same(t, winner, fixture.executor.sessions[instance.InstanceID])
			} else {
				require.Empty(t, fixture.executor.sessions)
			}
			require.Nil(t, fixture.remoteSession.takeAgentctlClient())
			require.Zero(t, fixture.createInstanceCalls())
			require.Zero(t, fixture.engineMutationCalls())
		})
	}
}

func TestDeliveryReconciliationRemoteDockerBudget(t *testing.T) {
	sm := &StreamManager{restoreSSHDelivery: func(context.Context, *AgentExecution) error { return nil }}
	now := time.Unix(1, 0)
	for _, runtime := range []agentruntime.Runtime{agentruntime.RuntimeSSH, agentruntime.RuntimeRemoteDocker, agentruntime.RuntimeDocker} {
		for _, connected := range []bool{false, true} {
			budget := sm.deliveryBudget(&AgentExecution{RuntimeName: runtime}, &fakeDeliveryReconciliationPeer{streamOpen: connected}, now)
			restore := !connected && runtime != agentruntime.RuntimeDocker
			require.Equal(t, restore, budget.restoreSSH)
			window := deliveryReconciliationWindow
			if restore {
				window = SSHDeliveryRecoveryWindow
			}
			require.Equal(t, now.Add(window), budget.deadline)
		}
	}
}

func TestRemoteDockerRecoveredStreamDialLossReconcilesPendingTurn(t *testing.T) {
	execution := newDeliveryReconciliationTestExecution()
	execution.RuntimeName = agentruntime.RuntimeRemoteDocker
	execution.agentctl = ackTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.WriteHeader(http.StatusOK)
		case "/api/v1/agent/delivery":
			conn, _, err := http.NewResponseController(w).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			_ = conn.Close()
		default:
			http.NotFound(w, r)
		}
	})
	sm := newDeliveryReconciliationTestManager(newReconciliationTestClock())
	t.Cleanup(sm.Wait)
	sm.delivery = &recordingAgentDeliveryRepository{}
	calls := 0
	sm.restoreSSHDelivery = func(_ context.Context, current *AgentExecution) error {
		require.Same(t, execution, current)
		calls++
		return ErrDeliveryOwnerMismatch
	}
	sm.ReconnectAll(execution)
	require.Equal(t, 1, calls, "an adopted turn must reconcile even if transport fails before establishing the updates stream")
}
