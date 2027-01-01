package service

import (
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

var ErrWorkspaceAppPreferencesInvalid = errors.New("invalid workspace app preferences")

func (s *Service) SetOfficeRuntimeEnabled(enabled bool) {
	s.workspaceAppsOfficeEnabled = enabled
}

// SetWorkspaceAppsEnabled is configured before serving requests. While
// disabled, requests to change a workspace's app switches are refused.
func (s *Service) SetWorkspaceAppsEnabled(enabled bool) {
	s.workspaceAppsDisabled = !enabled
}

func (s *Service) WorkspaceAppsEnabled() bool {
	return !s.workspaceAppsDisabled
}

func (s *Service) mergeWorkspaceAppPreferences(workspace *models.Workspace, req *UpdateWorkspaceRequest) (*models.WorkspaceAppPreferences, error) {
	patch := req.AppPreferences
	if patch == nil {
		return nil, nil
	}
	if s.workspaceAppsDisabled {
		return nil, fmt.Errorf("%w: workspace apps are turned off", ErrWorkspaceAppPreferencesInvalid)
	}
	if req.ExpectedUpdatedAt == nil {
		return nil, fmt.Errorf("%w: expected_updated_at is required", ErrWorkspaceAppPreferencesInvalid)
	}
	next := &models.WorkspaceAppPreferences{Enabled: map[string]bool{}}
	if current := workspace.AppPreferences; current != nil {
		maps.Copy(next.Enabled, current.Enabled)
		next.Home = current.Home
		next.OfficeResumedAt = current.OfficeResumedAt
	}
	eligible := s.eligibleWorkspaceApps(workspace)
	for id, enabled := range patch.Enabled {
		if !eligible[id] || enabled == nil {
			return nil, fmt.Errorf("%w: invalid app switch", ErrWorkspaceAppPreferencesInvalid)
		}
		if id == models.OfficeAppID && *enabled && !next.Enabled[id] {
			resumed := time.Now().UTC()
			next.OfficeResumedAt = &resumed
		}
		next.Enabled[id] = *enabled
	}
	if patch.Home != nil {
		enabled, set := next.Enabled[*patch.Home]
		if !eligible[*patch.Home] || (set && !enabled) {
			return nil, fmt.Errorf("%w: Home must name an enabled app", ErrWorkspaceAppPreferencesInvalid)
		}
		next.Home = *patch.Home
	}
	return next, nil
}

// eligibleWorkspaceApps names the apps this workspace can switch. An Office
// workspace has Office, every other workspace has Kanban.
func (s *Service) eligibleWorkspaceApps(workspace *models.Workspace) map[string]bool {
	if workspace.IsKanbanEligible(s.workspaceAppsOfficeEnabled) {
		return map[string]bool{models.KanbanAppID: true}
	}
	return map[string]bool{models.OfficeAppID: true}
}
