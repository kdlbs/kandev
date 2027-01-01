package backendapp

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/automation"
	"github.com/kandev/kandev/internal/orchestrator"
	orchestratorexecutor "github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

func backgroundSlotServices(
	t *testing.T,
	f *workspaceSlotRuntimeFixture,
	managerClients ...orchestratorexecutor.AgentManagerClient,
) (*automation.Service, *orchestrator.Service) {
	t.Helper()
	events := f.events
	store, err := automation.NewStore(f.h.db, f.h.db)
	require.NoError(t, err)
	automated := automation.NewService(store, events, f.log)
	automated.SetWorkspaceAuthorizer(f.h.taskSvc.AuthorizeWorkspaceAccess)
	automated.SetExecutorContext(f.h.taskSvc.PrepareAutonomousExecutor)
	validator := lifecycleAutomationCredentialValidator{manager: f.manager, service: automated, prepareCreator: f.h.taskSvc.PrepareAutomationCredentialActorContext}
	automated.SetCredentialValidator(validator)
	automated.SetPersonalCredentialBindingValidator(validator)
	f.manager.SetAutomationCredentialBindingReader(lifecycleAutomationCredentialBindingReader{service: automated})
	managerClient := orchestratorexecutor.AgentManagerClient(f.adapter)
	if len(managerClients) > 0 && managerClients[0] != nil {
		managerClient = managerClients[0]
	}
	service := orchestrator.NewService(orchestrator.DefaultServiceConfig(), events, managerClient, &taskRepositoryAdapter{repo: f.h.taskRepo, svc: f.h.taskSvc}, f.h.taskRepo, nil, nil, nil, f.log)
	service.SetTurnService(newTurnServiceAdapter(f.h.taskSvc))
	service.SetTaskEventPublisher(f.h.taskSvc)
	service.SetMessageCreator(&messageCreatorAdapter{svc: f.h.taskSvc, logger: f.log})
	service.SetReviewTaskCreator(&reviewTaskCreatorAdapter{svc: f.h.taskSvc})
	service.SetAutomationService(automated)
	service.SetExecutorAdmission(f.h.taskSvc.PrepareExecutorAdmission)
	service.SetAutonomousExecutorContext(f.h.taskSvc.PrepareAutonomousExecutor)
	require.NoError(t, service.Start(t.Context()))
	t.Cleanup(func() {
		if err := service.Stop(); err != nil {
			require.ErrorIs(t, err, orchestrator.ErrServiceNotRunning)
		}
	})
	return automated, service
}

func waitForWorkspaceSlotRunning(t *testing.T, f *workspaceSlotRuntimeFixture, sessionID string) {
	t.Helper()
	require.EventuallyWithT(t, func(collect *assert.CollectT) {
		session, err := f.h.taskRepo.GetTaskSession(t.Context(), sessionID)
		require.NoError(collect, err)
		assert.Equal(collect, models.TaskSessionStateRunning, session.State)
	}, 5*time.Second, 20*time.Millisecond, "session %s must finish startup", sessionID)
}

// @covers AC-WORKSPACES-PROFILE-SLOTS-003.1
func TestWorkspaceProfileSlotsBackgroundNativeDispatch(t *testing.T) {
	f := newWorkspaceSlotRuntimeFixture(t)
	f.h.taskSvc.SetExecutorIdentityResolver(func(_ context.Context, id string) (authn.Identity, bool) {
		return authn.Identity{UserID: id, Role: authn.RoleMember}, id == "collaborator" || id == "owner"
	})
	automated, dispatched := backgroundSlotServices(t, f)
	enabled := true
	definition, err := automated.CreateAutomation(sharedMCPContext("collaborator"), &automation.CreateAutomationRequest{WorkspaceID: "shared-mcp-workspace", Name: "Background slot dispatch", Prompt: "Check the workspace credential", AgentProfileID: f.agentProfileID, ExecutorProfileID: f.profile.ID, TaskMode: automation.TaskModeAutomationRun, RepositoryMode: automation.RepositoryModeNone, ContinuationPolicy: automation.ContinuationPolicyNewTask, Enabled: &enabled})
	require.NoError(t, err)
	result, err := automated.FireTrigger(context.Background(), definition.ID, "", automation.TriggerTypeManual, nil, automation.DedupBinding{})
	require.NoError(t, err)
	require.NotEmpty(t, result.RunID)
	var run *automation.AutomationRun
	require.Eventually(t, func() bool {
		run, err = automated.GetRun(sharedMCPContext("collaborator"), result.RunID)
		return err == nil && run != nil && run.SessionID != ""
	}, 10*time.Second, 20*time.Millisecond)
	require.NotEmpty(t, run.TaskID)
	waitForWorkspaceSlotRunning(t, f, run.SessionID)
	require.Equal(t, 1, f.backend.CreateCount())
	actor, err := f.h.taskRepo.GetTaskExecutorActor(t.Context(), run.TaskID)
	require.NoError(t, err)
	require.Equal(t, "collaborator", actor)
	uses, err := f.store.(secrets.SharedSecretStore).SharedSecretUsesForTask(t.Context(), run.TaskID)
	require.NoError(t, err)
	require.Len(t, uses, 1)
	require.Equal(t, "collaborator", uses[0].ActorUserID)
	require.Equal(t, run.ID, uses[0].AutomationRunID)
	initialUseID := uses[0].ID
	// Change only the creation template; the dispatched session keeps its selection.
	yes, disabled := true, false
	replacement, err := f.h.taskSvc.CreateExecutorProfile(sharedMCPContext("owner"), &taskservice.CreateExecutorProfileRequest{ExecutorID: f.profile.ExecutorID, Name: "Unbound future template", EnvVars: []models.ProfileEnvVar{{Key: "TEAM_TOKEN", WorkspaceProvided: &yes}}})
	require.NoError(t, err)
	_, err = automated.UpdateAutomation(sharedMCPContext("collaborator"), definition.ID, &automation.UpdateAutomationRequest{Enabled: &disabled, ExecutorProfileID: &replacement.ID})
	require.NoError(t, err)
	require.NoError(t, dispatched.Stop())
	require.NoError(t, f.manager.Stop())
	restartBackgroundSlotRuntime(t, f)
	restartedAutomation, recovered := backgroundSlotServices(t, f)
	require.Error(t, restartedAutomation.EnableAutomation(sharedMCPContext("collaborator"), definition.ID), "the changed creation template is unbound")
	response, err := recovered.RecoverSession(context.Background(), run.TaskID, run.SessionID, "resume")
	require.NoError(t, err)
	require.True(t, response.Success)
	require.Eventually(t, func() bool { return f.backend.CreateCount() == 2 }, 5*time.Second, 20*time.Millisecond)
	session, err := f.h.taskRepo.GetTaskSession(t.Context(), run.SessionID)
	require.NoError(t, err)
	require.Equal(t, f.profile.ID, session.ExecutorProfileID)
	require.NotEqual(t, replacement.ID, session.ExecutorProfileID)
	snapshot, ok := f.backend.SnapshotForSession(run.SessionID)
	require.True(t, ok)
	require.Equal(t, "shared-mcp-private-value", snapshot.env["TEAM_TOKEN"])
	uses, err = f.store.(secrets.SharedSecretStore).SharedSecretUsesForTask(t.Context(), run.TaskID)
	require.NoError(t, err)
	newUse := false
	for _, use := range uses {
		require.Equal(t, "collaborator", use.ActorUserID)
		if use.ID != initialUseID && use.SecretID == f.secretID && use.SessionID == run.SessionID && use.AutomationRunID == run.ID {
			newUse = true
		}
	}
	require.True(t, newUse, "resume must record its own delivery with the persisted automation actor and run")
	require.NoError(t, f.manager.StopAgent(sharedMCPContext("collaborator"), session.AgentExecutionID, true))
	policy := secrets.UsePolicyOwner
	_, err = f.service.UpdateWorkspaceSecret(sharedMCPContext("owner"), f.secretID, "shared-mcp-workspace", &secrets.UpdateSecretRequest{UsePolicy: &policy})
	require.NoError(t, err)
	_, err = recovered.RecoverSession(context.Background(), run.TaskID, run.SessionID, "resume")
	require.Error(t, err)
	require.Equal(t, 2, f.backend.CreateCount(), "revoked creator cannot reach the receiver")
}

func TestWorkspaceProfileSlotsTasklessAuthorizedWorkspace(t *testing.T) {
	f := newWorkspaceSlotRuntimeFixture(t)
	member := sharedMCPContext("collaborator")
	require.NoError(t, f.h.taskSvc.AuthorizeWorkspaceAccess(member, "shared-mcp-workspace"))
	admitted := lifecycle.WithSecretRuntimeContext(member, "shared-mcp-workspace", secrets.WorkspaceSecretUse{ActorUserID: "collaborator"})
	values, err := f.manager.ResolveUtilityProfileEnvironment(admitted, "slot-agent", f.profile.EnvVars)
	require.NoError(t, err)
	require.Equal(t, "shared-mcp-private-value", values["TEAM_TOKEN"])
	_, err = f.manager.ResolveUtilityProfileEnvironment(member, "slot-agent", f.profile.EnvVars)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "shared-mcp-private-value")
}

func restartBackgroundSlotRuntime(t *testing.T, f *workspaceSlotRuntimeFixture) {
	t.Helper()
	profiles, closeProfiles, err := settingsstore.Provide(f.h.db, f.h.db, f.log)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeProfiles()) })
	registry := f.adapter.registry
	executors := lifecycle.NewExecutorRegistry(f.log)
	executors.Register(f.backend)
	manager := lifecycle.NewManager(registry, f.events, executors, nil, lifecycle.NewStoreProfileResolver(profiles, registry), nil, lifecycle.ExecutorFallbackWarn, t.TempDir(), f.log)
	t.Cleanup(func() { require.NoError(t, manager.Stop()) })
	restarted := f.newService()
	f.service = restarted
	f.h.taskSvc.SetWorkspaceProfileSecretAuthority(restarted)
	f.h.taskSvc.SetSharedSecretUseChecker(restarted.AuthorizeSharedSecretTaskUse)
	manager.SetSecretStore(f.store)
	manager.SetSecretRuntimeResolver(restarted)
	manager.SetWorkspaceProfileSlotResolver(f.h.taskSvc.ResolveWorkspaceProfileSecret)
	manager.SetAgentProfileReader(profiles)
	manager.SetExecutorProfileReader(f.h.taskRepo)
	manager.SetExecutorRunningWriter(f.h.taskRepo)
	f.manager = manager
	f.adapter = newLifecycleAdapter(manager, registry, f.log)
}
