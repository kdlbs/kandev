package lifecycle

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/common/config"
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

func TestRemoteDockerWorkspacePromotionStopsOnlyOwnedHelper(t *testing.T) {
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
	backend := NewRemoteDockerExecutor(newTestDockerLogger())
	backend.sessions["execution-B"] = &remoteDockerSession{
		dockerClient: client,
		containerMgr: NewContainerManager(client, "", newTestDockerLogger()),
		endpoints:    &remoteDockerRecoveryEndpoints{AgentCtlPort: uint16(port)},
	}
	manager := newTestManager(t)
	manager.secretStore = newRuntimeSecretOwnerManager(t).secretStore
	manager.executorRegistry = NewExecutorRegistry(newTestLogger())
	manager.executorRegistry.Register(backend)
	execution := &AgentExecution{
		ID: "execution-B", SessionID: "session-B", TaskID: "task", RuntimeName: executor.NameRemoteDocker,
		ContainerID: "container-retained",
		metadata:    map[string]interface{}{MetadataKeyRemoteDockerAgentctlInstanceID: "helper-B"},
	}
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

func TestRemoteDockerWorkspacePromotionReconnectsWithoutStoppingContainer(t *testing.T) {
	engine, _ := newRetainedContainerEngine(t)
	var owned atomic.Bool
	owned.Store(true)
	control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer control-token", r.Header.Get("Authorization"))
		if r.Method == http.MethodDelete && r.URL.Path == "/api/v1/instances/helper-B" {
			owned.Store(false)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(control.Close)
	_, port := parseHTTPURL(t, control.URL)
	backend := NewRemoteDockerExecutor(newTestDockerLogger())
	backend.targets["execution-B"] = map[string]interface{}{MetadataKeySSHHost: "remote.example.test"}
	connected := false
	backend.connect = func(_ context.Context, req *ExecutorCreateRequest) (*remoteDockerSession, error) {
		connected = true
		require.Equal(t, "container-retained", getMetadataString(req.Metadata, MetadataKeyContainerID))
		return &remoteDockerSession{endpoints: remoteDockerRecoveryEndpoints{AgentCtlPort: uint16(port)}}, nil
	}
	err := backend.StopInstance(context.Background(), &ExecutorInstance{
		InstanceID: "execution-B", ContainerID: "container-retained", AuthToken: "control-token",
		StopReason: stopReasonWorkspacePromotion,
		Metadata:   map[string]interface{}{MetadataKeyRemoteDockerAgentctlInstanceID: "helper-B"},
	}, false)
	require.NoError(t, err)
	require.True(t, connected, "a lost session should reconnect to its recorded remote target")
	require.False(t, owned.Load())
	require.False(t, requestsContain(engine.snapshot(), "/stop"))
	require.False(t, requestsContain(engine.snapshot(), "/kill"))
}
