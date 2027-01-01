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
	promptCtx, turn := newPromptTurnState(parent, promptGeneration)
	a.promptTurnMu.Lock()
	a.promptTurn = turn
	a.promptTurnMu.Unlock()
	return promptCtx, turn
}

func newPromptTurnState(
	parent context.Context,
	promptGeneration uint64,
) (context.Context, *promptTurnState) {
	promptCtx, endTurn := context.WithCancelCause(parent)
	turn := &promptTurnState{
		endTurn:            endTurn,
		rpcDone:            make(chan struct{}),
		abortCh:            make(chan struct{}),
		providerErrorCh:    make(chan openCodeStderrDiagnostic, 1),
		nativeRetryChanged: make(chan struct{}, 1),
		nativeRetryWait:    newNativeRetryWait(),
		promptGeneration:   promptGeneration,
	}
	return promptCtx, turn
}

// acquirePromptTurn obtains the single serialized prompt ownership token.
func (a *Adapter) acquirePromptTurn(ctx context.Context, turn *promptTurnState) error {
	select {
	case a.promptGate <- struct{}{}:
		a.promptTurnMu.Lock()
		turn.gateOwned = true
		a.promptTurn = turn
		a.promptTurnMu.Unlock()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-a.lifetimeCtx.Done():
		return context.Cause(a.lifetimeCtx)
	}
}

// claimPromptTurnCompletion decides whether turn still owns prompt-end
// finalization. A session replacement may invalidate ownership before the RPC
// returns.
func (a *Adapter) claimPromptTurnCompletion(turn *promptTurnState) bool {
	a.promptTurnMu.Lock()
	defer a.promptTurnMu.Unlock()
	if a.promptTurn != turn || !turn.gateOwned {
		return false
	}
	turn.finishing = true
	return true
}

// finishPromptTurn releases the prompt gate owned by this turn.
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
