package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
)

type profileBindingFixture struct {
	service    *Service
	repository *sqliterepo.Repository
	secrets    *secrets.Service
	store      secrets.SecretStore
	profile    *models.ExecutorProfile
	owner      context.Context
	member     context.Context
}

func newProfileBindingFixture(t *testing.T) *profileBindingFixture {
	t.Helper()
	database, _ := serviceTestSQLiteTemplate.Open(t)
	database.SetMaxOpenConns(4)
	repository := sqliterepo.NewWithInitializedDB(database, database, nil)
	log := accessTestLogger(t)
	eventBus := NewMockEventBus()
	t.Cleanup(eventBus.Close)
	service := NewService(Repos{Workspaces: repository, Executors: repository, Tasks: repository}, eventBus, log, RepositoryDiscoveryConfig{})
	crypto, err := secrets.NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	store, closeStore, err := secrets.Provide(database, database, crypto)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeStore()) })
	secretService := secrets.NewService(secrets.NewUserVisibleStore(store), log)
	secretService.SetAuthEnabled(func() bool { return true })
	secretService.SetSharedSecretAuthority(func(ctx context.Context, workspace, user string) (authz.Decision, error) {
		if user != "" {
			ctx = authn.WithIdentity(ctx, authn.Identity{UserID: user, Role: authn.RoleMember})
		}
		return service.WorkspaceDecisionByID(ctx, workspace)
	})
	service.SetSecretStore(secrets.NewUserVisibleStore(store))
	service.SetWorkspaceProfileSecretAuthority(secretService)
	owner := authn.WithIdentity(t.Context(), authn.Identity{UserID: "owner", Role: authn.RoleMember})
	member := authn.WithIdentity(t.Context(), authn.Identity{UserID: "member", Role: authn.RoleMember})
	require.NoError(t, repository.CreateWorkspace(owner, &models.Workspace{ID: "slot-workspace", Name: "Slots", OwnerID: "owner"}))
	require.NoError(t, repository.CreateWorkspace(owner, &models.Workspace{ID: "foreign-workspace", Name: "Foreign", OwnerID: "foreign"}))
	require.NoError(t, repository.UpsertWorkspaceMember(owner, &models.WorkspaceMember{WorkspaceID: "slot-workspace", UserID: "member", Role: "collaborator", AddedBy: "owner"}))
	executor := &models.Executor{ID: "slot-local", Name: "Local", Type: models.ExecutorTypeLocal}
	require.NoError(t, repository.CreateExecutor(owner, executor))
	yes := true
	profile, err := service.CreateExecutorProfile(owner, &CreateExecutorProfileRequest{ExecutorID: executor.ID, Name: "Inputs", EnvVars: []models.ProfileEnvVar{{Key: "TEAM_TOKEN", WorkspaceProvided: &yes}, {Key: "OTHER_TOKEN", WorkspaceProvided: &yes}}})
	require.NoError(t, err)
	return &profileBindingFixture{service: service, repository: repository, secrets: secretService, store: store, profile: profile, owner: owner, member: member}
}

func (f *profileBindingFixture) patch(index int, secret string, revision int64) models.ProfileSecretBindingPatch {
	return models.ProfileSecretBindingPatch{ProfileKind: "executor", ProfileID: f.profile.ID, SlotID: f.profile.EnvVars[index].WorkspaceSecretSlotID, SecretID: secret, ExpectedRevision: revision}
}

func (f *profileBindingFixture) shared(t *testing.T, name string) string {
	t.Helper()
	item, err := f.secrets.Create(f.owner, &secrets.CreateSecretRequest{Name: name, Value: "synthetic-" + name, Scope: secrets.ScopeWorkspace, WorkspaceID: "slot-workspace", OwnerKind: secrets.OwnerKindWorkspace, UsePolicy: secrets.UsePolicyCollaborators})
	require.NoError(t, err)
	return item.ID
}

// @covers AC-WORKSPACES-PROFILE-SLOTS-001.2 AC-WORKSPACES-PROFILE-SLOTS-004.1
func TestWorkspaceProfileBindingsNativeAuthority(t *testing.T) {
	f := newProfileBindingFixture(t)
	id := f.shared(t, "shared")
	saved, err := f.repository.GetExecutorProfile(f.owner, f.profile.ID)
	require.NoError(t, err)
	require.NotEmpty(t, saved.EnvVars[0].WorkspaceSecretSlotID)
	require.Nil(t, saved.EnvVars[0].WorkspaceProvided)
	patch := []models.ProfileSecretBindingPatch{f.patch(0, id, 0)}
	_, err = f.service.PatchWorkspaceProfileSecretBindings(f.member, "slot-workspace", patch)
	require.Error(t, err)
	_, err = f.service.PatchWorkspaceProfileSecretBindings(f.owner, "foreign-workspace", patch)
	require.Error(t, err)
	_, err = f.service.PatchWorkspaceProfileSecretBindings(f.owner, "slot-workspace", patch)
	require.NoError(t, err)
	resolved, err := f.service.ResolveWorkspaceProfileSecret(f.member, "slot-workspace", patch[0].SlotID)
	require.NoError(t, err)
	require.Equal(t, id, resolved)
	_, err = f.service.ResolveWorkspaceProfileSecret(f.member, "foreign-workspace", patch[0].SlotID)
	require.Error(t, err)
	views, err := f.service.ListWorkspaceProfileSecretSlots(f.member, "slot-workspace")
	require.NoError(t, err)
	for _, view := range views {
		require.False(t, view.CanManage)
		require.Empty(t, view.SecretID)
	}
	personal, err := f.secrets.Create(f.owner, &secrets.CreateSecretRequest{Name: "personal", Value: "synthetic-personal"})
	require.NoError(t, err)
	_, err = f.service.PatchWorkspaceProfileSecretBindings(f.owner, "slot-workspace", []models.ProfileSecretBindingPatch{f.patch(1, personal.ID, 0)})
	require.Error(t, err)
	other, err := f.secrets.Create(authn.WithIdentity(t.Context(), authn.Identity{UserID: "foreign"}), &secrets.CreateSecretRequest{Name: "foreign-shared", Value: "synthetic-foreign", Scope: secrets.ScopeWorkspace, WorkspaceID: "foreign-workspace", OwnerKind: secrets.OwnerKindWorkspace})
	require.NoError(t, err)
	_, err = f.service.PatchWorkspaceProfileSecretBindings(f.owner, "slot-workspace", []models.ProfileSecretBindingPatch{f.patch(1, other.ID, 0)})
	require.Error(t, err)
	binding, err := f.repository.GetProfileSecretBinding(f.owner, "slot-workspace", patch[0].SlotID)
	require.NoError(t, err)
	require.Equal(t, id, binding.SecretID)
	require.Equal(t, int64(1), binding.Revision)
}

// @covers AC-WORKSPACES-PROFILE-SLOTS-001.3 AC-WORKSPACES-PROFILE-SLOTS-004.3
func TestWorkspaceProfileBindingsStaleBatchAndDeclarationReplacement(t *testing.T) {
	f := newProfileBindingFixture(t)
	first, second := f.shared(t, "first"), f.shared(t, "second")
	_, err := f.service.PatchWorkspaceProfileSecretBindings(f.owner, "slot-workspace", []models.ProfileSecretBindingPatch{f.patch(0, first, 0), f.patch(1, first, 0)})
	require.NoError(t, err)
	_, err = f.service.PatchWorkspaceProfileSecretBindings(f.owner, "slot-workspace", []models.ProfileSecretBindingPatch{f.patch(0, second, 1), f.patch(1, second, 0)})
	require.ErrorIs(t, err, models.ErrProfileSecretBindingConflict)
	var conflict *models.ProfileSecretBindingError
	require.ErrorAs(t, err, &conflict)
	require.Equal(t, f.patch(1, "", 0).SlotID, conflict.SlotID)
	binding, err := f.repository.GetProfileSecretBinding(f.owner, "slot-workspace", f.patch(0, "", 0).SlotID)
	require.NoError(t, err)
	require.Equal(t, first, binding.SecretID)
	require.Equal(t, int64(1), binding.Revision)
	_, err = f.service.PatchWorkspaceProfileSecretBindings(f.owner, "slot-workspace", []models.ProfileSecretBindingPatch{f.patch(0, "", 1)})
	require.NoError(t, err)
	binding, err = f.repository.GetProfileSecretBinding(f.owner, "slot-workspace", binding.SlotID)
	require.NoError(t, err)
	require.Empty(t, binding.SecretID)
	require.Equal(t, int64(2), binding.Revision)
	_, err = f.service.ResolveWorkspaceProfileSecret(f.member, "slot-workspace", binding.SlotID)
	require.Error(t, err)
	_, err = f.service.PatchWorkspaceProfileSecretBindings(f.owner, "slot-workspace", []models.ProfileSecretBindingPatch{f.patch(0, second, 2)})
	require.NoError(t, err)
	yes := true
	replacement := []models.ProfileEnvVar{{Key: "TEAM_TOKEN", WorkspaceProvided: &yes}}
	profile, err := f.service.UpdateExecutorProfile(f.owner, f.profile.ID, &UpdateExecutorProfileRequest{EnvVars: replacement, RemovedWorkspaceSecretSlotIDs: []string{f.profile.EnvVars[1].WorkspaceSecretSlotID}})
	require.NoError(t, err)
	require.NotEqual(t, binding.SlotID, profile.EnvVars[0].WorkspaceSecretSlotID)
	_, err = f.service.ResolveWorkspaceProfileSecret(f.member, "slot-workspace", binding.SlotID)
	require.Error(t, err)
	_, err = f.service.ResolveWorkspaceProfileSecret(f.member, "slot-workspace", profile.EnvVars[0].WorkspaceSecretSlotID)
	require.Error(t, err)
	_, err = f.service.PatchWorkspaceProfileSecretBindings(f.owner, "slot-workspace", []models.ProfileSecretBindingPatch{f.patch(0, first, 3)})
	require.ErrorIs(t, err, models.ErrProfileSecretBindingConflict)
}
