package orchestrator

import (
	"context"
	"errors"
	"hash/fnv"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

const (
	lowDiskResumeHealthyWindow     = 60 * time.Second
	lowDiskResumeObservationRetry  = 10 * time.Second
	lowDiskResumeObservationTTL    = 90 * time.Second
	lowDiskResumeCleanupTimeout    = 5 * time.Second
	lowDiskResumeDispatchTimeout   = 15 * time.Second
	lowDiskResumeMaxCount          = 3
	lowDiskResumePrompt            = "You were stopped because disk space ran low. Space is available again. Check the state of any command that was running, then continue."
	lowDiskResumeMetadataID        = "low_disk_resume_submission_id"
	lowDiskResumeLimitNotice       = "Automatic continuation stopped after repeated storage pressure. Free storage, then send a message to continue this session."
	lowDiskResumeUnavailableNotice = "Automatic continuation could not be scheduled after storage pressure stopped this session. Free storage, then send a message to continue."
	lowDiskResumeRetainedNotice    = "Automatic continuation could not be scheduled after storage pressure interrupted this prompt. Free storage, then stop and resume this session to continue."
)

var errLowDiskResumeSuperseded = errors.New("low-disk continuation was superseded by cancellation")

type lowDiskResumeTimer struct {
	key      string
	cancel   context.CancelFunc
	dispatch bool
}

type lowDiskResumeMetadataCAS interface {
	SetSessionMetadataKeyIfAbsent(context.Context, string, string, interface{}) (bool, error)
	SetSessionMetadataKeyIfJSONValue(context.Context, string, string, interface{}, interface{}) (bool, error)
	RemoveSessionMetadataKeyIfJSONValue(context.Context, string, string, interface{}) (bool, error)
}

func (s *Service) acquireLowDiskResumeAdmissionLock(sessionID string) func() {
	if sessionID == "" {
		return func() {}
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(sessionID))
	lock := &s.lowDiskResumeAdmissionMux[hash.Sum32()%uint32(len(s.lowDiskResumeAdmissionMux))]
	lock.Lock()
	return lock.Unlock
}

func (s *Service) prepareLowDiskResumeDispatch(
	gateCtx context.Context,
	sessionID, expectedSubmissionID string,
) *lowDiskResumeDispatchOutcome {
	if gateCtx == nil {
		return nil
	}
	releaseAdmission := s.acquireLowDiskResumeAdmissionLock(sessionID)
	defer releaseAdmission()
	dispatchCtx, cancel := context.WithTimeout(context.WithoutCancel(gateCtx), lowDiskResumeDispatchTimeout)
	defer cancel()
	if !s.lowDiskResumeDispatchGateOpen(gateCtx) {
		return nil
	}
	record, raw, exists, err := s.loadLowDiskResume(dispatchCtx, sessionID)
	if !lowDiskResumeRecordMatchesDispatch(record, exists, err, expectedSubmissionID) {
		return nil
	}
	_, _, identity, ready := s.lowDiskResumeDispatchEligible(dispatchCtx, sessionID, record)
	if !ready {
		return &lowDiskResumeDispatchOutcome{shouldObserve: true}
	}
	status, err := s.messageQueue.Snapshot(dispatchCtx, identity)
	if err != nil {
		return &lowDiskResumeDispatchOutcome{shouldObserve: true}
	}
	for i := range status.Entries {
		if isUserQueuedEntry(status.Entries[i]) {
			s.clearLowDiskResumeRecord(dispatchCtx, sessionID)
			return &lowDiskResumeDispatchOutcome{identity: identity, shouldDrain: true}
		}
	}

	sending := *record
	sending.DispatchState = models.LowDiskResumeSending
	sending.ResumeCount++
	sending.QueueMessageID = ""
	updated, err, admitted := s.setLowDiskResumeSendingAtDispatchBoundary(
		gateCtx, dispatchCtx, sessionID, raw, sending,
	)
	if !admitted {
		return nil
	}
	if lowDiskResumeDispatchCASFailed(updated, err) {
		return &lowDiskResumeDispatchOutcome{shouldObserve: true}
	}
	writeCtx, cancelWrites := context.WithTimeout(context.WithoutCancel(gateCtx), lowDiskResumeDispatchTimeout)
	defer cancelWrites()
	return s.enqueueLowDiskResumeContinuation(writeCtx, sessionID, expectedSubmissionID, identity, *record, sending)
}

func (s *Service) lowDiskResumeDispatchGateOpen(ctx context.Context) bool {
	return ctx.Err() == nil && !s.lowDiskResumeWorkerStopped()
}

func lowDiskResumeRecordMatchesDispatch(
	record *models.LowDiskResumeRecord,
	exists bool,
	err error,
	expectedSubmissionID string,
) bool {
	return err == nil && exists && record != nil && record.SubmissionID == expectedSubmissionID &&
		record.DispatchState == models.LowDiskResumeWaiting && record.ResumeCount < lowDiskResumeMaxCount
}

func lowDiskResumeDispatchCASFailed(updated bool, err error) bool {
	return err != nil || !updated
}

func (s *Service) setLowDiskResumeSendingAtDispatchBoundary(
	gateCtx, dispatchCtx context.Context,
	sessionID string,
	expected interface{},
	sending models.LowDiskResumeRecord,
) (bool, error, bool) {
	if gateCtx.Err() != nil || s.lowDiskResumeWorkerStopped() {
		return false, nil, false
	}
	updated, err := s.setLowDiskResumeIfCurrent(dispatchCtx, sessionID, expected, sending)
	return updated, err, true
}

func (s *Service) lowDiskResumeWorkerStopped() bool {
	s.lowDiskResumeMu.Lock()
	defer s.lowDiskResumeMu.Unlock()
	return s.lowDiskResumeStopped
}

func (s *Service) enqueueLowDiskResumeContinuation(
	ctx context.Context,
	sessionID, expectedSubmissionID string,
	identity messagequeue.QueueSessionIdentity,
	record, sending models.LowDiskResumeRecord,
) *lowDiskResumeDispatchOutcome {
	queued, _, accepted, err := s.messageQueue.QueueLifecycleMessageWithCoalesceKeyForSession(
		ctx, identity, lowDiskResumePrompt, "", messagequeue.QueuedByServer,
		false, nil, map[string]interface{}{
			lowDiskResumeMetadataID: expectedSubmissionID,
			"low_disk_resume_count": sending.ResumeCount,
		}, "low-disk-resume:"+expectedSubmissionID, true,
	)
	if (err == nil && !accepted) || errors.Is(err, messagequeue.ErrQueueFull) {
		_, revertErr := s.setLowDiskResumeIfCurrent(ctx, sessionID, sending, record)
		if revertErr != nil {
			s.logger.Warn("failed to restore low-disk continuation after queue refusal",
				zap.String("session_id", sessionID), zap.Error(revertErr))
		}
		s.logger.Info("low-disk continuation was refused by the session queue",
			zap.String("session_id", sessionID),
			zap.String("submission_id", expectedSubmissionID),
			zap.String("storage_reason", record.StorageReason),
			zap.Int("resume_count", record.ResumeCount), zap.Error(err))
		return &lowDiskResumeDispatchOutcome{shouldObserve: true}
	}
	if err != nil {
		// The insert may have committed before an error was observed. Sending is
		// intentionally durable so a restart cannot repeat an uncertain write.
		return nil
	}
	if queued != nil {
		sending.QueueMessageID = queued.ID
		if !s.persistLowDiskResumeQueueIdentity(ctx, sessionID, record, sending, queued) {
			return nil
		}
	}
	return &lowDiskResumeDispatchOutcome{
		identity: identity, storageReason: record.StorageReason,
		resumeCount: sending.ResumeCount, shouldDrain: true, continuationQueued: true,
	}
}

func (s *Service) persistLowDiskResumeQueueIdentity(
	ctx context.Context,
	sessionID string,
	record, sending models.LowDiskResumeRecord,
	queued *messagequeue.QueuedMessage,
) bool {
	updated, err := s.setLowDiskResumeIfCurrent(
		ctx, sessionID, recordForCAS(record, sending.ResumeCount), sending,
	)
	if err == nil && updated {
		return true
	}
	if err != nil {
		s.logger.Warn("failed to store low-disk continuation queue identity",
			zap.String("session_id", sessionID), zap.Error(err))
	} else {
		s.logger.Info("low-disk continuation changed before queue identity was stored",
			zap.String("session_id", sessionID))
	}
	if queued != nil && queued.ID != "" {
		if _, removeErr := s.messageQueue.RemoveEntryWithEntry(ctx, sessionID, queued.ID); removeErr != nil &&
			!errors.Is(removeErr, messagequeue.ErrEntryNotFound) {
			s.logger.Warn("failed to remove continuation after queue identity persistence failed",
				zap.String("session_id", sessionID), zap.String("queue_message_id", queued.ID), zap.Error(removeErr))
		}
	}
	return false
}

func recordForCAS(record models.LowDiskResumeRecord, count int) models.LowDiskResumeRecord {
	record.DispatchState = models.LowDiskResumeSending
	record.ResumeCount = count
	record.QueueMessageID = ""
	return record
}

func (s *Service) lowDiskResumeDispatchEligible(
	ctx context.Context,
	sessionID string,
	record *models.LowDiskResumeRecord,
) (*models.TaskSession, *models.Task, messagequeue.QueueSessionIdentity, bool) {
	if s.repo == nil || s.agentManager == nil || s.messageQueue == nil || record == nil {
		return nil, nil, messagequeue.QueueSessionIdentity{}, false
	}
	session, task, ready := s.loadLowDiskResumeDispatchTask(ctx, sessionID, record)
	if !ready || !s.lowDiskResumeHasNoDispatchPrecedence(ctx, sessionID) ||
		!s.lowDiskResumeExecutionReady(ctx, sessionID) {
		return nil, nil, messagequeue.QueueSessionIdentity{}, false
	}
	identity, err := s.resolveQueueIdentityForSession(ctx, session)
	if err != nil || identity.TaskID != task.ID {
		return nil, nil, messagequeue.QueueSessionIdentity{}, false
	}
	return session, task, identity, true
}

func (s *Service) loadLowDiskResumeDispatchTask(
	ctx context.Context,
	sessionID string,
	record *models.LowDiskResumeRecord,
) (*models.TaskSession, *models.Task, bool) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.TaskID == "" || session.IsPassthrough ||
		session.State != models.TaskSessionStateWaitingForInput {
		return nil, nil, false
	}
	if s.isSessionResetInProgress(sessionID) {
		return nil, nil, false
	}
	task, err := s.repo.GetTask(ctx, session.TaskID)
	if err != nil || task == nil {
		return nil, nil, false
	}
	if task.ArchivedAt != nil || task.IsFromOffice || models.IsAutomationTaskOrigin(task.Origin) ||
		task.WorkflowStepID != record.WorkflowStepID {
		s.clearLowDiskResumeRecord(ctx, sessionID)
		return nil, nil, false
	}
	return session, task, true
}

func (s *Service) lowDiskResumeHasNoDispatchPrecedence(ctx context.Context, sessionID string) bool {
	if s.isCancelInFlight(sessionID) {
		return false
	}
	pendingClarification, err := s.repo.FindActiveClarificationMessagesBySessionID(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to check low-disk continuation clarification precedence",
			zap.String("session_id", sessionID), zap.Error(err))
		return false
	}
	if len(pendingClarification) > 0 {
		s.clearLowDiskResumeRecord(ctx, sessionID)
		return false
	}
	if s.executor != nil {
		permissions, permissionErr := s.executor.ListPendingPermissions(ctx, sessionID)
		if errors.Is(permissionErr, executor.ErrExecutionNotFound) {
			permissionErr = nil
		}
		if permissionErr != nil {
			s.logger.Warn("failed to check low-disk continuation permission precedence",
				zap.String("session_id", sessionID), zap.Error(permissionErr))
			return false
		}
		if len(permissions) > 0 {
			s.clearLowDiskResumeRecord(ctx, sessionID)
			return false
		}
	}
	activeTurnID, err := s.peekActiveTurnID(ctx, sessionID)
	if err != nil {
		return false
	}
	if activeTurnID != "" {
		s.clearLowDiskResumeRecord(ctx, sessionID)
		return false
	}
	block, err := s.GetOpenSessionRecoveryBlock(ctx, sessionID)
	if err != nil {
		return false
	}
	if block != nil {
		s.clearLowDiskResumeRecord(ctx, sessionID)
		return false
	}
	return true
}

func (s *Service) lowDiskResumeExecutionReady(ctx context.Context, sessionID string) bool {
	executionID, err := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
	if err != nil || executionID == "" {
		return false
	}
	s.recoverAgentPromptStreamIfNeeded(ctx, sessionID)
	if !s.agentManager.IsAgentReadyForPrompt(ctx, sessionID) {
		return false
	}
	observation, healthy := s.lowDiskResumeStorageObservation(sessionID, time.Now().UTC())
	return healthy && observation.ExecutionID == executionID
}

func isUserQueuedEntry(entry messagequeue.QueuedMessage) bool {
	return !messagequeue.IsReservedQueuedBy(entry.QueuedBy)
}

func (s *Service) loadLowDiskResume(
	ctx context.Context,
	sessionID string,
) (*models.LowDiskResumeRecord, interface{}, bool, error) {
	if s.repo == nil {
		return nil, nil, false, errors.New("low-disk resume repository is unavailable")
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, nil, false, err
	}
	if session == nil || session.Metadata == nil {
		return nil, nil, false, nil
	}
	raw, exists := session.Metadata[models.SessionMetaKeyLowDiskResume]
	if !exists || raw == nil {
		return nil, raw, false, nil
	}
	record, valid := models.LoadLowDiskResumeRecord(session.Metadata)
	if !valid {
		return nil, raw, false, errors.New("low-disk resume record is malformed")
	}
	return record, raw, true, nil
}

func (s *Service) setLowDiskResumeIfCurrent(
	ctx context.Context,
	sessionID string,
	expected interface{}, record models.LowDiskResumeRecord,
) (bool, error) {
	return s.setLowDiskResumeValueIfCurrent(ctx, sessionID, expected, record)
}

func (s *Service) setLowDiskResumeValueIfCurrent(
	ctx context.Context,
	sessionID string,
	expected, value interface{},
) (bool, error) {
	cas, ok := s.repo.(lowDiskResumeMetadataCAS)
	if !ok {
		return false, errors.New("atomic session metadata update is unavailable")
	}
	return cas.SetSessionMetadataKeyIfJSONValue(
		ctx, sessionID, models.SessionMetaKeyLowDiskResume, expected, value,
	)
}

func (s *Service) persistLowDiskResumeQueueIdentityAfterRequeue(
	ctx context.Context,
	original, requeued *messagequeue.QueuedMessage,
) bool {
	if original == nil || requeued == nil {
		return false
	}
	submissionID, count, lowDiskContinuation, validIdentity := lowDiskResumeQueueIdentity(original)
	if !lowDiskContinuation {
		return true
	}
	if !validIdentity || requeued.ID == "" {
		s.removeRequeuedLowDiskResumeEntry(ctx, requeued)
		return false
	}
	return s.updateLowDiskResumeQueueIdentityAfterRequeue(ctx, original, requeued, submissionID, count)
}

func lowDiskResumeQueueIdentity(message *messagequeue.QueuedMessage) (string, int, bool, bool) {
	if message == nil || message.Metadata == nil {
		return "", 0, false, false
	}
	rawSubmissionID, present := message.Metadata[lowDiskResumeMetadataID]
	if !present {
		return "", 0, false, false
	}
	submissionID, submissionOK := rawSubmissionID.(string)
	count, countOK := lowDiskResumeQueueCount(message.Metadata["low_disk_resume_count"])
	return submissionID, count, true, submissionOK && countOK && submissionID != ""
}

func (s *Service) updateLowDiskResumeQueueIdentityAfterRequeue(
	ctx context.Context,
	original, requeued *messagequeue.QueuedMessage,
	submissionID string,
	count int,
) bool {
	record, raw, exists, err := s.loadLowDiskResume(ctx, original.SessionID)
	if !lowDiskResumeRecordMatchesRequeuedEntry(record, exists, err, submissionID, count) {
		s.removeRequeuedLowDiskResumeEntry(ctx, requeued)
		return false
	}
	if record.QueueMessageID == requeued.ID {
		return true
	}
	updatedRecord := *record
	updatedRecord.QueueMessageID = requeued.ID
	updated, err := s.setLowDiskResumeIfCurrent(ctx, original.SessionID, raw, updatedRecord)
	if err == nil && updated {
		return true
	}
	if err != nil {
		s.logger.Warn("failed to update low-disk continuation identity after lifecycle requeue",
			zap.String("session_id", original.SessionID), zap.String("queue_id", requeued.ID), zap.Error(err))
	}
	s.removeRequeuedLowDiskResumeEntry(ctx, requeued)
	return false
}

func lowDiskResumeRecordMatchesRequeuedEntry(
	record *models.LowDiskResumeRecord,
	exists bool,
	err error,
	submissionID string,
	count int,
) bool {
	return err == nil && exists && record != nil && record.SubmissionID == submissionID &&
		record.DispatchState == models.LowDiskResumeSending && record.ResumeCount == count
}

func (s *Service) removeRequeuedLowDiskResumeEntry(ctx context.Context, message *messagequeue.QueuedMessage) {
	if s.messageQueue == nil || message == nil || message.ID == "" {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lowDiskResumeCleanupTimeout)
	defer cancel()
	if _, err := s.messageQueue.RemoveEntryWithEntry(cleanupCtx, message.SessionID, message.ID); err != nil &&
		!errors.Is(err, messagequeue.ErrEntryNotFound) {
		s.logger.Warn("failed to remove unauthorized requeued low-disk continuation",
			zap.String("session_id", message.SessionID), zap.String("queue_id", message.ID), zap.Error(err))
	}
}

func (s *Service) clearLowDiskResumeRecord(ctx context.Context, sessionID string) {
	if sessionID == "" {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lowDiskResumeCleanupTimeout)
	defer cancel()
	ctx = cleanupCtx
	s.cancelLowDiskResumeTimer(sessionID)
	record, _, exists, err := s.loadLowDiskResume(ctx, sessionID)
	if err != nil || !exists {
		return
	}
	cas, ok := s.repo.(lowDiskResumeMetadataCAS)
	if !ok {
		return
	}
	removed, err := cas.RemoveSessionMetadataKeyIfJSONValue(
		ctx, sessionID, models.SessionMetaKeyLowDiskResume, record,
	)
	if err != nil {
		s.logger.Warn("failed to clear low-disk continuation",
			zap.String("session_id", sessionID), zap.Error(err))
		return
	}
	if !removed {
		s.logger.Info("low-disk continuation changed before it could be cleared",
			zap.String("session_id", sessionID))
		return
	}
	if record != nil && record.QueueMessageID != "" && s.messageQueue != nil {
		if _, removeErr := s.messageQueue.RemoveEntryWithEntry(ctx, sessionID, record.QueueMessageID); removeErr != nil &&
			!errors.Is(removeErr, messagequeue.ErrEntryNotFound) {
			s.logger.Warn("failed to remove superseded low-disk continuation from the session queue",
				zap.String("session_id", sessionID), zap.Error(removeErr))
		}
	}
}

func (s *Service) clearLowDiskResumeAfterUserAction(ctx context.Context, sessionID string) {
	release := s.acquireLowDiskResumeAdmissionLock(sessionID)
	s.clearLowDiskResumeRecord(ctx, sessionID)
	release()
}

// WithUserQueueAdmission linearizes accepted user queue entries with any
// pending low-disk continuation. The record is cleared while the queue entry
// is known to be admitted and before a recovery timer can dispatch. An accepted
// entry also ends the wakeup hold that existed when the admission started.
func (s *Service) WithUserQueueAdmission(
	ctx context.Context,
	sessionID string,
	admit func() (bool, error),
) error {
	if admit == nil {
		return errors.New("user queue admission callback is unavailable")
	}
	resume := UserQueueResume{WakeupHoldRevision: s.observedWakeupHoldRevision(ctx, sessionID)}
	accepted, err := s.admitUserQueueEntry(ctx, sessionID, admit)
	if err != nil {
		return err
	}
	if accepted {
		s.FinishUserQueueAdmission(ctx, sessionID, resume)
	}
	return nil
}

func (s *Service) admitUserQueueEntry(
	ctx context.Context,
	sessionID string,
	admit func() (bool, error),
) (bool, error) {
	release := s.acquireLowDiskResumeAdmissionLock(sessionID)
	defer release()
	accepted, err := admit()
	if err == nil && accepted {
		s.clearLowDiskResumeRecord(ctx, sessionID)
	}
	return accepted, err
}

func (s *Service) lowDiskResumeQueueEntryCurrent(
	ctx context.Context,
	message *messagequeue.QueuedMessage,
) (bool, error) {
	if message == nil || message.Metadata == nil || message.ID == "" {
		return false, nil
	}
	submissionID, ok := message.Metadata[lowDiskResumeMetadataID].(string)
	if !ok || submissionID == "" {
		return false, nil
	}
	count, ok := lowDiskResumeQueueCount(message.Metadata["low_disk_resume_count"])
	if !ok {
		return false, nil
	}
	record, _, exists, err := s.loadLowDiskResume(ctx, message.SessionID)
	if err != nil || !exists || record == nil {
		return false, err
	}
	return record.SubmissionID == submissionID && record.DispatchState == models.LowDiskResumeSending &&
		record.ResumeCount == count, nil
}

func (s *Service) validateLowDiskResumeQueueEntry(
	ctx context.Context,
	message *messagequeue.QueuedMessage,
) (bool, error) {
	if message == nil || message.Metadata == nil {
		return false, nil
	}
	if _, lowDiskContinuation := message.Metadata[lowDiskResumeMetadataID]; !lowDiskContinuation {
		return false, nil
	}
	current, err := s.lowDiskResumeQueueEntryCurrent(ctx, message)
	if err != nil {
		return true, err
	}
	if !current {
		return true, errLowDiskResumeSuperseded
	}
	return true, nil
}

func (s *Service) lowDiskResumeClaimAdmission(
	ctx context.Context,
	sessionID string,
	message *messagequeue.QueuedMessage,
	lowDiskContinuation bool,
	previousBeforeDispatch func() error,
) func() error {
	if !lowDiskContinuation {
		return previousBeforeDispatch
	}
	return func() error {
		releaseAdmission := s.acquireLowDiskResumeAdmissionLock(sessionID)
		current, err := s.lowDiskResumeQueueEntryCurrent(ctx, message)
		releaseAdmission()
		if err != nil {
			return err
		}
		if !current {
			return errLowDiskResumeSuperseded
		}
		if previousBeforeDispatch != nil {
			return previousBeforeDispatch()
		}
		return nil
	}
}

func lowDiskResumeQueueCount(value interface{}) (int, bool) {
	switch count := value.(type) {
	case int:
		return count, true
	case int64:
		return int(count), int64(int(count)) == count
	case float64:
		return int(count), float64(int(count)) == count
	default:
		return 0, false
	}
}
