package lifecycle

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"
)

type spritesControlCommand struct {
	path  string
	args  []string
	stdin []byte
}

// @covers AC-EXECUTORS-SPRITE-RUNTIME-001.1
// @covers AC-EXECUTORS-SPRITE-RUNTIME-001.4
func TestSpritesLargeUploadUsesSupportedTransport(t *testing.T) {
	commands := make(chan spritesControlCommand, 2)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/v1/sprites/fixture/exec" || req.Header.Get("Sprites-Api-Version") != "2026-12-01" {
			t.Errorf("unexpected Sprite 2 exec request: path=%q api_version=%q", req.URL.Path, req.Header.Get("Sprites-Api-Version"))
			http.Error(w, "unsupported legacy Sprite route", http.StatusConflict)
			return
		}
		attempt := requests.Add(1)
		if attempt == 1 {
			http.Error(w, "temporary transport reset", http.StatusServiceUnavailable)
			return
		}
		connection, err := (&websocket.Upgrader{}).Upgrade(w, req, nil)
		if err != nil {
			return
		}
		defer func() { _ = connection.Close() }()
		if err := connection.WriteJSON(map[string]any{"type": "session_info", "session_id": "fixture-session", "tty": false}); err != nil {
			return
		}
		var input []byte
		for {
			frameType, frame, err := connection.ReadMessage()
			if err != nil || frameType != websocket.BinaryMessage || len(frame) == 0 {
				return
			}
			switch frame[0] {
			case 0:
				input = append(input, frame[1:]...)
			case 4:
				commands <- spritesControlCommand{path: req.URL.Path, args: req.URL.Query()["cmd"], stdin: input}
				_ = connection.WriteMessage(websocket.BinaryMessage, []byte{3, 0})
				return
			default:
				t.Errorf("unexpected Sprite 2 exec frame %d", frame[0])
				return
			}
		}
	}))
	defer server.Close()

	client := sprites.New("fixture-token", sprites.WithBaseURL(server.URL), sprites.WithDisableControl())
	sprite := client.Sprite("fixture")
	// Random 6-bit values keep the compressed payload near a real controller's size.
	data := make([]byte, 54_390_946)
	_, _ = rand.NewChaCha8([32]byte{1}).Read(data)
	for i := range data {
		data[i] &= 0x3f
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	executor := &SpritesExecutor{spriteAPIBaseURL: server.URL}
	if err := executor.writeGzipFileWithRetry(ctx, "fixture-token", sprite, spriteBackendV2,
		"/usr/local/bin", "/usr/local/bin/agentctl", data, 0o755); err != nil {
		t.Fatalf("compressed Sprite controller transfer failed: %v", err)
	}
	gate := []byte(spriteTransferGate + "\n")
	select {
	case cleanup := <-commands:
		if !bytes.Equal(cleanup.stdin, gate) || !strings.Contains(strings.Join(cleanup.args, " "), "rm -f") {
			t.Fatalf("failed upload cleanup command was not verified: %#v", cleanup)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for cleanup after the transient reset")
	}
	select {
	case command := <-commands:
		if command.path != "/v1/sprites/fixture/exec" {
			t.Fatalf("transfer used path %q", command.path)
		}
		if !bytes.HasPrefix(command.stdin, gate) {
			t.Fatalf("command input does not start with the private transfer gate")
		}
		payload := command.stdin[len(gate):]
		if len(payload) >= len(data) {
			t.Fatalf("compressed payload has %d bytes, want fewer than the %d-byte controller", len(payload), len(data))
		}
		reader, err := gzip.NewReader(bytes.NewReader(payload))
		if err != nil {
			t.Fatalf("open gzip payload: %v", err)
		}
		decompressed, err := io.ReadAll(reader)
		if err != nil {
			t.Fatalf("decompress controller payload: %v", err)
		}
		if err := reader.Close(); err != nil {
			t.Fatalf("close gzip payload: %v", err)
		}
		if !bytes.Equal(decompressed, data) {
			t.Fatalf("decompressed %d controller bytes, want exact %d-byte input", len(decompressed), len(data))
		}
		joined := strings.Join(command.args, " ")
		for _, required := range []string{"gzip -dc", "sha256sum", "mv -fT", "chmod", "/usr/local/bin/agentctl"} {
			if !strings.Contains(joined, required) {
				t.Fatalf("transfer command is missing %q", required)
			}
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for the streamed Sprite command")
	}
	if got := requests.Load(); got != 3 {
		t.Fatalf("Sprite 2 exec requests = %d, want one reset, verified cleanup and one retry", got)
	}
}

func TestSpritesV2BridgeForwardsBytesAfterInputEOF(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("the Sprite 2 guest relay requires python3")
	}
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	deadline := time.Now().Add(10 * time.Second)
	if err := listener.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithDeadline(t.Context(), deadline)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-c", spriteV2ExecBridgeScript, strconv.Itoa(listener.Addr().(*net.TCPAddr).Port))
	cmd.Stdin = bytes.NewReader([]byte("ping\x00\xff"))
	var output bytes.Buffer
	cmd.Stdout = &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := cmd.Wait(); err != nil || output.String() != ".pong" {
			t.Errorf("relay response = %q, err = %v", output.String(), err)
		}
	}()
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	if data, err := io.ReadAll(conn); err != nil || string(data) != "ping\x00\xff" {
		t.Fatalf("relay request = %q, err = %v", data, err)
	}
	if _, err := io.WriteString(conn, "pong"); err != nil {
		t.Fatal(err)
	}
}

func TestSpritesV2PrivateExecRelayAcceptsIndependentConnectionsAndCleansUp(t *testing.T) {
	const (
		token      = "fixture-token"
		remotePort = 8765
	)
	var requests atomic.Int32
	var completed atomic.Int32
	var bridges atomic.Int32
	var ready atomic.Int32
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") != "Bearer "+token || req.Header.Get("Sprites-Api-Version") != spritesAPIVersion {
			t.Errorf("Sprite 2 exec request is missing its configured credential or API version")
		}
		// The SDK may signal an active exec session when its bridge is canceled.
		if req.Method == http.MethodPost && req.URL.Path == "/v1/sprites/fixture/exec/fixture/kill" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"signal":"SIGKILL"}`)
			return
		}
		if req.URL.Path != "/v1/sprites/fixture/exec" {
			t.Errorf("unexpected Sprite 2 exec request: path=%q", req.URL.Path)
			http.Error(w, "unsupported command transport", http.StatusConflict)
			return
		}
		requests.Add(1)
		command := strings.Join(req.URL.Query()["cmd"], " ")
		bridge := strings.Contains(command, spriteV2ExecBridgeScript)
		bridgeNumber := int32(0)
		if bridge {
			bridgeNumber = bridges.Add(1)
		}
		if bridge && (!strings.Contains(command, "127.0.0.1") || !strings.Contains(command, strconv.Itoa(remotePort))) {
			t.Errorf("Sprite 2 bridge command does not target its fixed loopback service: %q", command)
		}
		connection, err := upgrader.Upgrade(w, req, nil)
		if err != nil {
			return
		}
		defer func() { _ = connection.Close() }()
		if err := connection.WriteJSON(map[string]any{"type": "session_info", "session_id": "fixture", "tty": false}); err != nil {
			return
		}
		if bridge {
			if err := connection.WriteMessage(websocket.BinaryMessage, []byte{1, '.'}); err != nil {
				return
			}
			ready.Add(1)
		}
		var input []byte
		for {
			frameType, frame, err := connection.ReadMessage()
			if err != nil || frameType != websocket.BinaryMessage || len(frame) == 0 {
				return
			}
			switch frame[0] {
			case 0:
				input = append(input, frame[1:]...)
				if bridge && bytes.Contains(input, []byte("GET /")) {
					if err := connection.WriteMessage(websocket.BinaryMessage, []byte{1, 'o', 'k'}); err != nil {
						return
					}
					_ = connection.WriteMessage(websocket.BinaryMessage, []byte{3, 0})
					completed.Add(1)
					return
				}
			case 4:
				if bridge && bridgeNumber <= 2 {
					t.Errorf("Sprite 2 bridge closed stdin before the private connection finished")
					return
				}
				if bridge {
					_ = connection.WriteMessage(websocket.BinaryMessage, []byte{3, 0})
					return
				}
				_ = connection.WriteMessage(websocket.BinaryMessage, []byte{3, 0})
				return
			default:
				t.Errorf("unexpected Sprite 2 exec frame %d", frame[0])
				return
			}
		}
	}))
	defer server.Close()

	executor := &SpritesExecutor{spriteAPIBaseURL: server.URL, logger: newTestLogger()}
	sprite := sprites.New(token, sprites.WithBaseURL(server.URL), sprites.WithDisableControl()).Sprite("fixture")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	proxy, err := executor.createPortForwardingSession(ctx, token, sprite, spriteBackendV2, "fixture", remotePort)
	if err != nil {
		t.Fatalf("open private Sprite 2 relay: %v", err)
	}
	if got := proxy.listener.Addr().String(); !strings.HasPrefix(got, "127.0.0.1:") {
		t.Fatalf("Sprite 2 listener bound to %q, want loopback only", got)
	}
	for _, path := range []string{"/one", "/two"} {
		connection, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", proxy.localPort), time.Second)
		if err != nil {
			t.Fatalf("connect to private relay for %s: %v", path, err)
		}
		if _, err := io.WriteString(connection, "GET "+path+" HTTP/1.1\r\n\r\n"); err != nil {
			_ = connection.Close()
			t.Fatalf("write request for %s: %v", path, err)
		}
		_ = connection.SetReadDeadline(time.Now().Add(2 * time.Second))
		response, err := io.ReadAll(connection)
		_ = connection.Close()
		if err != nil || string(response) != "ok" {
			t.Fatalf("private relay response for %s = %q, %v; want ok", path, response, err)
		}
	}
	if requests.Load() != 3 || completed.Load() != 2 {
		t.Fatalf("Sprite 2 exec requests/completed bridges = %d/%d, want 3/2", requests.Load(), completed.Load())
	}
	pending, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", proxy.localPort), time.Second)
	if err != nil {
		t.Fatalf("connect to private relay for cancellation: %v", err)
	}
	defer func() { _ = pending.Close() }()
	deadline := time.Now().Add(2 * time.Second)
	for ready.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if ready.Load() != 3 || requests.Load() != 4 {
		t.Fatalf("pending Sprite 2 bridge readiness/requests = %d/%d, want three/four including the preflight", ready.Load(), requests.Load())
	}
	executor.closeProxySession(proxy)
	if _, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", proxy.localPort), 100*time.Millisecond); err == nil {
		t.Fatal("private Sprite 2 listener remained reachable after cleanup")
	}
	_ = pending.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := pending.Read(make([]byte, 1)); err == nil {
		t.Fatal("active Sprite 2 relay connection remained open after cancellation")
	}
	select {
	case <-proxy.done:
	default:
		t.Fatal("Sprite 2 relay goroutines remained after cleanup")
	}
}

func TestSpritesReadFileUsesVersionedExecTransport(t *testing.T) {
	const token = "fixture-read-token"
	want := []byte{0, 1, 2, 0xff, 'r', 'e', 'a', 'd'}
	url := spriteExecOutputFixture(t, token, `cat -- "$target" /tmp /tmp/owner`, want)
	executor := &SpritesExecutor{spriteAPIBaseURL: url}
	sprite := sprites.New(token, sprites.WithBaseURL(url), sprites.WithDisableControl()).Sprite("fixture")
	got, err := executor.readSpriteFile(context.Background(), token, sprite, spriteBackendV2, "/tmp", "/tmp/owner")
	if err != nil {
		t.Fatalf("read Sprite 2 file: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("Sprite 2 file bytes = %v, want %v", got, want)
	}
}

// @covers AC-EXECUTORS-SPRITE-RUNTIME-001.1
func TestSpritesPreflightRequiresGzip(t *testing.T) {
	require.Contains(t, spritePreflightScript(), " gzip ", "the utility check must include gzip")
}

func TestSpritesPreflightWithoutHomeOverride(t *testing.T) {
	const token = "fixture-preflight-token"
	url := spriteExecOutputFixture(t, token, spritePreflightScript(), []byte("/root\n"))
	executor := &SpritesExecutor{spriteAPIBaseURL: url}
	sprite := sprites.New(token, sprites.WithBaseURL(url), sprites.WithDisableControl()).Sprite("fixture")
	home, err := executor.preflightSpritesNewLaunch(t.Context(), token, sprite, spriteBackendV2, &ExecutorCreateRequest{})
	if err != nil || home != "/root" {
		t.Fatalf("preflight home = %q, error = %v", home, err)
	}
}

func TestSpritesV2SuccessfulCommandOutput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = fmt.Fprintln(w, `{"type":"stdout","data":"/home/sprite"}`)
		_, _ = fmt.Fprintln(w, `{"type":"exec","exit_status":0}`)
	}))
	defer server.Close()
	executor := &SpritesExecutor{spriteAPIBaseURL: server.URL}
	sprite := sprites.New("fixture", sprites.WithDisableControl()).Sprite("fixture")
	out, err := executor.runSpriteCommandOutput(t.Context(), "fixture", sprite, spriteBackendV2, "sh", "-lc", `printf %s "$HOME"`)
	if err != nil || string(out) != "/home/sprite" {
		t.Fatalf("read journal home = %q, error = %v", out, err)
	}
}

func spriteExecOutputFixture(t *testing.T, token, expected string, want []byte) string {
	t.Helper()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/v1/sprites/fixture/exec" || req.Header.Get("Sprites-Api-Version") != spritesAPIVersion {
			t.Errorf("unexpected Sprite 2 exec request: path=%q api_version=%q", req.URL.Path, req.Header.Get("Sprites-Api-Version"))
			http.Error(w, "unsupported legacy Sprite route", http.StatusConflict)
			return
		}
		if req.Header.Get("Authorization") != "Bearer "+token {
			t.Errorf("Sprite 2 exec request is missing its configured credential")
		}
		args := req.URL.Query()["cmd"]
		command := strings.Join(args, " ")
		for _, arg := range args {
			if arg == "" {
				http.Error(w, "empty command argument", http.StatusBadRequest)
				return
			}
		}
		if !strings.Contains(command, expected) {
			t.Errorf("unexpected command %q, want %q", command, expected)
		}
		requests.Add(1)
		connection, err := (&websocket.Upgrader{}).Upgrade(w, req, nil)
		if err != nil {
			return
		}
		defer func() { _ = connection.Close() }()
		if err := connection.WriteJSON(map[string]any{"type": "session_info", "session_id": "fixture-read", "tty": false}); err != nil {
			return
		}
		var input []byte
		for {
			frameType, frame, err := connection.ReadMessage()
			if err != nil || frameType != websocket.BinaryMessage || len(frame) == 0 {
				return
			}
			switch frame[0] {
			case 0:
				input = append(input, frame[1:]...)
			case 4:
				if string(input) != spriteTransferGate+"\n" {
					t.Errorf("Sprite 2 exec command input = %q, want transfer gate", input)
					return
				}
				if err := connection.WriteMessage(websocket.BinaryMessage, append([]byte{1}, want...)); err != nil {
					return
				}
				_ = connection.WriteMessage(websocket.BinaryMessage, []byte{3, 0})
				return
			default:
				t.Errorf("unexpected Sprite 2 exec frame %d", frame[0])
				return
			}
		}
	}))
	t.Cleanup(func() {
		server.Close()
		if requests.Load() != 1 {
			t.Errorf("Sprite 2 exec requests = %d, want one", requests.Load())
		}
	})
	return server.URL

}

func TestSpritesRestrictedExecAccessIsSanitizedWithoutProxyFallback(t *testing.T) {
	const (
		token       = "fixture-restricted-token"
		privateBody = "Bearer fixture-restricted-token cannot execute commands"
	)
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		requests = append(requests, req.Method+" "+req.URL.Path)
		switch {
		case req.Method == http.MethodGet && req.URL.Path == "/v1/sprites/fixture":
			_, _ = w.Write([]byte(`{"name":"fixture","backend":"sprites_2","status":"running"}`))
		case req.Method == http.MethodGet && req.URL.Path == "/v1/sprites/fixture/exec":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(privateBody))
		default:
			t.Errorf("unexpected Sprite request %s %s", req.Method, req.URL.Path)
			http.NotFound(w, req)
		}
	}))
	defer server.Close()

	backend, err := readSpriteBackend(context.Background(), token, "fixture", server.URL)
	if err != nil || backend != spriteBackendV2 {
		t.Fatalf("list-only credential backend lookup = %q, %v; want Sprite 2", backend, err)
	}
	executor := &SpritesExecutor{spriteAPIBaseURL: server.URL, logger: newTestLogger()}
	sprite := sprites.New(token, sprites.WithBaseURL(server.URL), sprites.WithDisableControl()).Sprite("fixture")
	proxy, err := executor.createPortForwardingSession(context.Background(), token, sprite, backend, "fixture", spritesAgentctlPort)
	if err == nil || proxy != nil {
		t.Fatalf("restricted Sprite 2 exec access returned proxy %#v, error %v", proxy, err)
	}
	if !strings.Contains(err.Error(), "execution permissions") || !strings.Contains(err.Error(), "HTTP 403") || strings.Contains(err.Error(), token) || strings.Contains(err.Error(), privateBody) {
		t.Fatalf("restricted Sprite 2 error = %v; want actionable sanitized HTTP 403", err)
	}
	if strings.Join(requests, ",") != "GET /v1/sprites/fixture,GET /v1/sprites/fixture/exec" {
		t.Fatalf("restricted access provider calls = %q; want details and exec only", requests)
	}
}

func TestSpritesTransferScriptVerifiesAndPublishesAtomically(t *testing.T) {
	root := t.TempDir()
	destination := filepath.Join(root, "bin", "agentctl")
	tempPath := filepath.Join(root, "bin", ".kandev-upload-test")
	data := []byte{0, 1, 2, 0xff, 'x'}
	digest := sha256.Sum256(data)
	args := []string{root, destination, tempPath, "5", hex.EncodeToString(digest[:]), "755", strconv.Itoa(os.Getuid())}
	if err := runLocalTransferScript(t, spriteUploadScript(), args, data); err != nil {
		t.Fatalf("verified transfer failed: %v", err)
	}
	got, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatal("published content does not match the binary input")
	}
	info, err := os.Stat(destination)
	if err != nil {
		t.Fatal(err)
	}
	if gotMode := info.Mode().Perm(); gotMode != 0o755 {
		t.Fatalf("published mode = %04o, want 0755", gotMode)
	}
	if _, err := os.Lstat(tempPath); !os.IsNotExist(err) {
		t.Fatalf("temporary file remains after publication: %v", err)
	}
}

func TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish(t *testing.T) {
	data := []byte("controller bytes that must match after gzip transfer")
	compressed := gzipBytes(t, data)
	digest := sha256.Sum256(data)
	for _, test := range []struct {
		name   string
		script func() string
		args   []string
		input  []byte
		want   string
	}{
		{
			name:   "sprite 2 publishes verified output",
			script: spriteUploadScript,
			args:   []string{"gzip"},
			input:  compressed,
			want:   string(data),
		},
		{
			name:   "sprite 1 promotes verified output",
			script: spritePromoteScript,
			args:   []string{"controller", "gzip"},
			input:  compressed,
			want:   string(data),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			destination := filepath.Join(root, "bin", "agentctl")
			tempPath := filepath.Join(root, "bin", ".kandev-upload-gzip")
			if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(destination, []byte("previous controller"), 0o755); err != nil {
				t.Fatal(err)
			}
			args := []string{root, destination, tempPath, strconv.Itoa(len(data)), hex.EncodeToString(digest[:]), "755", strconv.Itoa(os.Getuid())}
			args = append(args, test.args...)
			input := test.input
			if test.args[0] == "controller" {
				if err := os.WriteFile(tempPath, compressed, 0o600); err != nil {
					t.Fatal(err)
				}
				input = nil
			}
			if err := runLocalTransferScript(t, test.script(), args, input); err != nil {
				t.Fatalf("compressed transfer failed: %v", err)
			}
			got, err := os.ReadFile(destination)
			if err != nil || string(got) != test.want {
				t.Fatalf("published controller = %q, err=%v", got, err)
			}
			info, err := os.Stat(destination)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o755 {
				t.Fatalf("published controller mode = %04o, want 0755", info.Mode().Perm())
			}
			requireOwnedByCurrentUser(t, info)
			for _, path := range []string{tempPath, tempPath + ".decoded", tempPath + ".stage"} {
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Fatalf("temporary path %q remains after publication: %v", path, err)
				}
			}
		})
	}

	for _, generation := range []struct {
		name   string
		script func() string
		args   []string
	}{
		{name: "sprite 2", script: spriteUploadScript, args: []string{"gzip"}},
		{name: "sprite 1", script: spritePromoteScript, args: []string{"controller", "gzip"}},
	} {
		for _, failure := range []string{"truncated gzip", "wrong digest"} {
			t.Run(generation.name+" "+failure, func(t *testing.T) {
				root := t.TempDir()
				destination := filepath.Join(root, "bin", "agentctl")
				tempPath := filepath.Join(root, "bin", ".kandev-upload-gzip")
				require.NoError(t, os.MkdirAll(filepath.Dir(destination), 0o755))
				require.NoError(t, os.WriteFile(destination, []byte("previous controller"), 0o755))
				digestHex := hex.EncodeToString(digest[:])
				input := compressed
				if failure == "truncated gzip" {
					input = compressed[:len(compressed)-3]
				} else {
					digestHex = strings.Repeat("0", 64)
				}
				args := []string{root, destination, tempPath, strconv.Itoa(len(data)), digestHex, "755", strconv.Itoa(os.Getuid())}
				args = append(args, generation.args...)
				require.Error(t, runLocalTransferScript(t, generation.script(), args, input))
				got, err := os.ReadFile(destination)
				require.NoError(t, err)
				require.Equal(t, "previous controller", string(got))
				require.NoFileExists(t, tempPath)
				require.NoFileExists(t, tempPath+".decoded")
				require.NoDirExists(t, tempPath+".stage")
			})
		}
	}
}

func TestSpritesTransferScriptRejectsCorruptAndSymlinkedPaths(t *testing.T) {
	t.Run("corrupt data does not replace the target", func(t *testing.T) {
		root := t.TempDir()
		destination := filepath.Join(root, "bin", "agentctl")
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(destination, []byte("previous"), 0o600); err != nil {
			t.Fatal(err)
		}
		tempPath := filepath.Join(root, "bin", ".kandev-upload-test")
		if err := runLocalTransferScript(t, spriteUploadScript(),
			[]string{root, destination, tempPath, "3", strings.Repeat("0", 64), "755", strconv.Itoa(os.Getuid())}, []byte("new")); err == nil {
			t.Fatal("corrupt transfer succeeded")
		}
		got, err := os.ReadFile(destination)
		if err != nil || string(got) != "previous" {
			t.Fatalf("previous target = %q, err=%v", got, err)
		}
		if _, err := os.Lstat(tempPath); !os.IsNotExist(err) {
			t.Fatalf("temporary file remains after rejected transfer: %v", err)
		}
	})

	t.Run("symlinked parent cannot escape root", func(t *testing.T) {
		root := t.TempDir()
		outside := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(root, "link", "secret")
		temp := filepath.Join(root, "link", ".kandev-upload-test")
		digest := sha256.Sum256([]byte("private"))
		if err := runLocalTransferScript(t, spriteUploadScript(),
			[]string{root, target, temp, "7", hex.EncodeToString(digest[:]), "600", strconv.Itoa(os.Getuid())}, []byte("private")); err == nil {
			t.Fatal("transfer through a symlink succeeded")
		}
		if _, err := os.Stat(filepath.Join(outside, "secret")); !os.IsNotExist(err) {
			t.Fatalf("symlink target was created: %v", err)
		}
	})
}

func TestSpritesTransferCleanupRejectsSymlinkedParent(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(outside, ".kandev-upload-secret")
	if err := os.WriteFile(secret, []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := runLocalTransferScript(t, spriteCleanupScript(), []string{root, filepath.Join(root, "link", filepath.Base(secret))}, nil)
	if err == nil {
		t.Fatal("cleanup through a symlinked parent succeeded")
	}
	if data, err := os.ReadFile(secret); err != nil || string(data) != "private" {
		t.Fatalf("cleanup modified the out-of-root file: %q, err=%v", data, err)
	}
}

func TestValidateSpriteTransferPathRejectsTraversal(t *testing.T) {
	for _, target := range []string{"/root/../etc/passwd", "/workspace/project/../../root/secret", "relative/path"} {
		if err := validateSpriteTransferPath("/root", target); err == nil {
			t.Errorf("path %q was accepted", target)
		}
	}
	if err := validateSpriteTransferPath("/root", "/root/.config/credentials"); err != nil {
		t.Fatalf("valid home path rejected: %v", err)
	}
}

func runLocalTransferScript(t *testing.T, script string, args []string, data []byte) error {
	t.Helper()
	commandArgs := append([]string{"-c", script, "sh"}, args...)
	command := exec.Command("sh", commandArgs...)
	command.Stdin = bytes.NewReader(data)
	command.Env = append(os.Environ(), "PATH="+linuxGuestTestPath(t, os.Getenv("PATH")))
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, output)
	}
	return nil
}

func TestSpritesV1CommandErrorsHideProviderDetails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "private provider detail", http.StatusForbidden)
	}))
	defer server.Close()
	executor := &SpritesExecutor{spriteAPIBaseURL: server.URL}
	sprite := executor.newSpritesClient("fixture").Sprite("fixture")
	_, outputErr := executor.runSpriteCommandOutput(t.Context(), "fixture", sprite, spriteBackendV1, "true")
	_, inputErr := executor.runSpriteCommandInput(t.Context(), "fixture", sprite, spriteBackendV1, "true", bytes.NewReader(nil))
	_, combinedErr := executor.runSpriteCommandCombined(t.Context(), "fixture", sprite, spriteBackendV1, "true")
	for name, err := range map[string]error{"output": outputErr, "input": inputErr, "combined": combinedErr} {
		if err == nil || (err.Error() != "sprite command transport failed with HTTP 403" && err.Error() != "sprite command failed") {
			t.Errorf("%s returned an unsanitized provider error: %v", name, err)
		}
	}
}

// @covers AC-EXECUTORS-SPRITE-RUNTIME-001.5
func TestSpritesPromoteGuestOwnedController(t *testing.T) {
	for _, tc := range []struct {
		name string
		exit int
	}{
		{"verified", 0}, {"symlink", 35}, {"digest", 37}, {"owner", 39}, {"mode", 38},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dest := filepath.Join(root, "agentctl")
			temp := filepath.Join(root, ".kandev-upload-test")
			require.NoError(t, os.WriteFile(dest, []byte("previous"), 0o755))
			upload, err := os.OpenFile(temp, os.O_CREATE|os.O_RDWR, 0o600)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, upload.Close()) })
			_, err = upload.WriteString("new")
			require.NoError(t, err)
			if os.Geteuid() == 0 {
				require.NoError(t, upload.Chown(1001, -1))
			}
			owner := os.Geteuid()
			digest := fmt.Sprintf("%x", sha256.Sum256([]byte("new")))
			switch tc.name {
			case "owner":
				owner++
			case "digest":
				digest = strings.Repeat("0", 64)
			case "symlink":
				require.NoError(t, os.Remove(temp))
				require.NoError(t, os.Symlink(dest, temp))
			}
			script := spritePromoteScript()
			if tc.name == "mode" {
				script = "chmod() { command chmod 4755 \"$2\"; }\n" + script
			}
			args := []string{root, dest, temp, "3", digest, "755", strconv.Itoa(owner), "controller"}
			err = runLocalTransferScript(t, script, args, nil)
			want := "previous"
			if tc.exit == 0 {
				require.NoError(t, err)
				want = "new"
				before, err := upload.Stat()
				require.NoError(t, err)
				after, err := os.Stat(dest)
				require.NoError(t, err)
				require.False(t, os.SameFile(before, after))
				require.Equal(t, os.FileMode(0o755), after.Mode().Perm())
				ownership := exec.Command("sh", "-c", `stat -c '%u' "$1"`, "sh", dest)
				ownership.Env = append(os.Environ(), "PATH="+linuxGuestTestPath(t, os.Getenv("PATH")))
				uid, err := ownership.Output()
				require.NoError(t, err)
				require.Equal(t, strconv.Itoa(owner), strings.TrimSpace(string(uid)))
			} else {
				require.ErrorContains(t, err, fmt.Sprintf("exit status %d", tc.exit))
			}
			_, err = upload.WriteAt([]byte("bad"), 0)
			require.NoError(t, err)
			got, err := os.ReadFile(dest)
			require.NoError(t, err)
			require.Equal(t, want, string(got))
			entries, err := os.ReadDir(root)
			require.NoError(t, err)
			require.Len(t, entries, 1)
		})
	}
}

func TestSpritesTransferCleanupInterruptedController(t *testing.T) {
	root := t.TempDir()
	temp := filepath.Join(root, ".kandev-upload-test")
	stage := temp + ".stage"
	require.NoError(t, os.Mkdir(stage, 0o700))
	for _, name := range []string{temp, temp + ".decoded", filepath.Join(stage, "agentctl"), filepath.Join(stage, "agentctl.decoded"), temp + "-other"} {
		require.NoError(t, os.WriteFile(name, []byte("data"), 0o600))
	}
	args := []string{root, temp, "controller"}
	require.NoError(t, runLocalTransferScript(t, spriteCleanupScript(), args, nil))
	require.NoDirExists(t, stage)
	require.NoFileExists(t, temp)
	require.FileExists(t, temp+"-other")
	require.NoError(t, os.Symlink(root, stage))
	require.NoError(t, os.WriteFile(filepath.Join(root, "agentctl"), []byte("old"), 0o755))
	require.Error(t, runLocalTransferScript(t, spriteCleanupScript(), args, nil))
	require.FileExists(t, filepath.Join(root, "agentctl"))
}
