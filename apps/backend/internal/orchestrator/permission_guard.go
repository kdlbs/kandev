package orchestrator

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/orchestrator/executor"
)

// sessionHasLivePendingPermission reports whether agentctl still holds a live
// provider permission request for the session. Ordinary queued work and
// automatic queue drains must stay parked while a person owns that request;
// only an explicit interrupt that stops the cycle can supersede it. Failures
// fail closed so a queue cannot dispatch past an unreadable pending action.
func (s *Service) sessionHasLivePendingPermission(ctx context.Context, sessionID string) bool {
	if sessionID == "" || s.executor == nil {
		return false
	}
	permissions, err := s.executor.ListPendingPermissions(ctx, sessionID)
	if errors.Is(err, executor.ErrExecutionNotFound) {
		return false
	}
	if err != nil {
		return true
	}
	return len(permissions) > 0
}
