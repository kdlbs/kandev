package service

import (
	"context"
	"errors"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"

	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// Repository credential assignments retain owner authority independently of repository authorship.
func (s *Service) authorizeRepositorySecretAssignment(ctx context.Context, workspaceID string, inputs []RepositorySecretBindingInput, previous [][]models.RepositorySecretBinding) error {
	if len(previous) == 0 && len(inputs) == 0 {
		return nil
	}
	if len(previous) > 0 && sameRepositorySecretAssignment(inputs, previous[0]) {
		return nil
	}
	return s.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeSecretManage)
}

func sameRepositorySecretAssignment(inputs []RepositorySecretBindingInput, previous []models.RepositorySecretBinding) bool {
	if len(inputs) != len(previous) {
		return false
	}
	retained := make(map[string]string, len(previous))
	for _, binding := range previous {
		retained[binding.Key] = binding.SecretID
	}
	for _, input := range inputs {
		secretID, exists := retained[input.Key]
		if !exists || input.SecretID != secretID {
			return false
		}
		delete(retained, input.Key)
	}
	return true
}

type unboundRepositoryDeleter interface {
	DeleteRepositoryIfUnbound(context.Context, string) (bool, error)
}

func (s *Service) deleteRepositoryWithCredentialAuthority(ctx context.Context, repository *models.Repository) error {
	if err := s.AuthorizeWorkspaceScope(ctx, repository.WorkspaceID, authz.ScopeSecretManage); err == nil {
		return s.repoEntities.DeleteRepository(ctx, repository.ID)
	}
	deleter, ok := s.repoEntities.(unboundRepositoryDeleter)
	if !ok {
		return ErrForbidden
	}
	deleted, err := deleter.DeleteRepositoryIfUnbound(ctx, repository.ID)
	if errors.Is(err, repoerrors.ErrRepositoryActiveTaskSessions) {
		return ErrActiveTaskSessions
	}
	if err != nil {
		return err
	}
	if !deleted {
		return ErrForbidden
	}
	return nil
}

func (s *Service) pruneRepositoryWithCredentialAuthority(ctx context.Context, repository *models.Repository, pruner repositorySessionPruner) (bool, error) {
	if err := s.AuthorizeWorkspaceScope(ctx, repository.WorkspaceID, authz.ScopeSecretManage); err == nil {
		return pruner.DeleteRepositoryIfNoActiveTaskSessions(ctx, repository.ID)
	}
	deleter, ok := s.repoEntities.(unboundRepositoryDeleter)
	if !ok {
		return false, nil
	}
	pruned, err := deleter.DeleteRepositoryIfUnbound(ctx, repository.ID)
	if errors.Is(err, repoerrors.ErrRepositoryActiveTaskSessions) {
		return false, nil
	}
	return pruned, err
}
