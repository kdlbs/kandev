package service

import (
	"context"
	"fmt"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"

	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
)

// OrgSecretAuthority validates configuration independently of task delivery.
type OrgSecretAuthority interface {
	ValidateOrgProfileReference(context.Context, string) error
	GetOrgReference(context.Context, string, string) (*secrets.Secret, error)
	ResolveOrgValue(context.Context, secrets.WorkspaceSecretUse, string, string) (string, error)
	AuthorizeOrgSecretTaskUse(context.Context, string, string, string) error
}

// SetOrgSecretAuthority installs native configuration and preflight authority.
func (s *Service) SetOrgSecretAuthority(authority OrgSecretAuthority) {
	s.orgSecrets = authority
	if v, ok := s.agentProfileExecutorValidator.(interface {
		SetOrgSecretValidator(func(context.Context, string, string) (bool, error))
	}); ok {
		v.SetOrgSecretValidator(func(ctx context.Context, id, workspaceID string) (bool, error) {
			if !secrets.IsOrgSecretID(id) {
				return false, nil
			}
			if authority == nil {
				return true, secrets.ErrOrgSecretNotPermitted
			}
			_, err := authority.ResolveOrgValue(ctx, secrets.WorkspaceSecretUse{ValidateOnly: true}, id, workspaceID)
			return true, err
		})
	}
}

func (s *Service) validateProfileSecretReference(ctx context.Context, id string) error {
	if secrets.IsOrgSecretID(id) {
		if s.orgSecrets == nil {
			return secrets.ErrOrgSecretNotPermitted
		}
		return s.orgSecrets.ValidateOrgProfileReference(ctx, id)
	}
	return secrets.ValidateGlobalReference(ctx, s.secretStore, id)
}

func (s *Service) validateOrgRepositoryBinding(ctx context.Context, id, workspaceID string) error {
	if err := s.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeSecretManage); err != nil {
		return err
	}
	if s.orgSecrets == nil {
		return secrets.ErrOrgSecretNotPermitted
	}
	_, err := s.orgSecrets.GetOrgReference(ctx, id, workspaceID)
	return err
}

func unchangedOrgProfileReference(previous [][]models.ProfileEnvVar, key, id string) bool {
	for _, env := range previous {
		for _, entry := range env {
			if entry.Key == key && entry.SecretID == id {
				return true
			}
		}
	}
	return false
}

func unchangedOrgRepositoryReference(previous [][]models.RepositorySecretBinding, key, id string) bool {
	for _, bindings := range previous {
		for _, entry := range bindings {
			if entry.Key == key && entry.SecretID == id {
				return true
			}
		}
	}
	return false
}

func (s *Service) validateOrgExecutorConfigReferences(ctx context.Context, config, previous map[string]string) error {
	if config == nil {
		return nil
	}
	refs, err := remoteauth.SecretReferences(config)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidExecutorConfig, err)
	}
	old, _ := remoteauth.SecretReferences(previous)
	for slot, id := range refs {
		if !secrets.IsOrgSecretID(id) || old[slot] == id {
			continue
		}
		if err := s.validateProfileSecretReference(ctx, id); err != nil {
			return fmt.Errorf("%w: credential reference is not available", ErrInvalidExecutorConfig)
		}
	}
	return nil
}
