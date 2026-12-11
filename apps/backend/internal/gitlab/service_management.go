package gitlab

import (
	"context"
	"github.com/kandev/kandev/internal/authz"
)

// SetWorkspaceDecisionAuthorizer wires configuration authority without changing runtime access.
func (s *Service) SetWorkspaceDecisionAuthorizer(authorize func(context.Context, string) (authz.Decision, error)) {
	s.teamManagement.SetAuthorizer(authorize)
}

func (s *Service) authorizeConfigManagement(ctx context.Context, workspaceID string, requested *bool) (bool, error) {
	existing, err := s.store.GetConfigForWorkspace(ctx, workspaceID)
	if err != nil {
		return false, err
	}
	var authority *bool
	if existing != nil {
		authority = &existing.TeamManaged
	}
	return s.teamManagement.Authorize(ctx, workspaceID, authority, requested)
}

func (s *Service) authorizeExistingConfigManagement(ctx context.Context, workspaceID string) error {
	existing, err := s.store.GetConfigForWorkspace(ctx, workspaceID)
	if err != nil {
		return err
	}
	var authority *bool
	if existing != nil {
		authority = &existing.TeamManaged
	}
	_, err = s.teamManagement.AuthorizeExisting(ctx, workspaceID, authority)
	return err
}

func (s *Service) authorizeAmbientConfig(ctx context.Context, workspaceID, authMethod string) error {
	if authMethod != AuthMethodEnvironment && authMethod != AuthMethodGLab {
		return nil
	}
	protected := false
	_, err := s.teamManagement.Authorize(ctx, workspaceID, &protected, nil)
	return err
}
