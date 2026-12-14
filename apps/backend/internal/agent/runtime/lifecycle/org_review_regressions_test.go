package lifecycle

import (
	"context"
	"errors"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
	runtimeenv "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/environment"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
	"testing"
)

// @covers AC-WORKSPACES-ORG-SECRETS-004.3
func TestOrgReviewTerminalRestoresPersonalChoice(t *testing.T) {
	manager, service, id, admin := orgRuntimeFixture(t, secrets.AccessPolicyAdminsOnly)
	member := authn.WithIdentity(context.Background(), authn.Identity{UserID: "member", Role: authn.RoleMember, OrgID: "tenant"})
	personal, err := service.Create(member, &secrets.CreateSecretRequest{Name: "personal", Value: "effective-personal"})
	require.NoError(t, err)
	reader := &fakeExecutorProfileReader{task: &models.Task{ID: "task", WorkspaceID: "workspace-1", Metadata: map[string]interface{}{"automation_id": "automation", "automation_run_id": "run"}}, session: &models.TaskSession{ID: "session", TaskID: "task", ExecutorProfileID: "profile"}, profiles: map[string]*models.ExecutorProfile{"profile": {ID: "profile", EnvVars: []models.ProfileEnvVar{{Key: "TOKEN", SecretID: id}}}}}
	manager.SetExecutorProfileReader(reader)
	choices := &recoveryPersonalBindingReader{bindings: []AutomationCredentialBinding{{Kind: "personal", ProfileID: "profile", Key: "TOKEN", SecretID: personal.ID, SourceSecretID: id, State: "selected"}}}
	manager.SetAutomationCredentialBindingReader(choices)
	env, err := manager.ExecutorProfileEnvForSession(member, "session", "")
	require.NoError(t, err)
	require.Equal(t, "effective-personal", env["TOKEN"])
	choices.bindings[0].SourceSecretID = "old-source"
	_, err = manager.ExecutorProfileEnvForSession(admin, "session", "")
	require.ErrorIs(t, err, ErrAutomationCredentialUnavailable, "source replacement requires repair even for an admin")
	uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(admin, "task")
	require.NoError(t, err)
	require.Empty(t, uses)
}

// @covers AC-WORKSPACES-ORG-SECRETS-003.1
func TestOrgReviewSelectedEnvironmentRetainsRunAttribution(t *testing.T) {
	manager, _, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicySelectedWorkspaces)
	ctx = manager.launchSecretContext(ctx, &LaunchRequest{WorkspaceID: "workspace-1", TaskID: "task", SessionID: "session", Metadata: map[string]interface{}{"automation_run_id": "run"}})
	value, err := manager.resolveEnvironmentDefinitionForUse(ctx, runtimeenv.Definition{Key: "TOKEN", SecretID: id}, secrets.WorkspaceSecretUse{TaskID: "task", SessionID: "session", ActorUserID: "admin"})
	require.NoError(t, err)
	require.Equal(t, "synthetic-org-token", value)
	uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, "task")
	require.NoError(t, err)
	require.Len(t, uses, 1)
	require.Equal(t, "run", uses[0].AutomationRunID)
}

// @covers AC-WORKSPACES-ORG-SECRETS-003.1 AC-WORKSPACES-ORG-SECRETS-003.3
func TestOrgReviewSessionUtilityContextAndExposure(t *testing.T) {
	source, service, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicySelectedWorkspaces)
	profile := &AgentProfileInfo{ProfileID: "profile", AgentID: "inference-ok", EnvVars: []models.ProfileEnvVar{{Key: "TOKEN", SecretID: id}}}
	h := newInferenceHarness(t, &stubProfileResolver{profile: profile}, newInferenceAgent("inference-ok", true, true))
	h.manager.secretStore = source.secretStore
	h.manager.SetSecretRuntimeResolver(service)
	execution, ok := h.manager.GetExecutionBySessionID("session-1")
	require.True(t, ok)
	require.NotNil(t, execution)
	execution.WorkspaceID = "workspace-1"
	execution.TaskID = "task-utility"
	_, err := h.manager.ExecuteInferenceProfilePrompt(ctx, "session-1", "profile", "fixture")
	require.NoError(t, err)
	require.Equal(t, "synthetic-org-token", h.recorded()[0].InferenceConfig.Env["TOKEN"])
	uses, err := source.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, execution.TaskID)
	require.NoError(t, err)
	require.NotEmpty(t, uses)
	require.Equal(t, "session-1", uses[0].SessionID)
	execution.WorkspaceID = "denied"
	_, err = h.manager.ExecuteInferenceProfilePrompt(ctx, "session-1", "profile", "fixture")
	require.Error(t, err)
	require.Len(t, h.recorded(), 1)
}

type orgReviewWorkspaceExecutor struct {
	*MockExecutor
	consume func(context.Context, *ExecutorCreateRequest) error
}

func (e orgReviewWorkspaceExecutor) CreateInstance(ctx context.Context, req *ExecutorCreateRequest) (*ExecutorInstance, error) {
	return nil, e.consume(ctx, req)
}

// @covers AC-WORKSPACES-ORG-SECRETS-002.3 AC-WORKSPACES-ORG-SECRETS-003.3
func TestOrgReviewWorkspaceOnlySelectedCredentialContext(t *testing.T) {
	manager, _, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicySelectedWorkspaces)
	reached := false
	stopped := errors.New("fixture stopped before provisioning")
	catalogue := remoteauth.BuildCatalogForHost([]agents.Agent{agents.NewClaudeACP()}, "linux", "")
	backend := orgReviewWorkspaceExecutor{MockExecutor: &MockExecutor{name: executor.NameSprites}, consume: func(ctx context.Context, req *ExecutorCreateRequest) error {
		reached = true
		err := (&SpritesExecutor{secretStore: manager.secretStore, logger: newTestLogger()}).resolveAuthSecrets(ctx, req, catalogue)
		if err != nil {
			return err
		}
		require.Equal(t, "synthetic-org-token", req.Env["GITHUB_TOKEN"])
		return stopped
	}}
	agent := agents.NewMockAgentWithID("org-workspace-agent", "Workspace", "Workspace")
	agent.SetEnabled(true)
	require.NoError(t, manager.registry.Register(agent))
	manager.executorRegistry = NewExecutorRegistry(newTestLogger())
	manager.executorRegistry.Register(backend)
	info := &WorkspaceInfo{AgentID: agent.ID(), TaskID: "task", SessionID: "session", WorkspaceID: "workspace-1", WorkspacePath: t.TempDir(), ExecutorType: string(models.ExecutorTypeSprites), Metadata: map[string]interface{}{"remote_auth_secrets": `{"gh_cli_env":"` + id + `"}`}}
	_, err := manager.createExecutionWithMode(ctx, "task", info, false)
	require.True(t, reached, "creation stopped before consumer: %v", err)
	require.ErrorIs(t, err, stopped)
}
