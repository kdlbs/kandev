package backendapp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/automation"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

// @covers AC-WORKSPACES-PROFILE-SLOTS-002.1 AC-WORKSPACES-PROFILE-SLOTS-002.4
func TestWorkspaceProfileSlotsNativeSearchAndDataIsolation(t *testing.T) {
	f := newWorkspaceSlotRuntimeFixture(t)
	owner, member := sharedMCPContext("owner"), sharedMCPContext("collaborator")
	search, err := f.h.taskRepo.GetWorkspace(owner, "shared-mcp-workspace")
	require.NoError(t, err)
	search.Name = "Search"
	require.NoError(t, f.h.taskRepo.UpdateWorkspace(owner, search))
	require.NoError(t, f.h.taskRepo.CreateWorkspace(owner, &models.Workspace{ID: "data-slot-workspace", Name: "Data", OwnerID: "owner"}))
	require.NoError(t, f.h.taskRepo.UpsertWorkspaceMember(owner, &models.WorkspaceMember{WorkspaceID: "data-slot-workspace", UserID: "collaborator", Role: "collaborator", AddedBy: "owner"}))
	data, err := f.service.Create(owner, &secrets.CreateSecretRequest{Name: "DATA_TOKEN", Value: "synthetic-data-token-B", Scope: secrets.ScopeWorkspace, WorkspaceID: "data-slot-workspace", OwnerKind: secrets.OwnerKindWorkspace, UsePolicy: secrets.UsePolicyCollaborators})
	require.NoError(t, err)
	_, err = f.h.taskSvc.PatchWorkspaceProfileSecretBindings(owner, "data-slot-workspace", []models.ProfileSecretBindingPatch{{SlotID: f.profile.EnvVars[0].WorkspaceSecretSlotID, ProfileKind: "executor", ProfileID: f.profile.ID, SecretID: data.ID}})
	require.NoError(t, err)
	require.NoError(t, f.h.taskRepo.CreateTask(owner, &models.Task{ID: "data-slot-task", WorkspaceID: "data-slot-workspace", Title: "Data credentials", State: "created", Priority: "medium"}))
	f.createSessionForTask(t, "shared-mcp-task", "search-slot-session")
	_, err = f.launch(t, member, "search-slot-session")
	require.NoError(t, err)
	f.backend.expected = "synthetic-data-token-B"
	f.createSessionForTask(t, "data-slot-task", "data-slot-session")
	_, err = f.launch(t, member, "data-slot-session")
	require.NoError(t, err)
	searchSnapshot, ok := f.backend.SnapshotForSession("search-slot-session")
	require.True(t, ok)
	dataSnapshot, ok := f.backend.SnapshotForSession("data-slot-session")
	require.True(t, ok)
	require.Equal(t, "shared-mcp-private-value", searchSnapshot.env["TEAM_TOKEN"])
	require.Equal(t, "synthetic-data-token-B", dataSnapshot.env["TEAM_TOKEN"])
	require.Equal(t, searchSnapshot.metadata["executor_profile_id"], dataSnapshot.metadata["executor_profile_id"])
	require.Equal(t, 2, f.backend.CreateCount(), "both children verified their distinct expected credential")
	var personal int
	require.NoError(t, f.h.db.Get(&personal, `SELECT COUNT(*) FROM secrets WHERE owner_kind='user'`))
	require.Zero(t, personal)
	shared := f.store.(secrets.SharedSecretStore)
	for _, entry := range []struct{ task, secret, workspace string }{{"shared-mcp-task", f.secretID, "shared-mcp-workspace"}, {"data-slot-task", data.ID, "data-slot-workspace"}} {
		uses, err := shared.SharedSecretUsesForTask(member, entry.task)
		require.NoError(t, err)
		require.Len(t, uses, 1)
		require.Equal(t, entry.secret, uses[0].SecretID)
		require.Equal(t, entry.workspace, uses[0].WorkspaceID)
		require.Equal(t, "collaborator", uses[0].ActorUserID)
	}
}

func newWorkspaceSlotAutomation(t *testing.T, f *workspaceSlotRuntimeFixture) (*automation.Service, *automation.Store) {
	t.Helper()
	f.h.taskSvc.SetExecutorIdentityResolver(func(_ context.Context, id string) (authn.Identity, bool) {
		return authn.Identity{UserID: id, Role: authn.RoleMember}, id == "collaborator" || id == "owner"
	})
	store, err := automation.NewStore(f.h.db, f.h.db)
	require.NoError(t, err)
	service := automation.NewService(store, nil, f.log)
	service.SetWorkspaceAuthorizer(f.h.taskSvc.AuthorizeWorkspaceAccess)
	service.SetExecutorContext(f.h.taskSvc.PrepareAutonomousExecutor)
	validator := lifecycleAutomationCredentialValidator{manager: f.manager, service: service, prepareCreator: f.h.taskSvc.PrepareAutomationCredentialActorContext}
	service.SetPersonalCredentialBindingValidator(validator)
	service.SetCredentialValidator(validator)
	f.manager.SetAutomationCredentialBindingReader(lifecycleAutomationCredentialBindingReader{service: service})
	return service, store
}

// @covers AC-WORKSPACES-PROFILE-SLOTS-003.1 AC-WORKSPACES-PROFILE-SLOTS-003.2
func TestWorkspaceProfileSlotsNativeAutomationCreatorRemovesPersonalChoice(t *testing.T) {
	f := newWorkspaceSlotRuntimeFixture(t)
	creator := authn.WithIdentity(t.Context(), authn.Identity{UserID: "collaborator", Role: authn.RoleMember})
	source, err := f.service.Create(creator, &secrets.CreateSecretRequest{Name: "profile-default", Value: "synthetic-default"})
	require.NoError(t, err)
	personal, err := f.service.Create(creator, &secrets.CreateSecretRequest{Name: "saved-choice", Value: "synthetic-private-choice"})
	require.NoError(t, err)
	no, yes := false, true
	_, err = f.h.taskSvc.UpdateExecutorProfile(creator, f.profile.ID, &taskservice.UpdateExecutorProfileRequest{EnvVars: []models.ProfileEnvVar{{Key: "TEAM_TOKEN", SecretID: source.ID, WorkspaceProvided: &no}}})
	require.NoError(t, err)
	service, store := newWorkspaceSlotAutomation(t, f)
	disabled := false
	definition, err := service.CreateAutomation(creator, &automation.CreateAutomationRequest{WorkspaceID: "shared-mcp-workspace", Name: "Workspace slot creator", AgentProfileID: f.agentProfileID, ExecutorProfileID: f.profile.ID, TaskMode: automation.TaskModeAutomationRun, RepositoryMode: automation.RepositoryModeNone, ContinuationPolicy: automation.ContinuationPolicyNewTask, Enabled: &disabled, PersonalCredentialBindings: []automation.PersonalCredentialBindingInput{{ProfileID: f.profile.ID, Key: "TEAM_TOKEN", SecretID: personal.ID}}})
	require.NoError(t, err)
	saved, err := store.GetAutomation(creator, definition.ID)
	require.NoError(t, err)
	require.Len(t, saved.CredentialChoices, 1)
	require.Equal(t, "collaborator", saved.CreatedByUserID)
	slotProfile, err := f.h.taskSvc.UpdateExecutorProfile(creator, f.profile.ID, &taskservice.UpdateExecutorProfileRequest{EnvVars: []models.ProfileEnvVar{{Key: "TEAM_TOKEN", WorkspaceProvided: &yes}}})
	require.NoError(t, err)
	_, err = f.h.taskSvc.PatchWorkspaceProfileSecretBindings(sharedMCPContext("owner"), "shared-mcp-workspace", []models.ProfileSecretBindingPatch{{SlotID: slotProfile.EnvVars[0].WorkspaceSecretSlotID, ProfileKind: "executor", ProfileID: f.profile.ID, SecretID: f.secretID}})
	require.NoError(t, err)
	require.Error(t, service.EnableAutomation(creator, definition.ID), "saved personal choice cannot silently win over or disappear behind workspace source")
	require.Zero(t, f.backend.CreateCount())
	empty := []automation.PersonalCredentialBindingInput{}
	_, err = service.UpdateAutomation(creator, definition.ID, &automation.UpdateAutomationRequest{PersonalCredentialBindings: &empty})
	require.NoError(t, err)
	require.NoError(t, service.EnableAutomation(creator, definition.ID))
	saved, err = store.GetAutomation(creator, definition.ID)
	require.NoError(t, err)
	require.Empty(t, saved.CredentialChoices)
	run := &automation.AutomationRun{AutomationID: definition.ID, TaskID: "shared-mcp-task", TriggerType: automation.TriggerTypeManual, Status: automation.RunStatusTriggered}
	require.NoError(t, store.CreateRun(creator, run))
	require.NoError(t, f.h.taskRepo.SetTaskMetadataKey(creator, run.TaskID, "automation_id", definition.ID))
	require.NoError(t, f.h.taskRepo.SetTaskMetadataKey(creator, run.TaskID, models.MetaKeyAutomationRunID, run.ID))
	f.createSessionForTask(t, run.TaskID, "slot-automation-session")
	_, err = f.launch(t, creator, "slot-automation-session")
	require.NoError(t, err)
	snapshot, ok := f.backend.SnapshotForSession("slot-automation-session")
	require.True(t, ok)
	require.Equal(t, "shared-mcp-private-value", snapshot.env["TEAM_TOKEN"])
	require.NotEqual(t, "synthetic-private-choice", snapshot.env["TEAM_TOKEN"])
	uses, err := f.store.(secrets.SharedSecretStore).SharedSecretUsesForTask(creator, run.TaskID)
	require.NoError(t, err)
	require.Len(t, uses, 1)
	require.Equal(t, "collaborator", uses[0].ActorUserID)
	require.Equal(t, run.ID, uses[0].AutomationRunID)
	require.Equal(t, "slot-automation-session", uses[0].SessionID)
	require.Equal(t, f.secretID, uses[0].SecretID)
}
