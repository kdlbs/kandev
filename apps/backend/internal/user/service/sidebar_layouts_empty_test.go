package service

import (
	"testing"

	"github.com/kandev/kandev/internal/user/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApplySidebarLayoutPatchBackfillsEmptyNodesWithDefaults(t *testing.T) {
	settings := &models.UserSettings{
		SidebarLayoutsByWorkspace: map[string]models.SidebarLayout{},
	}
	err := applySidebarLayoutPatch(settings, &UpdateUserSettingsRequest{
		SidebarLayoutState: &models.SidebarLayoutPatch{
			WorkspaceID:      "ws-1",
			ExpectedRevision: 0,
			Layout: &models.SidebarLayout{
				Version:          models.SidebarLayoutVersion,
				NavigationHeight: new(int),
				Nodes:            []models.SidebarLayoutNode{},
			},
		},
	})
	require.NoError(t, err)
	saved, ok := settings.SidebarLayoutsByWorkspace["ws-1"]
	require.True(t, ok)
	assert.Equal(t, models.DefaultSidebarLayout().Nodes, saved.Nodes)
}
