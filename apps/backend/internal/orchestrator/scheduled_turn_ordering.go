package orchestrator

import (
	"context"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
)

const maxCompletedScheduledTurnsPerSession = 16

type scheduledTurnOrderState struct {
	completed []string
	turnIDs   map[string]string
}

func (s *Service) scheduledTurnOrderLocked(sessionID string) *scheduledTurnOrderState {
	if s.scheduledTurnOrder == nil {
		s.scheduledTurnOrder = make(map[string]*scheduledTurnOrderState)
	}
	state := s.scheduledTurnOrder[sessionID]
	if state == nil {
		state = &scheduledTurnOrderState{turnIDs: make(map[string]string)}
		s.scheduledTurnOrder[sessionID] = state
	}
	return state
}

func (s *Service) recordScheduledTurnTurnID(
	ctx context.Context, sessionID, scheduledTurnID, turnID string, created bool,
) {
	if sessionID == "" || scheduledTurnID == "" || turnID == "" {
		return
	}
	if !created {
		if !s.scheduledTurnMetadataMatches(ctx, sessionID, scheduledTurnID, turnID) {
			return
		}
	}
	s.scheduledTurnOrderMu.Lock()
	state := s.scheduledTurnOrderLocked(sessionID)
	previous := state.turnIDs[scheduledTurnID]
	state.turnIDs[scheduledTurnID] = turnID
	s.scheduledTurnOrderMu.Unlock()
	if previous == turnID || s.turnService == nil {
		return
	}
	if err := s.turnService.PatchTurnMetadata(ctx, sessionID, turnID, map[string]interface{}{
		models.TurnMetaKeyScheduledTurnID: scheduledTurnID,
	}); err != nil {
		s.logger.Warn("failed to attribute scheduled turn to active turn",
			zap.String("session_id", sessionID),
			zap.String("turn_id", turnID),
			zap.Error(err))
	}
}

func (s *Service) scheduledTurnMetadataMatches(
	ctx context.Context, sessionID, scheduledTurnID, turnID string,
) bool {
	if s.turnService == nil || turnID == "" {
		return false
	}
	turn, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil || turn == nil || turn.ID != turnID {
		return false
	}
	return models.StringFromAny(turn.Metadata[models.TurnMetaKeyScheduledTurnID]) == scheduledTurnID
}

func (s *Service) scheduledTurnStartAllowed(sessionID, scheduledTurnID string) bool {
	if scheduledTurnID == "" {
		return true
	}
	s.scheduledTurnOrderMu.Lock()
	defer s.scheduledTurnOrderMu.Unlock()
	state := s.scheduledTurnOrder[sessionID]
	if state == nil {
		return true
	}
	for _, completed := range state.completed {
		if completed == scheduledTurnID {
			return false
		}
	}
	return true
}

func (s *Service) claimScheduledTurnCompletion(
	sessionID, scheduledTurnID string,
) (string, bool) {
	if scheduledTurnID == "" {
		return "", true
	}
	s.scheduledTurnOrderMu.Lock()
	defer s.scheduledTurnOrderMu.Unlock()
	state := s.scheduledTurnOrderLocked(sessionID)
	for _, completed := range state.completed {
		if completed == scheduledTurnID {
			return "", false
		}
	}
	state.completed = append(state.completed, scheduledTurnID)
	if len(state.completed) > maxCompletedScheduledTurnsPerSession {
		state.completed = append([]string(nil), state.completed[len(state.completed)-maxCompletedScheduledTurnsPerSession:]...)
	}
	ownTurnID := state.turnIDs[scheduledTurnID]
	delete(state.turnIDs, scheduledTurnID)
	return ownTurnID, true
}

func (s *Service) finishScheduledTurnWithoutOwnedTurn(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
	activeTurnID string,
	guardLocked bool,
) {
	if activeTurnID != "" {
		s.persistScheduledTurnTerminalResult(ctx, data, "")
		if data.ScheduledTurnUncertain {
			s.persistScheduledTurnUncertainNotice(ctx, data)
		}
		s.reconcileScheduledTurnDelivery(ctx, data, ctx, guardLocked)
		return
	}
	completionCtx := withWorkflowEffect(ctx, workflowEffectForCompletion(data, ""))
	s.finishScheduledTurnReady(ctx, data, session, "", completionCtx, guardLocked)
}

func (s *Service) activeForegroundTurnID(ctx context.Context, sessionID string) string {
	if s.turnService == nil {
		return ""
	}
	turnID, err := s.peekActiveTurnID(ctx, sessionID)
	if err != nil {
		s.logger.Debug("could not inspect active turn for scheduled completion",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return ""
	}
	return turnID
}
