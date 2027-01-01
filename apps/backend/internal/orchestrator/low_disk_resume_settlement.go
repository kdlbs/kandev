package orchestrator

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

func lowDiskStorageForEvent(data watcher.AgentEventData) (*models.AgentErrorStorage, bool) {
	storage := models.NormalizeAgentErrorStorage(data.Storage)
	if storage != nil && qualifyingLowDiskReason(storage.Reason) {
		return storage, true
	}
	for _, cause := range data.Causes {
		if cause.Operation != models.AgentErrorCauseOperationDelivery ||
			cause.Code != models.AgentErrorCauseCodeDeliveryStorage {
			continue
		}
		storage = models.NormalizeAgentErrorStorage(cause.Storage)
		if storage != nil && qualifyingLowDiskReason(storage.Reason) {
			return storage, true
		}
	}
	return nil, false
}

func qualifyingLowDiskReason(reason string) bool {
	switch reason {
	case models.AgentStorageReasonDiskSpaceLow,
		models.AgentStorageReasonFilesystemFull,
		models.AgentStorageReasonDiskQuotaExceeded:
		return true
	default:
		return false
	}
}

func (s *Service) handleReadyLowDiskStop(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
	turnAtEventFire string,
) (bool, bool, watcher.AgentEventData) {
	if !s.lowDiskStorageStopEligible(ctx, data, session) {
		return false, false, data
	}
	s.markReadyTurnForTerminal(
		data.SessionID, data.AgentExecutionID, data.PromptGeneration, turnAtEventFire,
		data.DeliveryStreamID, data.DeliverySequence, true,
	)
	if data.TaskID == "" {
		data.TaskID = session.TaskID
	}
	if data.TurnID == "" {
		data.TurnID = turnAtEventFire
	}
	handled, settleErr, manualAction := s.handleLowDiskStorageStop(ctx, data, session)
	if handled && settleErr == nil {
		s.drainQueuedAfterLowDiskStorageStop(ctx, data.TaskID, data.SessionID)
	}
	return handled, manualAction, data
}

// handleLowDiskStorageStop consumes a storage-owned terminal without allowing
// it to complete a workflow step. It records only eligible, settled delivery
// submissions; the interrupted prompt is never copied into the continuation.
func (s *Service) handleLowDiskStorageStop(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
) (bool, error, bool) {
	if !s.lowDiskStorageStopEligible(ctx, data, session) {
		return false, nil, false
	}
	taskID := data.TaskID
	if taskID == "" {
		taskID = session.TaskID
	}
	turnID := data.TurnID
	if turnID == "" {
		turnID, _ = s.peekActiveTurnID(ctx, data.SessionID)
	}
	data.TaskID = taskID
	data.TurnID = turnID
	if err := s.closeLowDiskInterruptedTurn(ctx, data); err != nil {
		return s.failLowDiskStorageSettlement(ctx, data, taskID, turnID, err)
	}
	if err := s.settleLowDiskStopWorkflowOutcome(ctx, taskID, data, turnID); err != nil {
		return s.failLowDiskStorageSettlement(ctx, data, taskID, turnID,
			fmt.Errorf("settle low-disk terminal: %w", err))
	}

	releaseAdmission := s.acquireLowDiskResumeAdmissionLock(data.SessionID)
	manualAction, persistErr := s.persistLowDiskResumeStop(ctx, data, session)
	releaseAdmission()
	if errors.Is(persistErr, errLowDiskResumeSuperseded) {
		return true, persistErr, false
	}
	if persistErr != nil {
		manualAction = true
		s.logger.Warn("low-disk terminal settled without a resumable continuation",
			zap.String("session_id", data.SessionID),
			zap.String("submission_id", data.DeliverySubmissionID), zap.Error(persistErr))
		noticeData := data
		noticeData.TaskID = taskID
		noticeData.TurnID = turnID
		s.recordLowDiskResumeManualRecoveryNotice(context.WithoutCancel(ctx), noticeData, turnID, false, false)
	}
	if waitErr := s.setLowDiskSessionWaitingForInput(context.WithoutCancel(ctx), taskID, data.SessionID); waitErr != nil {
		if persistErr == nil {
			s.recordLowDiskResumeManualRecoveryNotice(
				context.WithoutCancel(ctx), data, turnID, false,
				data.PromptFailureDisposition == streams.PromptFailureDispositionRetainRuntime,
			)
		}
		return true, errors.Join(persistErr, fmt.Errorf("set low-disk session waiting for input: %w", waitErr)), false
	}
	return true, nil, manualAction
}

func (s *Service) closeLowDiskInterruptedTurn(ctx context.Context, data watcher.AgentEventData) error {
	if data.TurnID == "" {
		return nil
	}
	if s.turnService != nil {
		if err := s.turnService.PatchTurnMetadata(ctx, data.SessionID, data.TurnID, map[string]interface{}{
			models.TurnMetaKeyErrorTerminated: true,
		}); err != nil {
			return fmt.Errorf("mark low-disk turn error-terminated: %w", err)
		}
	}
	if err := s.settleManagedInputTurn(
		ctx, data.TaskID, data.SessionID, data.TurnID, data.AgentExecutionID,
		messagequeue.ManagedInputStateUncertain, "delivery_stopped_for_storage_pressure",
	); err != nil {
		return fmt.Errorf("settle low-disk managed input: %w", err)
	}
	completionCtx := withWorkflowEffect(
		withReplyDisposition(ctx, streams.ReplyDispositionExcluded), workflowEffectForCompletion(data, data.TurnID),
	)
	if err := s.completeTurnForTaskSessionCheckedOwned(withCompletionEventTime(completionCtx, data.EventTime), data.TaskID, data.SessionID, data.TurnID); err != nil {
		return fmt.Errorf("close low-disk interrupted turn: %w", err)
	}
	s.clearAcceptedQueuedDispatch(data.SessionID)
	return nil
}

func (s *Service) failLowDiskStorageSettlement(
	ctx context.Context,
	data watcher.AgentEventData,
	taskID, turnID string,
	cause error,
) (bool, error, bool) {
	if s.isCancelInFlight(data.SessionID) {
		return true, errors.Join(errLowDiskResumeSuperseded, cause), false
	}
	settlementCtx := context.WithoutCancel(ctx)
	s.logger.Warn("low-disk terminal settlement failed; automatic continuation withheld",
		zap.String("session_id", data.SessionID),
		zap.String("submission_id", data.DeliverySubmissionID),
		zap.String("turn_id", turnID), zap.Error(cause))
	waitErr := s.setLowDiskSessionWaitingForInput(settlementCtx, taskID, data.SessionID)
	if waitErr != nil {
		cause = errors.Join(cause, fmt.Errorf("set low-disk session waiting for input: %w", waitErr))
	}
	noticeData := data
	noticeData.TaskID = taskID
	noticeData.TurnID = turnID
	retainedSettlementFailed := data.PromptFailureDisposition == streams.PromptFailureDispositionRetainRuntime
	s.recordLowDiskResumeManualRecoveryNotice(
		settlementCtx, noticeData, turnID, false, retainedSettlementFailed,
	)
	return true, cause, waitErr == nil
}

func (s *Service) setLowDiskSessionWaitingForInput(ctx context.Context, taskID, sessionID string) error {
	s.setSessionWaitingForInput(ctx, taskID, sessionID)
	current, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return err
	}
	if current == nil || current.State != models.TaskSessionStateWaitingForInput {
		state := initialSubmissionMissingState
		if current != nil {
			state = string(current.State)
		}
		return fmt.Errorf("session state is %s after waiting transition", state)
	}
	return nil
}

func (s *Service) notifyLowDiskResumeManualAction(ctx context.Context, data watcher.AgentEventData) {
	if data.SessionID == "" || s.repo == nil {
		return
	}
	releaseAdmission := s.acquireLowDiskResumeAdmissionLock(data.SessionID)
	session, err := s.repo.GetTaskSession(ctx, data.SessionID)
	if err != nil || session == nil || session.State != models.TaskSessionStateWaitingForInput {
		releaseAdmission()
		return
	}
	if s.messageQueue != nil {
		identity, identityErr := s.resolveQueueIdentityForSession(ctx, session)
		if identityErr == nil {
			userQueued, queueErr := s.hasUserQueuedMessage(ctx, identity)
			if queueErr == nil && userQueued {
				releaseAdmission()
				return
			}
		}
	}
	releaseAdmission()
	if data.TaskID == "" {
		data.TaskID = session.TaskID
	}
	s.turnFailureNotification(data.TaskID, data.SessionID, data.TurnID)(ctx)
}

// drainQueuedAfterLowDiskStorageStop is for terminal handlers that already
// hold the session cancellation guard. Call the public promptable-session
// drain after releasing that guard.
func (s *Service) drainQueuedAfterLowDiskStorageStop(ctx context.Context, taskID, sessionID string) {
	if s.repo == nil || sessionID == "" {
		return
	}
	current, err := s.repo.GetTaskSession(context.WithoutCancel(ctx), sessionID)
	if err != nil || current == nil {
		return
	}
	s.drainQueuedBeforeWorkflowTransition(
		withoutWorkflowEffect(context.WithoutCancel(ctx)), taskID, sessionID, current,
	)
}

func (s *Service) settleLowDiskStopWorkflowOutcome(
	ctx context.Context,
	taskID string,
	data watcher.AgentEventData,
	turnID string,
) error {
	completionCtx := withWorkflowEffect(
		context.WithoutCancel(ctx), workflowEffectForCompletion(data, turnID),
	)
	completionCtx = withSettledDeliverySessionStateGuardHeld(completionCtx)
	completionCtx = withSettledDeliverySessionStateConvergenceSkipped(completionCtx)
	effect := workflowEffectFromContext(completionCtx)
	if err := s.recordNotRequiredDeliveryWorkflowOutcome(completionCtx, taskID, effect); err != nil {
		return err
	}
	return s.reconcileAgentDeliverySettlements(completionCtx, data.SessionID)
}

func (s *Service) lowDiskStorageStopEligible(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
) bool {
	if !lowDiskStorageStopEventMatchesSession(data, session) || s.repo == nil || s.messageQueue == nil {
		return false
	}
	if !lowDiskDeliveryStopIsTerminal(data) || s.isCancelInFlight(session.ID) {
		return false
	}
	task, err := s.repo.GetTask(ctx, session.TaskID)
	return err == nil && task != nil && task.ID == session.TaskID && task.ArchivedAt == nil &&
		!task.IsFromOffice && !models.IsAutomationTaskOrigin(task.Origin)
}

func lowDiskStorageStopEventMatchesSession(data watcher.AgentEventData, session *models.TaskSession) bool {
	if _, lowDisk := lowDiskStorageForEvent(data); !lowDisk || session == nil || session.ID == "" ||
		data.SessionID != session.ID || session.TaskID == "" || session.IsPassthrough {
		return false
	}
	return data.TaskID == "" || data.TaskID == session.TaskID
}

func lowDiskDeliveryStopIsTerminal(data watcher.AgentEventData) bool {
	if data.DynamicRouteAttempt || data.UserInitiated || data.OwnerKind == string(agentruntime.ExecutionOwnerRun) ||
		data.AgentExecutionID == "" || data.DeliverySubmissionID == "" || data.DeliveryStreamID == "" {
		return false
	}
	if data.DeliveryIncarnationID == "" || data.DeliveryHarnessGeneration == 0 || data.DeliverySequence == 0 {
		return false
	}
	return data.DeliveryOutcome == string(models.DeliverySubmissionCancelled) ||
		data.DeliveryOutcome == string(models.DeliverySubmissionFailed)
}

func (s *Service) persistLowDiskResumeStop(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
) (bool, error) {
	storage, lowDisk := lowDiskStorageForEvent(data)
	if !lowDisk {
		return false, errors.New("low-disk terminal is no longer eligible for automatic continuation")
	}
	task, identity, err := s.lowDiskResumeStopContext(ctx, data, session)
	if err != nil {
		return false, err
	}
	userQueued, err := s.hasUserQueuedMessage(ctx, identity)
	if err != nil {
		return false, fmt.Errorf("inspect session queue before low-disk continuation: %w", err)
	}
	if userQueued {
		return false, nil
	}
	if err := s.verifySettledLowDiskSubmission(ctx, data, session.ID); err != nil {
		return false, fmt.Errorf("load settled low-disk terminal submission: %w", err)
	}
	return s.storeLowDiskResumeRecord(ctx, data, task, storage)
}

func (s *Service) lowDiskResumeStopContext(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
) (*models.Task, messagequeue.QueueSessionIdentity, error) {
	if !s.lowDiskStorageStopEligible(ctx, data, session) {
		if session != nil && s.isCancelInFlight(session.ID) {
			return nil, messagequeue.QueueSessionIdentity{}, errLowDiskResumeSuperseded
		}
		return nil, messagequeue.QueueSessionIdentity{}, errors.New("low-disk terminal is no longer eligible for automatic continuation")
	}
	task, err := s.repo.GetTask(ctx, session.TaskID)
	if err != nil || task == nil || task.ArchivedAt != nil || task.IsFromOffice ||
		models.IsAutomationTaskOrigin(task.Origin) || task.ID != session.TaskID {
		return nil, messagequeue.QueueSessionIdentity{}, errors.New("task is unavailable for low-disk continuation")
	}
	identity, err := s.resolveQueueIdentityForSession(ctx, session)
	if err != nil || identity.TaskID != task.ID {
		if err == nil {
			err = errors.New("queue identity does not match the low-disk task")
		}
		return nil, messagequeue.QueueSessionIdentity{}, fmt.Errorf("resolve low-disk continuation queue identity: %w", err)
	}
	return task, identity, nil
}

func (s *Service) hasUserQueuedMessage(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
) (bool, error) {
	status, err := s.messageQueue.Snapshot(ctx, identity)
	if err != nil {
		return false, err
	}
	for i := range status.Entries {
		if isUserQueuedEntry(status.Entries[i]) {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) verifySettledLowDiskSubmission(
	ctx context.Context,
	data watcher.AgentEventData,
	sessionID string,
) error {
	deliveries, ok := s.repo.(repository.AgentDeliveryRepository)
	if !ok {
		return errors.New("agent delivery repository is unavailable for low-disk continuation")
	}
	submission, err := deliveries.GetAgentDeliverySubmission(ctx, data.DeliverySubmissionID)
	if err != nil {
		return err
	}
	if submission == nil || submission.SessionID != sessionID || submission.FullySettledAt == nil ||
		(submission.State != models.DeliverySubmissionFailed && submission.State != models.DeliverySubmissionCancelled) {
		return errors.New("low-disk terminal submission is not fully settled")
	}
	return nil
}

func (s *Service) storeLowDiskResumeRecord(
	ctx context.Context,
	data watcher.AgentEventData,
	task *models.Task,
	storage *models.AgentErrorStorage,
) (bool, error) {
	sessionID := data.SessionID
	current, raw, exists, err := s.loadLowDiskResume(ctx, sessionID)
	if err != nil {
		return false, fmt.Errorf("load pending low-disk continuation: %w", err)
	}
	if current != nil && current.SubmissionID == data.DeliverySubmissionID {
		return current.ResumeCount >= lowDiskResumeMaxCount, nil
	}
	resumeCount := 0
	if exists && current != nil {
		resumeCount = current.ResumeCount
	}
	record := models.LowDiskResumeRecord{
		SubmissionID:   data.DeliverySubmissionID,
		ExecutionID:    data.AgentExecutionID,
		WorkflowStepID: task.WorkflowStepID,
		StorageReason:  storage.Reason,
		ResumeCount:    resumeCount,
		DispatchState:  models.LowDiskResumeWaiting,
	}
	if resumeCount >= lowDiskResumeMaxCount {
		record.ResumeCount = lowDiskResumeMaxCount
	}
	var updated bool
	if exists {
		updated, err = s.setLowDiskResumeValueIfCurrent(ctx, sessionID, raw, record)
	} else if cas, hasCAS := s.repo.(lowDiskResumeMetadataCAS); hasCAS {
		updated, err = cas.SetSessionMetadataKeyIfAbsent(
			ctx, sessionID, models.SessionMetaKeyLowDiskResume, record,
		)
	} else {
		err = errors.New("atomic session metadata update is unavailable")
	}
	if err != nil || !updated {
		if err != nil {
			s.logger.Warn("failed to record low-disk continuation",
				zap.String("session_id", sessionID),
				zap.String("submission_id", data.DeliverySubmissionID), zap.Error(err))
		} else {
			s.logger.Info("low-disk continuation record was superseded before it could be stored",
				zap.String("session_id", sessionID),
				zap.String("submission_id", data.DeliverySubmissionID))
		}
		if err == nil {
			err = errors.New("low-disk continuation record changed before it could be stored")
		}
		return false, fmt.Errorf("store low-disk continuation record: %w", err)
	}
	s.logger.Info("recorded low-disk continuation",
		zap.String("session_id", sessionID),
		zap.String("submission_id", data.DeliverySubmissionID),
		zap.String("storage_reason", storage.Reason),
		zap.Int("resume_count", record.ResumeCount))
	if record.ResumeCount >= lowDiskResumeMaxCount {
		s.recordLowDiskResumeManualRecoveryNotice(ctx, data, data.TurnID, true, false)
	}
	s.observeLowDiskResumeStorageChanged(ctx, data.SessionID)
	return record.ResumeCount >= lowDiskResumeMaxCount, nil
}

func (s *Service) recordLowDiskResumeManualRecoveryNotice(
	ctx context.Context,
	data watcher.AgentEventData,
	turnID string,
	exhausted bool,
	retainedSettlementFailed bool,
) {
	if s.messageCreator == nil || data.SessionID == "" || data.DeliverySubmissionID == "" {
		return
	}
	content := lowDiskResumeUnavailableNotice
	kind := "low_disk_resume_unavailable"
	if exhausted {
		content = lowDiskResumeLimitNotice
		kind = "low_disk_resume_limit_reached"
	} else if retainedSettlementFailed {
		content = lowDiskResumeRetainedNotice
		kind = "low_disk_resume_retained_settlement_failed"
	}
	messageID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(
		kind+":"+data.SessionID+":"+data.DeliverySubmissionID,
	)).String()
	storageReason := ""
	if storage, ok := lowDiskStorageForEvent(data); ok {
		storageReason = storage.Reason
	}
	metadata := map[string]interface{}{
		"kind":           kind,
		"submission_id":  data.DeliverySubmissionID,
		"storage_reason": storageReason,
	}
	if err := s.messageCreator.CreateSessionMessageIdempotent(
		ctx, messageID, data.TaskID, content, data.SessionID,
		string(v1.MessageTypeStatus), turnID, metadata, false,
	); err != nil {
		s.logger.Warn("failed to record manual recovery notice for low-disk terminal",
			zap.String("session_id", data.SessionID), zap.String("submission_id", data.DeliverySubmissionID),
			zap.Error(err))
	}
}

func (s *Service) clearLowDiskResumeForTaskStep(ctx context.Context, taskID, previousStepID string) {
	if taskID == "" || previousStepID == "" || s.repo == nil {
		return
	}
	sessions, err := s.repo.ListActiveTaskSessionsByTaskID(ctx, taskID)
	if err != nil {
		s.logger.Warn("failed to load sessions after workflow step change",
			zap.String("task_id", taskID), zap.Error(err))
		return
	}
	for _, session := range sessions {
		if session == nil {
			continue
		}
		if record, ok := models.LoadLowDiskResumeRecord(session.Metadata); ok && record.WorkflowStepID == previousStepID {
			s.clearLowDiskResumeAfterUserAction(ctx, session.ID)
		}
	}
}

func (s *Service) clearLowDiskResumeAfterNormalCompletion(ctx context.Context, sessionID string) {
	release := s.acquireLowDiskResumeAdmissionLock(sessionID)
	s.clearLowDiskResumeRecord(ctx, sessionID)
	release()
}
