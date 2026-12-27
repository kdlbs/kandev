package handlers

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

func (h *Handlers) sessionShutdownError(
	msg *ws.Message,
	action, sessionID string,
	err error,
) *ws.Message {
	details := map[string]interface{}{"session_id": sessionID}
	errorResponse := func(code, message string) *ws.Message {
		resp, _ := ws.NewError(msg.ID, msg.Action, code, message, details)
		return resp
	}
	switch {
	case taskservice.IsForbidden(err) || errors.Is(err, orchestrator.ErrScopeCheckerUnavailable):
		return errorResponse(ws.ErrorCodeForbidden, "Session control permission required")
	case errors.Is(err, models.ErrTaskSessionNotFound):
		return errorResponse(ws.ErrorCodeNotFound, "Session not found")
	case errors.Is(err, orchestrator.ErrSessionResetInProgress):
		details["kind"] = "reset_in_progress"
		return errorResponse(ws.ErrorCodeConflict, "Session reset in progress")
	case errors.Is(err, orchestrator.ErrSessionTargetChanged):
		details["kind"] = "changed"
		return errorResponse(ws.ErrorCodeConflict, "Session changed")
	case errors.Is(err, orchestrator.ErrSessionDeleteIneligible):
		details["kind"] = "ineligible"
		return errorResponse(ws.ErrorCodeConflict, "Session cannot be deleted in its current state")
	case errors.Is(err, orchestrator.ErrSessionOperationBusy):
		details["kind"] = "session_busy"
		return errorResponse(ws.ErrorCodeConflict, "Session operation already in progress")
	case errors.Is(err, orchestrator.ErrSessionShutdownUnconfirmed):
		details["kind"] = "shutdown_unconfirmed"
		return errorResponse(ws.ErrorCodeSessionShutdownUnconfirmed, "Could not confirm session shutdown")
	default:
		h.logger.Error("session action failed",
			zap.String("action", action),
			zap.String("session_id", sessionID),
			zap.Error(err))
		message := "Failed to stop session"
		if action == ws.ActionSessionDelete {
			message = "Failed to delete session"
		}
		return errorResponse(ws.ErrorCodeInternalError, message)
	}
}

func (h *Handlers) wsStopSessionConfirmed(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	req, errResp := h.parseSessionAction(msg)
	if errResp != nil {
		return errResp, nil
	}
	reason := req.Reason
	if reason == "" {
		reason = "stopped via API"
	}
	if err := h.service.StopSessionAndWaitWithIdentity(
		ctx, req.SessionID, reason, req.Force, expectedSessionShutdownIdentity(req),
	); err != nil {
		return h.sessionShutdownError(msg, ws.ActionSessionStop, req.SessionID, err), nil
	}
	return ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{"success": true})
}

func (h *Handlers) wsDeleteSessionConfirmed(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	req, errResp := h.parseSessionAction(msg)
	if errResp != nil {
		return errResp, nil
	}
	if err := h.service.DeleteSessionWithIdentity(
		ctx, req.SessionID, expectedSessionShutdownIdentity(req),
	); err != nil {
		return h.sessionShutdownError(msg, ws.ActionSessionDelete, req.SessionID, err), nil
	}
	return ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{"success": true})
}

func expectedSessionShutdownIdentity(req *wsSessionActionRequest) *orchestrator.SessionShutdownIdentity {
	if req == nil || (req.ExpectedQueueIncarnationID == nil && req.ExpectedAgentExecutionID == nil) {
		return nil
	}
	return &orchestrator.SessionShutdownIdentity{
		QueueIncarnationID: req.ExpectedQueueIncarnationID,
		AgentExecutionID:   req.ExpectedAgentExecutionID,
	}
}
