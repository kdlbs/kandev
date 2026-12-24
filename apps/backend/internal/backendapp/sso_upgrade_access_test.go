package backendapp

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/orgunit"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

// Run mutating probes only after the checkpoint snapshot. The next boot uses
// the pre-probe snapshot, so successful writes cannot mask upgrade drift.
func (rt *ssoUpgradeRuntime) probeWorkspaceAccess(t *testing.T, users []*usermodels.User, cell ssoUpgradeCell) []string {
	t.Helper()
	taskservice.SetTenancyEnforced(cell.Mode.MultiTenancy)
	defer taskservice.SetTenancyEnforced(false)
	log := newTestLogger()
	units, err := orgunit.NewStore(rt.pool)
	require.NoError(t, err)
	svc := taskservice.NewService(taskservice.Repos{Workspaces: rt.repos.Task}, nil, log, taskservice.RepositoryDiscoveryConfig{})
	svc.SetUnitReach(orgunit.NewService(units, log))
	workspaces, err := rt.repos.Task.ListWorkspaces(t.Context())
	require.NoError(t, err)
	require.NotEmpty(t, workspaces)
	callers := []authn.Identity{{UserID: "default-user", Role: authn.RoleAdmin, Synthetic: true}}
	if cell.Mode.Auth {
		callers = nil
		for _, user := range users {
			callers = append(callers, authn.Identity{UserID: user.ID, Role: authn.Role(user.Role), OrgID: user.OrgID})
		}
	}
	var out []string
	expected := map[string]authz.WorkspaceRole{
		"seed-workspace-personal": authz.WorkspaceRoleOwner,
		"seed-workspace-foreign":  authz.WorkspaceRoleNone,
		"seed-workspace-shared":   authz.WorkspaceRoleViewer,
		"seed-workspace-child":    authz.WorkspaceRoleCollaborator,
	}
	for _, caller := range callers {
		ctx := authn.WithIdentity(t.Context(), caller)
		for _, w := range workspaces {
			decision, err := svc.WorkspaceDecisionByID(ctx, w.ID)
			require.NoError(t, err)
			_, err = svc.GetWorkspace(ctx, w.ID)
			if decision.CanRead() {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, repoerrors.ErrWorkspaceNotFound)
			}
			out = append(out, fmt.Sprintf("%s|%s|%s|%s", caller.UserID, w.ID, decision.Role, strings.Join(decision.Scopes.Strings(), ",")))
			if caller.Synthetic || caller.UserID == ssoSeedMemberUserID {
				if want, seeded := expected[w.ID]; seeded {
					if caller.Synthetic {
						want = authz.WorkspaceRoleOwner
					}
					require.Equal(t, want, decision.Role, w.ID)
					delete(expected, w.ID)
				}
				rt.probeWorkspaceWrite(t, svc, caller, w.ID, decision)
			}
		}
	}
	require.Empty(t, expected, "missing seeded workspace or caller")
	sort.Strings(out)
	return out
}

func (rt *ssoUpgradeRuntime) probeWorkspaceWrite(t *testing.T, svc *taskservice.Service, caller authn.Identity, id string, decision authz.Decision) {
	t.Helper()
	ctx := authn.WithIdentity(t.Context(), caller)
	before, err := rt.repos.Task.GetWorkspace(ctx, id)
	require.NoError(t, err)
	description := "upgrade probe " + id
	_, err = svc.UpdateWorkspace(ctx, id, &taskservice.UpdateWorkspaceRequest{Description: &description})
	want := before.Description
	switch {
	case !decision.CanRead():
		require.ErrorIs(t, err, repoerrors.ErrWorkspaceNotFound)
	case !decision.Has(authz.ScopeWorkspaceConfigure) && !decision.Has(authz.ScopeWorkspaceManage):
		require.ErrorIs(t, err, taskservice.ErrForbidden)
	default:
		require.NoError(t, err)
		want = description
	}
	after, err := rt.repos.Task.GetWorkspace(ctx, id)
	require.NoError(t, err)
	require.Equal(t, want, after.Description)
}
