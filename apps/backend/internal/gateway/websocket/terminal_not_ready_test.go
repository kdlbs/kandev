package websocket

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	gorillaws "github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/stretchr/testify/require"
)

func TestNotReadyTerminalClosesWithReason(t *testing.T) {
	const envID, terminalID = "env-starting", "shell-1"
	tests := []struct {
		name         string
		workspaceErr error
		execution    *lifecycle.AgentExecution
		wantClose    bool
	}{
		{name: "execution has no workspace path", wantClose: true, execution: &lifecycle.AgentExecution{
			ID: "exec-1", TaskID: "task-1", SessionID: "session-1", TaskEnvironmentID: envID,
		}},
		{name: "workspace lookup is not ready", wantClose: true,
			workspaceErr: fmt.Errorf("lookup: %w", lifecycle.ErrSessionWorkspaceNotReady)},
		{name: "archived workspace wrapped as not ready",
			workspaceErr: fmt.Errorf("%w: %w", lifecycle.ErrSessionWorkspaceNotReady, lifecycle.ErrTaskWorkspaceArchived)},
		{name: "admission storage failure wrapped as not ready",
			workspaceErr: fmt.Errorf("%w: %w: %w", lifecycle.ErrSessionWorkspaceNotReady, lifecycle.ErrWorkspaceAdmissionStorage, errors.New("database unavailable"))},
		{name: "storage failure", workspaceErr: errors.New("database unavailable")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log := testTerminalLogger(t)
			runner := process.NewInteractiveRunner(nil, log, 1024)
			standalone := lifecycle.NewStandaloneExecutor(nil, "", 0, log)
			standalone.SetInteractiveRunner(runner)
			registry := lifecycle.NewExecutorRegistry(log)
			registry.Register(standalone)
			manager := lifecycle.NewManager(nil, bus.NewMemoryEventBus(log), registry, nil, nil, nil, lifecycle.ExecutorFallbackDeny, t.TempDir(), log)
			manager.SetWorkspaceInfoProvider(unavailableTerminalWorkspace{err: tt.workspaceErr})
			if tt.execution != nil {
				require.NoError(t, manager.ExecutionStoreForTesting().Add(tt.execution))
			}
			router := gin.New()
			router.GET("/terminal/*target", NewTerminalHandler(manager, nil, nil, log).HandleTerminalWS)
			server := httptest.NewServer(router)
			t.Cleanup(server.Close)
			path := "/terminal/environment/" + envID + "?terminalId=" + terminalID
			wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + path

			plain, err := http.Get(server.URL + path)
			require.NoError(t, err)
			require.NoError(t, plain.Body.Close())
			require.Equal(t, http.StatusServiceUnavailable, plain.StatusCode)

			conn, response, err := gorillaws.DefaultDialer.Dial(wsURL, nil)
			if !tt.wantClose {
				require.Error(t, err)
				require.Equal(t, http.StatusServiceUnavailable, response.StatusCode)
				require.NoError(t, response.Body.Close())
				return
			}
			require.NoError(t, err, "a starting workspace must send a readable close")
			t.Cleanup(func() { _ = conn.Close() })
			require.NoError(t, conn.SetReadDeadline(time.Now().Add(time.Second)))
			_, _, err = conn.ReadMessage()
			var closed *gorillaws.CloseError
			require.ErrorAs(t, err, &closed)
			require.Equal(t, gorillaws.CloseTryAgainLater, closed.Code)
			require.Equal(t, "workspace_not_ready", closed.Text)
			require.False(t, runner.IsUserShellAlive(envID, terminalID))

			_, foreign, err := gorillaws.DefaultDialer.Dial(wsURL, http.Header{"Origin": {"https://foreign.example"}})
			require.Error(t, err)
			require.Equal(t, http.StatusForbidden, foreign.StatusCode)
			require.NoError(t, foreign.Body.Close())
		})
	}
}
