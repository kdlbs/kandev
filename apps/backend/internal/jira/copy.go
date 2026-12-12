package jira

import (
	"context"
	"errors"
	"fmt"
)

// ErrSameWorkspace is returned when a copy targets the same workspace it reads
// from.
var ErrSameWorkspace = errors.New("jira: source and target workspaces are the same")

// ErrNothingToCopy is returned when the source workspace has no Jira config.
var ErrNothingToCopy = errors.New("jira: source workspace has no configuration to copy")

// ErrOAuthConfigCopyUnsupported prevents two workspaces from sharing one
// rotating refresh-token lineage. The target must complete its own OAuth flow.
var ErrOAuthConfigCopyUnsupported = errors.New("jira: OAuth connections cannot be copied; reconnect the target workspace")

// CopyConfigToWorkspace copies the Jira provider config and credential (token)
// from sourceWorkspaceID to targetWorkspaceID. Watchers are intentionally out
// of scope — only the connection settings and secret are duplicated.
func (s *Service) CopyConfigToWorkspace(ctx context.Context, sourceWorkspaceID, targetWorkspaceID string) (*JiraConfig, error) {
	s.oauthCommitMu.Lock()
	defer s.oauthCommitMu.Unlock()
	// Authorize BOTH workspaces up front. The integration middleware only
	// authorizes the source (workspace_id query param); the target arrives in the
	// request body and is otherwise unchecked, so a caller could copy their config
	// and credential into another user's workspace by naming its ID here. Guard
	// before any target mutation, including its health reset.
	sourceWorkspaceID, err := s.resolveWorkspaceID(ctx, sourceWorkspaceID)
	if err != nil {
		return nil, err
	}
	targetWorkspaceID, err = s.resolveWorkspaceID(ctx, targetWorkspaceID)
	if err != nil {
		return nil, err
	}
	if sourceWorkspaceID == targetWorkspaceID {
		return nil, ErrSameWorkspace
	}
	cfg, err := s.store.GetConfigForWorkspace(ctx, sourceWorkspaceID)
	if err != nil {
		return nil, fmt.Errorf("read source jira config: %w", err)
	}
	if cfg == nil {
		return nil, ErrNothingToCopy
	}
	if cfg.AuthMethod == AuthMethodOAuth {
		return nil, ErrOAuthConfigCopyUnsupported
	}
	if _, err := s.teamManagement.Authorize(ctx, sourceWorkspaceID, &cfg.TeamManaged, nil); err != nil {
		return nil, err
	}
	if _, err := s.authorizeConfigManagement(ctx, targetWorkspaceID, nil); err != nil {
		return nil, err
	}
	secret, err := s.revealSecret(ctx, sourceWorkspaceID)
	if err != nil {
		return nil, fmt.Errorf("read source jira secret: %w", err)
	}
	// An empty Secret means "keep existing" in SetConfigForWorkspace, so copying
	// from a workspace without a stored token would leave the target on its old
	// credential paired with the copied site/email. Treat that as nothing to copy.
	if secret == "" {
		return nil, ErrNothingToCopy
	}
	req := &SetConfigRequest{
		SiteURL:           cfg.SiteURL,
		Email:             cfg.Email,
		AuthMethod:        cfg.AuthMethod,
		InstanceType:      cfg.InstanceType,
		DefaultProjectKey: cfg.DefaultProjectKey,
		Secret:            secret,
	}
	// Reset copied-credential health in the same transaction as the token/config
	// pair. Rejected writes leave the previous connection and health unchanged.
	return s.setConfigForWorkspaceLocked(ctx, targetWorkspaceID, req, true)
}
