package lifecycle

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"
)

func TestSpritesUploadAgentctlFilesystemPutAndExecutableCheck(t *testing.T) {
	successfulExec := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).
			Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.WriteJSON(map[string]any{"type": "exit", "exit_code": 0})
	})
	writeAgentctlFixture := func(t *testing.T) *AgentctlResolver {
		t.Helper()
		bundleDir := t.TempDir()
		platform := SSHRemotePlatform{GOOS: sshRemoteGOOSLinux, GOARCH: sshRemoteGOARCHAMD64}
		binaryPath := filepath.Join(bundleDir, "bin", agentctlBinaryName(platform))
		require.NoError(t, os.MkdirAll(filepath.Dir(binaryPath), 0o755))
		require.NoError(t, os.WriteFile(binaryPath, []byte("agentctl fixture binary"), 0o755))
		return NewAgentctlResolverWithOptions(newTestLogger(), AgentctlResolverOptions{BundleDir: bundleDir})
	}

	t.Run("terminal upload failure prevents executable check", func(t *testing.T) {
		api := newSpritesAPIServer(t)
		api.mu.Lock()
		api.fileStatus = http.StatusBadRequest
		api.fileError = "permission denied"
		api.execHandler = successfulExec
		api.mu.Unlock()

		executor := newTestSpritesExecutor(nil)
		executor.spriteAPIBaseURL = api.server.URL
		executor.agentctlResolver = writeAgentctlFixture(t)
		client := sprites.New("test-token", sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := executor.uploadAgentctl(ctx, ctx, client.Sprite("kandev-abc"), spriteBackendV1, "test-token", nil)
		require.ErrorContains(t, err, "failed to upload agentctl")
		require.ErrorContains(t, err, "HTTP 400")

		api.mu.Lock()
		defer api.mu.Unlock()
		require.Len(t, api.fileWrites, 1)
		require.Contains(t, api.fileWrites[0].path, "/usr/local/bin/.kandev-upload-")
		require.Equal(t, "0600", api.fileWrites[0].mode)
		require.Equal(t, []byte("agentctl fixture binary"), decompressSpriteTestPayload(t, api.fileWrites[0].content))
		require.Equal(t, []string{"write", "exec"}, api.operations)
		require.Len(t, api.execCommands, 1, "failed temporary upload must only run cleanup")
		require.NotContains(t, api.execCommands[0], "test")
	})

	t.Run("successful upload checks the installed executable", func(t *testing.T) {
		api := newSpritesAPIServer(t)
		api.mu.Lock()
		api.fileStatus = http.StatusCreated
		api.execHandler = successfulExec
		api.mu.Unlock()

		executor := newTestSpritesExecutor(nil)
		executor.spriteAPIBaseURL = api.server.URL
		executor.agentctlResolver = writeAgentctlFixture(t)
		client := sprites.New("test-token", sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		require.NoError(t, executor.uploadAgentctl(ctx, ctx, client.Sprite("kandev-abc"), spriteBackendV1, "test-token", nil))

		api.mu.Lock()
		defer api.mu.Unlock()
		require.Len(t, api.fileWrites, 1)
		require.Contains(t, api.fileWrites[0].path, "/usr/local/bin/.kandev-upload-")
		require.Equal(t, "0600", api.fileWrites[0].mode)
		require.Equal(t, []byte("agentctl fixture binary"), decompressSpriteTestPayload(t, api.fileWrites[0].content))
		require.Equal(t, []string{"write", "exec", "exec"}, api.operations)
		require.Len(t, api.execCommands, 2)
		require.Equal(t, []string{"test", "-x", "/usr/local/bin/agentctl"}, api.execCommands[1])
	})
}

func decompressSpriteTestPayload(t *testing.T, payload []byte) []byte {
	t.Helper()
	reader, err := gzip.NewReader(bytes.NewReader(payload))
	require.NoError(t, err)
	data, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.NoError(t, reader.Close())
	return data
}
