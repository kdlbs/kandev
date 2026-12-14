package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/routingerr"
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/watcher"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

const (
	workflowReplacementAttachFailureMessage = "The replacement workspace could not be attached."
	workflowReplacementAttachFailureNotice  = "The next workflow step could not start because its workspace could not be attached."
	workflowReplacementAttachFailureKind    = "workflow_replacement_attach_failed"
)

type workflowReplacementAttachFailureCommitter interface {
	CommitWorkflowReplacementAttachFailure(
		context.Context,
		string,
		string,
		string,
		int64,
		models.LastAgentError,
	) (bool, time.Time, error)
}

func workflowReplacementAttachFailureMessageID(taskID, destinationSessionID string) string {
	return models.WorkflowReplacementAttachFailedMessageIDPrefix + taskID + ":" + destinationSessionID
}

// settleWorkflowReplacementAttachFailure records a definitive workspace-only
// attach refusal on the newly allocated destination. It never changes the
// source conversation's session state.
func (s *Service) settleWorkflowReplacementAttachFailure(
	ctx context.Context,
	taskID, sourceSessionID string,
	destination *models.TaskSession,
	launchErr error,
) error {
	if destination == nil || destination.ID == "" || launchErr == nil {
		return nil
	}
	if errors.Is(launchErr, executor.ErrExecutionAlreadyRunning) ||
		executor.IsSessionStateSwitched(launchErr) ||
		agentruntime.IsRetryableSessionRecoveryGuardError(launchErr) {
		return nil
	}
	settleCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return s.withSessionPromptAdmission(settleCtx, destination.ID, func(admittedCtx context.Context) error {
		return s.commitWorkflowReplacementAttachFailure(
			admittedCtx, taskID, sourceSessionID, destination, launchErr,
		)
	})
}

func (s *Service) commitWorkflowReplacementAttachFailure(
	ctx context.Context,
	taskID, sourceSessionID string,
	destination *models.TaskSession,
	launchErr error,
) error {
	committer, ok := s.repo.(workflowReplacementAttachFailureCommitter)
	if !ok {
		return errors.New("session repository does not support workflow replacement attach failure writes")
	}
	errorValue := workflowReplacementAttachLastAgentError(taskID, destination.ID, launchErr)
	changed, updatedAt, err := committer.CommitWorkflowReplacementAttachFailure(
		ctx,
		taskID,
		destination.ID,
		destination.QueueIncarnationID,
		destination.RouteGeneration,
		errorValue,
	)
	if err != nil {
		return fmt.Errorf("commit workflow replacement attach failure: %w", err)
	}
	if !changed {
		return s.retryWorkflowReplacementAttachFailureCompletion(
			ctx, taskID, sourceSessionID, destination,
		)
	}
	s.releaseCeilingReservation(destination.ID)
	fallback := taskSessionAfterStateWrite(
		destination, models.TaskSessionStateFailed, errorValue.Message, updatedAt,
	)
	fallback.Metadata = cloneSessionMetadata(destination.Metadata)
	fallback.Metadata[models.SessionMetaKeyLastAgentError] = errorValue
	refreshed := s.markDynamicRouteActionRequiredForSettlement(
		ctx, destination.ID, destination.RouteGeneration, "workflow_replacement_launch_failed",
	)
	if refreshed == nil {
		refreshed = fallback
	}
	historyErr := s.persistWorkflowReplacementAttachFailureHistory(
		ctx, taskID, destination.ID, errorValue,
	)
	// The history turn refreshes the session row, so re-read before publishing
	// the one authoritative FAILED transition.
	refreshed = s.refreshTaskSessionOr(ctx, destination.ID, refreshed)
	authoritativeUpdatedAt := updatedAt.UTC()
	if !refreshed.UpdatedAt.IsZero() {
		authoritativeUpdatedAt = refreshed.UpdatedAt.UTC()
	}
	s.publishAcceptedTaskSessionState(
		ctx,
		taskID,
		destination.ID,
		models.TaskSessionStateCreated,
		models.TaskSessionStateFailed,
		errorValue.Message,
		&authoritativeUpdatedAt,
		refreshed,
	)
	noticeErr := s.writeWorkflowReplacementAttachFailureNotice(
		ctx, taskID, sourceSessionID, destination.ID,
	)
	return errors.Join(historyErr, noticeErr)
}

// retryWorkflowReplacementAttachFailureCompletion finishes message writes that
// failed after the guarded FAILED commit. The accepted failure stays the
// durable owner, so it reuses the stored stamp and deterministic message IDs
// without releasing the reservation or publishing another terminal event.
func (s *Service) retryWorkflowReplacementAttachFailureCompletion(
	ctx context.Context,
	taskID, sourceSessionID string,
	destination *models.TaskSession,
) error {
	persisted, err := s.repo.GetTaskSession(ctx, destination.ID)
	if err != nil {
		return fmt.Errorf("load accepted workflow replacement attach failure: %w", err)
	}
	if persisted == nil || persisted.State != models.TaskSessionStateFailed {
		return nil
	}
	stored, ok := models.LoadLastAgentError(persisted.Metadata)
	if !ok || !isWorkflowReplacementAttachFailure(stored) {
		return nil
	}
	if persisted.RouteGeneration == destination.RouteGeneration {
		s.markDynamicRouteActionRequiredForSettlement(
			ctx, persisted.ID, destination.RouteGeneration, "workflow_replacement_launch_failed",
		)
	}
	historyErr := s.persistWorkflowReplacementAttachFailureHistory(
		ctx, taskID, persisted.ID, stored,
	)
	noticeErr := s.writeWorkflowReplacementAttachFailureNotice(
		ctx, taskID, sourceSessionID, persisted.ID,
	)
	return errors.Join(historyErr, noticeErr)
}

func isWorkflowReplacementAttachFailure(value models.LastAgentError) bool {
	return value.Message == workflowReplacementAttachFailureMessage &&
		value.Phase == models.LaunchErrorPhaseBootstrap &&
		value.Code == models.LaunchErrorCategoryGenericLaunchFailure &&
		value.Stamp() != ""
}

// persistWorkflowReplacementAttachFailureHistory records the replacement's
// recovery entry in a completed lifecycle turn. The replacement never started,
// so creating an active foreground turn would leave it open forever.
func (s *Service) persistWorkflowReplacementAttachFailureHistory(
	ctx context.Context,
	taskID, sessionID string,
	errorValue models.LastAgentError,
) error {
	if s.messageCreator == nil {
		return errors.New("workflow replacement attach failure history creator is unavailable")
	}
	writer, ok := s.messageCreator.(lifecycleReviewNoticeWriter)
	if !ok {
		return errors.New("workflow replacement attach failure history requires lifecycle message support")
	}
	data := watcher.AgentEventData{
		TaskID:                 taskID,
		SessionID:              sessionID,
		ErrorMessage:           errorValue.Message,
		FailureCode:            errorValue.Code,
		FailureDetails:         errorValue.Details,
		StartupFailureReason:   errorValue.StartupReason,
		StartupFailureAttempts: errorValue.StartupAttempts,
		StartupFailureNPMCode:  errorValue.StartupNPMCode,
		Phase:                  errorValue.Phase,
		AttemptID:              errorValue.AttemptID,
		ErrorStamp:             errorValue.Stamp(),
		Causes:                 errorValue.Causes,
	}
	statusMsg, meta := s.buildRecoveryStatusMessage(ctx, data)
	return writer.CreateSessionLifecycleMessageIdempotent(
		ctx,
		recoveryStatusMessageID(sessionID, agentFailureStamp(data)),
		taskID,
		statusMsg,
		sessionID,
		string(v1.MessageTypeStatus),
		meta,
	)
}

func workflowReplacementAttachLastAgentError(taskID, sessionID string, launchErr error) models.LastAgentError {
	occurredAt := time.Now().UTC()
	details := ""
	if launchErr != nil {
		details = routingerr.Sanitize(launchErr.Error())
	}
	return models.LastAgentError{
		Message:         workflowReplacementAttachFailureMessage,
		OccurredAt:      occurredAt,
		Scope:           models.ErrorScopeSession,
		Phase:           models.LaunchErrorPhaseBootstrap,
		Code:            models.LaunchErrorCategoryGenericLaunchFailure,
		Details:         details,
		RecoveryActions: []string{models.RecoveryActionRetryLaunch},
		StampValue: models.StableLaunchErrorStamp(
			taskID, sessionID, models.LaunchErrorCategoryGenericLaunchFailure,
			occurredAt.Format(time.RFC3339Nano),
		),
	}
}

func (s *Service) writeWorkflowReplacementAttachFailureNotice(
	ctx context.Context,
	taskID, sourceSessionID, destinationSessionID string,
) error {
	writer, ok := s.messageCreator.(lifecycleReviewNoticeWriter)
	if !ok {
		return errors.New("workflow replacement attach notice writer is not configured")
	}
	if sourceSessionID == "" {
		return errors.New("workflow replacement attach failure has no source session")
	}
	return writer.CreateSessionLifecycleMessageIdempotent(
		ctx,
		workflowReplacementAttachFailureMessageID(taskID, destinationSessionID),
		taskID,
		workflowReplacementAttachFailureNotice,
		sourceSessionID,
		string(v1.MessageTypeStatus),
		map[string]interface{}{
			"kind":                   workflowReplacementAttachFailureKind,
			"variant":                "warning",
			"status":                 "failed",
			"destination_session_id": destinationSessionID,
		},
	)
}
