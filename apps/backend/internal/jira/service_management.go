package jira

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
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

// workspaceCredentialCommitter is the optional native co-located storage path.
// A custom store without it cannot accept fresh credentials safely.
type workspaceCredentialCommitter interface {
	CommitWorkspaceIntegrationCredential(context.Context, *sqlx.DB, string, string, string, func(*sqlx.Tx) error) error
}

// persistConfigWithSecret commits a supplied token and its configuration
// together. The caller holds oauthCommitMu through persistence/cache changes.
func (s *Service) persistConfigWithSecret(ctx context.Context, workspaceID string, next *JiraConfig, value string, resetHealth bool) error {
	if value == "" || s.secrets == nil {
		return s.store.UpsertConfigForWorkspace(ctx, workspaceID, next)
	}
	atomic, ok := s.secrets.(workspaceCredentialCommitter)
	if !ok {
		return fmt.Errorf("atomic workspace integration credential storage is unavailable")
	}
	return atomic.CommitWorkspaceIntegrationCredential(ctx, s.store.db, SecretKeyForWorkspace(workspaceID), "Jira token", value, func(tx *sqlx.Tx) error {
		if err := s.store.upsertConfigForWorkspace(ctx, tx, workspaceID, next); err != nil {
			return fmt.Errorf("upsert jira config: %w", err)
		}
		if resetHealth {
			return s.store.updateAuthHealthForWorkspace(ctx, tx, workspaceID, false, "", time.Now().UTC())
		}
		return nil
	})
}
