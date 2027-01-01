package lifecycle

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"
)

func TestSpritesPrepareScriptExit137ConciseError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/exec") {
			http.NotFound(w, r)
			return
		}
		conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		if err := conn.WriteJSON(map[string]any{"type": "session_info", "session_id": "fixture", "tty": false}); err != nil {
			return
		}
		output := "cloning repository\n\x1b[36mInstalling backend dependencies...\x1b[0m\ninstalling web dependencies\n"
		if err := conn.WriteMessage(websocket.BinaryMessage, append([]byte{1}, []byte(output)...)); err != nil {
			return
		}
		_ = conn.WriteMessage(websocket.BinaryMessage, []byte{3, 137})
	}))
	defer server.Close()

	var streamed []string
	executor := newTestSpritesExecutor(nil)
	executor.spriteAPIBaseURL = server.URL
	req := &ExecutorCreateRequest{
		Metadata: map[string]interface{}{MetadataKeySetupScript: "echo fixture"},
		Env:      map[string]string{},
	}
	err := executor.runPrepareScript(context.Background(), sprites.New("token").Sprite("box"), req, spriteBackendV2, "token", func(output string) {
		streamed = append(streamed, output)
	})
	require.Error(t, err)
	message := err.Error()
	require.Contains(t, message, "prepare script failed: exit status 137")
	require.Contains(t, message, "SIGKILL")
	require.Contains(t, message, "possible OOM")
	require.NotContains(t, message, "\x1b")
	require.NotContains(t, message, "[36m")
	require.NotContains(t, message, "Installing backend dependencies")
	require.NotEmpty(t, streamed)
	require.NotContains(t, strings.Join(streamed, ""), "\x1b")
	require.Contains(t, strings.Join(streamed, ""), "Installing backend dependencies...")
}

func TestPrepareScriptFailureHandlesProcessExitError(t *testing.T) {
	err := exec.Command("sh", "-c", "exit 137").Run()
	require.Error(t, err)
	got := prepareScriptFailureError(err)
	require.Contains(t, got.Error(), "exit status 137")
	require.Contains(t, got.Error(), "SIGKILL")
}

func TestPrepareScriptFailurePreservesErrorChain(t *testing.T) {
	t.Run("canceled", func(t *testing.T) {
		got := prepareScriptFailureError(fmt.Errorf("stream aborted: %w", context.Canceled))
		require.ErrorIs(t, got, context.Canceled)
	})
	t.Run("deadline exceeded", func(t *testing.T) {
		got := prepareScriptFailureError(fmt.Errorf("stream timed out: %w", context.DeadlineExceeded))
		require.ErrorIs(t, got, context.DeadlineExceeded)
	})
	t.Run("sprite command exit status", func(t *testing.T) {
		got := prepareScriptFailureError(&spriteCommandExitError{status: 42})
		require.Contains(t, got.Error(), "exit status 42")
		var exitErr *spriteCommandExitError
		require.ErrorAs(t, got, &exitErr)
		require.Equal(t, 42, exitErr.status)
	})
}

func TestStripPrepareANSI(t *testing.T) {
	require.Equal(t, "Installing dependencies...", stripPrepareANSI("\x1b[36mInstalling dependencies...\x1b[0m"))
	require.Equal(t, "plain text", stripPrepareANSI("plain text"))
}
