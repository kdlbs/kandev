package handlers

import (
	"context"
	"encoding/json"

	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type richOutputReceiptRequest struct {
	TaskID    string `json:"task_id"`
	SessionID string `json:"session_id"`
	MessageID string `json:"message_id"`
	TurnID    string `json:"workflow_invocation_id"`
	Probe     bool   `json:"capability_probe"`
}

func (h *Handlers) handleRichOutputReceipt(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	req, ok := decodeRichOutputReceipt(msg.Payload)
	if !ok {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid publication receipt", nil)
	}
	if req.Probe {
		return ws.NewResponse(msg.ID, msg.Action, map[string]bool{"supported": true})
	}
	if req.MessageID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid publication receipt", nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, map[string]bool{"published": h.richOutputReceiptPublished(ctx, req)})
}

func decodeRichOutputReceipt(payload []byte) (richOutputReceiptRequest, bool) {
	var req richOutputReceiptRequest
	if json.Unmarshal(payload, &req) != nil || req.TaskID == "" || req.SessionID == "" {
		return req, false
	}
	return req, true
}

func (h *Handlers) richOutputReceiptPublished(ctx context.Context, req richOutputReceiptRequest) bool {
	row, err := h.taskSvc.GetMessage(ctx, req.MessageID)
	if err != nil || !validRichOutputReceiptRow(row, req) {
		return false
	}
	if req.TurnID == "" || row.TurnID == req.TurnID {
		return true
	}
	return h.turnContinuesInvocation(ctx, req.SessionID, row.TurnID, req.TurnID)
}

func validRichOutputReceiptRow(row *models.Message, req richOutputReceiptRequest) bool {
	return row != nil && row.ID == req.MessageID && row.TaskID == req.TaskID &&
		row.TaskSessionID == req.SessionID && row.TurnID != "" &&
		row.Type == models.MessageTypeToolCall && row.AuthorType == models.MessageAuthorAgent &&
		row.Metadata["rich_output_digest"] != nil
}
