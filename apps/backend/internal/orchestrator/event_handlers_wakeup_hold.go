package orchestrator

import (
	"context"
	"strings"

	"github.com/google/uuid"
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

const wakeupHoldBlockFailedMessage = "Kandev could not confirm that the agent stopped. The wakeup was not blocked, and the agent may continue running. Stop is still available."

func wakeupHoldBlockFailedMessageID(sessionID, revision string) string {
	identity := strings.Join([]string{"wakeup-hold-block-failed-v1", sessionID, revision}, "\x00")
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(identity)).String()
}

func (s *Service) handleWakeupHoldBlockFailed(
	ctx context.Context,
	payload *agentruntime.AgentStreamEventPayload,
	executionID string,
) {
	if s.messageCreator == nil || payload.TaskID == "" || payload.SessionID == "" || executionID == "" {
		return
	}
	data, ok := payload.Data.Data.(map[string]any)
	if !ok {
		return
	}
	revision, _ := data["revision"].(string)
	if revision == "" || len(revision) > 128 {
		return
	}
	creator, ok := s.messageCreator.(lifecycleRecoveryNoticeMessageCreator)
	if !ok {
		s.logger.Warn("message creator cannot persist unconfirmed wakeup notices",
			zap.String("task_id", payload.TaskID),
			zap.String("session_id", payload.SessionID))
		return
	}
	messageID := wakeupHoldBlockFailedMessageID(payload.SessionID, revision)
	metadata := map[string]interface{}{
		"kind":     streams.EventTypeWakeupHoldBlockFailed,
		"revision": revision,
	}
	if err := creator.CreateSessionLifecycleMessageIdempotent(
		ctx, messageID, payload.TaskID, wakeupHoldBlockFailedMessage,
		payload.SessionID, string(v1.MessageTypeStatus), metadata,
	); err != nil {
		s.logger.Warn("failed to persist unconfirmed wakeup notice",
			zap.String("task_id", payload.TaskID),
			zap.String("session_id", payload.SessionID),
			zap.String("revision", revision),
			zap.Error(err))
	}
}
