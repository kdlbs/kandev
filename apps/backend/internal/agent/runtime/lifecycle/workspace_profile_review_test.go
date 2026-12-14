package lifecycle

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/registry"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceSlotCallerValueStillRequiresBinding(t *testing.T) {
	for _, bound := range []bool{false, true} {
		t.Run(map[bool]string{false: "unbound", true: "bound override"}[bound], func(t *testing.T) {
			manager, _, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicyOrg)
			lookups := 0
			manager.SetWorkspaceProfileSlotResolver(func(context.Context, string, string) (string, error) {
				lookups++
				if !bound {
					return "", nil
				}
				return id, nil
			})
			profile := &AgentProfileInfo{EnvVars: []models.ProfileEnvVar{{Key: "TEAM_TOKEN", WorkspaceSecretSlotID: "required"}}}
			req := &LaunchRequest{TaskID: "caller-task", SessionID: "caller-session", WorkspaceID: "search", Env: map[string]string{"TEAM_TOKEN": "caller-value"}}
			receiver := &slotReceiverExecutor{MockExecutor: &MockExecutor{name: executor.NameStandalone}, expected: "caller-value"}
			manager.executorRegistry = NewExecutorRegistry(newTestLogger())
			manager.executorRegistry.Register(receiver)
			_, _, _, err := manager.launchBuildExecutorRequest(ctx, "caller-exec", req, &testAgent{id: "test", enabled: true}, profile, "", "", "", nil)
			if !bound {
				require.ErrorIs(t, err, ErrProfileSecretUnavailable)
				require.Zero(t, receiver.attempts)
			} else {
				require.NoError(t, err)
				require.Equal(t, 1, receiver.received)
			}
			require.Equal(t, 1, lookups)
			uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, req.TaskID)
			require.NoError(t, err)
			require.Empty(t, uses)
		})
	}
}
func TestAutomationUnusedWorkspaceProviderSlot(t *testing.T) {
	for _, mode := range []string{string(authmode.Executor), string(authmode.Managed)} {
		t.Run(mode, func(t *testing.T) {
			manager := newTestManager(t)
			agent := agents.NewCodexACP()
			if _, ok := manager.registry.Get(agent.ID()); !ok {
				require.NoError(t, manager.registry.Register(agent))
			}
			manager.profileResolver = automationCredentialProfileResolver{info: &AgentProfileInfo{AgentName: agent.ID(), ProviderKind: settingsmodels.ProviderKindOpenAICompatible, ProviderAPIKeyWorkspaceSlotID: "unbound"}}
			reader := &automationCredentialRepositoryReader{fakeExecutorProfileReader: &fakeExecutorProfileReader{profiles: map[string]*models.ExecutorProfile{"executor": {ID: "executor", ExecutorID: "remote", Config: map[string]string{authmode.ConfigKey: mode}}}}, executor: &models.Executor{ID: "remote", Type: models.ExecutorTypeRemoteDocker}}
			manager.SetExecutorProfileReader(reader)
			err := manager.ValidateAutomationCredentialEnvironment(context.Background(), AutomationCredentialRequest{AgentProfileID: "agent", ExecutorProfileID: "executor", WorkspaceID: "search"})
			if mode == string(authmode.Executor) {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}
}

func TestWorkspaceSlotHealthyRecoveryDoesNotResolveCurrentBinding(t *testing.T) {
	for _, source := range []string{"unbound", "rebound", "deleted legacy profile"} {
		t.Run(source, func(t *testing.T) {
			fixture := newKubernetesRecoveryFixture(t, false)
			manager, service, idA, ctx := orgRuntimeFixture(t, secrets.AccessPolicyOrg)
			_, err := service.ResolveOrgValue(ctx, secrets.WorkspaceSecretUse{TaskID: fixture.row.TaskID, SessionID: fixture.row.SessionID, EnvKey: "TEAM_TOKEN"}, idA, "search")
			require.NoError(t, err)
			replacement, err := service.Create(ctx, &secrets.CreateSecretRequest{Name: "new-binding", Value: "synthetic-new-binding", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyOrg})
			require.NoError(t, err)
			profile := &models.ExecutorProfile{ID: "profile", EnvVars: []models.ProfileEnvVar{{Key: "TEAM_TOKEN", WorkspaceSecretSlotID: "unbound"}}}
			profiles := map[string]*models.ExecutorProfile{profile.ID: profile}
			if source == "deleted legacy profile" {
				delete(profiles, profile.ID)
			}
			manager.SetExecutorProfileReader(&fakeExecutorProfileReader{task: &models.Task{ID: fixture.row.TaskID, WorkspaceID: "search"}, session: &models.TaskSession{ID: fixture.row.SessionID, TaskID: fixture.row.TaskID, ExecutorProfileID: profile.ID}, profiles: profiles})
			calls := 0
			manager.SetWorkspaceProfileSlotResolver(func(context.Context, string, string) (string, error) {
				calls++
				if source == "rebound" {
					return replacement.ID, nil
				}
				return "", nil
			})
			fixture.executor.restoreWorkspaceSlots = manager.restoreKubernetesWorkspaceSlots
			fixture.servers.reset()
			instances, outcomes := recoverKubernetesCandidates(t, fixture.executor, context.Background(), fixture.row)
			require.Len(t, instances, 1)
			require.Empty(t, outcomes)
			require.Zero(t, calls)
			uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, fixture.row.TaskID)
			require.NoError(t, err)
			require.Len(t, uses, 1)
			require.Equal(t, idA, uses[0].SecretID)
			requireKubernetesRecoveryDidNotRestoreAuthVolume(t, fixture.recoveryExecs)
			status, err := instances[0].Client.GetStatus(context.Background())
			require.NoError(t, err)
			require.True(t, status.IsAgentRunning())
		})
	}
}

func TestExecutorProfileResumeFiltersUnusedProviderSlot(t *testing.T) {
	for _, mode := range []string{string(authmode.Executor), string(authmode.Managed)} {
		t.Run(mode, func(t *testing.T) {
			manager, _, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicyOrg)
			agent := agents.NewCodexACP()
			if _, ok := manager.registry.Get(agent.ID()); !ok {
				require.NoError(t, manager.registry.Register(agent))
			}
			manager.profileResolver = automationCredentialProfileResolver{info: &AgentProfileInfo{AgentName: agent.ID()}}
			profile := &models.ExecutorProfile{ID: "executor", ExecutorID: "remote", Config: map[string]string{authmode.ConfigKey: mode}, EnvVars: []models.ProfileEnvVar{{Key: "OPENAI_API_KEY", WorkspaceSecretSlotID: "unused"}, {Key: "TEAM_TOKEN", WorkspaceSecretSlotID: "active"}}}
			manager.SetExecutorProfileReader(&automationCredentialRepositoryReader{fakeExecutorProfileReader: &fakeExecutorProfileReader{task: &models.Task{ID: "resume-task", WorkspaceID: "search"}, session: &models.TaskSession{ID: "resume-session", TaskID: "resume-task", AgentProfileID: "agent", ExecutorProfileID: profile.ID}, profiles: map[string]*models.ExecutorProfile{profile.ID: profile}}, executor: &models.Executor{ID: "remote", Type: models.ExecutorTypeRemoteDocker}})
			manager.SetWorkspaceProfileSlotResolver(func(_ context.Context, _, slot string) (string, error) {
				if slot == "active" {
					return id, nil
				}
				return "", nil
			})
			env, err := manager.ExecutorProfileEnvForSession(ctx, "resume-session", "")
			if mode == string(authmode.Executor) {
				require.NoError(t, err)
				require.Equal(t, "synthetic-org-token", env["TEAM_TOKEN"])
				require.NotContains(t, env, "OPENAI_API_KEY")
			} else {
				require.Error(t, err)
			}
		})
	}
}

func TestAutomationProxySuppressesUnusedWorkspaceProviderSlots(t *testing.T) {
	manager := newTestManager(t)
	agent := &qualifiedCodexAgent{CodexACP: agents.NewCodexACP()}
	manager.registry = registry.NewRegistry(newTestRegistryLogger())
	require.NoError(t, manager.registry.Register(agent))
	profile := &AgentProfileInfo{AgentName: agent.ID(), ProviderKind: settingsmodels.ProviderKindOpenAICompatible, ProviderAPIKeyWorkspaceSlotID: "unused-provider", EnvVars: []models.ProfileEnvVar{{Key: "OPENAI_API_KEY", WorkspaceSecretSlotID: "unused-env"}}}
	manager.profileResolver = automationCredentialProfileResolver{info: profile}
	executorProfile := &models.ExecutorProfile{ID: "executor", ExecutorID: "remote", Config: map[string]string{"auth_mode": "managed", remoteauth.LLMProxyBindingsConfigKey: `{"codex-acp":{"mode":"a1_static","credentials":[{"route_id":"/openai","secret_id":"proxy-secret"}]}}`}}
	manager.SetExecutorProfileReader(&automationCredentialRepositoryReader{fakeExecutorProfileReader: &fakeExecutorProfileReader{profiles: map[string]*models.ExecutorProfile{executorProfile.ID: executorProfile}}, executor: &models.Executor{ID: "remote", Type: models.ExecutorTypeRemoteDocker}})
	store := &automationCredentialSecretStore{inMemorySecretStore: newInMemorySecretStore()}
	require.NoError(t, store.Create(t.Context(), &secrets.SecretWithValue{Secret: secrets.Secret{ID: "proxy-secret", Scope: secrets.ScopeGlobal}, Value: "synthetic-proxy-key"}))
	manager.SetSecretStore(store)
	req := AutomationCredentialRequest{AgentProfileID: "agent", ExecutorProfileID: executorProfile.ID, WorkspaceID: "search"}
	require.NoError(t, manager.ValidateAutomationCredentialEnvironment(t.Context(), req))
	profile.EnvVars = append(profile.EnvVars, models.ProfileEnvVar{Key: "TEAM_TOKEN", WorkspaceSecretSlotID: "required-team"})
	require.Error(t, manager.ValidateAutomationCredentialEnvironment(t.Context(), req), "proxy routing does not suppress unrelated required inputs")
}
