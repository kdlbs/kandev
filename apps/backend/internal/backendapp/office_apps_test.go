package backendapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/office"
	taskdto "github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/webapp"
)

const (
	officeAppOnWorkspace  = "ws-office-on"
	officeAppOffWorkspace = "ws-office-off"
)

func newOfficeAppsBootBuilder(t *testing.T, officeEnabled bool) bootStateBuilder {
	t.Helper()
	harness := newBootStateTestHarness(t)
	ctx := context.Background()
	for _, workspace := range []*models.Workspace{
		{ID: officeAppOnWorkspace, Name: "Office on", OfficeWorkflowID: "wf-on"},
		{ID: officeAppOffWorkspace, Name: "Office off", OfficeWorkflowID: "wf-off"},
		{ID: "ws-kanban", Name: "Kanban"},
	} {
		require.NoError(t, harness.taskRepo.CreateWorkspace(ctx, workspace))
	}
	_, err := harness.taskRepo.UpdateWorkspaceFields(ctx, officeAppOffWorkspace, models.WorkspaceFieldUpdate{
		AppPreferences: &models.WorkspaceAppPreferences{
			Enabled: map[string]bool{models.OfficeAppID: false},
		},
	}, nil)
	require.NoError(t, err)
	return bootStateBuilder{p: routeParams{
		taskSvc:  harness.taskSvc,
		userCtrl: harness.userCtrl,
		features: config.FeaturesConfig{Office: officeEnabled, Workbench: true},
		services: &Services{OfficeSvcs: &office.Services{}},
	}}
}

func TestOfficeWorkbenchOffKeepsMainSelectionAndPayload(t *testing.T) {
	builder := newOfficeAppsBootBuilder(t, true)
	builder.p.features.Workbench = false

	selected := officeAppsBootRequest("/office?workspaceId="+officeAppOffWorkspace, http.Cookie{
		Name: activeWorkspaceCookie, Value: officeAppOnWorkspace,
	})
	selectedState := bootInitialState(t.Context(), selected, builder.p, webapp.RouteClassification{
		Route: webapp.RouteOffice,
		Path:  "/office",
	})
	workspaces := selectedState["workspaces"].(map[string]any)
	require.Equal(t, officeAppOnWorkspace, workspaces["activeId"])
	items := workspaces["items"].([]taskdto.WorkspaceDTO)
	for _, item := range items {
		require.Nil(t, item.AppPreferences)
	}

	storedOff := officeAppsBootRequest("/office", http.Cookie{
		Name: activeWorkspaceCookie, Value: officeAppOffWorkspace,
	})
	storedOffState := bootInitialState(t.Context(), storedOff, builder.p, webapp.RouteClassification{
		Route: webapp.RouteOffice,
		Path:  "/office",
	})
	storedWorkspaces := storedOffState["workspaces"].(map[string]any)
	require.Equal(t, officeAppOffWorkspace, storedWorkspaces["activeId"])
	require.Contains(t, storedOffState, "office")
}

func officeAppsBootRequest(path string, cookies ...http.Cookie) *http.Request {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for _, cookie := range cookies {
		req.AddCookie(&cookie)
	}
	return req
}

func TestOfficeApps(t *testing.T) {
	cases := []struct {
		name            string
		officeEnabled   bool
		path            string
		cookies         []http.Cookie
		wantActiveID    string
		wantOfficeState bool
	}{
		{
			name:            "feature off",
			officeEnabled:   false,
			path:            "/office?workspaceId=" + officeAppOnWorkspace,
			wantActiveID:    "",
			wantOfficeState: false,
		},
		{
			name:          "bound off with conflicting office cookie",
			officeEnabled: true,
			path:          "/office",
			cookies: []http.Cookie{
				{Name: activeWorkspaceCookie, Value: officeAppOffWorkspace},
				{Name: legacyOfficeWorkspaceCookie, Value: officeAppOnWorkspace},
			},
			wantActiveID:    officeAppOffWorkspace,
			wantOfficeState: false,
		},
		{
			name:          "bound on",
			officeEnabled: true,
			path:          "/office",
			cookies: []http.Cookie{
				{Name: legacyOfficeWorkspaceCookie, Value: officeAppOnWorkspace},
			},
			wantActiveID:    officeAppOnWorkspace,
			wantOfficeState: true,
		},
		{
			name:          "explicit workspace overrides conflicting cookies for off target",
			officeEnabled: true,
			path:          "/office?workspaceId=" + officeAppOffWorkspace,
			cookies: []http.Cookie{
				{Name: activeWorkspaceCookie, Value: officeAppOnWorkspace},
				{Name: legacyOfficeWorkspaceCookie, Value: officeAppOnWorkspace},
			},
			wantActiveID:    officeAppOffWorkspace,
			wantOfficeState: false,
		},
		{
			name:          "explicit workspace overrides conflicting cookies for on target",
			officeEnabled: true,
			path:          "/office?workspaceId=" + officeAppOnWorkspace,
			cookies: []http.Cookie{
				{Name: activeWorkspaceCookie, Value: officeAppOffWorkspace},
				{Name: legacyOfficeWorkspaceCookie, Value: officeAppOffWorkspace},
			},
			wantActiveID:    officeAppOnWorkspace,
			wantOfficeState: true,
		},
		{
			name:          "explicit non office workspace falls back to office resolution",
			officeEnabled: true,
			path:          "/office?workspaceId=ws-kanban",
			cookies: []http.Cookie{
				{Name: legacyOfficeWorkspaceCookie, Value: officeAppOnWorkspace},
			},
			wantActiveID:    officeAppOnWorkspace,
			wantOfficeState: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			builder := newOfficeAppsBootBuilder(t, tc.officeEnabled)
			req := officeAppsBootRequest(tc.path, tc.cookies...)
			state := bootInitialState(t.Context(), req, builder.p, webapp.RouteClassification{
				Route: webapp.RouteOffice,
				Path:  "/office",
			})
			if tc.officeEnabled {
				workspaces, ok := state["workspaces"].(map[string]any)
				require.True(t, ok, "office boot carries workspaces")
				require.Equal(t, tc.wantActiveID, workspaces["activeId"])
				settings, ok := state["userSettings"].(map[string]any)
				require.True(t, ok, "office boot carries user settings")
				require.Equal(t, tc.wantActiveID, settings["workspaceId"])
			} else {
				require.NotContains(t, state, "workspaces")
			}
			if tc.wantOfficeState {
				require.Contains(t, state, "office")
			} else {
				require.NotContains(t, state, "office")
			}
		})
	}
}
