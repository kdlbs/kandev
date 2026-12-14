package orchestrator

import (
	"context"

	dynamicruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/dynamic"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"go.uber.org/zap"
)

// sessionAwaitsRecoveryAction reports whether a session needs an operator's
// recovery decision before it can take prompts. An unreadable block remains
// unavailable to automatic promotion, just like an open block.
func (s *Service) sessionAwaitsRecoveryAction(ctx context.Context, session *models.TaskSession) bool {
	if session == nil {
		return false
	}
	routeRequiresRecovery := session.RouteState == dynamicRouteStatusActionRequired
	loader, hasDurableRoute := s.repo.(dynamicRouteStateLoader)
	if hasDurableRoute {
		route, err := loader.LoadRouteState(ctx, session.ID)
		if err != nil {
			s.logger.Debug("cannot read durable route state for primary selection",
				zap.String("session_id", session.ID), zap.Error(err))
			return true
		}
		if authoritative, required := primaryRouteRecoveryAction(route, session.AgentProfileID); authoritative {
			routeRequiresRecovery = required
		}
	}
	if routeRequiresRecovery {
		return true
	}
	block, err := s.GetOpenSessionRecoveryBlock(ctx, session.ID)
	if err != nil {
		s.logger.Debug("cannot read session recovery block for primary selection",
			zap.String("session_id", session.ID), zap.Error(err))
		return true
	}
	return block != nil
}

func primaryRouteRecoveryAction(route *dynamicruntime.RouteState, profileID string) (bool, bool) {
	if route == nil || route.Generation <= 0 || route.LogicalProfileID != profileID {
		return false, false
	}
	return true, route.Status == dynamicRouteStatusActionRequired
}

// resumeAttemptInFlight reports whether a live, unaccepted attempt still owns
// startup. Provider acceptance transfers that ownership before deferred finish.
func (s *Service) resumeAttemptInFlight(sessionID string) bool {
	if sessionID == "" {
		return false
	}
	registry := s.resumeAttemptStore()
	registry.mu.Lock()
	defer registry.mu.Unlock()
	attempt := registry.attempts[sessionID]
	return attempt != nil && attempt.ctx != nil && attempt.ctx.Err() == nil && !attempt.accepted
}
