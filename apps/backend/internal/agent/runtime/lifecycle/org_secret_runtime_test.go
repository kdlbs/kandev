package lifecycle

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func orgRuntimeFixture(t *testing.T, policy secrets.OrgSecretAccessPolicy) (*Manager, *secrets.Service, string, context.Context) {
	t.Helper()
	manager := newTestManager(t)
	owner := newRuntimeSecretOwnerManager(t)
	manager.secretStore = owner.secretStore
	service := secrets.NewService(secrets.NewUserVisibleStore(owner.secretStore), nil)
	service.SetAuthEnabled(func() bool { return true })
	service.SetSharedSecretAuthority(func(context.Context, string, string) (authz.Decision, error) {
		return authz.Decision{Role: authz.WorkspaceRoleCollaborator, Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleCollaborator)}, nil
	})
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "admin", Role: authn.RoleAdmin, OrgID: "tenant"})
	request := &secrets.CreateSecretRequest{Name: "ORG_TOKEN", Value: "synthetic-org-token", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: policy}
	if policy == secrets.AccessPolicySelectedWorkspaces {
		request.AllowedWorkspaceIDs = []string{"workspace-1"}
	}
	item, err := service.Create(ctx, request)
	require.NoError(t, err)
	manager.SetSecretRuntimeResolver(service)
	return manager, service, item.ID, ctx
}

// @covers AC-WORKSPACES-ORG-SECRETS-002.1 AC-WORKSPACES-ORG-SECRETS-003.1
func TestOrgSecretRepoFreeProfileLaunchAttribution(t *testing.T) {
	for _, strict := range []bool{false, true} {
		t.Run(map[bool]string{false: "partial profile", true: "strict environment"}[strict], func(t *testing.T) {
			manager, service, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicySelectedWorkspaces)
			backend := &sharedMCPCreatingExecutor{MockExecutor: &MockExecutor{name: executor.NameStandalone}}
			manager.executorRegistry = NewExecutorRegistry(newTestLogger())
			manager.executorRegistry.Register(backend)
			request := &LaunchRequest{EnvironmentResolutionRequired: strict, WorkspaceID: "workspace-1", TaskID: "task-org", SessionID: "session-org", Metadata: map[string]interface{}{"automation_run_id": "run-org"}}
			profile := &AgentProfileInfo{EnvVars: []settingsmodels.ProfileEnvVar{{Key: "ORG_TOKEN", SecretID: id}}}
			agent := &testAgent{id: "test-agent", enabled: true}
			request.WorkspaceID = "denied"
			_, _, _, err := manager.launchBuildExecutorRequest(ctx, "execution-org", request, agent, profile, "", "", "", nil)
			require.Error(t, err)
			require.Zero(t, backend.creates)
			request.WorkspaceID = "workspace-1"
			actual, _, _, err := manager.launchBuildExecutorRequest(ctx, "execution-org", request, agent, profile, "", "", "", nil)
			require.NoError(t, err)
			require.Equal(t, 1, backend.creates)
			require.Equal(t, "synthetic-org-token", actual.Env["ORG_TOKEN"])
			uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, "task-org")
			require.NoError(t, err)
			require.Len(t, uses, 1)
			require.Equal(t, secrets.OwnerKindOrg, uses[0].OwnerKind)
			require.Equal(t, "workspace-1", uses[0].WorkspaceID)
			require.Equal(t, "session-org", uses[0].SessionID)
			require.Equal(t, "run-org", uses[0].AutomationRunID)
			require.NoError(t, service.Delete(ctx, id, true))
			_, _, _, err = manager.launchBuildExecutorRequest(ctx, "deleted-org", request, agent, profile, "", "", "", nil)
			require.Error(t, err)
			require.Equal(t, 1, backend.creates, "deleted org reference must not be silently dropped")
		})
	}
}

// @covers AC-WORKSPACES-ORG-SECRETS-004.1
func TestOrgSecretAutomationValidationNoRelease(t *testing.T) {
	manager, _, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicySelectedWorkspaces)
	manager.profileResolver = automationCredentialProfileResolver{info: &AgentProfileInfo{EnvVars: []models.ProfileEnvVar{{Key: "ORG_TOKEN", SecretID: id}}, ProviderKind: settingsmodels.ProviderKindOpenAICompatible, ProviderAPIKeySecretID: id}}
	err := manager.ValidateAutomationCredentialEnvironment(ctx, AutomationCredentialRequest{WorkspaceID: "workspace-1", TaskID: "task-org", SessionID: "session-org", AgentProfileID: "profile"})
	require.NoError(t, err)
	uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, "task-org")
	require.NoError(t, err)
	require.Empty(t, uses)
}

// @covers AC-WORKSPACES-ORG-SECRETS-002.3 AC-WORKSPACES-ORG-SECRETS-003.3
func TestOrgSecretTasklessUtilityAndProvider(t *testing.T) {
	for _, policy := range []secrets.OrgSecretAccessPolicy{secrets.AccessPolicyOrg, secrets.AccessPolicyAdminsOnly, secrets.AccessPolicySelectedWorkspaces} {
		t.Run(string(policy), func(t *testing.T) {
			manager, _, id, ctx := orgRuntimeFixture(t, policy)
			values := []settingsmodels.ProfileEnvVar{{Key: "ORG_TOKEN", SecretID: id}}
			env, err := manager.ResolveUtilityProfileEnvironment(ctx, "codex-acp", values)
			profile := &AgentProfileInfo{ProviderKind: settingsmodels.ProviderKindOpenAICompatible, ProviderBaseURL: "https://provider.example.test/v1", ProviderAPIKeySecretID: id}
			_, _, key, providerErr := manager.resolveProviderGatewayAuth(ctx, profile, agents.NewCodexACP(), agentruntime.RuntimeStandalone)
			if policy == secrets.AccessPolicySelectedWorkspaces {
				require.Error(t, err)
				require.Error(t, providerErr)
				require.Empty(t, key)
				require.Nil(t, env)
			} else {
				require.NoError(t, err)
				require.NoError(t, providerErr)
				require.Equal(t, "synthetic-org-token", env["ORG_TOKEN"])
				require.Equal(t, "synthetic-org-token", key)
			}
			uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, "")
			require.NoError(t, err)
			require.Empty(t, uses)
		})
	}
}

// @covers AC-WORKSPACES-ORG-SECRETS-002.3
func TestOrgSecretSelectedRemoteCredentialDelivery(t *testing.T) {
	manager, _, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicySelectedWorkspaces)
	ctx = manager.launchSecretContext(ctx, &LaunchRequest{WorkspaceID: "workspace-1", TaskID: "task-auth", SessionID: "session-auth"})
	reader := &fakeExecutorProfileReader{task: &models.Task{ID: "task-auth", WorkspaceID: "denied"}}
	manager.SetExecutorProfileReader(reader)
	catalog := remoteauth.BuildCatalogForHost([]agents.Agent{agents.NewClaudeACP()}, "linux", "")
	for _, transport := range []string{"ssh", "sprites"} {
		t.Run(transport, func(t *testing.T) {
			reader.task.WorkspaceID = "denied"
			request := &ExecutorCreateRequest{WorkspaceID: "workspace-1", Env: map[string]string{}, Metadata: map[string]interface{}{"remote_auth_secrets": `{"gh_cli_env":"` + id + `"}`}}
			resolve := func() error {
				if transport == "ssh" {
					return (&SSHExecutor{secretStore: manager.secretStore, logger: newTestLogger()}).resolveAuthSecrets(ctx, request, catalog)
				}
				return (&SpritesExecutor{secretStore: manager.secretStore, logger: newTestLogger()}).resolveAuthSecrets(ctx, request, catalog)
			}
			require.Error(t, resolve())
			require.Empty(t, request.Env)
			request.WorkspaceID = "denied"
			reader.task.WorkspaceID = "workspace-1"
			require.NoError(t, resolve())
			require.Equal(t, "synthetic-org-token", request.Env["GITHUB_TOKEN"])
		})
	}
	uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, "task-auth")
	require.NoError(t, err)
	require.NotEmpty(t, uses)
	for _, use := range uses {
		require.Equal(t, "GITHUB_TOKEN", use.EnvKey)
		require.Equal(t, "session-auth", use.SessionID)
	}
}

// @covers AC-WORKSPACES-ORG-SECRETS-003.2
func TestOrgSecretTerminalUsesCurrentTaskWorkspace(t *testing.T) {
	manager, _, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicySelectedWorkspaces)
	reader := &fakeExecutorProfileReader{task: &models.Task{ID: "task-terminal", WorkspaceID: "workspace-1", Metadata: map[string]interface{}{models.MetaKeyAutomationRunID: "run-terminal-current"}}, session: &models.TaskSession{ID: "session-terminal", TaskID: "task-terminal", ExecutorProfileID: "profile", Metadata: map[string]interface{}{"automation_run_id": "run-terminal-stale"}}, profiles: map[string]*models.ExecutorProfile{"profile": {ID: "profile", EnvVars: []models.ProfileEnvVar{{Key: "ORG_TOKEN", SecretID: id}}}}}
	manager.SetExecutorProfileReader(reader)
	env, err := manager.ExecutorProfileEnvForSession(ctx, "session-terminal", "")
	require.NoError(t, err)
	require.Equal(t, "synthetic-org-token", env["ORG_TOKEN"])
	uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, "task-terminal")
	require.NoError(t, err)
	require.Len(t, uses, 1)
	require.Equal(t, "run-terminal-current", uses[0].AutomationRunID)
	reader.env = &models.TaskEnvironment{ID: "terminal-env", TaskID: reader.task.ID, ExecutorProfileID: "profile"}
	env, err = manager.ExecutorProfileEnvForSession(ctx, "", "terminal-env")
	require.NoError(t, err)
	require.Equal(t, "synthetic-org-token", env["ORG_TOKEN"])
	uses, err = manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, "task-terminal")
	require.NoError(t, err)
	require.Len(t, uses, 2)
	sessions := map[string]bool{}
	for _, use := range uses {
		require.Equal(t, "run-terminal-current", use.AutomationRunID)
		sessions[use.SessionID] = true
	}
	require.True(t, sessions[""])
	require.True(t, sessions["session-terminal"])
	reader.task.WorkspaceID = "denied"
	env, err = manager.ExecutorProfileEnvForSession(ctx, "session-terminal", "")
	require.Error(t, err)
	require.Nil(t, env)
}

// @covers AC-WORKSPACES-ORG-SECRETS-002.1
func TestOrgSecretProfileFillMissingSkipsUnusedDefault(t *testing.T) {
	manager, _, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicySelectedWorkspaces)
	values := map[string]string{"ORG_TOKEN": "effective-existing-value"}
	err := manager.mergeAgentProfileEnvFromInfoWithPartial(ctx, &AgentProfileInfo{EnvVars: []models.ProfileEnvVar{{Key: "ORG_TOKEN", SecretID: id}}}, values, true)
	require.NoError(t, err, "unused org default has no consuming workspace and must not be resolved")
	require.Equal(t, "effective-existing-value", values["ORG_TOKEN"])
}

// @covers AC-WORKSPACES-ORG-SECRETS-003.1
func TestOrgSecretRestartProfileKeepsAutomationRun(t *testing.T) {
	manager, _, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicySelectedWorkspaces)
	manager.profileResolver = automationCredentialProfileResolver{info: &AgentProfileInfo{EnvVars: []models.ProfileEnvVar{{Key: "ORG_TOKEN", SecretID: id}}}}
	execution := &AgentExecution{TaskID: "task-restart", SessionID: "session-restart", WorkspaceID: "workspace-1", AgentProfileID: "profile"}
	execution.setMetadataValue("automation_run_id", "run-restart")
	env := map[string]string{}
	require.NoError(t, manager.mergeAgentProfileEnvForExecution(ctx, execution, env))
	require.Equal(t, "synthetic-org-token", env["ORG_TOKEN"])
	uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, "task-restart")
	require.NoError(t, err)
	require.Len(t, uses, 1)
	require.Equal(t, "run-restart", uses[0].AutomationRunID)
}
