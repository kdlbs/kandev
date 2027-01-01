package orchestrator

import (
	"context"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
)

// rebindRoutedNativeSession moves the committed generation to the conversation
// of a dynamic route's current execution. A successor on another profile starts
// a new native conversation inside the same harness generation, and recovery
// after a backend restart accepts only the conversation that generation names.
func (s *Service) rebindRoutedNativeSession(
	ctx context.Context, session *models.TaskSession,
	current *models.HarnessSessionGeneration, data watcher.ACPSessionEventData,
) {
	if !sessionHasDynamicRoute(session) || uint64(current.Generation) != data.DeliveryHarnessGeneration ||
		current.NativeSessionID == "" || current.NativeSessionID == data.ACPSessionID {
		return
	}
	store, ok := s.repo.(harnessNativeRebindStore)
	if !ok {
		return
	}
	rebound, err := store.RebindHarnessGenerationNativeSession(ctx, models.HarnessNativeRebind{
		SessionID:               session.ID,
		IncarnationID:           current.IncarnationID,
		Generation:              current.Generation,
		TaskID:                  data.TaskID,
		ExecutionID:             data.AgentExecutionID,
		PreviousNativeSessionID: current.NativeSessionID,
		ExpectedResumeToken:     data.ACPSessionID,
		NativeSessionID:         data.ACPSessionID,
	})
	if err != nil || !rebound {
		s.logger.Warn("failed to rebind harness generation to the routed conversation",
			zap.String("session_id", session.ID),
			zap.Int64("generation", current.Generation),
			zap.Error(err))
	}
}

func sessionHasDynamicRoute(session *models.TaskSession) bool {
	return session.RouteGeneration > 0 && session.ExecutionProfileID != "" &&
		session.ExecutionProfileID != session.AgentProfileID
}
