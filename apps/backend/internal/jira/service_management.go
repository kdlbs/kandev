package jira

import (
	"context"
	"errors"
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

// persistConfigWithSecret keeps credential replacement ahead of new authority.
// The caller holds oauthCommitMu through persistence and compensation.
func (s *Service) persistConfigWithSecret(ctx context.Context, workspaceID string, existing, next *JiraConfig, value string) error {
	replaceFirst := existing == nil || existing.AuthMethod != next.AuthMethod
	if !replaceFirst || value == "" || s.secrets == nil {
		if err := s.store.UpsertConfigForWorkspace(ctx, workspaceID, next); err != nil {
			return fmt.Errorf("upsert jira config: %w", err)
		}
		return s.storeSuppliedSecret(ctx, workspaceID, value)
	}
	key := SecretKeyForWorkspace(workspaceID)
	existed, err := s.secrets.Exists(ctx, key)
	if err != nil {
		return fmt.Errorf("read previous jira secret: %w", err)
	}
	previous := ""
	if existed {
		previous, err = s.secrets.Reveal(ctx, key)
		if err != nil {
			return fmt.Errorf("read previous jira secret: %w", err)
		}
	}
	if err := s.storeSuppliedSecret(ctx, workspaceID, value); err != nil {
		return err
	}
	if err := s.store.UpsertConfigForWorkspace(ctx, workspaceID, next); err != nil {
		return errors.Join(fmt.Errorf("upsert jira config: %w", err), s.restoreConfigSecret(ctx, key, previous, existed))
	}
	return nil
}

func (s *Service) restoreConfigSecret(ctx context.Context, key, previous string, existed bool) error {
	writeCtx, cancel := oauthPersistenceContext(ctx)
	defer cancel()
	var err error
	if existed {
		err = s.secrets.Set(writeCtx, key, "Jira token", previous)
	} else {
		err = s.secrets.Delete(writeCtx, key)
	}
	if err != nil {
		return fmt.Errorf("restore jira secret: %w", err)
	}
	return nil
}
