package backendapp

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

func TestAuthorAccessNeedsWorkbench(t *testing.T) {
	cfg := &config.Config{}
	require.Nil(t, newPluginAuthorAccess(cfg, &auth.Service{}, &taskservice.Service{}))
	cfg.Features.Workbench = true
	require.NotNil(t, newPluginAuthorAccess(cfg, &auth.Service{}, &taskservice.Service{}))
}

type workspaceReaderStub struct {
	workspace *models.Workspace
	err       error
}

func (s workspaceReaderStub) GetWorkspace(context.Context, string) (*models.Workspace, error) {
	return s.workspace, s.err
}

func TestHomeShowsCardsOnlyWithTheWorkspaceAppOff(t *testing.T) {
	off := func(app string) *models.WorkspaceAppPreferences {
		return &models.WorkspaceAppPreferences{Enabled: map[string]bool{app: false}}
	}
	cases := []struct {
		name   string
		reader workspaceReaderStub
		want   bool
	}{
		{"never switched", workspaceReaderStub{workspace: &models.Workspace{}}, false},
		{"Kanban off", workspaceReaderStub{workspace: &models.Workspace{AppPreferences: off(models.KanbanAppID)}}, true},
		{"Office on", workspaceReaderStub{workspace: &models.Workspace{OfficeWorkflowID: "office"}}, false},
		{"Office off", workspaceReaderStub{workspace: &models.Workspace{
			OfficeWorkflowID: "office", AppPreferences: off(models.OfficeAppID)}}, true},
		{"unreadable", workspaceReaderStub{err: errors.New("unavailable")}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, homeShowsCards(t.Context(), tc.reader, "workspace", true))
		})
	}
}
