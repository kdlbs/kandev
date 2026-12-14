package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	mcporigin "github.com/kdlbs/kandev/apps/backend/internal/mcp/origin"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskrepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
	"go.uber.org/zap"
)

const (
	externalDeliveryModeQueued    = orchestrator.ExternalFollowUpDeliveryQueued
	externalDeliveryModeInterrupt = orchestrator.ExternalFollowUpDeliveryInterrupt
)

type externalSendTaskMessageRequest struct {
	TaskID               string `json:"task_id"`
	SessionID            string `json:"session_id"`
	SessionIncarnationID string `json:"session_incarnation_id"`
	Content              string `json:"content"`
	ClientMessageID      string `json:"client_message_id"`
	DeliveryMode         string `json:"delivery_mode"`
	ExpectedTurnID       string `json:"expected_turn_id"`
}

type externalTaskMessageStatusRequest struct {
	TaskID               string `json:"task_id"`
	SessionID            string `json:"session_id"`
	SessionIncarnationID string `json:"session_incarnation_id"`
	ClientMessageID      string `json:"client_message_id"`
}

type externalStopTaskSessionRequest struct {
	TaskID               string `json:"task_id"`
	SessionID            string `json:"session_id"`
	SessionIncarnationID string `json:"session_incarnation_id"`
	ExpectedTurnID       string `json:"expected_turn_id"`
}

// ExternalSessionControl is the orchestrator-owned external conversation
// boundary. Authorization for the task/session pair happens in this package;
// the orchestrator rechecks its session prompt and control scopes.
type ExternalSessionControl interface {
	SendExternalUserFollowUp(context.Context, orchestrator.ExternalUserFollowUpRequest) (*orchestrator.ExternalUserFollowUpResult, error)
	LookupExternalFollowUp(context.Context, messagequeue.QueueSessionIdentity, string) (*orchestrator.ExternalFollowUpStatus, error)
	CancelAuthorizedTurn(context.Context, string, string) error
}

func (h *Handlers) handleExternalSendTaskMessage(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	identity, errResp := h.externalMCPCaller(ctx, msg)
	if errResp != nil {
		return errResp, nil
	}
	var req externalSendTaskMessageRequest
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if errMsg := validateExternalSendTaskMessageRequest(&req); errMsg != "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, errMsg, nil)
	}
	requireControl := req.DeliveryMode == externalDeliveryModeInterrupt
	if _, errResp := h.authorizeExternalFollowUp(ctx, msg, req.TaskID, req.SessionID, req.SessionIncarnationID, true, requireControl); errResp != nil {
		return errResp, nil
	}
	if h.externalSessionControl == nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "External session control is not configured", nil)
	}
	result, err := h.externalSessionControl.SendExternalUserFollowUp(ctx, orchestrator.ExternalUserFollowUpRequest{
		Identity: messagequeue.QueueSessionIdentity{
			TaskID:               req.TaskID,
			SessionID:            req.SessionID,
			SessionIncarnationID: req.SessionIncarnationID,
		},
		QueueID:         externalQueueAdmissionID(identity, req),
		ClientMessageID: req.ClientMessageID,
		UserID:          identity.UserID,
		Content:         req.Content,
		DeliveryMode:    req.DeliveryMode,
		ExpectedTurnID:  req.ExpectedTurnID,
	})
	if err != nil {
		h.logger.Info("external follow-up rejected",
			zap.String("task_id", req.TaskID),
			zap.String("session_id", req.SessionID),
			zap.String("delivery_mode", req.DeliveryMode),
			zap.Error(err))
		return externalFollowUpError(msg, err), nil
	}
	h.logger.Info("external follow-up admitted",
		zap.String("task_id", req.TaskID),
		zap.String("session_id", req.SessionID),
		zap.String("queue_entry_id", result.QueueEntryID),
		zap.String("delivery_mode", req.DeliveryMode),
		zap.Bool("replayed", result.Replayed),
		zap.Bool("dispatch_requested", result.DispatchRequested),
		zap.Bool("deferred", result.Deferred))
	payload := map[string]interface{}{
		"status":            "accepted",
		"task_id":           req.TaskID,
		"session_id":        req.SessionID,
		"client_message_id": req.ClientMessageID,
		"queue_entry_id":    result.QueueEntryID,
		"replayed":          result.Replayed,
	}
	if !result.Replayed {
		payload["dispatch_requested"] = result.DispatchRequested
		payload["deferred"] = result.Deferred
	}
	return ws.NewResponse(msg.ID, msg.Action, payload)
}

func (h *Handlers) handleExternalGetTaskMessageStatus(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	identity, errResp := h.externalMCPCaller(ctx, msg)
	if errResp != nil {
		return errResp, nil
	}
	var req externalTaskMessageStatusRequest
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if errMsg := validateExternalStatusRequest(&req); errMsg != "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, errMsg, nil)
	}
	if _, errResp := h.authorizeExternalFollowUp(ctx, msg, req.TaskID, req.SessionID, req.SessionIncarnationID, true, false); errResp != nil {
		return errResp, nil
	}
	if h.externalSessionControl == nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "External session control is not configured", nil)
	}
	status, err := h.externalSessionControl.LookupExternalFollowUp(ctx, messagequeue.QueueSessionIdentity{
		TaskID:               req.TaskID,
		SessionID:            req.SessionID,
		SessionIncarnationID: req.SessionIncarnationID,
	}, externalQueueAdmissionID(identity, externalSendTaskMessageRequest{
		TaskID: req.TaskID, SessionID: req.SessionID,
		SessionIncarnationID: req.SessionIncarnationID, ClientMessageID: req.ClientMessageID,
	}))
	if err != nil {
		return externalFollowUpError(msg, err), nil
	}
	if status == nil || !status.Found {
		return ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
			"status":            "not_found",
			"task_id":           req.TaskID,
			"session_id":        req.SessionID,
			"client_message_id": req.ClientMessageID,
		})
	}
	return ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
		"status":            "accepted",
		"task_id":           req.TaskID,
		"session_id":        req.SessionID,
		"client_message_id": req.ClientMessageID,
		"queue_entry_id":    status.QueueEntryID,
	})
}

func (h *Handlers) handleExternalStopTaskSession(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	if _, errResp := h.externalMCPCaller(ctx, msg); errResp != nil {
		return errResp, nil
	}
	var req externalStopTaskSessionRequest
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if errMsg := validateExternalStopRequest(&req); errMsg != "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, errMsg, nil)
	}
	if _, errResp := h.authorizeExternalFollowUp(ctx, msg, req.TaskID, req.SessionID, req.SessionIncarnationID, false, true); errResp != nil {
		return errResp, nil
	}
	if h.externalSessionControl == nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "External session control is not configured", nil)
	}
	if err := h.externalSessionControl.CancelAuthorizedTurn(ctx, req.SessionID, req.ExpectedTurnID); err != nil {
		h.logger.Info("external turn control rejected",
			zap.String("task_id", req.TaskID),
			zap.String("session_id", req.SessionID),
			zap.Error(err))
		return externalFollowUpError(msg, err), nil
	}
	h.logger.Info("external turn stop requested",
		zap.String("task_id", req.TaskID),
		zap.String("session_id", req.SessionID),
		zap.String("turn_id", req.ExpectedTurnID))
	return ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
		"success":    true,
		"task_id":    req.TaskID,
		"session_id": req.SessionID,
		"turn_id":    req.ExpectedTurnID,
	})
}

func (h *Handlers) externalMCPCaller(ctx context.Context, msg *ws.Message) (authn.Identity, *ws.Message) {
	if !mcporigin.IsTrustedExternalTransport(ctx) {
		return authn.Identity{}, wsError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "External MCP is required for this tool")
	}
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.UserID == "" {
		return authn.Identity{}, wsError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "An authenticated user identity is required")
	}
	return identity, nil
}

func (h *Handlers) authorizeExternalFollowUp(
	ctx context.Context,
	msg *ws.Message,
	taskID, sessionID, incarnationID string,
	requirePrompt, requireControl bool,
) (*models.TaskSession, *ws.Message) {
	if h.taskSvc == nil {
		return nil, wsError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Task service is not configured")
	}
	session, err := h.taskSvc.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil ||
		session.TaskID != taskID || session.QueueIncarnationID != incarnationID {
		return nil, wsError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "Task session not found")
	}
	if requirePrompt {
		if err := h.taskSvc.AuthorizeTaskSessionPromptAccess(ctx, taskID, sessionID); err != nil {
			return nil, externalAuthorizationError(msg, err)
		}
	}
	if requireControl {
		if err := h.taskSvc.AuthorizeSessionScope(ctx, sessionID, authz.ScopeSessionControl); err != nil {
			return nil, externalAuthorizationError(msg, err)
		}
	}
	return session, nil
}

func externalAuthorizationError(msg *ws.Message, err error) *ws.Message {
	switch {
	case service.IsForbidden(err):
		return wsError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "Insufficient permissions for this session")
	case errors.Is(err, taskrepo.ErrTaskNotFound),
		errors.Is(err, taskrepo.ErrWorkspaceNotFound),
		errors.Is(err, models.ErrTaskSessionNotFound):
		return wsError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "Task session not found")
	default:
		return wsError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to authorize the task session")
	}
}

func externalFollowUpError(msg *ws.Message, err error) *ws.Message {
	switch {
	case service.IsForbidden(err):
		return wsError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "Insufficient permissions for this session")
	case errors.Is(err, orchestrator.ErrExternalFollowUpSessionState):
		return wsError(msg.ID, msg.Action, ws.ErrorCodeConflict, "Session cannot accept a new follow-up")
	case errors.Is(err, orchestrator.ErrTurnNotActive),
		errors.Is(err, orchestrator.ErrCancelInFlight):
		return wsError(msg.ID, msg.Action, ws.ErrorCodeConflict, "The expected turn is no longer active")
	case errors.Is(err, messagequeue.ErrQueueIDConflict):
		return wsError(msg.ID, msg.Action, ws.ErrorCodeConflict, "client_message_id was already used with a different request")
	case errors.Is(err, messagequeue.ErrQueueFull):
		return wsError(msg.ID, msg.Action, messagequeue.QueueFullErrorCode, "The session queue is full")
	case errors.Is(err, messagequeue.ErrSessionIdentityMismatch),
		errors.Is(err, messagequeue.ErrTaskInactive),
		errors.Is(err, taskrepo.ErrTaskNotFound),
		errors.Is(err, models.ErrTaskSessionNotFound):
		return wsError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "Task session not found")
	case errors.Is(err, messagequeue.ErrQueueAdmissionUnavailable):
		return wsError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Durable queue admission is unavailable")
	default:
		return wsError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "External follow-up failed")
	}
}

func externalQueueAdmissionID(identity authn.Identity, req externalSendTaskMessageRequest) string {
	digest := sha256.Sum256([]byte(strings.Join([]string{
		identity.UserID, req.TaskID, req.SessionID, req.SessionIncarnationID, req.ClientMessageID,
	}, "\x00")))
	return messagequeue.ExternalQueueAdmissionIDPrefix + hex.EncodeToString(digest[:])
}

func validateExternalSendTaskMessageRequest(req *externalSendTaskMessageRequest) string {
	req.TaskID = strings.TrimSpace(req.TaskID)
	req.SessionID = strings.TrimSpace(req.SessionID)
	req.SessionIncarnationID = strings.TrimSpace(req.SessionIncarnationID)
	req.ClientMessageID = strings.TrimSpace(req.ClientMessageID)
	req.DeliveryMode = strings.TrimSpace(req.DeliveryMode)
	req.ExpectedTurnID = strings.TrimSpace(req.ExpectedTurnID)
	req.Content = strings.TrimSpace(req.Content)
	if req.TaskID == "" || req.SessionID == "" || req.SessionIncarnationID == "" {
		return "task_id, session_id, and session_incarnation_id are required"
	}
	if req.Content == "" {
		return "content is required"
	}
	if len(req.Content) > models.MaxInitialPromptSubmissionBytes {
		return "content exceeds the user message byte limit"
	}
	parsedClientMessageID, err := uuid.Parse(req.ClientMessageID)
	if err != nil {
		return "client_message_id must be a UUID"
	}
	req.ClientMessageID = parsedClientMessageID.String()
	if req.DeliveryMode == "" {
		req.DeliveryMode = externalDeliveryModeQueued
	}
	switch req.DeliveryMode {
	case externalDeliveryModeQueued:
		if req.ExpectedTurnID != "" {
			return "expected_turn_id applies only to interrupt delivery"
		}
	case externalDeliveryModeInterrupt:
		if req.ExpectedTurnID == "" {
			return "expected_turn_id is required for interrupt delivery"
		}
	default:
		return "delivery_mode must be queued or interrupt"
	}
	return ""
}

func validateExternalStatusRequest(req *externalTaskMessageStatusRequest) string {
	req.TaskID = strings.TrimSpace(req.TaskID)
	req.SessionID = strings.TrimSpace(req.SessionID)
	req.SessionIncarnationID = strings.TrimSpace(req.SessionIncarnationID)
	req.ClientMessageID = strings.TrimSpace(req.ClientMessageID)
	if req.TaskID == "" || req.SessionID == "" || req.SessionIncarnationID == "" || req.ClientMessageID == "" {
		return "task_id, session_id, session_incarnation_id, and client_message_id are required"
	}
	parsedClientMessageID, err := uuid.Parse(req.ClientMessageID)
	if err != nil {
		return "client_message_id must be a UUID"
	}
	req.ClientMessageID = parsedClientMessageID.String()
	return ""
}

func validateExternalStopRequest(req *externalStopTaskSessionRequest) string {
	req.TaskID = strings.TrimSpace(req.TaskID)
	req.SessionID = strings.TrimSpace(req.SessionID)
	req.SessionIncarnationID = strings.TrimSpace(req.SessionIncarnationID)
	req.ExpectedTurnID = strings.TrimSpace(req.ExpectedTurnID)
	if req.TaskID == "" || req.SessionID == "" || req.SessionIncarnationID == "" || req.ExpectedTurnID == "" {
		return "task_id, session_id, session_incarnation_id, and expected_turn_id are required"
	}
	return ""
}
