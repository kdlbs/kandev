package service

import (
	"testing"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceAppsRevocationInvalidatesReaderWithoutWorkspaceData(t *testing.T) {
	f := settingsServices(t)[0]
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

// @covers AC-UI-WORKSPACE-APPS-001.1
func TestWorkspaceAppsSaveAndConflicts(t *testing.T) {
	f := settingsServices(t)
	ctx := t.Context()
	before, err := f[0].gate.GetWorkspace(ctx, "settings-row")
	require.NoError(t, err)
	req := &UpdateWorkspaceRequest{
		ExpectedUpdatedAt: &before.UpdatedAt,
		AppPreferences: &models.WorkspaceAppPreferencesPatch{
			Enabled: map[string]*bool{"kanban": settingsPointer(false)},
		},
	}
	require.NoError(t, f[0].gate.UpsertWorkspaceMember(ctx, &models.WorkspaceMember{
		WorkspaceID: before.ID, UserID: "viewer", Role: "viewer",
	}))
	_, err = f[0].service.UpdateWorkspace(ctxAs("viewer"), before.ID, req)
	require.ErrorIs(t, err, ErrForbidden)

	updated, err := f[0].service.UpdateWorkspace(ctxAs("settings-owner"), before.ID, req)
	require.NoError(t, err)
	require.True(t, updated.KanbanOff(false))
	seen := f[0].bus.GetPublishedEvents()
	require.Len(t, seen, 1)
	require.Equal(t, updated.AppPreferences, seen[0].Data.(map[string]any)["app_preferences"])

	req.AppPreferences.Enabled["kanban"] = settingsPointer(true)
	_, err = f[1].service.UpdateWorkspace(ctx, before.ID, req)
	require.ErrorIs(t, err, repoerrors.ErrTaskVersionConflict)
	req.ExpectedUpdatedAt = &updated.UpdatedAt
	req.AppPreferences.Enabled["future"] = settingsPointer(true)
	_, err = f[1].service.UpdateWorkspace(ctx, before.ID, req)
	require.ErrorIs(t, err, ErrWorkspaceAppPreferencesInvalid)
	loaded, err := f[1].gate.GetWorkspace(ctx, before.ID)
	require.NoError(t, err)
	require.Equal(t, updated.AppPreferences, loaded.AppPreferences)
}

func TestWorkspaceAppsSelectedHomeRemainsDormant(t *testing.T) {
	f := settingsServices(t)[0]
	ctx := t.Context()
	before, err := f.gate.GetWorkspace(ctx, "settings-row")
	require.NoError(t, err)
	change := &UpdateWorkspaceRequest{
		ExpectedUpdatedAt: &before.UpdatedAt,
		AppPreferences: &models.WorkspaceAppPreferencesPatch{
			Home: settingsPointer("future"),
		},
	}
	_, err = f.service.UpdateWorkspace(ctx, before.ID, change)
	require.ErrorIs(t, err, ErrWorkspaceAppPreferencesInvalid)
	change.AppPreferences.Home = settingsPointer("kanban")
	enabled, err := f.service.UpdateWorkspace(ctx, before.ID, change)
	require.NoError(t, err)
	change.AppPreferences.Enabled = map[string]*bool{"kanban": settingsPointer(false)}
	change.ExpectedUpdatedAt = &enabled.UpdatedAt
	_, err = f.service.UpdateWorkspace(ctx, before.ID, change)
	require.ErrorIs(t, err, ErrWorkspaceAppPreferencesInvalid)
	change.AppPreferences.Home = nil
	disabled, err := f.service.UpdateWorkspace(ctx, before.ID, change)
	require.NoError(t, err)
	require.Equal(t, "kanban", disabled.AppPreferences.Home)
	require.True(t, disabled.KanbanOff(false))
}
