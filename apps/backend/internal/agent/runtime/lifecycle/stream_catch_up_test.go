package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type catchUpPeer struct {
	server *httptest.Server
	client *agentctl.Client

	mu            sync.Mutex
	frames        []agentctl.AgentEvent
	highWater     uint64
	unreachable   bool
	deliveryCalls int
	statusCalls   int
	connections   []uint64
	conns         []*websocket.Conn
}

func newCatchUpPeer(t *testing.T, frames []agentctl.AgentEvent, highWater uint64) *catchUpPeer {
	t.Helper()
	peer := &catchUpPeer{frames: append([]agentctl.AgentEvent(nil), frames...), highWater: highWater}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/status", func(w http.ResponseWriter, r *http.Request) {
		peer.mu.Lock()
		peer.statusCalls++
		unreachable := peer.unreachable
		peer.mu.Unlock()
		if unreachable {
			http.Error(w, "agentctl unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"agent_status":"running"}`))
	})
	mux.HandleFunc("/api/v1/agent/delivery", func(w http.ResponseWriter, r *http.Request) {
		peer.mu.Lock()
		peer.deliveryCalls++
		highWater := peer.highWater
		unreachable := peer.unreachable
		peer.mu.Unlock()
		if unreachable {
			http.Error(w, "agentctl unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(journal.RecoveryDescriptor{
			StorageCapability: journal.StorageCapability{Version: journal.CurrentProtocolVersion, Durable: true},
			ProcessManagerID:  "catch-up-process-manager",
			SessionID:         recoverySessionID,
			IncarnationID:     recoveryIncarnation,
			HarnessGeneration: 1,
			StreamID:          recoveryStreamID,
			Stream: &journal.Stream{
				SessionID: recoverySessionID, IncarnationID: recoveryIncarnation,
				HarnessGeneration: 1, StreamID: recoveryStreamID,
				HighWater: highWater, FirstRetained: 1,
			},
		})
	})
	mux.HandleFunc("/api/v1/agent/delivery/stream/ack", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/api/v1/mcp/refresh-catalog", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	mux.HandleFunc("/api/v1/agent/stream", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
		peer.mu.Lock()
		peer.connections = append(peer.connections, after)
		peer.conns = append(peer.conns, conn)
		frames := append([]agentctl.AgentEvent(nil), peer.frames...)
		peer.mu.Unlock()
		defer func() { _ = conn.Close() }()
		for _, frame := range frames {
			if frame.DeliverySequence <= after {
				continue
			}
			data, err := json.Marshal(frame)
			if err != nil {
				return
			}
			if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
				return
			}
		}
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	})
	peer.server = httptest.NewServer(mux)
	address, err := url.Parse(peer.server.URL)
	require.NoError(t, err)
	port, err := strconv.Atoi(address.Port())
	require.NoError(t, err)
	peer.client = agentctl.NewClient(address.Hostname(), port, newTestLogger())
	t.Cleanup(func() {
		peer.client.Close()
		peer.mu.Lock()
		for _, conn := range peer.conns {
			_ = conn.Close()
		}
		peer.mu.Unlock()
		peer.server.Close()
	})
	return peer
}

func (p *catchUpPeer) counts() (delivery, status, connections int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.deliveryCalls, p.statusCalls, len(p.connections)
}

func (p *catchUpPeer) connectionAfters() []uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]uint64(nil), p.connections...)
}

func newCatchUpTestManager(t *testing.T, repository AgentDeliveryRepository) *Manager {
	t.Helper()
	manager, _ := createTestManagerWithTracking()
	manager.streamManager.setAgentDeliveryRepository(repository)
	manager.streamManager.reattachBackoff = []time.Duration{time.Millisecond}
	t.Cleanup(func() {
		manager.closeStopCh()
		manager.streamManager.Wait()
		manager.wg.Wait()
	})
	return manager
}

func newCatchUpExecution(peer *catchUpPeer) *AgentExecution {
	execution := &AgentExecution{
		ID: "catch-up-execution", TaskID: "catch-up-task", SessionID: recoverySessionID,
		Status: v1.AgentStatusReady, StartedAt: time.Now().UTC(),
		DeliveryMode:              DurableDeliveryV1,
		DeliveryStreamID:          recoveryStreamID,
		DeliveryIncarnationID:     recoveryIncarnation,
		DeliveryHarnessGeneration: 1,
		promptDoneCh:              make(chan PromptCompletionSignal, 4),
		agentctl:                  peer.client,
	}
	execution.MarkSessionInitializedForTesting()
	return execution
}

func TestStreamCatchUpFastPaths(t *testing.T) {
	t.Run("attached makes no request and does not wait", func(t *testing.T) {
		peer := newCatchUpPeer(t, nil, 1)
		attachedCtx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		require.NoError(t, peer.client.StreamUpdates(attachedCtx, func(agentctl.AgentEvent) {}, nil, nil))
		manager := newCatchUpTestManager(t, newRecoveryStreamRepository())
		execution := newCatchUpExecution(peer)
		require.NoError(t, manager.executionStore.Add(execution))

		start := time.Now()
		require.NoError(t, manager.CatchUpAgentPromptStream(context.Background(), execution.SessionID))
		require.Less(t, time.Since(start), 100*time.Millisecond)
		delivery, status, connections := peer.counts()
		require.Zero(t, delivery)
		require.Zero(t, status)
		require.Equal(t, 1, connections)
	})

	t.Run("legacy and missing executions return without requests", func(t *testing.T) {
		manager := newCatchUpTestManager(t, newRecoveryStreamRepository())
		require.NoError(t, manager.CatchUpAgentPromptStream(context.Background(), "missing-session"))

		peer := newCatchUpPeer(t, nil, 1)
		execution := newCatchUpExecution(peer)
		execution.DeliveryMode = DurableDeliveryLegacy
		require.NoError(t, manager.executionStore.Add(execution))
		require.NoError(t, manager.CatchUpAgentPromptStream(context.Background(), execution.SessionID))
		delivery, status, connections := peer.counts()
		require.Zero(t, delivery)
		require.Zero(t, status)
		require.Zero(t, connections)
	})

	t.Run("blocked execution returns at once", func(t *testing.T) {
		peer := newCatchUpPeer(t, nil, 1)
		manager := newCatchUpTestManager(t, newRecoveryStreamRepository())
		execution := newCatchUpExecution(peer)
		for sequence := uint64(1); sequence <= streamProcessingFailureLimit; sequence++ {
			execution.recordStreamProcessingFailure(0, 0, sequence)
		}
		require.NoError(t, manager.executionStore.Add(execution))

		start := time.Now()
		require.NoError(t, manager.CatchUpAgentPromptStream(context.Background(), execution.SessionID))
		require.Less(t, time.Since(start), 100*time.Millisecond)
		delivery, status, connections := peer.counts()
		require.Zero(t, delivery)
		require.Zero(t, status)
		require.Zero(t, connections)
	})
}

func TestE2EStreamHoldRequiresMockModeAndBlocksDial(t *testing.T) {
	peer := newCatchUpPeer(t, nil, 0)
	manager := newCatchUpTestManager(t, newRecoveryStreamRepository())
	execution := newCatchUpExecution(peer)

	if err := manager.SetE2EStreamHold(execution.SessionID, true); err == nil {
		t.Fatal("stream hold must reject non-mock processes")
	}
	t.Setenv(E2EMockEnvVar, "true")
	require.NoError(t, manager.SetE2EStreamHold(execution.SessionID, true))
	done := make(chan error, 1)
	go func() {
		done <- manager.streamManager.dialUpdatesStream(execution, nil, updatesStreamDialOptions{})
	}()
	require.Never(t, func() bool {
		_, _, connections := peer.counts()
		return connections > 0
	}, 50*time.Millisecond, 5*time.Millisecond, "held stream must not dial")

	require.NoError(t, manager.SetE2EStreamHold(execution.SessionID, false))
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("released stream hold did not resume dialing")
	}
	require.Eventually(t, func() bool {
		_, _, connections := peer.counts()
		return connections == 1
	}, time.Second, 5*time.Millisecond)
}

func TestStreamCatchUpReadsHighWaterOnceAndWaitsForCallbacks(t *testing.T) {
	peer := newCatchUpPeer(t, []agentctl.AgentEvent{
		recoveryFrame(1, "first replayed chunk"),
		recoveryFrame(2, "second replayed chunk"),
	}, 2)
	repository := newRecoveryStreamRepository()
	manager := newCatchUpTestManager(t, repository)
	execution := newCatchUpExecution(peer)
	require.NoError(t, manager.executionStore.Add(execution))

	callbackStarted := make(chan struct{})
	releaseCallback := make(chan struct{})
	release := sync.OnceFunc(func() { close(releaseCallback) })
	var callbackOnce sync.Once
	manager.streamManager.callbacks.OnAgentEventWithGeneration = func(_ *AgentExecution, event agentctl.AgentEvent, _ uint64) {
		if event.DeliverySequence == 2 {
			callbackOnce.Do(func() { close(callbackStarted) })
			<-releaseCallback
		}
	}

	t.Cleanup(release)
	done := make(chan error, 1)
	go func() {
		done <- manager.CatchUpAgentPromptStream(context.Background(), recoverySessionID)
	}()
	select {
	case <-callbackStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("catch-up never processed the journal through lifecycle callbacks")
	}
	_, _, cursor := repository.snapshot()
	require.Equal(t, int64(2), cursor, "projection commits the terminal before its lifecycle callback")
	select {
	case err := <-done:
		t.Fatalf("catch-up returned before lifecycle callbacks completed: %v", err)
	default:
	}
	release()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("catch-up did not finish after lifecycle callbacks completed")
	}
	_, projected, _ := repository.snapshot()
	require.Equal(t, map[int64]int{1: 1, 2: 1}, projected)
	delivery, _, connections := peer.counts()
	require.Equal(t, 2, delivery, "one cursor preflight plus one catch-up high-water read")
	require.Equal(t, 1, connections)
	require.Equal(t, []uint64{0}, peer.connectionAfters())
	require.NoError(t, execution.deliveryStreamFailureSnapshot())
}

func TestStreamCatchUpTimeoutIsBounded(t *testing.T) {
	require.Equal(t, 5*time.Second, defaultStreamCatchUpTimeout)
	previous := streamCatchUpTimeout
	streamCatchUpTimeout = 80 * time.Millisecond
	t.Cleanup(func() { streamCatchUpTimeout = previous })

	peer := newCatchUpPeer(t, []agentctl.AgentEvent{recoveryFrame(1, "only one event")}, 5)
	manager := newCatchUpTestManager(t, newRecoveryStreamRepository())
	execution := newCatchUpExecution(peer)
	require.NoError(t, manager.executionStore.Add(execution))

	start := time.Now()
	err := manager.CatchUpAgentPromptStream(context.Background(), execution.SessionID)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Less(t, time.Since(start), time.Second, "catch-up must stop at its single bound")
	_, status, connections := peer.counts()
	require.GreaterOrEqual(t, status, 1)
	require.Equal(t, 1, connections)
}

func TestStreamCatchUpCancelOneWaiterKeepsWorkerAndOtherWaiter(t *testing.T) {
	peer := newCatchUpPeer(t, []agentctl.AgentEvent{recoveryFrame(1, "shared wake")}, 1)
	repository := newRecoveryStreamRepository()
	manager := newCatchUpTestManager(t, repository)
	execution := newCatchUpExecution(peer)
	require.NoError(t, manager.executionStore.Add(execution))
	t.Setenv(E2EMockEnvVar, "true")
	require.NoError(t, manager.SetE2EStreamHold(recoverySessionID, true))

	firstCtx, cancelFirst := context.WithCancel(context.Background())
	firstDone := make(chan error, 1)
	go func() { firstDone <- manager.CatchUpAgentPromptStream(firstCtx, recoverySessionID) }()
	require.Eventually(t, func() bool {
		return manager.e2eHoldWaiterCount(recoverySessionID) >= 1
	}, 3*time.Second, 5*time.Millisecond, "first catch-up did not reach the shared worker wait")
	secondDone := make(chan error, 1)
	go func() { secondDone <- manager.CatchUpAgentPromptStream(context.Background(), recoverySessionID) }()
	require.Eventually(t, func() bool {
		return manager.e2eHoldWaiterCount(recoverySessionID) >= 2
	}, 3*time.Second, 5*time.Millisecond, "second catch-up did not join the shared worker wait")

	cancelFirst()
	select {
	case err := <-firstDone:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled waiter did not return")
	}
	require.True(t, execution.streamReattachWorkerActive(),
		"cancelling one waiter must not stop the shared worker")
	select {
	case err := <-secondDone:
		t.Fatalf("second waiter returned before the stream was released: %v", err)
	default:
	}
	require.NoError(t, manager.SetE2EStreamHold(recoverySessionID, false))
	select {
	case err := <-secondDone:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("other waiter did not finish after the stream was released")
	}
	_, projected, _ := repository.snapshot()
	require.Equal(t, map[int64]int{1: 1}, projected)
	_, _, connections := peer.counts()
	require.Equal(t, 1, connections, "both waiters must share one worker and one connection")
}

func (m *Manager) e2eHoldWaiterCount(sessionID string) int {
	m.streamManager.e2eStreamHoldMu.Lock()
	hold := m.streamManager.e2eStreamHolds[sessionID]
	m.streamManager.e2eStreamHoldMu.Unlock()
	if hold == nil {
		return 0
	}
	hold.mu.Lock()
	defer hold.mu.Unlock()
	return hold.waiting
}

func TestStreamCatchUpStopsWhenRecoveryBecomesBlocked(t *testing.T) {
	previous := streamCatchUpTimeout
	streamCatchUpTimeout = 2 * time.Second
	t.Cleanup(func() { streamCatchUpTimeout = previous })

	peer := newCatchUpPeer(t, []agentctl.AgentEvent{recoveryFrame(1, "poison event")}, 1)
	repository := newRecoveryStreamRepository()
	repository.fail = func(_ *models.AgentDeliveryEvent, _ int) error {
		return errors.New("projection failed")
	}
	manager := newCatchUpTestManager(t, repository)
	execution := newCatchUpExecution(peer)
	execution.promptGeneration = 5
	execution.promptCompletionGeneration = 5
	require.NoError(t, manager.executionStore.Add(execution))

	start := time.Now()
	done := make(chan error, 1)
	go func() { done <- manager.CatchUpAgentPromptStream(context.Background(), recoverySessionID) }()
	select {
	case err := <-done:
		require.NoError(t, err)
		require.Less(t, time.Since(start), time.Second,
			"blocked recovery must stop catch-up before its timeout")
	case <-time.After(3 * time.Second):
		t.Fatal("blocked recovery did not stop catch-up promptly")
	}
	require.True(t, execution.streamRecoveryBlockedForStartup(execution.startupAttemptSnapshot()))
}
