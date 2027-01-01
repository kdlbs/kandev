package service

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceAppsRevocationInvalidatesReaderWithoutWorkspaceData(t *testing.T) {
	f := settingsServices(t)[0]
	f.service.SetWorkspaceAppsEnabled(true)
	workspaceID := "settings-row"
	require.NoError(t, f.gate.UpsertWorkspaceMember(t.Context(), &models.WorkspaceMember{
		WorkspaceID: workspaceID, UserID: "viewer", Role: "viewer",
	}))
	require.NoError(t, f.service.RemoveWorkspaceMember(ctxAs("settings-owner"), workspaceID, "viewer"))
	seen := f.bus.GetPublishedEvents()
	require.Len(t, seen, 2)
	require.Equal(t, events.UserWorkspaceAccessInvalidated, seen[1].Type)
	require.Equal(t, map[string]any{"user_id": "viewer"}, seen[1].Data)
	require.Equal(t, events.WorkspaceUpdated, seen[0].Type)
	readable, err := f.service.ListWorkspaces(ctxAs("viewer"))
	require.NoError(t, err)
	for _, workspace := range readable {
		require.NotEqual(t, workspaceID, workspace.ID)
	}
}

func TestWorkbenchOffDoesNotPublishWorkspaceAccessInvalidation(t *testing.T) {
	f := settingsServices(t)[0]
	f.service.SetWorkspaceAppsEnabled(false)
	workspaceID := "settings-row"
	require.NoError(t, f.gate.UpsertWorkspaceMember(t.Context(), &models.WorkspaceMember{
		WorkspaceID: workspaceID, UserID: "viewer", Role: "viewer",
	}))
	require.NoError(t, f.service.RemoveWorkspaceMember(ctxAs("settings-owner"), workspaceID, "viewer"))
	for _, event := range f.bus.GetPublishedEvents() {
		require.NotEqual(t, events.UserWorkspaceAccessInvalidated, event.Type)
	}
}

func TestWorkbenchOffWorkspaceUpdateMatchesMainEventPayload(t *testing.T) {
	f := settingsServices(t)[0]
	f.service.SetWorkspaceAppsEnabled(false)
	updatedAt := time.Date(2026, 12, 31, 12, 13, 14, 123_000_000, time.UTC)
	f.service.publishWorkspaceEvent(t.Context(), events.WorkspaceUpdated, &models.Workspace{
		ID:             "settings-row",
		Name:           "Before",
		CreatedAt:      updatedAt.Add(-time.Hour),
		UpdatedAt:      updatedAt,
		AppPreferences: &models.WorkspaceAppPreferences{Enabled: map[string]bool{"kanban": false}, Home: "kanban"},
	})

	seen := f.bus.GetPublishedEvents()
	require.Len(t, seen, 1)
	data, ok := seen[0].Data.(map[string]interface{})
	require.True(t, ok)
	require.NotContains(t, data, "app_preferences")
	require.Equal(t, updatedAt.Format(time.RFC3339), data["updated_at"])
}
