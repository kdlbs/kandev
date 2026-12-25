package orchestrator

import (
	"context"
	"strconv"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

func waitForLowDiskResumeWindow(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (s *Service) resetLowDiskResumeWorkers() {
	s.lowDiskResumeMu.Lock()
	defer s.lowDiskResumeMu.Unlock()
	s.lowDiskResumeStopped = false
	s.lowDiskResumeTimers = make(map[string]*lowDiskResumeTimer)
}

func (s *Service) stopLowDiskResumeWorkers() {
	s.lowDiskResumeMu.Lock()
	s.lowDiskResumeStopped = true
	for sessionID, worker := range s.lowDiskResumeTimers {
		worker.cancel()
		delete(s.lowDiskResumeTimers, sessionID)
	}
	s.lowDiskResumeMu.Unlock()
	s.lowDiskResumeWorkers.Wait()
}

func (s *Service) cancelLowDiskResumeTimer(sessionID string) {
	s.lowDiskResumeMu.Lock()
	if worker := s.lowDiskResumeTimers[sessionID]; worker != nil {
		worker.cancel()
		delete(s.lowDiskResumeTimers, sessionID)
	}
	s.lowDiskResumeMu.Unlock()
}

func (s *Service) observeLowDiskResumeStorageChanged(ctx context.Context, sessionID string) {
	if sessionID == "" || s.repo == nil {
		return
	}
	record, ok := s.waitingLowDiskResumeRecord(ctx, sessionID)
	if !ok {
		s.cancelLowDiskResumeTimer(sessionID)
		return
	}
	now := time.Now().UTC()
	if _, healthy := s.lowDiskResumeStorageObservation(sessionID, now); healthy {
		lifecycleCtx := s.recoveryLifecycleContext()
		if lifecycleCtx != nil {
			s.scheduleLowDiskResume(lifecycleCtx, sessionID, record)
		}
		return
	}
	s.scheduleLowDiskResumeObservationRetry(sessionID, record, now)
}

func (s *Service) waitingLowDiskResumeRecord(ctx context.Context, sessionID string) (*models.LowDiskResumeRecord, bool) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return nil, false
	}
	record, ok := models.LoadLowDiskResumeRecord(session.Metadata)
	return record, ok && record.DispatchState == models.LowDiskResumeWaiting &&
		record.ResumeCount < lowDiskResumeMaxCount
}

func (s *Service) scheduleLowDiskResumeObservationRetry(
	sessionID string,
	record *models.LowDiskResumeRecord,
	now time.Time,
) {
	observation, observed := s.runtimeStorageObservation(sessionID)
	if !observed || (observation.State != agentruntime.RuntimeStorageStateNormal && observation.State != agentruntime.RuntimeStorageStateWarning) ||
		(pressureFreshAndBlocked(observation, now)) {
		s.cancelLowDiskResumeTimer(sessionID)
		return
	}
	lifecycleCtx := s.recoveryLifecycleContext()
	if lifecycleCtx == nil {
		return
	}
	if !lowDiskResumeCapacityObservationFresh(observation, now) ||
		!lowDiskResumePressureObservationFresh(observation, now) {
		s.scheduleLowDiskResumeAfter(lifecycleCtx, sessionID, record, lowDiskResumeObservationRetry, false)
		return
	}
	s.cancelLowDiskResumeTimer(sessionID)
}

func pressureFreshAndBlocked(observation agentruntime.RuntimeStorageObservation, now time.Time) bool {
	return lowDiskResumePressureObservationFresh(observation, now) &&
		(observation.WritePressure || observation.ProducerPaused || observation.FailureStorage != nil)
}

func (s *Service) runtimeStorageObservation(
	sessionID string,
) (agentruntime.RuntimeStorageObservation, bool) {
	if s == nil || s.agentManager == nil || sessionID == "" {
		return agentruntime.RuntimeStorageObservation{}, false
	}
	provider, ok := s.agentManager.(runtimeStorageObservationProvider)
	if !ok {
		return agentruntime.RuntimeStorageObservation{}, false
	}
	return provider.RuntimeStorageObservation(sessionID)
}

func lowDiskResumeCapacityObservationFresh(
	observation agentruntime.RuntimeStorageObservation,
	now time.Time,
) bool {
	if observation.State != agentruntime.RuntimeStorageStateNormal && observation.State != agentruntime.RuntimeStorageStateWarning {
		return false
	}
	if observation.ReceivedAt.IsZero() {
		return false
	}
	age := now.Sub(observation.ReceivedAt.UTC())
	return age >= 0 && age <= lowDiskResumeObservationTTL
}

func lowDiskResumePressureObservationFresh(
	observation agentruntime.RuntimeStorageObservation,
	now time.Time,
) bool {
	if observation.PressureReceivedAt.IsZero() {
		return false
	}
	age := now.Sub(observation.PressureReceivedAt.UTC())
	return age >= 0 && age <= lowDiskResumeObservationTTL
}

func (s *Service) startLowDiskResumeRecovery(ctx context.Context) {
	if s.repo == nil || ctx == nil {
		return
	}
	sessions, err := s.repo.ListActiveTaskSessions(ctx)
	if err != nil {
		s.logger.Warn("failed to load pending low-disk continuations at startup", zap.Error(err))
		return
	}
	for _, session := range sessions {
		if session != nil {
			s.observeLowDiskResumeStorageChanged(ctx, session.ID)
		}
	}
}

func (s *Service) lowDiskResumeStorageObservation(
	sessionID string,
	now time.Time,
) (agentruntime.RuntimeStorageObservation, bool) {
	if s == nil || s.agentManager == nil || sessionID == "" {
		return agentruntime.RuntimeStorageObservation{}, false
	}
	provider, ok := s.agentManager.(runtimeStorageObservationProvider)
	if !ok {
		return agentruntime.RuntimeStorageObservation{}, false
	}
	observation, ok := provider.RuntimeStorageObservation(sessionID)
	if !ok || (observation.State != agentruntime.RuntimeStorageStateNormal && observation.State != agentruntime.RuntimeStorageStateWarning) ||
		observation.WritePressure || observation.ProducerPaused ||
		observation.FailureStorage != nil {
		return observation, false
	}
	if !lowDiskResumeCapacityObservationFresh(observation, now) ||
		!lowDiskResumePressureObservationFresh(observation, now) {
		return observation, false
	}
	return observation, true
}

func (s *Service) scheduleLowDiskResume(
	parent context.Context,
	sessionID string,
	record *models.LowDiskResumeRecord,
) {
	delay := s.lowDiskResumeHealthyFor
	if delay <= 0 {
		delay = lowDiskResumeHealthyWindow
	}
	s.scheduleLowDiskResumeAfter(parent, sessionID, record, delay, true)
}

func (s *Service) scheduleLowDiskResumeAfter(
	parent context.Context,
	sessionID string,
	record *models.LowDiskResumeRecord,
	delay time.Duration,
	dispatch bool,
) {
	if parent == nil || record == nil || sessionID == "" {
		return
	}
	key := record.SubmissionID + ":" + string(record.DispatchState) + ":" + strconv.Itoa(record.ResumeCount)
	worker, ctx, cancel, wait, created := s.beginLowDiskResumeTimer(parent, sessionID, key, dispatch)
	if !created {
		return
	}
	logScheduled := s.logger.Info
	if !dispatch {
		logScheduled = s.logger.Debug
	}
	logScheduled("scheduled low-disk continuation",
		zap.String("session_id", sessionID),
		zap.String("submission_id", record.SubmissionID),
		zap.String("storage_reason", record.StorageReason),
		zap.Int("resume_count", record.ResumeCount+1))
	go s.runLowDiskResumeTimer(ctx, cancel, wait, worker, sessionID, record.SubmissionID, delay)
}

func (s *Service) beginLowDiskResumeTimer(
	parent context.Context,
	sessionID, key string,
	dispatch bool,
) (*lowDiskResumeTimer, context.Context, context.CancelFunc, func(context.Context, time.Duration) error, bool) {
	s.lowDiskResumeMu.Lock()
	defer s.lowDiskResumeMu.Unlock()
	if s.lowDiskResumeStopped {
		return nil, nil, nil, nil, false
	}
	if s.lowDiskResumeTimers == nil {
		s.lowDiskResumeTimers = make(map[string]*lowDiskResumeTimer)
	}
	if existing := s.lowDiskResumeTimers[sessionID]; existing != nil {
		if existing.key == key {
			return nil, nil, nil, nil, false
		}
		existing.cancel()
		delete(s.lowDiskResumeTimers, sessionID)
	}
	ctx, cancel := context.WithCancel(parent)
	worker := &lowDiskResumeTimer{key: key, cancel: cancel, dispatch: dispatch}
	s.lowDiskResumeTimers[sessionID] = worker
	s.lowDiskResumeWorkers.Add(1)
	wait := s.lowDiskResumeWait
	if wait == nil {
		wait = waitForLowDiskResumeWindow
	}
	return worker, ctx, cancel, wait, true
}

func (s *Service) runLowDiskResumeTimer(
	ctx context.Context,
	cancel context.CancelFunc,
	wait func(context.Context, time.Duration) error,
	worker *lowDiskResumeTimer,
	sessionID, submissionID string,
	delay time.Duration,
) {
	defer s.lowDiskResumeWorkers.Done()
	defer cancel()
	if err := wait(ctx, delay); err != nil || ctx.Err() != nil {
		s.finishLowDiskResumeTimer(sessionID, worker)
		return
	}
	if worker.dispatch {
		if !s.claimLowDiskResumeTimer(sessionID, worker) || ctx.Err() != nil {
			s.finishLowDiskResumeTimer(sessionID, worker)
			return
		}
		s.dispatchLowDiskResume(ctx, sessionID, submissionID)
	} else {
		s.finishLowDiskResumeTimer(sessionID, worker)
	}
	if ctx.Err() == nil {
		if lifecycleCtx := s.recoveryLifecycleContext(); lifecycleCtx != nil {
			s.observeLowDiskResumeStorageChanged(lifecycleCtx, sessionID)
		}
	}
}

func (s *Service) finishLowDiskResumeTimer(sessionID string, worker *lowDiskResumeTimer) {
	s.lowDiskResumeMu.Lock()
	if s.lowDiskResumeTimers[sessionID] == worker {
		delete(s.lowDiskResumeTimers, sessionID)
	}
	s.lowDiskResumeMu.Unlock()
}

func (s *Service) claimLowDiskResumeTimer(sessionID string, worker *lowDiskResumeTimer) bool {
	s.lowDiskResumeMu.Lock()
	defer s.lowDiskResumeMu.Unlock()
	if s.lowDiskResumeStopped || s.lowDiskResumeTimers[sessionID] != worker {
		return false
	}
	delete(s.lowDiskResumeTimers, sessionID)
	return true
}

type lowDiskResumeDispatchOutcome struct {
	identity           messagequeue.QueueSessionIdentity
	storageReason      string
	resumeCount        int
	shouldObserve      bool
	shouldDrain        bool
	continuationQueued bool
}

func (s *Service) dispatchLowDiskResume(ctx context.Context, sessionID, expectedSubmissionID string) {
	outcome := s.prepareLowDiskResumeDispatch(ctx, sessionID, expectedSubmissionID)
	if outcome == nil {
		return
	}
	lifecycleCtx := s.recoveryLifecycleContext()
	if outcome.shouldObserve {
		if lifecycleCtx != nil {
			s.observeLowDiskResumeStorageChanged(lifecycleCtx, sessionID)
		}
		return
	}
	if lifecycleCtx == nil {
		return
	}
	if outcome.continuationQueued {
		s.logger.Info("queued low-disk continuation",
			zap.String("session_id", sessionID),
			zap.String("submission_id", expectedSubmissionID),
			zap.String("storage_reason", outcome.storageReason),
			zap.Int("resume_count", outcome.resumeCount))
		s.publishQueueStatusEventForIdentity(lifecycleCtx, outcome.identity)
	}
	if outcome.shouldDrain && s.executor != nil {
		if _, err := s.drainQueuedMessageForPromptableSessionForIdentity(lifecycleCtx, outcome.identity); err != nil {
			s.logger.Warn("failed to drain low-disk continuation through the session queue",
				zap.String("session_id", sessionID), zap.Error(err))
		}
	}
}
