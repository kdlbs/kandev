package orchestrator

import (
	"context"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"go.uber.org/zap"
)

func (s *Service) persistImageMessage(ctx context.Context, payload *agentruntime.AgentStreamEventPayload) {
	if s.messageCreator == nil || payload.SessionID == "" || payload.Data.MessageID == "" {
		return
	}
	turnID := payload.Data.TurnID
	if payload.Data.ParentToolCallID != "" {
		var resolved bool
		turnID, resolved = s.resolvedOriginForSubagentEvent(ctx, payload, toolOwnershipChild)
		if !resolved {
			return
		}
	}
	if turnID == "" {
		return
	}
	metadata := map[string]interface{}{"content_blocks": payload.Data.ContentBlocks}
	if payload.Data.ParentToolCallID != "" {
		metadata["parent_tool_call_id"] = payload.Data.ParentToolCallID
	}
	if err := s.messageCreator.CreateSessionMessageIdempotent(withStreamRowEventTime(ctx, payload), payload.Data.MessageID, payload.TaskID, "", payload.SessionID, "message", turnID, metadata, false); err != nil {
		s.logger.Error("failed to persist image message", zap.Error(err))
	}
}
