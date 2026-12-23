package service

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/authz"
)

// SessionEnvironmentKeptStore stores the settings revision whose old values
// the user chose to keep for a session's current launch record.
type SessionEnvironmentKeptStore interface {
	SetSessionLaunchEnvironmentKept(ctx context.Context, sessionID, revision string) (bool, error)
	GetSessionLaunchEnvironmentKept(ctx context.Context, sessionID string) (string, error)
}

var errSessionEnvironmentKeptUnavailable = errors.New("session environment kept store is not configured")

// SetSessionEnvironmentKeptStore enables Keep old values.
func (s *Service) SetSessionEnvironmentKeptStore(store SessionEnvironmentKeptStore) {
	s.sessionEnvironmentKept = store
}

// KeepSessionEnvironment stores revision as kept for the session, or clears
// the choice when revision is empty. It requires task write access. stored is
// false when the session has no launch record.
func (s *Service) KeepSessionEnvironment(ctx context.Context, sessionID, revision string) (bool, error) {
	if s.sessionEnvironmentKept == nil {
		return false, errSessionEnvironmentKeptUnavailable
	}
	session, err := s.sessions.GetTaskSession(ctx, sessionID)
	if err != nil {
		return false, err
	}
	if err := s.AuthorizeTaskScope(ctx, session.TaskID, authz.ScopeTaskWrite); err != nil {
		return false, err
	}
	return s.sessionEnvironmentKept.SetSessionLaunchEnvironmentKept(ctx, sessionID, revision)
}

// SessionEnvironmentKeptRevision returns the session's kept revision, or ""
// when none is kept. It requires task read access.
func (s *Service) SessionEnvironmentKeptRevision(ctx context.Context, sessionID string) (string, error) {
	if s.sessionEnvironmentKept == nil {
		return "", nil
	}
	if _, err := s.GetTaskSession(ctx, sessionID); err != nil {
		return "", err
	}
	return s.sessionEnvironmentKept.GetSessionLaunchEnvironmentKept(ctx, sessionID)
}
