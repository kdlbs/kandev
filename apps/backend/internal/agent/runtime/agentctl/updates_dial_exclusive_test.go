package client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	ws "github.com/kandev/kandev/pkg/websocket"
)

func newExclusiveDialTestClient(t *testing.T) (*Client, *atomic.Int32) {
	t.Helper()
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	var requests atomic.Int32
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Record the request before the upgrade sends the handshake response.
		requests.Add(1)
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		<-done
	}))
	t.Cleanup(func() {
		close(done)
		server.Close()
	})
	return &Client{
		baseURL:         server.URL,
		httpClient:      &http.Client{Timeout: 5 * time.Second},
		logger:          newTestLogger(),
		pendingRequests: make(map[string]chan *ws.Message),
	}, &requests
}

func TestExclusiveUpdatesDialRefusesWhileStreamConnected(t *testing.T) {
	c, requests := newExclusiveDialTestClient(t)
	if err := c.StreamUpdates(context.Background(), func(AgentEvent) {}, nil, nil); err != nil {
		t.Fatalf("StreamUpdates: %v", err)
	}
	c.mu.Lock()
	first := c.agentStreamConn
	c.mu.Unlock()

	err := c.StreamUpdates(WithExclusiveUpdatesDial(context.Background()), func(AgentEvent) {}, nil, nil)
	if !errors.Is(err, ErrUpdatesStreamAlreadyActive) {
		t.Fatalf("exclusive dial error = %v, want ErrUpdatesStreamAlreadyActive", err)
	}
	c.mu.Lock()
	current := c.agentStreamConn
	c.mu.Unlock()
	if current != first {
		t.Fatal("exclusive dial replaced the connected stream")
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("server received %d stream requests, want 1", got)
	}
}

func TestExclusiveUpdatesDialRefusesWhileAnotherDialIsPending(t *testing.T) {
	c, _ := newExclusiveDialTestClient(t)
	pending, _, err := c.beginUpdatesStreamDial(context.Background())
	if err != nil {
		t.Fatalf("begin pending dial: %v", err)
	}
	if _, _, err := c.beginUpdatesStreamDial(WithExclusiveUpdatesDial(context.Background())); !errors.Is(err, ErrUpdatesStreamAlreadyActive) {
		t.Fatalf("exclusive dial error = %v, want ErrUpdatesStreamAlreadyActive", err)
	}
	if pending.ctx.Err() != nil {
		t.Fatal("exclusive dial cancelled the pending dial")
	}
	c.retireUpdatesStreamDial(pending)
}

func TestExclusiveUpdatesDialConnectsWhenNoStream(t *testing.T) {
	c, requests := newExclusiveDialTestClient(t)
	if err := c.StreamUpdates(WithExclusiveUpdatesDial(context.Background()), func(AgentEvent) {}, nil, nil); err != nil {
		t.Fatalf("exclusive StreamUpdates: %v", err)
	}
	if !c.HasAgentStream() || requests.Load() != 1 {
		t.Fatal("exclusive dial did not attach a stream")
	}
}
