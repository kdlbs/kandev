package service

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
)

// Chat tasks have a recipient in the conversation registry instead of a workflow seat.
func (s *Service) bridgeAgentChatReply(ctx context.Context, data *AgentTurnMessageData) error {
	if data.TurnID == "" {
		return nil
	}
	recipient, err := s.repo.AgentChatRecipient(ctx, data.TaskID)
	if err != nil || recipient == "" {
		return err
	}
	actor := data.AgentProfileID
	if actor == "" {
		actor, err = s.repo.GetSessionAgentProfileID(ctx, data.TaskID, data.SessionID)
		if err != nil {
			return err
		}
	}
	if actor != recipient {
		return nil
	}
	body := data.AgentText
	if body == "" && s.taskWorkspace != nil {
		body, err = s.taskWorkspace.GetLastAgentMessageForTurn(ctx, data.TurnID)
		if err != nil {
			return err
		}
	}
	if body == "" {
		return nil
	}
	saved, err := s.repo.SaveAgentChatReply(ctx, data.TaskID, recipient, data.TurnID, body)
	if saved {
		s.RecordAgentSuccess(ctx, recipient)
	}
	return err
}

// Keep follow-up questions intelligible after a new provider session starts.
func (s *Service) agentChatContext(ctx context.Context, msg *models.TaskComment) string {
	ws, err := s.repo.WorkspaceIDForTask(ctx, msg.TaskID)
	if err != nil {
		s.logger.Warn("failed to resolve chat workspace", zap.String("task_id", msg.TaskID), zap.Error(err))
		return ""
	}
	agent, err := s.repo.AgentChatRecipient(ctx, msg.TaskID)
	if err != nil {
		s.logger.Warn("failed to resolve chat recipient", zap.String("task_id", msg.TaskID), zap.Error(err))
		return ""
	}
	page, err := s.repo.AgentChatHistory(ctx, ws, agent, msg.ID)
	if err != nil {
		s.logger.Warn("failed to load chat history", zap.String("task_id", msg.TaskID), zap.Error(err))
		return ""
	}
	if len(page.Messages) == 0 {
		return ""
	}
	var history strings.Builder
	history.WriteString("Recent conversation:\n")
	for _, m := range page.Messages[max(0, len(page.Messages)-8):] {
		body := []rune(m.Body)
		fmt.Fprintf(&history, "%s: %s\n", m.AuthorType, string(body[:min(len(body), 1000)]))
	}
	history.WriteString("\n")
	return history.String()
}
