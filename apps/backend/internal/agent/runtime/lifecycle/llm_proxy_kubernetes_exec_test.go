package lifecycle

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	brokerllm "github.com/kdlbs/kandev/apps/backend/internal/agent/llmproxy"
	agentctlproxy "github.com/kdlbs/kandev/apps/backend/internal/agentctl/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	tasksqlite "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
)

type directLLMProxyPeer struct {
	helper *agentctlproxy.Server
}

func (p directLLMProxyPeer) ProbeLLMProxyBinding(_ context.Context, owner llmproxy.Owner) (llmproxy.BindingStatus, error) {
	return p.helper.Probe(owner), nil
}

func (p directLLMProxyPeer) InstallLLMProxyBinding(_ context.Context, req llmproxy.InstallRequest) (llmproxy.BindingStatus, error) {
	return p.helper.Install(req)
}

func (p directLLMProxyPeer) RevokeLLMProxyBinding(_ context.Context, req llmproxy.RevokeRequest) (llmproxy.BindingStatus, error) {
	return p.helper.Revoke(req)
}

func TestLLMProxyModeA2TunnelOverKubernetesExecTransport(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, "%s %s", r.URL.Path, r.Header.Get("Authorization"))
	}))
	t.Cleanup(upstream.Close)

	helper := agentctlproxy.New(agentctlproxy.Config{Logger: logger.Default()})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = helper.Close(ctx)
	})
	env, err := helper.BeginProcess()
	require.NoError(t, err)
	nonce := env[agentctlproxy.EnvToken]

	launch := newExecTransportLaunchWithInstanceRoutes(t, func(mux *http.ServeMux) {
		mux.HandleFunc("/api/v1/llm-proxy/tunnel", helper.ServeTunnel)
	})
	createReq := validKubernetesCreateRequest()
	createReq.Metadata[MetadataKeyKubernetesTransport] = "exec"
	instance, err := launch.executor.CreateInstance(context.Background(), createReq)
	require.NoError(t, err)
	require.NotNil(t, instance.Client)
	t.Cleanup(func() { _ = launch.executor.closeKubernetesSession(instance.InstanceID) })

	owner := llmproxy.Owner{SessionID: "session-1", ExecutionID: "exec-1", HarnessGeneration: 3}
	broker, evidence := newKubernetesLLMProxyBroker(t, owner, upstream.URL)
	evidence.InstanceID = instance.InstanceID
	if _, err := broker.Install(context.Background(), evidence, directLLMProxyPeer{helper: helper}, brokerllm.InstallOptions{
		Mode:        llmproxy.ModeA2,
		Generation:  1,
		Routes:      []brokerllm.RouteSelection{{RouteID: "/openai"}},
		Credentials: []brokerllm.CredentialRef{{RouteID: "/openai", SecretID: "secret"}},
	}); err != nil {
		t.Fatalf("install binding: %v", err)
	}
	if err := broker.StartTunnel(context.Background(), evidence, instance.Client); err != nil {
		t.Fatalf("start tunnel over exec transport: %v", err)
	}
	t.Cleanup(func() { broker.StopTunnel(owner) })

	probeCtx, cancelProbe := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelProbe()
	probe, err := http.NewRequestWithContext(probeCtx, http.MethodGet, helper.Endpoint()+"/openai/ready", nil)
	require.NoError(t, err)
	probe.Header.Set("Authorization", "Bearer "+nonce)
	require.Eventually(t, func() bool {
		resp, err := http.DefaultClient.Do(probe.Clone(probeCtx))
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}, 2*time.Second, 10*time.Millisecond, "proxy tunnel did not become ready")

	req, err := http.NewRequest(http.MethodGet, helper.Endpoint()+"/openai/models", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+nonce)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "/models Bearer secret-/openai", string(body))

	foundBridge := false
	for _, bridge := range launch.execs.bridgeRequests() {
		if len(bridge.Command) > 0 && bridge.Command[len(bridge.Command)-1] == "41001" {
			foundBridge = true
			break
		}
	}
	require.True(t, foundBridge, "tunnel must traverse the Kubernetes exec bridge")
}

func newKubernetesLLMProxyBroker(
	t *testing.T,
	owner llmproxy.Owner,
	upstreamURL string,
) (*brokerllm.Broker, brokerllm.PeerEvidence) {
	t.Helper()
	ctx := context.Background()
	connection, err := db.OpenSQLite(filepath.Join(t.TempDir(), "broker.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })
	sqlDB := sqlx.NewDb(connection, "sqlite3")
	repo, err := tasksqlite.NewWithDB(sqlDB, sqlDB, logger.Default())
	require.NoError(t, err)
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "Workspace"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task-1", WorkspaceID: "ws-1", Title: "Task"}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:               owner.SessionID,
		TaskID:           "task-1",
		State:            models.TaskSessionStateRunning,
		AgentExecutionID: owner.ExecutionID,
		Metadata: map[string]interface{}{
			brokerllm.HarnessGenerationMetadataKey: owner.HarnessGeneration,
		},
	}))
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID:               owner.ExecutionID,
		TaskID:           "task-1",
		SessionID:        owner.SessionID,
		AgentExecutionID: owner.ExecutionID,
		Status:           models.ExecutorRunningStatusRunning,
	}))
	registry, err := brokerllm.NewRegistry([]brokerllm.RegistryEntry{{
		ID:                      "/openai",
		Provider:                llmproxy.ProviderOpenAI,
		UpstreamURL:             upstreamURL,
		AllowedAuthKinds:        []llmproxy.AuthKind{llmproxy.AuthBearer},
		DefaultAuthKind:         llmproxy.AuthBearer,
		AllowPrivateDestination: true,
	}}, nil)
	require.NoError(t, err)
	broker := brokerllm.NewBroker(brokerllm.BrokerConfig{
		Store:  repo,
		Routes: registry,
		Resolve: func(context.Context, brokerllm.ResolveRequest) (llmproxy.Credential, error) {
			return llmproxy.Credential{Value: "secret-/openai"}, nil
		},
		Logger: logger.Default(),
	})
	broker.SetTunnelConfig(brokerllm.TunnelConfig{TLSConfig: &tls.Config{InsecureSkipVerify: true}})
	return broker, brokerllm.PeerEvidence{Authenticated: true, InstanceID: "instance-1", Owner: owner, ActorSynthetic: true}
}
