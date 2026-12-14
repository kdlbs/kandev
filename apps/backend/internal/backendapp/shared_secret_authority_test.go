package backendapp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
)

type sharedAuthorityTaskFake struct {
	owner string
}

func (f *sharedAuthorityTaskFake) WorkspaceDecisionByID(ctx context.Context, _ string) (authz.Decision, error) {
	identity, _ := authn.IdentityFromContext(ctx)
	if identity.UserID == f.owner {
		return authz.Decision{Role: authz.WorkspaceRoleOwner, Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleOwner)}, nil
	}
	if identity.UserID == "collaborator" {
		return authz.Decision{Role: authz.WorkspaceRoleCollaborator, Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleCollaborator)}, nil
	}
	return authz.Denied(), nil
}

type sharedAuthorityAuthFake struct{}

func (sharedAuthorityAuthFake) IdentityForUser(_ context.Context, userID string) (authn.Identity, bool) {
	if userID == "" {
		return authn.Identity{}, false
	}
	return authn.Identity{UserID: userID}, true
}

func TestSharedSecretManagementFollowsOwnershipTransfer(t *testing.T) {
	tasks := &sharedAuthorityTaskFake{owner: "old-owner"}
	authority := sharedSecretAuthorityFor(tasks, sharedAuthorityAuthFake{})

	oldDecision, err := authority(context.Background(), "ws-1", "old-owner")
	require.NoError(t, err)
	require.True(t, oldDecision.Has(authz.ScopeSecretManage))

	tasks.owner = "new-owner"
	oldDecision, err = authority(context.Background(), "ws-1", "old-owner")
	require.NoError(t, err)
	require.False(t, oldDecision.Has(authz.ScopeSecretManage))

	newDecision, err := authority(context.Background(), "ws-1", "new-owner")
	require.NoError(t, err)
	require.True(t, newDecision.Has(authz.ScopeSecretManage))

	collabDecision, err := authority(context.Background(), "ws-1", "collaborator")
	require.NoError(t, err)
	require.True(t, collabDecision.CanRead())
	require.False(t, collabDecision.Has(authz.ScopeSecretManage))
}
