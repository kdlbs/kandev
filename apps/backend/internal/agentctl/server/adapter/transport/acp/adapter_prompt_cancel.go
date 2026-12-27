package acp

import (
	"context"
	"fmt"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"

	"go.uber.org/zap"
)

func (a *Adapter) registerPromptTurn(
	parent context.Context,
	promptGeneration uint64,
) (context.Context, *promptTurnState) {
	promptCtx, turn := newPromptTurnState(parent, promptGeneration, false)
	a.promptTurnMu.Lock()
	a.promptTurn = turn
	a.promptTurnMu.Unlock()
	return promptCtx, turn
}

func newPromptTurnState(
	parent context.Context,
	promptGeneration uint64,
	allowHandoff bool,
) (context.Context, *promptTurnState) {
	promptCtx, endTurn := context.WithCancelCause(parent)
	turn := &promptTurnState{
		endTurn:            endTurn,
		rpcDone:            make(chan struct{}),
		abortCh:            make(chan struct{}),
		handoffCh:          make(chan struct{}),
		providerErrorCh:    make(chan openCodeStderrDiagnostic, 1),
		nativeRetryChanged: make(chan struct{}, 1),
		nativeRetryWait:    newNativeRetryWait(),
		promptGeneration:   promptGeneration,
		allowHandoff:       allowHandoff,
	}
	return promptCtx, turn
}

// acquirePromptTurn obtains prompt ownership. Human prompts may atomically
// inherit the existing gate token after an authoritative provider handoff.
// Synthetic prompts never listen to handoffCh, so ScheduleWakeup remains
// serialized until the owning RPC really returns.
func (a *Adapter) acquirePromptTurn(
	ctx context.Context,
	turn *promptTurnState,
	human bool,
) error {
	for {
		handoffCh, transferred := a.tryTransferPromptTurn(turn, human)
		if transferred {
			return nil
		}

		select {
		case a.promptGate <- struct{}{}:
			a.promptTurnMu.Lock()
			turn.gateOwned = true
			a.promptTurn = turn
			a.promptTurnMu.Unlock()
			return nil
		case <-handoffCh:
			// Re-check under promptTurnMu. Another human caller may have won the
			// transfer and installed a non-idle successor.
		case <-ctx.Done():
			return ctx.Err()
		case <-a.lifetimeCtx.Done():
			return context.Cause(a.lifetimeCtx)
		}
	}
}

func (a *Adapter) tryTransferPromptTurn(
	turn *promptTurnState,
	human bool,
) (<-chan struct{}, bool) {
	a.promptTurnMu.Lock()
	defer a.promptTurnMu.Unlock()
	current := a.promptTurn
	if !human || current == nil || !current.allowHandoff || current.finishing {
		return nil, false
	}
	if !current.handedOff || !current.gateOwned {
		return current.handoffCh, false
	}
	current.gateOwned = false
	current.transferred = true
	// ACP permissions and late tool frames do not carry their originating turn.
	// A handed-off successor cannot establish exclusive foreground ownership.
	turn.evidenceMu.Lock()
	turn.continuationUnsafe = true
	turn.evidenceMu.Unlock()
	turn.gateOwned = true
	a.promptTurn = turn
	return nil, true
}

// claimPromptTurnCompletion decides whether turn still owns prompt-end
// finalization. A predecessor whose gate token was transferred must not sweep
// tool state, consume usage, clear the successor trace, or emit completion.
func (a *Adapter) claimPromptTurnCompletion(turn *promptTurnState) bool {
	a.promptTurnMu.Lock()
	defer a.promptTurnMu.Unlock()
	if a.promptTurn != turn || !turn.gateOwned {
		return false
	}
	turn.finishing = true
	return true
}

// promptTurnWasHandedOff reports whether a successor actually claimed the
// prompt gate. Foreground-idle only arms handoff eligibility on turn.handedOff;
// it must not suppress settlement of work the completing prompt still owns.
func (a *Adapter) promptTurnWasHandedOff(turn *promptTurnState) bool {
	a.promptTurnMu.Lock()
	defer a.promptTurnMu.Unlock()
	return turn != nil && turn.transferred
}

// finishPromptTurn releases whichever turn still owns the physical gate token.
// Transferred predecessors are harmless no-ops.
func (a *Adapter) finishPromptTurn(turn *promptTurnState) {
	if !turn.outputCleanupQueued {
		a.flushPromptQuotaNotice(turn, false)
	}
	a.promptTurnMu.Lock()
	a.recordPromptFinishedForSuggestionLocked(turn)
	if a.promptTurn == turn {
		a.promptTurn = nil
		a.armOMPGraceIfIdle()
	}
	releaseGate := turn.gateOwned
	turn.gateOwned = false
	a.promptTurnMu.Unlock()
	if releaseGate {
		<-a.promptGate
	}
}

// invalidatePromptTurnOwnership detaches the prompt captured before a session
// replacement began. A successor may inherit ownership while session/new or
// session/load is in flight; the identity guard must not drain that successor's
// gate. The old RPC may still return, but it no longer owns finalization.
func (a *Adapter) invalidatePromptTurnOwnership(turn *promptTurnState) {
	if turn == nil {
		return
	}
	a.flushPromptQuotaNotice(turn, false)
	a.promptTurnMu.Lock()
	if a.promptTurn != turn {
		a.promptTurnMu.Unlock()
		return
	}
	a.promptTurn = nil
	a.armOMPGraceIfIdle()
	releaseGate := turn.gateOwned
	turn.gateOwned = false
	a.promptTurnMu.Unlock()
	if releaseGate {
		<-a.promptGate
	}
}

// markPromptHandoff records the generation-matched provider boundary and wakes
// waiting human callers. It deliberately leaves the physical gate token in
// place so synthetic wakeups cannot consume the handoff.
func (a *Adapter) markPromptHandoff(sessionID string, promptGeneration uint64) bool {
	if promptGeneration == 0 {
		return false
	}
	a.promptTurnMu.Lock()
	defer a.promptTurnMu.Unlock()
	turn := a.promptTurn
	if turn == nil || turn.promptGeneration != promptGeneration {
		return false
	}
	return a.handOffTurnLocked(turn, sessionID)
}

// beginSteerHandoff hands the in-flight turn off at the operator's request
// rather than on a provider-attested foreground-idle event. It deliberately does
// not match a prompt generation: the trigger is the arriving successor, not a
// frame belonging to the predecessor, so there is no generation to compare.
//
// Reports whether a handoff is now pending, which lets a caller distinguish
// "steering" from "there was nothing to steer" for logging. Callers must treat
// false as benign: an idle session, or a synthetic wakeup holding the gate
// (allowHandoff is false for those), both land here and correctly fall through
// to ordinary gate acquisition.
func (a *Adapter) beginSteerHandoff() bool {
	a.mu.RLock()
	sessionID := a.sessionID
	a.mu.RUnlock()

	a.promptTurnMu.Lock()
	defer a.promptTurnMu.Unlock()
	turn := a.promptTurn
	if turn == nil {
		return false
	}
	return a.handOffTurnLocked(turn, sessionID)
}

// handOffTurnLocked marks turn handed off and wakes any waiting human successor.
// Callers hold promptTurnMu.
//
// It deliberately leaves the physical gate token in place so a synthetic wakeup
// cannot consume the handoff, and protects the background work that was live at
// the boundary so the successor's prompt-end sweeps cannot retire a predecessor's
// still-running workload. Both properties are load-bearing: a backgrounded shell
// has been observed outliving two prompt resolutions and reporting only much
// later, as assistant text with no tool update.
func (a *Adapter) handOffTurnLocked(turn *promptTurnState, sessionID string) bool {
	if !turn.allowHandoff || !turn.gateOwned || turn.finishing {
		return false
	}
	if !turn.handedOff {
		a.protectActiveBackgroundWorkForHandoff(sessionID)
		turn.handedOff = true
		close(turn.handoffCh)
	}
	return true
}

func (a *Adapter) currentPromptGeneration() uint64 {
	turn := a.currentPromptTurn()
	if turn == nil {
		return 0
	}
	return turn.promptGeneration
}

func (a *Adapter) clearPromptTurn(turn *promptTurnState) {
	a.promptTurnMu.Lock()
	if a.promptTurn == turn {
		a.promptTurn = nil
	}
	a.promptTurnMu.Unlock()
}

func (a *Adapter) currentPromptTurn() *promptTurnState {
	a.promptTurnMu.Lock()
	defer a.promptTurnMu.Unlock()
	return a.promptTurn
}

// signalPromptTurnAbort wakes the in-flight prompt waiter via abortCh. It does
// not cancel promptCtx here: for a compliant agent, conn.Cancel triggers the
// agent to close its session/prompt RPC normally with stop_reason=cancelled, and
// cancelling promptCtx pre-emptively would race that response and surface as
// context.Canceled. promptCtx is cancelled only on the join-timeout branches
// below, after the agent has had its chance to acknowledge.
func (a *Adapter) signalPromptTurnAbort() *promptTurnState {
	a.promptTurnMu.Lock()
	defer a.promptTurnMu.Unlock()
	turn := a.promptTurn
	if turn == nil {
		return nil
	}
	select {
	case <-turn.abortCh:
	default:
		close(turn.abortCh)
	}
	return turn
}

func (a *Adapter) promptCancelTimeout() time.Duration {
	if a.cancelJoinTimeout > 0 {
		return a.cancelJoinTimeout
	}
	return promptCancelJoinTimeout
}

func (a *Adapter) waitForPromptRPCAfterCancel(turn *promptTurnState) error {
	if turn == nil {
		return nil
	}
	select {
	case <-turn.rpcDone:
		return nil
	case <-time.After(a.promptCancelTimeout()):
		if turn.endTurn != nil {
			turn.endTurn(ErrTurnCancelNotAcknowledged)
		}
		return fmt.Errorf("%w: in-flight session/prompt did not end within %s",
			ErrTurnCancelNotAcknowledged, a.promptCancelTimeout())
	}
}

// waitForPromptRPCAfterUserCancel blocks until the in-flight session/prompt RPC
// finishes or a correlated OpenCode provider diagnostic settles it. If the user
// cancels while this RPC is running, it waits briefly for the agent to stop;
// otherwise it abandons the RPC so the prompt gate is released.
func (a *Adapter) waitForPromptRPCAfterUserCancel(turn *promptTurnState, sessionID string, onRetryTimeout ...func(nativeRetryNotice) error) error {
	if turn == nil {
		return nil
	}
	var timer *time.Timer
	defer func() { stopNativeRetryTimer(timer) }()
	var timerC <-chan time.Time
	var retryUpdate <-chan struct{}
	if len(onRetryTimeout) > 0 {
		retryUpdate = turn.nativeRetryChanged
	}
	for {
		select {
		case <-retryUpdate:
			timer, timerC = rescheduleNativeRetryTimer(timer, turn.retrySnapshot().activeDeadline())
		case <-timerC:
			timerC = nil
			retry := turn.retrySnapshot()
			if deadline := retry.activeDeadline(); !deadline.IsZero() && !time.Now().Before(deadline) {
				return onRetryTimeout[0](retry.latest)
			}
		case <-turn.rpcDone:
			return nil
		case diagnostic := <-turn.providerErrorCh:
			if sessionID == "" || diagnostic.SessionID != sessionID {
				continue
			}
			return a.settlePromptProviderDiagnostic(turn, sessionID, diagnostic)
		case <-turn.abortCh:
			return a.settleUserCancelledPrompt(turn, sessionID)
		}
	}
}

func (a *Adapter) settlePromptProviderDiagnostic(turn *promptTurnState, sessionID string, diagnostic openCodeStderrDiagnostic) error {
	providerErr := &providerPromptError{ProviderError: diagnostic.ProviderError}
	if turn.endTurn != nil {
		turn.endTurn(providerErr)
	}
	select {
	case <-turn.rpcDone:
		providerErr.rpcSettled = true
	case <-time.After(a.promptCancelTimeout()):
		a.markQuotaNoticeSessionAmbiguous(sessionID)
	}
	return providerErr
}

func (a *Adapter) settleUserCancelledPrompt(turn *promptTurnState, sessionID string) error {
	select {
	case <-turn.rpcDone:
		return nil
	case <-time.After(a.promptCancelTimeout()):
		a.markQuotaNoticeSessionAmbiguous(sessionID)
		if turn.endTurn != nil {
			turn.endTurn(ErrTurnCancelNotAcknowledged)
		}
		a.logger.Warn("in-flight session/prompt did not end after cancel; releasing prompt gate",
			zap.Duration("timeout", a.promptCancelTimeout()))
		return errPromptAbandonedAfterCancel
	}
}

// queueAbandonedPromptCleanup settles output state of a prompt the adapter gave
// up on. It runs on the update worker behind already received updates, so a
// stopped output reader delays the cleanup but never the prompt gate.
func (a *Adapter) queueAbandonedPromptCleanup(turn *promptTurnState, sessionID string) {
	owns := a.claimPromptTurnCompletion(turn)
	turn.outputCleanupQueued = true
	a.syncNotifQueueThenBounded(a.lifetimeCtx, cancelQueueDrainTimeout, func() {
		a.flushPromptQuotaNotice(turn, false)
		if owns {
			keep := a.successorGeneration(turn)
			a.retireAllUnverifiedOpenCodeBackgroundLaunches(sessionID, keep)
			a.settleActiveToolCalls(sessionID, true, keep, toolStatusCancelled)
		}
	})
}

// abandonCancelledPrompt settles a prompt that ended only because Cancel stopped
// waiting for the agent.
func (a *Adapter) abandonCancelledPrompt(turn *promptTurnState, sessionID string) error {
	a.markQuotaNoticeSessionAmbiguous(sessionID)
	a.queueAbandonedPromptCleanup(turn, sessionID)
	if usage := a.promptUsageForTerminal(sessionID, nil, true); usage != nil {
		return &promptUsageError{cause: errPromptAbandonedAfterCancel, usage: usage}
	}
	return errPromptAbandonedAfterCancel
}

func stopNativeRetryTimer(timer *time.Timer) {
	if timer != nil {
		timer.Stop()
	}
}

func rescheduleNativeRetryTimer(timer *time.Timer, deadline time.Time) (*time.Timer, <-chan time.Time) {
	stopNativeRetryTimer(timer)
	if deadline.IsZero() {
		return nil, nil
	}
	timer = time.NewTimer(time.Until(deadline))
	return timer, timer.C
}

func (a *Adapter) cancelUnpromptedOpenCode(ctx context.Context, b opencodeplugin.ScheduledTurnBinding) (bool, error) {
	select {
	case a.promptGate <- struct{}{}:
		defer func() { <-a.promptGate }()
	default:
		return true, fmt.Errorf("foreground prompt admission in progress")
	}
	handled, err := a.InterruptAutomatic(ctx, b)
	if handled && err == nil {
		a.cancelAsyncTurnComplete(b.NativeSessionID)
		a.prepareSessionCancel(b.NativeSessionID)
		a.cancelActiveToolCalls(b.NativeSessionID)
	}
	return handled, err
}
