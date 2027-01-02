package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
)

func shellTerminalRequest(t *testing.T, srv *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	switch v := body.(type) {
	case nil:
	case string:
		payload = []byte(v)
	default:
		encoded, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		payload = encoded
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)
	return rec
}

func decodeShellTerminalBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	body := map[string]string{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return body
}

// TestHandleShellTerminalStart_Rejections covers both guards ahead of the PTY
// spawn. A blank terminal_id would otherwise register a session nothing can
// address again.
func TestHandleShellTerminalStart_Rejections(t *testing.T) {
	srv := newTestServer(t)

	cases := []struct {
		name      string
		body      any
		wantError string
	}{
		{"malformed body", "{not json", "invalid request: "},
		{"missing terminal id", shellTerminalStartRequest{Cols: 80, Rows: 24}, "terminal_id is required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := shellTerminalRequest(t, srv, http.MethodPost, "/api/v1/shell/terminal/start", tc.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body %s)", rec.Code, rec.Body.String())
			}
			if got := decodeShellTerminalBody(t, rec)["error"]; !strings.Contains(got, tc.wantError) {
				t.Errorf("error = %q, want it to contain %q", got, tc.wantError)
			}
		})
	}
}

// TestShellTerminalEndpoints_UnknownTerminal pins what each endpoint does for a
// terminal that was never started. The asymmetry is deliberate and load-bearing
// for the UI: reads 404 so a stale tab can detect its terminal is gone, while
// stop succeeds so closing that tab is not an error.
func TestShellTerminalEndpoints_UnknownTerminal(t *testing.T) {
	srv := newTestServer(t)

	buffer := shellTerminalRequest(t, srv, http.MethodGet, "/api/v1/shell/terminal/ghost/buffer", nil)
	if buffer.Code != http.StatusNotFound {
		t.Errorf("buffer status = %d, want 404 (body %s)", buffer.Code, buffer.Body.String())
	}
	if got := decodeShellTerminalBody(t, buffer)["error"]; !strings.Contains(got, "not found") {
		t.Errorf("buffer error = %q, want a not-found report", got)
	}

	stream := shellTerminalRequest(t, srv, http.MethodGet, "/api/v1/shell/terminal/ghost/stream", nil)
	if stream.Code != http.StatusNotFound {
		t.Errorf("stream status = %d, want 404 (body %s)", stream.Code, stream.Body.String())
	}
	if got := decodeShellTerminalBody(t, stream)["error"]; got != "terminal not found" {
		t.Errorf("stream error = %q, want %q", got, "terminal not found")
	}

	stop := shellTerminalRequest(t, srv, http.MethodDelete, "/api/v1/shell/terminal/ghost", nil)
	if stop.Code != http.StatusOK {
		t.Fatalf("stop status = %d, want 200 (body %s)", stop.Code, stop.Body.String())
	}
	if got := decodeShellTerminalBody(t, stop); got["status"] != "stopped" || got["terminal_id"] != "ghost" {
		t.Errorf("stop body = %+v, want a stopped acknowledgement for `ghost`", got)
	}
}

func TestShellTerminalStartAppliesSettingsOnlyOnCreate(t *testing.T) {
	if runtime.GOOS == "darwin" {
		// The POSIX-command fixture has no terminal emulator for shell startup queries.
		t.Setenv("SHELL", "/bin/sh")
	}
	srv := newTestServer(t)
	t.Cleanup(func() { require.NoError(t, srv.procMgr.ShellManager().StopAll()) })
	source := t.TempDir()
	t.Cleanup(func() {
		if t.Failed() {
			data, err := os.ReadFile(filepath.Join(source, "deliveries"))
			t.Logf("terminal settings deliveries: data=%q err=%v", data, err)
			if session, ok := srv.procMgr.ShellManager().Get("script-settings"); ok {
				t.Logf("terminal status=%+v output=%q", session.Status(), session.GetBufferedOutput())
			}
		}
	})
	srv.procMgr.SetWorkspaceSourceRoots([]string{source})
	body := map[string]any{
		"terminal_id":     "script-settings",
		"working_dir":     source,
		"initial_command": "printf x >> deliveries",
	}
	start := func() map[string]any {
		t.Helper()
		rec := shellTerminalRequest(t, srv, http.MethodPost, "/api/v1/shell/terminal/start", body)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var result map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
		return result
	}
	require.Equal(t, true, start()["created"])
	require.Eventually(t, func() bool {
		data, err := os.ReadFile(filepath.Join(source, "deliveries"))
		return err == nil && string(data) == "x"
	}, 10*time.Second, 10*time.Millisecond)
	retry := start()
	require.Equal(t, false, retry["created"])
	require.Equal(t, true, retry["initial_command_sent"])
	session, ok := srv.procMgr.ShellManager().Get("script-settings")
	require.True(t, ok)
	_, err := session.Write([]byte("printf y >> deliveries\n"))
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		data, err := os.ReadFile(filepath.Join(source, "deliveries"))
		return err == nil && string(data) == "xy"
	}, 10*time.Second, 10*time.Millisecond)
}

func TestShellTerminalScopedStopAndInstanceTeardown(t *testing.T) {
	srv := newTestServer(t)
	t.Cleanup(func() { require.NoError(t, srv.procMgr.ShellManager().StopAll()) })
	rec := shellTerminalRequest(t, srv, http.MethodPost, "/api/v1/shell/terminal/start", map[string]any{
		"terminal_id": "bottom-panel",
		"scope":       map[string]string{"environment_id": "env-1"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = shellTerminalRequest(t, srv, http.MethodDelete, "/api/v1/shell/terminal/bottom-panel?environment_id=env-2", nil)
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	rec = shellTerminalRequest(t, srv, http.MethodGet, "/api/v1/shell/terminals", nil)
	require.JSONEq(t, `[{"terminal_id":"bottom-panel","scope":{"environment_id":"env-1"},"running":true}]`, rec.Body.String())

	rec = shellTerminalRequest(t, srv, http.MethodPost, "/api/v1/stop", nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = shellTerminalRequest(t, srv, http.MethodGet, "/api/v1/shell/terminals", nil)
	require.JSONEq(t, "[]", rec.Body.String())
	rec = shellTerminalRequest(t, srv, http.MethodPost, "/api/v1/shell/terminal/start", map[string]any{
		"terminal_id": "bottom-panel",
		"attach_only": true,
	})
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
}

func TestShellTerminalFallsBackForDirectoryOutsideWorkspace(t *testing.T) {
	srv := newTestServer(t)
	t.Cleanup(func() { require.NoError(t, srv.procMgr.ShellManager().StopAll()) })
	root := srv.procMgr.WorkDir()
	link := filepath.Join(root, "external-directory")
	require.NoError(t, os.Symlink(t.TempDir(), link))
	rec := shellTerminalRequest(t, srv, http.MethodPost, "/api/v1/shell/terminal/start", map[string]string{
		"terminal_id": "fallback",
		"working_dir": link,
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	session, ok := srv.procMgr.ShellManager().Get("fallback")
	require.True(t, ok)
	require.Equal(t, root, session.Status().Cwd)
}

// TestShellTerminalLifecycle drives a real PTY session end to end: start,
// stream input over the binary WebSocket protocol, observe it echoed back,
// resize through the 0x01-prefixed control frame, read the replayed buffer over
// HTTP, then stop. The echo is the only observation that proves the socket
// bytes reach the PTY rather than being swallowed by the read loop.
func TestShellTerminalLifecycle(t *testing.T) {
	srv := newTestServer(t)
	const terminalID = "term-1"

	start := shellTerminalRequest(t, srv, http.MethodPost, "/api/v1/shell/terminal/start", shellTerminalStartRequest{
		TerminalID: terminalID,
		Cols:       100,
		Rows:       30,
	})
	// Registered the moment the PTY can exist — before the assertions below,
	// any of which can t.Fatal and would otherwise leave the shell and its
	// goroutines running into goleak's check.
	t.Cleanup(func() {
		if err := srv.procMgr.ShellManager().StopAll(); err != nil {
			t.Errorf("stop all terminals: %v", err)
		}
	})
	if start.Code != http.StatusOK {
		t.Fatalf("start status = %d (body %s)", start.Code, start.Body.String())
	}
	if got := decodeShellTerminalBody(t, start); got["status"] != "started" || got["terminal_id"] != terminalID {
		t.Fatalf("start body = %+v", got)
	}

	httpServer := httptest.NewServer(srv.Router())
	defer httpServer.Close()
	conn, _, err := websocket.DefaultDialer.Dial(
		"ws"+strings.TrimPrefix(httpServer.URL, "http")+"/api/v1/shell/terminal/"+terminalID+"/stream", nil)
	if err != nil {
		t.Fatalf("dial terminal stream: %v", err)
	}
	defer func() { _ = conn.Close() }()

	// A resize control frame must be consumed as a command, never written to
	// the PTY — otherwise its JSON would land in the user's command line.
	resize, err := json.Marshal(map[string]uint16{"cols": 132, "rows": 43})
	if err != nil {
		t.Fatalf("marshal resize: %v", err)
	}
	if err := conn.WriteMessage(websocket.BinaryMessage, append([]byte{shellResizeByte}, resize...)); err != nil {
		t.Fatalf("write resize frame: %v", err)
	}

	const marker = "kandev-terminal-marker"
	if err := conn.WriteMessage(websocket.BinaryMessage, []byte("echo "+marker+"\r")); err != nil {
		t.Fatalf("write terminal input: %v", err)
	}

	streamed := readShellTerminalUntil(t, conn, marker)
	if strings.Contains(streamed, `"cols"`) {
		t.Errorf("resize control frame was forwarded to the PTY: %q", streamed)
	}

	buffer := shellTerminalRequest(t, srv, http.MethodGet, "/api/v1/shell/terminal/"+terminalID+"/buffer", nil)
	if buffer.Code != http.StatusOK {
		t.Fatalf("buffer status = %d (body %s)", buffer.Code, buffer.Body.String())
	}
	var replayed ShellBufferResponse
	if err := json.Unmarshal(buffer.Body.Bytes(), &replayed); err != nil {
		t.Fatalf("decode buffer: %v", err)
	}
	if !strings.Contains(replayed.Data, marker) {
		t.Errorf("buffered output = %q, want it to contain the streamed marker", replayed.Data)
	}

	stop := shellTerminalRequest(t, srv, http.MethodDelete, "/api/v1/shell/terminal/"+terminalID, nil)
	if stop.Code != http.StatusOK {
		t.Fatalf("stop status = %d (body %s)", stop.Code, stop.Body.String())
	}
	after := shellTerminalRequest(t, srv, http.MethodGet, "/api/v1/shell/terminal/"+terminalID+"/buffer", nil)
	if after.Code != http.StatusNotFound {
		t.Errorf("buffer after stop = %d, want 404 (body %s)", after.Code, after.Body.String())
	}
}

func TestShellTerminalStreamStripsClipboardReplay(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the initial command uses POSIX printf syntax")
	}
	srv := newTestServer(t)
	const terminalID = "term-replay-strip"
	start := shellTerminalRequest(t, srv, http.MethodPost, "/api/v1/shell/terminal/start", shellTerminalStartRequest{
		TerminalID:     terminalID,
		InitialCommand: "printf 'shell-replay-before-\\033]52;c;YQ==\\ashell-replay-after\\n'",
	})
	require.Equal(t, http.StatusOK, start.Code, start.Body.String())
	t.Cleanup(func() {
		if err := srv.procMgr.ShellManager().StopAll(); err != nil {
			t.Errorf("stop all terminals: %v", err)
		}
	})
	session, ok := srv.procMgr.ShellManager().Get(terminalID)
	require.True(t, ok)
	require.Eventually(t, func() bool {
		return strings.Contains(string(session.GetBufferedOutput()), "shell-replay-after")
	}, wsTestTimeout, 10*time.Millisecond, "shell replay output")

	httpServer := httptest.NewServer(srv.Router())
	defer httpServer.Close()
	conn, _, err := websocket.DefaultDialer.Dial(
		"ws"+strings.TrimPrefix(httpServer.URL, "http")+"/api/v1/shell/terminal/"+terminalID+"/stream", nil)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	streamed := readShellTerminalUntil(t, conn, "shell-replay-after")
	require.Contains(t, streamed, "shell-replay-before")
	require.NotContains(t, streamed, "\x1b]52;")
}

// readShellTerminalUntil accumulates binary frames until the marker appears.
// The PTY emits its prompt and the echoed keystrokes in an unpredictable number
// of frames, so the marker — not a frame count — is the synchronisation point.
func readShellTerminalUntil(t *testing.T, conn *websocket.Conn, marker string) string {
	t.Helper()
	var seen strings.Builder
	deadline := time.Now().Add(wsTestTimeout)
	for time.Now().Before(deadline) {
		_ = conn.SetReadDeadline(deadline)
		messageType, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read terminal frame (seen %q): %v", seen.String(), err)
		}
		if messageType != websocket.BinaryMessage {
			t.Fatalf("frame type = %d, want a binary frame", messageType)
		}
		seen.Write(data)
		if strings.Contains(seen.String(), marker) {
			return seen.String()
		}
	}
	t.Fatalf("marker %q never arrived; saw %q", marker, seen.String())
	return ""
}
