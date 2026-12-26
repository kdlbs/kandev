package client

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/kandev/kandev/internal/common/logger"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func splitTestServer(t *testing.T, server *httptest.Server) (string, int) {
	t.Helper()
	host, portText, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	return host, port
}

func newSuspendTestBinding(t *testing.T, handler http.HandlerFunc) (*RuntimeOwner, *RuntimeBindingCandidate) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	host, port := splitTestServer(t, server)
	owner := NewRuntimeOwner(nil, logger.Default(), "boot-one")
	t.Cleanup(owner.Stop)
	candidate, err := owner.PrepareBinding()
	if err != nil {
		t.Fatal(err)
	}
	if err := candidate.Configure(host, port, "secret", 1, nil); err != nil {
		t.Fatal(err)
	}
	if err := candidate.Commit(); err != nil {
		t.Fatal(err)
	}
	return owner, candidate
}

func TestSuspendedRuntimeKeepsBindingAndRefusesNewRequests(t *testing.T) {
	var requests atomic.Int32
	owner, candidate := newSuspendTestBinding(t, func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusOK)
	})
	lease, err := owner.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	control := lease.NewControlClient(logger.Default())

	if !candidate.Suspend() {
		t.Fatal("Suspend() = false for the published binding")
	}
	snapshot, _ := owner.Snapshot()
	if snapshot.Status != AvailabilityStatusUnavailable || snapshot.Reason != AvailabilityReasonOwnershipUnverified ||
		snapshot.RuntimeEpoch != candidate.Epoch() || snapshot.RetryAllowed {
		t.Fatalf("suspended snapshot = %+v", snapshot)
	}
	if _, err := owner.Acquire(context.Background()); !errors.Is(err, ErrRuntimeUnavailable) {
		t.Fatalf("Acquire() = %v, want unavailable", err)
	}
	if err := lease.CheckCurrent(); !errors.Is(err, ErrRuntimeUnavailable) {
		t.Fatalf("CheckCurrent() = %v, want unavailable, not retired", err)
	}
	if err := control.Health(context.Background()); !errors.Is(err, ErrRuntimeUnavailable) {
		t.Fatalf("Health() = %v, want unavailable", err)
	}
	if requests.Load() != 0 {
		t.Fatal("a request reached the suspended runtime")
	}
	if lease.Context().Err() != nil || !owner.IsEpochBound(candidate.Epoch()) || owner.IsEpochCurrent(candidate.Epoch()) {
		t.Fatal("suspension retired the binding or left it current")
	}

	if !candidate.Resume() {
		t.Fatal("Resume() = false for the suspended binding")
	}
	resumed, _ := owner.Snapshot()
	if resumed.Status != AvailabilityStatusAvailable || resumed.RuntimeEpoch != candidate.Epoch() ||
		resumed.Revision <= snapshot.Revision {
		t.Fatalf("resumed snapshot = %+v", resumed)
	}
	if err := lease.CheckCurrent(); err != nil {
		t.Fatalf("lease taken before the outage: %v", err)
	}
	if err := control.Health(context.Background()); err != nil {
		t.Fatalf("client built before the outage: %v", err)
	}
}

func TestSuspensionDeliversRequestsAlreadySent(t *testing.T) {
	var suspend func() bool
	owner, candidate := newSuspendTestBinding(t, func(w http.ResponseWriter, _ *http.Request) {
		suspend()
		_, _ = w.Write([]byte("done"))
	})
	suspend = candidate.Suspend
	lease, err := owner.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	transport := &runtimeBindingTransport{guard: lease.bindingGuard()}
	request, err := http.NewRequest(http.MethodPost, "http://"+net.JoinHostPort(lease.binding.host,
		strconv.Itoa(lease.binding.port)), nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := transport.RoundTrip(request)
	if err != nil {
		t.Fatalf("accepted request reported as failed: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	if body, err := io.ReadAll(response.Body); err != nil || string(body) != "done" {
		t.Fatalf("body = %q, %v", body, err)
	}
}

func TestRetiredRuntimeCannotBeSuspendedOrResumed(t *testing.T) {
	owner, candidate := newSuspendTestBinding(t, func(http.ResponseWriter, *http.Request) {})
	lease, err := owner.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	if candidate.Resume() {
		t.Fatal("Resume() = true for a binding that was not suspended")
	}
	if !candidate.Suspend() {
		t.Fatal("suspend")
	}
	if !candidate.MarkUnexpectedExitWithReason(AvailabilityReasonOwnershipUnverified) {
		t.Fatal("a suspended binding must still be retirable")
	}
	if candidate.Suspend() || candidate.Resume() || owner.IsEpochBound(candidate.Epoch()) {
		t.Fatal("retired binding came back")
	}
	if err := lease.CheckCurrent(); !errors.Is(err, ErrRuntimeLeaseRetired) {
		t.Fatalf("CheckCurrent() = %v, want retired", err)
	}
}

// streamTestClient serves the updates stream and hands each accepted
// connection to the test.
func streamTestClient(t *testing.T, accept func()) (*RuntimeBindingCandidate, *Client, <-chan *websocket.Conn) {
	t.Helper()
	connections := make(chan *websocket.Conn, 1)
	owner, candidate := newSuspendTestBinding(t, func(w http.ResponseWriter, r *http.Request) {
		if accept != nil {
			accept()
		}
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		connections <- conn
	})
	lease, err := owner.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(lease.Close)
	client := lease.NewBoundInstanceClient(lease.binding.port, logger.Default())
	t.Cleanup(client.Close)
	return candidate, client, connections
}

func TestOpenStreamSurvivesSuspension(t *testing.T) {
	candidate, client, connections := streamTestClient(t, nil)
	events := make(chan string, 4)
	err := client.StreamUpdates(context.Background(), func(event AgentEvent) { events <- event.Text }, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := <-connections
	t.Cleanup(func() { _ = server.Close() })
	var writes sync.Mutex
	write := func(message any) error {
		writes.Lock()
		defer writes.Unlock()
		return server.WriteJSON(message)
	}
	expectDelivered := func(text string) {
		t.Helper()
		if err := write(AgentEvent{Type: "message_chunk", Text: text}); err != nil {
			t.Fatal(err)
		}
		select {
		case got := <-events:
			if got != text {
				t.Fatalf("event = %q, want %q", got, text)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("event %q was not delivered", text)
		}
	}

	requests := make(chan string, 4)
	go func() {
		for {
			var request ws.Message
			if server.ReadJSON(&request) != nil {
				return
			}
			requests <- request.Action
			response, err := ws.NewResponse(request.ID, request.Action, CancelResponse{Success: true})
			if err != nil || write(response) != nil {
				return
			}
		}
	}()

	if !candidate.Suspend() {
		t.Fatal("suspend")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Cancel(ctx); err != nil {
		t.Fatalf("Cancel() over the open stream = %v", err)
	}
	expectDelivered("while suspended")
	if !candidate.Resume() {
		t.Fatal("resume")
	}
	expectDelivered("after resume")
	if got := len(requests); got != 1 {
		t.Fatalf("server received %d requests, want exactly one", got)
	}
	if !client.HasAgentStream() {
		t.Fatal("the stream was dropped")
	}
}

func TestStreamDialInterruptedBySuspensionIsUnavailable(t *testing.T) {
	var suspend func() bool
	candidate, client, connections := streamTestClient(t, func() { suspend() })
	suspend = candidate.Suspend

	err := client.StreamUpdates(context.Background(), func(AgentEvent) {}, nil, nil)
	if !errors.Is(err, ErrRuntimeUnavailable) {
		t.Fatalf("StreamUpdates() = %v, want unavailable", err)
	}
	_ = (<-connections).Close()
}
