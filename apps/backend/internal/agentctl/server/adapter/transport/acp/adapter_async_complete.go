package acp

import (
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"go.uber.org/zap"
)

const defaultAsyncTurnCompleteIdle = 5 * time.Second

// asyncTurnCompleteIdle is the debounce window. Tests shorten it via
// setAsyncTurnCompleteIdleForTest; do not add t.Parallel() to tests that call
// that helper, or they will race each other on this global.
var (
	asyncTurnCompleteIdleMu sync.RWMutex
	asyncTurnCompleteIdle   = defaultAsyncTurnCompleteIdle
)

func currentAsyncTurnCompleteIdle() time.Duration {
	asyncTurnCompleteIdleMu.RLock()
	defer asyncTurnCompleteIdleMu.RUnlock()
	return asyncTurnCompleteIdle
}

func isAsyncTurnContentEvent(event AgentEvent) bool {
	if event.Type == streams.EventTypeToolUpdate {
		switch event.ToolStatus {
		case toolStatusComplete, toolStatusError, toolStatusCancelled:
			return false
		}
	}
	switch event.Type {
	case streams.EventTypeMessageChunk,
		streams.EventTypeReasoning,
		streams.EventTypeToolCall,
		streams.EventTypeToolUpdate,
		streams.EventTypePlan,
		streams.EventTypeAgentPlan,
		streams.EventTypePermissionRequest:
		return true
	default:
		return false
	}
}

// isAsyncMainTurnActivity excludes events owned by background or child work.
func isAsyncMainTurnActivity(event AgentEvent) bool {
	if event.ParentToolCallID != "" || event.PermissionParentToolCallID != "" ||
		event.PermissionBackground || event.ProviderDiagnosticCandidate {
		return false
	}
	if event.Type != streams.EventTypeToolUpdate || event.NormalizedPayload == nil {
		return true
	}
	return !event.NormalizedPayload.IsActiveBackgroundWork() &&
		event.NormalizedPayload.Kind() != streams.ToolKindSubagentTask
}

// stampUpdateTurnIdentity preserves enqueue-time prompt ownership before
// journaling. Unowned native chunks receive a replay-stable message scope.
func (a *Adapter) stampUpdateTurnIdentity(event *AgentEvent, promptGeneration uint64) {
	if event == nil || event.SettledToolUpdate {
		return
	}
	if event.PromptGeneration == 0 && (isAsyncTurnContentEvent(*event) || isAsyncToolTerminal(*event)) {
		event.PromptGeneration = promptGeneration
	}
	if event.SessionID == "" || event.ProtocolMessageID != "" || event.PromptGeneration != 0 {
		return
	}
	if event.Type != streams.EventTypeMessageChunk && event.Type != streams.EventTypeReasoning {
		return
	}
	if a.currentPromptTurn() != nil {
		return
	}
	a.asyncTurnMu.Lock()
	defer a.asyncTurnMu.Unlock()
	finalizer := a.asyncTurnFinalizerLocked(event.SessionID)
	if event.ParentToolCallID != "" {
		if finalizer.childMessageIDs == nil {
			finalizer.childMessageIDs = make(map[string]string)
		}
		messageID := finalizer.childMessageIDs[event.ParentToolCallID]
		if messageID == "" {
			messageID = "native-async-child-" + uuid.NewString()
			finalizer.childMessageIDs[event.ParentToolCallID] = messageID
		}
		event.ProtocolMessageID = messageID
		return
	}
	if finalizer.messageID == "" {
		finalizer.messageID = "native-async-" + uuid.NewString()
	}
	event.ProtocolMessageID = finalizer.messageID
}

// currentNativeBinding captures the provider-owned session generation under
// the mutation guard. Launch retirement compares it before deleting a call.
func (a *Adapter) currentNativeBinding() (string, uint64) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.sessionID, a.nativeGeneration
}

func (a *Adapter) asyncTurnFinalizerLocked(sessionID string) *asyncTurnFinalizer {
	finalizer := a.asyncTurnFinalizers[sessionID]
	if finalizer == nil {
		finalizer = &asyncTurnFinalizer{
			activeTools: make(map[string]struct{}),
			launches:    make(map[string]asyncLaunchRetirement),
		}
		a.asyncTurnFinalizers[sessionID] = finalizer
	}
	return finalizer
}

func (a *Adapter) maybeScheduleAsyncTurnComplete(event AgentEvent) {
	if event.PromptGeneration != 0 || event.SessionID == "" ||
		(!isAsyncTurnContentEvent(event) && !isAsyncToolTerminal(event)) {
		return
	}
	// A tool update for an untracked or retired call can be late output from a
	// cancelled command. It still belongs in history, but it must not start or
	// advance an agent-started turn finalizer.
	if event.SettledToolUpdate {
		return
	}
	// A status-less tool update can reach this finalizer for a tool the adapter
	// has already retired: Claude's PostToolUse hook publishes a metadata-only
	// tool_call_update with no later terminal frame. It still counts as prompt
	// content for turn attribution, but it must not create or extend an
	// agent-started turn.
	if event.Type == streams.EventTypeToolUpdate && (event.ToolStatus == "" || event.ToolStatusMissing) {
		return
	}
	if promptTurn := a.currentPromptTurn(); promptTurn != nil && promptTurn.promptGeneration != 0 {
		// A numbered prompt owns the turn. A queued generation-zero launch can
		// finish after a successor prompt took over: publish the launch first
		// (the caller already did), then retire the unverified call so it cannot
		// fence the new prompt.
		a.retireUnverifiedLaunchAfterPromptTakeover(event)
		return
	}

	delay := currentAsyncTurnCompleteIdle()
	nativeSessionID, nativeGeneration := a.currentNativeBinding()
	a.asyncTurnMu.Lock()
	defer a.asyncTurnMu.Unlock()
	finalizer := a.asyncTurnFinalizers[event.SessionID]
	if isAsyncToolTerminal(event) {
		if finalizer == nil {
			return
		}
		_, tracked := finalizer.activeTools[event.ToolCallID]
		if !tracked && !isCompletedUnverifiedDetachedShell(event) {
			return
		}
	}
	if finalizer == nil {
		finalizer = a.asyncTurnFinalizerLocked(event.SessionID)
	}
	mainActivity := isAsyncMainTurnActivity(event)
	if mainActivity {
		finalizer.mainActivity = true
	}
	finalizer.trackTool(event)
	finalizer.trackLaunch(event, nativeSessionID, nativeGeneration)
	if !mainActivity && finalizer.mainActivity && finalizer.timer != nil {
		return
	}
	finalizer.seq++
	seq := finalizer.seq
	finalizer.promptEpoch = a.asyncTurnEpochs[event.SessionID]
	promptEpoch := finalizer.promptEpoch
	finalizer.nativeSessionID = nativeSessionID
	finalizer.nativeGeneration = nativeGeneration
	finalizer.nativeBound = true
	finalizer.recheckUsed = false
	if finalizer.timer != nil {
		finalizer.timer.Stop()
		finalizer.timer = nil
	}
	// Silence is not completion while a foreground tool is known to be active.
	// Keep its finalizer until terminal evidence or a real prompt boundary.
	if len(finalizer.activeTools) != 0 {
		return
	}
	// time.AfterFunc goroutines are not tracked by workerWg. A timer that fires
	// concurrently with Close may call emitAsyncTurnComplete after
	// cancelAllAsyncTurnCompletes returns; the path is safe because sendUpdate
	// checks a.closed and syncNotifQueue respects lifetimeCtx.
	finalizer.timer = time.AfterFunc(delay, func() {
		a.emitAsyncTurnComplete(event.SessionID, seq, promptEpoch)
	})
}

func isAsyncToolTerminal(event AgentEvent) bool {
	if event.Type != streams.EventTypeToolCall && event.Type != streams.EventTypeToolUpdate {
		return false
	}
	switch event.ToolStatus {
	case toolStatusComplete, toolStatusError, toolStatusCancelled:
		return true
	default:
		return false
	}
}

func (f *asyncTurnFinalizer) trackTool(event AgentEvent) {
	if (event.Type != streams.EventTypeToolCall && event.Type != streams.EventTypeToolUpdate) || event.ToolCallID == "" {
		return
	}
	// Only evidence of foreground activity makes a tool active. A status-less
	// update neither activates a tool nor retires one that is already tracked.
	if event.Type == streams.EventTypeToolUpdate && (event.ToolStatus == "" || event.ToolStatusMissing) {
		return
	}
	if isAsyncToolTerminal(event) || event.ParentToolCallID != "" || event.NormalizedPayload.IsActiveBackgroundWork() {
		delete(f.activeTools, event.ToolCallID)
		return
	}
	f.activeTools[event.ToolCallID] = struct{}{}
}

// trackLaunch records a completed, unverified generation-zero launch so the
// automatic finalizer can retire its adapter tracking at the same boundary as
// its synthetic turn completion. Prompt-owned launches keep their own cleanup.
func (f *asyncTurnFinalizer) trackLaunch(event AgentEvent, nativeSessionID string, nativeGeneration uint64) {
	if f == nil || event.PromptGeneration != 0 || !isCompletedUnverifiedDetachedShell(event) {
		return
	}
	if f.launches == nil {
		f.launches = make(map[string]asyncLaunchRetirement)
	}
	f.launches[event.ToolCallID] = asyncLaunchRetirement{
		SessionID:        event.SessionID,
		NativeSessionID:  nativeSessionID,
		NativeGeneration: nativeGeneration,
		ToolCallID:       event.ToolCallID,
		WorkID:           event.NormalizedPayload.BackgroundWork().WorkID,
	}
}

func (f *asyncTurnFinalizer) takeLaunches() []asyncLaunchRetirement {
	if f == nil || len(f.launches) == 0 {
		return nil
	}
	launches := make([]asyncLaunchRetirement, 0, len(f.launches))
	for _, launch := range f.launches {
		launches = append(launches, launch)
	}
	f.launches = nil
	return launches
}

// isCompletedUnverifiedDetachedShell identifies the exact launch bookkeeping a
// provider cannot verify on this connection.
func isCompletedUnverifiedDetachedShell(event AgentEvent) bool {
	if event.ToolCallID == "" || !isAsyncToolTerminal(event) {
		return false
	}
	payload := event.NormalizedPayload
	if payload == nil || payload.Kind() != streams.ToolKindShellExec {
		return false
	}
	work := payload.BackgroundWork()
	return work != nil &&
		work.Kind == streams.BackgroundWorkKindShell &&
		work.Detached &&
		work.Unverified &&
		!work.Ended
}

// noteAsyncTurnProviderBoundary applies the provider's explicit end-of-turn
// boundary to an agent-started turn. A usage_update whose origin names a human
// or task-notification turn arrives after that turn's last provider frame, so it
// retires any tool the finalizer still believes is active and arms the ordinary
// idle timer. A prompt-owned turn has its own completion path and is untouched.
func (a *Adapter) noteAsyncTurnProviderBoundary(sessionID string) {
	if sessionID == "" {
		return
	}
	if promptTurn := a.currentPromptTurn(); promptTurn != nil && promptTurn.promptGeneration != 0 {
		return
	}
	delay := currentAsyncTurnCompleteIdle()
	nativeSessionID, nativeGeneration := a.currentNativeBinding()
	a.asyncTurnMu.Lock()
	defer a.asyncTurnMu.Unlock()
	finalizer := a.asyncTurnFinalizers[sessionID]
	if finalizer == nil {
		return
	}
	finalizer.mainActivity = true
	clear(finalizer.activeTools)
	finalizer.seq++
	seq := finalizer.seq
	finalizer.promptEpoch = a.asyncTurnEpochs[sessionID]
	promptEpoch := finalizer.promptEpoch
	finalizer.nativeSessionID = nativeSessionID
	finalizer.nativeGeneration = nativeGeneration
	finalizer.nativeBound = true
	finalizer.recheckUsed = false
	if finalizer.timer != nil {
		finalizer.timer.Stop()
	}
	finalizer.timer = time.AfterFunc(delay, func() {
		a.emitAsyncTurnComplete(sessionID, seq, promptEpoch)
	})
}

func (a *Adapter) emitAsyncTurnComplete(sessionID string, seq uint64, promptEpoch uint64) {
	// Fast-path stale timers before the more expensive notification-queue drain.
	// emitCurrentAsyncTurnComplete below is still the authoritative emit gate.
	if !a.isCurrentAsyncTurnFinalizer(sessionID, seq, promptEpoch) {
		return
	}
	if a.holdAsyncTurnForPrompt(sessionID, seq, promptEpoch) {
		return
	}

	if !a.syncNotifQueue() {
		return
	}

	if a.holdAsyncTurnForPrompt(sessionID, seq, promptEpoch) {
		return
	}
	a.emitCurrentAsyncTurnComplete(sessionID, seq, promptEpoch)
}

// holdAsyncTurnForPrompt prevents a generation-zero completion from closing a
// pending prompt. A synthetic ScheduleWakeup prompt shares generation zero, so
// an in-flight cancellation gets one bounded recheck at the next idle deadline.
func (a *Adapter) holdAsyncTurnForPrompt(sessionID string, seq uint64, promptEpoch uint64) bool {
	turn := a.currentPromptTurn()
	if turn == nil {
		return false
	}
	if turn.promptGeneration == 0 && a.armAsyncTurnRecheck(sessionID, seq, promptEpoch) {
		return true
	}
	a.consumeAsyncTurnFinalizer(sessionID, seq, promptEpoch)
	return true
}

func (a *Adapter) armAsyncTurnRecheck(sessionID string, seq uint64, promptEpoch uint64) bool {
	nativeSessionID, nativeGeneration := a.currentNativeBinding()
	a.asyncTurnMu.Lock()
	defer a.asyncTurnMu.Unlock()
	finalizer := a.asyncTurnFinalizers[sessionID]
	if !a.asyncTurnFinalizerMatchesLocked(finalizer, sessionID, seq, promptEpoch) {
		return false
	}
	if finalizer.nativeBound && (finalizer.nativeSessionID != nativeSessionID ||
		finalizer.nativeGeneration != nativeGeneration) {
		return false
	}
	if finalizer.recheckUsed || len(finalizer.activeTools) != 0 {
		return false
	}
	finalizer.recheckUsed = true
	if finalizer.timer != nil {
		finalizer.timer.Stop()
	}
	delay := currentAsyncTurnCompleteIdle()
	finalizer.timer = time.AfterFunc(delay, func() {
		a.emitAsyncTurnComplete(sessionID, seq, promptEpoch)
	})
	return true
}

func (a *Adapter) asyncTurnFinalizerMatchesLocked(
	finalizer *asyncTurnFinalizer,
	sessionID string,
	seq, promptEpoch uint64,
) bool {
	return finalizer != nil &&
		finalizer.seq == seq &&
		finalizer.promptEpoch == promptEpoch &&
		a.asyncTurnEpochs[sessionID] == promptEpoch
}

func (a *Adapter) isCurrentAsyncTurnFinalizer(sessionID string, seq uint64, promptEpoch uint64) bool {
	nativeSessionID, nativeGeneration := a.currentNativeBinding()
	a.asyncTurnMu.Lock()
	defer a.asyncTurnMu.Unlock()
	finalizer := a.asyncTurnFinalizers[sessionID]
	if !a.asyncTurnFinalizerMatchesLocked(finalizer, sessionID, seq, promptEpoch) {
		return false
	}
	return !finalizer.nativeBound ||
		(finalizer.nativeSessionID == nativeSessionID && finalizer.nativeGeneration == nativeGeneration)
}

func (a *Adapter) consumeAsyncTurnFinalizer(sessionID string, seq uint64, promptEpoch uint64) bool {
	a.asyncTurnMu.Lock()
	finalizer := a.asyncTurnFinalizers[sessionID]
	if finalizer == nil ||
		finalizer.seq != seq ||
		finalizer.promptEpoch != promptEpoch ||
		a.asyncTurnEpochs[sessionID] != promptEpoch {
		a.asyncTurnMu.Unlock()
		return false
	}
	launches := finalizer.takeLaunches()
	delete(a.asyncTurnFinalizers, sessionID)
	a.asyncTurnMu.Unlock()
	a.retireUnverifiedOpenCodeBackgroundLaunches(launches)
	return true
}

func (a *Adapter) emitCurrentAsyncTurnComplete(sessionID string, seq uint64, promptEpoch uint64) {
	nativeSessionID, nativeGeneration := a.currentNativeBinding()
	a.asyncTurnMu.Lock()
	defer a.asyncTurnMu.Unlock()
	finalizer := a.asyncTurnFinalizers[sessionID]
	if !a.asyncTurnFinalizerMatchesLocked(finalizer, sessionID, seq, promptEpoch) ||
		len(finalizer.activeTools) != 0 {
		return
	}
	if finalizer.nativeBound && (finalizer.nativeSessionID != nativeSessionID ||
		finalizer.nativeGeneration != nativeGeneration) {
		delete(a.asyncTurnFinalizers, sessionID)
		return
	}
	launches := finalizer.takeLaunches()
	delete(a.asyncTurnFinalizers, sessionID)

	// Automatic cleanup precedes the accepted synthetic completion. Holding
	// the epoch lock through both keeps prompt takeover ordered after them.
	a.retireUnverifiedOpenCodeBackgroundLaunches(launches)
	a.logger.Info("emitting synthetic complete event for idle async ACP turn",
		zap.String("session_id", sessionID),
		zap.Duration("idle", currentAsyncTurnCompleteIdle()))
	a.sendUpdate(AgentEvent{
		Type:      streams.EventTypeComplete,
		SessionID: sessionID,
		Data: map[string]any{
			"stop_reason":                         stopReasonEndTurn,
			"synthetic":                           true,
			streams.AgentEventDataSyntheticReason: streams.SyntheticReasonAsyncTurnIdle,
		},
	})
}

func (a *Adapter) beginPromptTurn(sessionID string) {
	a.asyncTurnMu.Lock()
	a.asyncTurnEpochs[sessionID]++
	launches := a.cancelAsyncTurnCompleteLocked(sessionID)
	startedAt := time.Now()
	a.turnStartedAt[sessionID] = startedAt
	if _, recorded := a.providerSettlementStartedAt[sessionID]; !recorded {
		a.providerSettlementStartedAt[sessionID] = startedAt
	}
	a.asyncTurnMu.Unlock()
	a.retireUnverifiedOpenCodeBackgroundLaunches(launches)

	// D3: this is the single turn boundary for the whole feature, fired on
	// both a human prompt and a synthetic ScheduleWakeup self-resume — the
	// caller never distinguishes them here. The backend clears its
	// background-launch attestation on this event.
	a.syncNotifQueueThenBounded(a.lifetimeCtx, cancelQueueDrainTimeout, func() {
		a.sendUpdate(AgentEvent{
			Type:      streams.EventTypeTurnStarted,
			SessionID: sessionID,
		})
	})
}

// RecordedTurnStart returns the time agentctl last dispatched session/prompt
// for sessionID, and whether one has been recorded at all. The
// background-workload liveness probe compares descendant process start times
// against this value; both are read on this host in this process's clock, so
// no timestamp needs to cross the process boundary.
func (a *Adapter) RecordedTurnStart(sessionID string) (time.Time, bool) {
	a.asyncTurnMu.Lock()
	defer a.asyncTurnMu.Unlock()
	t, ok := a.turnStartedAt[sessionID]
	return t, ok
}

func (a *Adapter) cancelAsyncTurnComplete(sessionID string) {
	a.asyncTurnMu.Lock()
	launches := a.cancelAsyncTurnCompleteLocked(sessionID)
	a.asyncTurnMu.Unlock()
	a.retireUnverifiedOpenCodeBackgroundLaunches(launches)
}

func (a *Adapter) cancelAsyncTurnCompleteLocked(sessionID string) []asyncLaunchRetirement {
	finalizer := a.asyncTurnFinalizers[sessionID]
	if finalizer == nil {
		return nil
	}
	if finalizer.timer != nil {
		finalizer.timer.Stop()
	}
	launches := finalizer.takeLaunches()
	delete(a.asyncTurnFinalizers, sessionID)
	return launches
}

func (a *Adapter) cancelAllAsyncTurnCompletes() {
	a.asyncTurnMu.Lock()
	var retirements []asyncLaunchRetirement
	for sessionID, finalizer := range a.asyncTurnFinalizers {
		if finalizer.timer != nil {
			finalizer.timer.Stop()
		}
		retirements = append(retirements, finalizer.takeLaunches()...)
		delete(a.asyncTurnFinalizers, sessionID)
	}
	for sessionID := range a.asyncTurnEpochs {
		delete(a.asyncTurnEpochs, sessionID)
	}
	for sessionID := range a.turnStartedAt {
		delete(a.turnStartedAt, sessionID)
	}
	a.asyncTurnMu.Unlock()
	a.retireUnverifiedOpenCodeBackgroundLaunches(retirements)
}
