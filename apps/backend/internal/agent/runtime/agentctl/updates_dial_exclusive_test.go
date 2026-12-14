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

	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
)

func newExclusiveDialTestClient(t *testing.T) (*Client, *atomic.Int32) {
	t.Helper()
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	var dials atomic.Int32
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		dials.Add(1)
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
	}, &dials
}

func TestExclusiveUpdatesDialRefusesWhileStreamConnected(t *testing.T) {
	c, dials := newExclusiveDialTestClient(t)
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
	waitForExclusiveDials(t, dials, 1)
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
	c, dials := newExclusiveDialTestClient(t)
	if err := c.StreamUpdates(WithExclusiveUpdatesDial(context.Background()), func(AgentEvent) {}, nil, nil); err != nil {
		t.Fatalf("exclusive StreamUpdates: %v", err)
	}
	waitForExclusiveDials(t, dials, 1)
	deadline := time.Now().Add(2 * time.Second)
	for !c.HasAgentStream() {
		if time.Now().After(deadline) {
			t.Fatal("exclusive dial did not attach a stream")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func waitForExclusiveDials(t *testing.T, dials *atomic.Int32, want int32) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for dials.Load() < want {
		if time.Now().After(deadline) {
			t.Fatalf("server accepted %d stream connections, want %d", dials.Load(), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
