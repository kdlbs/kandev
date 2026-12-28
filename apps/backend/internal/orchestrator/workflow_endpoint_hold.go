package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

const (
	workflowEndpointHoldKind                = "workflow_endpoint_unattached"
	workflowEndpointHoldNotice              = "Step prompt on hold. This agent can't signal completion in a reused conversation. Send it anyway, move the task, or continue in a new conversation."
	metaKeyWorkflowEndpointHeld             = "workflow_endpoint_held"
	metaKeyWorkflowEndpointUnattachedReason = "workflow_endpoint_unattached_reason"
)

var errWorkflowEndpointPromptHeld = errors.New("workflow prompt held because its completion endpoint is unattached")

func workflowEndpointUnattachedReason(err error) string {
	var unattached interface {
		WorkflowEndpointUnattachedReason() string
	}
	if !errors.As(err, &unattached) {
		return ""
	}
	reason := unattached.WorkflowEndpointUnattachedReason()
	switch reason {
	case "unsupported", "background_work", "unverified":
		return reason
	default:
		return "unverified"
	}
}

func isWorkflowEndpointHeldPrompt(message *messagequeue.QueuedMessage) bool {
	if message == nil || message.Metadata == nil {
		return false
	}
	held, _ := message.Metadata[metaKeyWorkflowEndpointHeld].(bool)
	return held
}

func isAutomatedWorkflowEndpointPrompt(message *messagequeue.QueuedMessage) bool {
	return isQueuedWorkflowAutoStart(message) || isServerWorkflowWaitWake(message)
}

func (s *Service) workflowEndpointHoldForQueuedPrompt(
	ctx context.Context,
	message *messagequeue.QueuedMessage,
) func(context.Context, string) error {
	if !isAutomatedWorkflowEndpointPrompt(message) || !s.StepRequiresCompletionSignal(ctx, message.TaskID) {
		return nil
	}
	return func(holdCtx context.Context, reason string) error {
		if message.Metadata == nil {
			message.Metadata = make(map[string]interface{})
		}
		message.Metadata[metaKeyWorkflowEndpointHeld] = true
		message.Metadata[metaKeyWorkflowEndpointUnattachedReason] = reason
		entry := workflowEndpointHoldEntryFromQueue(message)
		if entry == nil {
			session, err := s.repo.GetTaskSession(holdCtx, message.SessionID)
			if err != nil {
				return err
			}
			_, captured, required, err := s.captureWorkflowStartPromptAdmission(holdCtx, message.TaskID, session)
			if err != nil {
				return err
			}
			if !required {
				return errWorkflowStartPromptEntryUnavailable
			}
			entry = &captured
		}
		message.Metadata[metaKeyWorkflowStartPromptEntry] = workflowStartPromptEntryMetadataValue(*entry)
		s.writeWorkflowEndpointHoldNotice(holdCtx, message.TaskID, message.SessionID, *entry, reason)
		return nil
	}
}

func workflowEndpointHoldEntryFromQueue(message *messagequeue.QueuedMessage) *messagequeue.WorkflowEntryIdentity {
	if message == nil {
		return nil
	}
	entry, err := queuedWorkflowStartPromptEntry(message)
	if err != nil || entry == nil {
		return nil
	}
	return entry
}

func workflowEndpointHoldEntryKey(entry messagequeue.WorkflowEntryIdentity) string {
	return strings.Join([]string{
		entry.WorkflowID,
		entry.WorkflowStepID,
		stringInt64(entry.TransitionID),
		stringInt64(entry.LifecycleGeneration),
	}, ":")
}

func stringInt64(value int64) string {
	return fmt.Sprintf("%d", value)
}

func workflowEndpointHoldNoticeID(taskID, sessionID string, entry messagequeue.WorkflowEntryIdentity) string {
	identity := strings.Join([]string{
		"workflow-endpoint-unattached-v1", taskID, sessionID, workflowEndpointHoldEntryKey(entry),
	}, "\x00")
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(identity)).String()
}

func (s *Service) writeWorkflowEndpointHoldNotice(
	ctx context.Context,
	taskID, sessionID string,
	entry messagequeue.WorkflowEntryIdentity,
	reason string,
) {
	creator, ok := s.messageCreator.(lifecycleRecoveryNoticeMessageCreator)
	if !ok || taskID == "" || sessionID == "" {
		return
	}
	if reason == "" {
		reason = "unverified"
	}
	metadata := map[string]interface{}{
		"kind":              workflowEndpointHoldKind,
		"variant":           "warning",
		"reason":            reason,
		"workflow_entry_id": stringInt64(entry.TransitionID),
	}
	if err := creator.CreateSessionLifecycleMessageIdempotent(
		ctx,
		workflowEndpointHoldNoticeID(taskID, sessionID, entry),
		taskID,
		workflowEndpointHoldNotice,
		sessionID,
		string(v1.MessageTypeStatus),
		metadata,
	); err != nil {
		s.logger.Warn("failed to persist workflow endpoint hold notice",
			zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
	}
}

func (s *Service) holdAutoStartPromptAtWorkflowEntry(
	ctx context.Context,
	state *autoStartStepPromptState,
	reason string,
) error {
	if state == nil || state.step == nil || !state.step.AutoAdvanceRequiresSignal {
		return errWorkflowStartPromptEntryUnavailable
	}
	if state.takenMsg != nil {
		s.requeueAutoStartStepMessage(state)
	}
	identity, entry, required, err := s.captureWorkflowStartPromptAdmission(ctx, state.taskID, state.session)
	if err != nil {
		return err
	}
	if !required {
		return errWorkflowStartPromptEntryUnavailable
	}
	configMode, _ := state.session.Metadata["config_mode"].(bool)
	_, err = s.persistAutoStartPromptAtWorkflowEntry(
		ctx, state.taskID, state.sessionID, state.prompt, state.planMode,
		state.attachments, state.origin, state.userMessageRecorded,
		state.references, state.handoffForQueue, state.dispatchInputPresent, configMode, identity, entry, reason,
	)
	if err != nil {
		return err
	}
	s.publishQueueStatusEventForIdentity(ctx, identity)
	s.writeWorkflowEndpointHoldNotice(ctx, state.taskID, state.sessionID, entry, reason)
	return nil
}
