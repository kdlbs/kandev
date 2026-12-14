package linear

import (
	"context"
	"fmt"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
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

// rejectOrphanCredential prevents a new connection from adopting a retained token after failed cleanup.
func (s *Service) rejectOrphanCredential(ctx context.Context, workspaceID, supplied string) error {
	if supplied != "" || s.secrets == nil {
		return nil
	}
	existing, err := s.store.GetConfigForWorkspace(ctx, workspaceID)
	if err != nil || existing != nil {
		return err
	}
	exists, err := s.secretExists(ctx, workspaceID)
	if err != nil {
		return err
	}
	if exists {
		return ErrInvalidConfig
	}
	return nil
}

func (s *Service) storeSuppliedSecret(ctx context.Context, workspaceID, value string) error {
	if value == "" || s.secrets == nil {
		return nil
	}
	if err := s.secrets.Set(ctx, SecretKeyForWorkspace(workspaceID), "Linear API key", value); err != nil {
		return fmt.Errorf("store linear secret: %w", err)
	}
	return nil
}
