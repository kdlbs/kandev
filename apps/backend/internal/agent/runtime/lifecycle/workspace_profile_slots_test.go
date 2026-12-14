package lifecycle

import (
	"context"
	"errors"
	"os/exec"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	runtimeenv "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/environment"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

type slotReceiverExecutor struct {
	*MockExecutor
	expected string
	received int
	attempts int
}

func (e *slotReceiverExecutor) CreateInstance(ctx context.Context, req *ExecutorCreateRequest) (*ExecutorInstance, error) {
	e.attempts++
	command := exec.CommandContext(ctx, "/bin/sh", "-c", `test "$TEAM_TOKEN" = "$EXPECTED_TOKEN"`)
	command.Env = []string{"TEAM_TOKEN=" + req.Env["TEAM_TOKEN"], "EXPECTED_TOKEN=" + e.expected}
	if err := command.Run(); err != nil {
		return nil, errors.New("child received wrong workspace credential")
	}
	e.received++
	return &ExecutorInstance{InstanceID: req.InstanceID}, nil
}

// @covers AC-WORKSPACES-PROFILE-SLOTS-002.1 AC-WORKSPACES-PROFILE-SLOTS-002.4
func TestWorkspaceProfileSlotsRepoFreeReceiver(t *testing.T) {
	for _, strict := range []bool{false, true} {
		t.Run(map[bool]string{false: "profile", true: "strict"}[strict], func(t *testing.T) {
			manager, _, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicyOrg)
			backend := &slotReceiverExecutor{MockExecutor: &MockExecutor{name: executor.NameStandalone}, expected: "synthetic-org-token"}
			manager.executorRegistry = NewExecutorRegistry(newTestLogger())
			manager.executorRegistry.Register(backend)
			manager.SetWorkspaceProfileSlotResolver(func(_ context.Context, workspace, slot string) (string, error) {
				if workspace != "search" || slot != "slot-1" {
					return "", errors.New("unbound")
				}
				return id, nil
			})
			req := &LaunchRequest{EnvironmentResolutionRequired: strict, WorkspaceID: "search", TaskID: "slot-task", SessionID: "slot-session"}
			profile := &AgentProfileInfo{EnvVars: []settingsmodels.ProfileEnvVar{{Key: "TEAM_TOKEN", WorkspaceSecretSlotID: "slot-1"}}}
			agent := &testAgent{id: "test-agent", enabled: true}
			_, _, _, err := manager.launchBuildExecutorRequest(ctx, "slot-execution", req, agent, profile, "", "", "", nil)
			require.NoError(t, err)
			require.Equal(t, 1, backend.received)
			backend.expected = "wrong-value"
			_, _, _, err = manager.launchBuildExecutorRequest(ctx, "wrong-value", req, agent, profile, "", "", "", nil)
			require.Error(t, err)
			require.Equal(t, 1, backend.received)
			backend.expected = "synthetic-org-token"
			attempts := backend.attempts
			req.WorkspaceID = "unbound"
			_, _, _, err = manager.launchBuildExecutorRequest(ctx, "unbound", req, agent, profile, "", "", "", nil)
			require.ErrorIs(t, err, ErrProfileSecretUnavailable)
			require.Equal(t, attempts, backend.attempts)
			require.Equal(t, 1, backend.received)
		})
	}
}

func TestWorkspaceProfileSlotPreflightNoDelivery(t *testing.T) {
	manager, _, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicyOrg)
	manager.SetWorkspaceProfileSlotResolver(func(context.Context, string, string) (string, error) { return id, nil })
	ctx = manager.secretContext(ctx, "search", secrets.WorkspaceSecretUse{TaskID: "preflight-task"})
	_, err := manager.resolveAutomationCredentialDefinitions(ctx, []runtimeenv.Definition{{Key: "TEAM_TOKEN", WorkspaceSecretSlotID: "slot-1", Origin: runtimeenv.OriginAgentProfile}})
	require.NoError(t, err)
	uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, "preflight-task")
	require.NoError(t, err)
	require.Empty(t, uses)
}

func TestWorkspaceProfileSlotAutomationChoiceConflict(t *testing.T) {
	_, err := applyAutomationCredentialBindings("agent-profile", "", []AutomationCredentialBinding{{Kind: "personal", ProfileID: "agent-profile", Key: "TEAM_TOKEN", SecretID: "personal", SourceSecretID: "prior-default", State: "selected"}}, []runtimeenv.Definition{{Key: "TEAM_TOKEN", WorkspaceSecretSlotID: "slot-1", Origin: runtimeenv.OriginAgentProfile}})
	require.ErrorIs(t, err, ErrAutomationCredentialUnavailable)
}

func TestWorkspaceProfileSlotSuppressedInputs(t *testing.T) {
	manager, _, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicyOrg)
	manager.SetWorkspaceProfileSlotResolver(func(_ context.Context, _, slot string) (string, error) {
		require.Equal(t, "active-slot", slot, "native auth filtering must run before binding lookup")
		return id, nil
	})
	agent := agents.NewCodexACP()
	profile := &AgentProfileInfo{EnvVars: []settingsmodels.ProfileEnvVar{{Key: "OPENAI_API_KEY", WorkspaceSecretSlotID: "unbound-provider"}, {Key: "TEAM_TOKEN", WorkspaceSecretSlotID: "active-slot"}}}
	req := &LaunchRequest{WorkspaceID: "search", TaskID: "suppressed-task", SessionID: "suppressed-session", AgentAuthMode: authmode.Executor}
	env, err := manager.resolveStrictEnvironment(ctx, "suppressed-execution", req, agent, profile)
	require.NoError(t, err)
	require.Equal(t, "synthetic-org-token", env["TEAM_TOKEN"])
	require.NotContains(t, env, "OPENAI_API_KEY")
	uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, req.TaskID)
	require.NoError(t, err)
	require.Len(t, uses, 1)
	require.Equal(t, "TEAM_TOKEN", uses[0].EnvKey)
}

func TestWorkspaceProfileSlotKubernetesRecoveryCurrentBinding(t *testing.T) {
	fixture := newKubernetesRecoveryFixture(t, false)
	manager, service, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicyOrg)
	decoy, err := service.Create(ctx, &secrets.CreateSecretRequest{Name: "legacy-decoy", Value: "synthetic-legacy-decoy", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyOrg})
	require.NoError(t, err)
	identity, _ := authn.IdentityFromContext(ctx)
	agent := agents.NewCodexACP()
	if _, ok := manager.registry.Get(agent.ID()); !ok {
		require.NoError(t, manager.registry.Register(agent))
	}
	manager.profileResolver = &stubProfileResolver{profile: &AgentProfileInfo{AgentName: agent.ID()}}
	profile := &models.ExecutorProfile{ID: "workspace-slot-executor", EnvVars: []models.ProfileEnvVar{{Key: "OPENAI_API_KEY", WorkspaceSecretSlotID: "suppressed-slot"}, {Key: "TEAM_TOKEN", WorkspaceSecretSlotID: "active-slot"}}}
	session := &models.TaskSession{ID: fixture.row.SessionID, TaskID: fixture.row.TaskID, AgentProfileID: "concrete", ExecutorProfileID: profile.ID}
	reader := &fakeExecutorProfileReader{task: &models.Task{ID: session.TaskID, WorkspaceID: "search"}, session: session, profiles: map[string]*models.ExecutorProfile{profile.ID: profile}}
	manager.SetExecutorProfileReader(reader)
	manager.SetExecutorAdmission(func(ctx context.Context, _, _, _ string) (context.Context, error) {
		return authn.WithIdentity(ctx, identity), nil
	})
	manager.SetWorkspaceProfileSlotResolver(func(_ context.Context, workspace, slot string) (string, error) {
		require.Equal(t, "search", workspace)
		require.Equal(t, "active-slot", slot)
		return id, nil
	})
	manager.executorRegistry = NewExecutorRegistry(newTestLogger())
	manager.executorRegistry.Register(fixture.executor)
	manager.SetSecretStore(manager.secretStore)
	fixture.row.Metadata[MetadataKeyAgentAuthMode] = string(authmode.Executor)
	fixture.row.Metadata["env_secret_id_TEAM_TOKEN"] = decoy.ID
	fixture.row.Metadata[metadataWorkspaceSlotKeys] = `["TEAM_TOKEN"]`
	fixture.resources.mu.Lock()
	fixture.resources.pod.Status.ContainerStatuses[0].RestartCount = 1
	fixture.resources.mu.Unlock()
	fixture.servers.setMissingInstance(true)
	fixture.servers.reset()
	_, outcomes := recoverKubernetesCandidates(t, fixture.executor, context.Background(), fixture.row)
	require.Equal(t, RecoveryOutcomeNoMatchingInstance, outcomes[session.ID])
	requireKubernetesRemoteFileContains(t, fixture.recoveryExecs, kubernetesAuthEnvPath, "TEAM_TOKEN='synthetic-org-token'")
	uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, session.TaskID)
	require.NoError(t, err)
	require.Len(t, uses, 1)
	require.Equal(t, "TEAM_TOKEN", uses[0].EnvKey)
}

func TestWorkspaceProfileSlotPreparedEnvironment(t *testing.T) {
	for _, bound := range []bool{true, false} {
		t.Run(map[bool]string{true: "bound", false: "unbound"}[bound], func(t *testing.T) {
			manager, _, id, ctx := orgRuntimeFixture(t, secrets.AccessPolicyOrg)
			profile := &models.ExecutorProfile{ID: "prepared-slot-profile", EnvVars: []models.ProfileEnvVar{{Key: "TEAM_TOKEN", WorkspaceSecretSlotID: "prepared-slot"}}}
			reader := &fakeExecutorProfileReader{task: &models.Task{ID: "prepared-task", WorkspaceID: "search"}, profiles: map[string]*models.ExecutorProfile{profile.ID: profile}}
			manager.SetExecutorProfileReader(reader)
			manager.SetWorkspaceProfileSlotResolver(func(context.Context, string, string) (string, error) {
				if !bound {
					return "", errors.New("unbound")
				}
				return id, nil
			})
			result, err := manager.prepareExecutionEnvironment(ctx, "prepared-task", &WorkspaceInfo{WorkspaceID: "search", SessionID: "prepared-session", ExecutorProfileID: profile.ID, ExecutorType: string(models.ExecutorTypeLocal)}, "prepared-execution", "", &testAgent{id: "test-agent", enabled: true}, nil)
			if !bound {
				require.Error(t, err)
				require.Nil(t, result)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "synthetic-org-token", result.env["TEAM_TOKEN"])
		})
	}
}

func TestWorkspaceProfileSlotMixedReferencesValidateBeforeDelivery(t *testing.T) {
	manager, service, id, admin := orgRuntimeFixture(t, secrets.AccessPolicyOrg)
	denied, err := service.Create(admin, &secrets.CreateSecretRequest{Name: "denied-direct", Value: "synthetic-denied", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyAdminsOnly})
	require.NoError(t, err)
	manager.SetWorkspaceProfileSlotResolver(func(context.Context, string, string) (string, error) { return id, nil })
	identity, _ := authn.IdentityFromContext(admin)
	identity.Role = authn.RoleMember
	identity.UserID = "member"
	ctx := authn.WithIdentity(t.Context(), identity)
	req := &LaunchRequest{WorkspaceID: "search", TaskID: "mixed-task", SessionID: "mixed-session"}
	profile := &AgentProfileInfo{EnvVars: []settingsmodels.ProfileEnvVar{{Key: "A_SLOT", WorkspaceSecretSlotID: "slot-1"}, {Key: "Z_DENIED", SecretID: denied.ID}}}
	_, err = manager.resolveStrictEnvironment(ctx, "mixed-execution", req, &testAgent{id: "test-agent", enabled: true}, profile)
	require.Error(t, err)
	uses, err := manager.secretStore.(secrets.SharedSecretStore).SharedSecretUsesForTask(admin, req.TaskID)
	require.NoError(t, err)
	require.Empty(t, uses, "validate every selected reference before releasing any slot value")
}
