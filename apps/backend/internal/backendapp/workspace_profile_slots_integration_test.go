package backendapp

import (
	"context"
	"errors"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/registry"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/events/bus"
	orchestratorexecutor "github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

type workspaceSlotReceiverExecutor struct {
	*managedGoCacheExecutorBackend
	expected string
}

func (b *workspaceSlotReceiverExecutor) CreateInstance(ctx context.Context, request *lifecycle.ExecutorCreateRequest) (*lifecycle.ExecutorInstance, error) {
	command := exec.CommandContext(ctx, "/bin/sh", "-c", `test "$TEAM_TOKEN" = "$EXPECTED_TOKEN"`)
	command.Env = []string{"TEAM_TOKEN=" + request.Env["TEAM_TOKEN"], "EXPECTED_TOKEN=" + b.expected}
	if err := command.Run(); err != nil {
		return nil, errors.New("child received wrong workspace credential")
	}
	return b.managedGoCacheExecutorBackend.CreateInstance(ctx, request)
}

type workspaceSlotRuntimeFixture struct {
	*sharedMCPFixture
	manager        *lifecycle.Manager
	backend        *workspaceSlotReceiverExecutor
	server         *managedGoCacheAgentCtlServer
	profile        *models.ExecutorProfile
	agentProfileID string
	orchestrator   *orchestratorexecutor.Executor
	adapter        *lifecycleAdapter
	events         bus.EventBus
}

func newWorkspaceSlotRuntimeFixture(t *testing.T) *workspaceSlotRuntimeFixture {
	t.Helper()
	f := newSharedMCPFixture(t)
	f.h.taskSvc.SetSecretStore(secrets.NewUserVisibleStore(f.store))
	f.h.taskSvc.SetWorkspaceProfileSecretAuthority(f.service)
	f.h.taskSvc.SetOrgSecretAuthority(f.service)
	f.h.taskSvc.SetSharedSecretUseChecker(f.service.AuthorizeSharedSecretTaskUse)
	owner := sharedMCPContext("owner")
	require.NoError(t, f.h.taskRepo.CreateExecutor(owner, &models.Executor{ID: "slot-local", Name: "Local slots", Type: models.ExecutorTypeLocal}))
	yes := true
	profile, err := f.h.taskSvc.CreateExecutorProfile(owner, &taskservice.CreateExecutorProfileRequest{ExecutorID: "slot-local", Name: "Workspace input", EnvVars: []models.ProfileEnvVar{{Key: "TEAM_TOKEN", WorkspaceProvided: &yes}}})
	require.NoError(t, err)
	// Re-read the native declaration; no caller supplies its server-owned identity.
	profile, err = f.h.taskRepo.GetExecutorProfile(owner, profile.ID)
	require.NoError(t, err)
	require.NotEmpty(t, profile.EnvVars[0].WorkspaceSecretSlotID)
	require.Nil(t, profile.EnvVars[0].WorkspaceProvided)
	_, err = f.h.taskSvc.PatchWorkspaceProfileSecretBindings(owner, "shared-mcp-workspace", []models.ProfileSecretBindingPatch{{SlotID: profile.EnvVars[0].WorkspaceSecretSlotID, ProfileKind: "executor", ProfileID: profile.ID, SecretID: f.secretID}})
	require.NoError(t, err)
	profiles, closeProfiles, err := settingsstore.Provide(f.h.db, f.h.db, f.log)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeProfiles()) })
	agent := agents.NewMockAgentWithID("slot-agent", "Slot agent", "Slot agent")
	agent.SetEnabled(true)
	require.NoError(t, profiles.CreateAgent(owner, &settingsmodels.Agent{ID: agent.ID(), Name: agent.ID()}))
	agentProfile := &settingsmodels.AgentProfile{ID: "slot-agent-profile", AgentID: agent.ID(), Name: "Slots"}
	require.NoError(t, profiles.CreateAgentProfile(owner, agentProfile))
	reg := registry.NewRegistry(f.log)
	require.NoError(t, reg.Register(agent))
	server := newManagedGoCacheAgentCtlServer(t)
	backend := &workspaceSlotReceiverExecutor{managedGoCacheExecutorBackend: &managedGoCacheExecutorBackend{serverURL: server.URL(), log: f.log}, expected: "shared-mcp-private-value"}
	executors := lifecycle.NewExecutorRegistry(f.log)
	executors.Register(backend)
	events := bus.NewMemoryEventBus(f.log)
	t.Cleanup(events.Close)
	manager := lifecycle.NewManager(reg, events, executors, nil, lifecycle.NewStoreProfileResolver(profiles, reg), nil, lifecycle.ExecutorFallbackWarn, t.TempDir(), f.log)
	t.Cleanup(func() {
		// Stop active streams while their persistence and agentctl dependencies are still live.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		require.NoError(t, errors.Join(manager.StopAllAgents(ctx), manager.Stop()))
	})
	manager.SetSecretStore(f.store)
	manager.SetSecretRuntimeResolver(f.service)
	manager.SetWorkspaceProfileSlotResolver(f.h.taskSvc.ResolveWorkspaceProfileSecret)
	manager.SetAgentProfileReader(profiles)
	manager.SetExecutorProfileReader(f.h.taskRepo)
	manager.SetExecutorRunningWriter(f.h.taskRepo)
	adapter := newLifecycleAdapter(manager, reg, f.log)
	orchestrator := orchestratorexecutor.NewExecutor(adapter, f.h.taskRepo, f.log, orchestratorexecutor.ExecutorConfig{})
	orchestrator.SetCapabilities(adapter)
	return &workspaceSlotRuntimeFixture{sharedMCPFixture: f, manager: manager, backend: backend, server: server, profile: profile, agentProfileID: agentProfile.ID, orchestrator: orchestrator, adapter: adapter, events: events}
}

func (f *workspaceSlotRuntimeFixture) createSession(t *testing.T, id string) {
	t.Helper()
	f.createSessionForTask(t, "shared-mcp-task", id)
}

func (f *workspaceSlotRuntimeFixture) createSessionForTask(t *testing.T, taskID, id string) {
	t.Helper()
	require.NoError(t, f.h.taskRepo.CreateTaskSession(t.Context(), &models.TaskSession{ID: id, TaskID: taskID, AgentProfileID: f.agentProfileID, ExecutionProfileID: f.agentProfileID, ExecutorID: f.profile.ExecutorID, ExecutorProfileID: f.profile.ID, WorkspacePath: t.TempDir(), State: models.TaskSessionStateCreated}))
}

func (f *workspaceSlotRuntimeFixture) launch(t *testing.T, ctx context.Context, session string) (*lifecycle.AgentExecution, error) {
	t.Helper()
	sessionRow, err := f.h.taskRepo.GetTaskSession(ctx, session)
	require.NoError(t, err)
	task, err := f.h.taskRepo.GetTask(ctx, sessionRow.TaskID)
	require.NoError(t, err)
	// Direct fixture launches assert credential delivery at executor creation.
	// Background dispatch tests own asynchronous process start and teardown.
	launched, err := f.orchestrator.LaunchPreparedSession(ctx, task.ToAPI(), session, orchestratorexecutor.LaunchOptions{AgentProfileID: f.agentProfileID, ExecutorID: f.profile.ExecutorID, StartAgent: false})
	if err != nil {
		return nil, err
	}
	execution, ok := f.manager.GetExecution(launched.AgentExecutionID)
	require.True(t, ok)
	return execution, nil
}

// @covers AC-WORKSPACES-PROFILE-SLOTS-002.1 AC-WORKSPACES-PROFILE-SLOTS-002.4
func TestWorkspaceProfileSlotsNativeBindingToChildAndHistoricalAdmission(t *testing.T) {
	f := newWorkspaceSlotRuntimeFixture(t)
	member := sharedMCPContext("collaborator")
	f.createSession(t, "slot-runtime-session")
	request := lifecycle.AutomationCredentialRequest{WorkspaceID: "shared-mcp-workspace", TaskID: "shared-mcp-task", AgentProfileID: f.agentProfileID, ExecutorProfileID: f.profile.ID}
	require.NoError(t, f.manager.ValidateAutomationCredentialEnvironment(member, request))
	shared := f.store.(secrets.SharedSecretStore)
	uses, err := shared.SharedSecretUsesForTask(member, "shared-mcp-task")
	require.NoError(t, err)
	require.Empty(t, uses, "validation and binding writes cannot deliver values")
	execution, err := f.launch(t, member, "slot-runtime-session")
	require.NoError(t, err)
	require.Eventually(t, execution.IsAgentctlReady, 5*time.Second, 10*time.Millisecond)
	require.Equal(t, 1, f.backend.CreateCount(), "the child accepted the workspace-bound value during normal launch")
	uses, err = shared.SharedSecretUsesForTask(member, "shared-mcp-task")
	require.NoError(t, err)
	require.Len(t, uses, 1)
	require.Equal(t, f.secretID, uses[0].SecretID)
	require.Equal(t, "slot-runtime-session", uses[0].SessionID)
	require.Equal(t, "collaborator", uses[0].ActorUserID)
	// The receiver checks equality, including a wrong-value control through the same launch.
	f.backend.expected = "wrong-value"
	f.createSession(t, "slot-wrong-session")
	_, err = f.launch(t, member, "slot-wrong-session")
	require.Error(t, err)
	require.Equal(t, 1, f.backend.CreateCount())
	replacement, err := f.service.Create(sharedMCPContext("owner"), &secrets.CreateSecretRequest{Name: "replacement-slot", Value: "synthetic-replacement-slot", Scope: secrets.ScopeWorkspace, WorkspaceID: "shared-mcp-workspace", OwnerKind: secrets.OwnerKindWorkspace, UsePolicy: secrets.UsePolicyCollaborators})
	require.NoError(t, err)
	_, err = f.h.taskSvc.PatchWorkspaceProfileSecretBindings(sharedMCPContext("owner"), "shared-mcp-workspace", []models.ProfileSecretBindingPatch{{SlotID: f.profile.EnvVars[0].WorkspaceSecretSlotID, ProfileKind: "executor", ProfileID: f.profile.ID, SecretID: replacement.ID, ExpectedRevision: 1}})
	require.NoError(t, err)
	restarted := f.newService()
	f.manager.SetSecretRuntimeResolver(restarted)
	f.h.taskSvc.SetWorkspaceProfileSecretAuthority(restarted)
	f.h.taskSvc.SetSharedSecretUseChecker(restarted.AuthorizeSharedSecretTaskUse)
	env, err := f.manager.ExecutorProfileEnvForSession(member, "slot-runtime-session", "")
	require.NoError(t, err)
	require.Equal(t, "synthetic-replacement-slot", env["TEAM_TOKEN"])
	oldUses, err := shared.ListSharedSecretUses(member, f.secretID, "shared-mcp-workspace", 10)
	require.NoError(t, err)
	require.NotEmpty(t, oldUses)
	policy := secrets.UsePolicyOwner
	_, err = f.service.UpdateWorkspaceSecret(sharedMCPContext("owner"), f.secretID, "shared-mcp-workspace", &secrets.UpdateSecretRequest{UsePolicy: &policy})
	require.NoError(t, err)
	require.ErrorIs(t, f.h.taskSvc.AuthorizeTaskPromptScope(member, "shared-mcp-task"), taskservice.ErrSharedSecretNotPermitted)
	require.ErrorIs(t, f.h.taskSvc.AuthorizeTaskScope(member, "shared-mcp-task", authz.ScopeSessionExec), taskservice.ErrSharedSecretNotPermitted)
	require.NoError(t, f.h.taskSvc.AuthorizeTaskAccess(member, "shared-mcp-task"))
	require.NoError(t, f.h.taskSvc.AuthorizeTaskScope(member, "shared-mcp-task", authz.ScopeSessionControl))
}

// @covers AC-WORKSPACES-PROFILE-SLOTS-002.2 AC-WORKSPACES-PROFILE-SLOTS-004.3
func TestWorkspaceProfileSlotNativeOrgBindingPreflightAndTerminal(t *testing.T) {
	f := newWorkspaceSlotRuntimeFixture(t)
	admin := authn.WithIdentity(t.Context(), authn.Identity{UserID: "owner", Role: authn.RoleAdmin})
	member := authn.WithIdentity(t.Context(), authn.Identity{UserID: "collaborator", Role: authn.RoleMember})
	central, err := f.service.Create(admin, &secrets.CreateSecretRequest{Name: "central-slot", Value: "synthetic-central-slot", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyOrg})
	require.NoError(t, err)
	_, err = f.service.GetOrgReference(admin, central.ID, "shared-mcp-workspace")
	require.NoError(t, err)
	_, err = f.h.taskSvc.PatchWorkspaceProfileSecretBindings(admin, "shared-mcp-workspace", []models.ProfileSecretBindingPatch{{SlotID: f.profile.EnvVars[0].WorkspaceSecretSlotID, ProfileKind: "executor", ProfileID: f.profile.ID, SecretID: central.ID, ExpectedRevision: 1}})
	require.NoError(t, err)
	f.createSession(t, "org-slot-session")
	require.NoError(t, f.manager.ValidateAutomationCredentialEnvironment(member, lifecycle.AutomationCredentialRequest{WorkspaceID: "shared-mcp-workspace", TaskID: "shared-mcp-task", AgentProfileID: f.agentProfileID, ExecutorProfileID: f.profile.ID}))
	shared := f.store.(secrets.SharedSecretStore)
	uses, err := shared.SharedSecretUsesForTask(member, "shared-mcp-task")
	require.NoError(t, err)
	require.Empty(t, uses)
	env, err := f.manager.ExecutorProfileEnvForSession(member, "org-slot-session", "")
	require.NoError(t, err)
	require.Equal(t, "synthetic-central-slot", env["TEAM_TOKEN"])
	uses, err = shared.SharedSecretUsesForTask(member, "shared-mcp-task")
	require.NoError(t, err)
	require.Len(t, uses, 1)
	require.Equal(t, central.ID, uses[0].SecretID)
	require.Equal(t, secrets.OwnerKindOrg, uses[0].OwnerKind)
	policy := secrets.AccessPolicyAdminsOnly
	_, err = f.service.UpdateOrgSecret(admin, central.ID, &secrets.UpdateSecretRequest{AccessPolicy: &policy})
	require.NoError(t, err)
	_, err = f.manager.ExecutorProfileEnvForSession(member, "org-slot-session", "")
	require.Error(t, err)
	require.NotContains(t, err.Error(), "synthetic-central-slot")
}
