package mcpconfig

import (
	"context"
	"errors"
)

// SetManagementAuthorizer installs the separate authority required for protected catalog writes.
func (s *CatalogService) SetManagementAuthorizer(authorizer WorkspaceAuthorizer) {
	s.managementAuthorizer = authorizer
}

// SetTeamManagementAuthorizer checks the immutable management authority of a catalog row.
func (s *CatalogService) SetTeamManagementAuthorizer(authorizer func(context.Context, string, bool) error) {
	s.teamManagementAuthorizer = authorizer
}

func (s *CatalogService) authorizeManagement(ctx context.Context, workspaceID string, teamManaged ...bool) error {
	if err := s.authorize(ctx, workspaceID); err != nil {
		return err
	}
	if s.teamManagementAuthorizer != nil {
		if err := s.teamManagementAuthorizer(ctx, workspaceID, len(teamManaged) > 0 && teamManaged[0]); err != nil {
			return ErrMCPManagementAccess
		}
		return nil
	}
	if s.managementAuthorizer != nil {
		if err := s.managementAuthorizer(ctx, workspaceID); err != nil {
			return ErrMCPManagementAccess
		}
	}
	return nil
}

func (s *CatalogService) managementProjection(ctx context.Context, definition *MCPServerDefinition) *MCPServerDefinition {
	copy := cloneDefinition(definition)
	if copy != nil {
		copy.CanManage = s.authorizeManagement(ctx, copy.WorkspaceID, copy.TeamManaged) == nil
	}
	return copy
}

// projectConflict keeps late repository conflicts consistent with Get responses.
func (s *CatalogService) projectConflict(ctx context.Context, err error) error {
	var conflict *MCPRevisionConflictError
	if errors.As(err, &conflict) {
		conflict.Current = s.managementProjection(ctx, conflict.Current)
	}
	return err
}
