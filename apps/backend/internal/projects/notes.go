package projects

import (
	"context"
	"strings"

	"github.com/kandev/kandev/internal/authz"
)

const projectNotesPath = "notes.md"

// ReadNotes returns canonical notes.md content and its revision hash through
// the session-bound coordinator boundary.
func (s *Service) ReadNotes(ctx context.Context, coordinatorTaskID string) (string, string, error) {
	if _, project, err := s.resolveCoordinator(ctx, coordinatorTaskID); err != nil {
		return "", "", err
	} else {
		if s.context == nil {
			return "", "", ErrContextUnavailable
		}
		if _, err := s.store.Get(ctx, project.WorkspaceID, project.ID); err != nil {
			return "", "", err
		}
		return s.context.ReadFile(project.ID, projectNotesPath)
	}
}

// WriteNotes writes canonical notes.md with expected revision fencing.
func (s *Service) WriteNotes(ctx context.Context, coordinatorTaskID, content, expectedRevision string) (string, error) {
	_, project, err := s.resolveCoordinator(ctx, coordinatorTaskID)
	if err != nil {
		return "", err
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, project.WorkspaceID, authz.ScopeTaskWrite); err != nil {
		return "", err
	}
	if s.context == nil {
		return "", ErrContextUnavailable
	}
	if strings.TrimSpace(expectedRevision) == "" {
		return "", ErrContextConflict
	}
	return s.context.WriteFile(project.ID, projectNotesPath, expectedRevision, []byte(content))
}
