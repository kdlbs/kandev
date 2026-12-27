package backendapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	gorillaws "github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/logger"
	wsgateway "github.com/kandev/kandev/internal/gateway/websocket"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type refreshSocket struct {
	conn   *gorillaws.Conn
	client *wsgateway.Client
	hub    *wsgateway.Hub
	userID string
	cancel context.CancelFunc
}

func newRefreshSocket(t *testing.T, f *refreshFixture, identity authn.Identity) *refreshSocket {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	if err != nil {
		t.Fatalf("socket logger: %v", err)
	}
	gateway := wsgateway.NewGateway(log)
	gateway.SetAuthPolicy(wsgateway.AuthPolicy{
		Revalidate:       f.auth.RevalidateIdentity,
		WorkspaceReaders: f.harness.taskSvc.WorkspaceReaderIDs,
	})
	ctx, cancel := context.WithCancel(context.Background())
	go gateway.Hub.Run(ctx)
	serverConnCh := make(chan *gorillaws.Conn, 1)
	upgrader := gorillaws.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, upgradeErr := upgrader.Upgrade(w, r, nil)
		if upgradeErr != nil {
			return
		}
		serverConnCh <- conn
	}))
	clientConn, _, err := gorillaws.DefaultDialer.Dial("ws"+server.URL[len("http"):], nil)
	if err != nil {
		server.Close()
		cancel()
		t.Fatalf("dial refresh socket: %v", err)
	}
	serverConn := <-serverConnCh
	t.Cleanup(func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
		server.Close()
		cancel()
	})
	client := wsgateway.NewClient("refresh-socket", identity, serverConn, gateway.Hub, log)
	gateway.Hub.Register(client)
	// Broadcasts can find the client once the hub processes the registration.
	require.Eventually(t, func() bool {
		return gateway.Hub.GetClientCount() == 1
	}, 5*time.Second, time.Millisecond, "hub did not register the refresh socket")
	gateway.Hub.SubscribeToUser(client, identity.UserID)
	return &refreshSocket{conn: clientConn, client: client, hub: gateway.Hub, userID: identity.UserID, cancel: cancel}
}

func (s *refreshSocket) assertNoDelivery(t *testing.T) {
	t.Helper()
	if err := s.conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("set socket read deadline: %v", err)
	}
	if _, data, err := s.conn.ReadMessage(); err == nil {
		t.Fatalf("socket delivered frame %s after losing authority", data)
	}
}

func (s *refreshSocket) queueEvent(t *testing.T, action string) {
	t.Helper()
	if !s.hub.BroadcastToUser(s.userID, &ws.Message{
		Type: ws.MessageTypeNotification, Action: action, Payload: json.RawMessage(`{"queued":true}`),
	}) {
		t.Fatalf("failed to queue socket event %s", action)
	}
}

func (s *refreshSocket) queueWorkspace(t *testing.T, workspaceID, action string) {
	t.Helper()
	msg, err := ws.NewNotification(action, map[string]interface{}{"workspace_id": workspaceID})
	if err != nil {
		t.Fatalf("workspace notification %s: %v", action, err)
	}
	s.hub.BroadcastToWorkspace(workspaceID, msg)
}

func (s *refreshSocket) startWriter() <-chan struct{} {
	done := make(chan struct{})
	go func() {
		s.client.WritePump()
		close(done)
	}()
	return done
}

func (s *refreshSocket) stopWriter(t *testing.T, done <-chan struct{}) {
	t.Helper()
	s.cancel()
	_ = s.conn.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("socket writer did not stop")
	}
}

func (s *refreshSocket) nextAction(t *testing.T) string {
	t.Helper()
	_ = s.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, data, err := s.conn.ReadMessage()
	if err != nil {
		t.Fatalf("read socket frame: %v", err)
	}
	var message ws.Message
	if err := json.Unmarshal(data, &message); err != nil {
		t.Fatalf("decode socket frame: %v", err)
	}
	return message.Action
}
