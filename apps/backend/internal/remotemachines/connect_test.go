package remotemachines

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/remotemachines/wire"
)

type controlServer struct {
	env  testEnv
	http *httptest.Server
	link CreatedLink
}

func newControlServer(t *testing.T) *controlServer {
	t.Helper()
	env := newTestEnv(t, openSQLiteStore(t))
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterPairingRoutes(router, env.svc)
	RegisterControlRoutes(router, env.svc)
	server := httptest.NewServer(router)
	t.Cleanup(func() {
		server.Close()
		env.svc.Hub().CloseAll()
	})
	req := validCreate()
	req.Address = server.URL
	link, err := env.svc.CreateLink(adminCtx(), req)
	if err != nil {
		t.Fatal(err)
	}
	return &controlServer{env: env, http: server, link: link}
}

type testMachine struct {
	id      string
	private ed25519.PrivateKey
}

func (cs *controlServer) claim(t *testing.T) testMachine {
	t.Helper()
	claim, private := newClaim(t, cs.link)
	resp, err := cs.env.svc.Claim(context.Background(), testSource, claim)
	if err != nil {
		t.Fatal(err)
	}
	return testMachine{id: resp.MachineID, private: private}
}

func (cs *controlServer) dial(t *testing.T) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(cs.http.URL, "http") + wire.ConnectPath
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func readFrame(t *testing.T, conn *websocket.Conn) (wire.Frame, error) {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var frame wire.Frame
	err := conn.ReadJSON(&frame)
	return frame, err
}

// connectAs answers the challenge with the given key and returns the first state.
func (cs *controlServer) connectAs(t *testing.T, machineID string, private ed25519.PrivateKey) (*websocket.Conn, wire.Frame, error) {
	t.Helper()
	conn := cs.dial(t)
	challenge, err := readFrame(t, conn)
	if err != nil || challenge.Type != wire.FrameChallenge {
		t.Fatalf("challenge = %+v, %v", challenge, err)
	}
	nonce, _ := base64.RawURLEncoding.DecodeString(challenge.Nonce)
	hello := wire.Frame{Type: wire.FrameHello, MachineID: machineID, Signature: wire.SignHello(private, nonce, machineID, cs.link.Link.ControlURL)}
	if err := conn.WriteJSON(hello); err != nil {
		t.Fatal(err)
	}
	frame, err := readFrame(t, conn)
	return conn, frame, err
}

func expectState(t *testing.T, conn *websocket.Conn, want string) {
	t.Helper()
	frame, err := readFrame(t, conn)
	if err != nil || frame.Type != wire.FrameState || frame.State != want {
		t.Fatalf("frame = %+v, %v; want state %q", frame, err, want)
	}
}

func expectClose(t *testing.T, conn *websocket.Conn, code int) {
	t.Helper()
	for {
		_, err := readFrame(t, conn)
		if err == nil {
			continue
		}
		var closeErr *websocket.CloseError
		if !errors.As(err, &closeErr) || closeErr.Code != code {
			t.Fatalf("close = %v, want code %d", err, code)
		}
		return
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-003.3 AC-EXECUTORS-MACHINE-ENROLL-006.1
func TestConnectRequiresMachineKeySignature(t *testing.T) {
	cs := newControlServer(t)
	m := cs.claim(t)
	other := cs.claim(t)
	conn, frame, _ := cs.connectAs(t, m.id, other.private)
	if frame.Type == wire.FrameState && frame.State != wire.StateRevoked {
		t.Fatalf("wrong key got state %+v", frame)
	}
	expectClose(t, conn, wire.CloseRejected)

	// A signature over another connection's nonce is not accepted.
	first := cs.dial(t)
	challenge, _ := readFrame(t, first)
	nonce, _ := base64.RawURLEncoding.DecodeString(challenge.Nonce)
	replay := cs.dial(t)
	if _, err := readFrame(t, replay); err != nil {
		t.Fatal(err)
	}
	_ = replay.WriteJSON(wire.Frame{Type: wire.FrameHello, MachineID: m.id, Signature: wire.SignHello(m.private, nonce, m.id, cs.link.Link.ControlURL)})
	expectClose(t, replay, wire.CloseRejected)

	if got := machineState(t, cs.env, m.id); got != StatusPending {
		t.Fatalf("rejected connections changed state to %q", got)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-006.2
func TestPendingConnectionReceivesApproval(t *testing.T) {
	cs := newControlServer(t)
	m := cs.claim(t)
	conn, frame, err := cs.connectAs(t, m.id, m.private)
	if err != nil || frame.State != wire.StatePending {
		t.Fatalf("first state = %+v, %v", frame, err)
	}
	if _, err := cs.env.svc.Decide(adminCtx(), m.id, ActionApprove); err != nil {
		t.Fatal(err)
	}
	expectState(t, conn, wire.StateOnline)
	if got := machineState(t, cs.env, m.id); got != StateOnline {
		t.Fatalf("listed state = %q, want online", got)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-004.5
func TestRevokeClosesLiveConnection(t *testing.T) {
	cs := newControlServer(t)
	m := cs.claim(t)
	if _, err := cs.env.svc.Decide(adminCtx(), m.id, ActionApprove); err != nil {
		t.Fatal(err)
	}
	conn, frame, err := cs.connectAs(t, m.id, m.private)
	if err != nil || frame.State != wire.StateOnline {
		t.Fatalf("first state = %+v, %v", frame, err)
	}
	start := time.Now()
	if _, err := cs.env.svc.Decide(adminCtx(), m.id, ActionRevoke); err != nil {
		t.Fatal(err)
	}
	expectState(t, conn, wire.StateRevoked)
	expectClose(t, conn, wire.CloseRejected)
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("revocation took %s", elapsed)
	}
	again, frame, _ := cs.connectAs(t, m.id, m.private)
	if frame.State != wire.StateRevoked {
		t.Fatalf("reconnect after revoke = %+v", frame)
	}
	expectClose(t, again, wire.CloseRejected)
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-004.4
func TestCloseLinkExpiresPendingConnections(t *testing.T) {
	cs := newControlServer(t)
	pending, approved := cs.claim(t), cs.claim(t)
	if _, err := cs.env.svc.Decide(adminCtx(), approved.id, ActionApprove); err != nil {
		t.Fatal(err)
	}
	pendingConn, _, _ := cs.connectAs(t, pending.id, pending.private)
	approvedConn, frame, _ := cs.connectAs(t, approved.id, approved.private)
	if frame.State != wire.StateOnline {
		t.Fatalf("approved state = %+v", frame)
	}
	if _, err := cs.env.svc.CloseLink(adminCtx(), cs.link.Link.ID); err != nil {
		t.Fatal(err)
	}
	expectState(t, pendingConn, wire.StateExpired)
	expectClose(t, pendingConn, wire.CloseRejected)
	if err := approvedConn.WriteJSON(wire.Frame{Type: wire.FrameHeartbeat}); err != nil {
		t.Fatal(err)
	}
	if got := machineState(t, cs.env, approved.id); got != StateOnline {
		t.Fatalf("approved machine after link close = %q", got)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-004.4
func TestPendingConnectionExpiresWithLink(t *testing.T) {
	cs := newControlServer(t)
	var expire func()
	cs.env.svc.Hub().afterFunc = func(_ time.Duration, fn func()) func() bool {
		expire = fn
		return func() bool { return true }
	}
	m := cs.claim(t)
	conn, frame, _ := cs.connectAs(t, m.id, m.private)
	if frame.State != wire.StatePending || expire == nil {
		t.Fatalf("pending connection without an expiry timer: %+v", frame)
	}
	cs.env.clock.Advance(2 * time.Hour)
	expire()
	expectState(t, conn, wire.StateExpired)
	expectClose(t, conn, wire.CloseRejected)
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-006.3
func TestReconnectKeepsIdentity(t *testing.T) {
	cs := newControlServer(t)
	m := cs.claim(t)
	if _, err := cs.env.svc.Decide(adminCtx(), m.id, ActionApprove); err != nil {
		t.Fatal(err)
	}
	first, _, _ := cs.connectAs(t, m.id, m.private)
	second, frame, _ := cs.connectAs(t, m.id, m.private)
	if frame.State != wire.StateOnline {
		t.Fatalf("second connection = %+v", frame)
	}
	expectClose(t, first, wire.CloseReplaced)
	_ = second.Close()
	waitForState(t, cs.env, m.id, StateDisconnected)

	// A fresh hub stands in for a backend restart; state lives in the database.
	cs.env.svc.Hub().CloseAll()
	_, frame, _ = cs.connectAs(t, m.id, m.private)
	if frame.State != wire.StateOnline || machineCount(t, cs.env) != 1 {
		t.Fatalf("reconnect = %+v with %d machines", frame, machineCount(t, cs.env))
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-006.4
func TestGoodbyeEndsMachine(t *testing.T) {
	cs := newControlServer(t)
	m := cs.claim(t)
	if _, err := cs.env.svc.Decide(adminCtx(), m.id, ActionApprove); err != nil {
		t.Fatal(err)
	}
	conn, _, _ := cs.connectAs(t, m.id, m.private)
	if err := conn.WriteJSON(wire.Frame{Type: wire.FrameGoodbye}); err != nil {
		t.Fatal(err)
	}
	waitForState(t, cs.env, m.id, StatusEnded)
	again, frame, _ := cs.connectAs(t, m.id, m.private)
	if frame.State != wire.StateEnded {
		t.Fatalf("reconnect after goodbye = %+v", frame)
	}
	expectClose(t, again, wire.CloseRejected)
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-006.2
func TestPresenceRequiresFreshHeartbeat(t *testing.T) {
	cs := newControlServer(t)
	m := cs.claim(t)
	if _, err := cs.env.svc.Decide(adminCtx(), m.id, ActionApprove); err != nil {
		t.Fatal(err)
	}
	conn, _, _ := cs.connectAs(t, m.id, m.private)
	cs.env.clock.Advance(PresenceWindow + time.Second)
	if got := machineState(t, cs.env, m.id); got != StateDisconnected {
		t.Fatalf("stale heartbeat state = %q", got)
	}
	if err := conn.WriteJSON(wire.Frame{Type: wire.FrameHeartbeat}); err != nil {
		t.Fatal(err)
	}
	waitForState(t, cs.env, m.id, StateOnline)
}

func waitForState(t *testing.T, env testEnv, id, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if machineState(t, env, id) == want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("machine %s state = %q, want %q", id, machineState(t, env, id), want)
}
