package backendapp

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/store"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

type externalManagementWorkspacePage struct {
	Workspaces []struct {
		ID         string `json:"id"`
		Operations struct {
			Read  []string `json:"read"`
			Write []string `json:"write"`
		} `json:"operations"`
	} `json:"workspaces"`
	NextCursor *string `json:"next_cursor"`
}

type externalManagementCapabilities struct {
	WorkspaceScope struct {
		Mode         string   `json:"mode"`
		WorkspaceIDs []string `json:"workspace_ids"`
	} `json:"workspace_scope"`
	AccessibleWorkspaceIDs []string `json:"accessible_workspace_ids"`
	Operations             struct {
		Read              []string `json:"read"`
		Write             []string `json:"write"`
		OrganizationRead  []string `json:"organization_read"`
		OrganizationWrite []string `json:"organization_write"`
	} `json:"operations"`
}

func (f *externalAgentFixture) userContext(t *testing.T) context.Context {
	t.Helper()
	identity, ok := f.auth.IdentityForUser(context.Background(), "default-user")
	require.True(t, ok)
	return authn.WithIdentity(context.Background(), identity)
}

func (f *externalAgentFixture) tokenWithGrant(t *testing.T, grant store.ExternalAgentGrant) (string, *store.APIToken) {
	t.Helper()
	record, token, err := f.auth.MintExternalAgentTokenWithGrant(
		f.userContext(t), "default-user", "Manager", grant,
	)
	require.NoError(t, err)
	return token, record
}

func TestExternalAgentAPISelectedDiscoveryAndAudit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	token, tokenRecord := f.tokenWithGrant(t, selectedTaskManagementGrant(f.workspace, f.other))
	firstPage := externalManagementListPage(t, f, token, "limit=1")
	require.Len(t, firstPage.Workspaces, 1)
	require.NotNil(t, firstPage.NextCursor)
	require.NotEmpty(t, firstPage.Workspaces[0].Operations.Read)
	require.ElementsMatch(t, []string{
		"archiveTask", "moveTask", "submitTask", "transferTask", "unarchiveTask", "updateTask",
	}, firstPage.Workspaces[0].Operations.Write)

	secondPage := externalManagementListPage(t, f, token, "limit=1&cursor="+*firstPage.NextCursor)
	require.Len(t, secondPage.Workspaces, 1)
	require.Nil(t, secondPage.NextCursor)
	require.NotEqual(t, firstPage.Workspaces[0].ID, secondPage.Workspaces[0].ID)

	discovery := externalManagementCapabilitiesResponse(t, f, token)
	require.Equal(t, store.ExternalAgentWorkspaceModeSelected, discovery.WorkspaceScope.Mode)
	require.ElementsMatch(t, []string{f.workspace, f.other}, discovery.WorkspaceScope.WorkspaceIDs)
	require.ElementsMatch(t, []string{f.workspace, f.other}, discovery.AccessibleWorkspaceIDs)
	require.Contains(t, discovery.Operations.Read, "getCapabilities")
	require.Contains(t, discovery.Operations.Read, "listWorkspaces")
	require.Contains(t, discovery.Operations.Write, "submitTask")

	assertExternalTaskAudit(t, f, token, tokenRecord.ID)
}

func TestExternalAgentAPISelectedDiscoveryHidesLostWorkspace(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	token, tokenRecord := f.tokenWithGrant(t, selectedTaskManagementGrant(f.workspace, f.other))
	_, err := f.harness.db.Exec(`UPDATE workspaces SET owner_id = ? WHERE id = ?`, "another-account", f.other)
	require.NoError(t, err)

	discovery := externalManagementCapabilitiesResponse(t, f, token)
	require.Equal(t, []string{f.workspace}, discovery.WorkspaceScope.WorkspaceIDs)
	require.Equal(t, []string{f.workspace}, discovery.AccessibleWorkspaceIDs)
	inaccessible := f.do(http.MethodGet, "/api/v1/external/workspaces/"+f.other+"/tasks", token, "")
	require.Equal(t, http.StatusNotFound, inaccessible.Code, inaccessible.Body.String())

	listed, err := f.auth.ListTokens(f.userContext(t), "default-user")
	require.NoError(t, err)
	selected := findExternalToken(t, listed, tokenRecord.ID)
	require.Equal(t, []string{"Homelab"}, *selected.WorkspaceNames)
	require.Equal(t, 1, *selected.UnavailableWorkspaceCount)
}

func TestExternalAgentAPIAllAccessibleTracksWorkspaceReach(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	token, _ := f.tokenWithGrant(t, store.ExternalAgentGrant{
		WorkspaceScope: store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeAllAccessible},
		Access:         store.ExternalAgentAccessRead,
	})
	ctx := f.userContext(t)
	newWorkspace, err := f.harness.taskSvc.CreateWorkspace(ctx, &taskservice.CreateWorkspaceRequest{Name: "Created later"})
	require.NoError(t, err)
	require.NoError(t, f.harness.taskRepo.CreateWorkspace(ctx, &models.Workspace{
		ID: "another-account-workspace", Name: "Private to another account", OwnerID: "another-account",
	}))

	discovery := externalManagementCapabilitiesResponse(t, f, token)
	require.Equal(t, store.ExternalAgentWorkspaceModeAllAccessible, discovery.WorkspaceScope.Mode)
	require.Contains(t, discovery.AccessibleWorkspaceIDs, newWorkspace.ID)
	require.NotContains(t, discovery.AccessibleWorkspaceIDs, "another-account-workspace")
	foreign := f.do(http.MethodGet, "/api/v1/external/workspaces/another-account-workspace/tasks", token, "")
	require.Equal(t, http.StatusNotFound, foreign.Code, foreign.Body.String())
}

func TestExternalAgentAPIWorkspaceDiscoveryReportsMembershipLookupFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	token, _ := f.tokenWithGrant(t, store.ExternalAgentGrant{
		WorkspaceScope: store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeAllAccessible},
		Access:         store.ExternalAgentAccessRead,
	})
	_, err := f.harness.db.Exec(`ALTER TABLE workspace_members RENAME TO unavailable_workspace_members`)
	require.NoError(t, err)

	for _, resource := range []string{"workspaces", "capabilities"} {
		response := f.do(http.MethodGet, "/api/v1/external/"+resource, token, "")
		require.Equal(t, http.StatusServiceUnavailable, response.Code, response.Body.String())
		require.Contains(t, response.Body.String(), authn.AuthUnavailableCode)
	}
	_, err = f.auth.ListTokens(f.userContext(t), "default-user")
	require.ErrorIs(t, err, auth.ErrCredentialLookupUnavailable)
}

func TestExternalAgentAPIAllAccessibleCreateWorkspaceWithNoReach(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	_, err := f.harness.db.Exec(`UPDATE workspaces SET owner_id = ?`, "another-account")
	require.NoError(t, err)
	token, _ := f.tokenWithGrant(t, store.ExternalAgentGrant{
		WorkspaceScope:   store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeAllAccessible},
		Access:           store.ExternalAgentAccessManage,
		ManagementGrants: []string{store.ExternalAgentGrantWorkspaces},
	})

	page := externalManagementListPage(t, f, token, "")
	require.Empty(t, page.Workspaces)
	discovery := externalManagementCapabilitiesResponse(t, f, token)
	require.Empty(t, discovery.AccessibleWorkspaceIDs)
	require.Contains(t, discovery.Operations.Write, "createWorkspace")

	created := f.do(http.MethodPost, "/api/v1/external/workspaces", token, `{"name":"Created from empty scope"}`)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	var workspace struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &workspace))
	require.NotEmpty(t, workspace.ID)

	page = externalManagementListPage(t, f, token, "")
	require.Len(t, page.Workspaces, 1)
	require.NotContains(t, page.Workspaces[0].Operations.Write, "createWorkspace")
}

func TestExternalAgentAPIManagementDiscoveryTracksRoleChange(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	token, tokenRecord := f.tokenWithGrant(t, selectedTaskManagementGrant(f.workspace))
	ctx := f.userContext(t)
	_, err := f.harness.db.Exec(`UPDATE workspaces SET owner_id = ? WHERE id = ?`, "another-account", f.workspace)
	require.NoError(t, err)
	require.NoError(t, f.harness.taskRepo.UpsertWorkspaceMember(ctx, &models.WorkspaceMember{
		WorkspaceID: f.workspace, UserID: "default-user", Role: "viewer", AddedBy: "another-account",
	}))

	discovery := externalManagementCapabilitiesResponse(t, f, token)
	require.Contains(t, discovery.Operations.Read, "listTasks")
	require.Empty(t, discovery.Operations.Write)
	workspaces := externalManagementListPage(t, f, token, "")
	require.Equal(t, []string{"getTaskOptions", "getTask", "listTasks"}, workspaces.Workspaces[0].Operations.Read)
	require.Empty(t, workspaces.Workspaces[0].Operations.Write)
	tasks := f.do(http.MethodGet, "/api/v1/external/workspaces/"+f.workspace+"/tasks", token, "")
	require.Equal(t, http.StatusOK, tasks.Code, tasks.Body.String(), "read access remains after the role change")

	listed, err := f.auth.ListTokens(ctx, "default-user")
	require.NoError(t, err)
	selected := findExternalToken(t, listed, tokenRecord.ID)
	require.NotNil(t, selected.CanManage)
	require.False(t, *selected.CanManage)
	require.Equal(t, []string{"Homelab"}, *selected.WorkspaceNames)
	require.Zero(t, *selected.UnavailableWorkspaceCount)
}

func selectedTaskManagementGrant(workspaceIDs ...string) store.ExternalAgentGrant {
	return store.ExternalAgentGrant{
		WorkspaceScope:   store.ExternalAgentWorkspaceScope{Mode: store.ExternalAgentWorkspaceModeSelected, WorkspaceIDs: workspaceIDs},
		Access:           store.ExternalAgentAccessManage,
		ManagementGrants: []string{store.ExternalAgentGrantTasks},
	}
}

func externalManagementListPage(t *testing.T, f *externalAgentFixture, token, query string) externalManagementWorkspacePage {
	t.Helper()
	path := "/api/v1/external/workspaces"
	if query != "" {
		path += "?" + query
	}
	rec := f.do(http.MethodGet, path, token, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var page externalManagementWorkspacePage
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
	return page
}

func externalManagementCapabilitiesResponse(
	t *testing.T, f *externalAgentFixture, token string,
) externalManagementCapabilities {
	t.Helper()
	rec := f.do(http.MethodGet, "/api/v1/external/capabilities", token, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var response externalManagementCapabilities
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	return response
}

func assertExternalTaskAudit(t *testing.T, f *externalAgentFixture, token, tokenID string) {
	t.Helper()
	created := f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.workspace+"/tasks", token,
		`{"external_id":"managed-event","title":"Managed event","workflow_id":"`+f.workflow+`"}`)
	require.Equal(t, http.StatusOK, created.Code, created.Body.String())
	var response struct {
		Task struct {
			ID string `json:"id"`
		} `json:"task"`
	}
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &response))
	entries := f.logs.FilterMessage("external_agent.task_created").All()
	require.Len(t, entries, 1)
	fields := entries[0].ContextMap()
	require.Equal(t, "default-user", fields["user_id"])
	require.Equal(t, tokenID, fields["token_id"])
	require.Equal(t, "submitTask", fields["operation"])
	require.Equal(t, "created", fields["result"])
	require.Equal(t, f.workspace, fields["workspace_id"])
	require.Equal(t, response.Task.ID, fields["task_id"])
}

func findExternalToken(t *testing.T, tokens []*store.APIToken, id string) *store.APIToken {
	t.Helper()
	for _, record := range tokens {
		if record.ID == id {
			return record
		}
	}
	require.FailNow(t, "external token record not found", "id=%s", id)
	return nil
}
