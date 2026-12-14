package github

import (
	"context"
	"errors"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/integrations/workspacescope"
)

// SetWorkspaceDecisionAuthorizer wires configuration authority without changing runtime access.
func (s *Service) SetWorkspaceDecisionAuthorizer(authorize func(context.Context, string) (authz.Decision, error)) {
	s.teamManagement.SetAuthorizer(authorize)
}

// SetInstallationActorContext restores the current initiating account for public installation callbacks.
func (s *Service) SetInstallationActorContext(resolve func(context.Context, string) (context.Context, error)) {
	s.installationActorContext = resolve
}

func (r *serviceAppConnectionStore) InstallationActorContext(ctx context.Context, userID string) (context.Context, error) {
	if resolve := r.service.installationActorContext; resolve != nil {
		actorCtx, err := resolve(ctx, userID)
		if err != nil {
			return nil, errors.Join(workspacescope.ErrManagementForbidden, err)
		}
		return actorCtx, nil
	}
	if identity, ok := authn.IdentityFromContext(ctx); ok && identity.UserID == userID && !identity.Synthetic {
		return ctx, nil
	}
	if r.service.teamManagement.Configured() {
		return nil, workspacescope.ErrManagementForbidden
	}
	return ctx, nil
}

func (s *Service) authorizeConnectionManagement(ctx context.Context, workspaceID string, existing *WorkspaceConnection, requested *bool) (bool, error) {
	var authority *bool
	if existing != nil {
		authority = &existing.TeamManaged
	}
	return s.teamManagement.Authorize(ctx, workspaceID, authority, requested)
}

func (r *serviceAppConnectionStore) AuthorizeConnectionManagement(ctx context.Context, workspaceID string, requested *bool) (bool, error) {
	existing, err := r.service.store.GetWorkspaceConnection(ctx, workspaceID)
	if err != nil {
		return false, err
	}
	return r.service.authorizeConnectionManagement(ctx, workspaceID, existing, requested)
}

// lockWorkspaceConnectionPair keeps copied metadata and credentials in one source lifetime.
func (s *Service) lockWorkspaceConnectionPair(first, second string) func() {
	firstIndex, secondIndex := s.workspaceConnectionMutationIndex(first), s.workspaceConnectionMutationIndex(second)
	if firstIndex > secondIndex {
		firstIndex, secondIndex = secondIndex, firstIndex
	}
	firstLock := &s.connectionMutationLocks[firstIndex]
	firstLock.Lock()
	if firstIndex == secondIndex {
		return firstLock.Unlock
	}
	secondLock := &s.connectionMutationLocks[secondIndex]
	secondLock.Lock()
	return func() { secondLock.Unlock(); firstLock.Unlock() }
}
