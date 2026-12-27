package handlers

import (
	"context"
	"encoding/json"

	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func (h *Handlers) handleRichOutputReceipt(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req struct {
		TaskID    string `json:"task_id"`
		SessionID string `json:"session_id"`
		MessageID string `json:"message_id"`
		TurnID    string `json:"workflow_invocation_id"`
		Probe     bool   `json:"capability_probe"`
	}
	if json.Unmarshal(msg.Payload, &req) != nil || req.TaskID == "" || req.SessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid publication receipt", nil)
	}
	if req.Probe {
		return ws.NewResponse(msg.ID, msg.Action, map[string]bool{"supported": true})
	}
	if req.MessageID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid publication receipt", nil)
	}
	row, err := h.taskSvc.GetMessage(ctx, req.MessageID)
	ok := err == nil && row != nil && row.ID == req.MessageID &&
		row.TaskID == req.TaskID && row.TaskSessionID == req.SessionID && row.TurnID != "" &&
		row.Type == models.MessageTypeToolCall && row.AuthorType == models.MessageAuthorAgent &&
		row.Metadata["rich_output_digest"] != nil
	if ok && req.TurnID != "" && row.TurnID != req.TurnID {
		ok = h.turnContinuesInvocation(ctx, req.SessionID, row.TurnID, req.TurnID)
	}
	return ws.NewResponse(msg.ID, msg.Action, map[string]bool{"published": ok})
}
