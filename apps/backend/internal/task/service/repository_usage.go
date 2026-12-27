package service

import (
	"context"
	"errors"
	"strings"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

var ErrRepositoryUsageIdentity = errors.New("repository usage requires a user identity")

func (s *Service) ListRepositoryUsage(ctx context.Context, workspaceID string) ([]models.RepositoryUsage, error) {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || (!identity.Synthetic && strings.TrimSpace(identity.UserID) == "") {
		return nil, ErrRepositoryUsageIdentity
	}
	if workspaceID == "" {
		return nil, repoerrors.ErrWorkspaceNotFound
	}
	if err := s.authorizeWorkspaceID(ctx, workspaceID); err != nil {
		return nil, err
	}
	// Task creation records the empty actor for single-user installations.
	actorID, _ := callerScope(ctx)
	return s.repoEntities.ListRepositoryUsage(ctx, workspaceID, actorID)
}
