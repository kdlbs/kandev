package orchestrator

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
)

var errQueuedDispatchSupersededBySendNow = errors.New("queued dispatch superseded by send now")

type queuedRecoveryOwnerContextKey struct{}

func (s *Service) queuedRecoveryOwner(ctx context.Context) *reservedPromptCallbackOwner {
	if owner, ok := ctx.Value(queuedRecoveryOwnerContextKey{}).(*reservedPromptCallbackOwner); ok {
		return owner
	}
	s.reservedPromptCallbacksMu.Lock()
	defer s.reservedPromptCallbacksMu.Unlock()
	if s.reservedPromptCallbacks == nil {
		s.reservedPromptCallbacks = newReservedPromptCallbackOwner()
	}
	return s.reservedPromptCallbacks
}

func (s *Service) queuedRecoveryContext(ctx context.Context, reservation *queuedDispatchReservation) context.Context {
	var owner *reservedPromptCallbackOwner
	if reservation != nil {
		owner = reservation.recoveryOwner
	}
	if owner == nil {
		owner = s.queuedRecoveryOwner(ctx)
	}
	return context.WithValue(ctx, queuedRecoveryOwnerContextKey{}, owner)
}

// retryQueuedRecoveryMutation keeps the caller's reservation alive until its
// compensation settles. The caller waits, so borrowed admission context never
// outlives the lock that supplied it. Stop owns cancellation and joins the work.
func (s *Service) retryQueuedRecoveryMutation(ctx context.Context, mutate func(context.Context) error) error {
	return s.runQueuedRecovery(ctx, func(recoveryCtx context.Context) error {
		return retryQueuedAdmissionMutation(recoveryCtx, mutate)
	})
}

// runQueuedRecovery keeps compensation and deferred drain admission within the
// captured service owner's cancellation and shutdown join.
func (s *Service) runQueuedRecovery(ctx context.Context, run func(context.Context) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	owner := s.queuedRecoveryOwner(ctx)
	result := make(chan error, 1)
	if !owner.launch(func(ownerCtx context.Context) {
		recoveryCtx, cancel := context.WithCancel(ctx)
		stop := context.AfterFunc(ownerCtx, cancel)
		defer stop()
		defer cancel()
		if ownerCtx.Err() != nil {
			cancel()
		}
		result <- run(recoveryCtx)
	}) {
		return context.Canceled
	}
	err := <-result
	if errors.Is(err, context.Canceled) && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func retryQueuedAdmissionMutation(ctx context.Context, mutate func(context.Context) error) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := mutate(ctx); !errors.Is(err, messagequeue.ErrSessionAdmissionTimeout) {
			return err
		}
		timer := time.NewTimer(100 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

type queuedDispatchPhase uint32

const (
	queuedDispatchPending queuedDispatchPhase = iota + 1
	queuedDispatchAccepted
	queuedDispatchAwaitingAdmission
	queuedDispatchLive
	queuedDispatchSupersededByNewDispatch
	queuedDispatchSupersededBySendNow
)

type queuedDispatchReservation struct {
	sessionID           string
	entryID             string
	identity            messagequeue.QueueSessionIdentity
	source              *messagequeue.QueuedMessage
	requiredExecutionID string
	phase               atomic.Uint32
	providerAccepted    atomic.Bool
	// stoppedByUser records an explicit Stop of this dispatch. A prompt that
	// Stop kept from the agent is then finished, not returned to the queue.
	stoppedByUser atomic.Bool
	// idleDuringDispatch records a provider idle report seen while this
	// dispatch was unsettled. It is consumed once.
	idleDuringDispatch atomic.Bool
	// Recovery and deferred drains remain owned by the generation that took the row.
	recoveryOwner *reservedPromptCallbackOwner
	// successorTurn is the replacement turn this dispatch opened. A late
	// complete of the cancelled predecessor must not close that turn or
	// drop this reservation; only the successor's own ready-path settlement
	// may do so.
	successorTurn atomic.Value
}

func (s *Service) newQueuedDispatchReservation(
	ctx context.Context,
	sessionID, entryID string,
	identity messagequeue.QueueSessionIdentity,
	source *messagequeue.QueuedMessage,
) *queuedDispatchReservation {
	reservation := &queuedDispatchReservation{
		sessionID:     sessionID,
		entryID:       entryID,
		identity:      identity,
		source:        source,
		recoveryOwner: s.queuedRecoveryOwner(ctx),
	}
	reservation.phase.Store(uint32(queuedDispatchPending))
	return reservation
}

func (reservation *queuedDispatchReservation) currentPhase() queuedDispatchPhase {
	if reservation == nil {
		return 0
	}
	return queuedDispatchPhase(reservation.phase.Load())
}

// markQueuedDispatchInFlight records a dispatch without retaining a source.
// This unguarded helper is used by tests and setup code; production queue-take
// paths use the Locked variant below while holding the session guard.
func (s *Service) markQueuedDispatchInFlight(sessionID, entryID string) *queuedDispatchReservation {
	return s.markQueuedDispatchInFlightWithSource(sessionID, entryID, nil)
}

// markQueuedDispatchInFlightWithSource is the unguarded setup/test helper.
// Production queue-take paths must call markQueuedDispatchInFlightWithSourceLocked
// while holding the session's cancelInFlight guard.
func (s *Service) markQueuedDispatchInFlightWithSource(
	sessionID, entryID string,
	source *messagequeue.QueuedMessage,
) *queuedDispatchReservation {
	if sessionID == "" || entryID == "" {
		return nil
	}
	return s.markQueuedDispatchInFlightWithSourceLocked(context.Background(), sessionID, entryID, source)
}

// markQueuedDispatchInFlightWithSourceLocked records a dispatch while the
// caller owns sessionID's cancelInFlight guard. All production queue-take
// paths use this variant so a Send Now claim cannot interleave between the
// reservation replacement and the worker launch.
func (s *Service) markQueuedDispatchInFlightWithSourceLocked(
	ctx context.Context,
	sessionID, entryID string,
	source *messagequeue.QueuedMessage,
) *queuedDispatchReservation {
	if sessionID == "" || entryID == "" {
		return nil
	}
	reservation := s.newQueuedDispatchReservation(ctx, sessionID, entryID, messagequeue.QueueSessionIdentity{}, source)
	if previous, ok := s.dispatchingQueued.Load(sessionID); ok {
		if previousReservation, ok := previous.(*queuedDispatchReservation); ok {
			previousReservation.phase.Store(uint32(queuedDispatchSupersededByNewDispatch))
		}
	}
	// A genuine cancel-and-take path is allowed to replace an accepted queued
	// turn after cancellation has settled. The old accepted marker must not
	// block the new dispatch, while the old worker's compare-and-delete cleanup
	// still cannot remove this reservation.
	s.acceptedQueuedDispatch.Delete(sessionID)
	s.dispatchingQueued.Store(sessionID, reservation)
	return reservation
}

func (s *Service) markQueuedDispatchInFlightWithIdentityLocked(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	entryID string,
	source *messagequeue.QueuedMessage,
) *queuedDispatchReservation {
	if identity.TaskID == "" || identity.SessionID == "" ||
		identity.SessionIncarnationID == "" || entryID == "" {
		return nil
	}
	reservation := s.newQueuedDispatchReservation(ctx, identity.SessionID, entryID, identity, source)
	if previous, ok := s.dispatchingQueued.Load(identity.SessionID); ok {
		if previousReservation, ok := previous.(*queuedDispatchReservation); ok {
			previousReservation.phase.Store(uint32(queuedDispatchSupersededByNewDispatch))
		}
	}
	s.acceptedQueuedDispatch.Delete(identity.SessionID)
	s.dispatchingQueued.Store(identity.SessionID, reservation)
	return reservation
}

func (reservation *queuedDispatchReservation) matchesSessionIdentity(
	taskID, sessionID, incarnationID string,
) bool {
	if reservation == nil || reservation.identity.SessionIncarnationID == "" {
		return true
	}
	return reservation.identity.TaskID == taskID &&
		reservation.identity.SessionID == sessionID &&
		reservation.identity.SessionIncarnationID == incarnationID
}

func (s *Service) pendingQueuedDispatch(sessionID string) *queuedDispatchReservation {
	value, ok := s.dispatchingQueued.Load(sessionID)
	if !ok {
		return nil
	}
	reservation, _ := value.(*queuedDispatchReservation)
	return reservation
}

func (s *Service) acceptedQueuedDispatchForSession(sessionID string) *queuedDispatchReservation {
	value, ok := s.acceptedQueuedDispatch.Load(sessionID)
	if !ok {
		return nil
	}
	reservation, _ := value.(*queuedDispatchReservation)
	return reservation
}

func (s *Service) hasUnacceptedQueuedDispatch(sessionID string) bool {
	for _, reservation := range []*queuedDispatchReservation{
		s.pendingQueuedDispatch(sessionID),
		s.acceptedQueuedDispatchForSession(sessionID),
	} {
		if reservation != nil && !reservation.providerAccepted.Load() {
			return true
		}
	}
	return false
}

func (reservation *queuedDispatchReservation) markProviderAccepted() {
	if reservation != nil {
		reservation.providerAccepted.Store(true)
	}
}

// claimQueuedDispatchForExecution moves a pending reservation to the accepted
// phase before the worker performs any visible message or workflow side effect.
// The same per-session guard arbitrates this transition against Send Now.
func (s *Service) claimQueuedDispatchForExecution(
	sessionID, entryID string,
	expected *queuedDispatchReservation,
) (bool, error) {
	if sessionID == "" || entryID == "" {
		return false, nil
	}
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	defer release()
	lock.Lock()
	defer lock.Unlock()

	var alreadyTracked bool
	var err error
	expected, alreadyTracked, err = s.resolveQueuedDispatchForClaim(sessionID, entryID, expected)
	if alreadyTracked || err != nil {
		return alreadyTracked, err
	}
	if expected == nil {
		return false, nil
	}

	switch expected.currentPhase() {
	case queuedDispatchSupersededBySendNow:
		return true, errQueuedDispatchSupersededBySendNow
	case queuedDispatchSupersededByNewDispatch:
		return true, errQueuedDispatchSuperseded
	case queuedDispatchAccepted, queuedDispatchAwaitingAdmission, queuedDispatchLive:
		return true, nil
	}

	if accepted := s.acceptedQueuedDispatchForSession(sessionID); accepted == expected {
		return true, nil
	}
	if pending := s.pendingQueuedDispatch(sessionID); pending != expected || pending.entryID != entryID {
		expected.phase.Store(uint32(queuedDispatchSupersededByNewDispatch))
		return true, errQueuedDispatchSuperseded
	}

	expected.phase.Store(uint32(queuedDispatchAccepted))
	s.dispatchingQueued.CompareAndDelete(sessionID, expected)
	s.acceptedQueuedDispatch.Store(sessionID, expected)
	return true, nil
}

func (s *Service) resolveQueuedDispatchForClaim(
	sessionID, entryID string,
	expected *queuedDispatchReservation,
) (*queuedDispatchReservation, bool, error) {
	if expected != nil {
		if expected.currentPhase() == queuedDispatchSupersededBySendNow {
			return expected, false, nil
		}
		if pending := s.pendingQueuedDispatch(sessionID); pending == expected {
			return expected, false, nil
		}
		if accepted := s.acceptedQueuedDispatchForSession(sessionID); accepted == expected {
			return expected, false, nil
		}
		expected.phase.Store(uint32(queuedDispatchSupersededByNewDispatch))
		return expected, true, errQueuedDispatchSuperseded
	}
	pending := s.pendingQueuedDispatch(sessionID)
	accepted := s.acceptedQueuedDispatchForSession(sessionID)
	if pending != nil && pending.entryID == entryID {
		return pending, false, nil
	}
	if accepted != nil && accepted.entryID == entryID {
		return nil, true, nil
	}
	if pending != nil || accepted != nil {
		return nil, true, errQueuedDispatchSuperseded
	}
	return nil, false, nil
}

// pendingQueuedDispatchForSendNow is called while sessionID's cancellation
// guard is held. It returns the exact pending reservation without changing
// ownership. The source is restored first; only a successful restore may
// supersede the FIFO worker.
func (s *Service) pendingQueuedDispatchForSendNow(sessionID string) (*queuedDispatchReservation, error) {
	reservation := s.pendingQueuedDispatch(sessionID)
	if reservation == nil {
		if accepted := s.acceptedQueuedDispatchForSession(sessionID); accepted != nil {
			// A live Send Now successor is already the running turn. A later
			// Send Now may cancel-and-replace it. FIFO/handoff still in the
			// accepted phase remains a hard conflict.
			if accepted.currentPhase() == queuedDispatchLive {
				return nil, nil
			}
			return nil, ErrSendNowConflict
		}
		return nil, nil
	}
	if reservation.currentPhase() != queuedDispatchPending || reservation.source == nil {
		return nil, ErrSendNowConflict
	}
	return reservation, nil
}

// supersedeQueuedDispatchForSendNow is called while sessionID's cancellation
// guard is held, after the exact FIFO source has been restored successfully.
func (s *Service) supersedeQueuedDispatchForSendNow(
	sessionID string,
	reservation *queuedDispatchReservation,
) error {
	if reservation == nil || s.pendingQueuedDispatch(sessionID) != reservation ||
		reservation.currentPhase() != queuedDispatchPending || reservation.source == nil {
		return ErrSendNowConflict
	}
	reservation.phase.Store(uint32(queuedDispatchSupersededBySendNow))
	if !s.dispatchingQueued.CompareAndDelete(sessionID, reservation) {
		return ErrSendNowConflict
	}
	return nil
}

func (s *Service) isQueuedDispatchAccepted(sessionID string) bool {
	accepted := s.acceptedQueuedDispatchForSession(sessionID)
	if accepted == nil {
		return false
	}
	switch accepted.currentPhase() {
	case queuedDispatchAccepted, queuedDispatchAwaitingAdmission:
		return true
	default:
		return false
	}
}

// markAcceptedDispatchLive moves a queued successor out of the handoff
// conflict window once it owns execution. Stream-complete still protects the
// bound successor turn; a later Send Now may cancel that live turn.
func (s *Service) markAcceptedDispatchLive(sessionID string, reservation *queuedDispatchReservation) {
	if sessionID == "" {
		return
	}
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	defer release()
	lock.Lock()
	defer lock.Unlock()
	s.markAcceptedDispatchLiveLocked(sessionID, reservation)
}

// markAcceptedDispatchLiveLocked moves a queued successor out of the
// handoff conflict window while the caller owns sessionID's cancellation
// guard. This keeps the phase transition serialized with prompt ownership.
func (s *Service) markAcceptedDispatchLiveLocked(sessionID string, reservation *queuedDispatchReservation) {
	accepted := s.acceptedQueuedDispatchForSession(sessionID)
	if accepted == nil {
		return
	}
	if reservation != nil && accepted != reservation {
		return
	}
	switch accepted.currentPhase() {
	case queuedDispatchAccepted, queuedDispatchAwaitingAdmission, queuedDispatchLive:
		accepted.phase.Store(uint32(queuedDispatchLive))
	}
}

// retainQueuedDispatchForInitialAdmissionLocked keeps the accepted marker
// alive when a model-switch worker returns before its asynchronous initial
// prompt reaches provider admission.
func (s *Service) retainQueuedDispatchForInitialAdmissionLocked(
	sessionID, entryID string,
) *queuedDispatchReservation {
	reservation := s.queuedDispatchReservationForEntry(sessionID, entryID)
	if reservation == nil || s.acceptedQueuedDispatchForSession(sessionID) != reservation ||
		reservation.currentPhase() != queuedDispatchAccepted {
		return nil
	}
	reservation.phase.Store(uint32(queuedDispatchAwaitingAdmission))
	return reservation
}

func (s *Service) acceptRetainedQueuedDispatchLocked(
	sessionID string,
	reservation *queuedDispatchReservation,
) {
	accepted := s.acceptedQueuedDispatchForSession(sessionID)
	if accepted == nil || accepted != reservation ||
		accepted.currentPhase() != queuedDispatchAwaitingAdmission {
		return
	}
	accepted.phase.Store(uint32(queuedDispatchLive))
}

func (s *Service) discardQueuedDispatchAwaitingAdmission(
	sessionID string,
	reservation *queuedDispatchReservation,
) {
	if reservation == nil || s.acceptedQueuedDispatchForSession(sessionID) != reservation ||
		reservation.currentPhase() != queuedDispatchAwaitingAdmission {
		return
	}
	reservation.phase.Store(uint32(queuedDispatchSupersededByNewDispatch))
	s.acceptedQueuedDispatch.CompareAndDelete(sessionID, reservation)
}

// clearQueuedDispatchInFlightIfCurrent clears either phase only for the exact
// reservation that owns it. Workers that lost to a newer dispatch cannot
// remove the replacement marker even when the queue entry ID was restored and
// reused.
func (s *Service) clearQueuedDispatchInFlightIfCurrent(
	sessionID string,
	reservation *queuedDispatchReservation,
) {
	if sessionID == "" || reservation == nil {
		return
	}
	if pending := s.pendingQueuedDispatch(sessionID); pending == reservation {
		pending.phase.Store(uint32(queuedDispatchSupersededByNewDispatch))
		s.dispatchingQueued.CompareAndDelete(sessionID, reservation)
	}
	if accepted := s.acceptedQueuedDispatchForSession(sessionID); accepted == reservation {
		if accepted.currentPhase() == queuedDispatchAwaitingAdmission {
			return
		}
		accepted.phase.Store(uint32(queuedDispatchSupersededByNewDispatch))
		s.acceptedQueuedDispatch.CompareAndDelete(sessionID, reservation)
	}
}

// clearQueuedDispatchInFlightForCapacityRefusal releases the exact dispatch
// reservation after a pre-dispatch capacity refusal. The accepted-phase guard
// in clearQueuedDispatchInFlightIfCurrent intentionally retains ownership for
// an awaiting admission, but a capacity refusal never reached admission and
// must not block the restored head's retry.
func (s *Service) clearQueuedDispatchInFlightForCapacityRefusal(
	sessionID string,
	reservation *queuedDispatchReservation,
) {
	if sessionID == "" || reservation == nil {
		return
	}
	if pending := s.pendingQueuedDispatch(sessionID); pending == reservation {
		pending.phase.Store(uint32(queuedDispatchSupersededByNewDispatch))
		s.dispatchingQueued.CompareAndDelete(sessionID, reservation)
	}
	if accepted := s.acceptedQueuedDispatchForSession(sessionID); accepted == reservation {
		accepted.phase.Store(uint32(queuedDispatchSupersededByNewDispatch))
		s.acceptedQueuedDispatch.CompareAndDelete(sessionID, reservation)
	}
}

func (s *Service) markQueuedDispatchDrainPending(sessionID string) {
	if sessionID != "" {
		s.queuedDispatchDrainPending.Store(sessionID, struct{}{})
	}
}

// noteIdleDuringQueuedDispatch binds a current provider idle report to the
// dispatch it overlaps, which may be about to requeue its message. If that
// dispatch settled in the meantime, the drain runs here.
func (s *Service) noteIdleDuringQueuedDispatch(ctx context.Context, data watcher.AgentEventData) {
	reservation := s.unsettledQueuedDispatch(data.SessionID)
	if reservation == nil || !s.isCurrentNativeIdle(ctx, data) {
		return
	}
	reservation.idleDuringDispatch.Store(true)
	if s.unsettledQueuedDispatch(data.SessionID) != reservation {
		s.consumeIdleDuringDispatch(data.SessionID, reservation, true)
		s.drainQueuedDispatchIfPending(ctx, data.SessionID)
	}
}

// consumeIdleDuringDispatch turns the reservation's idle report into one pending
// drain. A replacement dispatch needs a report of its own.
func (s *Service) consumeIdleDuringDispatch(
	sessionID string, reservation *queuedDispatchReservation, allowDrain bool,
) {
	if reservation == nil || !reservation.idleDuringDispatch.CompareAndSwap(true, false) || !allowDrain {
		return
	}
	if current := s.unsettledQueuedDispatch(sessionID); current != nil && current != reservation {
		return
	}
	s.markQueuedDispatchDrainPending(sessionID)
}

func (s *Service) unsettledQueuedDispatch(sessionID string) *queuedDispatchReservation {
	if pending := s.pendingQueuedDispatch(sessionID); pending != nil {
		return pending
	}
	return s.acceptedQueuedDispatchForSession(sessionID)
}

// isCurrentNativeIdle reports whether data is the live execution's idle report
// for work the agent started itself.
func (s *Service) isCurrentNativeIdle(ctx context.Context, data watcher.AgentEventData) bool {
	if !isNativeIdleBoundary(data) || s.agentManager == nil ||
		!s.resumeAttemptAllowsExecution(data.SessionID, data.AgentExecutionID, data.AttemptID) {
		return false
	}
	executionID, err := s.agentManager.GetExecutionIDForSession(ctx, data.SessionID)
	return err == nil && executionID == data.AgentExecutionID
}

func (s *Service) drainQueuedDispatchIfPending(ctx context.Context, sessionID string) {
	if sessionID == "" {
		return
	}
	owner := s.queuedRecoveryOwner(ctx)
	s.reservedPromptCallbacksMu.Lock()
	if owner != s.reservedPromptCallbacks || owner.ctx.Err() != nil {
		s.reservedPromptCallbacksMu.Unlock()
		return
	}
	_, pending := s.queuedDispatchDrainPending.LoadAndDelete(sessionID)
	s.reservedPromptCallbacksMu.Unlock()
	if !pending {
		return
	}
	drainCtx := context.WithValue(ctx, queuedRecoveryOwnerContextKey{}, owner)
	_ = s.runQueuedRecovery(drainCtx, func(recoveryCtx context.Context) error {
		s.drainQueuedMessageForPromptableSession(recoveryCtx, sessionID)
		return nil
	})
}

// releaseQueuedDispatchPendingIfCurrent is used by the fast prompt-claim
// helpers. Ownership has already moved to the accepted map, so they must not
// clear the accepted marker while the agent turn is still running.
func (s *Service) releaseQueuedDispatchPendingIfCurrent(
	sessionID string,
	reservation *queuedDispatchReservation,
) {
	if sessionID == "" || reservation == nil {
		return
	}
	if pending := s.pendingQueuedDispatch(sessionID); pending == reservation {
		pending.phase.Store(uint32(queuedDispatchAccepted))
		s.dispatchingQueued.CompareAndDelete(sessionID, pending)
	}
}

func (s *Service) queuedDispatchReservationForEntry(sessionID, entryID string) *queuedDispatchReservation {
	if sessionID == "" || entryID == "" {
		return nil
	}
	if pending := s.pendingQueuedDispatch(sessionID); pending != nil && pending.entryID == entryID {
		return pending
	}
	if accepted := s.acceptedQueuedDispatchForSession(sessionID); accepted != nil && accepted.entryID == entryID {
		return accepted
	}
	return nil
}

func (s *Service) isCurrentQueuedDispatch(sessionID, entryID string) bool {
	if sessionID == "" || entryID == "" {
		return false
	}
	if pending := s.pendingQueuedDispatch(sessionID); pending != nil && pending.entryID == entryID {
		return true
	}
	accepted := s.acceptedQueuedDispatchForSession(sessionID)
	return accepted != nil && accepted.entryID == entryID
}

// isQueuedDispatchInFlight reports any unsettled queued dispatch. Ordinary
// drains must defer for both phases because the accepted marker exists during
// the short window before session.State becomes RUNNING and remains until the
// successor turn settles. Send Now checks the accepted phase separately so it
// can distinguish a supersedable pending reservation from a terminal conflict.
func (s *Service) isQueuedDispatchInFlight(sessionID string) bool {
	return s.pendingQueuedDispatch(sessionID) != nil || s.acceptedQueuedDispatchForSession(sessionID) != nil
}

func (s *Service) clearAcceptedQueuedDispatch(sessionID string) {
	if sessionID != "" {
		s.acceptedQueuedDispatch.Delete(sessionID)
	}
}

func (reservation *queuedDispatchReservation) successorTurnID() string {
	if reservation == nil {
		return ""
	}
	id, _ := reservation.successorTurn.Load().(string)
	return id
}

func (reservation *queuedDispatchReservation) bindSuccessorTurn(turnID string) {
	if reservation == nil || turnID == "" {
		return
	}
	reservation.successorTurn.Store(turnID)
}

func (s *Service) bindAcceptedDispatchTurn(sessionID, turnID string) {
	if accepted := s.acceptedQueuedDispatchForSession(sessionID); accepted != nil {
		accepted.bindSuccessorTurn(turnID)
	}
}

// acceptedDispatchInFlight reports whether a Send Now / FIFO successor has
// claimed prompt ownership. Stream-only completion of a cancelled predecessor
// must preserve that marker until the successor turn itself settles.
func (s *Service) acceptedDispatchInFlight(sessionID string) bool {
	return s.acceptedQueuedDispatchForSession(sessionID) != nil
}

func (s *Service) acceptedDispatchSuccessorTurn(sessionID string) string {
	if accepted := s.acceptedQueuedDispatchForSession(sessionID); accepted != nil {
		return accepted.successorTurnID()
	}
	return ""
}
