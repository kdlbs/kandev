package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/entityrefs"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

const (
	QueueSendNowScopeEntry = "entry"
	QueueSendNowScopeAll   = "all"

	sendNowClaimRecoveryTimeout  = 10 * time.Second
	sendNowWorkerShutdownTimeout = 500 * time.Millisecond
)

var (
	ErrSendNowConflict           = errors.New("send-now operation is already in progress")
	ErrSendNowEditConflict       = errors.New("send-now entry is being edited")
	ErrSendNowQueueEmpty         = errors.New("send-now queue is empty")
	ErrSendNowEntryNotFound      = errors.New("send-now entry is no longer pending")
	ErrSendNowQueueChanged       = errors.New("send-now queue selection changed")
	ErrSendNowTurnChanged        = errors.New("send-now active turn changed")
	ErrSendNowAttachmentOverflow = messagequeue.ErrSendNowAttachmentOverflow
	ErrSendNowReferenceOverflow  = messagequeue.ErrSendNowReferenceOverflow
	errSendNowDispatchNotTracked = errors.New("send-now dispatch is no longer tracked")
)

// SendQueuedNow claims either one exact entry or the click-time FIFO snapshot
// of all visible entries. A busy session is silently cancelled through the
// shared cancellation coordinator, then the exact claim is handed to one
// replacement prompt. The explicit Cancel path is deliberately not involved.
func (s *Service) SendQueuedNow(ctx context.Context, sessionID, scope, entryID string) (int, error) {
	return s.sendQueuedNow(ctx, nil, sessionID, scope, entryID)
}

// SendQueuedNowForSession dispatches the selection only for the exact session incarnation.
func (s *Service) SendQueuedNowForSession(ctx context.Context, identity messagequeue.QueueSessionIdentity, scope, entryID string) (int, error) {
	return s.sendQueuedNow(ctx, &identity, identity.SessionID, scope, entryID)
}

// SendQueuedNowForSessionAtTurn replaces only the turn observed by the caller.
func (s *Service) SendQueuedNowForSessionAtTurn(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	scope, entryID, expectedTurnID string,
) (int, error) {
	if expectedTurnID == "" {
		return 0, ErrSendNowTurnChanged
	}
	return s.sendQueuedNowAtTurn(ctx, &identity, identity.SessionID, scope, entryID, expectedTurnID)
}

func (s *Service) sendQueuedNow(ctx context.Context, identity *messagequeue.QueueSessionIdentity, sessionID, scope, entryID string) (int, error) {
	return s.sendQueuedNowAtTurn(ctx, identity, sessionID, scope, entryID, "")
}

func (s *Service) sendQueuedNowAtTurn(
	ctx context.Context,
	identity *messagequeue.QueueSessionIdentity,
	sessionID, scope, entryID, expectedTurnID string,
) (int, error) {
	// Dispatching a queued prompt puts an agent to work: session.prompt.
	if err := s.authorizeSessionPrompt(ctx, sessionID); err != nil {
		return 0, err
	}
	if err := validateSendNowInput(sessionID, scope, entryID); err != nil {
		return 0, err
	}
	if s.messageQueue == nil {
		return 0, errors.New("message queue is not configured")
	}
	if err := s.checkSessionRecoveryBlock(ctx, sessionID); err != nil {
		return 0, err
	}

	turnBefore, err := s.captureSendNowTurn(ctx, sessionID)
	if err != nil {
		return 0, err
	}
	if expectedTurnID != "" && turnBefore != expectedTurnID {
		return 0, ErrSendNowTurnChanged
	}
	return s.sendQueuedNowAfterCapture(ctx, identity, sessionID, scope, entryID, turnBefore)
}

type sendNowGuard struct {
	lock    *cancelInFlightMutex
	release func()
	locked  bool
}

func newSendNowGuard(s *Service, sessionID string) *sendNowGuard {
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	lock.Lock()
	return &sendNowGuard{lock: lock, release: release, locked: true}
}

func (guard *sendNowGuard) unlock() {
	if !guard.locked {
		return
	}
	guard.lock.Unlock()
	guard.locked = false
}

func (guard *sendNowGuard) relock() {
	if guard.locked {
		return
	}
	guard.lock.Lock()
	guard.locked = true
}

func (guard *sendNowGuard) relockWithContext(ctx context.Context) error {
	if guard.locked {
		return nil
	}
	if err := lockMutexWithContext(ctx, guard.lock); err != nil {
		return err
	}
	guard.locked = true
	return nil
}

func (guard *sendNowGuard) close() {
	guard.unlock()
	guard.release()
}

func (s *Service) sendQueuedNowAfterCapture(
	ctx context.Context,
	identity *messagequeue.QueueSessionIdentity,
	sessionID, scope, entryID, turnBefore string,
) (int, error) {
	guard := newSendNowGuard(s, sessionID)
	defer guard.close()

	if s.currentCancellation(sessionID) != nil || s.isQueuedDispatchAccepted(sessionID) {
		return 0, ErrSendNowConflict
	}
	if err := s.restorePendingQueuedDispatchForSendNow(ctx, sessionID); err != nil {
		return 0, err
	}
	if err := s.verifySendNowTurn(ctx, sessionID, turnBefore); err != nil {
		return 0, err
	}

	taskID, sessionState, entries, err := s.loadSendNowSelection(ctx, identity, sessionID, scope, entryID)
	if err != nil {
		return 0, err
	}
	return s.dispatchSendNowSelection(
		ctx,
		identity,
		sessionID,
		taskID,
		sessionState,
		scope,
		entries,
		turnBefore,
		guard.unlock,
		guard.relockWithContext,
	)
}

func (s *Service) restorePendingQueuedDispatchForSendNow(ctx context.Context, sessionID string) error {
	// A live Send Now successor is intentionally replaceable after the
	// cancellation coordinator has settled it. Only a pending FIFO handoff
	// needs to be restored here; an accepted FIFO handoff is rejected by the
	// caller and a live successor must pass through cancellation below.
	if s.pendingQueuedDispatch(sessionID) == nil {
		return nil
	}
	reservation, err := s.pendingQueuedDispatchForSendNow(sessionID)
	if err != nil {
		return err
	}
	if reservation == nil || reservation.source == nil {
		return ErrSendNowConflict
	}
	restore, err := s.sendNowRestoreClaimForReservation(ctx, reservation)
	if err != nil {
		return err
	}
	if err := s.messageQueue.RestoreSendNowClaim(ctx, restore); err != nil {
		s.logger.Warn("failed to restore FIFO reservation for send now",
			zap.String("session_id", sessionID),
			zap.String("queue_id", reservation.source.ID),
			zap.Error(err),
		)
		s.publishQueueStatusEventForIdentity(ctx, reservation.identity)
		return ErrSendNowQueueChanged
	}
	return s.supersedeQueuedDispatchForSendNow(sessionID, reservation)
}

func (s *Service) sendNowRestoreClaimForReservation(
	ctx context.Context,
	reservation *queuedDispatchReservation,
) (*messagequeue.SendNowClaim, error) {
	restore := &messagequeue.SendNowClaim{
		Identity:          reservation.identity,
		Sources:           []messagequeue.QueuedMessage{*reservation.source},
		Dispatch:          messagequeue.QueuedMessage{SessionID: reservation.sessionID},
		SourceGenerations: make(map[string]int64),
	}
	sessionGeneration, lifecycleGeneration, captured := reservation.source.ReservationGenerations()
	if captured {
		restore.SessionGeneration = sessionGeneration
		if reservation.source.TaskID != "" {
			restore.SourceGenerations[reservation.source.TaskID] = lifecycleGeneration
		}
		return restore, nil
	}
	sessionGeneration, err := s.messageQueue.SessionGeneration(ctx, reservation.sessionID)
	if err != nil {
		return nil, ErrSendNowQueueChanged
	}
	restore.SessionGeneration = sessionGeneration
	if reservation.source.TaskID == "" {
		return restore, nil
	}
	generation, err := s.messageQueue.LifecycleGeneration(ctx, reservation.source.TaskID)
	if err != nil {
		return nil, ErrSendNowQueueChanged
	}
	restore.SourceGenerations[reservation.source.TaskID] = generation
	return restore, nil
}

func validateSendNowInput(sessionID, scope, entryID string) error {
	switch {
	case sessionID == "":
		return errors.New("session_id is required")
	case scope != QueueSendNowScopeEntry && scope != QueueSendNowScopeAll:
		return fmt.Errorf("invalid send-now scope %q", scope)
	case scope == QueueSendNowScopeEntry && entryID == "":
		return errors.New("entry_id is required for entry scope")
	case scope == QueueSendNowScopeAll && entryID != "":
		return errors.New("entry_id is not allowed for all scope")
	default:
		return nil
	}
}

func (s *Service) captureSendNowTurn(ctx context.Context, sessionID string) (string, error) {
	turnID, err := s.peekActiveTurnID(ctx, sessionID)
	if err != nil {
		return "", fmt.Errorf("%w: inspect active turn: %v", ErrSendNowTurnChanged, err)
	}
	return turnID, nil
}

func (s *Service) verifySendNowTurn(ctx context.Context, sessionID, expectedTurnID string) error {
	if s.turnService == nil {
		return nil
	}
	turnID, err := s.peekActiveTurnID(ctx, sessionID)
	if err != nil || turnID != expectedTurnID {
		return ErrSendNowTurnChanged
	}
	return nil
}

func (s *Service) loadSendNowSelection(
	ctx context.Context,
	identity *messagequeue.QueueSessionIdentity,
	sessionID, scope, entryID string,
) (string, models.TaskSessionState, []messagequeue.QueuedMessage, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return "", "", nil, fmt.Errorf("load session for send now: %w", err)
	}
	if session == nil {
		return "", "", nil, ErrSessionNotPromptable
	}
	var status *messagequeue.QueueStatus
	if identity != nil {
		status, err = s.messageQueue.Snapshot(ctx, *identity)
		if err != nil {
			return "", "", nil, err
		}
	} else {
		status = s.messageQueue.GetStatus(ctx, sessionID)
	}
	entries, _, err := selectSendNowEntries(status, scope, entryID)
	if err != nil {
		return "", "", nil, err
	}
	if scope == QueueSendNowScopeAll {
		entries = s.withoutSupersededWorkflowEntries(ctx, entries)
	}
	if err := messagequeue.ValidateSendNowEntries(entries); err != nil {
		return "", "", nil, err
	}
	return session.TaskID, session.State, entries, nil
}

func (s *Service) dispatchSendNowSelection(
	ctx context.Context,
	identity *messagequeue.QueueSessionIdentity,
	sessionID, taskID string,
	sessionState models.TaskSessionState,
	scope string,
	entries []messagequeue.QueuedMessage,
	turnBefore string,
	unlockGuard func(),
	relockGuard func(context.Context) error,
) (int, error) {
	promptabilityErr := s.checkSessionPromptable(taskID, sessionID, sessionState)
	if turnBefore == "" && promptabilityErr == nil {
		dispatched, err := s.claimAndDispatchSendNow(ctx, identity, sessionID, scope, entries)
		if err != nil {
			return 0, err
		}
		if !dispatched {
			return 0, ErrSendNowQueueChanged
		}
		return len(entries), nil
	}
	if turnBefore == "" && sessionState == models.TaskSessionStateCreated {
		// A queued destination has no running provider for promptTask to reach.
		// Send Now is an explicit user action, so its worker starts the prepared
		// session through the manual admission path. A failed start returns the
		// claim to the queue, preserving the pending message for retry.
		dispatched, err := s.claimAndDispatchSendNow(ctx, identity, sessionID, scope, entries)
		if err != nil {
			return 0, err
		}
		if !dispatched {
			return 0, ErrSendNowQueueChanged
		}
		return len(entries), nil
	}
	if turnBefore == "" && !errors.Is(promptabilityErr, ErrAgentPromptInProgress) {
		return 0, promptabilityErr
	}

	dispatched, err := s.cancelAgentSilentWithGuardActionKindExclusive(
		ctx,
		taskID,
		sessionID,
		unlockGuard,
		relockGuard,
		func(actionCtx context.Context) (bool, error) {
			return s.claimAndDispatchSendNow(actionCtx, identity, sessionID, scope, entries)
		},
		cancellationKindQueueSendNow,
		turnBefore,
	)
	if err != nil {
		return 0, err
	}
	if !dispatched {
		return 0, ErrSendNowQueueChanged
	}
	return len(entries), nil
}

// withoutSupersededWorkflowEntries keeps prompts from an earlier workflow entry
// out of a combined send. They stay queued, and normal dispatch discards them.
// When every entry is superseded, the selection is unchanged so that the send
// itself discards them.
func (s *Service) withoutSupersededWorkflowEntries(
	ctx context.Context,
	entries []messagequeue.QueuedMessage,
) []messagequeue.QueuedMessage {
	current := make([]messagequeue.QueuedMessage, 0, len(entries))
	for i := range entries {
		if !s.queuedWorkflowEntryIsSuperseded(ctx, &entries[i]) {
			current = append(current, entries[i])
		}
	}
	if len(current) == 0 {
		return entries
	}
	return current
}

// validateSendNowWorkflowEntries checks every source of a claim, because the
// combined dispatch keeps the metadata of only the oldest one.
func (s *Service) validateSendNowWorkflowEntries(ctx context.Context, claim *messagequeue.SendNowClaim) error {
	superseded := 0
	var supersededErr error
	for i := range claim.Sources {
		source := &claim.Sources[i]
		entry, err := queuedWorkflowStartPromptEntry(source)
		if err != nil {
			return err
		}
		err = s.validateWorkflowStartPromptEntry(ctx, source.TaskID, entry)
		if errors.Is(err, errWorkflowStartPromptEntrySuperseded) {
			superseded++
			supersededErr = err
			continue
		}
		if err != nil {
			return err
		}
	}
	if superseded > 0 && superseded < len(claim.Sources) {
		return ErrSendNowQueueChanged
	}
	return supersededErr
}

func selectSendNowEntries(status *messagequeue.QueueStatus, scope, entryID string) ([]messagequeue.QueuedMessage, []string, error) {
	if status == nil || len(status.Entries) == 0 {
		return nil, nil, ErrSendNowQueueEmpty
	}
	if scope == QueueSendNowScopeEntry {
		for _, entry := range status.Entries {
			if entry.ID == entryID {
				return []messagequeue.QueuedMessage{entry}, []string{entry.ID}, nil
			}
		}
		return nil, nil, ErrSendNowEntryNotFound
	}
	// Each workflow notice needs its own transcript receipt. Keep it queued
	// when combining other inputs, or dispatch the oldest notice on its own.
	entries := make([]messagequeue.QueuedMessage, 0, len(status.Entries))
	for i := range status.Entries {
		if !isServerWorkflowWaitWake(&status.Entries[i]) {
			entries = append(entries, status.Entries[i])
		}
	}
	if len(entries) == 0 {
		entries = append(entries, status.Entries[0])
	}
	entryIDs := make([]string, 0, len(entries))
	for _, entry := range entries {
		entryIDs = append(entryIDs, entry.ID)
	}
	return entries, entryIDs, nil
}

func (s *Service) claimAndDispatchSendNow(ctx context.Context, identity *messagequeue.QueueSessionIdentity, sessionID, scope string, entries []messagequeue.QueuedMessage) (bool, error) {
	return s.claimAndDispatchSendNowWithPolicy(ctx, identity, sessionID, scope, entries, false, false, nil)
}

func (s *Service) claimAndDispatchSendNowWithPolicy(
	ctx context.Context,
	identity *messagequeue.QueueSessionIdentity,
	sessionID, scope string,
	entries []messagequeue.QueuedMessage,
	capacityBounded, preserveAutoRun bool,
	requiredSessionStates []string,
) (bool, error) {
	var claim *messagequeue.SendNowClaim
	var err error
	if identity != nil {
		if preserveAutoRun {
			claim, err = s.messageQueue.ClaimSendNowForSessionPreservingAutoRun(ctx, *identity, entries)
		} else {
			claim, err = s.messageQueue.ClaimSendNowForSession(ctx, *identity, entries)
		}
	} else {
		claim, err = s.messageQueue.ClaimSendNow(ctx, sessionID, entries)
	}
	if err != nil {
		return false, mapSendNowClaimError(scope, err)
	}
	if claim == nil {
		return false, ErrSendNowQueueChanged
	}
	claim.CapacityBounded = capacityBounded
	claim.RequiredSessionStates = requiredSessionStates
	s.publishQueueStatusEventForIdentity(ctx, claim.Identity)
	var reservation *queuedDispatchReservation
	if claim.Identity.SessionIncarnationID != "" {
		reservation = s.markQueuedDispatchInFlightWithIdentityLocked(ctx, claim.Identity, claim.Dispatch.ID, nil)
	} else {
		reservation = s.markQueuedDispatchInFlightWithSourceLocked(ctx, sessionID, claim.Dispatch.ID, nil)
	}
	if !s.launchSendNowClaim(claim, reservation) {
		if restoreErr := s.restoreSendNowClaimWithRetry(context.Background(), claim); restoreErr != nil {
			s.logger.Error("failed to restore send-now claim after service shutdown",
				zap.String("session_id", sessionID), zap.Error(restoreErr))
		}
		s.clearQueuedDispatchInFlightIfCurrent(sessionID, reservation)
		s.publishQueueStatusEventForIdentity(context.Background(), claim.Identity)
		return false, nil
	}
	return true, nil
}

func mapSendNowClaimError(scope string, err error) error {
	switch {
	case errors.Is(err, messagequeue.ErrEditConflict):
		return ErrSendNowEditConflict
	case errors.Is(err, messagequeue.ErrSendNowReservationConflict):
		return ErrSendNowConflict
	case errors.Is(err, messagequeue.ErrSendNowClaimChanged):
		if scope == QueueSendNowScopeEntry {
			return ErrSendNowEntryNotFound
		}
		return ErrSendNowQueueChanged
	default:
		return err
	}
}

func (s *Service) launchSendNowClaim(
	claim *messagequeue.SendNowClaim,
	reservation *queuedDispatchReservation,
) bool {
	if claim == nil {
		return false
	}
	s.sendNowMu.Lock()
	if s.sendNowStopped {
		s.sendNowMu.Unlock()
		return false
	}
	if s.sendNowCtx == nil {
		s.sendNowCtx, s.sendNowCancel = context.WithCancel(context.Background())
	}
	if s.sendNowWorkers == nil {
		s.sendNowWorkers = &sync.WaitGroup{}
	}
	workerCtx := s.sendNowCtx
	workers := s.sendNowWorkers
	workers.Add(1)
	s.sendNowMu.Unlock()
	go func() {
		defer workers.Done()
		s.executeSendNowClaimWithContext(workerCtx, claim, reservation)
	}()
	return true
}

func (s *Service) resetSendNowWorkers() error {
	s.sendNowMu.Lock()
	defer s.sendNowMu.Unlock()
	if s.sendNowDrain != nil {
		select {
		case <-s.sendNowDrain:
		default:
			return errors.New("previous Send Now workers are still recovering")
		}
	}
	s.sendNowStopped = false
	s.sendNowCtx, s.sendNowCancel = context.WithCancel(context.Background())
	s.sendNowWorkers = &sync.WaitGroup{}
	s.sendNowDrain = nil
	return nil
}

func (s *Service) stopSendNowWorkers() {
	s.sendNowMu.Lock()
	s.sendNowStopped = true
	cancel := s.sendNowCancel
	workers := s.sendNowWorkers
	done := s.sendNowDrain
	startWait := workers != nil && done == nil
	if startWait {
		newDone := make(chan struct{})
		done = newDone
		s.sendNowDrain = newDone
	}
	s.sendNowMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if workers == nil {
		return
	}
	if startWait {
		go func() {
			workers.Wait()
			close(done)
		}()
	}
	select {
	case <-done:
	case <-time.After(sendNowWorkerShutdownTimeout):
		s.logger.Warn("timed out waiting for Send Now workers; recovery remains owned by detached workers")
	}
}

func (s *Service) executeSendNowClaim(claim *messagequeue.SendNowClaim) {
	s.executeSendNowClaimWithContext(context.Background(), claim, nil)
}

func (s *Service) executeSendNowClaimWithContext(
	ctx context.Context,
	claim *messagequeue.SendNowClaim,
	reservation *queuedDispatchReservation,
) {
	if claim == nil {
		return
	}
	sessionID := claim.Dispatch.SessionID
	if reservation == nil {
		reservation = s.queuedDispatchReservationForEntry(sessionID, claim.Dispatch.ID)
	}
	ctx = s.queuedRecoveryContext(ctx, reservation)
	allowFollowupDrain := true
	restoredAfterPromptFailure := false
	defer func() {
		s.clearQueuedDispatchInFlightIfCurrent(sessionID, reservation)
		s.consumeIdleDuringDispatch(sessionID, reservation, allowFollowupDrain)
		if allowFollowupDrain {
			s.drainQueuedDispatchIfPending(ctx, sessionID)
		}
		if restoredAfterPromptFailure {
			s.recordSendNowFailedNotice(ctx, claim)
		}
	}()

	restore := func() bool {
		if err := s.restoreSendNowClaimWithRetry(ctx, claim); err != nil {
			if errors.Is(err, messagequeue.ErrSendNowClaimChanged) {
				if releaseErr := s.releaseUnrecoverableSendNowClaim(ctx, claim); releaseErr != nil {
					s.logger.Error("failed to release unrestorable send-now queue claim",
						zap.String("session_id", sessionID),
						zap.String("claim_id", claim.ClaimID),
						zap.Error(releaseErr))
				}
			} else {
				s.logger.Error("failed to restore send-now queue claim",
					zap.String("session_id", sessionID), zap.Error(err))
			}
			s.publishQueueStatusEventForIdentity(ctx, claim.Identity)
			return false
		}
		// A restore is a delivery trigger: the readiness drain may already
		// have run while this claim was held, so nothing else would pick
		// these entries up. The deferred drain below runs after the
		// dispatch marker clears.
		s.markQueuedDispatchDrainPending(sessionID)
		s.publishQueueStatusEventForIdentity(ctx, claim.Identity)
		return true
	}
	if s.isSessionResetInProgress(sessionID) {
		restore()
		return
	}
	if claimErr := s.claimSendNowExecution(sessionID, claim.Dispatch.ID); claimErr != nil {
		s.logger.Warn("send-now dispatch lost prompt ownership; restoring queue claim",
			zap.String("session_id", sessionID), zap.Error(claimErr))
		restore()
		return
	}
	if claim.Identity.SessionIncarnationID != "" {
		current, err := s.messageQueue.ResolveSessionIdentity(
			ctx,
			claim.Identity.TaskID,
			claim.Identity.SessionID,
		)
		if err != nil || current != claim.Identity {
			s.logger.Info("discarding send-now dispatch for replaced session",
				zap.String("session_id", sessionID),
				zap.String("task_id", claim.Identity.TaskID))
			restore()
			return
		}
	}
	deliveryAttempted, err := s.promptSendNowClaim(ctx, claim)
	stopped := reservation.userStoppedBeforeDispatch(err)
	if stopped || errors.Is(err, errWorkflowStartPromptEntrySuperseded) {
		allowFollowupDrain = stopped
		if ackErr := s.acknowledgeSendNowClaimWithRetry(ctx, claim); ackErr != nil {
			s.logger.Warn("failed to discard an unsent prompt from Send Now",
				zap.String("session_id", sessionID), zap.String("queue_id", claim.Dispatch.ID), zap.Error(ackErr))
		}
		s.publishQueueStatusEventForIdentity(ctx, claim.Identity)
		return
	}
	if isBuiltinIntentError(err) {
		allowFollowupDrain = false
	}
	if errors.Is(err, errSendNowInitialPromptUncertain) {
		recoveryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendNowClaimRecoveryTimeout)
		defer cancel()
		recoveryErr := s.recordSessionRecoveryBlock(recoveryCtx, sessionID, "send_now", &sessionRecoveryRequiredError{
			Block: &models.SessionRecoveryBlock{Reason: "unknown_send_now_outcome"},
		})
		s.logger.Warn("retained initial Send Now claim with uncertain acceptance",
			zap.String("session_id", sessionID), zap.Error(errors.Join(err, recoveryErr)))
		return
	}
	if err != nil {
		var acceptedDispatch *acceptedPromptDispatchError
		accepted := errors.As(err, &acceptedDispatch)
		if deliveryAttempted && !accepted && s.revokeUndispatchedSendNow(ctx, claim, err) {
			// A persistent failure waits for the next ready signal instead of spinning.
			allowFollowupDrain = false
			restoredAfterPromptFailure = restore()
			return
		}
		if deliveryAttempted || accepted {
			s.settleAttemptedSendNowClaim(ctx, claim, err)
			return
		}
		s.logger.Warn("send-now replacement prompt failed; restoring queue claim",
			zap.String("session_id", sessionID), zap.Error(err))
		// A capacity refusal is an expected wait, not a failed attempt.
		restoredAfterPromptFailure = restore() && !IsMessageTurnCapacityRefusal(err)
		return
	}
	if err := s.acknowledgeSendNowClaimWithRetry(ctx, claim); err != nil {
		s.logger.Error("failed to acknowledge accepted send-now queue claim",
			zap.String("session_id", sessionID), zap.Error(err))
		s.publishQueueStatusEventForIdentity(context.Background(), claim.Identity)
		return
	}
	s.publishQueueStatusEventForIdentity(ctx, claim.Identity)
}

func (s *Service) settleAttemptedSendNowClaim(
	ctx context.Context,
	claim *messagequeue.SendNowClaim,
	dispatchErr error,
) {
	sessionID := claim.Dispatch.SessionID
	s.logger.Warn("send-now replacement prompt was attempted but handling failed; settling without restore",
		zap.String("session_id", sessionID), zap.Error(dispatchErr))
	if err := s.markSendNowClaimAcceptedWithRetry(ctx, claim); err != nil {
		s.logger.Error("failed to persist accepted send-now queue claim",
			zap.String("session_id", sessionID), zap.Error(err))
	}
	if err := s.acknowledgeSendNowClaimWithRetry(ctx, claim); err != nil {
		s.logger.Error("failed to acknowledge accepted send-now queue claim",
			zap.String("session_id", sessionID), zap.Error(err))
	}
	s.publishQueueStatusEvent(context.Background(), sessionID)
}

func (s *Service) claimSendNowExecution(sessionID, dispatchID string) error {
	tracked, err := s.claimQueuedDispatchForExecution(sessionID, dispatchID, nil)
	if err != nil {
		return err
	}
	if !tracked {
		return errSendNowDispatchNotTracked
	}
	return nil
}

//nolint:nestif // Send Now keeps transcript, ceiling, and created-session ownership in one dispatch boundary.
func (s *Service) promptSendNowClaim(ctx context.Context, claim *messagequeue.SendNowClaim) (bool, error) {
	if err := s.validateSendNowWorkflowEntries(ctx, claim); err != nil {
		return false, err
	}
	if isServerWorkflowWaitWake(&claim.Dispatch) {
		stale, err := s.queuedWorkflowWaitWakeIsStale(ctx, claim.Identity, &claim.Dispatch)
		if err != nil {
			return false, err
		}
		if stale {
			return false, errWorkflowStartPromptEntrySuperseded
		}
	}
	var intentErr error
	ctx, intentErr = s.prepareQueuedBuiltinIntent(ctx, &claim.Dispatch)
	if intentErr != nil {
		return false, intentErr
	}
	sessionID := claim.Dispatch.SessionID
	deliveryAttempted := false
	attachments := queuedMessageAttachmentsToV1(claim.Dispatch.Attachments)
	references := entityrefs.NormalizePersisted(claim.Dispatch.Metadata[messagequeue.MetadataEntityReferences])
	promptContent := AppendEntityReferenceContext(claim.Dispatch.Content, references)
	promptContent = appendStepHandoffToPrompt(promptContent, stepHandoffFromQueuedMetadata(claim.Dispatch.Metadata))
	durablePlanComments := claim.HasDurablePlanComment()
	if err := s.prepareSendNowTranscript(ctx, claim, attachments, durablePlanComments); err != nil {
		return false, err
	}
	ceilingClaim, ceilingQueued, err := s.claimCeilingDeferredLaunch(
		ctx, claim.Dispatch.TaskID, sessionID, ceilingClaimOwnerSendNow,
	)
	if err != nil {
		return false, err
	}
	if ceilingQueued && ceilingClaim == nil {
		return false, ErrCeilingLaunchClaimed
	}
	var currentTask *models.Task
	if ceilingClaim != nil {
		defer ceilingClaim.releaseIfHeld(ctx)
		var taskErr error
		currentTask, taskErr = s.repo.GetTask(ctx, claim.Dispatch.TaskID)
		if taskErr != nil {
			return false, fmt.Errorf("reload task before send now launch: %w", taskErr)
		}
		ctx = withCeilingDispatchClaim(ctx, ceilingClaim)
		originalDeferral := ceilingClaim.deferral
		boundDeferral, bindErr := s.enrichCeilingDeferralBinding(ctx, currentTask, originalDeferral)
		if bindErr != nil {
			return false, fmt.Errorf("bind deferred workflow entry before send now launch: %w", bindErr)
		}
		matches, compareErr := ceilingDeferralsEquivalentForAdmission(boundDeferral, originalDeferral)
		if compareErr != nil {
			return false, fmt.Errorf("compare deferred workflow entry before send now launch: %w", compareErr)
		}
		if !matches {
			return false, fmt.Errorf("%w: deferred launch changed before Send Now", ErrCeilingLaunchSuperseded)
		}
		ceilingClaim.deferral = boundDeferral
		if disposition, detail, validationErr := s.validateCeilingEntry(ctx, currentTask, ceilingClaim.deferral); validationErr != nil {
			return false, validationErr
		} else if disposition != ceilingEntryValid {
			if detail == "" {
				detail = "deferred workflow entry ownership is unavailable"
			}
			return false, fmt.Errorf("%w: %s", ErrCeilingLaunchSuperseded, detail)
		}
	}
	var deferredLaunch *models.CeilingDeferral
	if ceilingClaim != nil {
		deferredLaunch = &ceilingClaim.deferral
	}
	deliveryProtocol, deliverySubmissionID, deliveryPayloadHash := claim.DeliverySubmission()

	if session, err := s.repo.GetTaskSession(ctx, sessionID); err != nil {
		return false, fmt.Errorf("load session before send now launch: %w", err)
	} else if session != nil && !sessionStateAllowed(session.State, claim.RequiredSessionStates) {
		return false, fmt.Errorf("%w: session is in %s state", ErrSessionNotPromptable, session.State)
	} else if session != nil && session.State == models.TaskSessionStateCreated {
		startOptions := startCreatedSessionOptions{
			deliveryProtocol:     deliveryProtocol,
			deliverySubmissionID: deliverySubmissionID,
			deliveryPayloadHash:  deliveryPayloadHash,
			deliveryClaimUpdater: func(updateCtx context.Context, protocol, submissionID, payloadHash string) error {
				return s.messageQueue.SetPendingSendNowClaimDelivery(
					updateCtx, claim, protocol, submissionID, payloadHash,
				)
			},
		}
		waitForAdmission := s.configureSendNowInitialAdmission(ctx, claim, &startOptions)
		createdPrompt := promptContent
		createdSkipMessageRecord := false
		createdPlanMode := claim.Dispatch.PlanMode
		createdAttachments := attachments
		createdReferences := []v1.EntityReference(nil)
		createdPromptReferenceContext := ""
		if ceilingClaim != nil {
			binding, bindingPresent, bindingErr := models.ReadCeilingWorkflowEntryBinding(ceilingClaim.deferral.Payload)
			if bindingErr != nil {
				return false, bindingErr
			}
			if bindingPresent {
				startOptions.ceilingEntryBinding = &binding
				// Mark this as a durable ceiling replay that Send Now has
				// explicitly claimed. startCreatedSession must keep the strict
				// committed-route validation; it must not use the prepared
				// callback compatibility path for this exact record.
				ctx = withCeilingEntryKind(ctx, ceilingClaim.deferral.Kind)
			}
			if deferredLaunch != nil {
				input := sendNowCreatedLaunchInput(
					currentTask,
					deferredLaunch,
					promptContent,
					attachments,
					claim.Dispatch.PlanMode,
				)
				createdPrompt = input.prompt
				createdSkipMessageRecord = input.skipMessageRecord
				createdPlanMode = input.planMode
				createdAttachments = input.attachments
				createdReferences = input.references
				createdPromptReferenceContext = input.promptReferenceContext
				startOptions.skipTaskDescriptionFallback = input.skipTaskDescriptionFallback
				startOptions.promptAlreadyComposed = input.promptAlreadyComposed
				startOptions.retryPrompt = input.retryPrompt
				startOptions.adHoc = input.adHoc
				startOptions.preserveDirectPrompt = input.preserveDirectPrompt
				if input.recordQueueMessage {
					if err := s.recordQueuedUserMessage(ctx, &claim.Dispatch, attachments); err != nil {
						return false, fmt.Errorf("record Send Now continuation before created-session launch: %w", err)
					}
					markSendNowSourcesRecorded(claim)
				}
			}
		}
		execution, startErr := s.startCreatedSession(
			ctx,
			claim.Dispatch.TaskID,
			sessionID,
			"",
			createdPrompt,
			createdSkipMessageRecord || durablePlanComments,
			createdPlanMode,
			false,
			createdAttachments,
			createdReferences,
			createdPromptReferenceContext,
			startOptions,
		)
		if startErr != nil {
			var acceptedDispatch *acceptedPromptDispatchError
			if ceilingClaim != nil && errors.As(startErr, &acceptedDispatch) {
				// The created-session path can return a handled post-dispatch
				// error after agentctl accepted the prompt. The exact ceiling
				// record is no longer replayable once that boundary was crossed.
				ceilingClaim.settle(ctx)
			}
			return false, startErr
		}
		if execution == nil {
			return false, errors.New("send-now launch did not dispatch a created session")
		}
		if admissionErr := waitForAdmission(); admissionErr != nil {
			return false, admissionErr
		}
		if ceilingClaim != nil {
			ceilingClaim.settle(ctx)
		}
		s.processSendNowTurnStart(ctx, claim)
		return true, nil
	}

	_, err = s.promptTask(ctx, claim.Dispatch.TaskID, sessionID, promptContent, claim.Dispatch.Model,
		claim.Dispatch.PlanMode, attachments, false, launchOriginManual, promptTaskOptions{
			capacityIntent:         sendNowCapacityIntent(claim),
			claimEntryID:           claim.Dispatch.ID,
			afterClaim:             s.sendNowAfterClaim(ctx, claim, attachments, durablePlanComments),
			afterDispatchAdmission: s.sendNowDeliveryBoundary(ctx, claim, durablePlanComments, &deliveryAttempted),
			disableDispatchRetry:   durablePlanComments,
			afterDispatch: func() error {
				return s.markSendNowClaimAcceptedWithRetry(ctx, claim)
			},
			deliveryProtocol:     deliveryProtocol,
			deliverySubmissionID: deliverySubmissionID,
			deliveryPayloadHash:  deliveryPayloadHash,
			deliveryClaimUpdater: func(updateCtx context.Context, protocol, submissionID, payloadHash string) error {
				return s.messageQueue.SetPendingSendNowClaimDelivery(
					updateCtx, claim, protocol, submissionID, payloadHash,
				)
			},
		})
	var acceptedDispatch *acceptedPromptDispatchError
	if err == nil || deliveryAttempted || errors.As(err, &acceptedDispatch) {
		if ceilingClaim != nil {
			ceilingClaim.settle(ctx)
		}
	}
	return deliveryAttempted, err
}
