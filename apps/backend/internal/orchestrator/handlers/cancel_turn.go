package handlers

import (
	"context"
	"errors"

	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/dto"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
	"go.uber.org/zap"
)

func (h *Handlers) wsCancelTurn(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req struct {
		SessionID      string `json:"session_id"`
		ExpectedTurnID string `json:"expected_turn_id"`
	}
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.SessionID == "" || req.ExpectedTurnID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id and expected_turn_id are required", nil)
	}

	err := h.service.CancelAuthorizedTurn(ctx, req.SessionID, req.ExpectedTurnID)
	switch {
	case err == nil:
		return ws.NewResponse(msg.ID, msg.Action, dto.CancelAgentResponse{Success: true, SessionID: req.SessionID})
	case errors.Is(err, orchestrator.ErrTurnNotActive), errors.Is(err, orchestrator.ErrCancelInFlight):
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, err.Error(), nil)
	case taskservice.IsForbidden(err):
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "Session control permission required", nil)
	case errors.Is(err, repoerrors.ErrTaskNotFound):
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "Session not found", nil)
	default:
		h.logger.Error("failed to cancel agent turn", zap.String("session_id", req.SessionID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to cancel agent turn", nil)
	}
}
