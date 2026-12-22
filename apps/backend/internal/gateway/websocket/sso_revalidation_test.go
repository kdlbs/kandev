package websocket

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	gorillaws "github.com/gorilla/websocket"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/logger"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func newRevalidatingWebSocketClient(t *testing.T, identity authn.Identity, revalidate func(context.Context, authn.Identity) (authn.Identity, bool)) (*gorillaws.Conn, *Client, *Hub) {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	hub := NewHub(nil, log)
	hub.dispatchCtx = context.Background()
	hub.setAuthPolicy(AuthPolicy{Revalidate: revalidate})
	serverConnCh := make(chan *gorillaws.Conn, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, upgradeErr := testWSUpgrader.Upgrade(w, r, nil)
		if upgradeErr != nil {
			return
		}
		serverConnCh <- conn
	}))
	t.Cleanup(server.Close)
	clientConn, _, err := gorillaws.DefaultDialer.Dial("ws"+server.URL[len("http"):], nil)
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	t.Cleanup(func() { _ = clientConn.Close() })
	serverConn := <-serverConnCh
	t.Cleanup(func() { _ = serverConn.Close() })
	client := NewClient("revalidate-client", identity, serverConn, hub, log)
	return clientConn, client, hub
}

func TestQueuedFrameIsDeniedWhenIdentityLosesAuthorityBeforeSend(t *testing.T) {
	identity := authn.Identity{UserID: "user-1", Role: authn.RoleMember}
	clientConn, client, _ := newRevalidatingWebSocketClient(t, identity, func(context.Context, authn.Identity) (authn.Identity, bool) {
		return authn.Identity{}, false
	})
	client.send <- outboundNotification{data: []byte(`{"action":"queued"}`)}
	done := make(chan struct{})
	go func() {
		client.WritePump()
		close(done)
	}()
	_ = clientConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, data, err := clientConn.ReadMessage(); err == nil {
		t.Fatalf("revoked client received frame %s", data)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("WritePump did not close after revalidation denial")
	}
}

func TestIdleManagedDeadlineClosesSocket(t *testing.T) {
	deadline := time.Now().Add(100 * time.Millisecond)
	identity := authn.Identity{UserID: "user-1", Role: authn.RoleMember, ManagedUntil: deadline}
	clientConn, client, _ := newRevalidatingWebSocketClient(t, identity, func(_ context.Context, current authn.Identity) (authn.Identity, bool) {
		if !time.Now().Before(current.ManagedUntil) {
			return authn.Identity{}, false
		}
		return current, true
	})
	done := make(chan struct{})
	go func() {
		client.WritePump()
		close(done)
	}()
	_ = clientConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, data, err := clientConn.ReadMessage(); err == nil {
		t.Fatalf("idle expired socket received frame %s", data)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("WritePump did not close at managed deadline")
	}
}

func TestDispatchRevalidationRejectsRevokedIdentity(t *testing.T) {
	hub := newTestHub(t)
	hub.setAuthPolicy(AuthPolicy{Revalidate: func(context.Context, authn.Identity) (authn.Identity, bool) {
		return authn.Identity{}, false
	}})
	client := newTestClient("revoked-dispatch")
	client.hub = hub
	client.identity = authn.Identity{UserID: "user-1", Role: authn.RoleMember}
	client.handleMessage(&ws.Message{ID: "1", Type: ws.MessageTypeRequest, Action: ws.ActionSessionSubscribe})
	if !client.closed {
		t.Fatal("revoked client remained open after dispatch revalidation")
	}
	if len(client.send) != 0 {
		t.Fatal("revoked dispatch queued a response")
	}
}

func TestRevalidateUserClosesOnlyRevokedConnections(t *testing.T) {
	hub := newTestHub(t)
	hub.setAuthPolicy(AuthPolicy{Revalidate: func(_ context.Context, current authn.Identity) (authn.Identity, bool) {
		return current, current.UserID != "revoked-user"
	}})
	revoked := newTestClient("revoked-client")
	revoked.hub = hub
	revoked.identity = authn.Identity{UserID: "revoked-user"}
	valid := newTestClient("valid-client")
	valid.hub = hub
	valid.identity = authn.Identity{UserID: "valid-user"}
	hub.mu.Lock()
	hub.clients[revoked] = true
	hub.clients[valid] = true
	hub.mu.Unlock()
	hub.RevalidateUser("revoked-user")
	if !revoked.closed {
		t.Fatal("revoked connection remained open")
	}
	if valid.closed {
		t.Fatal("unrelated valid connection was closed")
	}
	hub.mu.Lock()
	delete(hub.clients, revoked)
	delete(hub.clients, valid)
	hub.mu.Unlock()
}

func TestRevalidateUserClosesRevokedSessionButKeepsNewerConnection(t *testing.T) {
	hub := newTestHub(t)
	hub.setAuthPolicy(AuthPolicy{Revalidate: func(_ context.Context, current authn.Identity) (authn.Identity, bool) {
		if current.SessionID == "revoked-session" {
			return authn.Identity{}, false
		}
		return current, true
	}})
	revoked := newTestClient("revoked-old-session")
	revoked.hub = hub
	revoked.identity = authn.Identity{UserID: "user-1", SessionID: "revoked-session"}
	newer := newTestClient("newer-session")
	newer.hub = hub
	newer.identity = authn.Identity{UserID: "user-1", SessionID: "newer-session"}
	hub.mu.Lock()
	hub.clients[revoked] = true
	hub.clients[newer] = true
	hub.mu.Unlock()
	hub.RevalidateUser("user-1")
	if !revoked.closed {
		t.Fatal("revoked old-session connection remained open")
	}
	if newer.closed {
		t.Fatal("newer same-user connection was closed by an older session revocation")
	}
	hub.mu.Lock()
	delete(hub.clients, revoked)
	delete(hub.clients, newer)
	hub.mu.Unlock()
}

func newWorkspaceTestClient(t *testing.T, hub *Hub, id string, identity authn.Identity) (*gorillaws.Conn, *Client) {
	t.Helper()
	log := testLogger()
	serverConnCh := make(chan *gorillaws.Conn, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, upgradeErr := testWSUpgrader.Upgrade(w, r, nil)
		if upgradeErr != nil {
			return
		}
		serverConnCh <- conn
	}))
	t.Cleanup(server.Close)
	clientConn, _, err := gorillaws.DefaultDialer.Dial("ws"+server.URL[len("http"):], nil)
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	t.Cleanup(func() { _ = clientConn.Close() })
	serverConn := <-serverConnCh
	t.Cleanup(func() { _ = serverConn.Close() })
	client := NewClient(id, identity, serverConn, hub, log)
	hub.mu.Lock()
	hub.clients[client] = true
	hub.mu.Unlock()
	t.Cleanup(func() {
		hub.mu.Lock()
		delete(hub.clients, client)
		hub.mu.Unlock()
	})
	return clientConn, client
}

func TestQueuedWorkspaceFrameRechecksCurrentReadersAtSend(t *testing.T) {
	hub := newTestHub(t)
	hub.dispatchCtx = context.Background()
	var mu sync.Mutex
	readers := map[string][]string{
		"ws-shared": {"managed-user", "manual-user"},
	}
	hub.setAuthPolicy(AuthPolicy{
		Revalidate: func(_ context.Context, current authn.Identity) (authn.Identity, bool) {
			return current, true
		},
		WorkspaceReaders: func(_ context.Context, workspaceID string) ([]string, error) {
			mu.Lock()
			defer mu.Unlock()
			values, ok := readers[workspaceID]
			if !ok {
				return nil, errors.New("unknown workspace")
			}
			return append([]string(nil), values...), nil
		},
	})
	managedConn, managed := newWorkspaceTestClient(t, hub, "managed", authn.Identity{UserID: "managed-user", Role: authn.RoleMember})
	manualConn, manual := newWorkspaceTestClient(t, hub, "manual", authn.Identity{UserID: "manual-user", Role: authn.RoleMember})
	msg, err := ws.NewNotification(ws.ActionWorkspaceUpdated, map[string]any{"workspace_id": "ws-shared"})
	if err != nil {
		t.Fatalf("workspace notification: %v", err)
	}
	hub.BroadcastToWorkspace("ws-shared", msg)
	mu.Lock()
	readers["ws-shared"] = []string{"manual-user"}
	mu.Unlock()

	managedDone := make(chan struct{})
	go func() {
		managed.WritePump()
		close(managedDone)
	}()
	manualDone := make(chan struct{})
	go func() {
		manual.WritePump()
		close(manualDone)
	}()

	_ = manualConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, data, err := manualConn.ReadMessage()
	if err != nil {
		t.Fatalf("manual-access client did not receive workspace frame: %v", err)
	}
	if !strings.Contains(string(data), "ws-shared") {
		t.Fatalf("manual-access client received unexpected frame: %s", data)
	}
	_ = managedConn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if _, data, err := managedConn.ReadMessage(); err == nil {
		t.Fatalf("managed-right client received frame after removal: %s", data)
	}
	select {
	case <-managedDone:
		t.Fatal("managed-right socket closed instead of staying connected")
	default:
	}
	managed.mu.RLock()
	managedClosed := managed.closed
	managed.mu.RUnlock()
	if managedClosed {
		t.Fatal("managed-right socket was marked closed after workspace frame denial")
	}
	managed.closeSend()
	_ = managedConn.Close()
	manual.closeSend()
	_ = manualConn.Close()
	for _, done := range []chan struct{}{managedDone, manualDone} {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("WritePump did not stop after connection close")
		}
	}
}

func TestQueuedSourceOnlyWorkspaceFrameRechecksDestinationExclusion(t *testing.T) {
	hub := newTestHub(t)
	hub.dispatchCtx = context.Background()
	var mu sync.Mutex
	readers := map[string][]string{
		"ws-source": {"managed-user", "source-only-user"},
		"ws-dest":   {"destination-user"},
	}
	hub.setAuthPolicy(AuthPolicy{
		Revalidate: func(_ context.Context, current authn.Identity) (authn.Identity, bool) {
			return current, true
		},
		WorkspaceReaders: func(_ context.Context, workspaceID string) ([]string, error) {
			mu.Lock()
			defer mu.Unlock()
			values, ok := readers[workspaceID]
			if !ok {
				return nil, errors.New("unknown workspace")
			}
			return append([]string(nil), values...), nil
		},
	})
	managedConn, managed := newWorkspaceTestClient(t, hub, "managed", authn.Identity{UserID: "managed-user", Role: authn.RoleMember})
	sourceOnlyConn, sourceOnly := newWorkspaceTestClient(t, hub, "source-only", authn.Identity{UserID: "source-only-user", Role: authn.RoleMember})
	msg, err := ws.NewNotification(ws.ActionTaskDeleted, map[string]any{"workspace_id": "ws-source"})
	if err != nil {
		t.Fatalf("source-only notification: %v", err)
	}
	hub.BroadcastToWorkspaceExcludingWorkspaceReaders("ws-source", "ws-dest", msg)
	mu.Lock()
	readers["ws-dest"] = []string{"destination-user", "managed-user"}
	mu.Unlock()

	managedDone := make(chan struct{})
	go func() {
		managed.WritePump()
		close(managedDone)
	}()
	sourceOnlyDone := make(chan struct{})
	go func() {
		sourceOnly.WritePump()
		close(sourceOnlyDone)
	}()

	_ = sourceOnlyConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, data, err := sourceOnlyConn.ReadMessage()
	if err != nil {
		t.Fatalf("source-only client did not receive marker: %v", err)
	}
	if !strings.Contains(string(data), "ws-source") {
		t.Fatalf("source-only client received unexpected marker: %s", data)
	}
	_ = managedConn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if _, data, err := managedConn.ReadMessage(); err == nil {
		t.Fatalf("client that can now read destination received source-only marker: %s", data)
	}
	select {
	case <-managedDone:
		t.Fatal("client socket closed instead of dropping excluded source-only frame")
	default:
	}
	managed.closeSend()
	_ = managedConn.Close()
	sourceOnly.closeSend()
	_ = sourceOnlyConn.Close()
	for _, done := range []chan struct{}{managedDone, sourceOnlyDone} {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("WritePump did not stop after connection close")
		}
	}
}

func TestBroadcastToWorkspaceOwnerFallbackRechecksCurrentOwner(t *testing.T) {
	hub := newTestHub(t)
	hub.dispatchCtx = context.Background()
	var mu sync.Mutex
	owner := "review-owner"
	hub.setAuthPolicy(AuthPolicy{
		Enforced: func() bool { return true },
		WorkspaceReaders: func(context.Context, string) ([]string, error) {
			return nil, errors.New("shared reader lookup unavailable")
		},
		WorkspaceOwner: func(context.Context, string) (string, error) {
			mu.Lock()
			defer mu.Unlock()
			return owner, nil
		},
	})
	ownerClient := newTestClient("review-owner")
	ownerClient.hub = hub
	ownerClient.identity = authn.Identity{UserID: "review-owner", Role: authn.RoleMember}
	other := newTestClient("review-unrelated")
	other.hub = hub
	other.identity = authn.Identity{UserID: "review-unrelated", Role: authn.RoleMember}
	hub.mu.Lock()
	hub.clients[ownerClient] = true
	hub.clients[other] = true
	hub.mu.Unlock()
	msg, err := ws.NewNotification(ws.ActionWorkspaceUpdated, map[string]string{"workspace_id": "review-owned"})
	if err != nil {
		t.Fatalf("workspace notification: %v", err)
	}
	hub.BroadcastToWorkspace("review-owned", msg)
	var frame outboundNotification
	select {
	case frame = <-ownerClient.send:
	default:
		t.Fatal("owner fallback did not queue a frame for the known owner")
	}
	select {
	case <-other.send:
		t.Fatal("owner fallback queued a frame for an unrelated recipient")
	default:
	}
	if frame.workspaceScope == nil || !frame.workspaceScope.ownerOnly {
		t.Fatal("owner fallback frame did not retain its owner-only scope")
	}
	if err := hub.authorizeWorkspaceDelivery(
		authn.WithIdentity(t.Context(), ownerClient.identity), *frame.workspaceScope,
	); err != nil {
		t.Fatalf("known owner fallback denied the current owner: %v", err)
	}
	if err := hub.authorizeWorkspaceDelivery(
		authn.WithIdentity(t.Context(), other.identity), *frame.workspaceScope,
	); !errors.Is(err, errDeliveryDenied) {
		t.Fatalf("owner-only fallback admitted an unrelated recipient: %v", err)
	}
	mu.Lock()
	owner = "new-owner"
	mu.Unlock()
	if err := hub.authorizeWorkspaceDelivery(
		authn.WithIdentity(t.Context(), ownerClient.identity), *frame.workspaceScope,
	); !errors.Is(err, errDeliveryDenied) {
		t.Fatalf("owner-only fallback did not recheck current ownership at delivery: %v", err)
	}
}

func TestQueuedWorkspaceFrameFailsClosedWhenScopeResolutionFails(t *testing.T) {
	hub := newTestHub(t)
	hub.dispatchCtx = context.Background()
	var mu sync.Mutex
	failReads := false
	hub.setAuthPolicy(AuthPolicy{
		Revalidate: func(_ context.Context, current authn.Identity) (authn.Identity, bool) {
			return current, true
		},
		WorkspaceReaders: func(context.Context, string) ([]string, error) {
			mu.Lock()
			defer mu.Unlock()
			if failReads {
				return nil, errors.New("workspace reader lookup unavailable")
			}
			return []string{"user-1"}, nil
		},
	})
	conn, client := newWorkspaceTestClient(t, hub, "scoped", authn.Identity{UserID: "user-1", Role: authn.RoleMember})
	msg, err := ws.NewNotification(ws.ActionWorkspaceUpdated, map[string]any{"workspace_id": "ws-shared"})
	if err != nil {
		t.Fatalf("workspace notification: %v", err)
	}
	hub.BroadcastToWorkspace("ws-shared", msg)
	mu.Lock()
	failReads = true
	mu.Unlock()
	done := make(chan struct{})
	go func() {
		client.WritePump()
		close(done)
	}()
	_ = conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if _, data, err := conn.ReadMessage(); err == nil {
		t.Fatalf("unresolved workspace scope delivered frame: %s", data)
	}
	client.closeSend()
	_ = conn.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("WritePump did not stop after connection close")
	}
}

func TestQueuedFrameRequiresCurrentTopicAuthorization(t *testing.T) {
	identity := authn.Identity{
		UserID: "user-1", Role: authn.RoleMember, MappedOrgAdmin: true,
		ManagedUntil: time.Now().UTC().Add(time.Hour),
	}
	var managedLost atomic.Bool
	revalidate := func(_ context.Context, current authn.Identity) (authn.Identity, bool) {
		updated := current
		if managedLost.Load() {
			updated.MappedOrgAdmin = false
			updated.ManagedUntil = time.Time{}
		}
		return updated, true
	}
	clientConn, client, hub := newRevalidatingWebSocketClient(t, identity, revalidate)
	hub.setAuthPolicy(AuthPolicy{
		Revalidate: revalidate,
		Subscriptions: SubscriptionAccessPolicy{
			Task: func(_ context.Context, taskID string) error {
				if taskID == "managed-task" && managedLost.Load() {
					return errors.New("managed access revoked")
				}
				return nil
			},
		},
	})
	hub.mu.Lock()
	hub.clients[client] = true
	hub.mu.Unlock()
	hub.SubscribeToTask(client, "managed-task")
	hub.SubscribeToTask(client, "manual-task")

	managedMsg, err := ws.NewNotification(ws.ActionTaskUpdated, map[string]any{"task_id": "managed-task"})
	if err != nil {
		t.Fatalf("managed notification: %v", err)
	}
	manualMsg, err := ws.NewNotification(ws.ActionTaskUpdated, map[string]any{"task_id": "manual-task"})
	if err != nil {
		t.Fatalf("manual notification: %v", err)
	}
	hub.BroadcastToTask("managed-task", managedMsg)

	managedLost.Store(true)
	hub.RevalidateUser("user-1")
	hub.mu.RLock()
	_, managedSubscribed := client.subscriptions["managed-task"]
	_, manualSubscribed := client.subscriptions["manual-task"]
	hub.mu.RUnlock()
	if managedSubscribed {
		t.Fatal("lost managed topic subscription remained registered")
	}
	if !manualSubscribed {
		t.Fatal("unaffected manual subscription was removed")
	}

	hub.BroadcastToTask("manual-task", manualMsg)
	done := make(chan struct{})
	go func() {
		client.WritePump()
		close(done)
	}()
	_ = clientConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, data, err := clientConn.ReadMessage()
	if err != nil {
		t.Fatalf("unaffected subscription did not receive its frame: %v", err)
	}
	if !strings.Contains(string(data), "manual-task") {
		t.Fatalf("lost-topic queued frame was delivered: %s", data)
	}
	_ = clientConn.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	if _, extra, err := clientConn.ReadMessage(); err == nil {
		t.Fatalf("unexpected second frame delivered: %s", extra)
	}
	client.closeSend()
	_ = clientConn.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("WritePump did not stop after connection close")
	}
	hub.mu.Lock()
	delete(hub.clients, client)
	hub.mu.Unlock()
}

func TestSocketIdentityReadsDoNotRaceWithRevalidation(t *testing.T) {
	identity := authn.Identity{UserID: "user-1", Role: authn.RoleMember}
	hub := newTestHub(t)
	hub.setAuthPolicy(AuthPolicy{
		Revalidate: func(_ context.Context, current authn.Identity) (authn.Identity, bool) {
			return current, true
		},
		Subscriptions: SubscriptionAccessPolicy{
			Task: func(context.Context, string) error { return nil },
		},
	})
	client := newTestClient("race-client")
	client.hub = hub
	client.identity = identity
	hub.mu.Lock()
	hub.clients[client] = true
	hub.mu.Unlock()
	allowed := map[string]struct{}{"user-1": {}}
	payload := json.RawMessage(`{"task_id":"task-1","session_id":"session-1"}`)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				hub.RevalidateUser("user-1")
			}
		}
	}()
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				_ = client.dispatchContext()
				_ = clientMayReceiveAny(client, allowed)
				_ = clientMayReceive(client, "user-1")
			}
		}
	}()
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				_ = client.authorizeAction(context.Background(), ws.ActionTaskUpdated, payload)
			}
		}
	}()
	time.Sleep(50 * time.Millisecond)
	close(stop)
	wg.Wait()
	hub.mu.Lock()
	delete(hub.clients, client)
	hub.mu.Unlock()
}
