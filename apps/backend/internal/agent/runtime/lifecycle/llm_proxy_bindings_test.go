package lifecycle

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	brokerllm "github.com/kdlbs/kandev/apps/backend/internal/agent/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
	runtimeenv "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/environment"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type qualifiedCodexAgent struct {
	*agents.CodexACP
}

func (a *qualifiedCodexAgent) ProxyAdapter() *agents.AgentProxyAdapterSpec {
	spec := a.CodexACP.ProxyAdapter()
	spec.Qualified = true
	return spec
}

type qualifiedClaudeAgent struct {
	*agents.ClaudeACP
}

func (a *qualifiedClaudeAgent) ProxyAdapter() *agents.AgentProxyAdapterSpec {
	spec := a.ClaudeACP.ProxyAdapter()
	spec.Qualified = true
	return spec
}

func TestResolveConfiguredLLMProxyIntentRequiresQualification(t *testing.T) {
	t.Parallel()

	manager := &Manager{}
	req := &LaunchRequest{
		WorkspaceID: "ws-1",
		ExecutorProfileConfig: map[string]string{
			"auth_mode": "managed",
			remoteauth.LLMProxyBindingsConfigKey: `{"codex-app-server": {"mode": "a1_static", "credentials": [
				{"route_id": "/openai", "secret_id": "secret-1"}]}}`,
		},
		AgentAuthMode:         authmode.Managed,
		AgentAuthModeExplicit: true,
	}
	err := manager.resolveConfiguredLLMProxyIntent(req, agents.NewCodexAppServer(true))
	require.Error(t, err)
	require.Nil(t, req.LLMProxy)
	require.Contains(t, err.Error(), "qualified")
}

func TestResolveConfiguredLLMProxyIntent(t *testing.T) {
	t.Parallel()

	manager := &Manager{}
	req := &LaunchRequest{
		WorkspaceID: "ws-1",
		ExecutorProfileConfig: map[string]string{
			"auth_mode": "managed",
			remoteauth.LLMProxyBindingsConfigKey: `{"codex-acp": {"mode": "a1_static", "credentials": [
				{"route_id": "/openai", "secret_id": "secret-1"}]}}`,
		},
		AgentAuthMode:         authmode.Managed,
		AgentAuthModeExplicit: true,
	}
	require.NoError(t, manager.resolveConfiguredLLMProxyIntent(req, &qualifiedCodexAgent{CodexACP: agents.NewCodexACP()}))
	require.NotNil(t, req.LLMProxy)
	require.Equal(t, llmproxy.ModeA1Static, req.LLMProxy.Mode)
	require.Equal(t, llmproxy.AdapterCodexACP, req.LLMProxy.Adapter)
	require.Len(t, req.LLMProxy.Routes, 1)
	require.Equal(t, "secret-1", req.LLMProxy.Credentials[0].SecretID)
}

func TestResolveConfiguredLLMProxyIntentFailsClosed(t *testing.T) {
	t.Parallel()

	manager := &Manager{}
	baseConfig := func(raw string) map[string]string {
		return map[string]string{
			"auth_mode":                          "managed",
			remoteauth.LLMProxyBindingsConfigKey: raw,
		}
	}
	cases := []struct {
		name     string
		agent    agents.Agent
		config   map[string]string
		explicit bool
	}{
		{
			name:  "adapter route mismatch",
			agent: &qualifiedClaudeAgent{ClaudeACP: agents.NewClaudeACP()},
			config: baseConfig(`{"claude-acp": {"mode": "a1_static", "credentials": [
				{"route_id": "/openai", "secret_id": "s"}]}}`),
			explicit: true,
		},
		{
			name:  "missing explicit managed",
			agent: &qualifiedCodexAgent{CodexACP: agents.NewCodexACP()},
			config: baseConfig(`{"codex-acp": {"mode": "a1_static", "credentials": [
				{"route_id": "/openai", "secret_id": "s"}]}}`),
			explicit: false,
		},
		{
			name:  "workspace mismatch",
			agent: &qualifiedCodexAgent{CodexACP: agents.NewCodexACP()},
			config: baseConfig(`{"codex-acp": {"mode": "a2", "credentials": [
				{"route_id": "/openai", "auth_kind": "authorization_bearer", "handle_id": "h", "workspace_id": "ws-2"}]}}`),
			explicit: true,
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := &LaunchRequest{
				WorkspaceID:           "ws-1",
				ExecutorProfileConfig: tc.config,
				AgentAuthMode:         authmode.Managed,
				AgentAuthModeExplicit: tc.explicit,
			}
			require.Error(t, manager.resolveConfiguredLLMProxyIntent(req, tc.agent))
		})
	}
}

func TestResolveConfiguredLLMProxyIntentHandleForcesA2(t *testing.T) {
	t.Parallel()

	manager := &Manager{}
	req := &LaunchRequest{
		WorkspaceID: "ws-1",
		ExecutorProfileConfig: map[string]string{
			"auth_mode": "managed",
			remoteauth.LLMProxyBindingsConfigKey: `{"codex-acp": {"mode": "a2", "credentials": [
				{"route_id": "/openai", "auth_kind": "authorization_bearer", "handle_id": "handle-1", "workspace_id": "ws-1"}]}}`,
		},
		AgentAuthMode:         authmode.Managed,
		AgentAuthModeExplicit: true,
	}
	require.NoError(t, manager.resolveConfiguredLLMProxyIntent(req, &qualifiedCodexAgent{CodexACP: agents.NewCodexACP()}))
	require.Equal(t, llmproxy.ModeA2, req.LLMProxy.Mode)
	require.Equal(t, "handle-1", req.LLMProxy.Credentials[0].HandleID)
}

func TestValidateLLMProxyAdapterRuntime(t *testing.T) {
	t.Parallel()

	agent := agents.NewCodexACP()
	intent := &llmproxy.Intent{Adapter: llmproxy.AdapterCodexACP}
	evidence := func(version string) agents.AgentProxyRuntimeEvidence {
		return agents.AgentProxyRuntimeEvidence{Package: "@agentclientprotocol/codex-acp", Version: version}
	}
	require.NoError(t, validateLLMProxyAdapterRuntime(intent, agent, evidence("2.12.1")))
	require.NoError(t, validateLLMProxyAdapterRuntime(intent, agent, evidence("2.13.0")))
	require.Error(t, validateLLMProxyAdapterRuntime(intent, agent, evidence("2.11.9")))
	require.Error(t, validateLLMProxyAdapterRuntime(intent, agent, evidence("")))
	require.Error(t, validateLLMProxyAdapterRuntime(intent, agent, evidence("not-semver")))
	require.Error(t, validateLLMProxyAdapterRuntime(intent, agent,
		agents.AgentProxyRuntimeEvidence{Package: "@openai/codex", Version: "0.172.0"}))
	require.Error(t, validateLLMProxyAdapterRuntime(
		&llmproxy.Intent{Adapter: llmproxy.AdapterClaude}, agent, evidence("2.12.1")))
}

func TestValidateLLMProxyAdapterRuntimeUsesSelectedOpenCodeFamily(t *testing.T) {
	t.Parallel()

	agent := agents.NewOpenCodeACP()
	intent := &llmproxy.Intent{Adapter: llmproxy.AdapterOpenCode}
	v1 := agents.AgentProxyRuntimeEvidence{Package: "opencode-ai", Version: "1.19.6", Family: "v1"}
	v2 := agents.AgentProxyRuntimeEvidence{Package: "@opencode/cli", Version: "2.4.2", Family: "v2"}
	require.NoError(t, validateLLMProxyAdapterRuntime(intent, agent, v1))
	require.NoError(t, validateLLMProxyAdapterRuntime(intent, agent, v2))
	// Cross-family evidence cannot satisfy the selected family.
	require.Error(t, validateLLMProxyAdapterRuntime(intent, agent,
		agents.AgentProxyRuntimeEvidence{Package: "opencode-ai", Version: "1.19.6", Family: "v2"}))
	require.Error(t, validateLLMProxyAdapterRuntime(intent, agent,
		agents.AgentProxyRuntimeEvidence{Package: "@opencode/cli", Version: "2.4.2", Family: "v1"}))
	require.Error(t, validateLLMProxyAdapterRuntime(intent, agent,
		agents.AgentProxyRuntimeEvidence{Package: "opencode-ai", Version: "1.19.6"}))
	require.Error(t, validateLLMProxyAdapterRuntime(intent, agent,
		agents.AgentProxyRuntimeEvidence{Package: "opencode-ai", Version: "1.18.0", Family: "v1"}))
}

func TestValidateLLMProxyAdapterRuntimeKeepsOMPGated(t *testing.T) {
	t.Parallel()

	agent := agents.NewOmpACP()
	intent := &llmproxy.Intent{Adapter: llmproxy.AdapterOMP}
	require.Error(t, validateLLMProxyAdapterRuntime(intent, agent,
		agents.AgentProxyRuntimeEvidence{Version: "19.4.7", Native: true}))
}

func TestRestoreAcceptedLLMProxyIntentFromExecution(t *testing.T) {
	t.Parallel()

	store := NewExecutionStore()
	execution := &AgentExecution{
		ID: "exec-1", SessionID: "session-1",
		LLMProxy: &llmproxy.Intent{
			Mode:    llmproxy.ModeA2,
			Adapter: llmproxy.AdapterCodexACP,
			Routes:  []llmproxy.Route{{ID: "/openai", Provider: llmproxy.ProviderOpenAI}},
			Credentials: []llmproxy.CredentialRef{
				{RouteID: "/openai", HandleID: "handle-1", WorkspaceID: "ws-1"},
			},
		},
	}
	require.NoError(t, store.Add(execution))
	manager := &Manager{executionStore: store}
	req := &LaunchRequest{SessionID: "session-1", DeliveryHarnessGeneration: 2}
	require.NoError(t, manager.restoreAcceptedLLMProxyIntent(context.Background(), req))
	require.NotNil(t, req.LLMProxy)
	require.Equal(t, llmproxy.ModeA2, req.LLMProxy.Mode)
	require.Equal(t, "handle-1", req.LLMProxy.Credentials[0].HandleID)
	require.NotSame(t, execution.LLMProxy, req.LLMProxy)
}

func TestAdoptPromotionLLMProxyIntentDoesNotErasePreparedProxy(t *testing.T) {
	t.Parallel()

	manager := &Manager{}
	prepared := &llmproxy.Intent{
		Mode:    llmproxy.ModeA2,
		Adapter: llmproxy.AdapterCodexACP,
		Routes:  []llmproxy.Route{{ID: "/openai", Provider: llmproxy.ProviderOpenAI}},
		Credentials: []llmproxy.CredentialRef{
			{RouteID: "/openai", HandleID: "handle-1", WorkspaceID: "ws-1"},
		},
	}
	execution := &AgentExecution{ID: "exec-1", SessionID: "session-1", LLMProxy: prepared}
	req := &LaunchRequest{
		SessionID: "session-1", DeliveryHarnessGeneration: 3,
		ExecutorProfileConfig: map[string]string{"auth_mode": "managed"},
	}
	require.NoError(t, manager.adoptPromotionLLMProxyIntent(context.Background(), req, execution))
	require.NotNil(t, req.LLMProxy)
	require.Equal(t, llmproxy.ModeA2, req.LLMProxy.Mode)
	require.Equal(t, "handle-1", execution.LLMProxy.Credentials[0].HandleID)
	require.Equal(t, uint64(3), execution.LLMProxy.Owner.HarnessGeneration)
}

type sessionRecordReader struct {
	session *models.TaskSession
}

func (r sessionRecordReader) GetTask(context.Context, string) (*models.Task, error) { return nil, nil }
func (r sessionRecordReader) GetTaskSession(context.Context, string) (*models.TaskSession, error) {
	return r.session, nil
}
func (r sessionRecordReader) HasActiveTaskResourceCleanupJob(context.Context, string) (bool, error) {
	return false, nil
}
func (r sessionRecordReader) GetTaskEnvironment(context.Context, string) (*models.TaskEnvironment, error) {
	return nil, nil
}
func (r sessionRecordReader) GetExecutorProfile(context.Context, string) (*models.ExecutorProfile, error) {
	return nil, nil
}

func TestRestoreAcceptedLLMProxyIntentFromSessionRecord(t *testing.T) {
	t.Parallel()

	owner := llmproxy.Owner{SessionID: "session-1", ExecutionID: "old-exec", HarnessGeneration: 3}
	manager := &Manager{executorProfileReader: sessionRecordReader{session: &models.TaskSession{
		ID: "session-1",
		Metadata: map[string]interface{}{
			brokerllm.MetadataKey: brokerllm.Record{
				Owner:      owner,
				Mode:       llmproxy.ModeA2,
				Adapter:    llmproxy.AdapterCodexACP,
				Generation: 1,
				Installed:  true,
				Routes: []llmproxy.RouteStatus{
					{ID: "/openai", Provider: llmproxy.ProviderOpenAI, AuthKind: llmproxy.AuthBearer},
				},
				CredentialRefs: []llmproxy.CredentialRef{
					{RouteID: "/openai", HandleID: "handle-1", WorkspaceID: "ws-1"},
				},
			},
		},
	}}}
	req := &LaunchRequest{SessionID: "session-1", DeliveryHarnessGeneration: 4}
	require.NoError(t, manager.restoreAcceptedLLMProxyIntent(context.Background(), req))
	require.NotNil(t, req.LLMProxy)
	require.Equal(t, llmproxy.ModeA2, req.LLMProxy.Mode)
	require.Equal(t, llmproxy.AdapterCodexACP, req.LLMProxy.Adapter)
	require.Equal(t, "handle-1", req.LLMProxy.Credentials[0].HandleID)
}

func TestConfiguredProxyIntentBindsOwnerBeforeEnvironment(t *testing.T) {
	t.Parallel()

	manager := &Manager{logger: newTestLogger()}
	agent := &qualifiedCodexAgent{CodexACP: agents.NewCodexACP()}
	req := &LaunchRequest{
		SessionID:                 "session-1",
		WorkspaceID:               "ws-1",
		DeliveryHarnessGeneration: 5,
		ExecutorType:              "local_docker",
		ExecutorProfileConfig: map[string]string{
			"auth_mode":                          "managed",
			remoteauth.LLMProxyBindingsConfigKey: `{"codex-acp":{"mode":"a1_static","credentials":[{"route_id":"/openai","secret_id":"secret-1"}]}}`,
		},
		AgentAuthMode:         authmode.Managed,
		AgentAuthModeExplicit: true,
		Env: map[string]string{
			"OPENAI_API_KEY":  "legacy-canary",
			"OPENAI_BASE_URL": "https://legacy.example",
			"KEEP_ME":         "yes",
		},
	}
	require.NoError(t, manager.resolveConfiguredLLMProxyIntent(req, agent))
	require.NoError(t, manager.resolveLLMProxyIntent(req, "exec-1"))
	require.Equal(t, "exec-1", req.LLMProxy.Owner.ExecutionID)
	require.Equal(t, uint64(5), req.LLMProxy.Owner.HarnessGeneration)
	env, err := manager.buildEnvForExecution(context.Background(), "exec-1", req, agent, nil)
	require.NoError(t, err)
	require.NotContains(t, env, "OPENAI_API_KEY")
	require.NotContains(t, env, "OPENAI_BASE_URL")
	require.Equal(t, "yes", env["KEEP_ME"])
}

func TestFilterProxyProviderDefinitionsDropsRepositoryProviderKeys(t *testing.T) {
	t.Parallel()

	filtered := filterProxyProviderDefinitions([]runtimeenv.Definition{
		{Key: "OPENAI_API_KEY", Origin: runtimeenv.RepositoryOrigin("repo")},
		{Key: "CODEX_API_KEY", Origin: runtimeenv.OriginAgentProfile},
		{Key: "KEEP_ME", Origin: runtimeenv.OriginAgentProfile},
	}, []string{"OPENAI_API_KEY", "CODEX_API_KEY"})
	require.Equal(t, []runtimeenv.Definition{{Key: "KEEP_ME", Origin: runtimeenv.OriginAgentProfile}}, filtered)
}

func TestRestoreAcceptedLLMProxyIntentFromStoppedRecord(t *testing.T) {
	t.Parallel()

	owner := llmproxy.Owner{SessionID: "session-1", ExecutionID: "old-exec", HarnessGeneration: 3}
	manager := &Manager{executorProfileReader: sessionRecordReader{session: &models.TaskSession{
		ID: "session-1",
		Metadata: map[string]interface{}{
			brokerllm.MetadataKey: brokerllm.Record{
				Owner:          owner,
				Mode:           llmproxy.ModeA2,
				Adapter:        llmproxy.AdapterCodexACP,
				Generation:     4,
				RevokedThrough: 4,
				Installed:      false,
				Routes: []llmproxy.RouteStatus{
					{ID: "/openai", Provider: llmproxy.ProviderOpenAI, AuthKind: llmproxy.AuthBearer},
				},
				CredentialRefs: []llmproxy.CredentialRef{
					{RouteID: "/openai", SecretID: "secret-1"},
				},
			},
		},
	}}}
	req := &LaunchRequest{SessionID: "session-1", DeliveryHarnessGeneration: 5}
	require.NoError(t, manager.restoreAcceptedLLMProxyIntent(context.Background(), req))
	require.NotNil(t, req.LLMProxy)
	require.Equal(t, llmproxy.ModeA2, req.LLMProxy.Mode)
	require.Equal(t, "secret-1", req.LLMProxy.Credentials[0].SecretID)
}

func TestResolveConfiguredLLMProxyIntentForQualifiedAgents(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		agent   agents.Agent
		routeID string
		adapter llmproxy.AdapterID
	}{
		{"codex", agents.NewCodexACP(), "/openai", llmproxy.AdapterCodexACP},
		{"claude", agents.NewClaudeACP(), "/anthropic", llmproxy.AdapterClaude},
		{"opencode", agents.NewOpenCodeACP(), "/opencode/openai", llmproxy.AdapterOpenCode},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			manager := &Manager{}
			req := &LaunchRequest{
				WorkspaceID: "ws-1",
				ExecutorProfileConfig: map[string]string{
					"auth_mode": "managed",
					remoteauth.LLMProxyBindingsConfigKey: `{"` + tc.agent.ID() + `": {"mode": "a1_static", "credentials": [
						{"route_id": "` + tc.routeID + `", "secret_id": "secret-1"}]}}`,
				},
				AgentAuthMode:         authmode.Managed,
				AgentAuthModeExplicit: true,
			}
			require.NoError(t, manager.resolveConfiguredLLMProxyIntent(req, tc.agent))
			require.NotNil(t, req.LLMProxy)
			require.Equal(t, tc.adapter, req.LLMProxy.Adapter)
			require.Len(t, req.LLMProxy.Routes, 1)
			require.Equal(t, tc.routeID, req.LLMProxy.Routes[0].ID)
		})
	}
}
