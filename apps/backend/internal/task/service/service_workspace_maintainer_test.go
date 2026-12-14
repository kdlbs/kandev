package service

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestMaintainerWorkspaceDefaultsAndLifecycleBoundary(t *testing.T) {
	f := settingsServices(t)
	ctx := ctxAs("maintainer")
	require.NoError(t, f[0].gate.UpsertWorkspaceMember(t.Context(), &models.WorkspaceMember{WorkspaceID: "settings-row", UserID: "maintainer", Role: "maintainer"}))
	row, err := f[0].service.UpdateWorkspace(ctx, "settings-row", &UpdateWorkspaceRequest{Name: settingsPointer("Maintained")})
	require.NoError(t, err)
	require.Equal(t, "Maintained", row.Name)
	before, err := f[0].gate.Repository.GetWorkspace(t.Context(), row.ID)
	require.NoError(t, err)
	for _, request := range []*UpdateWorkspaceRequest{
		{Name: settingsPointer("Forbidden"), UnitID: settingsPointer("another-unit")},
		{Name: settingsPointer("Forbidden"), Visibility: settingsPointer("org")},
	} {
		_, err := f[0].service.UpdateWorkspace(ctx, row.ID, request)
		require.ErrorIs(t, err, ErrForbidden)
		stored, err := f[0].gate.Repository.GetWorkspace(t.Context(), row.ID)
		require.NoError(t, err)
		require.Equal(t, before, stored)
	}
	require.ErrorIs(t, f[0].service.DeleteWorkspace(ctx, row.ID), ErrForbidden)
}
