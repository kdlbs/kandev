package handlers

import (
	"context"
	"errors"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type wsReloadEnvironmentRequest struct {
	SessionID        string `json:"session_id"`
	AgentExecutionID string `json:"agent_execution_id"`
}

// wsReloadEnvironment reloads the session's agent in place with the current
// environment. It answers after the reload finishes; a refusal or failure
// carries a stable code and, when relevant, the key it is about.
func (h *Handlers) wsReloadEnvironment(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsReloadEnvironmentRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload", nil)
	}
	if req.SessionID == "" || req.AgentExecutionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id and agent_execution_id are required", nil)
	}
	err := h.service.RequestEnvironmentReload(ctx, req.SessionID, req.AgentExecutionID)
	var reloadErr *orchestrator.EnvironmentReloadError
	switch {
	case err == nil:
		return ws.NewResponse(msg.ID, msg.Action, map[string]string{"session_id": req.SessionID, "state": "succeeded"})
	case errors.As(err, &reloadErr):
		details := map[string]interface{}{"code": reloadErr.Code}
		if reloadErr.Key != "" {
			details["key"] = reloadErr.Key
		}
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, "Environment reload did not complete", details)
	case taskservice.IsForbidden(err):
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "Session control permission required", nil)
	case errors.Is(err, repoerrors.ErrTaskNotFound):
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "Session not found", nil)
	default:
		h.logger.Warn("environment reload request failed", zap.String("session_id", req.SessionID))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Environment reload did not complete", nil)
	}
}
