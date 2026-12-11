package jira

import (
	"context"
	"fmt"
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

// rejectOrphanCredential prevents a new connection from adopting a retained token after failed cleanup.
func (s *Service) rejectOrphanCredential(ctx context.Context, workspaceID string, req *SetConfigRequest) error {
	if req.Secret != "" || s.secrets == nil {
		return nil
	}
	existing, err := s.store.GetConfigForWorkspace(ctx, workspaceID)
	if err != nil {
		return err
	}
	if existing != nil {
		if existing.AuthMethod == AuthMethodOAuth && req.AuthMethod != AuthMethodOAuth {
			return ErrInvalidConfig
		}
		return nil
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
	if err := s.secrets.Set(ctx, SecretKeyForWorkspace(workspaceID), "Jira token", value); err != nil {
		return fmt.Errorf("store jira secret: %w", err)
	}
	return nil
}
