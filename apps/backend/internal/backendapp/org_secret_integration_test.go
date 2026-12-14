package backendapp

import (
	"context"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	settingsstore "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/store"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/mcpconfig"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	"github.com/stretchr/testify/require"
)

func TestOrgSecretMCPDeliveryRevocationAndDeletionAdmission(t *testing.T) {
	f := newSharedMCPFixture(t)
	admin := authn.WithIdentity(t.Context(), authn.Identity{UserID: "owner", Role: authn.RoleAdmin})
	member := authn.WithIdentity(t.Context(), authn.Identity{UserID: "collaborator", Role: authn.RoleMember})
	item, err := f.service.Create(admin, &secrets.CreateSecretRequest{Name: "central-portal", Value: "synthetic-org-portal", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyOrg})
	require.NoError(t, err)
	bindings := []mcpconfig.MCPSecretBinding{{InputName: "Authorization", SecretID: item.ID}}
	_, err = f.catalog.Update(admin, mcpconfig.UpdateDefinitionInput{WorkspaceID: f.definition.WorkspaceID, ID: f.definition.ID, ExpectedRevision: f.definition.Revision, SecretBindings: &bindings})
	require.NoError(t, err)
	f.h.taskSvc.SetOrgSecretAuthority(f.service)
	f.h.taskSvc.SetSharedSecretUseChecker(f.service.AuthorizeSharedSecretTaskUse)
	validate := f.resolutionContext()
	validate.ValidateOnly = true
	_, err = f.resolver.Resolve(member, validate, mcpconfig.Policy{AllowHTTP: true})
	require.NoError(t, err)
	shared := f.store.(secrets.SharedSecretStore)
	uses, err := shared.SharedSecretUsesForTask(t.Context(), "shared-mcp-task")
	require.NoError(t, err)
	require.Empty(t, uses)
	result, err := f.resolver.Resolve(member, f.resolutionContext(), mcpconfig.Policy{AllowHTTP: true})
	require.NoError(t, err)
	require.Equal(t, "synthetic-org-portal", result.Servers[0].Headers["Authorization"])
	uses, err = shared.SharedSecretUsesForTask(t.Context(), "shared-mcp-task")
	require.NoError(t, err)
	require.Len(t, uses, 1)
	require.Equal(t, secrets.OwnerKindOrg, uses[0].OwnerKind)
	require.Equal(t, "collaborator", uses[0].ActorUserID)
	require.Equal(t, "shared-mcp-workspace", uses[0].WorkspaceID)
	require.NoError(t, f.h.taskSvc.AuthorizeTaskPromptScope(member, "shared-mcp-task"))
	policy := secrets.AccessPolicyAdminsOnly
	_, err = f.service.UpdateOrgSecret(admin, item.ID, &secrets.UpdateSecretRequest{AccessPolicy: &policy})
	require.NoError(t, err)
	require.NoError(t, f.selections.Replace(admin, mcpconfig.SelectionScopeTask, "shared-mcp-workspace", "shared-mcp-task", nil))
	// Reconstruct authority over the same database; current selection is not exposure history.
	restarted := f.newService()
	f.h.taskSvc.SetOrgSecretAuthority(restarted)
	f.h.taskSvc.SetSharedSecretUseChecker(restarted.AuthorizeSharedSecretTaskUse)
	require.ErrorIs(t, f.h.taskSvc.AuthorizeTaskPromptScope(member, "shared-mcp-task"), taskservice.ErrSharedSecretNotPermitted)
	require.NoError(t, f.h.taskSvc.AuthorizeTaskAccess(member, "shared-mcp-task"))
	require.NoError(t, f.h.taskSvc.AuthorizeTaskPromptScope(admin, "shared-mcp-task"))
	require.NoError(t, f.service.DeleteOrgSecret(admin, item.ID, true))
	require.ErrorIs(t, f.h.taskSvc.AuthorizeTaskPromptScope(admin, "shared-mcp-task"), taskservice.ErrSharedSecretNotPermitted)
	require.ErrorIs(t, f.h.taskSvc.AuthorizeTaskScope(admin, "shared-mcp-task", authz.ScopeSessionExec), taskservice.ErrSharedSecretNotPermitted)
	require.NoError(t, f.h.taskSvc.AuthorizeTaskScope(admin, "shared-mcp-task", authz.ScopeSessionControl))
	require.NoError(t, f.h.taskSvc.AuthorizeTaskAccess(admin, "shared-mcp-task"))
	restarted.SetAuthEnabled(func() bool { return false })
	synthetic := authn.WithIdentity(t.Context(), authn.Identity{UserID: "local", Synthetic: true, Role: authn.RoleAdmin})
	require.ErrorIs(t, f.h.taskSvc.AuthorizeTaskPromptScope(synthetic, "shared-mcp-task"), taskservice.ErrSharedSecretNotPermitted)
	require.ErrorIs(t, f.h.taskSvc.AuthorizeTaskScope(synthetic, "shared-mcp-task", authz.ScopeSessionExec), taskservice.ErrSharedSecretNotPermitted)
	require.NoError(t, f.h.taskSvc.AuthorizeTaskScope(synthetic, "shared-mcp-task", authz.ScopeSessionControl))
	require.NoError(t, f.h.taskSvc.AuthorizeTaskAccess(synthetic, "shared-mcp-task"))
}

func TestOrgSecretNativeProfileAndRepositoryReferenceUpdates(t *testing.T) {
	f := newSharedMCPFixture(t)
	ctx := authn.WithIdentity(t.Context(), authn.Identity{UserID: "owner", Role: authn.RoleAdmin})
	item, err := f.service.Create(ctx, &secrets.CreateSecretRequest{Name: "references", Value: "synthetic-ref", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyOrg})
	require.NoError(t, err)
	profiles, closeProfiles, err := settingsstore.Provide(f.h.db, f.h.db, f.log)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeProfiles()) })
	f.h.taskSvc.SetOrgSecretAuthority(f.service)
	f.h.taskSvc.SetSecretStore(secrets.NewUserVisibleStore(f.store))
	require.NoError(t, f.h.taskRepo.CreateExecutor(ctx, &models.Executor{ID: "org-ref-executor", Name: "Local", Type: models.ExecutorTypeLocal}))
	env := []models.ProfileEnvVar{{Key: "TEAM_KEY", SecretID: item.ID}}
	profile, err := f.h.taskSvc.CreateExecutorProfile(ctx, &taskservice.CreateExecutorProfileRequest{ExecutorID: "org-ref-executor", Name: "References", EnvVars: env, Config: map[string]string{"remote_auth_secrets": `{"agent:codex-acp:env:OPENAI_API_KEY":"` + item.ID + `"}`}})
	require.NoError(t, err)
	require.NoError(t, profiles.CreateAgent(ctx, &settingsmodels.Agent{ID: "org-ref-agent", Name: "org-ref-agent"}))
	require.NoError(t, profiles.CreateAgentProfile(ctx, &settingsmodels.AgentProfile{ID: "org-ref-agent-profile", AgentID: "org-ref-agent", Name: "Provider", ProviderAPIKeySecretID: item.ID}))
	repository := &models.Repository{ID: "org-ref-repository", WorkspaceID: "shared-mcp-workspace", Name: "Repository", SourceType: "local"}
	require.NoError(t, f.h.taskRepo.CreateRepository(ctx, repository))
	bindings := []taskservice.RepositorySecretBindingInput{{Key: "REPO_TOKEN", SecretID: item.ID}}
	_, err = f.h.taskSvc.UpdateRepository(ctx, repository.ID, &taskservice.UpdateRepositoryRequest{SecretBindings: &bindings})
	require.NoError(t, err)
	checker := secretReferenceChecker{agents: profiles, tasks: f.h.taskRepo, automations: &secretReferenceFixture{}, authorizeWorkspace: f.h.taskSvc.AuthorizeWorkspaceAccess}
	f.service.SetReferenceChecker(checker.list)
	refs, err := f.service.References(ctx, item.ID)
	require.NoError(t, err)
	require.Len(t, refs, 4, "provider API key, selected auth, and env references must all be counted")
	require.Error(t, f.service.DeleteOrgSecret(ctx, item.ID, false))
	require.NoError(t, f.service.DeleteOrgSecret(ctx, item.ID, true))
	repoName := "Renamed repository"
	_, err = f.h.taskSvc.UpdateRepository(ctx, repository.ID, &taskservice.UpdateRepositoryRequest{Name: &repoName, SecretBindings: &bindings})
	require.NoError(t, err)
	storedRepo, err := f.h.taskRepo.GetRepository(ctx, repository.ID)
	require.NoError(t, err)
	require.Equal(t, item.ID, storedRepo.SecretBindings[0].SecretID)
	bindings[0].SecretID = "org-secret:missing-new-repository"
	_, err = f.h.taskSvc.UpdateRepository(ctx, repository.ID, &taskservice.UpdateRepositoryRequest{SecretBindings: &bindings})
	require.Error(t, err)
	name := "Renamed with missing defaults"
	_, err = f.h.taskSvc.UpdateExecutorProfile(ctx, profile.ID, &taskservice.UpdateExecutorProfileRequest{Name: &name, EnvVars: env, Config: profile.Config})
	require.NoError(t, err)
	saved, err := f.h.taskRepo.GetExecutorProfile(ctx, profile.ID)
	require.NoError(t, err)
	require.Equal(t, name, saved.Name)
	require.Equal(t, item.ID, saved.EnvVars[0].SecretID)
	env[0].SecretID = "org-secret:new-unavailable"
	_, err = f.h.taskSvc.UpdateExecutorProfile(ctx, profile.ID, &taskservice.UpdateExecutorProfileRequest{EnvVars: env})
	require.Error(t, err)
	_, err = f.h.taskSvc.UpdateExecutorProfile(ctx, profile.ID, &taskservice.UpdateExecutorProfileRequest{Config: map[string]string{"remote_auth_secrets": `{"agent:codex-acp:env:OPENAI_API_KEY":"org-secret:new-unavailable"}`}})
	require.Error(t, err)
	_, err = f.h.taskSvc.CreateExecutorProfile(ctx, &taskservice.CreateExecutorProfileRequest{ExecutorID: "org-ref-executor", Name: "Denied", EnvVars: env})
	require.Error(t, err)
	// Compute-provider credentials remain personal; org policy applies to task credentials.
	env[0] = models.ProfileEnvVar{Key: "SPRITES_API_TOKEN", SecretID: item.ID}
	_, err = f.h.taskSvc.CreateExecutorProfile(ctx, &taskservice.CreateExecutorProfileRequest{ExecutorID: "org-ref-executor", Name: "Compute excluded", EnvVars: env})
	require.Error(t, err)
}

type orgSecretIdentitySnapshot struct{ current authn.Identity }

func (r *orgSecretIdentitySnapshot) IdentityForUser(_ context.Context, id string) (authn.Identity, bool) {
	return r.current, id == r.current.UserID
}

func TestOrgSecretManagementUsesRefreshedTenantForWorkspaceAuthority(t *testing.T) {
	f := newSharedMCPFixture(t)
	f.h.db.SetMaxOpenConns(4)
	stale := authn.WithIdentity(t.Context(), authn.Identity{UserID: "owner", Role: authn.RoleAdmin, OrgID: "former-tenant"})
	resolver := &orgSecretIdentitySnapshot{current: authn.Identity{UserID: "owner", Role: authn.RoleAdmin, OrgID: "current-tenant"}}
	f.service.SetOrganizationsEnabled(func() bool { return true })
	f.service.SetOrgIdentityResolver(resolver.IdentityForUser)
	f.service.SetSharedSecretAuthority(sharedSecretAuthorityFor(f.h.taskSvc, resolver))
	for _, tenant := range []string{"former-tenant", "current-tenant"} {
		require.NoError(t, f.h.taskRepo.CreateWorkspace(t.Context(), &models.Workspace{ID: tenant + "-workspace", OrgID: tenant, OwnerID: "owner", Name: tenant}))
	}
	_, err := f.service.Create(stale, &secrets.CreateSecretRequest{Name: "Foreign workspace must fail", Value: "synthetic-value", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicySelectedWorkspaces, AllowedWorkspaceIDs: []string{"former-tenant-workspace"}})
	require.Error(t, err, "a refreshed tenant must not inherit stale websocket workspace authority")
	current, err := f.service.Create(stale, &secrets.CreateSecretRequest{Name: "Current workspace", Value: "synthetic-value", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicySelectedWorkspaces, AllowedWorkspaceIDs: []string{"current-tenant-workspace"}})
	require.NoError(t, err)
	saved, err := f.service.GetOrgSecret(stale, current.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"current-tenant-workspace"}, saved.AllowedWorkspaceIDs)
	f.service.SetReferenceChecker(func(ctx context.Context, _ string) ([]secrets.Reference, error) {
		return nil, f.h.taskSvc.AuthorizeWorkspaceAccess(ctx, "current-tenant-workspace")
	})
	_, err = f.service.References(stale, current.ID)
	require.NoError(t, err, "reference privacy must use the refreshed account context too")
}
