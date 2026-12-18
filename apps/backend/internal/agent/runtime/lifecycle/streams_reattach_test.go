package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/stretchr/testify/require"
)

func newReattachTestExecution(t *testing.T, status func(call int) (string, int)) (*AgentExecution, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	client := ackTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/status" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		agentStatus, code := status(int(calls.Add(1)))
		w.WriteHeader(code)
		_, _ = fmt.Fprintf(w, `{"agent_status":%q}`, agentStatus)
	})
	return &AgentExecution{ID: "exec", SessionID: "session", DeliveryMode: DurableDeliveryV1, agentctl: client}, &calls
}

func newReattachTestManager() *StreamManager {
	sm := NewStreamManager(newTestLogger(), StreamCallbacks{}, nil, nil)
	sm.reattachBackoff = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	return sm
}

var errStreamDrop = &websocket.CloseError{Code: websocket.CloseAbnormalClosure, Text: "unexpected EOF"}

func TestReattachUpdatesStreamSucceedsAfterTransientAgentctlFailure(t *testing.T) {
	execution, statusCalls := newReattachTestExecution(t, func(call int) (string, int) {
		if call == 1 {
			return "", http.StatusBadGateway
		}
		return "running", http.StatusOK
	})
	connects := 0
	ok := newReattachTestManager().reattachUpdatesStream(execution, 0, errStreamDrop, func() bool {
		connects++
		return true
	})
	require.True(t, ok)
	require.Equal(t, 1, connects)
	require.EqualValues(t, 2, statusCalls.Load())
}

func TestReattachRefreshesMCPCatalogAfterStreamConnect(t *testing.T) {
	var events []string
	connected := false
	client := ackTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/status":
			events = append(events, "ready")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"agent_status":"running"}`))
		case "/api/v1/mcp/refresh-catalog":
			if !connected {
				t.Error("catalog refresh ran before the replacement stream connected")
			}
			events = append(events, "refresh")
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	})
	t.Cleanup(client.Close)
	execution := &AgentExecution{ID: "exec", SessionID: "session", DeliveryMode: DurableDeliveryV1, agentctl: client}
	manager := newReattachTestManager()
	t.Cleanup(manager.Wait)

	connectedOK := manager.reattachUpdatesStream(execution, 0, errStreamDrop, func() bool {
		connected = true
		events = append(events, "connect")
		return true
	})

	require.True(t, connectedOK)
	require.Equal(t, []string{"ready", "connect", "refresh"}, events)
}

func TestReconnectAllRefreshesCatalogAfterWriterAttaches(t *testing.T) {
	var streamAttached atomic.Bool
	var refreshCalls atomic.Int32
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	client := ackTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.WriteHeader(http.StatusOK)
		case "/api/v1/mcp/refresh-catalog":
			if !streamAttached.Load() {
				t.Error("catalog refresh ran before the replacement stream attached")
			}
			refreshCalls.Add(1)
			w.WriteHeader(http.StatusOK)
		case "/api/v1/agent/stream", "/api/v1/workspace/stream":
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			if r.URL.Path == "/api/v1/agent/stream" {
				streamAttached.Store(true)
			}
			defer func() { _ = conn.Close() }()
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		default:
			http.NotFound(w, r)
		}
	})
	t.Cleanup(client.Close)
	execution := &AgentExecution{ID: "exec", SessionID: "session", DeliveryMode: DurableDeliveryLegacy, agentctl: client}
	manager := NewStreamManager(newTestLogger(), StreamCallbacks{}, nil, nil)
	t.Cleanup(manager.Wait)

	manager.ReconnectAll(execution)

	require.True(t, streamAttached.Load())
	require.EqualValues(t, 1, refreshCalls.Load())
}

func TestReattachUpdatesStreamFailsWhenAgentNotRunning(t *testing.T) {
	execution, _ := newReattachTestExecution(t, func(int) (string, int) { return "stopped", http.StatusOK })
	ok := newReattachTestManager().reattachUpdatesStream(execution, 0, errStreamDrop, func() bool {
		t.Fatal("must not reconnect when agentctl reports no running agent")
		return false
	})
	require.False(t, ok)
}

func TestReattachUpdatesStreamFailsAfterBoundedAttempts(t *testing.T) {
	execution, statusCalls := newReattachTestExecution(t, func(int) (string, int) { return "", http.StatusBadGateway })
	ok := newReattachTestManager().reattachUpdatesStream(execution, 0, errStreamDrop, func() bool { return true })
	require.False(t, ok)
	require.EqualValues(t, 3, statusCalls.Load(), "one status probe per backoff entry, no more")
}

func TestDialReattachedUpdatesStreamDoesNotTreatPendingDialAsAttached(t *testing.T) {
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	requestSeen := make(chan struct{})
	allowUpgrade := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/agent/stream" {
			http.NotFound(w, r)
			return
		}
		close(requestSeen)
		<-allowUpgrade
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	t.Cleanup(server.Close)
	parsed, err := url.Parse(server.URL)
	require.NoError(t, err)
	host, portText, err := net.SplitHostPort(parsed.Host)
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	client := agentctl.NewClient(host, port, newTestLogger())
	t.Cleanup(client.Close)
	execution := &AgentExecution{ID: "exec-pending", SessionID: "session-pending", DeliveryMode: DurableDeliveryV1, agentctl: client}
	manager := newReattachTestManager()
	t.Cleanup(manager.Wait)
	streamDone := make(chan error, 1)
	go func() {
		streamDone <- client.StreamUpdates(context.Background(), func(agentctl.AgentEvent) {}, nil, nil)
	}()
	<-requestSeen

	require.False(t, client.HasAgentStream(), "the socket upgrade is still pending")
	require.False(t, manager.dialReattachedUpdatesStream(execution, execution.startupAttemptSnapshot()),
		"a pending dial must not count as an attached socket")

	close(allowUpgrade)
	require.NoError(t, <-streamDone)
	require.True(t, client.HasAgentStream())
	require.True(t, manager.dialReattachedUpdatesStream(execution, execution.startupAttemptSnapshot()),
		"an accepted socket counts as attached")
	client.CloseUpdatesStream()
}

func TestScheduleStreamReattachReportsDisconnectWhenExhausted(t *testing.T) {
	execution, _ := newReattachTestExecution(t, func(int) (string, int) { return "", http.StatusBadGateway })
	reported := make(chan error, 1)
	sm := NewStreamManager(newTestLogger(), StreamCallbacks{
		OnStreamDisconnect: func(_ *AgentExecution, err error, _ uint64) { reported <- err },
	}, nil, nil)
	sm.reattachBackoff = []time.Duration{time.Millisecond, time.Millisecond}
	require.True(t, sm.scheduleStreamReattach(execution, errStreamDrop, 0))
	select {
	case err := <-reported:
		require.ErrorIs(t, err, errStreamDrop)
	case <-time.After(5 * time.Second):
		t.Fatal("disconnect was not reported after re-attach exhaustion")
	}
}

func TestStreamDropReattachSkipsNonTransportCauses(t *testing.T) {
	sm := newReattachTestManager()
	execution := &AgentExecution{ID: "exec", DeliveryMode: DurableDeliveryV1}
	require.False(t, sm.scheduleStreamReattach(execution, nil, 0))
	require.False(t, sm.scheduleStreamReattach(execution, fmt.Errorf("%w: x", ErrUncertainPromptDelivery), 0))
	require.False(t, sm.scheduleStreamReattach(execution, errDeliveryReplayReconciled, 0))
	require.False(t, sm.scheduleStreamReattach(execution, errors.New("durable agent event processing failed"), 0))
}
