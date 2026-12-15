package handlers

import (
	"context"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/types"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

type envFileEditPayload struct {
	SessionID string `json:"session_id"`
	types.EnvFileEditRequest
}

func (h *TaskEnvironmentHandlers) wsListEnvFiles(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req struct {
		SessionID string `json:"session_id"`
	}
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload", nil)
	}
	if req.SessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
	}
	client, release, failure := h.envFileClient(ctx, msg, req.SessionID)
	if failure != nil {
		return failure, nil
	}
	defer release()
	listing, err := client.ListEnvFiles(ctx)
	if err != nil {
		h.logger.Warn("failed to list env files", zap.String("session_id", req.SessionID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Env files could not be listed", nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, listing)
}

func (h *TaskEnvironmentHandlers) wsEditEnvFile(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req envFileEditPayload
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload", nil)
	}
	if req.SessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
	}
	if req.Path == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "path is required", nil)
	}
	client, release, failure := h.envFileClient(ctx, msg, req.SessionID)
	if failure != nil {
		return failure, nil
	}
	defer release()
	response, err := client.EditEnvFile(ctx, req.EnvFileEditRequest)
	if err != nil {
		h.logger.Warn("failed to edit env file", zap.String("session_id", req.SessionID), zap.String("path", req.Path), zap.Error(err))
		return ws.NewResponse(msg.ID, msg.Action, types.EnvFileEditResponse{Code: types.EnvFileCodeUnavailable})
	}
	return ws.NewResponse(msg.ID, msg.Action, response)
}

// envFileClient resolves the session's agentctl client, or returns the error
// message to send when it is unavailable.
func (h *TaskEnvironmentHandlers) envFileClient(ctx context.Context, msg *ws.Message, sessionID string) (*agentruntime.AgentCtlClient, func(), *ws.Message) {
	if session, err := h.reader.GetTaskSession(ctx, sessionID); err != nil || session == nil {
		failure, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "Session not found", nil)
		return nil, nil, failure
	}
	execution, err := h.lifecycle.GetOrEnsureExecution(ctx, sessionID)
	if err != nil {
		failure, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "No agent found for session", nil)
		return nil, nil, failure
	}
	client, release := execution.AcquireAgentCtlClient()
	if client == nil {
		release()
		failure, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Agent client not available", nil)
		return nil, nil, failure
	}
	return client, release, nil
}
