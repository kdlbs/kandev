package workspacescope

import (
	"context"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestManagementImmutableAuthority(t *testing.T) {
	for _, role := range []authz.WorkspaceRole{authz.WorkspaceRoleOwner, authz.WorkspaceRoleMaintainer, authz.WorkspaceRoleCollaborator, authz.WorkspaceRoleViewer} {
		t.Run(string(role), func(t *testing.T) {
			var management Management
			management.SetAuthorizer(func(context.Context, string) (authz.Decision, error) {
				return authz.Decision{Scopes: authz.WorkspaceScopes(role)}, nil
			})
			team, protected := true, false
			_, err := management.Authorize(t.Context(), "workspace", &protected, nil)
			if role == authz.WorkspaceRoleOwner {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, ErrManagementForbidden)
			}
			_, err = management.Authorize(t.Context(), "workspace", &team, nil)
			if role == authz.WorkspaceRoleOwner || role == authz.WorkspaceRoleMaintainer {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, ErrManagementForbidden)
			}
			_, err = management.Authorize(t.Context(), "workspace", &protected, &team)
			require.ErrorIs(t, err, ErrManagementForbidden)
			_, err = management.Authorize(t.Context(), "workspace", &team, &protected)
			require.ErrorIs(t, err, ErrManagementForbidden)
			created, err := management.Authorize(t.Context(), "workspace", nil, &protected)
			switch role {
			case authz.WorkspaceRoleOwner:
				require.NoError(t, err)
				require.False(t, created)
			case authz.WorkspaceRoleMaintainer:
				require.NoError(t, err)
				require.True(t, created)
			default:
				require.ErrorIs(t, err, ErrManagementForbidden)
			}
		})
	}
	var management Management
	management.SetAuthorizer(func(context.Context, string) (authz.Decision, error) { return authz.Denied(), nil })
	_, err := management.Authorize(t.Context(), "foreign", nil, nil)
	require.ErrorIs(t, err, repoerrors.ErrWorkspaceNotFound)
}
