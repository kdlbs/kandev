package orchestrator

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	automaticHandoffMetaKey     = "automatic_handoff"
	failedProfileMetaKey        = "execution_profile_id"
	failureCodeMetaKey          = "failure_code"
	automaticHandoffSwitched    = "switched"
	automaticHandoffRetried     = "retried"
	automaticHandoffOutcomeKey  = "outcome"
	automaticHandoffFromNameKey = "from_name"
	automaticHandoffToNameKey   = "to_name"
)

// applyDynamicAttemptMetadata records which concrete profile of a dynamic
// session failed and why. The profile comes from the failed execution, because
// the session row can already name its successor.
func (s *Service) applyDynamicAttemptMetadata(
	ctx context.Context,
	meta map[string]interface{},
	data watcher.AgentEventData,
	classified *routingerr.Error,
) {
	if classified == nil || data.SessionID == "" || data.ExecutionProfileID == "" {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, data.SessionID)
	if err != nil || session == nil || session.RouteGeneration <= 0 {
		return
	}
	meta[failedProfileMetaKey] = data.ExecutionProfileID
	meta[failureCodeMetaKey] = string(classified.Code)
}

// finishAutomaticHandoff retires the error that preceded a successful automatic
// relaunch and records the handoff on that error's message. session is the
// snapshot read before the launch, so an error stored during the launch stays
// active.
func (s *Service) finishAutomaticHandoff(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	executionProfileID string,
) {
	switch session.RouteReason {
	case agentruntime.RouteReasonAutoProviderFailover, agentruntime.RouteReasonAutoFailedRouteRetry:
	default:
		return
	}
	lastError, ok := models.LoadLastAgentError(session.Metadata)
	if !ok || !s.dismissRecoveredAgentError(ctx, taskID, session, time.Now().UTC()) {
		return
	}
	if err := s.recordAutomaticHandoff(ctx, session.ID, lastError.Stamp(), executionProfileID); err != nil {
		s.logger.Warn("failed to record automatic handoff on its recovery message",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.Error(err))
	}
}

func (s *Service) recordAutomaticHandoff(ctx context.Context, sessionID, stamp, executionProfileID string) error {
	reader, ok := s.repo.(canonicalMessageReader)
	if !ok || s.transientRetryMessages == nil || s.profileExecutionResolver == nil {
		return errors.New("message or profile service is unavailable")
	}
	message, err := reader.GetMessage(ctx, recoveryStatusMessageID(sessionID, stamp))
	if err != nil {
		return err
	}
	failedProfileID, _ := message.Metadata[failedProfileMetaKey].(string)
	failureCode, _ := message.Metadata[failureCodeMetaKey].(string)
	if failedProfileID == "" || failureCode == "" {
		return errors.New("recovery message does not name the failed attempt")
	}
	fromName, err := s.profileExecutionResolver.ProfileName(ctx, failedProfileID)
	if err != nil {
		return err
	}
	toName, err := s.profileExecutionResolver.ProfileName(ctx, executionProfileID)
	if err != nil {
		return err
	}
	outcome := automaticHandoffSwitched
	if failedProfileID == executionProfileID {
		outcome = automaticHandoffRetried
	}
	message.Metadata[automaticHandoffMetaKey] = map[string]interface{}{
		automaticHandoffOutcomeKey:  outcome,
		failureCodeMetaKey:          failureCode,
		automaticHandoffFromNameKey: fromName,
		automaticHandoffToNameKey:   toName,
	}
	return s.transientRetryMessages.UpdateMessage(ctx, message)
}
