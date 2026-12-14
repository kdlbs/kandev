package backendapp

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/registry"
	runtimeenv "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/environment"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	settingsstore "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/store"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/automation"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-WORKSPACES-ORG-SECRETS-004.3
func TestOrgSecretAutomationNativePersonalChoiceRepair(t *testing.T) {
	f := newSharedMCPFixture(t)
	creator := authn.WithIdentity(t.Context(), authn.Identity{UserID: "collaborator", Role: authn.RoleMember})
	admin := authn.WithIdentity(t.Context(), authn.Identity{UserID: "owner", Role: authn.RoleAdmin})
	source, err := f.service.Create(creator, &secrets.CreateSecretRequest{Name: "original-default", Value: "synthetic-original"})
	require.NoError(t, err)
	replacement, err := f.service.Create(creator, &secrets.CreateSecretRequest{Name: "creator-replacement", Value: "synthetic-personal-replacement"})
	require.NoError(t, err)
	central, err := f.service.Create(admin, &secrets.CreateSecretRequest{Name: "central-default", Value: "synthetic-central", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyAdminsOnly})
	require.NoError(t, err)
	profiles, closeProfiles, err := settingsstore.Provide(f.h.db, f.h.db, f.log)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeProfiles()) })
	agent := agents.NewMockAgentWithID("org-choice-agent", "Mock choice", "Mock choice")
	agent.SetEnabled(true)
	require.NoError(t, profiles.CreateAgent(creator, &settingsmodels.Agent{ID: agent.ID(), Name: agent.ID()}))
	profile := &settingsmodels.AgentProfile{ID: "org-choice-profile", AgentID: agent.ID(), Name: "Choice profile", EnvVars: []models.ProfileEnvVar{{Key: "SERVICE_KEY", SecretID: source.ID}}}
	require.NoError(t, profiles.CreateAgentProfile(creator, profile))
	executorProfile := &models.ExecutorProfile{ID: "org-choice-executor-profile", ExecutorID: "org-choice-executor", Name: "Local", EnvVars: []models.ProfileEnvVar{{Key: "EXECUTOR_KEY", SecretID: source.ID}}}
	require.NoError(t, f.h.taskRepo.CreateExecutor(creator, &models.Executor{ID: executorProfile.ExecutorID, Name: "Local choice", Type: models.ExecutorTypeLocal}))
	require.NoError(t, f.h.taskRepo.CreateExecutorProfile(creator, executorProfile))
	reg := registry.NewRegistry(f.log)
	require.NoError(t, reg.Register(agent))
	server := newManagedGoCacheAgentCtlServer(t)
	backend := &managedGoCacheExecutorBackend{serverURL: server.URL(), log: f.log}
	executors := lifecycle.NewExecutorRegistry(f.log)
	executors.Register(backend)
	manager := lifecycle.NewManager(reg, nil, executors, nil, lifecycle.NewStoreProfileResolver(profiles, reg), nil, lifecycle.ExecutorFallbackWarn, t.TempDir(), f.log)
	t.Cleanup(func() { require.NoError(t, manager.Stop()) })
	manager.SetSecretStore(f.store)
	manager.SetSecretRuntimeResolver(f.service)
	manager.SetAgentProfileReader(profiles)
	manager.SetExecutorProfileReader(f.h.taskRepo)
	manager.SetExecutorRunningWriter(f.h.taskRepo)
	store, err := automation.NewStore(f.h.db, f.h.db)
	require.NoError(t, err)
	service := automation.NewService(store, nil, f.log)
	service.SetWorkspaceAuthorizer(f.h.taskSvc.AuthorizeWorkspaceAccess)
	validator := lifecycleAutomationCredentialValidator{manager: manager, service: service, prepareCreator: func(ctx context.Context, workspaceID, userID, _ string) (context.Context, error) {
		require.Equal(t, "shared-mcp-workspace", workspaceID)
		require.Equal(t, "collaborator", userID)
		return authn.WithIdentity(ctx, authn.Identity{UserID: userID, Role: authn.RoleMember}), nil
	}}
	service.SetPersonalCredentialBindingValidator(validator)
	service.SetCredentialValidator(validator)
	bindings := lifecycleAutomationCredentialBindingReader{service: service}
	manager.SetAutomationCredentialBindingReader(bindings)
	definition := &automation.Automation{WorkspaceID: "shared-mcp-workspace", CreatedByUserID: "collaborator", Name: "Native choice", AgentProfileID: profile.ID, ExecutorProfileID: executorProfile.ID, TaskMode: automation.TaskModeAutomationRun, RepositoryMode: automation.RepositoryModeNone, ContinuationPolicy: automation.ContinuationPolicyNewTask}
	require.NoError(t, store.CreateAutomation(creator, definition))
	input := []automation.PersonalCredentialBindingInput{{ProfileID: profile.ID, Key: "SERVICE_KEY", SecretID: replacement.ID}, {ProfileID: executorProfile.ID, Key: "EXECUTOR_KEY", SecretID: replacement.ID}}
	_, err = service.UpdateAutomation(creator, definition.ID, &automation.UpdateAutomationRequest{PersonalCredentialBindings: &input})
	require.NoError(t, err)
	reloaded, err := store.GetAutomation(creator, definition.ID)
	require.NoError(t, err)
	require.Len(t, reloaded.CredentialChoices, 2)
	require.Equal(t, source.ID, reloaded.CredentialChoices[0].SourceSecretID)
	run := &automation.AutomationRun{AutomationID: definition.ID, TaskID: "shared-mcp-task", TriggerType: automation.TriggerTypeManual, Status: automation.RunStatusTriggered}
	require.NoError(t, store.CreateRun(creator, run))
	accepted, err := bindings.ResolveAutomationCredentialBindings(creator, run.TaskID, definition.ID, run.ID)
	require.NoError(t, err)
	request := lifecycle.AutomationCredentialRequest{WorkspaceID: definition.WorkspaceID, TaskID: run.TaskID, AgentProfileID: profile.ID, ExecutorProfileID: executorProfile.ID, CredentialBindings: accepted}
	require.NoError(t, manager.ValidateAutomationCredentialEnvironment(creator, request))
	profile.EnvVars[0].SecretID = central.ID
	require.NoError(t, profiles.UpdateAgentProfile(creator, profile))
	executorProfile.EnvVars[0].SecretID = central.ID
	require.NoError(t, f.h.taskRepo.UpdateExecutorProfile(creator, executorProfile))
	require.ErrorIs(t, manager.ValidateAutomationCredentialEnvironment(creator, request), lifecycle.ErrAutomationCredentialUnavailable)
	_, err = service.UpdateAutomation(creator, definition.ID, &automation.UpdateAutomationRequest{PersonalCredentialBindings: &input})
	require.NoError(t, err)
	repaired, err := store.GetAutomation(creator, definition.ID)
	require.NoError(t, err)
	require.Equal(t, central.ID, repaired.CredentialChoices[0].SourceSecretID)
	require.Equal(t, replacement.ID, repaired.CredentialChoices[0].SecretID)
	run = &automation.AutomationRun{AutomationID: definition.ID, TaskID: "shared-mcp-task", TriggerType: automation.TriggerTypeManual, Status: automation.RunStatusTriggered}
	require.NoError(t, store.CreateRun(creator, run))
	accepted, err = bindings.ResolveAutomationCredentialBindings(creator, run.TaskID, definition.ID, run.ID)
	require.NoError(t, err)
	require.Equal(t, central.ID, accepted[0].SourceSecretID)
	personalReader, ok := any(bindings).(interface {
		ResolveAutomationPersonalCredentialBindings(context.Context, string, string, string) ([]lifecycle.AutomationCredentialBinding, error)
	})
	require.True(t, ok, "recovery must read the native personal snapshot without resolving repository grants")
	personalBindings, readErr := personalReader.ResolveAutomationPersonalCredentialBindings(creator, run.TaskID, definition.ID, run.ID)
	require.NoError(t, readErr)
	require.Equal(t, accepted, personalBindings)
	request.CredentialBindings = accepted
	require.NoError(t, manager.ValidateAutomationCredentialEnvironment(creator, request), "creator cannot use the overridden admins-only default")
	rotated := "synthetic-central-rotated"
	_, err = f.service.UpdateOrgSecret(admin, central.ID, &secrets.UpdateSecretRequest{Value: &rotated})
	require.NoError(t, err)
	require.NoError(t, manager.ValidateAutomationCredentialEnvironment(creator, request), "same-ID source rotation preserves the explicit personal choice")
	require.NoError(t, f.h.taskRepo.SetTaskMetadataKey(creator, run.TaskID, "automation_id", definition.ID))
	require.NoError(t, f.h.taskRepo.SetTaskMetadataKey(creator, run.TaskID, models.MetaKeyAutomationRunID, run.ID))
	require.NoError(t, f.h.taskRepo.CreateTaskSession(creator, &models.TaskSession{ID: "org-choice-session", TaskID: run.TaskID, AgentProfileID: profile.ID, ExecutorProfileID: executorProfile.ID, State: models.TaskSessionStateCreated}))
	execution, err := manager.Launch(creator, &lifecycle.LaunchRequest{WorkspaceID: definition.WorkspaceID, TaskID: run.TaskID, SessionID: "org-choice-session", AgentProfileID: profile.ID, ExecutorType: string(models.ExecutorTypeLocal), WorkspacePath: t.TempDir(), EnvironmentResolutionRequired: true, EnvironmentDefinitions: []runtimeenv.Definition{{Key: "EXECUTOR_KEY", SecretID: central.ID, Origin: runtimeenv.OriginExecutorProfile}}, Metadata: map[string]interface{}{"automation_id": definition.ID, "automation_run_id": run.ID, "agent_profile_id": profile.ID, "executor_profile_id": executorProfile.ID, "env_secret_id_EXECUTOR_KEY": central.ID}})
	require.NoError(t, err)
	require.Eventually(t, execution.IsAgentctlReady, 5*time.Second, 10*time.Millisecond)
	snapshot, ok := backend.SnapshotForSession("org-choice-session")
	require.True(t, ok, "normal launch must reach the actual executor create request")
	require.Equal(t, "synthetic-personal-replacement", snapshot.env["SERVICE_KEY"])
	require.Equal(t, "synthetic-personal-replacement", snapshot.env["EXECUTOR_KEY"])
	require.Equal(t, central.ID, snapshot.metadata["env_secret_id_EXECUTOR_KEY"], "durable metadata preserves the profile source for recovery fencing")
	running, err := f.h.taskRepo.GetExecutorRunningBySessionID(creator, "org-choice-session")
	require.NoError(t, err)
	require.NotNil(t, running)
	require.Equal(t, central.ID, running.Metadata["env_secret_id_EXECUTOR_KEY"])
	require.NotContains(t, running.Metadata, models.MetaKeyAutomationRunID)
	task, err := f.h.taskRepo.GetTask(creator, run.TaskID)
	require.NoError(t, err)
	require.Equal(t, run.ID, task.Metadata[models.MetaKeyAutomationRunID])
	terminalEnv, err := manager.ExecutorProfileEnvForSession(creator, "org-choice-session", "")
	require.NoError(t, err)
	require.Equal(t, "synthetic-personal-replacement", terminalEnv["EXECUTOR_KEY"], "restart and terminal inherit the native saved choice")
	uses, err := f.store.(secrets.SharedSecretStore).SharedSecretUsesForTask(creator, run.TaskID)
	require.NoError(t, err)
	require.Empty(t, uses, "overridden org default must not be delivered or recorded")
}
