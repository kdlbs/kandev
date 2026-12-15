package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/remotemachines/wire"
)

// stubControl is a minimal pairing and control server whose connection
// behavior each test scripts.
type stubControl struct {
	http     *httptest.Server
	connects atomic.Int32
	goodbyes atomic.Int32
	session  func(conn *websocket.Conn, attempt int32)
}

func newStubControl(t *testing.T, session func(*websocket.Conn, int32)) *stubControl {
	t.Helper()
	sc := &stubControl{session: session}
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	mux := http.NewServeMux()
	mux.HandleFunc(wire.ClaimPath, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(wire.ClaimResponse{
			MachineID: uuid.NewString(), Fingerprint: "SHA256:x", State: wire.StatePending, ControlURL: sc.http.URL,
		})
	})
	mux.HandleFunc(wire.ConnectPath, func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		attempt := sc.connects.Add(1)
		nonce := base64.RawURLEncoding.EncodeToString(make([]byte, wire.NonceBytes))
		if conn.WriteJSON(wire.Frame{Type: wire.FrameChallenge, Nonce: nonce}) != nil {
			return
		}
		var hello wire.Frame
		if conn.ReadJSON(&hello) != nil {
			return
		}
		sc.session(conn, attempt)
	})
	sc.http = httptest.NewServer(mux)
	t.Cleanup(sc.http.Close)
	return sc
}

// readUntilClosed counts goodbye frames until the helper hangs up.
func (sc *stubControl) readUntilClosed(conn *websocket.Conn) {
	for {
		var frame wire.Frame
		if conn.ReadJSON(&frame) != nil {
			return
		}
		if frame.Type == wire.FrameGoodbye {
			sc.goodbyes.Add(1)
		}
	}
}

func startStubHelper(t *testing.T, linkURL string, opts connectOptions) helperRun {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	run := helperRun{out: &syncBuffer{}, cancel: cancel, done: make(chan int, 1)}
	opts.linkURL, opts.in, opts.out = linkURL, strings.NewReader("AAAA-BBBB-CCCC-DDDD\ny\n"), run.out
	opts.minBackoff, opts.maxBackoff = 10*time.Millisecond, 50*time.Millisecond
	go func() { run.done <- runConnect(ctx, opts) }()
	t.Cleanup(cancel)
	return run
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-005.3
func TestConnectDoesNotFollowClaimRedirects(t *testing.T) {
	var forwarded atomic.Int32
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { forwarded.Add(1) }))
	t.Cleanup(elsewhere.Close)
	for _, status := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		pairing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, elsewhere.URL+r.URL.Path, status)
		}))
		run := startStubHelper(t, pairing.URL+"/m/k7dm2x", connectOptions{})
		if code := run.exitCode(t); code != 1 {
			t.Fatalf("redirect %d exit = %d:\n%s", status, code, run.out.String())
		}
		if !strings.Contains(run.out.String(), "redirect") {
			t.Errorf("redirect %d output does not explain the stop:\n%s", status, run.out.String())
		}
		pairing.Close()
	}
	if n := forwarded.Load(); n != 0 {
		t.Fatalf("the claim reached the redirect target %d times", n)
	}
}

func TestConnectStopsWhenReplacedWithoutGoodbye(t *testing.T) {
	var sc *stubControl
	sc = newStubControl(t, func(conn *websocket.Conn, _ int32) {
		_ = conn.WriteJSON(wire.Frame{Type: wire.FrameState, State: wire.StateOnline})
		_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(wire.CloseReplaced, ""), time.Now().Add(time.Second))
		sc.readUntilClosed(conn)
	})
	run := startStubHelper(t, sc.http.URL+"/m/k7dm2x", connectOptions{})
	if code := run.exitCode(t); code != 1 {
		t.Fatalf("replaced exit = %d:\n%s", code, run.out.String())
	}
	if n := sc.connects.Load(); n != 1 {
		t.Fatalf("a replaced helper reconnected: %d connections", n)
	}
	if n := sc.goodbyes.Load(); n != 0 {
		t.Fatalf("a replaced helper sent %d goodbyes", n)
	}
}

func TestConnectReconnectsWhenThePeerStalls(t *testing.T) {
	stalled := make(chan struct{})
	t.Cleanup(func() { close(stalled) })
	sc := newStubControl(t, func(conn *websocket.Conn, attempt int32) {
		_ = conn.WriteJSON(wire.Frame{Type: wire.FrameState, State: wire.StateOnline})
		if attempt == 1 {
			// A half-open peer: it neither reads nor answers until the test ends.
			<-stalled
			return
		}
		for {
			var frame wire.Frame
			if conn.ReadJSON(&frame) != nil {
				return
			}
			_ = conn.WriteJSON(wire.Frame{Type: wire.FrameState, State: wire.StateOnline})
		}
	})
	run := startStubHelper(t, sc.http.URL+"/m/k7dm2x", connectOptions{heartbeat: 20 * time.Millisecond, liveness: 150 * time.Millisecond})
	run.out.waitFor(t, "Reconnecting")
	deadline := time.Now().Add(5 * time.Second)
	for sc.connects.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := sc.connects.Load(); n < 2 {
		t.Fatalf("helper did not reconnect after the peer stalled: %d connections", n)
	}
	run.cancel()
	if code := run.exitCode(t); code != 0 {
		t.Fatalf("exit after interrupt = %d", code)
	}
}
