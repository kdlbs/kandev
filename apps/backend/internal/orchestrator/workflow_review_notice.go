package orchestrator

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/review"
	"github.com/kdlbs/kandev/apps/backend/internal/workflow/engine"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

type lifecycleReviewNoticeWriter interface {
	CreateSessionLifecycleMessageIdempotent(
		context.Context, string, string, string, string, string, map[string]interface{},
	) error
}

type lifecycleReviewNoticeReader interface {
	GetSessionMessage(context.Context, string) (*models.Message, error)
}

func workflowReviewNoChangesMessageID(taskID, entryID string) string {
	if entryID == "" {
		return uuid.NewString()
	}
	return models.WorkflowReviewNoChangesMessageIDPrefix + taskID + ":" + entryID
}

func (s *Service) priorWorkflowReviewWasSkipped(ctx context.Context, in engine.ActionInput) (bool, error) {
	if in.EntryID == "" {
		return false, nil
	}
	reader, ok := s.messageCreator.(lifecycleReviewNoticeReader)
	if !ok {
		return false, nil
	}
	messageID := workflowReviewNoChangesMessageID(in.State.TaskID, in.EntryID)
	message, err := reader.GetSessionMessage(ctx, messageID)
	if err != nil || message == nil {
		return false, err
	}
	metadata := message.Metadata
	kind, _ := metadata["kind"].(string)
	entryID, _ := metadata["workflow_entry_id"].(string)
	stepID, _ := metadata["workflow_step_id"].(string)
	if message.ID != messageID || message.TaskID != in.State.TaskID ||
		message.AuthorType != models.MessageAuthorAgent || message.Type != models.MessageTypeStatus ||
		kind != "workflow_review_skipped" || entryID != in.EntryID || stepID != in.Step.ID {
		return false, errors.New("workflow review notice ID is already used by a different message")
	}
	return true, nil
}

func (s *Service) recordWorkflowReviewNoChanges(ctx context.Context, in engine.ActionInput, cause error) {
	if err := s.writeWorkflowReviewNoChanges(ctx, in, cause); err != nil {
		s.logger.Warn("could not persist skipped workflow review notice",
			zap.String("task_id", in.State.TaskID), zap.String("workflow_entry_id", in.EntryID), zap.Error(err))
	}
}

func (s *Service) writeWorkflowReviewNoChanges(ctx context.Context, in engine.ActionInput, cause error) error {
	writer, ok := s.messageCreator.(lifecycleReviewNoticeWriter)
	if !ok {
		return errors.New("lifecycle review notice writer is not configured")
	}
	sessionID := in.State.SessionID
	var noChanges *review.NoChangesError
	if errors.As(cause, &noChanges) && noChanges.SessionID != "" {
		sessionID = noChanges.SessionID
	}
	if sessionID == "" {
		return errors.New("skipped review has no session for its task notice")
	}
	messageID := workflowReviewNoChangesMessageID(in.State.TaskID, in.EntryID)
	return writer.CreateSessionLifecycleMessageIdempotent(
		ctx, messageID, in.State.TaskID,
		"Automatic code review skipped because the task has no changed files to review.",
		sessionID, string(v1.MessageTypeStatus), map[string]interface{}{
			"kind":              "workflow_review_skipped",
			"reason":            review.CodeNoChanges,
			"status":            "skipped",
			"workflow_step_id":  in.Step.ID,
			"workflow_entry_id": in.EntryID,
		},
	)
}
