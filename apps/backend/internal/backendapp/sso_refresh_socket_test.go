package backendapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	gorillaws "github.com/gorilla/websocket"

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
}

func newRefreshSocket(t *testing.T, f *refreshFixture, identity authn.Identity) *refreshSocket {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	if err != nil {
		t.Fatalf("socket logger: %v", err)
	}
	gateway := wsgateway.NewGateway(log)
	gateway.SetAuthPolicy(wsgateway.AuthPolicy{Revalidate: f.auth.RevalidateIdentity})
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
	client := wsgateway.NewClient("refresh-socket", identity, serverConn, gateway.Hub, log)
	gateway.Hub.Register(client)
	gateway.Hub.SubscribeToUser(client, identity.UserID)
	t.Cleanup(func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
		server.Close()
		cancel()
	})
	return &refreshSocket{conn: clientConn, client: client, hub: gateway.Hub, userID: identity.UserID}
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
