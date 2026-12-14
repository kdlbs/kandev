package lifecycle

import (
	"context"
	"errors"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type promotionProviderReceiver struct {
	*MockExecutor
	expected string
	received int
}

func (receiver *promotionProviderReceiver) CreateInstance(ctx context.Context, req *ExecutorCreateRequest) (*ExecutorInstance, error) {
	if req.ProviderGatewayAuth == nil {
		return nil, errors.New("provider auth missing")
	}
	gateway := req.ProviderGatewayAuth.Meta["gateway"].(map[string]any)
	headers := gateway["headers"].(map[string]any)
	if headers["Authorization"] != "Bearer "+receiver.expected {
		return nil, errors.New("provider received stale gateway credential")
	}
	command := exec.CommandContext(ctx, "/bin/sh", "-c", `test "$OPENAI_API_KEY" = "$EXPECTED_TOKEN"`)
	command.Env = []string{"OPENAI_API_KEY=" + req.Env["OPENAI_API_KEY"], "EXPECTED_TOKEN=" + receiver.expected}
	if err := command.Run(); err != nil {
		return nil, errors.New("provider env recipient received stale credential")
	}
	receiver.received++
	return &ExecutorInstance{InstanceID: req.InstanceID, RuntimeName: agentruntime.RuntimeStandalone, WorkspacePath: req.WorkspacePath}, nil
}

func TestWorkspaceProfileProviderSlotPromotionCreatesCurrentAuth(t *testing.T) {
	for _, state := range []string{"rebound", "unbound", "adopted peer"} {
		t.Run(state, func(t *testing.T) {
			manager, service, firstID, ctx := orgRuntimeFixture(t, secrets.AccessPolicyOrg)
			replacement, err := service.Create(ctx, &secrets.CreateSecretRequest{Name: "promotion-provider-replacement", Value: "synthetic-provider-B", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyOrg})
			require.NoError(t, err)
			currentID := firstID
			manager.SetWorkspaceProfileSlotResolver(func(_ context.Context, workspace, slot string) (string, error) {
				require.Equal(t, "search", workspace)
				require.Equal(t, "provider-slot", slot)
				if currentID == "" {
					return "", errors.New("unbound")
				}
				return currentID, nil
			})
			profile := &AgentProfileInfo{ProfileID: "profile-1", AgentName: "codex-acp", ProviderKind: settingsmodels.ProviderKindOpenAICompatible, ProviderBaseURL: "https://provider.example.test/v1", ProviderAPIKeyWorkspaceSlotID: "provider-slot"}
			manager.profileResolver = &countingProfileResolver{info: profile}
			manager.SetExecutorProfileReader(&fakeExecutorProfileReader{task: &models.Task{ID: "provider-task", WorkspaceID: "search"}, session: &models.TaskSession{ID: "provider-session", TaskID: "provider-task", State: models.TaskSessionStateRunning, AgentProfileID: profile.ProfileID}})
			agent := agents.NewCodexACP()
			prepared, err := manager.prepareExecutionEnvironment(ctx, "provider-task", &WorkspaceInfo{WorkspaceID: "search", SessionID: "provider-session", ExecutorType: string(models.ExecutorTypeLocal)}, "provider-terminal", profile.ProfileID, agent, profile)
			require.NoError(t, err)
			var configured map[string]string
			execution := &AgentExecution{ID: "provider-terminal", TaskID: "provider-task", SessionID: "provider-session", WorkspaceID: "search", WorkspacePath: t.TempDir(), RuntimeName: agentruntime.RuntimeStandalone, ExecutorType: string(models.ExecutorTypeLocal), metadata: map[string]interface{}{}, agentctl: newConfigureCaptureAgentctlClient(t, manager.logger, &configured)}
			execution.setRuntimeEnvironment(prepared.env)
			require.NoError(t, manager.executionStore.Add(execution))
			receiver := &promotionProviderReceiver{MockExecutor: &MockExecutor{name: executor.NameStandalone}, expected: "synthetic-provider-B"}
			manager.executorRegistry = NewExecutorRegistry(manager.logger)
			manager.executorRegistry.Register(receiver)
			currentID = replacement.ID
			if state == "unbound" {
				currentID = ""
			}
			if state == "adopted peer" {
				execution.startupDisposition = AgentStartupReattachedExisting
			}
			promoted, err := manager.Launch(ctx, &LaunchRequest{TaskID: execution.TaskID, SessionID: execution.SessionID, WorkspaceID: execution.WorkspaceID, WorkspacePath: execution.WorkspacePath, ExecutorType: string(models.ExecutorTypeLocal), AgentProfileID: profile.ProfileID, EnvironmentResolutionRequired: true})
			if state != "rebound" {
				require.Error(t, err)
				require.Zero(t, receiver.received)
				require.Empty(t, receiver.stopInstanceCalls, "missing binding must fail before deleting the prepared terminal")
				require.Empty(t, configured)
				require.Empty(t, execution.AgentCommand)
				retained, ok := manager.executionStore.GetBySessionID(execution.SessionID)
				require.True(t, ok)
				require.Same(t, execution, retained)
				return
			}
			require.NoError(t, err)
			require.NotEqual(t, execution.ID, promoted.ID)
			require.Equal(t, 1, receiver.received)
			require.Len(t, receiver.stopInstanceCalls, 1)
			require.Empty(t, configured, "provider credentials belong on the fresh instance creation contract")
		})
	}
}

func TestWorkspaceProviderSlotPromotionPreservesOtherRoutes(t *testing.T) {
	selected := &AgentProfileInfo{ProviderKind: settingsmodels.ProviderKindOpenAICompatible, ProviderAPIKeyWorkspaceSlotID: "unbound"}
	for _, req := range []*LaunchRequest{{AgentAuthMode: authmode.Executor}, {LLMProxy: &llmproxy.Intent{}}} {
		require.False(t, workspacePromotionRequiresCreation(nil, req, selected))
	}
	direct := *selected
	direct.ProviderAPIKeyWorkspaceSlotID = ""
	direct.ProviderAPIKeySecretID = "legacy-direct"
	require.False(t, workspacePromotionRequiresCreation(nil, &LaunchRequest{}, &direct))
}
