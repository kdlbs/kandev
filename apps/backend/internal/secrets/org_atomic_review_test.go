package secrets

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/stretchr/testify/require"
)

type orgAtomicReadFailureStore struct{ *sqliteStore }

func (s orgAtomicReadFailureStore) GetOrg(context.Context, string, string, ...func(context.Context, *Secret) error) (*Secret, error) {
	return nil, errors.New("injected metadata read failure")
}

// @covers AC-WORKSPACES-ORG-SECRETS-001.4
func TestOrgAtomicCommittedRotationDoesNotRequireReadback(t *testing.T) {
	svc, store := orgTestService(t)
	ctx := orgContext(authn.RoleAdmin, "tenant")
	item, err := svc.Create(ctx, &CreateSecretRequest{Name: "rotation", Value: "before", OwnerKind: OwnerKindOrg})
	require.NoError(t, err)
	failing := NewService(NewUserVisibleStore(orgAtomicReadFailureStore{store}), nil)
	failing.SetAuthEnabled(func() bool { return true })
	value := "after"
	updated, err := failing.UpdateOrgSecret(ctx, item.ID, &UpdateSecretRequest{Value: &value})
	require.NoError(t, err)
	require.NotNil(t, updated)
	current, err := store.GetOrg(ctx, item.ID, "tenant")
	require.NoError(t, err)
	require.True(t, current.UpdatedAt.Equal(updated.UpdatedAt))
	actual, err := store.RevealOrg(ctx, item.ID, "tenant")
	require.NoError(t, err)
	require.Equal(t, value, actual)
}

type orgAtomicPickerStore struct {
	*sqliteStore
	afterList func()
}

func (s orgAtomicPickerStore) ListOrg(ctx context.Context, tenant string) ([]*SecretListItem, error) {
	rows, err := s.sqliteStore.ListOrg(ctx, tenant)
	if err == nil {
		s.afterList()
	}
	return rows, err
}

// @covers AC-WORKSPACES-ORG-SECRETS-005.1
func TestOrgAtomicPickerReturnsAuthorizedRevision(t *testing.T) {
	svc, store := orgTestService(t)
	admin := orgContext(authn.RoleAdmin, "tenant")
	item, err := svc.Create(admin, &CreateSecretRequest{Name: "Internal key", Value: "synthetic", OwnerKind: OwnerKindOrg})
	require.NoError(t, err)
	wrapped := orgAtomicPickerStore{sqliteStore: store, afterList: func() {
		name := "Shared key"
		policy := AccessPolicyOrg
		_, updateErr := store.UpdateOrg(admin, item.ID, "tenant", &UpdateSecretRequest{Name: &name, AccessPolicy: &policy}, nil)
		require.NoError(t, updateErr)
	}}
	picker := NewService(NewUserVisibleStore(wrapped), nil)
	picker.SetAuthEnabled(func() bool { return true })
	picker.SetSharedSecretAuthority(func(context.Context, string, string) (authz.Decision, error) {
		return authz.Decision{Role: authz.WorkspaceRoleCollaborator, Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleCollaborator)}, nil
	})
	rows, err := picker.ListOrgSecrets(orgContext(authn.RoleMember, "tenant"), "allowed")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "Shared key", rows[0].Name)
	require.Equal(t, AccessPolicyOrg, rows[0].AccessPolicy)
	require.Empty(t, rows[0].AllowedWorkspaceIDs)
}
