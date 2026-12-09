package lifecycle

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/kandev/kandev/internal/agent/executor"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/stretchr/testify/require"
)

func TestDockerWorkspacePromotionStopsOnlyOwnedHelper(t *testing.T) {
	engine, client := newRetainedContainerEngine(t)
	var sibling, owned atomic.Bool
	sibling.Store(true)
	owned.Store(true)
	control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer control-token", r.Header.Get("Authorization"))
		switch {
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/instances/helper-B":
			owned.Store(false)
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/instances/helper-A":
			if !sibling.Load() {
				http.NotFound(w, r)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "helper-A", "port": 41001})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(control.Close)
	_, port := parseHTTPURL(t, control.URL)
	backend := NewDockerExecutor(config.DockerConfig{}, "", newTestDockerLogger())
	backend.docker = client
	backend.initialized = true
	backend.containerMgr = NewContainerManager(client, "", newTestDockerLogger())
	backend.endpoints = &remoteDockerRecoveryEndpoints{AgentCtlPort: uint16(port)}
	manager := newTestManager(t)
	manager.secretStore = newRuntimeSecretOwnerManager(t).secretStore
	manager.executorRegistry = NewExecutorRegistry(newTestLogger())
	manager.executorRegistry.Register(backend)
	execution := &AgentExecution{ID: "execution-B", SessionID: "session-B", TaskID: "task", RuntimeName: executor.NameDocker, ContainerID: "container-retained", metadata: map[string]interface{}{MetadataKeyRemoteDockerAgentctlInstanceID: "helper-B"}}
	_, err := manager.persistRuntimeSecrets(context.Background(), &ExecutorInstance{InstanceID: execution.ID, ContainerID: execution.ContainerID, AuthToken: "control-token"}, execution)
	require.NoError(t, err)
	require.NoError(t, manager.executionStore.Add(execution))
	require.NoError(t, manager.cleanupWorkspacePromotion(context.Background(), execution))
	require.False(t, owned.Load())
	require.True(t, sibling.Load())
	controlClient := agentctl.NewControlClient("127.0.0.1", port, newTestDockerLogger(), agentctl.WithControlAuthToken("control-token"))
	defer controlClient.Close()
	peer, err := controlClient.GetInstance(context.Background(), "helper-A")
	require.NoError(t, err)
	require.Equal(t, "helper-A", peer.ID)
	require.False(t, requestsContain(engine.snapshot(), "/stop"))
	require.False(t, requestsContain(engine.snapshot(), "/kill"))
	require.False(t, requestsContain(engine.snapshot(), "/containers/container-retained"))
	_, exists := manager.executionStore.Get(execution.ID)
	require.False(t, exists)
}
