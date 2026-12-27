package orchestrator

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const (
	stallCancelTurnButtonTestID = "stall-cancel-turn-button"
	metaKeyActionVisibility     = "action_visibility"
	statusRunning               = "running"

	stallNoticeGeneric           = "Still waiting for the agent."
	stallNoticeBackgroundCommand = "Still waiting on a background command."
)

// handleAgentStalled preserves a silent turn and exposes controlled cancellation.
// Execution, generation, and activity checks reject stale watchdog snapshots.
func (s *Service) handleAgentStalled(ctx context.Context, payload lifecycle.AgentStalledPayload) {
	if s.messageCreator == nil || s.repo == nil || payload.TaskID == "" || payload.SessionID == "" {
		return
	}
	lock, release := s.acquireCancelInFlightGuard(payload.SessionID)
	defer release()
	if err := lock.LockContext(ctx); err != nil {
		return
	}
	defer lock.Unlock()
	if s.isCancelInFlight(payload.SessionID) {
		s.logger.Debug("ignoring agent stall while cancellation is in progress",
			zap.String("task_id", payload.TaskID),
			zap.String("session_id", payload.SessionID))
		return
	}
	session, err := s.repo.GetTaskSession(ctx, payload.SessionID)
	if err != nil || session == nil || session.State != models.TaskSessionStateRunning {
		return
	}
	generationOwner, ok := s.agentManager.(interface {
		OwnsPromptGeneration(sessionID, executionID string, generation uint64) bool
	})
	if !ok || payload.PromptGeneration == 0 || !generationOwner.OwnsPromptGeneration(
		payload.SessionID,
		payload.AgentExecutionID,
		payload.PromptGeneration,
	) {
		return
	}
	if payload.ActivityEpoch != 0 {
		activityOwner, ok := s.agentManager.(interface {
			OwnsPromptActivity(sessionID, executionID string, generation, activityEpoch uint64) bool
		})
		if !ok || !activityOwner.OwnsPromptActivity(
			payload.SessionID,
			payload.AgentExecutionID,
			payload.PromptGeneration,
			payload.ActivityEpoch,
		) {
			return
		}
	}
	turnID, err := s.peekActiveTurnID(ctx, payload.SessionID)
	if err != nil {
		return
	}
	if s.turnService != nil && turnID == "" {
		return
	}
	metadata := map[string]interface{}{
		metaKeySessionID: payload.SessionID,
		metaKeyTaskID:    payload.TaskID,
	}
	metadata[metaKeyActionVisibility] = statusRunning
	metadata["actions"] = []map[string]interface{}{{
		actionMetaKeyType:   "ws_request",
		actionMetaKeyLabel:  "Cancel turn",
		actionMetaKeyTestID: stallCancelTurnButtonTestID,
		"params": map[string]interface{}{
			"method":  "agent.cancel",
			"payload": map[string]interface{}{metaKeySessionID: payload.SessionID},
		},
	}}
	content := stallNoticeContent(payload)
	if content == stallNoticeGeneric && s.hasRunningBackgroundShell(payload.SessionID, payload.AgentExecutionID) {
		content = stallNoticeBackgroundCommand
	}
	if err := s.messageCreator.CreateSessionMessage(
		ctx,
		payload.TaskID,
		content,
		payload.SessionID,
		string(v1.MessageTypeStatus),
		turnID,
		metadata,
		false,
	); err != nil {
		s.logger.Warn("failed to create agent stall notice",
			zap.String("task_id", payload.TaskID),
			zap.String("session_id", payload.SessionID),
			zap.Error(err))
	}
}

func stallNoticeContent(payload lifecycle.AgentStalledPayload) string {
	tool := strings.TrimSpace(payload.ToolTitle)
	if tool == "" {
		tool = strings.TrimSpace(payload.ToolName)
	}
	if tool == "" {
		return stallNoticeGeneric
	}
	return fmt.Sprintf("Still waiting on %s.", tool)
}
