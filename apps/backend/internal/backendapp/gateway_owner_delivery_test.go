package backendapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	gorillaws "github.com/gorilla/websocket"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/logger"
	gateways "github.com/kandev/kandev/internal/gateway/websocket"
	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestGatewayOwnerFallbackUsesCurrentOwnerAfterCommittedTransfer(t *testing.T) {
	taskSvc, taskRepo, officeRepo := newRunSubscriptionCheckHarness(t)
	authSvc := newDisabledAuthService(t)
	ctx := context.Background()
	policy := gatewayAuthPolicy(authSvc, taskSvc, taskRepo, officeRepo)
	workspaceID := seedOwnedWorkspace(t, taskSvc, "owner-a")
	if owner, err := policy.WorkspaceOwner(ctx, workspaceID); err != nil || owner != "owner-a" {
		t.Fatalf("initial production owner = %q err=%v, want owner-a", owner, err)
	}
	if err := taskRepo.UpsertWorkspaceMember(ctx, &models.WorkspaceMember{
		WorkspaceID: workspaceID, UserID: "owner-b", Role: "collaborator", AddedBy: "owner-a",
	}); err != nil {
		t.Fatalf("add transfer target: %v", err)
	}
	if err := taskSvc.TransferWorkspaceOwnership(ctx, workspaceID, "owner-b"); err != nil {
		t.Fatalf("transfer workspace ownership: %v", err)
	}
	stored, err := taskRepo.GetWorkspace(ctx, workspaceID)
	if err != nil || stored.OwnerID != "owner-b" {
		t.Fatalf("committed workspace owner = %+v err=%v, want owner-b", stored, err)
	}
	if owner, err := policy.WorkspaceOwner(ctx, workspaceID); err != nil || owner != "owner-b" {
		t.Fatalf("production owner after committed transfer = %q err=%v, want owner-b", owner, err)
	}
	policy.WorkspaceReaders = func(context.Context, string) ([]string, error) {
		return nil, errors.New("shared reader lookup unavailable")
	}
	// Isolate owner-delivery authorization from the separate credential store.
	policy.Revalidate = nil
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	gateway := gateways.NewGateway(log)
	gateway.SetAuthPolicy(policy)
	hubCtx, cancelHub := context.WithCancel(context.Background())
	hubDone := make(chan struct{})
	go func() {
		gateway.Hub.Run(hubCtx)
		close(hubDone)
	}()
	newOwner := newOwnerDeliverySocket(t, gateway.Hub, log, "new-owner", authn.Identity{UserID: "owner-b", Role: authn.RoleMember})
	oldOwner := newOwnerDeliverySocket(t, gateway.Hub, log, "old-owner", authn.Identity{UserID: "owner-a", Role: authn.RoleMember})
	unrelated := newOwnerDeliverySocket(t, gateway.Hub, log, "unrelated", authn.Identity{UserID: "unrelated", Role: authn.RoleMember})
	waitForOwnerDeliveryClients(t, gateway.Hub, 3)
	msg, err := ws.NewNotification(ws.ActionWorkspaceUpdated, map[string]string{"workspace_id": workspaceID})
	if err != nil {
		t.Fatalf("workspace notification: %v", err)
	}
	gateway.Hub.BroadcastToWorkspace(workspaceID, msg)
	newOwner.start()
	oldOwner.start()
	unrelated.start()
	newOwner.assertReceives(t, ws.ActionWorkspaceUpdated)
	oldOwner.assertNoFrame(t)
	unrelated.assertNoFrame(t)
	cancelHub()
	for _, socket := range []*ownerDeliverySocket{newOwner, oldOwner, unrelated} {
		socket.stop(t)
	}
	select {
	case <-hubDone:
	case <-time.After(2 * time.Second):
		t.Fatal("hub did not stop")
	}
}

type ownerDeliverySocket struct {
	conn   *gorillaws.Conn
	client *gateways.Client
	done   chan struct{}
}

func newOwnerDeliverySocket(
	t *testing.T, hub *gateways.Hub, log *logger.Logger, id string, identity authn.Identity,
) *ownerDeliverySocket {
	t.Helper()
	serverConnCh := make(chan *gorillaws.Conn, 1)
	upgrader := gorillaws.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		serverConnCh <- conn
	}))
	t.Cleanup(server.Close)
	clientConn, _, err := gorillaws.DefaultDialer.Dial("ws"+server.URL[len("http"):], nil)
	if err != nil {
		t.Fatalf("dial owner-delivery socket: %v", err)
	}
	t.Cleanup(func() { _ = clientConn.Close() })
	serverConn := <-serverConnCh
	t.Cleanup(func() { _ = serverConn.Close() })
	client := gateways.NewClient(id, identity, serverConn, hub, log)
	hub.Register(client)
	return &ownerDeliverySocket{conn: clientConn, client: client, done: make(chan struct{})}
}

func waitForOwnerDeliveryClients(t *testing.T, hub *gateways.Hub, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for hub.GetClientCount() < want {
		if time.Now().After(deadline) {
			t.Fatalf("registered clients = %d, want %d", hub.GetClientCount(), want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (s *ownerDeliverySocket) start() {
	go func() {
		s.client.WritePump()
		close(s.done)
	}()
}

func (s *ownerDeliverySocket) assertReceives(t *testing.T, action string) {
	t.Helper()
	_ = s.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, data, err := s.conn.ReadMessage()
	if err != nil {
		t.Fatalf("current owner did not receive workspace frame: %v", err)
	}
	var message ws.Message
	if err := json.Unmarshal(data, &message); err != nil {
		t.Fatalf("decode workspace frame: %v", err)
	}
	if message.Action != action {
		t.Fatalf("current owner received %q, want %q", message.Action, action)
	}
}

func (s *ownerDeliverySocket) assertNoFrame(t *testing.T) {
	t.Helper()
	_ = s.conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if _, data, err := s.conn.ReadMessage(); err == nil {
		t.Fatalf("excluded recipient received workspace frame: %s", data)
	}
}

func (s *ownerDeliverySocket) stop(t *testing.T) {
	t.Helper()
	_ = s.conn.Close()
	select {
	case <-s.done:
	case <-time.After(2 * time.Second):
		t.Fatal("socket writer did not stop")
	}
}
