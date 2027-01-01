package lifecycle

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/executor"
	brokerllm "github.com/kandev/kandev/internal/agent/llmproxy"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	agentctlproxy "github.com/kandev/kandev/internal/agentctl/llmproxy"
	"github.com/kandev/kandev/internal/agentctl/types/llmproxy"
)

func TestDockerReplacementRevokesProxyBinding(t *testing.T) {
	for _, runtime := range []executor.Name{executor.NameDocker, executor.NameRemoteDocker} {
		t.Run(string(runtime), func(t *testing.T) {
			mgr, execution, helper, _, _ := newDockerRecoveryProxy(t, runtime, llmproxy.ModeA1Static)
			backend := &stopTrackingExecutor{MockExecutor: MockExecutor{name: runtime}}
			mgr.executorRegistry.Register(backend)
			require.NoError(t, mgr.StopAgentWithReason(t.Context(), execution.ID, StopReasonDynamicRouteFallback, true))
			require.Equal(t, []bool{false}, backend.forces)
			require.False(t, helper.Probe(execution.LLMProxy.Owner).Installed)
		})
	}
}

func TestRemoteDockerProxyRedialsPublishedClient(t *testing.T) {
	mgr, execution, helper, env, disconnect := newDockerRecoveryProxy(t, executor.NameRemoteDocker, llmproxy.ModeA2)
	require.NoError(t, mgr.provisionLLMProxyOnClient(t.Context(), execution, execution.LLMProxy, execution.agentctl))
	status := func() int {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, helper.Endpoint()+"/openai/models", nil)
		if err != nil {
			return 0
		}
		req.Header.Set("Authorization", "Bearer "+env[agentctlproxy.EnvToken])
		resp, err := (&http.Client{Timeout: time.Second}).Do(req)
		if err != nil {
			return 0
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	require.Eventually(t, func() bool { return status() == http.StatusOK }, 2*time.Second, 25*time.Millisecond)
	close(disconnect)
	execution.agentctl.Close()
	require.Eventually(t, func() bool { return status() == http.StatusServiceUnavailable }, 2*time.Second, 25*time.Millisecond)
	client := newDockerRecoveryProxyClient(t, helper, nil)
	refresh := &RemoteInstanceRefresh{Instance: &ExecutorInstance{Client: client}, Commit: func(publish func()) error { publish(); return nil }}
	committed, err := mgr.commitTrackedRemoteRefresh(t.Context(), execution, refresh, "", nil)
	require.NoError(t, err)
	require.True(t, committed)
	require.Eventually(t, func() bool { return status() == http.StatusOK }, 6*time.Second, 25*time.Millisecond,
		"inference tunnel never used the published Remote Docker client")
}

func newDockerRecoveryProxy(t *testing.T, runtime executor.Name, mode llmproxy.Mode) (*Manager, *AgentExecution, *agentctlproxy.Server, map[string]string, chan struct{}) {
	t.Helper()
	log := newTestRegistryLogger()
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	t.Cleanup(upstream.Close)
	owner := llmproxy.Owner{SessionID: "session-1", ExecutionID: "exec-1", HarnessGeneration: 3}
	broker, evidence := newKubernetesLLMProxyBroker(t, owner, upstream.URL)
	t.Cleanup(func() { broker.StopTunnel(owner) })
	helper := agentctlproxy.New(agentctlproxy.Config{Logger: log})
	t.Cleanup(func() { _ = helper.Close(context.Background()) })
	env, err := helper.BeginProcess()
	require.NoError(t, err)
	mgr := NewManager(newTestRegistry(), &MockEventBus{}, NewExecutorRegistry(log), nil, nil, nil, ExecutorFallbackWarn, "", log)
	cleanupManagerStopCh(t, mgr)
	mgr.SetLLMProxyBroker(broker)
	disconnect := make(chan struct{})
	execution := &AgentExecution{ID: owner.ExecutionID, TaskID: "task-1", SessionID: owner.SessionID, RuntimeName: runtime, agentctl: newDockerRecoveryProxyClient(t, helper, disconnect), LLMProxy: &llmproxy.Intent{Owner: owner, Mode: mode, Routes: []llmproxy.Route{{ID: "/openai"}}, Credentials: []llmproxy.CredentialRef{{RouteID: "/openai", SecretID: "secret"}}}}
	require.NoError(t, mgr.executionStore.Add(execution))
	if mode != llmproxy.ModeA2 {
		_, err := broker.Install(t.Context(), evidence, directLLMProxyPeer{helper: helper}, brokerllm.InstallOptions{Mode: mode, Routes: []brokerllm.RouteSelection{{RouteID: "/openai"}}, Credentials: execution.LLMProxy.Credentials})
		require.NoError(t, err)
	}
	return mgr, execution, helper, env, disconnect
}

func newDockerRecoveryProxyClient(t *testing.T, helper *agentctlproxy.Server, disconnect <-chan struct{}) *agentctl.Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/llm-proxy/tunnel", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-disconnect:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		default:
		}
		helper.ServeTunnelWithInvalidation(w, r, disconnect)
	})
	mux.HandleFunc("GET /api/v1/llm-proxy/binding", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(llmproxy.BindingStatus{})
	})
	mux.HandleFunc("PUT /api/v1/llm-proxy/binding", func(w http.ResponseWriter, r *http.Request) {
		var req llmproxy.InstallRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		status, err := helper.Install(req)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		_ = json.NewEncoder(w).Encode(status)
	})
	mux.HandleFunc("/api/v1/llm-proxy/revoke", func(w http.ResponseWriter, r *http.Request) {
		var req llmproxy.RevokeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		status, err := helper.Revoke(req)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		_ = json.NewEncoder(w).Encode(status)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"success":true}`)) })
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	host, port := parseHTTPURL(t, server.URL)
	client := agentctl.NewClient(host, port, newTestRegistryLogger(), agentctl.WithExecutionID("instance-1"))
	t.Cleanup(client.Close)
	return client
}
