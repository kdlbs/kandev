package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

const (
	workflowEndpointHoldKind                = "workflow_endpoint_unattached"
	metaKeyWorkflowEndpointUnattachedReason = "workflow_endpoint_unattached_reason"
)

// workflowEndpointHoldNotice is the stored text. The web client translates the
// notice from its reason code.
func workflowEndpointHoldNotice(reason string) string {
	switch reason {
	case models.WorkflowEndpointReasonBackgroundWork:
		return "Step prompt on hold. This agent still has background work. Kandev tries again after the agent's next turn. You can also send it now or move the task."
	case models.WorkflowEndpointReasonUnverified:
		return "Step prompt on hold. Kandev couldn't confirm that this agent can signal completion in the reused conversation. Send it anyway, move the task, or continue in a new conversation."
	default:
		return "Step prompt on hold. This agent can't signal completion in a reused conversation. Send it anyway, move the task, or continue in a new conversation."
	}
}

var errWorkflowEndpointPromptHeld = errors.New("workflow prompt held because its completion endpoint is unattached")

func isAutomatedWorkflowEndpointPrompt(message *messagequeue.QueuedMessage) bool {
	return isQueuedWorkflowAutoStart(message) || isServerWorkflowWaitWake(message)
}

// holdPromptForUnattachedEndpoint saves a prompt that its dispatch refused to
// send without a completion endpoint. It returns the claim that the caller still
// has to roll back and the error to report; other bind errors pass through.
func (s *Service) holdPromptForUnattachedEndpoint(
	ctx context.Context,
	sessionID string,
	rollback promptClaimRollback,
	options promptTaskOptions,
	bindErr error,
) (promptClaimRollback, error) {
	var unattached *agentruntime.WorkflowEndpointUnattachedError
	if options.workflowEndpointHold == nil || !errors.As(bindErr, &unattached) {
		return rollback, bindErr
	}
	if err := options.workflowEndpointHold(ctx, unattached.Reason); err != nil {
		return rollback, errors.Join(bindErr, fmt.Errorf("hold workflow prompt: %w", err))
	}
	// Only turns this dispatch created may close. An adopted turn belongs to an
	// earlier dispatch.
	var turnIDs []string
	if options.workflowEndpointHoldTurnID != "" {
		turnIDs = append(turnIDs, options.workflowEndpointHoldTurnID)
	}
	if rollback.createdTurn && rollback.turnID != "" && rollback.turnID != options.workflowEndpointHoldTurnID {
		turnIDs = append(turnIDs, rollback.turnID)
	}
	if err := s.closeHeldPromptTurns(context.WithoutCancel(ctx), sessionID, turnIDs, unattached.Reason); err != nil {
		// The prompt is already saved, so another error would queue a second copy.
		s.logger.Error("failed to close the turn of a held workflow prompt",
			zap.String("session_id", sessionID), zap.Error(err))
		return rollback, errWorkflowEndpointPromptHeld
	}
	if slices.Contains(turnIDs, rollback.turnID) {
		rollback.turnID = ""
		rollback.createdTurn = false
	}
	return rollback, errWorkflowEndpointPromptHeld
}

func (s *Service) closeHeldPromptTurns(ctx context.Context, sessionID string, turnIDs []string, reason string) error {
	if len(turnIDs) == 0 {
		return nil
	}
	closer, ok := s.turnService.(interface {
		MarkTurnLifecycleOnlyAndComplete(context.Context, string, string, string) error
	})
	if !ok {
		return errors.New("turn service cannot close held workflow turns")
	}
	for _, turnID := range turnIDs {
		if err := closer.MarkTurnLifecycleOnlyAndComplete(ctx, sessionID, turnID, reason); err != nil {
			return fmt.Errorf("close held workflow turn %q: %w", turnID, err)
		}
		s.activeTurns.CompareAndDelete(sessionID, turnID)
	}
	return nil
}

// recordUnattachedWorkflowEndpoint tags the turn of a prompt that is sent
// without a completion endpoint, so a later refusal can name the reason.
func (s *Service) recordUnattachedWorkflowEndpoint(ctx context.Context, sessionID, turnID, reason string) error {
	if turnID == "" || s.turnService == nil {
		return nil
	}
	if err := s.turnService.PatchTurnMetadata(ctx, sessionID, turnID, map[string]interface{}{
		models.TurnMetaKeyWorkflowEndpointUnattachedReason: reason,
	}); err != nil {
		return fmt.Errorf("record unattached workflow endpoint reason: %w", err)
	}
	return nil
}

func (s *Service) workflowEndpointHoldForQueuedPrompt(
	ctx context.Context,
	message *messagequeue.QueuedMessage,
) func(context.Context, string) error {
	if !isAutomatedWorkflowEndpointPrompt(message) || !s.StepRequiresCompletionSignal(ctx, message.TaskID) {
		return nil
	}
	return func(holdCtx context.Context, reason string) error {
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
		if message.Metadata == nil {
			message.Metadata = make(map[string]interface{})
		}
		message.Metadata[messagequeue.MetadataWorkflowEndpointHeld] = true
		message.Metadata[metaKeyWorkflowEndpointUnattachedReason] = reason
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

func workflowEndpointHoldNoticeID(taskID, sessionID string, entry messagequeue.WorkflowEntryIdentity, reason string) string {
	identity := strings.Join([]string{
		"workflow-endpoint-unattached-v1", taskID, sessionID, workflowEndpointHoldEntryKey(entry), reason,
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
		reason = models.WorkflowEndpointReasonUnverified
	}
	metadata := map[string]interface{}{
		"kind":              workflowEndpointHoldKind,
		"variant":           "warning",
		"reason":            reason,
		"workflow_entry_id": stringInt64(entry.TransitionID),
	}
	if err := creator.CreateSessionLifecycleMessageIdempotent(
		ctx,
		workflowEndpointHoldNoticeID(taskID, sessionID, entry, reason),
		taskID,
		workflowEndpointHoldNotice(reason),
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
	// The saved prompt already contains the merged handoff message.
	s.acknowledgeOrdinaryQueueEntry(ctx, state.sessionID, state.takenMsg)
	s.publishQueueStatusEventForIdentity(ctx, identity)
	s.writeWorkflowEndpointHoldNotice(ctx, state.taskID, state.sessionID, entry, reason)
	return nil
}

// releaseWorkflowEndpointHolds returns held prompts to normal dispatch after a
// provider turn ends. A hold for background work gets one new attempt per turn,
// because that work can finish. A prompt from an earlier workflow entry is
// released so that dispatch validation discards it. Other holds wait for a
// person.
func (s *Service) releaseWorkflowEndpointHolds(ctx context.Context, sessionID string) {
	if s.messageQueue == nil {
		return
	}
	status := s.messageQueue.GetStatus(ctx, sessionID)
	if !status.AutoRun {
		return
	}
	for i := range status.Entries {
		entry := &status.Entries[i]
		if !entry.IsWorkflowEndpointHeld() || !s.workflowEndpointHoldIsReleasable(ctx, entry) {
			continue
		}
		message, ok, err := s.messageQueue.TakeQueuedEntry(ctx, sessionID, entry.ID)
		if err != nil || !ok {
			continue
		}
		delete(message.Metadata, messagequeue.MetadataWorkflowEndpointHeld)
		delete(message.Metadata, metaKeyWorkflowEndpointUnattachedReason)
		s.restoreQueuedMessage(ctx, message)
	}
}

func (s *Service) workflowEndpointHoldIsReleasable(ctx context.Context, message *messagequeue.QueuedMessage) bool {
	if message.Metadata[metaKeyWorkflowEndpointUnattachedReason] == models.WorkflowEndpointReasonBackgroundWork {
		return true
	}
	return s.queuedWorkflowEntryIsSuperseded(ctx, message)
}

func (s *Service) queuedWorkflowEntryIsSuperseded(ctx context.Context, message *messagequeue.QueuedMessage) bool {
	entry, err := queuedWorkflowStartPromptEntry(message)
	if err != nil || entry == nil {
		return false
	}
	return errors.Is(s.validateWorkflowStartPromptEntry(ctx, message.TaskID, entry), errWorkflowStartPromptEntrySuperseded)
}
