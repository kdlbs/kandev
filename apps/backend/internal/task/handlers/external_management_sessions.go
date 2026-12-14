package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/clarification"
	clarificationprotocol "github.com/kdlbs/kandev/apps/backend/internal/clarification/protocol"
	"github.com/kdlbs/kandev/apps/backend/internal/externalagent/apiv1"
	externalsessions "github.com/kdlbs/kandev/apps/backend/internal/externalagent/sessions"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	"go.uber.org/zap"
)

const defaultExternalQuestionLimit = 50

func (h *TaskHandlers) externalSessionCaller(c *gin.Context) (externalsessions.Caller, bool) {
	identity, binding, ok := h.externalBinding(c)
	if !ok {
		return externalsessions.Caller{}, false
	}
	if h.externalSessions == nil {
		h.writeExternalSessionError(c, externalsessions.ErrUnavailable)
		return externalsessions.Caller{}, false
	}
	return externalsessions.Caller{Identity: identity, Binding: binding}, true
}

// ListTaskSessions implements GET /workspaces/{workspace_id}/tasks/{task_id}/sessions.
func (h *TaskHandlers) ListTaskSessions(c *gin.Context, workspaceID, taskID string) {
	caller, ok := h.externalSessionCaller(c)
	if !ok {
		return
	}
	sessions, err := h.externalSessions.ListSessions(c.Request.Context(), caller, workspaceID, taskID)
	if err != nil {
		h.writeExternalSessionError(c, err)
		return
	}
	projected := make([]apiv1.TaskSession, 0, len(sessions))
	for _, session := range sessions {
		projected = append(projected, externalTaskSession(session))
	}
	c.JSON(http.StatusOK, apiv1.TaskSessionsResponse{Sessions: projected})
}

// StartTaskSession implements POST /workspaces/{workspace_id}/tasks/{task_id}/sessions.
func (h *TaskHandlers) StartTaskSession(c *gin.Context, workspaceID, taskID string) {
	caller, ok := h.externalSessionCaller(c)
	if !ok {
		return
	}
	var request apiv1.TaskSessionStartRequest
	if !decodeExternalOptionalSessionJSON(c, &request) {
		return
	}
	prompt := ""
	if request.Prompt != nil {
		prompt = *request.Prompt
	}
	result, err := h.externalSessions.StartSession(c.Request.Context(), caller, workspaceID, taskID, prompt)
	if err != nil {
		h.writeExternalSessionError(c, err)
		return
	}
	if result == nil {
		h.writeExternalSessionError(c, externalsessions.ErrUnavailable)
		return
	}
	sessionID := result.SessionID
	if result.Session != nil {
		sessionID = result.Session.ID
	}
	h.logExternalSessionManagement(caller, workspaceID, taskID, sessionID, "", "startTaskSession", "accepted")
	c.JSON(http.StatusOK, externalSessionLaunchResponse(result))
}

// ResumeTaskSession implements POST /workspaces/{workspace_id}/tasks/{task_id}/sessions/{session_id}/resume.
func (h *TaskHandlers) ResumeTaskSession(c *gin.Context, workspaceID, taskID, sessionID string) {
	caller, ok := h.externalSessionCaller(c)
	if !ok {
		return
	}
	var request apiv1.TaskSessionResumeRequest
	if !decodeExternalSessionJSON(c, &request) {
		return
	}
	if strings.TrimSpace(request.SessionIncarnationId) == "" {
		writeExternalError(c, http.StatusBadRequest, "session_incarnation_id is required")
		return
	}
	result, err := h.externalSessions.ResumeSession(
		c.Request.Context(), caller, workspaceID, taskID, sessionID, request.SessionIncarnationId,
	)
	if err != nil {
		h.writeExternalSessionError(c, err)
		return
	}
	if result == nil {
		h.writeExternalSessionError(c, externalsessions.ErrUnavailable)
		return
	}
	h.logExternalSessionManagement(caller, workspaceID, taskID, sessionID, "", "resumeTaskSession", "accepted")
	c.JSON(http.StatusOK, externalSessionLaunchResponse(result))
}

// SendTaskMessage implements POST /workspaces/{workspace_id}/tasks/{task_id}/sessions/{session_id}/messages.
func (h *TaskHandlers) SendTaskMessage(c *gin.Context, workspaceID, taskID, sessionID string) {
	caller, ok := h.externalSessionCaller(c)
	if !ok {
		return
	}
	var request apiv1.TaskMessageRequest
	if !decodeExternalSessionJSON(c, &request) {
		return
	}
	if strings.TrimSpace(request.SessionIncarnationId) == "" {
		writeExternalError(c, http.StatusBadRequest, "session_incarnation_id is required")
		return
	}
	if request.ClientMessageId == uuid.Nil {
		writeExternalError(c, http.StatusBadRequest, "client_message_id is required")
		return
	}
	deliveryMode := apiv1.Queued
	if request.DeliveryMode != nil {
		deliveryMode = *request.DeliveryMode
		if deliveryMode != apiv1.Queued && deliveryMode != apiv1.Interrupt {
			writeExternalError(c, http.StatusBadRequest, "invalid delivery_mode")
			return
		}
	}
	expectedTurnID := ""
	if request.ExpectedTurnId != nil {
		expectedTurnID = *request.ExpectedTurnId
	}
	result, err := h.externalSessions.SendFollowUp(c.Request.Context(), caller, workspaceID, taskID,
		sessionID, request.SessionIncarnationId, externalsessions.FollowUpRequest{
			ClientMessageID: request.ClientMessageId.String(), Content: request.Content,
			DeliveryMode: string(deliveryMode), ExpectedTurnID: expectedTurnID,
		})
	if err != nil {
		h.writeExternalSessionError(c, err)
		return
	}
	if result == nil {
		h.writeExternalSessionError(c, externalsessions.ErrUnavailable)
		return
	}
	clientMessageID, err := uuid.Parse(result.ClientMessageID)
	if err != nil {
		h.writeExternalSessionError(c, err)
		return
	}
	if !result.Replayed {
		h.logExternalSessionManagement(caller, workspaceID, taskID, sessionID, result.ClientMessageID,
			"sendTaskMessage", "accepted")
	}
	deferred := result.Deferred
	dispatchRequested := result.DispatchRequested
	replayed := result.Replayed
	c.JSON(http.StatusOK, apiv1.TaskMessageResponse{
		ClientMessageId: clientMessageID, Deferred: &deferred, DispatchRequested: &dispatchRequested,
		QueueEntryId: externalOptionalString(result.QueueEntryID), Replayed: &replayed,
		SessionId: result.SessionID, Status: apiv1.TaskMessageResponseStatus(result.Status), TaskId: result.TaskID,
	})
}

// GetTaskMessageReceipt implements GET /workspaces/{workspace_id}/tasks/{task_id}/sessions/{session_id}/messages/{client_message_id}.
func (h *TaskHandlers) GetTaskMessageReceipt(
	c *gin.Context,
	workspaceID, taskID, sessionID, clientMessageID string,
	params apiv1.GetTaskMessageReceiptParams,
) {
	caller, ok := h.externalSessionCaller(c)
	if !ok {
		return
	}
	result, err := h.externalSessions.GetFollowUpReceipt(c.Request.Context(), caller, workspaceID, taskID,
		sessionID, params.SessionIncarnationId, clientMessageID)
	if err != nil {
		h.writeExternalSessionError(c, err)
		return
	}
	if result == nil {
		h.writeExternalSessionError(c, externalsessions.ErrUnavailable)
		return
	}
	parsedMessageID, err := uuid.Parse(result.ClientMessageID)
	if err != nil {
		h.writeExternalSessionError(c, err)
		return
	}
	c.JSON(http.StatusOK, apiv1.TaskMessageReceiptResponse{
		ClientMessageId: parsedMessageID, QueueEntryId: externalOptionalString(result.QueueEntryID),
		SessionId: result.SessionID, Status: apiv1.TaskMessageReceiptResponseStatus(result.Status), TaskId: result.TaskID,
	})
}

// StopTaskSession implements POST /workspaces/{workspace_id}/tasks/{task_id}/sessions/{session_id}/stop.
func (h *TaskHandlers) StopTaskSession(c *gin.Context, workspaceID, taskID, sessionID string) {
	caller, ok := h.externalSessionCaller(c)
	if !ok {
		return
	}
	var request apiv1.TaskSessionStopRequest
	if !decodeExternalSessionJSON(c, &request) {
		return
	}
	if strings.TrimSpace(request.SessionIncarnationId) == "" || strings.TrimSpace(request.ExpectedTurnId) == "" {
		writeExternalError(c, http.StatusBadRequest, "session_incarnation_id and expected_turn_id are required")
		return
	}
	if err := h.externalSessions.StopSession(c.Request.Context(), caller, workspaceID, taskID, sessionID,
		request.SessionIncarnationId, request.ExpectedTurnId); err != nil {
		h.writeExternalSessionError(c, err)
		return
	}
	h.logExternalSessionManagement(caller, workspaceID, taskID, sessionID, "", "stopTaskSession", "accepted")
	c.JSON(http.StatusOK, apiv1.TaskSessionStopResponse{
		SessionId: sessionID, Success: true, TaskId: taskID, TurnId: strings.TrimSpace(request.ExpectedTurnId),
	})
}

// ListQuestions implements GET /questions.
func (h *TaskHandlers) ListQuestions(c *gin.Context, params apiv1.ListQuestionsParams) {
	caller, ok := h.externalSessionCaller(c)
	if !ok {
		return
	}
	workspaceID := ""
	if params.WorkspaceId != nil {
		workspaceID = strings.TrimSpace(*params.WorkspaceId)
		if workspaceID == "" {
			writeExternalError(c, http.StatusBadRequest, "workspace_id must not be empty")
			return
		}
	}
	limit := defaultExternalQuestionLimit
	if params.Limit != nil {
		limit = *params.Limit
	}
	if limit < 1 || limit > 200 {
		writeExternalError(c, http.StatusBadRequest, "limit must be between 1 and 200")
		return
	}
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
		if cursor == "" {
			writeExternalError(c, http.StatusBadRequest, "cursor must not be empty")
			return
		}
	}
	page, err := h.externalSessions.ListQuestions(c.Request.Context(), caller, workspaceID, limit, cursor)
	if err != nil {
		h.writeExternalSessionError(c, err)
		return
	}
	if page == nil {
		h.writeExternalSessionError(c, externalsessions.ErrUnavailable)
		return
	}
	bundles := make([]apiv1.QuestionBundle, 0, len(page.Bundles))
	for _, bundle := range page.Bundles {
		createdAt, err := time.Parse(time.RFC3339, bundle.CreatedAt)
		if err != nil {
			h.writeExternalSessionError(c, err)
			return
		}
		questions := make([]apiv1.QuestionStatus, 0, len(bundle.Questions))
		for _, question := range bundle.Questions {
			questions = append(questions, externalQuestionStatus(question))
		}
		bundles = append(bundles, apiv1.QuestionBundle{
			AgeSeconds: bundle.AgeSeconds, CanAnswer: bundle.CanAnswer, Context: bundle.Context,
			CreatedAt: createdAt, PendingId: bundle.PendingID, Questions: questions,
			SessionId: bundle.SessionID, TaskId: bundle.TaskID, WorkspaceId: bundle.WorkspaceID,
		})
	}
	c.JSON(http.StatusOK, apiv1.QuestionsResponse{Bundles: bundles, Count: page.Count, NextCursor: page.NextCursor})
}

// RespondQuestion implements POST /workspaces/{workspace_id}/questions/{pending_id}/respond.
func (h *TaskHandlers) RespondQuestion(c *gin.Context, workspaceID, pendingID string) {
	caller, ok := h.externalSessionCaller(c)
	if !ok {
		return
	}
	var request apiv1.QuestionResponseRequest
	if !decodeExternalSessionJSON(c, &request) {
		return
	}
	resolution, claimed, err := h.externalSessions.RespondQuestion(
		c.Request.Context(), caller, workspaceID, pendingID, externalQuestionOutcome(request),
	)
	if err != nil {
		h.writeExternalSessionError(c, err)
		return
	}
	if resolution == nil || resolution.Response == nil {
		h.writeExternalSessionError(c, externalsessions.ErrUnavailable)
		return
	}
	serialized, err := clarification.SerializeResponse(resolution.Response)
	if err != nil {
		h.writeExternalSessionError(c, err)
		return
	}
	var response apiv1.ClarificationResponse
	if err := json.Unmarshal([]byte(serialized), &response); err != nil {
		h.writeExternalSessionError(c, err)
		return
	}
	if claimed {
		h.logExternalSessionManagement(caller, workspaceID, resolution.TaskID, resolution.SessionID, pendingID,
			"respondQuestion", resolution.Status)
	}
	c.JSON(http.StatusOK, apiv1.QuestionResponseResult{
		Claimed: claimed, Response: response, Status: resolution.Status,
	})
}

func (h *TaskHandlers) logExternalSessionManagement(
	caller externalsessions.Caller,
	workspaceID, taskID, sessionID, resourceID, operation, result string,
) {
	if h.logger == nil {
		return
	}
	fields := []zap.Field{
		zap.String("user_id", caller.Identity.UserID),
		zap.String("token_id", caller.Binding.TokenID),
		zap.String("operation", operation),
		zap.String("result", result),
		zap.String("workspace_id", workspaceID),
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
	}
	if resourceID != "" {
		fields = append(fields, zap.String("resource_id", resourceID))
	}
	h.logger.Info("external_agent.session_management", fields...)
}

func decodeExternalOptionalSessionJSON(c *gin.Context, target any) bool {
	raw, ok := readExternalBody(c)
	if !ok {
		return false
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return true
	}
	return decodeExternalSessionJSONBytes(c, raw, target)
}

func decodeExternalSessionJSON(c *gin.Context, target any) bool {
	raw, ok := readExternalBody(c)
	if !ok {
		return false
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		writeExternalError(c, http.StatusBadRequest, "invalid request body")
		return false
	}
	return decodeExternalSessionJSONBytes(c, raw, target)
}

func decodeExternalSessionJSONBytes(c *gin.Context, raw []byte, target any) bool {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeExternalError(c, http.StatusBadRequest, "invalid request body")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeExternalError(c, http.StatusBadRequest, "request body must contain one JSON value")
		return false
	}
	return true
}

func (h *TaskHandlers) writeExternalSessionError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, externalsessions.ErrInvalidFollowUp), errors.Is(err, externalsessions.ErrInvalidQuestionCursor),
		clarification.IsValidationError(err):
		writeExternalError(c, http.StatusBadRequest, "invalid session or question request")
	case taskservice.IsForbidden(err):
		writeExternalError(c, http.StatusForbidden, "insufficient permissions for this action")
	case errors.Is(err, repoerrors.ErrTaskNotFound), errors.Is(err, repoerrors.ErrWorkspaceNotFound),
		errors.Is(err, models.ErrTaskSessionNotFound), errors.Is(err, clarification.ErrBundleNotFound),
		errors.Is(err, messagequeue.ErrSessionIdentityMismatch), errors.Is(err, messagequeue.ErrTaskInactive):
		writeExternalError(c, http.StatusNotFound, "task session or question not found")
	case errors.Is(err, messagequeue.ErrQueueFull):
		writeExternalErrorWithCode(c, http.StatusTooManyRequests, "the session queue is full", messagequeue.QueueFullErrorCode)
	case errors.Is(err, messagequeue.ErrQueueIDConflict),
		errors.Is(err, orchestrator.ErrExternalFollowUpSessionState), errors.Is(err, orchestrator.ErrTurnNotActive),
		errors.Is(err, orchestrator.ErrCancelInFlight), clarification.IsNotActiveError(err):
		writeExternalError(c, http.StatusConflict, "session or question changed before the operation completed")
	case errors.Is(err, externalsessions.ErrUnavailable), errors.Is(err, messagequeue.ErrQueueAdmissionUnavailable),
		clarification.IsPreClaimTimeoutError(err), errors.Is(err, taskservice.ErrWorkspaceAccessLookupUnavailable):
		writeExternalErrorWithCode(c, http.StatusServiceUnavailable,
			"session or question service is temporarily unavailable", authn.AuthUnavailableCode)
	default:
		writeExternalError(c, http.StatusInternalServerError, "internal error")
	}
}

func externalTaskSession(session externalsessions.Session) apiv1.TaskSession {
	return apiv1.TaskSession{
		AgentProfileId: externalOptionalString(session.AgentProfileID), Id: session.ID,
		IsPrimary: session.IsPrimary, Name: externalOptionalString(session.Name),
		SessionIncarnationId: session.SessionIncarnationID, StartedAt: session.StartedAt,
		State: session.State, TaskId: session.TaskID, UpdatedAt: session.UpdatedAt,
		WorkspaceId: session.WorkspaceID,
	}
}

func externalSessionLaunchResponse(result *externalsessions.LaunchResult) apiv1.TaskSessionLaunchResponse {
	if result == nil {
		return apiv1.TaskSessionLaunchResponse{}
	}
	inProgress := result.InProgress
	return apiv1.TaskSessionLaunchResponse{
		AgentProfileId: externalOptionalString(result.AgentProfileID), InProgress: &inProgress,
		Session: externalOptionalTaskSession(result.Session), SessionId: externalOptionalString(result.SessionID),
		State: externalOptionalString(result.State), Success: result.Success, TaskId: result.TaskID,
	}
}

func externalOptionalTaskSession(session *externalsessions.Session) *apiv1.TaskSession {
	if session == nil {
		return nil
	}
	projected := externalTaskSession(*session)
	return &projected
}

func externalOptionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func externalQuestionStatus(question clarification.QuestionStatus) apiv1.QuestionStatus {
	options := make([]apiv1.QuestionOption, 0, len(question.Options))
	for _, option := range question.Options {
		var description *string
		if option.Description != "" {
			description = &option.Description
		}
		optionImages := externalQuestionImages(option.Images)
		options = append(options, apiv1.QuestionOption{
			Description: description, Images: optionImages, Label: option.Label, OptionId: option.ID,
		})
	}
	return apiv1.QuestionStatus{
		AllowCustomText: question.AllowCustomText,
		ImageGroups:     externalQuestionImageGroups(question.ImageGroups),
		Images:          externalQuestionImages(question.Images),
		Options:         options, Prompt: question.Prompt,
		QuestionId: question.QuestionID, Status: apiv1.QuestionStatusStatus(question.Status), Title: question.Title,
	}
}

func externalQuestionImages(images clarificationprotocol.QuestionImages) *[]apiv1.QuestionImage {
	if images == nil {
		return nil
	}
	projected := make([]apiv1.QuestionImage, 0, len(images))
	for _, image := range images {
		projected = append(projected, apiv1.QuestionImage{
			Alt: image.Alt, Id: image.ID, Label: externalOptionalString(image.Label),
			Path: image.Path, Repo: externalOptionalString(image.Repo),
		})
	}
	return &projected
}

func externalQuestionImageGroups(groups clarificationprotocol.QuestionImageGroups) *[]apiv1.QuestionImageGroup {
	if groups == nil {
		return nil
	}
	projected := make([]apiv1.QuestionImageGroup, 0, len(groups))
	for _, group := range groups {
		projected = append(projected, apiv1.QuestionImageGroup{
			ImageIds: append([]string{}, group.ImageIDs...), Kind: apiv1.QuestionImageGroupKind(group.Kind),
		})
	}
	return &projected
}

func externalQuestionOutcome(request apiv1.QuestionResponseRequest) clarification.Outcome {
	outcome := clarification.Outcome{}
	if request.Rejected != nil {
		outcome.Rejected = *request.Rejected
	}
	if request.RejectReason != nil {
		outcome.RejectReason = *request.RejectReason
	}
	if request.Answers == nil {
		return outcome
	}
	outcome.Answers = make([]clarification.Answer, 0, len(*request.Answers))
	for _, answer := range *request.Answers {
		projected := clarification.Answer{QuestionID: answer.QuestionId}
		if answer.SelectedOptions != nil {
			projected.SelectedOptions = append([]string{}, (*answer.SelectedOptions)...)
		}
		if answer.CustomText != nil {
			projected.CustomText = *answer.CustomText
		}
		for _, attachment := range derefQuestionAnswerAttachments(answer.Attachments) {
			projected.Attachments = append(projected.Attachments, clarification.AnswerAttachment{
				AttachmentID: attachment.AttachmentId,
				Type:         questionStringPointer(attachment.Type),
				Name:         questionStringPointer(attachment.Name),
				MimeType:     questionStringPointer(attachment.MimeType),
				SizeBytes:    questionInt64Pointer(attachment.SizeBytes),
				DeliveryMode: questionStringPointer(attachment.DeliveryMode),
			})
		}
		for _, annotation := range derefQuestionAnswerAnnotations(answer.Annotations) {
			projected.Annotations = append(projected.Annotations, clarificationprotocol.AnswerAnnotation{
				ImageID: annotation.ImageId, X: annotation.X, Y: annotation.Y,
				Width: annotation.Width, Height: annotation.Height,
				ImageWidth: annotation.ImageWidth, ImageHeight: annotation.ImageHeight,
				Comment: annotation.Comment,
			})
		}
		outcome.Answers = append(outcome.Answers, projected)
	}
	return outcome
}

func derefQuestionAnswerAttachments(value *[]apiv1.QuestionAnswerAttachment) []apiv1.QuestionAnswerAttachment {
	if value == nil {
		return nil
	}
	return *value
}

func derefQuestionAnswerAnnotations(value *[]apiv1.QuestionAnswerAnnotation) []apiv1.QuestionAnswerAnnotation {
	if value == nil {
		return nil
	}
	return *value
}

func questionStringPointer(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func questionInt64Pointer(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}
