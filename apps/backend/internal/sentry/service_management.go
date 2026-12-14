package sentry

import (
	"context"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
)

// SetWorkspaceDecisionAuthorizer wires configuration authority without changing runtime access.
func (s *Service) SetWorkspaceDecisionAuthorizer(authorize func(context.Context, string) (authz.Decision, error)) {
	s.teamManagement.SetAuthorizer(authorize)
}
