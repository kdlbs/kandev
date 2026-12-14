package lifecycle

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"sync/atomic"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceProfileProviderSlotURLPolicy(t *testing.T) {
	manager, _, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicyOrg)
	lookups := 0
	manager.SetWorkspaceProfileSlotResolver(func(context.Context, string, string) (string, error) { lookups++; return id, nil })
	profile := &AgentProfileInfo{ProviderKind: settingsmodels.ProviderKindOpenAICompatible, ProviderBaseURL: "http://remote.invalid/v1", ProviderAPIKeyWorkspaceSlotID: "provider-slot"}
	ctx = manager.secretContext(ctx, "search", secrets.WorkspaceSecretUse{TaskID: "provider-task"})
	_, _, _, err := manager.resolveProviderGatewayAuth(ctx, profile, agents.NewCodexACP(), agentruntime.RuntimeStandalone)
	require.Error(t, err)
	require.Zero(t, lookups, "reject URL before credential resolution")
	profile.ProviderBaseURL = "https://provider.invalid/v1"
	auth, keyEnv, value, err := manager.resolveProviderGatewayAuth(ctx, profile, agents.NewCodexACP(), agentruntime.RuntimeStandalone)
	require.NoError(t, err)
	require.NotNil(t, auth)
	require.Equal(t, "OPENAI_API_KEY", keyEnv)
	require.Equal(t, "synthetic-org-token", value)
	_, _, _, err = manager.resolveProviderGatewayAuth(context.Background(), profile, agents.NewCodexACP(), agentruntime.RuntimeStandalone)
	require.Error(t, err, "workspace-less key must not fall back")
}

func TestWorkspaceProfileProviderSlotPreflightDoesNotReleaseEnvCredentials(t *testing.T) {
	manager, _, envSecretID, ctx := orgRuntimeFixture(t, secrets.AccessPolicyOrg)
	manager.SetWorkspaceProfileSlotResolver(func(_ context.Context, workspace, slot string) (string, error) {
		require.Equal(t, "search", workspace)
		if slot == "env-slot" {
			return envSecretID, nil
		}
		return "", errors.New("provider slot is unbound")
	})
	backend := &slotReceiverExecutor{
		MockExecutor: &MockExecutor{name: executor.NameStandalone},
		expected:     "synthetic-org-token",
	}
	manager.executorRegistry = NewExecutorRegistry(newTestLogger())
	manager.executorRegistry.Register(backend)
	req := &LaunchRequest{
		WorkspaceID: "search", TaskID: "provider-preflight-task", SessionID: "provider-preflight-session",
		AgentProfileID: "profile-1", ExecutorType: "local", WorkspacePath: t.TempDir(),
		EnvironmentResolutionRequired: true,
	}
	profile := &AgentProfileInfo{
		ProfileID: req.AgentProfileID, AgentName: "codex-acp", ProviderKind: settingsmodels.ProviderKindOpenAICompatible,
		ProviderBaseURL: "https://provider.example.test/v1", ProviderAPIKeyWorkspaceSlotID: "provider-slot",
		EnvVars: []settingsmodels.ProfileEnvVar{{Key: "TEAM_TOKEN", WorkspaceSecretSlotID: "env-slot"}},
	}
	manager.profileResolver = &countingProfileResolver{info: profile}
	_, err := manager.Launch(ctx, req)
	require.ErrorIs(t, err, ErrProviderMisconfigured)
	_, _, _, err = manager.launchBuildExecutorRequest(ctx, "provider-preflight-execution", req, agents.NewCodexACP(), profile, "", "", "", nil)
	require.ErrorIs(t, err, ErrProviderMisconfigured)
	uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, req.TaskID)
	require.NoError(t, err)
	require.Empty(t, uses, "reject an unbound selected provider before releasing any environment slot")
	require.Zero(t, backend.attempts, "a rejected provider slot must not create a runtime instance")
}

type workspaceProviderReceiver struct {
	*MockExecutor
	client   *http.Client
	received int
}

func (receiver *workspaceProviderReceiver) CreateInstance(ctx context.Context, request *ExecutorCreateRequest) (*ExecutorInstance, error) {
	if request.ProviderGatewayAuth == nil {
		return nil, errors.New("provider auth missing")
	}
	gateway := request.ProviderGatewayAuth.Meta["gateway"].(map[string]any)
	target := gateway["baseUrl"].(string)
	headers := gateway["headers"].(map[string]any)
	call, err := http.NewRequestWithContext(ctx, http.MethodPost, target, nil)
	if err != nil {
		return nil, err
	}
	call.Header.Set("Authorization", headers["Authorization"].(string))
	response, err := receiver.client.Do(call)
	if err != nil {
		return nil, err
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("synthetic provider rejected credential")
	}
	command := exec.CommandContext(ctx, "/bin/sh", "-c", `test "$OPENAI_API_KEY" = "$EXPECTED_TOKEN"`)
	command.Env = []string{"OPENAI_API_KEY=" + request.Env["OPENAI_API_KEY"], "EXPECTED_TOKEN=synthetic-org-token"}
	if err := command.Run(); err != nil {
		return nil, errors.New("provider env recipient received wrong value")
	}
	receiver.received++
	return &ExecutorInstance{InstanceID: request.InstanceID}, nil
}

// @covers AC-WORKSPACES-PROFILE-SLOTS-002.2 AC-WORKSPACES-PROFILE-SLOTS-002.4
func TestWorkspaceProfileProviderSlotRuntimeReceiverAndRetry(t *testing.T) {
	manager, service, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicyOrg)
	var requests atomic.Int64
	var expected atomic.Value
	expected.Store("Bearer synthetic-org-token")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		if request.Header.Get("Authorization") != expected.Load().(string) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	receiver := &workspaceProviderReceiver{MockExecutor: &MockExecutor{name: executor.NameStandalone}, client: server.Client()}
	manager.executorRegistry = NewExecutorRegistry(newTestLogger())
	manager.executorRegistry.Register(receiver)
	manager.SetWorkspaceProfileSlotResolver(func(context.Context, string, string) (string, error) { return id, nil })
	profile := &AgentProfileInfo{ProviderKind: settingsmodels.ProviderKindOpenAICompatible, ProviderBaseURL: server.URL, ProviderAPIKeyWorkspaceSlotID: "provider-slot"}
	req := &LaunchRequest{WorkspaceID: "workspace-1", TaskID: "provider-receiver-task", SessionID: "provider-receiver-session", EnvironmentResolutionRequired: true}
	agent := agents.NewCodexACP()
	launch := func() error {
		_, _, _, err := manager.launchBuildExecutorRequest(ctx, "provider-receiver", req, agent, profile, "", "", "", nil)
		return err
	}
	require.NoError(t, launch())
	require.Equal(t, 1, receiver.received)
	require.EqualValues(t, 1, requests.Load())
	expected.Store("Bearer wrong-value-control")
	require.Error(t, launch())
	require.Equal(t, 1, receiver.received)
	require.EqualValues(t, 2, requests.Load())
	expected.Store("Bearer synthetic-org-token")
	allowed := []string{"other-workspace"}
	policy := secrets.AccessPolicySelectedWorkspaces
	_, err := service.UpdateOrgSecret(ctx, id, &secrets.UpdateSecretRequest{AccessPolicy: &policy, AllowedWorkspaceIDs: &allowed})
	require.NoError(t, err)
	require.ErrorIs(t, launch(), ErrProviderMisconfigured)
	require.EqualValues(t, 2, requests.Load(), "denied slot never reaches provider")
	allowed = []string{"workspace-1"}
	_, err = service.UpdateOrgSecret(ctx, id, &secrets.UpdateSecretRequest{AllowedWorkspaceIDs: &allowed})
	require.NoError(t, err)
	require.NoError(t, launch())
	require.EqualValues(t, 3, requests.Load())
	require.Equal(t, 2, receiver.received)
}
