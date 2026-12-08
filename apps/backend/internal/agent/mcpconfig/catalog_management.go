package mcpconfig

import "context"

// SetManagementAuthorizer installs the separate authority required for catalog writes.
func (s *CatalogService) SetManagementAuthorizer(authorizer WorkspaceAuthorizer) {
	s.managementAuthorizer = authorizer
}

func (s *CatalogService) authorizeManagement(ctx context.Context, workspaceID string) error {
	if err := s.authorize(ctx, workspaceID); err != nil {
		return err
	}
	if s.managementAuthorizer != nil {
		if err := s.managementAuthorizer(ctx, workspaceID); err != nil {
			return ErrMCPManagementAccess
		}
	}
	return nil
}
