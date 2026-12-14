package lifecycle

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/common/config"
)

type attemptHelperControl struct {
	mu          sync.Mutex
	requests    []string
	deletes     []string
	deleteAuths []string
	adopt       bool
	agentStatus string
	port        int
}

func (c *attemptHelperControl) record(method, path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requests = append(c.requests, method+" "+path)
}

func (c *attemptHelperControl) serveHTTP(w http.ResponseWriter, r *http.Request) {
	c.record(r.Method, r.URL.Path)
	switch {
	case r.URL.Path == "/health":
		w.WriteHeader(http.StatusOK)
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/status":
		status := c.agentStatus
		if status == "" {
			status = "running"
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"agent_status": status})
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/instances":
		_ = json.NewEncoder(w).Encode(map[string]any{"instances": []any{}})
	case r.Method == http.MethodPost && r.URL.Path == "/api/v1/instances":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "created-helper", "port": c.port, "scoped_mcp_routes": false,
		})
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v1/instances/"):
		id := strings.TrimPrefix(r.URL.Path, "/api/v1/instances/")
		if c.adopt && id == "requested-exec" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "adopted-helper", "port": c.port, "status": "running",
				"session_id": "session-1", "task_id": "task-1", "listener_active": true,
			})
			return
		}
		http.NotFound(w, r)
	case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/v1/instances/"):
		c.mu.Lock()
		c.deletes = append(c.deletes, strings.TrimPrefix(r.URL.Path, "/api/v1/instances/"))
		c.deleteAuths = append(c.deleteAuths, r.Header.Get("Authorization"))
		c.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

func (c *attemptHelperControl) deletedIDs() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.deletes...)
}

func (c *attemptHelperControl) deletedAuthHeaders() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.deleteAuths...)
}

type fixedControlEndpoints struct{ port int }

func (e fixedControlEndpoints) Resolve(context.Context, string, int, string) (string, int, error) {
	return "127.0.0.1", e.port, nil
}

func (fixedControlEndpoints) Close() error { return nil }

// @covers AC-EXECUTORS-LOCAL-DOCKER-001.2
func TestDockerReconnectHelperOwnershipControlsRollbackCleanup(t *testing.T) {
	for _, tc := range []struct {
		name       string
		adopt      bool
		registered bool
		wantID     string
		wantDelet  []string
	}{
		{name: "pre-registration created a new helper", wantID: "created-helper", wantDelet: []string{"created-helper"}},
		{name: "pre-registration adopted an existing helper", adopt: true, wantID: ""},
		{name: "registered rollback created a new helper", registered: true, wantID: "created-helper", wantDelet: []string{"created-helper"}},
		{name: "registered rollback adopted an existing helper", adopt: true, registered: true, wantID: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine, dockerClient := newRetainedContainerEngine(t)
			control := &attemptHelperControl{adopt: tc.adopt, agentStatus: "running"}
			if tc.adopt {
				// An adopted helper is not ours even when its agent process is
				// not running; reusingProcess=false alone must never authorize
				// deletion.
				control.agentStatus = "stopped"
			}
			server := httptest.NewServer(http.HandlerFunc(control.serveHTTP))
			t.Cleanup(server.Close)
			control.port = server.Listener.Addr().(*net.TCPAddr).Port

			exec := NewDockerExecutor(config.DockerConfig{}, "", newTestDockerLogger())
			exec.docker = dockerClient
			exec.containerMgr = NewContainerManager(dockerClient, "", newTestDockerLogger())
			exec.initialized = true
			exec.endpoints = fixedControlEndpoints{port: control.port}

			instance, err := exec.CreateInstance(context.Background(), &ExecutorCreateRequest{
				InstanceID: "requested-exec",
				TaskID:     "task-1",
				SessionID:  "session-1",
				Metadata:   map[string]interface{}{MetadataKeyContainerID: "container-retained"},
				AuthToken:  "control-token",
			})
			require.NoError(t, err)
			require.Equal(t, executor.NameDocker, instance.RuntimeName)
			require.Equal(t, tc.wantID, instance.CreatedAgentctlInstanceID)
			require.Equal(t, "control-token", instance.ControlAuthToken)
			if tc.adopt {
				require.Equal(t, false, instance.Metadata[MetadataKeyReuseExistingProcess],
					"an adopted stopped helper must report reusingProcess=false")
			}

			mgr := newDockerLaunchRollbackManager(t, exec)
			if tc.registered {
				execution := &AgentExecution{
					ID: "execution", TaskID: "task-1", SessionID: "session-1",
					RuntimeName:                      executor.NameDocker,
					ContainerID:                      "container-retained",
					attachedExistingCompute:          true,
					attemptCreatedAgentctlInstanceID: instance.CreatedAgentctlInstanceID,
					agentctlControlToken:             instance.ControlAuthToken,
				}
				require.NoError(t, mgr.stopRegisteredLaunchRuntime(exec, instance, execution))
			} else {
				require.NoError(t, mgr.stopLaunchRuntimeOnRollback(context.Background(), exec, instance, nil))
			}

			require.Equal(t, tc.wantDelet, control.deletedIDs())
			if len(tc.wantDelet) > 0 {
				require.Equal(t, []string{"Bearer control-token"}, control.deletedAuthHeaders(),
					"cleanup must use the authenticated control credential")
			}
			requests := engine.snapshot()
			require.False(t, containsDockerRequest(requests, http.MethodPost, "/kill"),
				"rollback must not kill the shared container: %v", requests)
			require.False(t, containsDockerRequest(requests, http.MethodPost, "/stop"),
				"rollback must not stop the shared container: %v", requests)
			require.False(t, containsDockerRequest(requests, http.MethodDelete, "/containers/container-retained"),
				"rollback must not remove the shared container: %v", requests)
		})
	}
}
