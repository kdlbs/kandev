package service

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/auth/authn"
	internaldb "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/orgunit"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceAppsCombinedUnitMove(t *testing.T) {
	f := settingsServices(t)[0]
	ctx := t.Context()
	unitStore, err := orgunit.NewStore(internaldb.NewPool(f.database, f.database))
	require.NoError(t, err)
	units := orgunit.NewService(unitStore, nil)
	root, err := units.EnsureRoot(ctx, "", "Settings org")
	require.NoError(t, err)
	target, err := units.Create(ctx, root.ID, "New unit")
	require.NoError(t, err)
	require.NoError(t, f.gate.PlaceWorkspace(ctx, "settings-row", root.ID))
	f.service.SetUnitPlacer(units)
	before, err := f.gate.GetWorkspace(ctx, "settings-row")
	require.NoError(t, err)
	request := &UpdateWorkspaceRequest{
		UnitID: &target.ID, ExpectedUpdatedAt: &before.UpdatedAt,
		AppPreferences: &models.WorkspaceAppPreferencesPatch{
			Enabled: map[string]*bool{"kanban": settingsPointer(false)},
		},
	}
	_, err = f.service.UpdateWorkspace(ctxAs("settings-owner"), before.ID, request)
	require.ErrorIs(t, err, ErrForbidden)
	afterDenied, err := f.gate.GetWorkspace(ctx, before.ID)
	require.NoError(t, err)
	require.Equal(t, before, afterDenied)
	admin := authn.WithIdentity(ctx, authn.Identity{UserID: "settings-owner", Role: authn.RoleAdmin})
	saved, err := f.service.UpdateWorkspace(admin, before.ID, request)
	require.NoError(t, err)
	require.Equal(t, target.ID, saved.UnitID)
	require.True(t, saved.KanbanOff(false))
	reloaded, err := f.gate.GetWorkspace(ctx, before.ID)
	require.NoError(t, err)
	require.Equal(t, saved, reloaded)
}

func TestWorkspaceAppsFirstSaveFromWorkspaceUpdated(t *testing.T) {
	f := settingsServices(t)[0]
	ctx := ctxAs("settings-owner")
	workspace, err := f.service.UpdateWorkspace(ctx, "settings-row", &UpdateWorkspaceRequest{
		Description: settingsPointer("Before enabling an override"),
	})
	require.NoError(t, err)
	require.Nil(t, workspace.AppPreferences)
	seen := f.bus.GetPublishedEvents()
	require.Len(t, seen, 1)
	require.Equal(t, events.WorkspaceUpdated, seen[0].Type)
	version, err := time.Parse(time.RFC3339Nano, seen[0].Data.(map[string]any)["updated_at"].(string))
	require.NoError(t, err)
	saved, err := f.service.UpdateWorkspace(ctx, workspace.ID, &UpdateWorkspaceRequest{
		ExpectedUpdatedAt: &version,
		AppPreferences: &models.WorkspaceAppPreferencesPatch{
			Enabled: map[string]*bool{"kanban": settingsPointer(false)},
		},
	})
	require.NoError(t, err)
	require.True(t, saved.KanbanOff(false))
}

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

func TestWorkspaceAppsOfficeSwitchStampsResume(t *testing.T) {
	f := settingsServices(t)[0]
	ctx := ctxAs("settings-owner")
	f.service.SetOfficeRuntimeEnabled(true)
	_, err := f.database.Exec(`UPDATE workspaces SET office_workflow_id = 'wf-office' WHERE id = 'settings-row'`)
	require.NoError(t, err)
	set := func(app string, on bool) (*models.Workspace, error) {
		current, err := f.gate.GetWorkspace(ctx, "settings-row")
		require.NoError(t, err)
		return f.service.UpdateWorkspace(ctx, current.ID, &UpdateWorkspaceRequest{
			ExpectedUpdatedAt: &current.UpdatedAt,
			AppPreferences: &models.WorkspaceAppPreferencesPatch{
				Enabled: map[string]*bool{app: &on},
			},
		})
	}

	_, err = set("kanban", false)
	require.ErrorIs(t, err, ErrWorkspaceAppPreferencesInvalid)
	off, err := set("office", false)
	require.NoError(t, err)
	require.True(t, off.AppPreferences.OfficeApp().Off)
	require.True(t, off.AppPreferences.OfficeApp().ResumedAt.IsZero())

	before := time.Now().UTC()
	on, err := set("office", true)
	require.NoError(t, err)
	require.False(t, on.AppPreferences.OfficeApp().Off)
	stored, err := f.gate.GetWorkspace(ctx, "settings-row")
	require.NoError(t, err)
	resumed := stored.AppPreferences.OfficeApp().ResumedAt
	require.False(t, resumed.Before(before))

	// Saving an already-on switch must not move the resume time.
	again, err := set("office", true)
	require.NoError(t, err)
	require.True(t, again.AppPreferences.OfficeApp().ResumedAt.Equal(resumed))
}

func TestWorkspaceAppsDisabledRefusesSwitchesOnly(t *testing.T) {
	f := settingsServices(t)[0]
	f.service.SetWorkspaceAppsEnabled(false)
	ctx := ctxAs("settings-owner")
	before, err := f.gate.GetWorkspace(ctx, "settings-row")
	require.NoError(t, err)
	_, err = f.service.UpdateWorkspace(ctx, before.ID, &UpdateWorkspaceRequest{
		ExpectedUpdatedAt: &before.UpdatedAt,
		AppPreferences: &models.WorkspaceAppPreferencesPatch{
			Enabled: map[string]*bool{models.KanbanAppID: settingsPointer(false)},
		},
	})
	require.ErrorIs(t, err, ErrWorkspaceAppPreferencesInvalid)
	after, err := f.gate.GetWorkspace(ctx, before.ID)
	require.NoError(t, err)
	require.Equal(t, before, after)
	_, err = f.service.UpdateWorkspace(ctx, before.ID, &UpdateWorkspaceRequest{
		Description: settingsPointer("Still editable"),
	})
	require.NoError(t, err)
}
