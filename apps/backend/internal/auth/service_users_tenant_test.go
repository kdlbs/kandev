package auth

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/user/models"
)

func TestAdminCannotCountOrMutateAnotherTenantsAdmins(t *testing.T) {
	f := newServiceFixture(t, true)
	setupEnabled(t, f)
	ctx := t.Context()
	first := &models.User{ID: "admin-first", Email: "first@example.test", OrgID: "tenant-first", Role: models.RoleAdmin, Status: models.StatusActive}
	second := &models.User{ID: "admin-second", Email: "second@example.test", OrgID: "tenant-second", Role: models.RoleAdmin, Status: models.StatusActive}
	for _, user := range []*models.User{first, second} {
		require.NoError(t, f.svc.users.CreateUser(ctx, user))
	}
	actor := authn.WithIdentity(ctx, authn.Identity{UserID: first.ID, OrgID: first.OrgID, Role: authn.RoleAdmin})
	_, err := f.svc.AdminSetRoleStatus(actor, first.ID, models.RoleMember, "")
	require.ErrorIs(t, err, ErrLastAdmin)
	_, err = f.svc.AdminSetRoleStatus(actor, second.ID, "", models.StatusDisabled)
	require.Error(t, err)
	for _, original := range []*models.User{first, second} {
		current, err := f.users.GetUser(ctx, original.ID)
		require.NoError(t, err)
		require.Equal(t, models.RoleAdmin, current.Role)
		require.Equal(t, models.StatusActive, current.Status)
	}
}
