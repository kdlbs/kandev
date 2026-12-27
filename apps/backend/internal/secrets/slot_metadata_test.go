package secrets

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
)

func TestSharedSnapshotRevisionMatchesValueRevisions(t *testing.T) {
	svc, store := newSharedTestService(t, map[string]authz.WorkspaceRole{
		"owner": authz.WorkspaceRoleOwner, "reader": authz.WorkspaceRoleCollaborator,
		"viewer": authz.WorkspaceRoleViewer,
	})
	owner := sharedTestContext("owner")
	item := createSharedSecret(t, svc, owner, "ws-1", "TEAM_KEY", "value-v1", UsePolicyCollaborators)

	value, revision, err := svc.ResolveWorkspaceValueWithRevision(owner, WorkspaceSecretUse{
		TaskID: "task-1", SessionID: "session-1", EnvKey: "TEAM_KEY", ActorUserID: "owner",
	}, item.ID, "ws-1")
	require.NoError(t, err)
	require.Equal(t, "value-v1", value)
	stored, err := store.ValueRevisions(context.Background(), []string{item.ID})
	require.NoError(t, err)
	require.Equal(t, stored[item.ID], revision)

	metadataCtx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "reader"})
	metadata, err := svc.WorkspaceSecretRevisionForAuthorities(metadataCtx, item.ID, "ws-1", "owner")
	require.NoError(t, err)
	require.Equal(t, revision, metadata)
	uses, err := store.SharedSecretUsesForTask(context.Background(), "task-1")
	require.NoError(t, err)
	require.Len(t, uses, 1, "metadata reads must not record use")

	renamed := "renamed"
	_, err = svc.UpdateWorkspaceSecret(owner, item.ID, "ws-1", &UpdateSecretRequest{Name: &renamed})
	require.NoError(t, err)
	_, unchanged, err := svc.ResolveWorkspaceValueWithRevision(owner, WorkspaceSecretUse{
		EnvKey: "TEAM_KEY", ActorUserID: "owner", ValidateOnly: true,
	}, item.ID, "ws-1")
	require.NoError(t, err)
	require.Equal(t, revision, unchanged)

	sameValue := "value-v1"
	_, err = svc.UpdateWorkspaceSecret(owner, item.ID, "ws-1", &UpdateSecretRequest{Value: &sameValue})
	require.NoError(t, err)
	_, rotated, err := svc.ResolveWorkspaceValueWithRevision(owner, WorkspaceSecretUse{
		EnvKey: "TEAM_KEY", ActorUserID: "owner", ValidateOnly: true,
	}, item.ID, "ws-1")
	require.NoError(t, err)
	require.NotEqual(t, revision, rotated)

	viewerCtx := sharedTestContext("viewer")
	_, err = svc.WorkspaceSecretRevisionForAuthorities(viewerCtx, item.ID, "ws-1", "owner")
	require.Error(t, err, "policy denial must fail before returning revision metadata")
}

func TestOrgSnapshotRevisionMatchesValueRevisions(t *testing.T) {
	svc, store := orgTestService(t)
	identities := map[string]authn.Identity{
		"admin":   {UserID: "admin", Role: authn.RoleAdmin, OrgID: "tenant"},
		"member":  {UserID: "member", Role: authn.RoleMember, OrgID: "tenant"},
		"viewer":  {UserID: "viewer", Role: authn.RoleMember, OrgID: "tenant"},
		"foreign": {UserID: "foreign", Role: authn.RoleAdmin, OrgID: "foreign"},
	}
	svc.SetOrgIdentityResolver(func(_ context.Context, userID string) (authn.Identity, bool) {
		identity, ok := identities[userID]
		return identity, ok
	})
	svc.SetSharedSecretAuthority(func(ctx context.Context, _ string, userID string) (authz.Decision, error) {
		role := authz.WorkspaceRoleCollaborator
		if userID == "owner" {
			role = authz.WorkspaceRoleOwner
		}
		if userID == "viewer" {
			role = authz.WorkspaceRoleViewer
		}
		return authz.Decision{Role: role, Scopes: authz.WorkspaceScopes(role)}, nil
	})
	admin := orgContext(authn.RoleAdmin, "tenant")
	item, err := svc.Create(admin, &CreateSecretRequest{
		Name: "central", Value: "org-v1", OwnerKind: OwnerKindOrg, AccessPolicy: AccessPolicyOrg,
	})
	require.NoError(t, err)
	value, revision, err := svc.ResolveWorkspaceValueWithRevision(admin, WorkspaceSecretUse{
		TaskID: "task-1", EnvKey: "CENTRAL", ActorUserID: "admin",
	}, item.ID, "allowed")
	require.NoError(t, err)
	require.Equal(t, "org-v1", value)
	revisions, err := store.ValueRevisions(context.Background(), []string{item.ID})
	require.NoError(t, err)
	require.Equal(t, revisions[item.ID], revision)

	member := authn.WithIdentity(context.Background(), authn.Identity{UserID: "member", Role: authn.RoleMember, OrgID: "tenant"})
	metadata, err := svc.WorkspaceSecretRevisionForAuthorities(member, item.ID, "allowed", "admin")
	require.NoError(t, err)
	require.Equal(t, revision, metadata)

	policy := AccessPolicyAdminsOnly
	_, err = svc.UpdateOrgSecret(admin, item.ID, &UpdateSecretRequest{AccessPolicy: &policy})
	require.NoError(t, err)
	_, err = svc.WorkspaceSecretRevisionForAuthorities(member, item.ID, "allowed", "admin")
	require.Error(t, err, "an ineligible viewer cannot read revision metadata")

	foreign := authn.WithIdentity(context.Background(), authn.Identity{UserID: "foreign", Role: authn.RoleAdmin, OrgID: "foreign"})
	_, err = svc.WorkspaceSecretRevisionForAuthorities(foreign, item.ID, "allowed", "admin")
	require.Error(t, err, "a foreign tenant cannot read revision metadata")
}
