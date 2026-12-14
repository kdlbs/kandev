package backendapp

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/store"
	externalprofiles "github.com/kdlbs/kandev/apps/backend/internal/externalagent/profiles"
	"github.com/kdlbs/kandev/apps/backend/internal/externalagent/sessions"
)

func TestExternalManagementOperatorUsesOnlyCurrentTenantAuthority(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	task := createExternalManagementTask(t, f, f.workspace, f.workflow, "Tenant session fixture")
	f.handler.SetExternalManagementSessionService(sessions.NewService(
		f.harness.taskSvc, f.launch, nil, f.harness.taskRepo, nil,
	))
	f.handler.SetExternalManagementProfileService(externalprofiles.NewService(
		&externalProfileSettingsFixture{}, nil, externalProfileOrganizationAccess{},
		externalProfileWorkspaceAccess{tasks: f.harness.taskSvc}, nil,
	))

	_, err := f.authDB.Exec(`UPDATE users SET is_operator = true, org_id = 'tenant-a' WHERE id = 'default-user'`)
	require.NoError(t, err)
	_, err = f.harness.db.Exec(`UPDATE workspaces SET org_id = 'tenant-a', owner_id = 'default-user' WHERE id = ?`, f.workspace)
	require.NoError(t, err)
	_, err = f.harness.db.Exec(`UPDATE workspaces SET org_id = 'tenant-b' WHERE id = ?`, f.other)
	require.NoError(t, err)
	identity, ok := authn.IdentityFromContext(f.userContext(t))
	require.True(t, ok)
	require.True(t, identity.Instance)
	require.Equal(t, "tenant-a", identity.OrgID)
	grant := store.ExternalAgentGrant{
		WorkspaceScope: store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeAllAccessible},
		Access:         store.ExternalAgentAccessManage,
		ManagementGrants: []string{
			store.ExternalAgentGrantTasks, store.ExternalAgentGrantSessions,
			store.ExternalAgentGrantWorkspaces, store.ExternalAgentGrantAgentProfiles,
		},
	}
	token, record := f.tokenWithGrant(t, grant)
	require.NotNil(t, record.CanManage)
	require.True(t, *record.CanManage)
	require.Contains(t, externalManagementCapabilitiesResponse(t, f, token).Operations.Write, "createWorkspace")
	prefix := "/api/v1/external"
	workspace := prefix + "/workspaces/" + f.workspace
	paths := []string{
		prefix + "/capabilities", prefix + "/workspaces", workspace, workspace + "/tasks",
		externalManagementTaskPath(f.workspace, task.ID) + "/sessions", prefix + "/agents",
	}
	assertExternalResponseStatuses(t, f, http.StatusOK, token, paths)
	assertExternalResponseStatuses(t, f, http.StatusNotFound, token, []string{prefix + "/workspaces/" + f.other})
	response := f.do(http.MethodPatch, workspace, token, `{"name":"Renamed by tenant admin"}`)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())

	_, err = f.authDB.Exec(`UPDATE users SET org_id = '' WHERE id = 'default-user'`)
	require.NoError(t, err)
	ctx := f.userContext(t)
	_, _, err = f.auth.MintExternalAgentTokenWithGrant(ctx, identity.UserID, "Instance-only", grant)
	require.ErrorIs(t, err, auth.ErrExternalAgentWorkspaceForbidden)
	_, _, err = f.auth.MintExternalAgentToken(ctx, identity.UserID, "Instance-only", f.workspace, store.ExternalAgentAccessRead)
	require.ErrorIs(t, err, auth.ErrExternalAgentWorkspaceForbidden)
	assertExternalResponseStatuses(t, f, http.StatusUnauthorized, token, paths)
	listed, err := f.auth.ListTokens(ctx, identity.UserID)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	require.Equal(t, store.ExternalAgentStatusWorkspaceUnavailable, listed[0].Status)
	require.NotNil(t, listed[0].CanManage)
	require.False(t, *listed[0].CanManage)
	require.NotNil(t, listed[0].WorkspaceNames)
	require.Empty(t, *listed[0].WorkspaceNames)
}

func assertExternalResponseStatuses(t *testing.T, f *externalAgentFixture, status int, token string, paths []string) {
	t.Helper()
	for _, path := range paths {
		response := f.do(http.MethodGet, path, token, "")
		require.Equalf(t, status, response.Code, "%s: %s", path, response.Body.String())
	}
}
