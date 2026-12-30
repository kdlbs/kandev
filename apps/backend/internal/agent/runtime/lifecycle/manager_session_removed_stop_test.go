package lifecycle

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/executor"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
)

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.7
func TestStopAgentWithReasonAsksAgentToExitBeforeSessionRemoval(t *testing.T) {
	for name, status := range map[string]int{
		"agent exits":               http.StatusOK,
		"agentctl refuses the stop": http.StatusInternalServerError,
	} {
		t.Run(name, func(t *testing.T) {
			var stops atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/api/v1/stop" {
					http.NotFound(w, r)
					return
				}
				stops.Add(1)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"success":true}`))
			}))
			t.Cleanup(server.Close)
			parsed, err := url.Parse(server.URL)
			require.NoError(t, err)
			host, portText, err := net.SplitHostPort(parsed.Host)
			require.NoError(t, err)
			port, err := strconv.Atoi(portText)
			require.NoError(t, err)

			log := newTestRegistryLogger()
			registry := NewExecutorRegistry(log)
			registry.Register(&retryableStopBackend{MockExecutor: MockExecutor{name: executor.NameStandalone}})
			manager := NewManager(newTestRegistry(), &MockEventBus{}, registry, nil, nil, nil, ExecutorFallbackWarn, "", log)
			cleanupManagerStopCh(t, manager)
			require.NoError(t, manager.executionStore.Add(&AgentExecution{
				ID: "exec-removed", SessionID: "session-removed", RuntimeName: executor.NameStandalone,
				agentctl: agentctl.NewClient(host, port, log),
			}))

			require.NoError(t, manager.StopAgentWithReason(context.Background(), "exec-removed", StopReasonSessionRemoved, true))
			require.Equal(t, int32(1), stops.Load())
			_, exists := manager.executionStore.Get("exec-removed")
			require.False(t, exists)
		})
	}
}
