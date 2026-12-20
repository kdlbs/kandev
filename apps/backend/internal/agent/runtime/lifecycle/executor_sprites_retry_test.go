package lifecycle

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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
