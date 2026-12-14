package orchestrator

import (
	"context"
	"errors"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/dynamic"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/watcher"
	"go.uber.org/zap"
)

func (s *Service) canClearTierChainForSuccess(data watcher.AgentEventData) bool {
	if s.repo == nil || s.profileExecutionResolver == nil || !s.profileExecutionResolver.OrderedTiersEnabled() {
		return false
	}
	if !s.currentUnclassifiedStreakEvent(data, false) {
		return false
	}
	observed := s.withPromptAttemptEvidence(data)
	return observed.EvidenceKnown && (observed.OutputObserved || observed.EffectObserved)
}

// Chain completion is independent of the unclassified-counter reset episode:
// current output may already have cleared that counter before turn completion.
func (s *Service) clearTierChainForCurrentSuccess(ctx context.Context, data watcher.AgentEventData) {
	if !s.canClearTierChainForSuccess(data) {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	session, err := s.repo.GetTaskSession(cleanupCtx, data.SessionID)
	if err != nil || !validUnclassifiedStreakEventSession(session, data) {
		return
	}
	task, err := s.repo.GetTask(cleanupCtx, data.TaskID)
	if err != nil || task == nil || task.ID != session.TaskID {
		return
	}
	err = s.profileExecutionResolver.ClearSelectionChain(cleanupCtx, session.ID, session.RouteGeneration, session.ExecutionProfileID)
	if err != nil && !errors.Is(err, dynamic.ErrStaleGeneration) && !errors.Is(err, dynamic.ErrRouteStateNotFound) {
		s.logger.Debug("could not end dynamic selection chain after current success", zap.String("session_id", session.ID), zap.Error(err))
	}
}
