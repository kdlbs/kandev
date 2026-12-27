package lifecycle

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"
	spritesv2 "github.com/superfly/sprites-go/v2"
)

func TestSafeSpriteCommandErrorRetainsRetryableHTTPStatus(t *testing.T) {
	for _, test := range []struct {
		status    int
		transient bool
	}{
		{status: 403, transient: false},
		{status: 429, transient: true},
		{status: 503, transient: true},
	} {
		for _, sdk := range []string{"v1", "v2"} {
			t.Run(http.StatusText(test.status)+"/sdk-"+sdk, func(t *testing.T) {
				var source error
				if sdk == "v1" {
					source = &sprites.APIError{StatusCode: test.status}
				} else {
					source = &spritesv2.Error{StatusCode: test.status}
				}
				first := safeSpriteCommandError(source)
				second := safeSpriteCommandError(first)

				require.Equal(t, test.transient, isTransientUploadError(first))
				require.Equal(t, test.transient, isTransientUploadError(second))
			})
		}
	}
}

func TestSafeSpriteCommandErrorRetainsCommandExitStatus(t *testing.T) {
	first := &spriteCommandExitError{status: 36}
	got := safeSpriteCommandError(first)

	var exitErr *spriteCommandExitError
	require.ErrorAs(t, got, &exitErr)
	require.Equal(t, 36, exitErr.status)
	require.False(t, isTransientUploadError(got))
}

// @covers AC-EXECUTORS-SPRITE-RUNTIME-001.4
func TestSpritesUploadFailureClassification(t *testing.T) {
	newExecHandler := func(exitCodes ...int) http.Handler {
		var calls atomic.Int32
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).
				Upgrade(w, req, nil)
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()
			index := int(calls.Add(1)) - 1
			code := 0
			if index < len(exitCodes) {
				code = exitCodes[index]
			}
			_ = conn.WriteJSON(map[string]any{"type": "exit", "exit_code": code})
		})
	}

	t.Run("retry one v1 filesystem 503 after cleanup", func(t *testing.T) {
		api := newSpritesAPIServer(t)
		api.fileStatus = http.StatusCreated
		api.fileStatuses = []int{http.StatusServiceUnavailable, http.StatusCreated}
		api.execHandler = newExecHandler()

		executor := newTestSpritesExecutor(nil)
		executor.spriteAPIBaseURL = api.server.URL
		client := sprites.New("test-token", sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())
		data := []byte("complete managed helper payload")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		err := executor.writeFileWithRetry(ctx, "test-token", client.Sprite("kandev-abc"), spriteBackendV1,
			"/usr/local/bin", "/usr/local/bin/agentctl", data, 0o755)
		require.NoError(t, err)

		api.mu.Lock()
		defer api.mu.Unlock()
		require.Len(t, api.fileWrites, 2)
		require.Equal(t, data, api.fileWrites[1].content)
		require.Equal(t, []string{"write", "exec", "write", "exec"}, api.operations)
	})

	t.Run("retry one v1 connection reset after cleanup", func(t *testing.T) {
		api := newSpritesAPIServer(t)
		api.fileStatus = http.StatusCreated
		api.fileDisconnects = 1
		api.execHandler = newExecHandler()
		executor := newTestSpritesExecutor(nil)
		executor.spriteAPIBaseURL = api.server.URL
		client := sprites.New("test-token", sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		err := executor.writeFileWithRetry(ctx, "test-token", client.Sprite("kandev-abc"), spriteBackendV1,
			"/usr/local/bin", "/usr/local/bin/agentctl", []byte("helper"), 0o755)
		require.NoError(t, err)

		api.mu.Lock()
		defer api.mu.Unlock()
		require.Len(t, api.fileWrites, 2)
		require.Equal(t, []string{"write", "exec", "write", "exec"}, api.operations)
	})

	t.Run("exhausted v1 503 responses stop at the retry limit", func(t *testing.T) {
		api := newSpritesAPIServer(t)
		api.fileStatus = http.StatusServiceUnavailable
		api.fileStatuses = []int{
			http.StatusServiceUnavailable,
			http.StatusServiceUnavailable,
			http.StatusServiceUnavailable,
			http.StatusServiceUnavailable,
		}
		api.execHandler = newExecHandler()
		executor := newTestSpritesExecutor(nil)
		executor.spriteAPIBaseURL = api.server.URL
		client := sprites.New("test-token", sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		err := executor.writeFileWithRetry(ctx, "test-token", client.Sprite("kandev-abc"), spriteBackendV1,
			"/usr/local/bin", "/usr/local/bin/agentctl", []byte("helper"), 0o755)
		require.ErrorContains(t, err, "HTTP 503")

		api.mu.Lock()
		defer api.mu.Unlock()
		require.Len(t, api.fileWrites, spriteUploadMaxRetries+1)
		require.Len(t, api.operations, (spriteUploadMaxRetries+1)*2)
	})

	t.Run("terminal promotion exit does not retry and keeps its status", func(t *testing.T) {
		api := newSpritesAPIServer(t)
		api.fileStatus = http.StatusCreated
		api.execHandler = newExecHandler(36, 0)
		executor := newTestSpritesExecutor(nil)
		executor.spriteAPIBaseURL = api.server.URL
		client := sprites.New("test-token", sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		err := executor.writeFileWithRetry(ctx, "test-token", client.Sprite("kandev-abc"), spriteBackendV1,
			"/usr/local/bin", "/usr/local/bin/agentctl", []byte("helper"), 0o755)
		require.ErrorContains(t, err, "status 36")

		api.mu.Lock()
		defer api.mu.Unlock()
		require.Len(t, api.fileWrites, 1)
		require.Equal(t, []string{"write", "exec", "exec"}, api.operations)
	})

	t.Run("gate and publish exits do not retry", func(t *testing.T) {
		for _, gate := range []int{80, 81} {
			t.Run("gate-"+strconv.Itoa(gate), func(t *testing.T) {
				testSpriteTerminalTransferExit(t, gate)
			})
		}
		for status := 30; status <= 39; status++ {
			t.Run(strconv.Itoa(status), func(t *testing.T) {
				testSpriteTerminalTransferExit(t, status)
			})
		}
	})

	t.Run("cleanup failure preserves primary and cleanup categories without retry", func(t *testing.T) {
		api := newSpritesAPIServer(t)
		api.fileStatus = http.StatusServiceUnavailable
		api.execHandler = newExecHandler(80)
		executor := newTestSpritesExecutor(nil)
		executor.spriteAPIBaseURL = api.server.URL
		client := sprites.New("test-token", sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		err := executor.writeFileWithRetry(ctx, "test-token", client.Sprite("kandev-abc"), spriteBackendV1,
			"/usr/local/bin", "/usr/local/bin/agentctl", []byte("helper"), 0o755)
		require.ErrorContains(t, err, "HTTP 503")
		require.ErrorContains(t, err, "status 80")

		api.mu.Lock()
		defer api.mu.Unlock()
		require.Len(t, api.fileWrites, 1)
		require.Equal(t, []string{"write", "exec"}, api.operations)
	})
}

func testSpriteTerminalTransferExit(t *testing.T, status int) {
	t.Helper()
	api := newSpritesAPIServer(t)
	api.fileStatus = http.StatusCreated
	api.execHandler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).
			Upgrade(w, req, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.WriteJSON(map[string]any{"type": "exit", "exit_code": status})
	})
	executor := newTestSpritesExecutor(nil)
	executor.spriteAPIBaseURL = api.server.URL
	client := sprites.New("test-token", sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := executor.writeFileWithRetry(ctx, "test-token", client.Sprite("kandev-abc"), spriteBackendV1,
		"/usr/local/bin", "/usr/local/bin/agentctl", []byte("helper"), 0o755)
	require.ErrorContains(t, err, "status "+strconv.Itoa(status))
	api.mu.Lock()
	defer api.mu.Unlock()
	require.Len(t, api.fileWrites, 1)
	require.Equal(t, []string{"write", "exec", "exec"}, api.operations)
}

// @covers AC-EXECUTORS-SPRITE-RUNTIME-001.4
func TestSpriteUploadAttemptBudgetCoversOverallUploadBudget(t *testing.T) {
	require.GreaterOrEqual(t, spriteUploadAttemptTimeout, spriteUploadTimeout)
}

// @covers AC-EXECUTORS-SPRITE-RUNTIME-001.4
func TestSpritesUploadBudget(t *testing.T) {
	const (
		apiTimeout     = 25 * time.Millisecond
		providerDelay  = 100 * time.Millisecond
		requestTimeout = time.Second
	)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPut || !strings.HasSuffix(req.URL.Path, "/fs/write") {
			http.NotFound(w, req)
			return
		}
		if _, err := io.Copy(io.Discard, req.Body); err != nil {
			return
		}
		requests.Add(1)
		<-time.After(providerDelay)
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(server.Close)

	executor := &SpritesExecutor{spriteAPIBaseURL: server.URL}
	boundedClient := executor.newSpritesClientWithHTTPTimeout("fixture-token", apiTimeout)
	ctx, cancel := context.WithTimeout(t.Context(), requestTimeout)
	err := boundedClient.Sprite("fixture").Filesystem().WriteFileContext(ctx, "/tmp/helper", []byte("helper"), 0o600)
	cancel()
	require.ErrorIs(t, err, context.DeadlineExceeded)

	uploadClient := executor.newSpritesUploadClient("fixture-token")
	ctx, cancel = context.WithTimeout(t.Context(), requestTimeout)
	defer cancel()
	err = uploadClient.Sprite("fixture").Filesystem().WriteFileContext(ctx, "/tmp/helper", []byte("helper"), 0o600)
	require.NoError(t, err)
	require.EqualValues(t, 2, requests.Load())
}

func TestSpritesUploadCancellationAndV2Deadline(t *testing.T) {
	t.Run("v1 request body stall stops when the parent is canceled", func(t *testing.T) {
		bodyStarted := make(chan struct{})
		serverStopped := make(chan struct{})
		var startedOnce sync.Once
		var writes atomic.Int32
		var requestBodyBytes atomic.Int64
		var requestContentLength atomic.Int64
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.Method == http.MethodPut && strings.HasSuffix(req.URL.Path, "/fs/write") {
				writes.Add(1)
				requestContentLength.Store(req.ContentLength)
				buffer := make([]byte, 1024)
				count, _ := req.Body.Read(buffer)
				requestBodyBytes.Add(int64(count))
				startedOnce.Do(func() { close(bodyStarted) })
				select {
				case <-req.Context().Done():
				case <-serverStopped:
				}
				return
			}
			if req.Method == http.MethodGet && strings.HasSuffix(req.URL.Path, "/exec") {
				conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).
					Upgrade(w, req, nil)
				if err != nil {
					return
				}
				defer func() { _ = conn.Close() }()
				_ = conn.WriteJSON(map[string]any{"type": "exit", "exit_code": 0})
				return
			}
			http.NotFound(w, req)
		}))
		defer func() {
			close(serverStopped)
			server.Close()
		}()
		executor := &SpritesExecutor{spriteAPIBaseURL: server.URL}
		client := sprites.New("fixture-token", sprites.WithBaseURL(server.URL), sprites.WithDisableControl())
		ctx, cancel := context.WithCancel(t.Context())
		payload := bytes.Repeat([]byte("x"), 8<<20)
		finished := make(chan error, 1)
		go func() {
			finished <- executor.writeFileWithRetry(ctx, "fixture-token", client.Sprite("fixture"), spriteBackendV1,
				"/usr/local/bin", "/usr/local/bin/agentctl", payload, 0o755)
		}()

		<-bodyStarted
		require.Less(
			t,
			requestBodyBytes.Load(),
			requestContentLength.Load(),
			"provider must leave the request body unread",
		)
		select {
		case err := <-finished:
			require.FailNow(t, "upload completed before the provider resumed reading the request body: %v", err)
		case <-time.After(50 * time.Millisecond):
		}
		cancel()
		err := <-finished
		require.ErrorIs(t, err, context.Canceled)
		require.Less(
			t,
			requestBodyBytes.Load(),
			requestContentLength.Load(),
			"parent cancellation must end the stalled body transfer",
		)
		require.EqualValues(t, 1, writes.Load())
	})

	t.Run("v2 streaming command ends at the parent deadline", func(t *testing.T) {
		var uploadCommands atomic.Int32
		var cleanupCommands atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.Method != http.MethodGet || !strings.HasSuffix(req.URL.Path, "/exec") {
				http.NotFound(w, req)
				return
			}
			command := strings.Join(req.URL.Query()["cmd"], " ")
			isCleanup := strings.Contains(command, spriteCleanupScript())
			if isCleanup {
				cleanupCommands.Add(1)
			} else {
				uploadCommands.Add(1)
			}
			conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).
				Upgrade(w, req, nil)
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()
			if err := conn.WriteJSON(map[string]any{"type": "session_info", "session_id": "fixture", "tty": false}); err != nil {
				return
			}
			for {
				frameType, frame, readErr := conn.ReadMessage()
				if readErr != nil || frameType != websocket.BinaryMessage || len(frame) == 0 {
					return
				}
				if frame[0] == 4 {
					if isCleanup {
						_ = conn.WriteMessage(websocket.BinaryMessage, []byte{3, 0})
						return
					}
					for {
						if _, _, readErr = conn.ReadMessage(); readErr != nil {
							return
						}
					}
				}
			}
		}))
		defer server.Close()
		executor := &SpritesExecutor{spriteAPIBaseURL: server.URL}
		client := sprites.New("fixture-token", sprites.WithBaseURL(server.URL), sprites.WithDisableControl())
		ctx, cancel := context.WithTimeout(t.Context(), 60*time.Millisecond)
		defer cancel()

		err := executor.writeFileWithRetry(ctx, "fixture-token", client.Sprite("fixture"), spriteBackendV2,
			"/usr/local/bin", "/usr/local/bin/agentctl", []byte("helper"), 0o755)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.EqualValues(t, 1, uploadCommands.Load())
		require.EqualValues(t, 1, cleanupCommands.Load())
	})
}
