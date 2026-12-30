package service

import (
	"errors"
	"fmt"
	"maps"

	"github.com/kandev/kandev/internal/task/models"
)

var ErrWorkspaceAppPreferencesInvalid = errors.New("invalid workspace app preferences")

func (s *Service) SetOfficeRuntimeEnabled(enabled bool) {
	s.workspaceAppsOfficeEnabled = enabled
}

func (s *Service) mergeWorkspaceAppPreferences(workspace *models.Workspace, req *UpdateWorkspaceRequest) (*models.WorkspaceAppPreferences, error) {
	patch := req.AppPreferences
	if patch == nil {
		return nil, nil
	}
	if req.ExpectedUpdatedAt == nil {
		return nil, fmt.Errorf("%w: expected_updated_at is required", ErrWorkspaceAppPreferencesInvalid)
	}
	next := &models.WorkspaceAppPreferences{Enabled: map[string]bool{}}
	if current := workspace.AppPreferences; current != nil {
		maps.Copy(next.Enabled, current.Enabled)
		next.Home = current.Home
	}
	eligible := workspace.IsKanbanEligible(s.workspaceAppsOfficeEnabled)
	for id, enabled := range patch.Enabled {
		if id != models.KanbanAppID || !eligible || enabled == nil {
			return nil, fmt.Errorf("%w: invalid app switch", ErrWorkspaceAppPreferencesInvalid)
		}
		next.Enabled[id] = *enabled
	}
	if patch.Home != nil {
		enabled, set := next.Enabled[models.KanbanAppID]
		if *patch.Home != models.KanbanAppID || !eligible || (set && !enabled) {
			return nil, fmt.Errorf("%w: Home must name an enabled app", ErrWorkspaceAppPreferencesInvalid)
		}
		next.Home = *patch.Home
	}
	return next, nil
}
