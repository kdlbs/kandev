package orchestrator

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"go.uber.org/zap"
)

const blockBackgroundRequestsTimeout = 5 * time.Second

// sessionHasLivePendingPermission reports whether agentctl still holds a live
// foreground permission request for the session. A request from a background
// subagent does not hold the foreground. Ordinary queued work and
// automatic queue drains must stay parked while a person owns that request;
// only an explicit interrupt that stops the cycle can supersede it. Failures
// fail closed so a queue cannot dispatch past an unreadable pending action.
func (s *Service) sessionHasLivePendingPermission(ctx context.Context, sessionID string) bool {
	return s.sessionHasPendingPermissionWhere(ctx, sessionID, func(p streams.PendingAgentPermission) bool {
		return !p.Background
	})
}

// sessionHasAnyPendingPermission includes requests from background subagents,
// which a cancellation withdraws together with the foreground.
func (s *Service) sessionHasAnyPendingPermission(ctx context.Context, sessionID string) bool {
	return s.sessionHasPendingPermissionWhere(ctx, sessionID, func(streams.PendingAgentPermission) bool {
		return true
	})
}

func (s *Service) sessionHasPendingPermissionWhere(
	ctx context.Context, sessionID string, match func(streams.PendingAgentPermission) bool,
) bool {
	permissions, err := s.pendingPermissionsForProjection(ctx, sessionID)
	return err != nil || slices.ContainsFunc(permissions, match)
}

func (s *Service) pendingPermissionsForProjection(ctx context.Context, sessionID string) ([]streams.PendingAgentPermission, error) {
	if sessionID == "" || s.executor == nil {
		return nil, nil
	}
	permissions, err := s.executor.ListPendingPermissions(ctx, sessionID)
	if errors.Is(err, executor.ErrExecutionNotFound) {
		return nil, nil
	}
	return permissions, err
}

// blockBackgroundRequests applies a stop to background subagents that can
// outlive the settled foreground turn.
func (s *Service) blockBackgroundRequests(ctx context.Context, sessionID string) {
	blocker, ok := s.agentManager.(interface {
		BlockBackgroundRequestsBySessionID(context.Context, string) error
	})
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, blockBackgroundRequestsTimeout)
	defer cancel()
	if err := blocker.BlockBackgroundRequestsBySessionID(ctx, sessionID); err != nil {
		s.logger.Warn("failed to block background subagent requests after stop",
			zap.String("session_id", sessionID), zap.Error(err))
	}
}
