package backendapp

import (
	"net/http/httptest"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/webapp"
	"github.com/stretchr/testify/require"
)

// @covers AC-UI-WORKSPACE-APPS-001.2
func TestWorkspaceAppsBootOmitsDisabledListings(t *testing.T) {
	f := newJourneyReadFixture(t, 1)
	ctx := t.Context()
	f.assertHomeSnapshot(t, f.homeSnapshot(ctx))
	for _, path := range []string{"/threads", "/plugin-page"} {
		req := httptest.NewRequest("GET", path+"?workspaceId="+f.workspaceID, nil)
		f.assertHomeSnapshot(t, bootInitialState(ctx, req, f.params, webapp.ClassifyRoute(path)))
	}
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
			require.Nil(t, bootRouteData(ctx, req, f.params, route))
		})
	}
}

func TestWorkspaceAppsBootRejectsUnknownListingScope(t *testing.T) {
	f := newJourneyReadFixture(t, 1)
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
