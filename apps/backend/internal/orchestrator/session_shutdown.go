package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

var (
	// ErrSessionOperationBusy rejects duplicate or conflicting lifecycle
	// requests without starting a second cleanup owner.
	ErrSessionOperationBusy = errors.New("session operation is busy")
	// ErrSessionShutdownUnconfirmed reports that shutdown could not be proven
	// complete and the session must remain available for a fresh retry.
	ErrSessionShutdownUnconfirmed = errors.New("session shutdown unconfirmed")
	// ErrSessionTargetChanged reports that the captured queue/execution
	// identity no longer belongs to the current session row.
	ErrSessionTargetChanged = errors.New("session target changed")
)

// SessionShutdownIdentity is the wire-compatible target identity expected by
// interactive stop and delete requests.
type SessionShutdownIdentity = executor.SessionShutdownIdentity

const sessionShutdownWaitBound = 15 * time.Second

// sessionShutdownOperationBudget bounds server-side preparation and waiting
// even when the WebSocket hub context has no deadline.
var sessionShutdownOperationBudget = sessionShutdownWaitBound

type sessionAdmissionState struct {
	deleting      bool
	deletionToken uint64
	launchRefs    int
	stopRefs      int
	// drained is closed when a claimed deletion has no launch or stop left.
	drained chan struct{}
}

func (state *sessionAdmissionState) signalDrainedLocked() {
	if state.drained != nil && state.launchRefs == 0 && state.stopRefs == 0 {
		close(state.drained)
		state.drained = nil
	}
}

type sessionAdmissionRegistry struct {
	mu        sync.Mutex
	states    map[string]*sessionAdmissionState
	nextToken uint64
}

type sessionLaunchAdmissionLease struct {
	service   *Service
	sessionID string
}

func (r *sessionAdmissionRegistry) stateLocked(sessionID string) *sessionAdmissionState {
	if r.states == nil {
		r.states = make(map[string]*sessionAdmissionState)
	}
	state, ok := r.states[sessionID]
	if !ok {
		state = &sessionAdmissionState{}
		r.states[sessionID] = state
	}
	return state
}

func (r *sessionAdmissionRegistry) cleanupLocked(sessionID string, state *sessionAdmissionState) {
	if state.deleting || state.launchRefs > 0 || state.stopRefs > 0 {
		return
	}
	if current, ok := r.states[sessionID]; ok && current == state {
		delete(r.states, sessionID)
	}
}

func (r *sessionAdmissionRegistry) beginStop(sessionID string) (func(), error) {
	if sessionID == "" {
		return func() {}, nil
	}
	r.mu.Lock()
	state := r.stateLocked(sessionID)
	if state.deleting {
		r.mu.Unlock()
		return nil, fmt.Errorf("%w: session %s is being deleted", ErrSessionOperationBusy, sessionID)
	}
	if state.stopRefs > 0 {
		r.mu.Unlock()
		return nil, fmt.Errorf("%w: session %s stop is already in progress", ErrSessionOperationBusy, sessionID)
	}
	release := r.retainStopLocked(sessionID, state)
	r.mu.Unlock()
	return release, nil
}

// retainDeletionStop keeps a detached stop visible to later operations after
// the deletion that started it gives up waiting.
func (r *sessionAdmissionRegistry) retainDeletionStop(sessionID string) func() {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.retainStopLocked(sessionID, r.stateLocked(sessionID))
}

func (r *sessionAdmissionRegistry) retainStopLocked(sessionID string, state *sessionAdmissionState) func() {
	state.stopRefs++
	var once sync.Once
	return func() {
		once.Do(func() {
			r.mu.Lock()
			state.stopRefs--
			state.signalDrainedLocked()
			r.cleanupLocked(sessionID, state)
			r.mu.Unlock()
		})
	}
}

// deletionDrain returns a channel closed once no launch or stop is admitted,
// and whether a launch is still active.
func (r *sessionAdmissionRegistry) deletionDrain(sessionID string) (<-chan struct{}, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.states[sessionID]
	if !ok || (state.launchRefs == 0 && state.stopRefs == 0) {
		drained := make(chan struct{})
		close(drained)
		return drained, false
	}
	if state.drained == nil {
		state.drained = make(chan struct{})
	}
	return state.drained, state.launchRefs > 0 && state.stopRefs == 0
}

func (r *sessionAdmissionRegistry) addLaunch(sessionID string) (func(), error) {
	if sessionID == "" {
		return func() {}, nil
	}
	r.mu.Lock()
	state := r.stateLocked(sessionID)
	if state.deleting {
		r.mu.Unlock()
		return nil, fmt.Errorf("%w: session %s is being deleted", ErrSessionOperationBusy, sessionID)
	}
	state.launchRefs++
	r.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			r.mu.Lock()
			state.launchRefs--
			state.signalDrainedLocked()
			r.cleanupLocked(sessionID, state)
			r.mu.Unlock()
		})
	}, nil
}

// claimDeletion refuses new launches at once. Launches and stops admitted
// earlier keep running until the owner drains them.
func (r *sessionAdmissionRegistry) claimDeletion(sessionID string) (func(), uint64, error) {
	if sessionID == "" {
		return func() {}, 0, nil
	}
	r.mu.Lock()
	state := r.stateLocked(sessionID)
	if state.deleting {
		r.mu.Unlock()
		return nil, 0, fmt.Errorf("%w: session %s deletion is already in progress", ErrSessionOperationBusy, sessionID)
	}
	r.nextToken++
	token := r.nextToken
	state.deleting = true
	state.deletionToken = token
	r.mu.Unlock()
	var once sync.Once
	release := func() {
		once.Do(func() {
			r.mu.Lock()
			if current, ok := r.states[sessionID]; ok && current == state && current.deletionToken == token {
				current.deleting = false
				current.deletionToken = 0
				r.cleanupLocked(sessionID, current)
			}
			r.mu.Unlock()
		})
	}
	return release, token, nil
}

func (r *sessionAdmissionRegistry) deletionOwned(sessionID string, token uint64) bool {
	if sessionID == "" {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.states[sessionID]
	return ok && state.deleting && state.deletionToken == token
}

func (r *sessionAdmissionRegistry) isDeleting(sessionID string) bool {
	if sessionID == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.states[sessionID]
	return ok && state.deleting
}

func (r *sessionAdmissionRegistry) isShutdownPending(sessionID string) bool {
	if sessionID == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.states[sessionID]
	return ok && (state.deleting || state.stopRefs > 0)
}

func (r *sessionAdmissionRegistry) hasActiveLaunch(sessionID string) bool {
	if sessionID == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.states[sessionID]
	return ok && state.launchRefs > 0
}

func (s *Service) checkSessionNotDeleting(sessionID string) error {
	if s.sessionAdmissions.isDeleting(sessionID) {
		return fmt.Errorf("%w: session %s is being deleted", ErrSessionOperationBusy, sessionID)
	}
	return nil
}

func (s *Service) acquireSessionLaunchAdmission(
	ctx context.Context,
	sessionID string,
) (context.Context, func(), error) {
	if sessionID == "" {
		return ctx, func() {}, nil
	}
	if ctx != nil {
		if lease, ok := ctx.Value(executor.LaunchAdmissionLeaseKey{}).(*sessionLaunchAdmissionLease); ok &&
			lease != nil && lease.sessionID == sessionID {
			return ctx, func() {}, nil
		}
	}
	release, err := s.sessionAdmissions.addLaunch(sessionID)
	if err != nil {
		return ctx, nil, err
	}
	lease := &sessionLaunchAdmissionLease{service: s, sessionID: sessionID}
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, executor.LaunchAdmissionLeaseKey{}, lease), release, nil
}

// Retain extends an admitted launch through an asynchronous startup worker.
// The boolean is false when deletion owns the session and the worker must not
// start an agent.
func (l *sessionLaunchAdmissionLease) Retain() (func(), bool) {
	if l == nil || l.service == nil || l.sessionID == "" {
		return func() {}, true
	}
	release, err := l.service.sessionAdmissions.addLaunch(l.sessionID)
	if err != nil {
		return func() {}, false
	}
	return release, true
}

func sessionQueueIncarnation(session *models.TaskSession) string {
	if session == nil {
		return ""
	}
	if session.QueueIncarnationID != "" {
		return session.QueueIncarnationID
	}
	return session.ID
}

func isConfirmedExecutionAbsence(err error) bool {
	if err == nil {
		return false
	}
	return agentruntime.IsNotFound(err) && !errors.Is(err, agentruntime.ErrExecutionAbsenceUnconfirmed)
}

func (s *Service) sessionShutdownConfirmed(
	ctx context.Context,
	sessionID string,
	running *models.ExecutorRunning,
	runningErr error,
) bool {
	if s.sessionAdmissions.isShutdownPending(sessionID) ||
		s.sessionAdmissions.hasActiveLaunch(sessionID) {
		return false
	}
	if runningErr != nil && !errors.Is(runningErr, models.ErrExecutorRunningNotFound) {
		return false
	}
	if runningErr == nil && running != nil && !executorRowHasEnded(running.Status) {
		return false
	}
	if s.agentManager == nil {
		return true
	}
	executionID, lookupErr := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
	if lookupErr != nil {
		return errors.Is(lookupErr, agentruntime.ErrNoExecutionForSession) ||
			executor.IsNoExecutionForSessionError(lookupErr)
	}
	return strings.TrimSpace(executionID) == ""
}

func (s *Service) logSessionShutdownFailure(
	action, sessionID, executionID string,
	startedAt time.Time,
	lastObservation string,
	err error,
) {
	fields := []zap.Field{
		zap.String("action", action),
		zap.String("session_id", sessionID),
		zap.String("agent_execution_id", executionID),
		zap.Duration("elapsed", time.Since(startedAt)),
		zap.String("last_observation", lastObservation),
		zap.Error(err),
	}
	s.logger.Warn("session shutdown failed", fields...)
}

func (s *Service) validateExpectedStopIdentity(
	ctx context.Context,
	sessionID string,
	expected *SessionShutdownIdentity,
) error {
	if expected == nil {
		return nil
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, models.ErrTaskSessionNotFound) {
			return err
		}
		return fmt.Errorf("%w: verify session identity: %w", ErrSessionShutdownUnconfirmed, err)
	}
	if err := executor.ValidateSessionShutdownIdentity(session, expected); err != nil {
		return fmt.Errorf("%w: %s", ErrSessionTargetChanged, sessionID)
	}
	return nil
}

// StopSessionAndWait is the interactive stop path. It shares StopSession's
// authorization, retry-reset, LSP cleanup and execution-less settlement, but
// waits for the single scheduled StopAgentWithReason while keeping cleanup
// detached and completion non-blocking.
func (s *Service) StopSessionAndWait(ctx context.Context, sessionID string, reason string, force bool) error {
	return s.StopSessionAndWaitWithIdentity(ctx, sessionID, reason, force, nil)
}

// StopSessionAndWaitWithIdentity additionally rejects a request whose captured
// queue incarnation or execution identity no longer matches the target after
// the stop admission claim is held.
func (s *Service) StopSessionAndWaitWithIdentity(
	ctx context.Context,
	sessionID string,
	reason string,
	force bool,
	expected *SessionShutdownIdentity,
) error {
	if err := s.authorizeSession(ctx, sessionID); err != nil {
		return err
	}
	releaseStop, err := s.sessionAdmissions.beginStop(sessionID)
	if err != nil {
		return err
	}
	stopReleased := false
	defer func() {
		if !stopReleased {
			releaseStop()
		}
	}()
	operationCtx, cancel := context.WithTimeout(ctx, sessionShutdownOperationBudget)
	defer cancel()
	if err := s.validateExpectedStopIdentity(operationCtx, sessionID, expected); err != nil {
		return err
	}
	s.cancelStartupRound(sessionID, "")
	s.logger.Info("stopping session execution",
		zap.String("session_id", sessionID),
		zap.String("reason", reason),
		zap.Bool("force", force))
	startedAt := time.Now()
	plan, err := s.executor.PrepareSessionStopWithIdentity(
		operationCtx, sessionID, reason, force, expected,
	)
	if err != nil {
		handled := s.handleStopPreparationFailure(operationCtx, sessionID, startedAt, err)
		if handled == nil && errors.Is(err, agentruntime.ErrNoExecutionForSession) {
			s.applySessionStopSideEffects(operationCtx, sessionID)
		}
		return handled
	}
	s.applySessionStopSideEffects(operationCtx, sessionID)
	stopReleased = true
	return s.waitForSessionStopCompletion(operationCtx, sessionID, plan, startedAt, releaseStop)
}

func (s *Service) applySessionStopSideEffects(ctx context.Context, sessionID string) {
	s.resetTransientRetryWithContext(ctx, sessionID, true)
	if s.lspLeases != nil {
		s.lspLeases.StopLSPLeasesForSession(sessionID)
	}
}

func (s *Service) handleStopPreparationFailure(
	ctx context.Context,
	sessionID string,
	startedAt time.Time,
	err error,
) error {
	switch {
	case errors.Is(err, executor.ErrSessionShutdownIdentityChanged):
		return fmt.Errorf("%w: %s", ErrSessionTargetChanged, sessionID)
	case errors.Is(err, agentruntime.ErrNoExecutionForSession):
		return s.handleExecutionLessStopFailure(ctx, sessionID, startedAt, err)
	case errors.Is(err, executor.ErrSessionStopBusy):
		return fmt.Errorf("%w: %s", ErrSessionOperationBusy, sessionID)
	case errors.Is(err, models.ErrTaskSessionNotFound),
		errors.Is(err, ErrSessionOperationBusy),
		errors.Is(err, ErrSessionShutdownUnconfirmed):
		return err
	default:
		s.logSessionShutdownFailure("session.stop", sessionID, "", startedAt, "stop_preparation_failed", err)
		return fmt.Errorf("%w: %w", ErrSessionShutdownUnconfirmed, err)
	}
}

func (s *Service) handleExecutionLessStopFailure(
	ctx context.Context,
	sessionID string,
	startedAt time.Time,
	err error,
) error {
	settled, settleErr := s.settleExecutionLessSessionStop(ctx, sessionID)
	if settleErr != nil {
		return fmt.Errorf("%w: %w", ErrSessionShutdownUnconfirmed, settleErr)
	}
	if settled {
		s.clearDynamicUnclassifiedStreakForStop(ctx, sessionID)
		s.settleOpenBackgroundWork(ctx, sessionID)
		return nil
	}
	s.logSessionShutdownFailure("session.stop", sessionID, "", startedAt,
		"no_settleable_execution", err)
	return fmt.Errorf("%w: %w", ErrSessionShutdownUnconfirmed, err)
}

func (s *Service) waitForSessionStopCompletion(
	ctx context.Context,
	sessionID string,
	plan *executor.SessionStopPlan,
	startedAt time.Time,
	releaseStop func(),
) error {
	done := make(chan error, 1)
	go func() {
		defer releaseStop()
		stopCtx := context.WithoutCancel(ctx)
		stopErr := plan.Run(stopCtx)
		if stopErr == nil || isConfirmedExecutionAbsence(stopErr) {
			if verifyErr := s.verifyPersistedExecutionAbsentForSettlement(stopCtx, sessionID); verifyErr != nil {
				stopErr = fmt.Errorf("%w: %w", ErrSessionShutdownUnconfirmed, verifyErr)
			} else {
				s.settleConfirmedSessionStop(stopCtx, plan, sessionID, stopErr)
			}
		}
		releaseStop()
		done <- stopErr
	}()
	waitBound := sessionShutdownWaitBound
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining > 0 && remaining < waitBound {
			waitBound = remaining
		}
	}
	timer := time.NewTimer(waitBound)
	defer timer.Stop()
	select {
	case stopErr := <-done:
		if stopErr == nil || isConfirmedExecutionAbsence(stopErr) {
			return nil
		}
		s.logSessionShutdownFailure("session.stop", sessionID, plan.ExecutionID, startedAt,
			"stop_completion_failed", stopErr)
		return fmt.Errorf("%w: %w", ErrSessionShutdownUnconfirmed, stopErr)
	case <-ctx.Done():
		s.logSessionShutdownFailure("session.stop", sessionID, plan.ExecutionID, startedAt,
			"client_waiter_disconnected", ctx.Err())
		return fmt.Errorf("%w: %w", ErrSessionShutdownUnconfirmed, ctx.Err())
	case <-timer.C:
		err := context.DeadlineExceeded
		s.logSessionShutdownFailure("session.stop", sessionID, plan.ExecutionID, startedAt,
			"shutdown_wait_expired", err)
		return fmt.Errorf("%w: %w", ErrSessionShutdownUnconfirmed, err)
	}
}

func (s *Service) settleConfirmedSessionStop(
	ctx context.Context,
	plan *executor.SessionStopPlan,
	sessionID string,
	stopErr error,
) {
	if plan == nil || (stopErr != nil && !isConfirmedExecutionAbsence(stopErr)) {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || sessionQueueIncarnation(session) != plan.SessionIncarnationID {
		return
	}
	if liveID, liveErr := s.agentManager.GetExecutionIDForSession(ctx, sessionID); liveErr == nil &&
		liveID != "" && liveID != plan.ExecutionID {
		return
	}
	s.clearDynamicUnclassifiedStreakForStop(ctx, sessionID)
	s.settleBackgroundWorkAfterTeardown(ctx, sessionID, plan.ExecutionID)
}

func (s *Service) verifySessionDeletionOwnership(
	ctx context.Context,
	session *models.TaskSession,
	token uint64,
) error {
	if session == nil {
		return fmt.Errorf("%w: session is missing before delete commit", ErrSessionOperationBusy)
	}
	if !s.sessionAdmissions.deletionOwned(session.ID, token) {
		return fmt.Errorf("%w: session %s deletion claim was lost", ErrSessionOperationBusy, session.ID)
	}
	current, err := s.repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		if errors.Is(err, models.ErrTaskSessionNotFound) {
			return nil
		}
		return fmt.Errorf("%w: recheck session before delete commit: %w", ErrSessionShutdownUnconfirmed, err)
	}
	if current == nil || current.TaskID != session.TaskID ||
		sessionQueueIncarnation(current) != sessionQueueIncarnation(session) {
		return fmt.Errorf("%w: session %s changed before delete commit", ErrSessionTargetChanged, session.ID)
	}
	capturedExecution := strings.TrimSpace(session.AgentExecutionID)
	currentExecution := strings.TrimSpace(current.AgentExecutionID)
	if currentExecution != "" && currentExecution != capturedExecution {
		return fmt.Errorf("%w: session %s changed before delete commit", ErrSessionTargetChanged, session.ID)
	}
	return nil
}

func persistedExecutionIdentity(running *models.ExecutorRunning) string {
	if running == nil {
		return ""
	}
	return strings.TrimSpace(running.AgentExecutionID)
}

func (s *Service) resolveDeletionExecutionTarget(
	ctx context.Context,
	sessionID string,
	running *models.ExecutorRunning,
) (string, error) {
	persistedID := persistedExecutionIdentity(running)
	activeRow := running != nil && !executorRowHasEnded(running.Status)
	registryID, lookupErr := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
	if lookupErr != nil {
		if !errors.Is(lookupErr, agentruntime.ErrNoExecutionForSession) &&
			!executor.IsNoExecutionForSessionError(lookupErr) {
			return "", fmt.Errorf("%w: lookup live execution for session %q: %w",
				ErrSessionShutdownUnconfirmed, sessionID, lookupErr)
		}
		registryID = ""
	}
	registryID = strings.TrimSpace(registryID)
	if registryID != "" {
		if persistedID != "" && persistedID != registryID {
			return "", fmt.Errorf(
				"%w: persisted execution %q disagrees with live execution %q",
				ErrSessionShutdownUnconfirmed, persistedID, registryID,
			)
		}
		return registryID, nil
	}
	if persistedID != "" {
		if activeRow {
			return persistedID, nil
		}
		return "", nil
	}
	if activeRow {
		return "", fmt.Errorf("%w: active persisted runtime row has no execution identity",
			ErrSessionShutdownUnconfirmed)
	}
	return "", nil
}

// quiesceSessionExecutionBeforeDeletion stops the captured execution before a
// session row is removed. It reconciles the in-memory registry with the
// persisted inventory already read by DeleteSession and fails closed on
// ambiguous ownership, lookup failures, or unconfirmed stop outcomes.
func (s *Service) quiesceSessionExecutionBeforeDeletion(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	running *models.ExecutorRunning,
	claimToken uint64,
) error {
	if session == nil {
		return fmt.Errorf("%w: session is missing before deletion", ErrSessionOperationBusy)
	}
	sessionID := session.ID
	if s.lspLeases != nil {
		s.lspLeases.StopLSPLeasesForSession(sessionID)
	}
	if s.agentManager == nil {
		if running != nil && (!executorRowHasEnded(running.Status) || persistedExecutionIdentity(running) != "") {
			return fmt.Errorf("%w: runtime registry unavailable while persisted runtime inventory exists",
				ErrSessionShutdownUnconfirmed)
		}
		return nil
	}
	targetExecutionID, err := s.resolveDeletionExecutionTarget(ctx, sessionID, running)
	if err != nil {
		return err
	}
	if targetExecutionID == "" {
		return nil
	}
	stopErr := s.executor.StopExecution(ctx, targetExecutionID, agentruntime.StopReasonSessionRemoved, true)
	if stopErr != nil && !isConfirmedExecutionAbsence(stopErr) {
		return fmt.Errorf("%w: stop execution %q: %w", ErrSessionShutdownUnconfirmed, targetExecutionID, stopErr)
	}
	if err := s.recheckDeletionExecutionAfterStop(ctx, session, running, targetExecutionID, claimToken); err != nil {
		return err
	}
	if stopErr != nil {
		s.logger.Debug("session execution already absent during deletion",
			zap.String("session_id", sessionID),
			zap.String("agent_execution_id", targetExecutionID),
			zap.Error(stopErr))
	}
	s.markExecutionFailed(sessionID, targetExecutionID)
	s.retireExecutionActivityAndPublish(
		context.WithoutCancel(ctx), taskID, sessionID, targetExecutionID,
	)
	return nil
}

func (s *Service) recheckDeletionExecutionAfterStop(
	ctx context.Context,
	session *models.TaskSession,
	running *models.ExecutorRunning,
	targetExecutionID string,
	claimToken uint64,
) error {
	if err := s.ensureDeletionClaimOwned(session.ID, claimToken); err != nil {
		return err
	}
	if err := s.recheckLiveDeletionExecution(ctx, session.ID, targetExecutionID); err != nil {
		return err
	}
	return s.recheckPersistedDeletionExecution(ctx, session.ID, running, targetExecutionID)
}

func (s *Service) ensureDeletionClaimOwned(sessionID string, claimToken uint64) error {
	if !s.sessionAdmissions.deletionOwned(sessionID, claimToken) {
		return fmt.Errorf("%w: session %s deletion claim was lost", ErrSessionOperationBusy, sessionID)
	}
	return nil
}

func (s *Service) recheckLiveDeletionExecution(
	ctx context.Context,
	sessionID string,
	targetExecutionID string,
) error {
	if s.agentManager == nil {
		return nil
	}
	liveID, liveErr := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
	liveID = strings.TrimSpace(liveID)
	if liveErr == nil && liveID != "" && liveID != targetExecutionID {
		return fmt.Errorf("%w: successor execution %q appeared before delete commit",
			ErrSessionOperationBusy, liveID)
	}
	if liveErr != nil && !errors.Is(liveErr, agentruntime.ErrNoExecutionForSession) &&
		!executor.IsNoExecutionForSessionError(liveErr) {
		return fmt.Errorf("%w: recheck live execution before delete: %w",
			ErrSessionShutdownUnconfirmed, liveErr)
	}
	return nil
}

func (s *Service) recheckPersistedDeletionExecution(
	ctx context.Context,
	sessionID string,
	running *models.ExecutorRunning,
	targetExecutionID string,
) error {
	currentRow, rowErr := s.repo.GetExecutorRunningBySessionID(ctx, sessionID)
	if rowErr != nil && !errors.Is(rowErr, models.ErrExecutorRunningNotFound) {
		return fmt.Errorf("%w: recheck persisted runtime inventory: %w",
			ErrSessionShutdownUnconfirmed, rowErr)
	}
	if rowErr != nil || currentRow == nil {
		return nil
	}
	currentID := strings.TrimSpace(currentRow.AgentExecutionID)
	previousID := persistedExecutionIdentity(running)
	if currentID != "" && currentID != targetExecutionID && currentID != previousID {
		return fmt.Errorf("%w: successor persisted execution %q appeared before delete commit",
			ErrSessionOperationBusy, currentID)
	}
	if previousID == "" && currentID != "" && !executorRowHasEnded(currentRow.Status) {
		return fmt.Errorf("%w: new persisted execution %q appeared before delete commit",
			ErrSessionOperationBusy, currentID)
	}
	if !executorRowHasEnded(currentRow.Status) {
		return fmt.Errorf("%w: persisted runtime for session %q is still %s before delete commit",
			ErrSessionShutdownUnconfirmed, sessionID, currentRow.Status)
	}
	return nil
}
