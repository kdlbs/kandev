package projects

import (
	"context"

	"github.com/kandev/kandev/internal/authz"
)

func (s *Service) ListContext(ctx context.Context, workspaceID, projectID, path string) ([]ContextEntry, error) {
	if err := s.requireEnabled(); err != nil {
		return nil, err
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeWorkspaceRead); err != nil {
		return nil, err
	}
	if s.context == nil {
		return nil, ErrContextUnavailable
	}
	if _, err := s.store.Get(ctx, workspaceID, projectID); err != nil {
		return nil, err
	}
	return s.context.List(projectID, path)
}

func (s *Service) ReadContextFile(ctx context.Context, workspaceID, projectID, path string) (string, string, error) {
	if err := s.requireEnabled(); err != nil {
		return "", "", err
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeWorkspaceRead); err != nil {
		return "", "", err
	}
	if s.context == nil {
		return "", "", ErrContextUnavailable
	}
	if _, err := s.store.Get(ctx, workspaceID, projectID); err != nil {
		return "", "", err
	}
	return s.context.ReadFile(projectID, path)
}

func (s *Service) WriteContextFile(ctx context.Context, workspaceID, projectID, path, expectedHash string, content []byte) (string, error) {
	if err := s.requireEnabled(); err != nil {
		return "", err
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeTaskWrite); err != nil {
		return "", err
	}
	if s.context == nil {
		return "", ErrContextUnavailable
	}
	if _, err := s.store.Get(ctx, workspaceID, projectID); err != nil {
		return "", err
	}
	return s.context.WriteFile(projectID, path, expectedHash, content)
}
