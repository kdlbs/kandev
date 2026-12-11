package github

import (
	"context"
	"github.com/kandev/kandev/internal/authz"
)

// SetWorkspaceDecisionAuthorizer wires configuration authority without changing runtime access.
func (s *Service) SetWorkspaceDecisionAuthorizer(authorize func(context.Context, string) (authz.Decision, error)) {
	s.teamManagement.SetAuthorizer(authorize)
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
