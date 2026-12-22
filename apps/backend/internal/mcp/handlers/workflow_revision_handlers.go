package handlers

import (
	"context"
	"encoding/json"
	"errors"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type workflowReviewMessageStore interface {
	GetWorkflowReviewCandidate(context.Context, string) (*models.WorkflowReviewCandidate, error)
	RecordWorkflowReviewMessage(context.Context, string, string, string, *models.WorkflowReviewMessage) (*models.WorkflowReviewMessageResult, error)
}

func parseMessageWorkflowMessage(
	msg *ws.Message,
	raw json.RawMessage,
	deliveryMode string,
) (*models.WorkflowReviewMessage, string) {
	reviewMessage, err := models.ParseWorkflowReviewMessage(raw)
	if err != nil {
		return nil, err.Error()
	}
	if reviewMessage != nil && deliveryMode == "report" {
		return nil, "workflow_message is not supported for status reports"
	}
	if reviewMessage == nil {
		return nil, ""
	}
	return reviewMessage, reviewMessage.CanonicalJSON()
}

func (h *Handlers) recordMessageWorkflowReview(
	ctx context.Context,
	msg *ws.Message,
	targetTaskID, senderSessionID string,
	message *models.WorkflowReviewMessage,
) (*models.WorkflowReviewMessageResult, *ws.Message) {
	store, ok := h.taskRepo.(workflowReviewMessageStore)
	if !ok {
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError,
			"workflow review storage is unavailable", nil)
		return nil, response
	}
	candidate, err := store.GetWorkflowReviewCandidate(ctx, message.CandidateRef)
	if errors.Is(err, models.ErrWorkflowReviewNotFound) {
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation,
			"workflow_message references an unknown candidate; rediscover the current candidate", nil)
		return nil, response
	}
	if err != nil {
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError,
			"failed to read workflow review candidate", nil)
		return nil, response
	}
	if candidate.TaskID != targetTaskID {
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeForbidden,
			"workflow_message candidate belongs to another task", nil)
		return nil, response
	}
	result, err := store.RecordWorkflowReviewMessage(ctx, message.CandidateRef, message.RequestID,
		senderSessionID, message)
	if err != nil {
		return nil, h.workflowReviewMessageErrorResponse(msg, err)
	}
	return result, nil
}

func (h *Handlers) workflowReviewMessageErrorResponse(msg *ws.Message, err error) *ws.Message {
	var code, message string
	switch {
	case errors.Is(err, models.ErrWorkflowReviewMessageInvalid):
		code, message = ws.ErrorCodeValidation, "workflow_message is invalid: "+err.Error()
	case errors.Is(err, models.ErrWorkflowReviewForbidden):
		code, message = ws.ErrorCodeForbidden, "workflow_message actor is not authorized for this review candidate"
	case errors.Is(err, models.ErrWorkflowReviewStale), errors.Is(err, models.ErrWorkflowReviewNotFound):
		code, message = ws.ErrorCodeConflict, "workflow_message is stale; rediscover the current candidate and evidence version before retrying"
	default:
		if h.logger != nil {
			h.logger.Error("failed to record workflow review message", zap.Error(err))
		}
		code, message = ws.ErrorCodeInternalError, "failed to record workflow review message"
	}
	response, _ := ws.NewError(msg.ID, msg.Action, code, message, nil)
	return response
}

func workflowReviewMessageResultPayload(result *models.WorkflowReviewMessageResult) map[string]interface{} {
	if result == nil {
		return nil
	}
	payload := map[string]interface{}{
		"candidate_ref": result.CandidateRef, "request_id": result.RequestID,
		"generation": result.Generation, "evidence_version": result.EvidenceVersion,
		"review_state": result.ReviewState, "disposition": result.Disposition,
		"open_finding_ids": append([]string{}, result.OpenFindingIDs...),
		"advances_step":    false,
	}
	if result.FindingID != "" {
		payload["finding_id"] = result.FindingID
	}
	return payload
}

func (h *Handlers) recordMessageWorkflowReviewBeforeDispatch(
	ctx context.Context,
	msg *ws.Message,
	operation *models.TaskMessageSendOperation,
	targetTaskID, senderSessionID string,
	message *models.WorkflowReviewMessage,
	senderMeta map[string]interface{},
) (*models.WorkflowReviewMessageResult, *ws.Message) {
	if message == nil {
		return nil, nil
	}
	result, response := h.recordMessageWorkflowReview(ctx, msg, targetTaskID, senderSessionID, message)
	if response != nil {
		h.rejectSendOperationBeforeDispatch(ctx, operation)
		return nil, response
	}
	senderMeta["workflow_message"] = message
	senderMeta["workflow_message_result"] = workflowReviewMessageResultPayload(result)
	return result, nil
}

type workflowCompletionReviewStore interface {
	GetLatestWorkflowReviewCandidate(context.Context, string) (*models.WorkflowReviewCandidate, error)
	ListOpenWorkflowReviewFindings(context.Context, string, string) ([]*models.WorkflowReviewFinding, error)
	ListMessages(context.Context, string) ([]*models.Message, error)
	SetSessionMetadataKey(context.Context, string, string, interface{}) error
}

func workflowAcknowledgedMessageIDs(metadata map[string]interface{}) map[string]bool {
	acked := map[string]bool{}
	if metadata == nil {
		return acked
	}
	switch value := metadata[models.SessionMetaKeyWorkflowAcknowledgedMessages].(type) {
	case []string:
		for _, id := range value {
			if id != "" {
				acked[id] = true
			}
		}
	case []interface{}:
		for _, raw := range value {
			if id, ok := raw.(string); ok && id != "" {
				acked[id] = true
			}
		}
	}
	return acked
}

func legacyPeerCorrectionMessage(message *models.Message) bool {
	if message == nil || message.AuthorType != models.MessageAuthorUser || message.Metadata == nil {
		return false
	}
	senderTaskID, _ := message.Metadata["sender_task_id"].(string)
	if senderTaskID == "" {
		return false
	}
	if _, typed := message.Metadata["workflow_message"]; typed {
		return false
	}
	return true
}

func (h *Handlers) enforceWorkflowCompletionReview(
	ctx context.Context,
	msg *ws.Message,
	task *models.Task,
	session *models.TaskSession,
	acknowledgedIDs []string,
) (*ws.Message, error) {
	store, ok := h.taskRepo.(workflowCompletionReviewStore)
	if !ok || store == nil || task == nil || session == nil {
		return nil, nil
	}
	candidate, err := store.GetLatestWorkflowReviewCandidate(ctx, task.ID)
	if err != nil {
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError,
			"failed to read workflow review disposition", nil)
		return response, nil
	}
	if candidate == nil {
		return nil, nil
	}
	if response, responseErr := workflowReviewDispositionConflict(ctx, msg, store, task, candidate); response != nil || responseErr != nil {
		return response, responseErr
	}
	return h.enforceLegacyWorkflowCorrectionAcks(ctx, msg, store, session, candidate, acknowledgedIDs)
}

func workflowReviewDispositionConflict(
	ctx context.Context,
	msg *ws.Message,
	store workflowCompletionReviewStore,
	task *models.Task,
	candidate *models.WorkflowReviewCandidate,
) (*ws.Message, error) {
	if task.WorkflowStepID != candidate.DestinationStepID ||
		candidate.ReviewState == models.WorkflowReviewStateApproved ||
		candidate.ReviewState == models.WorkflowReviewStateSkipped {
		return nil, nil
	}
	open, err := store.ListOpenWorkflowReviewFindings(ctx, task.ID, candidate.LineageID)
	if err != nil {
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError,
			"failed to read unresolved workflow review findings", nil)
		return response, nil
	}
	openIDs := make([]string, 0, len(open))
	for _, finding := range open {
		if finding != nil {
			openIDs = append(openIDs, finding.FindingID)
		}
	}
	return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict,
		"review disposition is required before completing this step", map[string]interface{}{
			"reason": "review_disposition_required", "candidate_ref": candidate.CandidateRef,
			"request_id": candidate.RequestID, "review_state": candidate.ReviewState,
			"open_finding_ids": openIDs,
		})
}

func (h *Handlers) enforceLegacyWorkflowCorrectionAcks(
	ctx context.Context,
	msg *ws.Message,
	store workflowCompletionReviewStore,
	session *models.TaskSession,
	candidate *models.WorkflowReviewCandidate,
	acknowledgedIDs []string,
) (*ws.Message, error) {
	messages, err := store.ListMessages(ctx, session.ID)
	if err != nil {
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError,
			"failed to read delivered peer corrections", nil)
		return response, nil
	}
	acked := workflowAcknowledgedMessageIDs(session.Metadata)
	pending := legacyWorkflowCorrectionPendingIDs(messages, candidate, acked, workflowMessageIDSet(acknowledgedIDs))
	if len(pending) > 0 {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict,
			"acknowledge delivered peer corrections with acknowledged_message_ids before completing",
			map[string]interface{}{"reason": "acknowledgment_required", "pending_message_ids": pending})
	}
	if len(acknowledgedIDs) > 0 {
		if err := h.persistWorkflowAcknowledgedMessageIDs(ctx, store, session.ID, acked, acknowledgedIDs); err != nil {
			response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError,
				"failed to persist acknowledged peer corrections", nil)
			return response, nil
		}
	}
	return nil, nil
}

func workflowMessageIDSet(ids []string) map[string]bool {
	set := map[string]bool{}
	for _, id := range ids {
		if id != "" {
			set[id] = true
		}
	}
	return set
}

func legacyWorkflowCorrectionPendingIDs(
	messages []*models.Message,
	candidate *models.WorkflowReviewCandidate,
	acked, requestAcked map[string]bool,
) []string {
	pending := make([]string, 0)
	for _, message := range messages {
		if !legacyPeerCorrectionMessage(message) || message.CreatedAt.Before(candidate.CreatedAt) {
			continue
		}
		if acked[message.ID] || requestAcked[message.ID] {
			continue
		}
		pending = append(pending, message.ID)
	}
	return pending
}

func (h *Handlers) persistWorkflowAcknowledgedMessageIDs(
	ctx context.Context,
	store workflowCompletionReviewStore,
	sessionID string,
	acked map[string]bool,
	acknowledgedIDs []string,
) error {
	updated := make([]string, 0, len(acked)+len(acknowledgedIDs))
	for id := range acked {
		updated = append(updated, id)
	}
	for _, id := range acknowledgedIDs {
		if id != "" && !acked[id] {
			acked[id] = true
			updated = append(updated, id)
		}
	}
	if len(updated) == 0 {
		return nil
	}
	if err := store.SetSessionMetadataKey(ctx, sessionID,
		models.SessionMetaKeyWorkflowAcknowledgedMessages, updated); err != nil {
		if h.logger != nil {
			h.logger.Warn("failed to persist acknowledged peer corrections", zap.Error(err))
		}
		return err
	}
	return nil
}
