package backendapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/handlers"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/webapp"
	"github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

// @covers AC-UI-WORKSPACE-APPS-001.2
func TestWorkspaceAppsBootOmitsDisabledListings(t *testing.T) {
	f := newJourneyReadFixture(t, 1)
	f.params.features.Workbench = true
	ctx := t.Context()
	f.assertHomeSnapshot(t, f.homeSnapshot(ctx))
	assertWorkspaceAppsEnabledColdBoot(t, f)
	_, err := f.taskRepo.UpdateWorkspaceFields(ctx, f.workspaceID, models.WorkspaceFieldUpdate{
		AppPreferences: &models.WorkspaceAppPreferences{Enabled: map[string]bool{"kanban": true}},
	}, nil)
	require.NoError(t, err)
	assertWorkspaceAppsEnabledColdBoot(t, f)
	before, err := f.taskRepo.GetWorkspace(ctx, f.workspaceID)
	require.NoError(t, err)
	_, err = f.taskRepo.UpdateWorkspaceFields(ctx, f.workspaceID, models.WorkspaceFieldUpdate{
		AppPreferences: &models.WorkspaceAppPreferences{Enabled: map[string]bool{"kanban": false}},
	}, &before.UpdatedAt)
	require.NoError(t, err)

	for _, path := range []string{"/", "/tasks", "/threads", "/plugin-page"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest("GET", path+"?workspaceId="+f.workspaceID, nil)
			route := webapp.ClassifyRoute(path)
			state := bootInitialState(ctx, req, f.params, route)
			require.NotContains(t, state, "kanban")
			require.NotContains(t, state, "kanbanMulti")
			require.Contains(t, state, "workspaces")
			require.Contains(t, state, "workflows")
			if route.Route == webapp.RouteUnknown || route.Route == webapp.RouteHome {
				workflows := state["workflows"].(map[string]any)
				require.NotContains(t, workflows, "taskWorkflowCoverage")
				projection := workflows["creationSteps"].(map[string]any)
				require.Equal(t, f.workspaceID, projection["workspaceId"])
				steps := projection["items"].([]map[string]any)
				require.NotEmpty(t, steps)
				require.Equal(t, f.workflowID, steps[0]["workflow_id"])
				require.NotEmpty(t, steps[0]["id"])
			}
			require.Nil(t, bootRouteData(ctx, req, f.params, route))
		})
	}
}

func assertWorkspaceAppsEnabledColdBoot(t *testing.T, f *journeyReadFixture) {
	t.Helper()
	for _, path := range []string{"/threads", "/plugins/e2e-hello", "/unknown"} {
		req := httptest.NewRequest("GET", path+"?workspaceId="+f.workspaceID, nil)
		route := webapp.ClassifyRoute(path)
		state := bootInitialState(t.Context(), req, f.params, route)
		f.assertHomeSnapshot(t, state)
		require.NotEmpty(t, state["kanbanMulti"], path)
		if route.Route == webapp.RouteUnknown {
			workflows := state["workflows"].(map[string]any)
			require.Contains(t, workflows, "creationSteps", path)
		}
	}
}

func TestWorkspaceAppsHTTPConditionalAdmission(t *testing.T) {
	h := newBootStateTestHarness(t)
	router := gin.New()
	handlers.RegisterWorkspaceRoutes(router, websocket.NewDispatcher(), h.taskSvc, cloneLogger(t))
	request := func(method, path, actor, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(authn.WithIdentity(req.Context(), authn.Identity{UserID: actor, Role: authn.RoleMember}))
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response
	}
	created := request(http.MethodPost, "/api/v1/workspaces", "owner", `{"name":"App settings"}`)
	require.Equal(t, http.StatusOK, created.Code, created.Body.String())
	var workspace dto.WorkspaceDTO
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &workspace))
	path := "/api/v1/workspaces/" + workspace.ID
	require.NoError(t, h.taskRepo.UpsertWorkspaceMember(t.Context(), &models.WorkspaceMember{
		WorkspaceID: workspace.ID, UserID: "viewer", Role: "viewer",
	}))
	body := `{"expected_updated_at":"` + workspace.UpdatedAt.Format(time.RFC3339Nano) + `","app_preferences":{"enabled":{"kanban":false}}}`
	for _, tc := range []struct {
		name, actor, body string
		status            int
	}{
		{"wrong type", "owner", strings.Replace(body, "false", `"false"`, 1), 400},
		{"unknown key", "owner", strings.Replace(body, "kanban", "future", 1), 400},
		{"read-only", "viewer", body, 403},
		{"unreadable", "stranger", body, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := request(http.MethodPatch, path, tc.actor, tc.body)
			require.Equal(t, tc.status, response.Code, response.Body.String())
			persisted, err := h.taskRepo.GetWorkspace(t.Context(), workspace.ID)
			require.NoError(t, err)
			require.Nil(t, persisted.AppPreferences)
			require.Equal(t, workspace.UpdatedAt, persisted.UpdatedAt)
		})
	}
	saved := request(http.MethodPatch, path, "owner", body)
	require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())
	stale := request(http.MethodPatch, path, "owner", strings.Replace(body, "false", "true", 1))
	require.Equal(t, http.StatusConflict, stale.Code, stale.Body.String())
	persisted, err := h.taskRepo.GetWorkspace(t.Context(), workspace.ID)
	require.NoError(t, err)
	require.True(t, persisted.KanbanOff(false))

	h.taskSvc.SetOfficeRuntimeEnabled(true)
	office := &models.Workspace{Name: "Office", OwnerID: "owner", OfficeWorkflowID: "office-workflow"}
	require.NoError(t, h.taskRepo.CreateWorkspace(t.Context(), office))
	officeBody := strings.Replace(body, workspace.UpdatedAt.Format(time.RFC3339Nano), office.UpdatedAt.Format(time.RFC3339Nano), 1)
	rejected := request(http.MethodPatch, "/api/v1/workspaces/"+office.ID, "owner", officeBody)
	require.Equal(t, http.StatusBadRequest, rejected.Code, rejected.Body.String())
	persisted, err = h.taskRepo.GetWorkspace(t.Context(), office.ID)
	require.NoError(t, err)
	require.Nil(t, persisted.AppPreferences)
}

func TestWorkspaceAppsBootRejectsUnknownListingScope(t *testing.T) {
	f := newJourneyReadFixture(t, 1)
	f.params.features.Workbench = true
	for _, path := range []string{"/", "/tasks", "/threads"} {
		t.Run(path, func(t *testing.T) {
			route := webapp.ClassifyRoute(path)
			req := httptest.NewRequest("GET", path+"?workspaceId=missing-workspace", nil)
			state := bootInitialState(t.Context(), req, f.params, route)
			require.Contains(t, state, "workspaces")
			require.NotContains(t, state, "workflows")
			require.NotContains(t, state, "kanban")
			require.Nil(t, bootRouteData(t.Context(), req, f.params, route))
		})
	}
}

func TestWorkbenchOffBootKeepsMainWorkspaceSelection(t *testing.T) {
	f := newJourneyReadFixture(t, 1)
	ctx := t.Context()
	const otherWorkspaceID = "workspace-query-target"
	require.NoError(t, f.taskRepo.CreateWorkspace(ctx, &models.Workspace{
		ID: otherWorkspaceID, Name: "Query target",
	}))
	workspace, err := f.taskRepo.GetWorkspace(ctx, f.workspaceID)
	require.NoError(t, err)
	_, err = f.taskRepo.UpdateWorkspaceFields(ctx, workspace.ID, models.WorkspaceFieldUpdate{
		AppPreferences: &models.WorkspaceAppPreferences{Enabled: map[string]bool{models.KanbanAppID: false}},
	}, &workspace.UpdatedAt)
	require.NoError(t, err)

	cases := []struct {
		name, path, wantWorkspace string
		wantKanban                bool
	}{
		{"no query on Home", "/", f.workspaceID, true},
		{"workspace alias ignored on Home", "/?workspace=" + otherWorkspaceID, f.workspaceID, true},
		{"workspaceId selects on Home", "/?workspaceId=" + otherWorkspaceID, otherWorkspaceID, false},
		{"invalid Home workspace falls back", "/?workspaceId=missing-workspace", f.workspaceID, true},
		{"no query on Threads", "/threads", f.workspaceID, true},
		{"workspace alias ignored on Threads", "/threads?workspace=" + otherWorkspaceID, f.workspaceID, true},
		{"workspaceId selects on Threads", "/threads?workspaceId=" + otherWorkspaceID, otherWorkspaceID, false},
		{"invalid Threads workspace falls back", "/threads?workspaceId=missing-workspace", f.workspaceID, true},
		{"no query on Tasks", "/tasks", f.workspaceID, false},
		{"workspace selects on Tasks", "/tasks?workspace=" + otherWorkspaceID, otherWorkspaceID, false},
		{"workspaceId selects on Tasks", "/tasks?workspaceId=" + otherWorkspaceID, otherWorkspaceID, false},
		{"tasks keeps main query order", "/tasks?workspaceId=missing-workspace&workspace=" + otherWorkspaceID, otherWorkspaceID, false},
		{"invalid tasks workspace falls back", "/tasks?workspaceId=missing-workspace", f.workspaceID, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			req.AddCookie(&http.Cookie{Name: activeWorkspaceCookie, Value: f.workspaceID})
			route := webapp.ClassifyRoute(tc.path)
			state := bootInitialState(ctx, req, f.params, route)
			workspaces := state["workspaces"].(map[string]any)
			require.Equal(t, tc.wantWorkspace, workspaces["activeId"])
			items := workspaces["items"].([]map[string]any)
			require.NotContains(t, items[0], "app_preferences")
			if tc.wantKanban {
				require.Contains(t, state, "kanban")
				workflows := state["workflows"].(map[string]any)
				require.Contains(t, workflows, "taskWorkflowCoverage")
				require.NotContains(t, workflows, "creationSteps")
			} else {
				require.NotContains(t, state, "kanban")
			}
			if strings.HasPrefix(tc.path, "/tasks") {
				require.NotNil(t, bootRouteData(ctx, req, f.params, route))
			}
		})
	}

	unknown := httptest.NewRequest(http.MethodGet, "/unknown", nil)
	unknown.AddCookie(&http.Cookie{Name: activeWorkspaceCookie, Value: f.workspaceID})
	state := bootInitialState(ctx, unknown, f.params, webapp.ClassifyRoute("/unknown"))
	workflows := state["workflows"].(map[string]any)
	require.Contains(t, workflows, "taskWorkflowCoverage")
	require.NotContains(t, workflows, "creationSteps")
}
