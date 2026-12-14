package sentry

import (
	"context"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/integrations/workspacescope"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestMaintainerSentryInstanceAuthority(t *testing.T) {
	f := newSvcFixture(t)
	protected := f.seedInstance(t, "source", "central", "central-token")
	f.svc.SetWorkspaceDecisionAuthorizer(func(ctx context.Context, _ string) (authz.Decision, error) {
		identity, _ := authn.IdentityFromContext(ctx)
		if identity.UserID != "alice" && identity.UserID != "bob" {
			return authz.Denied(), nil
		}
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleMaintainer)}, nil
	})
	alice := authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice"})
	bob := authn.WithIdentity(t.Context(), authn.Identity{UserID: "bob"})
	_, err := f.svc.UpdateInstance(alice, "source", protected.ID, &UpdateConfigRequest{Name: "hijack", Secret: "replacement"})
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	require.ErrorIs(t, f.svc.DeleteInstance(bob, "source", protected.ID), workspacescope.ErrManagementForbidden)
	_, err = f.svc.CopyConfigToWorkspace(alice, "source", "target")
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	targets, err := f.store.ListInstances(t.Context(), "target")
	require.NoError(t, err)
	require.Empty(t, targets)
	team, err := f.svc.CreateInstance(alice, "source", &CreateConfigRequest{Name: "team", Secret: "team-token"})
	require.NoError(t, err)
	require.True(t, team.TeamManaged)
	require.True(t, team.CanManage)
	waitForAuthProbe(t, f)
	_, err = f.svc.UpdateInstance(bob, "source", team.ID, &UpdateConfigRequest{Name: "team-updated", Secret: "bob-token"})
	require.NoError(t, err)
	waitForAuthProbe(t, f)
	_, err = f.svc.CopyConfigToWorkspace(bob, "source", "target")
	require.ErrorIs(t, err, workspacescope.ErrManagementForbidden)
	targets, err = f.store.ListInstances(t.Context(), "target")
	require.NoError(t, err)
	require.Empty(t, targets)
	value, err := f.secrets.Reveal(t.Context(), secretKeyForInstance(protected.ID))
	require.NoError(t, err)
	require.Equal(t, "central-token", value)
	require.NoError(t, f.svc.DeleteInstance(bob, "source", team.ID))
}
