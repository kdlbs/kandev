package gitlab

import (
	"context"
	"errors"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/integrations/workspacescope"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

const configTestFailedMessage = "GitLab connection test failed"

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

// TestConfigForWorkspace probes supplied or stored settings without persisting.
// The HTTP handler uses authorization errors to select the denial status.
func (s *Service) TestConfigForWorkspace(ctx context.Context, workspaceID string, req *SetConfigRequest) (*TestConnectionResult, error) {
	cfg, token, err := s.resolveTestConfig(ctx, strings.TrimSpace(workspaceID), req)
	if err != nil {
		if errors.Is(err, workspacescope.ErrManagementForbidden) || errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
			return nil, err
		}
		return &TestConnectionResult{Error: publicConfigError(err)}, nil
	}
	client, err := s.buildWorkspaceClient(ctx, cfg, token)
	if err != nil {
		return &TestConnectionResult{Error: configTestFailedMessage}, nil
	}
	username, err := client.GetAuthenticatedUser(ctx)
	if err != nil {
		return &TestConnectionResult{Error: configTestFailedMessage}, nil
	}
	return &TestConnectionResult{OK: username != "", Username: username}, nil
}

func publicConfigError(err error) string {
	switch {
	case errors.Is(err, ErrWorkspaceRequired):
		return "workspace_id required"
	case errors.Is(err, ErrInvalidConfig):
		return err.Error()
	default:
		return configTestFailedMessage
	}
}

func (s *Service) resolveTestConfig(ctx context.Context, workspaceID string, req *SetConfigRequest) (*GitLabConfig, string, error) {
	s.configMutationMu.Lock()
	defer s.configMutationMu.Unlock()
	if err := s.authorizeWorkspaceAccess(ctx, workspaceID); err != nil {
		return nil, "", err
	}
	if _, err := s.authorizeConfigManagement(ctx, workspaceID, nil); err != nil {
		return nil, "", err
	}
	return s.resolveConfigRequest(ctx, workspaceID, req)
}
