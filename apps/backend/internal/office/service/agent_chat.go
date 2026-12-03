package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/office/models"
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
	return s.repo.SaveAgentChatReply(ctx, data.TaskID, recipient, data.TurnID, body)
}

// Keep follow-up questions intelligible after a new provider session starts.
func (s *Service) agentChatContext(ctx context.Context, msg *models.TaskComment) string {
	ws, err := s.repo.WorkspaceIDForTask(ctx, msg.TaskID)
	if err != nil {
		return ""
	}
	agent, err := s.repo.AgentChatRecipient(ctx, msg.TaskID)
	if err != nil {
		return ""
	}
	page, err := s.repo.AgentChatHistory(ctx, ws, agent, msg.ID)
	if err != nil || len(page.Messages) == 0 {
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
