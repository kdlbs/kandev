package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/mattn/go-sqlite3"
	"go.uber.org/zap"
)

const (
	startupRecoveryMetadata = "startup_recovery"
	startupRecoveryBudget   = 3 * time.Minute
	// startupManualWait is how long a manual Resume waits for a failure that
	// needs the user before it is acknowledged.
	startupManualWait    = 5 * time.Second
	startupAttemptBudget = 90 * time.Second
	startupRecoveryTries = 3

	startupPhaseResuming   = "resuming"
	startupPhaseRetrying   = "retrying"
	startupPhaseRestored   = "restored"
	startupPhaseFailed     = "failed"
	startupPhaseExhausted  = "exhausted"
	startupPhaseCancelled  = "cancelled"
	startupPhaseSuperseded = "superseded"
	// startupPhaseInterrupted marks a round whose backend stopped.
	startupPhaseInterrupted = "interrupted"
)

type startupRecoveryStore interface {
	initialSubmissionMetadataCAS
	SetSessionMetadataKeyIfAbsent(context.Context, string, string, any) (bool, error)
}

type startupRoundKey struct{}

type startupRecoveryRound struct {
	userCancelled atomic.Bool
	// refusal is a permanent failure. It is written before done closes.
	refusal                                    error
	ordinal                                    atomic.Int32
	priorState                                 models.TaskSessionState
	deadline                                   time.Time
	id, taskID, sessionID, nativeID, profileID string
	done                                       chan struct{}
	cancel                                     context.CancelFunc
}

type startupRecoveryStatus struct {
	ID       string     `json:"id"`
	Phase    string     `json:"phase"`
	Try      int        `json:"try"`
	Total    int        `json:"total"`
	Retained bool       `json:"retained,omitempty"`
	Cause    string     `json:"cause,omitempty"`
	Deadline *time.Time `json:"deadline,omitempty"`
}

// attempt returns the launch ordinal, or zero without a round.
func (r *startupRecoveryRound) attempt() int {
	if r == nil {
		return 0
	}
	return int(r.ordinal.Load())
}

func (r *startupRecoveryRound) response() *LaunchSessionResponse {
	return &LaunchSessionResponse{Success: true, InProgress: true, TaskID: r.taskID, SessionID: r.sessionID,
		AgentProfileID: r.profileID, State: string(models.TaskSessionStateStarting), ActivationDisposition: "restoring"}
}

func startupMarkerPhase(session *models.TaskSession) string {
	status, _ := session.Metadata[startupRecoveryMetadata].(map[string]any)
	phase, _ := status["phase"].(string)
	return phase
}

func hasInterruptedStartupRound(session *models.TaskSession) bool {
	switch startupMarkerPhase(session) {
	case startupPhaseResuming, startupPhaseRetrying, startupPhaseInterrupted:
		return true
	default:
		return false
	}
}

func startupRoundFromContext(ctx context.Context) *startupRecoveryRound {
	round, _ := ctx.Value(startupRoundKey{}).(*startupRecoveryRound)
	return round
}

// startRecoveryRound claims an eligible session and runs its round in the
// background. It returns nil without an error when ordinary recovery applies.
func (s *Service) startRecoveryRound(
	ctx context.Context,
	taskID, sessionID, openIntent string,
	manual bool,
	run func(context.Context) (*LaunchSessionResponse, error),
) (*LaunchSessionResponse, error) {
	if startupRoundFromContext(ctx) != nil || sessionID == "" {
		return nil, nil
	}
	task, session, err := s.startupRoundCandidate(ctx, taskID, sessionID)
	if err != nil || session == nil {
		return nil, err
	}
	if !manual {
		previous, _ := session.Metadata[startupRecoveryMetadata].(map[string]any)
		if (previous["id"] == openIntent && openIntent != "") || previous["phase"] == startupPhaseCancelled {
			return &LaunchSessionResponse{Success: true, TaskID: taskID, SessionID: sessionID,
				State: string(session.State), ActivationDisposition: activationDispositionSuppressed}, nil
		}
	}
	if s.startupDeliveryDecisionPending(ctx, session) {
		return nil, nil
	}
	generation, err := s.restartRecoveryNativeGeneration(ctx, session)
	if err != nil || generation == nil {
		return nil, nil
	}
	if manual {
		openIntent = uuid.NewString()
	} else {
		if _, err := uuid.Parse(openIntent); err != nil {
			return nil, nil
		}
		if allowed, _ := s.autoResumeEligibility(ctx, task, session); !allowed {
			return nil, nil
		}
	}
	round := &startupRecoveryRound{
		priorState: session.State, id: openIntent, taskID: taskID, sessionID: sessionID,
		nativeID: generation.NativeSessionID, profileID: session.AgentProfileID,
		done: make(chan struct{}),
	}
	return s.launchStartupRound(ctx, round, manual, run)
}

// startupRoundCandidate loads the session when an interactive round may own
// it. A nil session leaves the request to ordinary recovery.
func (s *Service) startupRoundCandidate(ctx context.Context, taskID, sessionID string) (*models.Task, *models.TaskSession, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.TaskID != taskID || session.IsPassthrough || session.RouteState != "" {
		return nil, nil, nil
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return nil, nil, err
	}
	if task.IsFromOffice || models.IsAutomationTaskOrigin(task.Origin) || task.ArchivedAt != nil {
		return nil, nil, nil
	}
	if _, parked := models.LoadWorkflowParking(session.Metadata); parked {
		return nil, nil, nil
	}
	return task, session, nil
}

// startupDeliveryDecisionPending keeps unresolved delivery recovery on its own path.
func (s *Service) startupDeliveryDecisionPending(ctx context.Context, session *models.TaskSession) bool {
	if session.Metadata[models.SessionMetaKeyAgentDeliveryRecovery] != nil {
		delivery, ok := models.LoadAgentDeliveryRecovery(session.Metadata)
		if !ok || delivery.Phase != models.AgentDeliveryRecoveryRestored &&
			delivery.Phase != models.AgentDeliveryRecoverySettled {
			return true
		}
	}
	block, err := s.GetOpenSessionRecoveryBlock(ctx, session.ID)
	return err != nil || block != nil
}

func (s *Service) launchStartupRound(
	ctx context.Context, round *startupRecoveryRound, manual bool,
	run func(context.Context) (*LaunchSessionResponse, error),
) (*LaunchSessionResponse, error) {
	store, ok := s.repo.(startupRecoveryStore)
	if !ok {
		return nil, errors.New("startup recovery requires conditional session persistence")
	}
	parent, workers, ok := s.beginTransientLaunchRetryWorker()
	if !ok {
		return nil, context.Canceled
	}
	roundCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), startupRecoveryBudget)
	unbind := context.AfterFunc(parent, cancel)
	round.cancel = cancel
	round.deadline, _ = roundCtx.Deadline()
	previous, claimed := s.claimStartupRound(round, manual)
	if !claimed {
		unbind()
		cancel()
		workers.Done()
		return previous.response(), nil
	}
	go func() {
		defer workers.Done()
		defer unbind()
		defer cancel()
		restored := false
		defer func() {
			s.removeStartupRound(round)
			close(round.done)
			if restored {
				s.drainQueuedMessageForPromptableSession(parent, round.sessionID)
			}
		}()
		if previous != nil {
			select {
			case <-previous.done:
			case <-roundCtx.Done():
				return
			}
		}
		restored = s.runStartupRound(context.WithValue(roundCtx, startupRoundKey{}, round), store, round, run)
	}()
	if manual {
		return round.awaitManual(ctx)
	}
	return round.response(), nil
}

// awaitManual gives a manual Resume the permanent failure of its round, so the
// caller can offer the matching recovery. A slower round is acknowledged.
func (r *startupRecoveryRound) awaitManual(ctx context.Context) (*LaunchSessionResponse, error) {
	timer := time.NewTimer(startupManualWait)
	defer timer.Stop()
	select {
	case <-r.done:
		if r.refusal != nil {
			return nil, r.refusal
		}
	case <-timer.C:
	case <-ctx.Done():
	}
	return r.response(), nil
}

// claimStartupRound installs round as the session owner. An open joins the
// round it finds; a manual Resume cancels and replaces it.
func (s *Service) claimStartupRound(round *startupRecoveryRound, manual bool) (previous *startupRecoveryRound, claimed bool) {
	s.startupRecoveryMu.Lock()
	defer s.startupRecoveryMu.Unlock()
	previous = s.startupRecoveryRounds[round.sessionID]
	if previous != nil && !manual {
		return previous, false
	}
	if s.startupRecoveryRounds == nil {
		s.startupRecoveryRounds = make(map[string]*startupRecoveryRound)
	}
	s.startupRecoveryRounds[round.sessionID] = round
	if previous != nil {
		previous.cancel()
	}
	return previous, true
}

func (s *Service) removeStartupRound(round *startupRecoveryRound) {
	s.startupRecoveryMu.Lock()
	defer s.startupRecoveryMu.Unlock()
	if s.startupRecoveryRounds[round.sessionID] == round {
		delete(s.startupRecoveryRounds, round.sessionID)
	}
}

func (s *Service) startupRound(sessionID string) *startupRecoveryRound {
	s.startupRecoveryMu.Lock()
	defer s.startupRecoveryMu.Unlock()
	return s.startupRecoveryRounds[sessionID]
}

func (s *Service) cancelStartupRound(sessionID, roundID string) bool {
	s.startupRecoveryMu.Lock()
	defer s.startupRecoveryMu.Unlock()
	round := s.startupRecoveryRounds[sessionID]
	if round == nil || (roundID != "" && round.id != roundID) {
		return false
	}
	round.userCancelled.Store(true)
	round.cancel()
	return true
}

// CancelStartupRecovery cancels only the round displayed to this view.
func (s *Service) CancelStartupRecovery(ctx context.Context, taskID, sessionID, roundID string) bool {
	if roundID == "" || s.authorizeSessionControl(ctx, sessionID) != nil {
		return false
	}
	round := s.startupRound(sessionID)
	return round != nil && round.taskID == taskID && s.cancelStartupRound(sessionID, roundID)
}

// runStartupRound reports whether the round left the session ready.
func (s *Service) runStartupRound(
	ctx context.Context, store startupRecoveryStore, round *startupRecoveryRound,
	run func(context.Context) (*LaunchSessionResponse, error),
) bool {
	var progress startupRoundProgress
	var failure error
	tried := 0
	for ordinal := 1; ordinal <= startupRecoveryTries; ordinal++ {
		if failure = s.announceStartupAttempt(ctx, store, round, &progress, ordinal); failure != nil {
			if ordinal == startupRecoveryTries || !isRetryableStartupFailure(failure) || !s.waitStartupRound(ctx, ordinal+1) {
				break
			}
			continue
		}
		if ordinal > 1 && !s.waitStartupRound(ctx, ordinal) {
			break
		}
		round.ordinal.Add(1)
		tryCtx, cancel := context.WithTimeout(ctx, startupAttemptBudget)
		_, failure = s.runStartupRoundAttempt(tryCtx, round, run)
		cancel()
		tried = ordinal
		if !isRetryableStartupFailure(failure) || ctx.Err() != nil {
			break
		}
	}
	return s.finishStartupRound(ctx, store, round, progress.marker, failure, tried)
}

// startupRoundProgress holds the last marker this round knows is stored.
type startupRoundProgress struct {
	loaded bool
	marker any
}

func (s *Service) announceStartupAttempt(
	ctx context.Context, store startupRecoveryStore, round *startupRecoveryRound, progress *startupRoundProgress, ordinal int,
) error {
	if !progress.loaded {
		marker, err := s.loadStartupMarker(ctx, round)
		if err != nil {
			return err
		}
		progress.loaded, progress.marker = true, marker
	}
	phase := startupPhaseResuming
	if ordinal > 1 {
		phase = startupPhaseRetrying
	}
	status := startupRecoveryStatus{ID: round.id, Phase: phase, Try: ordinal, Total: startupRecoveryTries, Deadline: &round.deadline}
	if err := s.projectStartupRound(ctx, store, round, progress.marker, status); err != nil {
		return err
	}
	progress.marker = status
	return nil
}

func (s *Service) loadStartupMarker(ctx context.Context, round *startupRecoveryRound) (any, error) {
	session, err := s.repo.GetTaskSession(ctx, round.sessionID)
	if err != nil {
		return nil, err
	}
	if session == nil || session.AgentProfileID != round.profileID {
		return nil, ErrResumeAttemptCancelled
	}
	return session.Metadata[startupRecoveryMetadata], nil
}

func (s *Service) runStartupRoundAttempt(
	ctx context.Context, round *startupRecoveryRound, run func(context.Context) (*LaunchSessionResponse, error),
) (*LaunchSessionResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	task, err := s.repo.GetTask(ctx, round.taskID)
	if err != nil {
		return nil, err
	}
	if task == nil || task.ArchivedAt != nil || task.IsFromOffice || models.IsAutomationTaskOrigin(task.Origin) {
		return nil, executor.ErrTaskArchived
	}
	session, err := s.repo.GetTaskSession(ctx, round.sessionID)
	if err != nil {
		return nil, err
	}
	if session == nil || session.AgentProfileID != round.profileID || s.startupRound(round.sessionID) != round {
		return nil, ErrResumeAttemptCancelled
	}
	if _, parked := models.LoadWorkflowParking(session.Metadata); parked {
		return nil, ErrResumeAttemptCancelled
	}
	generation, err := s.restartRecoveryNativeGeneration(ctx, session)
	if err != nil {
		return nil, err
	}
	if generation == nil || generation.NativeSessionID != round.nativeID {
		return nil, errors.New("saved conversation identity changed")
	}
	return run(ctx)
}

func (s *Service) waitStartupRound(ctx context.Context, ordinal int) bool {
	delay := 5 * time.Second
	if ordinal == 3 {
		delay = 15 * time.Second
	}
	if s.config.RetryClock != nil {
		return s.config.RetryClock.WaitUntil(ctx, s.transientRetryNow().Add(delay))
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return ctx.Err() == nil
	}
}

func (s *Service) projectStartupRound(
	ctx context.Context, store startupRecoveryStore, round *startupRecoveryRound, old, next any,
) error {
	ok, err := store.SetSessionMetadataKeyIfJSONValue(ctx, round.sessionID, startupRecoveryMetadata, old, next)
	if err != nil {
		return err
	}
	if !ok && old == nil {
		ok, err = store.SetSessionMetadataKeyIfAbsent(ctx, round.sessionID, startupRecoveryMetadata, next)
		if err != nil {
			return err
		}
	}
	if !ok {
		return ErrResumeAttemptCancelled
	}
	if session, err := s.repo.GetTaskSession(ctx, round.sessionID); err == nil && session != nil {
		s.publishTaskSessionStateChanged(ctx, round.taskID, round.sessionID, session.State, session.State,
			session.ErrorMessage, &session.UpdatedAt, session)
	}
	return nil
}

func (s *Service) finishStartupRound(
	ctx context.Context, store startupRecoveryStore, round *startupRecoveryRound, marker any, failure error, tried int,
) bool {
	userCancelled := round.userCancelled.Load()
	if s.startupRound(round.sessionID) != round || (errors.Is(ctx.Err(), context.Canceled) && !userCancelled) {
		return false
	}
	end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if failure == nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		failure = context.DeadlineExceeded
	}
	next := startupRecoveryStatus{ID: round.id, Phase: startupPhaseRestored, Try: tried, Total: startupRecoveryTries}
	switch {
	case userCancelled:
		next.Phase = startupPhaseCancelled
		s.restoreStartupState(end, round)
	case startupOwnershipEnded(failure):
		next.Phase = startupPhaseSuperseded
		s.restoreStartupState(end, round)
	case failure != nil:
		next.Phase = startupPhaseFailed
		if isRetryableStartupFailure(failure) {
			next.Phase = startupPhaseExhausted
		} else {
			round.refusal = failure
		}
		next.Retained = errors.Is(failure, context.DeadlineExceeded) && s.startupNativeIdentityRetained(end, round)
		next.Cause = s.recordStartupFailure(end, round, failure)
	}
	if err := s.projectStartupRound(end, store, round, marker, next); err != nil {
		s.logger.Warn("failed to settle startup recovery", zap.String("session_id", round.sessionID), zap.Error(err))
	}
	return next.Phase == startupPhaseRestored
}

type retainedResumeError struct{ error }

func (e *retainedResumeError) Unwrap() error { return e.error }

// recordStartupFailure persists the terminal failure once and returns the cause
// code shown with the round.
func (s *Service) recordStartupFailure(ctx context.Context, round *startupRecoveryRound, failure error) string {
	// A refused join leaves the existing runtime in charge. A terminal
	// session state would authorize its removal on the next Resume.
	var retained *retainedResumeError
	if errors.As(failure, &retained) {
		s.restoreStartupState(ctx, round)
		if errors.Is(failure, context.DeadlineExceeded) {
			return models.AgentErrorCauseCodeTimeout
		}
		return models.AgentErrorCauseCodeUnknown
	}
	var cleanup *executor.ResumeCleanupFailure
	if errors.As(failure, &cleanup) {
		s.persistResumeCleanupFailure(ctx, round.id, cleanup)
		// A lost snapshot write must not strand the round's session in STARTING.
		session, err := s.repo.GetTaskSession(ctx, round.sessionID)
		if err == nil && session != nil && session.State == models.TaskSessionStateStarting && s.startupRound(round.sessionID) == round {
			attemptID := models.StringFromAny(session.Metadata[models.SessionMetaKeyAgentStartAttemptID])
			if observed := cleanup.ObservedSession; observed != nil &&
				models.StringFromAny(observed.Metadata[models.SessionMetaKeyAgentStartAttemptID]) != attemptID {
				return models.AgentErrorCauseCodeRuntimeCleanupFailed
			}
			_ = s.handleSessionPreparationFailure(ctx, round.taskID, round.sessionID, failure, session)
		}
		return models.AgentErrorCauseCodeRuntimeCleanupFailed
	}
	failure = typedStartupFailure(s.branchRecoveryError(ctx, round.taskID, round.sessionID, failure))
	if s.executor != nil {
		_ = s.executor.RecordEarlyLaunchFailure(ctx, round.taskID, round.sessionID, failure)
	}
	_ = s.handleSessionPreparationFailure(ctx, round.taskID, round.sessionID, failure)
	var bootstrap *agentruntime.BootstrapFailure
	if errors.As(failure, &bootstrap) {
		if cause, ok := bootstrap.SafeAgentErrorCause(models.AgentErrorCauseOperationResume); ok {
			return cause.Code
		}
	}
	return models.AgentErrorCauseCodeUnknown
}

// typedStartupFailure gives a transient failure outside agent bootstrap the
// structured cause that recovery surfaces read.
func typedStartupFailure(err error) error {
	var bootstrap *agentruntime.BootstrapFailure
	if errors.As(err, &bootstrap) || !isRetryableStartupFailure(err) {
		return err
	}
	code := models.AgentErrorCauseCodeTimeout
	var transport net.Error
	if !errors.Is(err, context.DeadlineExceeded) && errors.As(err, &transport) {
		code = models.AgentErrorCauseCodeTransportUnavailable
	}
	return &agentruntime.BootstrapFailure{Operation: models.AgentErrorCauseOperationResume, Code: code, Cause: err}
}

// startupOwnershipEnded reports that another owner took over or withdrew the
// session. It is not a startup failure.
func startupOwnershipEnded(err error) bool {
	return errors.Is(err, ErrResumeAttemptCancelled) || errors.Is(err, executor.ErrTaskArchived) ||
		errors.Is(err, context.Canceled)
}

// restoreStartupState withdraws the STARTING state projected by the round.
func (s *Service) restoreStartupState(ctx context.Context, round *startupRecoveryRound) {
	session, err := s.repo.GetTaskSession(ctx, round.sessionID)
	if err != nil || session == nil || session.State != models.TaskSessionStateStarting {
		return
	}
	prior := round.priorState
	if prior == models.TaskSessionStateStarting || prior == models.TaskSessionStateRunning {
		prior = models.TaskSessionStateWaitingForInput
	}
	s.updateTaskSessionState(ctx, round.taskID, round.sessionID, prior, "", false, session)
}

// checkStartupRoundOwnership refuses prompts and launches from outside the
// round that currently owns the session.
func (s *Service) checkStartupRoundOwnership(ctx context.Context, sessionID string) error {
	round := s.startupRound(sessionID)
	if round == nil || startupRoundFromContext(ctx) == round {
		return nil
	}
	return fmt.Errorf("%w: session is resuming", ErrSessionNotPromptable)
}

// retireStartupRecovery hands the session to an explicit recovery action. It
// returns after the active round can no longer launch or change the session.
func (s *Service) retireStartupRecovery(ctx context.Context, taskID, sessionID string) error {
	if startupRoundFromContext(ctx) != nil {
		return nil
	}
	if round := s.startupRound(sessionID); round != nil {
		round.cancel()
		wait, cancel := context.WithTimeout(ctx, cancellationOperationTTL)
		defer cancel()
		select {
		case <-round.done:
		case <-wait.Done():
			return fmt.Errorf("%w: previous resume is still stopping", executor.ErrExecutionAlreadyRunning)
		}
	}
	s.supersedeStartupMarker(ctx, taskID, sessionID)
	return nil
}

// supersedeStartupMarker clears a row left by an earlier round once another
// path owns the session.
func (s *Service) supersedeStartupMarker(ctx context.Context, taskID, sessionID string) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.TaskID != taskID {
		return
	}
	switch startupMarkerPhase(session) {
	case "", startupPhaseRestored, startupPhaseSuperseded:
		return
	}
	s.replaceStartupPhase(ctx, session, startupPhaseSuperseded)
}

// startupRecoveryStatus reports whether this backend owns a round for the
// session. It releases a row whose owning backend is gone.
func (s *Service) startupRecoveryStatus(ctx context.Context, session *models.TaskSession) *bool {
	if _, exists := session.Metadata[startupRecoveryMetadata]; !exists {
		return nil
	}
	active := s.startupRound(session.ID) != nil
	if phase := startupMarkerPhase(session); !active && (phase == startupPhaseResuming || phase == startupPhaseRetrying) {
		s.replaceStartupPhase(ctx, session, startupPhaseInterrupted)
	}
	return &active
}

// replaceStartupPhase changes only the marker observed in session.
func (s *Service) replaceStartupPhase(ctx context.Context, session *models.TaskSession, phase string) {
	store, ok := s.repo.(startupRecoveryStore)
	previous, isMap := session.Metadata[startupRecoveryMetadata].(map[string]any)
	if !ok || !isMap {
		return
	}
	next := maps.Clone(previous)
	next["phase"] = phase
	delete(next, "deadline")
	round := &startupRecoveryRound{taskID: session.TaskID, sessionID: session.ID}
	if err := s.projectStartupRound(ctx, store, round, previous, next); err != nil && !errors.Is(err, ErrResumeAttemptCancelled) {
		s.logger.Warn("failed to release startup recovery row", zap.String("session_id", session.ID), zap.Error(err))
	}
}

func (s *Service) startupNativeIdentityRetained(ctx context.Context, round *startupRecoveryRound) bool {
	session, err := s.repo.GetTaskSession(ctx, round.sessionID)
	if err != nil || session == nil {
		return false
	}
	generation, err := s.restartRecoveryNativeGeneration(ctx, session)
	return err == nil && generation != nil && generation.NativeSessionID == round.nativeID
}

func isRetryableStartupFailure(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, ErrResumeAttemptCancelled) {
		return false
	}
	if errors.Is(err, agentruntime.ErrResumeWorkspaceStopping) {
		return true
	}
	var bootstrap *agentruntime.BootstrapFailure
	if errors.As(err, &bootstrap) && bootstrap.Code != "" && bootstrap.Code != models.AgentErrorCauseCodeTimeout {
		return false
	}
	var cleanup *executor.ResumeCleanupFailure
	if errors.As(err, &cleanup) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var sqliteErr sqlite3.Error
	if errors.As(err, &sqliteErr) {
		return sqliteErr.Code == sqlite3.ErrBusy || sqliteErr.Code == sqlite3.ErrLocked
	}
	var transport net.Error
	return errors.As(err, &transport) && transport.Timeout()
}

func (s *Service) settleRoundCandidate(ctx context.Context, round *startupRecoveryRound, execution *executor.TaskExecution, failure error) error {
	if execution == nil || execution.AgentExecutionID == "" {
		return failure
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := s.stopContinuationPredecessor(cleanup, round.taskID, round.sessionID, execution.AgentExecutionID); err != nil {
		return fmt.Errorf("%w: %v", executor.ErrExecutionAlreadyRunning, err)
	}
	return failure
}
