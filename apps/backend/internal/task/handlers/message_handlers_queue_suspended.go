package handlers

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

type suspendedPrompt struct {
	taskID, sessionID, content, model string
	planMode                          bool
	attachments                       []v1.MessageAttachment
	references                        []v1.EntityReference
	deliverySubmissionID              string
}

// queueSuspendedPrompt keeps an accepted message while its provider profile
// waits for a resource. The transcript row already exists, so the queue entry
// carries its identity and records no second row.
func (h *MessageHandlers) queueSuspendedPrompt(ctx context.Context, prompt suspendedPrompt, promptErr error) bool {
	var suspended *orchestrator.FixedProfileSuspendedError
	if !errors.As(promptErr, &suspended) {
		return false
	}
	session, err := h.service.GetTaskSession(ctx, prompt.sessionID)
	if err != nil || session == nil || isTerminalSessionState(session.State) {
		return false
	}
	metadata := orchestrator.NewUserMessageMeta().
		WithDirectUserInput(true).
		WithPlanMode(prompt.planMode).
		WithAttachments(prompt.attachments).
		WithEntityReferences(prompt.references).
		ToMap()
	if metadata == nil {
		metadata = map[string]interface{}{}
	}
	metadata["user_message_recorded"] = true
	metadata[orchestrator.MetaKeyTurnStartAlreadyProcessed] = true
	if prompt.deliverySubmissionID != "" {
		metadata[messagequeue.MetadataDurableTranscriptMessageID] = prompt.deliverySubmissionID
	}
	if queueErr := h.orchestrator.QueueUserPrompt(
		ctx, prompt.taskID, prompt.sessionID, prompt.content, prompt.model,
		prompt.planMode, prompt.attachments, metadata, true,
	); queueErr != nil {
		h.logger.Warn("failed to queue prompt during provider wait",
			zap.String("task_id", prompt.taskID), zap.String("session_id", prompt.sessionID), zap.Error(queueErr))
		return false
	}
	return true
}
