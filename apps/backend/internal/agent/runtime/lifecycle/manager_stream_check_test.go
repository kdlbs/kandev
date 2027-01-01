package lifecycle

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type streamCheckFakeClock struct {
	ticks chan time.Time
}

func newStreamCheckFakeClock() *streamCheckFakeClock {
	return &streamCheckFakeClock{ticks: make(chan time.Time)}
}

func (c *streamCheckFakeClock) advance(t *testing.T) {
	t.Helper()
	select {
	case c.ticks <- time.Now():
	case <-time.After(2 * time.Second):
		t.Fatal("stream check loop did not consume a check interval")
	}
}

func TestStreamCheckRestoresDetachedAgent(t *testing.T) {
	peer := newRecoveryStreamPeer(t, []agentctl.AgentEvent{
		recoveryFrame(5, "replayed after the check"),
	})
	peer.setUnreachable(true)
	repository := newRecoveryStreamRepository()
	repository.mu.Lock()
	repository.cursor.ReceivedSequence = 4
	repository.cursor.ProjectedSequence = 4
	repository.mu.Unlock()

	manager, _ := createTestManagerWithTracking()
	t.Cleanup(func() {
		manager.closeStopCh()
		manager.streamManager.Wait()
		manager.wg.Wait()
	})
	manager.streamManager.setAgentDeliveryRepository(repository)
	manager.streamManager.reattachBackoff = []time.Duration{time.Millisecond}
	clock := newStreamCheckFakeClock()
	manager.streamCheckTicks = clock.ticks

	execution := newRecoveryTestExecution(peer)
	require.NoError(t, manager.executionStore.Add(execution))
	manager.streamManager.handleUpdatesStreamDrop(
		context.Background(), execution, failedRecoveryProcessor(manager, execution, errors.New("transient")), 0, nil,
	)
	waitStreamReattachReleased(t, execution)
	require.Equal(t, v1.AgentStatusReady, executionStatus(manager, execution.ID),
		"the idle session must remain ready after its retries are exhausted")
	require.Zero(t, peer.connectionCount())

	peer.setUnreachable(false)
	manager.startStreamCheckLoop(manager.stopContext)
	manager.startStreamCheckLoop(manager.stopContext)
	clock.advance(t)
	clock.advance(t)

	require.Eventually(t, func() bool {
		_, projected, cursor := repository.snapshot()
		return peer.connectionCount() == 1 &&
			peer.client.HasAgentStream() &&
			cursor == 5 && projected[5] == 1
	}, 3*time.Second, 5*time.Millisecond,
		"the stream check must re-attach from the projected cursor after retries were exhausted")
	require.Equal(t, []uint64{4}, peer.connectionAfters())
	require.Zero(t, execution.promptGenerationSnapshot(), "stream recovery must not send a prompt")
}

func TestStreamCheckSkipsIneligibleExecutions(t *testing.T) {
	peer := newRecoveryStreamPeer(t, nil)
	manager, _ := createTestManagerWithTracking()
	t.Cleanup(func() {
		manager.closeStopCh()
		manager.streamManager.Wait()
		manager.wg.Wait()
	})
	manager.streamManager.reattachBackoff = []time.Duration{time.Millisecond}
	manager.streamManager.setAgentDeliveryRepository(newRecoveryStreamRepository())
	clock := newStreamCheckFakeClock()
	manager.streamCheckTicks = clock.ticks

	add := func(name string, configure func(*AgentExecution)) *AgentExecution {
		execution := newRecoveryTestExecution(peer)
		execution.ID = "stream-check-" + name
		execution.TaskID = "stream-check-task-" + name
		execution.SessionID = "stream-check-session-" + name
		if configure != nil {
			configure(execution)
		}
		require.NoError(t, manager.executionStore.Add(execution))
		return execution
	}
	add("launching", func(execution *AgentExecution) {
		execution.Status = v1.AgentStatusStarting
	})
	add("stopping", func(execution *AgentExecution) {
		execution.cancelStartupRecovery()
	})
	add("stopped", func(execution *AgentExecution) {
		execution.Status = v1.AgentStatusStopped
	})
	add("rebinding", func(execution *AgentExecution) {
		execution.expectWorkspaceRebindDisconnect(execution.startupAttemptSnapshot())
	})
	add("suspended", func(execution *AgentExecution) {
		execution.beginIdleSuspension()
	})
	add("passthrough", func(execution *AgentExecution) {
		execution.IsPassthrough = true
	})
	add("legacy", func(execution *AgentExecution) {
		execution.DeliveryMode = DurableDeliveryLegacy
	})
	add("blocked", func(execution *AgentExecution) {
		for sequence := uint64(1); sequence <= streamProcessingFailureLimit; sequence++ {
			execution.recordStreamProcessingFailure(0, 0, sequence)
		}
	})
	add("scheduled_reattach", func(execution *AgentExecution) {
		execution.streamReattachMu.Lock()
		execution.streamReattachActive = true
		execution.streamReattachMu.Unlock()
	})
	add("ssh_unresolved_submission", func(execution *AgentExecution) {
		execution.RuntimeName = agentruntime.RuntimeSSH
		execution.setDeliverySubmissionID("ssh-pending-submission")
	})
	add("remote_docker_unresolved_submission", func(execution *AgentExecution) {
		execution.RuntimeName = agentruntime.RuntimeRemoteDocker
		execution.setDeliverySubmissionID("remote-docker-pending-submission")
	})
	kubernetesRefresh := add("kubernetes_transport_restore", func(execution *AgentExecution) {
		execution.RuntimeName = agentruntime.RuntimeKubernetes
	})
	require.True(t, kubernetesRefresh.remoteInstanceLifecycleMu.TryLock())
	t.Cleanup(func() {
		kubernetesRefresh.remoteInstanceLifecycleMu.Unlock()
	})
	add("uninitialized", func(execution *AgentExecution) {
		execution.setSessionInitialized(false)
	})
	add("no_client", func(execution *AgentExecution) {
		execution.agentctl = nil
	})
	reconciling := add("active_reconciliation", nil)
	cycle, joined := manager.streamManager.beginDeliveryReconciliation(
		context.Background(), DeliveryReconciliationIdentity{ExecutionID: reconciling.ID},
	)
	require.NotNil(t, cycle)
	require.False(t, joined)
	t.Cleanup(func() {
		manager.streamManager.finishDeliveryReconciliation(cycle, DeliveryReconciliationResult{})
	})

	attachedPeer := newRecoveryStreamPeer(t, nil)
	attachedCtx, cancelAttached := context.WithCancel(context.Background())
	t.Cleanup(cancelAttached)
	require.NoError(t, attachedPeer.client.StreamUpdates(
		attachedCtx, func(agentctl.AgentEvent) {}, nil, nil,
	))
	require.True(t, attachedPeer.client.HasAgentStream())
	attached := newRecoveryTestExecution(attachedPeer)
	attached.ID = "stream-check-attached"
	attached.TaskID = "stream-check-task-attached"
	attached.SessionID = "stream-check-session-attached"
	require.NoError(t, manager.executionStore.Add(attached))
	require.Eventually(t, func() bool {
		return attachedPeer.connectionCount() == 1
	}, time.Second, time.Millisecond, "the attached stream must be accepted before the check")

	pendingClient, pendingStatusCalls := newPendingUpdatesDialPeer(t)
	pending := newRecoveryTestExecution(peer)
	pending.ID = "stream-check-dialing"
	pending.TaskID = "stream-check-task-dialing"
	pending.SessionID = "stream-check-session-dialing"
	pending.agentctl = pendingClient
	require.NoError(t, manager.executionStore.Add(pending))

	manager.startStreamCheckLoop(manager.stopContext)
	manager.startStreamCheckLoop(manager.stopContext)
	clock.advance(t)
	require.Never(t, func() bool {
		return peer.statusCallCount() != 0 ||
			peer.connectionCount() != 0 ||
			attachedPeer.statusCallCount() != 0 ||
			attachedPeer.connectionCount() != 1 ||
			pendingStatusCalls.Load() != 0
	}, 100*time.Millisecond, 5*time.Millisecond,
		"ineligible or attached executions must not be probed or dialed")

	manager.closeStopCh()
	stopped := make(chan struct{})
	go func() {
		manager.wg.Wait()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("stream check loop did not end with the manager")
	}
	manager.streamManager.Wait()
}

func TestStreamCheckRecoversIdleTransportRuntimes(t *testing.T) {
	cases := []struct {
		name    string
		runtime agentruntime.Runtime
	}{
		{name: "ssh", runtime: agentruntime.RuntimeSSH},
		{name: "kubernetes", runtime: agentruntime.RuntimeKubernetes},
		{name: "remote_docker", runtime: agentruntime.RuntimeRemoteDocker},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			peer := newRecoveryStreamPeer(t, []agentctl.AgentEvent{
				recoveryFrame(1, "recovered after idle transport loss"),
			})
			repository := newRecoveryStreamRepository()
			manager, _ := createTestManagerWithTracking()
			t.Cleanup(func() {
				manager.closeStopCh()
				manager.streamManager.Wait()
				manager.wg.Wait()
			})
			manager.streamManager.setAgentDeliveryRepository(repository)
			manager.streamManager.reattachBackoff = []time.Duration{time.Millisecond}
			execution := newRecoveryTestExecution(peer)
			execution.RuntimeName = tc.runtime
			execution.recordDeliveryStreamFailure(0, ErrDeliveryTransportUnavailable)
			require.NoError(t, manager.executionStore.Add(execution))

			manager.checkMissingAgentStreams(context.Background())
			require.Eventually(t, func() bool {
				_, projected, cursor := repository.snapshot()
				return peer.connectionCount() == 1 &&
					peer.client.HasAgentStream() &&
					cursor == 1 && projected[1] == 1
			}, 3*time.Second, 5*time.Millisecond,
				"an idle session on a transport-owning runtime with no active restore must be recovered")
		})
	}
}

func TestStreamCheckWaitsForDrainingConnection(t *testing.T) {
	peer := newRecoveryStreamPeer(t, []agentctl.AgentEvent{
		recoveryFrame(1, "draining event"),
	})
	repository := newRecoveryStreamRepository()
	projecting := make(chan struct{})
	releaseProjection := make(chan struct{})
	var releaseOnce sync.Once
	t.Cleanup(func() {
		releaseOnce.Do(func() { close(releaseProjection) })
	})
	var blockOnce sync.Once
	repository.fail = func(_ *models.AgentDeliveryEvent, _ int) error {
		blockOnce.Do(func() {
			repository.mu.Unlock()
			close(projecting)
			<-releaseProjection
			repository.mu.Lock()
		})
		return nil
	}
	manager, _ := createTestManagerWithTracking()
	t.Cleanup(func() {
		manager.closeStopCh()
		manager.streamManager.Wait()
		manager.wg.Wait()
	})
	manager.streamManager.setAgentDeliveryRepository(repository)
	manager.streamManager.reattachBackoff = []time.Duration{time.Millisecond}
	execution := newRecoveryTestExecution(peer)
	require.NoError(t, manager.executionStore.Add(execution))

	require.NoError(t, manager.streamManager.dialUpdatesStream(execution, nil, updatesStreamDialOptions{}))
	select {
	case <-projecting:
	case <-time.After(2 * time.Second):
		t.Fatal("the first connection did not enter event projection")
	}
	require.Equal(t, 1, peer.connectionCount())
	peer.mu.Lock()
	for _, conn := range peer.conns {
		_ = conn.Close()
	}
	peer.mu.Unlock()
	require.Eventually(t, func() bool {
		return !peer.client.HasAgentStream()
	}, 2*time.Second, time.Millisecond,
		"the draining connection must clear the client's live-stream handle before its handler finishes")

	manager.checkMissingAgentStreams(context.Background())
	require.Never(t, func() bool {
		return peer.connectionCount() != 1
	}, 100*time.Millisecond, time.Millisecond,
		"the check must not dial a replacement while the old connection is still draining")

	releaseOnce.Do(func() { close(releaseProjection) })
	require.Eventually(t, func() bool {
		_, projected, cursor := repository.snapshot()
		return peer.connectionCount() == 2 &&
			cursor == 1 && projected[1] == 1
	}, 3*time.Second, 5*time.Millisecond,
		"the drop handler must still re-attach after processing drains, without replaying the event twice")
}

func newPendingUpdatesDialPeer(t *testing.T) (*agentctl.Client, *atomic.Int32) {
	t.Helper()
	var statusCalls atomic.Int32
	requestSeen := make(chan struct{})
	var requestOnce sync.Once
	release := make(chan struct{})
	var releaseOnce sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/status":
			statusCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"agent_status":"running"}`))
		case "/api/v1/agent/stream":
			requestOnce.Do(func() { close(requestSeen) })
			<-release
		default:
			http.NotFound(w, r)
		}
	}))
	parsed, err := url.Parse(server.URL)
	require.NoError(t, err)
	port, err := strconv.Atoi(parsed.Port())
	require.NoError(t, err)
	client := agentctl.NewClient(parsed.Hostname(), port, newTestLogger())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil)
	}()
	select {
	case <-requestSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("pending updates-stream dial did not reach the server")
	}
	t.Cleanup(func() {
		releaseOnce.Do(func() { close(release) })
		cancel()
		client.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Errorf("pending updates-stream dial did not return")
		}
		server.Close()
	})
	return client, &statusCalls
}
