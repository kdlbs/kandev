package acp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"go.uber.org/zap"
)

const (
	acpUSDCurrency                      = "USD"
	acpAssistantRole                    = "assistant"
	acpUserRole                         = "user"
	availableCommandKindSkill           = "skill"
	codexPlanCommandName                = "plan"
	codexSetConfigOptionActionKind      = "setConfigOption"
	codexCollaborationModeConfigID      = "collaboration_mode"
	codexPlanModeValue                  = "plan"
	codexDefaultModeValue               = "default"
	codexPlanModePresentation           = "state"
	normalizedSetConfigOptionActionKind = "set_config_option"
)

// notifWork is the item type carried on notifQueue. notif is populated for a
// real SDK notification (the common case); sync identifies a barrier and may
// carry afterBarrier state finalization. The worker closes sync after the
// callback, releasing the waiter once everything queued ahead has completed.
//
// weight is the encoded-byte charge held in notifBytes for this item. Barrier,
// Cursor child, and Copilot native items carry zero weight; Grok extension
// notifications carry their encoded size like standard notifications.
type notifWork struct {
	notif            acp.SessionNotification
	cursorChild      *cursorChildFrame
	openCodeChild    *openCodeChildNotification
	grokNotification *grokSessionNotification
	native           *decodedCopilotNativeEvent
	sync             chan struct{}
	afterBarrier     func()
	promptGeneration uint64
	noticeBinding    noticeBindingSnapshot
	receivedAt       time.Time
	weight           int64
}

// noticeBindingSnapshot is the binding phase a notice observed when it entered
// notifQueue. Processing must use this snapshot as the notice's origin: a
// warning queued before a restore opened its binding cannot become evidence for
// that restore merely because the worker ran later.
type noticeBindingSnapshot struct {
	staged bool
	origin string
}

// enqueueACPUpdate is the SDK-facing notification handler. It charges the
// notification's encoded size, pushes the work onto notifQueue, and returns.
// The actual conversion and downstream delivery run on runUpdateWorker.
//
// Admission never drops. It blocks while the encoded-byte budget is exhausted
// or the 4096-slot queue is full, so a slow consumer slows the provider instead
// of losing transcript content. Either wait ends when Close cancels
// lifetimeCtx. encodedBytes is the SDK-reported params size, capped at the
// adapter budget so one oversized notification can still enter alone; the
// worker releases the charge after handleACPUpdate.
func (a *Adapter) enqueueACPUpdate(n acp.SessionNotification, encodedBytes int) {
	receivedAt := time.Now()
	noticeBinding := noticeBindingSnapshot{}
	if a.notificationNeedsNoticeBinding(n) {
		noticeBinding = a.captureNoticeBindingSnapshot()
	}
	a.admitNotifWork(notifWork{
		notif:            n,
		promptGeneration: a.currentPromptGeneration(),
		noticeBinding:    noticeBinding,
		receivedAt:       receivedAt,
		weight:           a.chargeableNotificationBytes(encodedBytes),
	})
}

// admitNotifWork puts work on notifQueue in arrival order. The admission lock
// covers the byte wait, so a barrier cannot pass an update received before it.
func (a *Adapter) admitNotifWork(work notifWork) bool {
	a.notifAdmissionMu.Lock()
	defer a.notifAdmissionMu.Unlock()
	if !a.acquireNotificationBytes(work.weight) {
		return false
	}
	select {
	case <-a.lifetimeCtx.Done():
		a.releaseNotificationBytes(work.weight)
		return false
	case a.notifQueue <- work:
		return true
	}
}

// notificationNeedsNoticeBinding reports whether this notification can route
// through the session-notice path, either as a standard ACP notice or as
// Copilot's text fallback. Other notifications stay off the notice lock path.
func (a *Adapter) notificationNeedsNoticeBinding(n acp.SessionNotification) bool {
	if n.Update.Notice != nil {
		return true
	}
	return a.agentID == copilotAgentID && n.Update.AgentMessageChunk != nil
}

// captureNoticeBindingSnapshot records the binding phase before a notice is
// queued. It runs on the SDK receive goroutine, so it only takes the short
// state read lock before returning to the queue.
func (a *Adapter) captureNoticeBindingSnapshot() noticeBindingSnapshot {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if !a.sessionCreationPending && !a.bindingCopilotNative {
		return noticeBindingSnapshot{}
	}
	return noticeBindingSnapshot{staged: true, origin: a.bindingStartupNoticeOrigin}
}

// chargeableNotificationBytes caps the charge for one notification at the
// adapter budget. An empty budget disables the bound for directly built
// Adapters that did not go through NewAdapter.
func (a *Adapter) chargeableNotificationBytes(encodedBytes int) int64 {
	if a.notifBytes == nil || a.notifBudgetBytes <= 0 {
		return 0
	}
	return min(int64(max(encodedBytes, 0)), a.notifBudgetBytes)
}

// acquireNotificationBytes charges weight before queue admission, waiting for
// the worker while the budget is exhausted. It reports false when the adapter
// is shutting down, in which case the caller must not enqueue.
func (a *Adapter) acquireNotificationBytes(weight int64) bool {
	if weight <= 0 {
		return a.lifetimeCtx == nil || a.lifetimeCtx.Err() == nil
	}
	if a.notifBytes.TryAcquire(weight) {
		return true
	}
	a.warnNotificationBytePause()
	if err := a.notifBytes.Acquire(a.lifetimeCtx, weight); err != nil {
		return false
	}
	return true
}

// releaseNotificationBytes returns a charge taken by acquireNotificationBytes.
func (a *Adapter) releaseNotificationBytes(weight int64) {
	if weight <= 0 || a.notifBytes == nil {
		return
	}
	a.notifBytes.Release(weight)
}

// warnNotificationBytePause reports a paused SDK reader at most once per
// interval per adapter. The read pause itself is expected backpressure; the
// warning tells an operator that provider output exceeded what preparation
// could keep up with.
func (a *Adapter) warnNotificationBytePause() {
	if hook := a.onNotificationBytePause; hook != nil {
		hook()
	}
	a.mu.Lock()
	now := time.Now()
	if !a.notifPauseWarnAt.IsZero() && now.Sub(a.notifPauseWarnAt) < notificationPauseWarnInterval {
		a.mu.Unlock()
		return
	}
	a.notifPauseWarnAt = now
	sessionID := a.sessionID
	a.mu.Unlock()

	a.logger.Warn("ACP notification byte budget reached; pausing provider read",
		zap.String("session_id", sessionID),
		zap.Int64("budget_bytes", a.notifBudgetBytes))
}

// notificationByteBudget returns the SDK receive budget for this adapter.
func (a *Adapter) notificationByteBudget() int64 {
	if a.notifBudgetBytes > 0 {
		return a.notifBudgetBytes
	}
	return acpNotifQueueBytes
}

// syncNotifQueue blocks until every notifWork enqueued before this call has
// been processed by the worker. It works by posting a barrier item onto the
// same FIFO queue and waiting for the worker to close it.
//
// Motivation: the worker is async, so after conn.Prompt() returns the final
// text chunks emitted by the agent right before the prompt response may
// still be sitting in notifQueue. If sendPrompt emits EventTypeComplete
// immediately, the downstream "turn complete" handler flushes the message
// buffer before those chunks land, the agent's text is dropped, and the
// turn persists as had_output=false. Calling this before the complete emit
// guarantees the chunks are delivered to updatesCh first.
//
// No caller-context honored: returning before the barrier closes would
// reintroduce the very race this primitive exists to prevent (sweeps and
// EventTypeComplete running while the worker still has queued frames).
// Only adapter shutdown via lifetimeCtx can release the wait early.
func (a *Adapter) syncNotifQueue() bool {
	return a.syncNotifQueueThen(nil)
}

// syncNotifQueueThen runs afterBarrier on the update worker at the FIFO
// barrier boundary. This is useful when state must be finalized after all
// preceding notifications but before the worker can process later ones.
func (a *Adapter) syncNotifQueueThen(afterBarrier func()) bool {
	ch := make(chan struct{})
	if !a.admitNotifWork(notifWork{sync: ch, afterBarrier: afterBarrier}) {
		return false
	}
	select {
	case <-a.lifetimeCtx.Done():
		return false
	case <-ch:
		return true
	}
}

func (a *Adapter) discardPendingSessionStartupWarnings() {
	a.mu.Lock()
	a.sessionCreationPending = false
	a.pendingSessionStartupWarnings = nil
	a.bindingStartupNoticeOrigin = ""
	a.clearCopilotSkillBudgetWarningEchoLocked()
	a.mu.Unlock()
}

// syncNotifQueueThenContext waits for a FIFO barrier until ctx ends. The
// barrier stays queued after an expired wait.
func (a *Adapter) syncNotifQueueThenContext(ctx context.Context, afterBarrier func()) error {
	done := make(chan bool, 1)
	go func() { done <- a.syncNotifQueueThen(afterBarrier) }()
	select {
	case reached := <-done:
		if !reached {
			return context.Canceled
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// syncNotifQueueThenBounded queues a FIFO barrier and waits only within the
// caller's deadline and timeout. If the wait expires, the barrier remains
// queued and afterBarrier still runs when the worker reaches it.
func (a *Adapter) syncNotifQueueThenBounded(
	ctx context.Context,
	timeout time.Duration,
	afterBarrier func(),
) bool {
	done := make(chan struct{})
	go func() {
		a.syncNotifQueueThen(afterBarrier)
		close(done)
	}()

	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	select {
	case <-done:
		return true
	case <-waitCtx.Done():
		return false
	}
}

// startUpdateWorker spawns the goroutine that drains notifQueue and calls
// handleACPUpdate for each notification. Called exactly once from
// NewAdapter so the queue always has a consumer for the adapter's
// lifetime — do not call again (a second invocation would Add(1) to
// workerWg and spawn a second reader, breaking the single-worker FIFO
// guarantee). Close waits for the worker to exit via workerWg before
// closing updatesCh.
func (a *Adapter) startUpdateWorker() {
	a.workerWg.Add(1)
	go a.runUpdateWorker()
}

// runUpdateWorker is the worker loop. It exits when lifetimeCtx is cancelled
// (by Close). A single worker preserves FIFO ordering across notifications,
// matching the SDK's own serial delivery contract.
func (a *Adapter) runUpdateWorker() {
	defer a.workerWg.Done()
	defer a.discardShellSnapshot()
	var snapshotTick <-chan time.Time
	if a.shellSnapshotTimer != nil {
		snapshotTick = a.shellSnapshotTimer.C
	}
	for {
		select {
		case <-a.lifetimeCtx.Done():
			return
		case <-snapshotTick:
			a.flushDueShellSnapshot()
		case item := <-a.notifQueue:
			a.processNotifWork(item)
		}
	}
}

// processNotifWork handles one queued item and releases its byte charge.
// Weighted items must release on every path, including early returns inside
// handleACPUpdate.
func (a *Adapter) processNotifWork(item notifWork) {
	a.openCodeChildDispatchMu.Lock()
	defer a.openCodeChildDispatchMu.Unlock()
	defer a.releaseNotificationBytes(item.weight)
	if item.sync != nil {
		a.flushShellSnapshot()
		if item.afterBarrier != nil && a.lifetimeCtx.Err() == nil {
			item.afterBarrier()
		}
		close(item.sync)
		return
	}
	if item.cursorChild != nil {
		a.observeCursorChild(*item.cursorChild, item.promptGeneration)
		return
	}
	if item.openCodeChild != nil {
		a.observeOpenCodeChildNotification(*item.openCodeChild)
		return
	}
	if item.grokNotification != nil {
		a.handleGrokSessionNotification(*item.grokNotification)
		return
	}
	if item.native != nil {
		a.handleCopilotNativeWork(*item.native)
		return
	}
	a.handleQueuedACPUpdate(item.notif, item.promptGeneration, item.noticeBinding, item.receivedAt)
}

// handleACPUpdate converts ACP SessionNotification to protocol-agnostic AgentEvent.
// Runs synchronously on the update worker goroutine; do not call from the SDK's
// notification path (use enqueueACPUpdate instead). Unit tests invoke this
// directly to exercise the conversion logic without spinning up the worker.
func (a *Adapter) handleACPUpdate(
	n acp.SessionNotification,
	promptGeneration uint64,
) {
	a.handleQueuedACPUpdate(n, promptGeneration, a.captureNoticeBindingSnapshot(), time.Now())
}

// handleQueuedACPUpdate uses the binding phase and the time captured when the
// notification entered the queue. Direct test callers capture them at call time.
//
//nolint:cyclop,gocognit,funlen,maintidx // Existing notification conversion branches; prompt identity adds no new conversion path.
func (a *Adapter) handleQueuedACPUpdate(
	n acp.SessionNotification,
	promptGeneration uint64,
	noticeBinding noticeBindingSnapshot,
	receivedAt time.Time,
) {
	sessionID := string(n.SessionId)
	if a.handleGrokChildNotification(n, promptGeneration) {
		return
	}
	if a.consumeCopilotSkillBudgetWarningEcho(sessionID, n.Update) {
		// The provider echoes an eligible native warning as assistant text. The
		// typed warning already owns this information.
		return
	}
	if n.Update.Notice != nil {
		a.handleACPNotice(n, noticeBinding)
		return
	}
	if a.agentID == openCodeAgentID && n.Update.SessionInfoUpdate != nil {
		info := *n.Update.SessionInfoUpdate
		info.Meta = openCodeSessionInfoMeta(info.Meta)
		n.Update.SessionInfoUpdate = &info
	}
	if a.agentID == cursorAgentID && a.ignoreCursorChildSession(sessionID) {
		return
	}
	startupWarning, isStartupWarning := codexMCPStartupWarningEvent(a.agentID, sessionID, n.Update.ToolCall)
	a.mu.Lock()
	if isStartupWarning && a.sessionCreationPending && !a.closed {
		a.pendingSessionStartupWarnings = append(a.pendingSessionStartupWarnings, *startupWarning)
		a.mu.Unlock()
		return
	}
	isLoading := a.isLoadingSession
	startupWarningOwned := !a.closed &&
		((isLoading && a.loadingSessionID == sessionID) || (!isLoading && a.sessionID == sessionID))
	liveSessionOwned := !a.closed && !isLoading && a.sessionID == sessionID
	a.mu.Unlock()
	if warning, ok := copilotManagedPluginsWarningEvent(a.agentID, sessionID, n.Update); ok && (liveSessionOwned || a.cfg.SessionNotices) {
		if a.cfg.SessionNotices {
			a.routeACPNotice(n, copilotConditionNotice(sessionID, streams.SessionNoticeManagedPlugins, ""), noticeBinding)
			return
		}
		a.logACPNotice(n, warning)
		a.sendUpdate(*warning)
		return
	}
	suppressed := a.dialect.suppresses(n)
	var copilotNotice string
	if !suppressed {
		copilotNotice = a.observeCopilotInterruptionUpdate(sessionID, n.Update, promptGeneration)
	} else if !isLoading && a.agentID == copilotAgentID {
		a.logger.Debug("suppressed Copilot organization plugin notice",
			zap.String("session_id", sessionID), zap.String("notice", n.Update.AgentMessageChunk.Content.Text.Text))
	}
	if isStartupWarning && !startupWarningOwned {
		startupWarning = nil
		if !isLoading {
			a.logger.Debug("ignoring Codex MCP startup report outside the bound session",
				zap.String("event_session_id", sessionID))
			return
		}
	}

	// Fast path during session/load: history-replay notifications can arrive as
	// a burst large enough to overflow the ACP SDK's 1024-deep notification
	// queue if the per-item handler is slow. Check the loading flag first and
	// skip json.Marshal + LogRawEvent for replay notifications we'd suppress
	// anyway. We still capture the Plan + Monitor state needed to reconcile
	// after replay.
	if isLoading && startupWarning == nil {
		u := n.Update
		// Capture the last Plan from replay so we can re-emit it after load completes.
		a.mu.Lock()
		if u.Plan != nil {
			a.loadReplayPlan = u.Plan
		}
		if a.agentID == cursorAgentID && u.ToolCall != nil {
			a.captureReplayCursorTodosLocked(sessionID, u.ToolCall.RawInput)
		}
		a.mu.Unlock()

		// Even though we suppress replay notifications from reaching clients,
		// reconstruct any in-progress Monitor registrations so the post-replay
		// sweep can mark them ended-on-restart. Without this, a session where
		// Monitor was running before agentctl died would keep showing a
		// "watching" card forever after resume.
		a.captureReplayMonitor(string(n.SessionId), u)

		// Suppress conversation history events during load.
		// AvailableCommandsUpdate is intentionally NOT suppressed — it may arrive
		// after the replay completes as a "ready" signal, and the frontend treats
		// the last one as authoritative (last-write-wins).
		if u.AgentMessageChunk != nil || u.UserMessageChunk != nil || u.AgentThoughtChunk != nil ||
			u.ToolCall != nil || u.ToolCallUpdate != nil ||
			u.CompactionUpdate != nil || u.CompactionSummaryChunk != nil ||
			u.Plan != nil || u.CurrentModeUpdate != nil || u.ConfigOptionUpdate != nil {
			return
		}
	}

	if !isLoading && a.routeOMPJobUpdate(sessionID, n, promptGeneration, receivedAt.UTC()) {
		return
	}
	if !isLoading && a.agentID == cursorAgentID {
		a.observeCursorBackgroundLaunch(sessionID, n.Update.ToolCallUpdate, promptGeneration)
	}
	if startupWarning == nil {
		a.observeContinuationSafety(n, promptGeneration)
		a.observeCapacityContinuation(n, promptGeneration)
	}
	if startupWarning != nil {
		rawData, _ := json.Marshal(n)
		if len(rawData) > 0 {
			shared.LogRawEvent(shared.ProtocolACP, a.agentID, sessionID, "session_notification", rawData)
		}
		shared.LogNormalizedEvent(shared.ProtocolACP, a.agentID, sessionID, startupWarning)
		shared.TraceProtocolEvent(a.getPromptTraceCtx(), shared.ProtocolACP, a.agentID,
			startupWarning.Type, rawData, startupWarning)
		a.sendUpdate(*startupWarning)
		return
	}

	// Marshal once for both debug logging and tracing.
	rawData, _ := json.Marshal(n)
	if len(rawData) > 0 {
		shared.LogRawEvent(shared.ProtocolACP, a.agentID, string(n.SessionId), "session_notification", rawData)
	}

	if n.Update.ConfigOptionUpdate != nil {
		a.observeConfigurationCommandOptions(
			sessionID,
			promptGeneration,
			convertACPConfigOptions(n.Update.ConfigOptionUpdate.ConfigOptions),
		)
	}
	if n.Update.CurrentModeUpdate != nil {
		a.observeConfigurationCommandMode(sessionID, promptGeneration, string(n.Update.CurrentModeUpdate.CurrentModeId))
	}
	handled := suppressed
	var cursorWatchEvent *AgentEvent
	if !suppressed {
		cursorWatchEvent = a.observeCursorShellWatch(sessionID, n.Update, promptGeneration)
		handled = handled || cursorWatchEvent != nil
	}
	var event, leadingEvent *AgentEvent
	var claudeResumeUpdate *AgentEvent
	if !suppressed {
		event = a.convertNotificationForGeneration(n, promptGeneration)
		if copilotNotice != "" && event != nil {
			if event.Data == nil {
				event.Data = make(map[string]any)
			}
			event.Data[streams.AgentEventDataCopilotInterruptionNotice] = copilotNotice
		}
		if a.copilotNativeActive.Load() && n.Update.UsageUpdate != nil &&
			event != nil && event.Type == streams.EventTypeContextWindow {
			// The native usage_info stream owns the Copilot gauge. The ordinary
			// mixed stream already updated accounting above; it must not emit a
			// competing parent/child context reading.
			event = nil
			handled = true
		}
		claudeResumeUpdate = a.claudeSubagentResumeEvent(n, promptGeneration)
		if a.observesResponseAttemptReset(promptGeneration, event) {
			leadingEvent = &AgentEvent{
				Type:             streams.EventTypeResponseAttemptReset,
				SessionID:        sessionID,
				PromptGeneration: promptGeneration,
			}
		}
		if event != nil && event.Type == streams.EventTypeSessionModels && n.Update.ConfigOptionUpdate != nil {
			leadingEvent = a.modeEventForConfigSnapshot(*event)
		}
		a.observeNativeRetry(event, promptGeneration, liveSessionOwned)
		if event != nil && (a.observeCodexProviderEvidence(promptGeneration, event) ||
			a.observeCursorRetriableEvidence(promptGeneration, event)) {
			// Suppress provider control/evidence chunks. The adapter emits one
			// normalized error after the prompt barrier instead.
			event = nil
			handled = true
		}
		if n.Update.UsageUpdate != nil {
			lifecycleEvent := usageLifecycleEvent(
				sessionID,
				n.Update.UsageUpdate.Meta,
				promptGeneration,
			)
			// An origin-bearing usage frame is the provider's explicit
			// end-of-turn boundary for an agent-started turn.
			if lifecycleEvent != nil {
				if a.agentID == claudeAgentID {
					lifecycleEvent.ProviderTurnEndEvidence = true
				}
				a.noteAsyncTurnProviderBoundary(sessionID)
			}
			// Generation zero identifies synthetic/legacy turns such as
			// ScheduleWakeup. They cannot transfer human prompt ownership, but
			// their foreground-idle activity event must still close the wakeup
			// cycle as it did before handoff support.
			if lifecycleEvent != nil &&
				lifecycleEvent.Type == streams.EventTypeForegroundIdle &&
				promptGeneration != 0 &&
				!a.supportsPromptHandoff() {
				lifecycleEvent = nil
			}
			if lifecycleEvent != nil {
				leadingEvent, event = event, lifecycleEvent
			}
		}
	}
	a.stampUpdateTurnIdentity(leadingEvent, promptGeneration)
	a.stampUpdateTurnIdentity(event, promptGeneration)
	a.stampSessionSettingsReports(sessionID, leadingEvent, event)
	if a.agentID == grokAgentID {
		a.trackGrokRootEvent(event)
	}
	if n.Update.ToolCallUpdate != nil {
		for _, controlUpdate := range a.codexControlCardUpdates(sessionID, n.Update.ToolCallUpdate) {
			a.stampUpdateTurnIdentity(&controlUpdate, promptGeneration)
			shared.LogNormalizedEvent(shared.ProtocolACP, a.agentID, sessionID, &controlUpdate)
			a.sendUpdate(controlUpdate)
		}
	}
	if claudeResumeUpdate != nil {
		a.stampUpdateTurnIdentity(claudeResumeUpdate, promptGeneration)
		shared.LogNormalizedEvent(shared.ProtocolACP, a.agentID, sessionID, claudeResumeUpdate)
		a.sendUpdate(*claudeResumeUpdate)
	}
	if cursorWatchEvent != nil {
		shared.LogNormalizedEvent(shared.ProtocolACP, a.agentID, sessionID, cursorWatchEvent)
		shared.TraceProtocolEvent(a.getPromptTraceCtx(), shared.ProtocolACP, a.agentID,
			cursorWatchEvent.Type, rawData, cursorWatchEvent)
		a.sendUpdate(*cursorWatchEvent)
	}
	if leadingEvent != nil && leadingEvent.Type == streams.EventTypeContextWindow {
		a.markNativeContextWindow(leadingEvent.SessionID, promptGeneration)
	}
	if event != nil && event.Type == streams.EventTypeContextWindow {
		a.markNativeContextWindow(event.SessionID, promptGeneration)
	}
	if leadingEvent != nil {
		shared.LogNormalizedEvent(shared.ProtocolACP, a.agentID, sessionID, leadingEvent)
		shared.TraceProtocolEvent(a.getPromptTraceCtx(), shared.ProtocolACP, a.agentID,
			leadingEvent.Type, rawData, leadingEvent)
		a.sendUpdate(*leadingEvent)
		a.maybeScheduleAsyncTurnComplete(*leadingEvent)
	}
	if event != nil {
		if event.Type == streams.EventTypeForegroundIdle &&
			a.markPromptHandoff(sessionID, event.PromptGeneration) {
			if event.Data == nil {
				event.Data = make(map[string]any)
			}
			event.Data[streams.AgentEventDataPromptHandoff] = true
		}
		shared.LogNormalizedEvent(shared.ProtocolACP, a.agentID, sessionID, event)
		shared.TraceProtocolEvent(a.getPromptTraceCtx(), shared.ProtocolACP, a.agentID,
			event.Type, rawData, event)
		event.ShellOutputEligible = shellOutputCompactEligible(n, event)
		if shellSnapshotEligible(n, event) {
			a.sendShellSnapshot(*event, promptGeneration)
		} else {
			a.sendUpdateWithQuotaNotice(*event, a.quotaNoticePrompt(*event, liveSessionOwned))
		}
		a.maybeScheduleAsyncTurnComplete(*event)
		for i := range event.TrailingEvents {
			a.sendUpdate(event.TrailingEvents[i])
		}
	} else if !handled {
		if updateJSON, err := json.Marshal(n.Update); err == nil {
			a.logger.Warn("unhandled ACP session notification",
				zap.String("session_id", sessionID),
				zap.String("update_json", string(updateJSON)))
		}
	}

	if !isLoading {
		if supplemental := a.emitDialectContextWindow(sessionID, n.Meta); supplemental != nil {
			shared.LogNormalizedEvent(shared.ProtocolACP, a.agentID, sessionID, supplemental)
		}
	}
}

func (a *Adapter) stampSessionSettingsReports(sessionID string, events ...*AgentEvent) {
	needsStamp := false
	for _, event := range events {
		if event != nil && event.SessionSettingsGeneration == 0 &&
			(event.Type == streams.EventTypeSessionMode || event.Type == streams.EventTypeSessionModels) {
			needsStamp = true
			break
		}
	}
	if !needsStamp {
		return
	}
	a.mu.Lock()
	if a.sessionID == sessionID && !a.closed {
		a.sessionSettingsGeneration++
		for _, event := range events {
			if event == nil || event.SessionSettingsGeneration != 0 ||
				(event.Type != streams.EventTypeSessionMode && event.Type != streams.EventTypeSessionModels) {
				continue
			}
			event.SessionSettingsPolicy = providerRestoredPolicy(a.sessionSettingsPolicy)
			event.SessionSettingsGeneration = a.sessionSettingsGeneration
		}
	}
	a.mu.Unlock()
}

func (a *Adapter) observesResponseAttemptReset(promptGeneration uint64, event *AgentEvent) bool {
	if event == nil || event.Type != streams.EventTypeSessionInfo || promptGeneration == 0 ||
		!a.dialect.resetsResponseAttempt(event.SessionMeta) {
		return false
	}
	turn := a.currentPromptTurn()
	return turn != nil && turn.promptGeneration == promptGeneration
}

func (a *Adapter) observeCursorRetriableEvidence(promptGeneration uint64, event *AgentEvent) bool {
	if a.agentID != acpcompat.CursorAgentID || event == nil || promptGeneration == 0 {
		return false
	}
	turn := a.currentPromptTurn()
	if turn == nil || turn.promptGeneration != promptGeneration {
		return false
	}
	if event.Type == streams.EventTypeMessageChunk && event.Role != acpUserRole &&
		isCursorRetriableStreamReset(event.Text) {
		sanitized := streams.SanitizeProviderMessage(event.Text)
		if sanitized == "" {
			sanitized = "Error: RetriableError: Provider error"
		}
		complete := streams.IsCompleteProviderDiagnostic(event.Text)
		turn.setCursorRetriable(sanitized, complete)
		return true
	}
	if cursorProviderProgress(event) {
		turn.clearCursorRetriable()
	}
	return false
}

func cursorProviderProgress(event *AgentEvent) bool {
	switch event.Type {
	case streams.EventTypeMessageChunk:
		return event.Role != acpUserRole && strings.TrimSpace(event.Text) != ""
	case streams.EventTypeReasoning:
		return strings.TrimSpace(event.ReasoningText) != ""
	case streams.EventTypeToolCall:
		return event.ToolCallID != ""
	default:
		return false
	}
}

func (a *Adapter) observeCodexProviderEvidence(promptGeneration uint64, event *AgentEvent) bool {
	if a.agentID != codexAgentID || event == nil || promptGeneration == 0 {
		return false
	}
	turn := a.currentPromptTurn()
	if turn == nil || turn.promptGeneration != promptGeneration {
		return false
	}
	if event.Type == streams.EventTypeMessageChunk && event.ProviderDiagnosticCandidate {
		classified := routingerr.Classify(routingerr.Input{
			Phase:      routingerr.PhasePromptSend,
			ProviderID: codexAgentID,
			Stderr:     event.Text,
		})
		if classified.Code == routingerr.CodeQuotaLimited &&
			classified.Confidence == routingerr.ConfHigh && classified.FallbackAllowed {
			message := streams.SanitizeProviderMessage(event.Text)
			if message != "" {
				providerError := streams.ProviderError{
					Source:     streams.ProviderErrorSourceCodexACP,
					ProviderID: codexAgentID,
					Message:    message,
					OccurredAt: time.Now().UTC(),
					ResetAt:    classified.ResetHint,
				}
				turn.observeCodexUsageLimit(providerError)
			}
		}
	}
	systemError := event.Type == streams.EventTypeSessionInfo && codexSystemErrorMeta(event.SessionMeta)
	capacity := event.Type == streams.EventTypeMessageChunk && codexModelCapacityMessage(event.Text)
	if !systemError && !capacity {
		return false
	}
	wasSystemError := turn.hasCodexSystemError()
	turn.observeCodexEvidence(systemError, capacity)
	return capacity && (systemError || wasSystemError)
}

// emitDialectContextWindow derives an agent-specific context sample while
// holding the same lock that protects the active session/model -- this keeps
// a model switch from interleaving between size selection and event
// delivery -- then delivers it after releasing that lock.
//
// This is a COVERED site (AC-EXECUTORS-SURVIVAL-001.5/.6): delivery uses the
// existing sendUpdate helper, which blocks rather than drops when updatesCh is
// full and is cancelable via lifetimeCtx/closedCh on adapter shutdown -- it
// was already built for exactly this purpose (see its doc comment) and is
// already used by sibling sites in this package (e.g. SetMode), so no new
// primitive is needed here. sendUpdate must not be called while a.mu is held:
// Close() acquires a.mu as its first act before cancelling lifetimeCtx, so
// parking under the lock (the old sendUpdateLocked behavior this replaces)
// would deadlock Close against this very send.
func (a *Adapter) emitDialectContextWindow(sessionID string, meta map[string]any) *AgentEvent {
	a.mu.Lock()
	if a.closed || sessionID != a.sessionID {
		a.mu.Unlock()
		return nil
	}
	sample, ok := a.dialect.contextSample(meta, a.availableModels, a.availableConfigOptions)
	if !ok || a.contextSamples[sessionID] == sample {
		a.mu.Unlock()
		return nil
	}
	remaining := max(sample.size-sample.used, 0)
	event := AgentEvent{
		Type:                   streams.EventTypeContextWindow,
		SessionID:              sessionID,
		ContextWindowSize:      sample.size,
		ContextWindowUsed:      sample.used,
		ContextWindowRemaining: remaining,
		ContextEfficiency:      float64(sample.used) / float64(sample.size) * 100,
	}
	a.contextSamples[sessionID] = sample
	a.mu.Unlock()
	a.markNativeContextWindow(sessionID, a.currentPromptGeneration())
	a.sendUpdate(event)
	return &event
}

// convertNotification converts an ACP SessionNotification to an AgentEvent.
func (a *Adapter) convertNotification(n acp.SessionNotification) *AgentEvent {
	return a.convertNotificationForGeneration(n, a.currentPromptGeneration())
}

func (a *Adapter) convertNotificationForGeneration(n acp.SessionNotification, promptGeneration uint64) *AgentEvent {
	if event, handled := a.convertACPContentNotification(n, promptGeneration); handled {
		return event
	}
	event, _ := a.convertACPSessionNotification(n)
	return event
}

func (a *Adapter) convertACPContentNotification(
	n acp.SessionNotification,
	promptGeneration uint64,
) (*AgentEvent, bool) {
	u := n.Update
	sessionID := string(n.SessionId)

	switch {
	case u.AgentMessageChunk != nil:
		event := a.convertMessageChunkWithProtocolID(
			sessionID,
			u.AgentMessageChunk.Content,
			acpAssistantRole,
			derefStr(u.AgentMessageChunk.MessageId),
		)
		if event != nil {
			event.ParentToolCallID = parentToolUseID(u.AgentMessageChunk.Meta)
		}
		return event, true

	case u.UserMessageChunk != nil:
		return a.convertMessageChunkWithProtocolID(
			sessionID,
			u.UserMessageChunk.Content,
			acpUserRole,
			derefStr(u.UserMessageChunk.MessageId),
		), true

	case u.AgentThoughtChunk != nil:
		if u.AgentThoughtChunk.Content.Text != nil {
			return &AgentEvent{
				Type:              streams.EventTypeReasoning,
				SessionID:         sessionID,
				ProtocolMessageID: derefStr(u.AgentThoughtChunk.MessageId),
				ReasoningText:     u.AgentThoughtChunk.Content.Text.Text,
				ParentToolCallID:  parentToolUseID(u.AgentThoughtChunk.Meta),
			}, true
		}
		return nil, true

	case u.ToolCall != nil:
		return a.convertToolCallUpdateForGeneration(sessionID, u.ToolCall, promptGeneration), true

	case u.ToolCallUpdate != nil:
		return a.convertToolCallResultUpdateForGeneration(sessionID, u.ToolCallUpdate, promptGeneration), true

	case u.CompactionUpdate != nil:
		return a.convertCompactionUpdate(sessionID, u.CompactionUpdate), true

	case u.CompactionSummaryChunk != nil:
		return a.convertCompactionSummaryChunk(sessionID, u.CompactionSummaryChunk), true
	}
	return nil, false
}

func (a *Adapter) convertACPSessionNotification(n acp.SessionNotification) (*AgentEvent, bool) {
	u := n.Update
	sessionID := string(n.SessionId)

	switch {
	case u.Plan != nil:
		entries := make([]PlanEntry, len(u.Plan.Entries))
		for i, e := range u.Plan.Entries {
			entries[i] = PlanEntry{
				Description: e.Content,
				Status:      string(e.Status),
				Priority:    string(e.Priority),
			}
		}
		return &AgentEvent{
			Type:        streams.EventTypePlan,
			SessionID:   sessionID,
			PlanEntries: entries,
		}, true

	case u.AvailableCommandsUpdate != nil:
		return a.convertAvailableCommands(sessionID, u.AvailableCommandsUpdate), true

	case u.CurrentModeUpdate != nil:
		if !a.noteCurrentMode(sessionID, string(u.CurrentModeUpdate.CurrentModeId)) {
			return nil, true
		}
		return &AgentEvent{
			Type:          streams.EventTypeSessionMode,
			SessionID:     sessionID,
			CurrentModeID: string(u.CurrentModeUpdate.CurrentModeId),
		}, true

	case u.ConfigOptionUpdate != nil:
		configOptions := convertACPConfigOptions(u.ConfigOptionUpdate.ConfigOptions)
		if len(configOptions) > 0 || a.agentID == acpcompat.PiAgentID {
			// Refresh the cached config options so emitSetModelEvent
			// (called from SetModel) doesn't reuse the stale snapshot from
			// session/new. Include the cached available models so the event
			// doesn't overwrite the model list set during session init.
			a.mu.Lock()
			if a.sessionID != sessionID || a.closed {
				a.mu.Unlock()
				return nil, true
			}
			cachedModels := a.availableModels
			a.availableConfigOptions = configOptions
			a.clearUnknownThinkingModeLocked(configOptions)
			if modes, found := a.sessionModesFromConfig(configOptions); found {
				a.availableModes = modes
			}
			a.noteConfigModeSnapshotLocked(sessionID, a.currentModeFromConfig(configOptions), false)
			a.sessionSettingsGeneration++
			event := &AgentEvent{
				Type:                      streams.EventTypeSessionModels,
				SessionID:                 sessionID,
				CurrentModelID:            currentModelFromConfig(configOptions),
				SessionModels:             convertSessionModels(cachedModels),
				ConfigOptions:             configOptions,
				SessionSettingsPolicy:     providerRestoredPolicy(a.sessionSettingsPolicy),
				SessionSettingsGeneration: a.sessionSettingsGeneration,
				Data:                      map[string]any{streams.ConfigOptionsSourceKey: streams.ConfigOptionsSourceProviderUpdate},
			}
			a.stampModelCatalogLocked(event, u.ConfigOptionUpdate.ConfigOptions, "")
			a.mu.Unlock()
			return event, true
		}
		return nil, true

	case u.SessionInfoUpdate != nil:
		return &AgentEvent{
			Type:               streams.EventTypeSessionInfo,
			SessionID:          sessionID,
			SessionTitle:       derefStr(u.SessionInfoUpdate.Title),
			TaskTitleCandidate: a.taskTitleCandidate(derefStr(u.SessionInfoUpdate.Title)),
			SessionUpdatedAt:   derefStr(u.SessionInfoUpdate.UpdatedAt),
			SessionMeta:        a.sessionInfoMeta(sessionID, u.SessionInfoUpdate.Meta),
		}, true

	case u.UsageUpdate != nil:
		return a.convertUsageUpdate(sessionID, u.UsageUpdate), true
	}

	return nil, false
}

// usageTracker carries the latest cumulative ACP usage sample and the sample
// consumed at the previous prompt boundary. `used` is current context
// occupancy, so its nonnegative growth is only an estimate of turn input. Cost
// is cumulative session cost and is converted to a true per-turn delta.
type usageTracker struct {
	latestUsed           int64
	consumedUsed         int64
	latestCostSubcents   int64
	consumedCostSubcents int64
	costObserved         bool
	latestCostSample     bool
	costCurrency         string
	baselineCostPresent  bool
	baselineCostSubcents int64
	restored             bool
	// maxSize is the largest context-window size reported for this session.
	// claude-acp's default model emits a 200K turn-start frame and a 1M
	// turn-end frame; sticky-max prevents the stale 200K from shrinking
	// the displayed window after the authoritative 1M frame lands.
	maxSize int64
}

// ensureUsageTracker returns the per-session usage tracker, creating it if
// needed. Callers must hold a.mu (write lock).
func (a *Adapter) ensureUsageTracker(sessionID string) *usageTracker {
	tr := a.usageBySession[sessionID]
	if tr == nil {
		tr = &usageTracker{}
		a.usageBySession[sessionID] = tr
	}
	return tr
}

func (a *Adapter) usageCounterIdentity(sessionID, currency string) (string, string, bool) {
	if a == nil || a.cfg == nil || strings.TrimSpace(sessionID) == "" {
		return "", "", false
	}
	account := strings.TrimSpace(a.cfg.UsageAccountID)
	epoch := strings.TrimSpace(a.cfg.UsageCounterEpoch)
	if account == "" || epoch == "" {
		return "", "", false
	}
	if strings.TrimSpace(currency) == "" {
		currency = acpUSDCurrency
	}
	return fmt.Sprintf("%s:acct:%s:acp:%s:epoch:%s:usd_cost:%s", a.agentID, account, sessionID, epoch, currency), epoch, true
}

func (a *Adapter) usageCounterKey(sessionID, currency string) string {
	key, _, _ := a.usageCounterIdentity(sessionID, currency)
	return key
}

func acpOpaqueCorrelationID(sessionID string) string {
	sum := sha256.Sum256([]byte("acp-usage-session:" + sessionID))
	return "acp-" + hex.EncodeToString(sum[:8])
}

func (a *Adapter) clearUsageTrackers() {
	a.mu.Lock()
	clear(a.usageBySession)
	clear(a.restoredUsage)
	a.mu.Unlock()
}

// retainConsumedUsageBaselineLocked drops stale session trackers while
// retaining the new session's sticky context size and latest sample. The
// retained sample is marked consumed so session-creation telemetry is not
// attributed to the first prompt. The caller must hold a.mu for writing.
func (a *Adapter) retainConsumedUsageBaselineLocked(sessionID string) {
	tracker := a.usageBySession[sessionID]
	clear(a.usageBySession)
	if tracker == nil {
		return
	}
	a.usageBySession[sessionID] = tracker
	tracker.consumedUsed = tracker.latestUsed
	tracker.consumedCostSubcents = tracker.latestCostSubcents
	if tracker.costObserved || tracker.latestCostSample {
		tracker.baselineCostPresent = true
		tracker.baselineCostSubcents = tracker.latestCostSubcents
	}
	tracker.costObserved = false
	tracker.latestCostSample = false
	tracker.restored = false
	delete(a.restoredUsage, sessionID)
}

// recordUsageAndMaxSize updates per-session usage/cost tracking and returns
// the sticky-max context window size for the session. A decreasing cumulative
// value means compaction or a provider-side reset; advance both baselines so a
// later consume never emits a negative or stale delta.
func (a *Adapter) recordUsageAndMaxSize(sessionID string, size, used int64, cost *acp.Cost) int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	tr := a.ensureUsageTracker(sessionID)
	if a.restoredUsage[sessionID] {
		tr.restored = true
	}
	if size > tr.maxSize {
		tr.maxSize = size
	}
	used = max(used, 0)
	if used < tr.latestUsed {
		tr.consumedUsed = used
	}
	tr.latestUsed = used
	if cost != nil && strings.EqualFold(cost.Currency, acpUSDCurrency) {
		if costSubcents, ok := quantizeAcpUSDSubcents(cost.Amount); ok {
			tr.costObserved = true
			tr.latestCostSample = true
			tr.costCurrency = acpUSDCurrency
			if costSubcents < tr.latestCostSubcents {
				tr.consumedCostSubcents = costSubcents
			}
			tr.latestCostSubcents = costSubcents
		}
	}
	return tr.maxSize
}

// quantizeAcpUSDSubcents converts a finite nonnegative USD amount to
// subcents by truncating once (10000 subcents per USD) after checking the
// finite range before conversion.
func quantizeAcpUSDSubcents(amount float64) (int64, bool) {
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 {
		return 0, false
	}
	const scale = 10000.0
	if amount >= float64(math.MaxInt64)/scale {
		return 0, false
	}
	value := math.Trunc(amount * scale)
	if value >= float64(math.MaxInt64) {
		return 0, false
	}
	return int64(value), true
}

type usageSample struct {
	deltaUsed          int64
	deltaCostSubcents  int64
	costPresent        bool
	cumulativePresent  bool
	cumulativeSubcents int64
	costCurrency       string
	baselinePresent    bool
	baselineSubcents   int64
	startMode          string
}

// consumeUsageSample advances the local context baseline and returns both the
// legacy delta and the original absolute cumulative USD reading. The absolute
// reading is the durable counter input; the delta remains for callers that
// have not migrated to the accepted counter.
func (a *Adapter) consumeUsageSample(sessionID string) usageSample {
	a.mu.Lock()
	defer a.mu.Unlock()
	tr := a.usageBySession[sessionID]
	if tr == nil {
		if a.restoredUsage[sessionID] {
			return usageSample{startMode: "restored"}
		}
		return usageSample{startMode: "fresh"}
	}
	sample := usageSample{
		deltaUsed:          max(tr.latestUsed-tr.consumedUsed, 0),
		deltaCostSubcents:  max(tr.latestCostSubcents-tr.consumedCostSubcents, 0),
		costPresent:        tr.costObserved,
		cumulativePresent:  tr.latestCostSample,
		cumulativeSubcents: tr.latestCostSubcents,
		costCurrency:       tr.costCurrency,
		baselinePresent:    tr.baselineCostPresent,
		baselineSubcents:   tr.baselineCostSubcents,
		startMode:          "fresh",
	}
	if tr.restored || a.restoredUsage[sessionID] {
		sample.startMode = "restored"
	}
	tr.consumedUsed = tr.latestUsed
	tr.consumedCostSubcents = tr.latestCostSubcents
	tr.costObserved = false
	tr.latestCostSample = false
	if sample.cumulativePresent {
		tr.baselineCostPresent = true
		tr.baselineCostSubcents = sample.cumulativeSubcents
	}
	return sample
}

// resetContextWindowMaxSize clears the sticky-max window for a session so the
// next usage_update can establish the new model's window after SetModel.
func (a *Adapter) resetContextWindowMaxSize(sessionID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if tr := a.usageBySession[sessionID]; tr != nil {
		tr.maxSize = 0
	}
	delete(a.contextSamples, sessionID)
	delete(a.nativeGaugeMaxSize, sessionID)
}

// consumeUsageDelta returns nonnegative growth in context occupancy since the
// previous prompt boundary and the delta in cumulative USD session cost. Both
// consumed baselines advance to the latest observed sample.
func (a *Adapter) consumeUsageDelta(sessionID string) (int64, int64) {
	delta, cost, _ := a.consumeUsageDeltaWithPresence(sessionID)
	return delta, cost
}

// consumeUsageDeltaWithPresence returns nonnegative growth in context
// occupancy, the cumulative USD cost delta, and whether the provider supplied
// a USD cost sample for this turn. The presence bit is intentionally separate
// from cost: an explicit zero is authoritative and must not fall through to
// list-price estimation.
func (a *Adapter) consumeUsageDeltaWithPresence(sessionID string) (int64, int64, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	tr := a.usageBySession[sessionID]
	if tr == nil {
		return 0, 0, false
	}
	delta := max(tr.latestUsed-tr.consumedUsed, 0)
	cost := max(tr.latestCostSubcents-tr.consumedCostSubcents, 0)
	present := tr.costObserved
	tr.consumedUsed = tr.latestUsed
	tr.consumedCostSubcents = tr.latestCostSubcents
	tr.costObserved = false
	return delta, cost, present
}

// consumeUsageBaselineLocked marks replayed usage and cost as historical so
// the first prompt after session/load starts from the restored cumulative
// sample. The caller must hold a.mu for writing.
func (a *Adapter) consumeUsageBaselineLocked(sessionID string) {
	if a.restoredUsage == nil {
		a.restoredUsage = make(map[string]bool)
	}
	a.restoredUsage[sessionID] = true
	if tr := a.usageBySession[sessionID]; tr != nil {
		tr.consumedUsed = tr.latestUsed
		tr.consumedCostSubcents = tr.latestCostSubcents
		if tr.costObserved || tr.latestCostSample {
			tr.baselineCostPresent = true
			tr.baselineCostSubcents = tr.latestCostSubcents
		} else {
			tr.baselineCostPresent = false
			tr.baselineCostSubcents = 0
		}
		tr.costObserved = false
		tr.latestCostSample = false
		tr.restored = true
	}
}

func (a *Adapter) convertUsageUpdate(sessionID string, usage *acp.SessionUsageUpdate) *AgentEvent {
	if usage == nil || usage.Size <= 0 {
		return nil
	}
	size := int64(usage.Size)
	used := max(int64(usage.Used), 0)
	effectiveSize := a.recordUsageAndMaxSize(sessionID, size, used, usage.Cost)
	remaining := max(effectiveSize-used, 0)
	return &AgentEvent{
		Type:                   streams.EventTypeContextWindow,
		SessionID:              sessionID,
		ContextWindowSize:      effectiveSize,
		ContextWindowUsed:      used,
		ContextWindowRemaining: remaining,
		ContextEfficiency:      float64(used) / float64(effectiveSize) * 100,
	}
}

func usageLifecycleEvent(sessionID string, meta map[string]any, promptGeneration uint64) *AgentEvent {
	origin, _ := meta["_claude/origin"].(map[string]any)
	kind, _ := origin["kind"].(string)
	var eventType string
	switch kind {
	case "human":
		eventType = streams.EventTypeForegroundIdle
	case "task-notification":
		eventType = streams.EventTypeBackgroundComplete
	default:
		return nil
	}
	return &AgentEvent{Type: eventType, SessionID: sessionID, PromptGeneration: promptGeneration}
}

// convertMessageChunk converts an ACP ContentBlock to an AgentEvent, handling multimodal content.
// For text-only messages, sets the Text field for backward compatibility.
// For non-text content, populates ContentBlocks.
//
//nolint:nestif // pre-existing complexity preserved from adapter.go file split
func (a *Adapter) convertMessageChunk(sessionID string, content acp.ContentBlock, role string) *AgentEvent {
	return a.convertMessageChunkWithProtocolID(sessionID, content, role, "")
}

func (a *Adapter) convertMessageChunkWithProtocolID(
	sessionID string,
	content acp.ContentBlock,
	role string,
	protocolMessageID string,
) *AgentEvent {
	event := &AgentEvent{
		Type:              streams.EventTypeMessageChunk,
		SessionID:         sessionID,
		ProtocolMessageID: protocolMessageID,
	}

	// Only set Role for user messages (assistant is the default)
	if role == acpUserRole {
		event.Role = role
	}

	// Text content goes directly into the Text field for backward compatibility
	if content.Text != nil {
		text := content.Text.Text
		// Claude-acp's Monitor tool injects each script line back to the model
		// as a `<task-notification>` user turn. The wrapper suppresses the
		// user_message_chunk so the model often "echoes" the envelope into its
		// own assistant text. Parse those out into proper Monitor events and
		// strip them from the chat text. Assistant role only — genuine user
		// messages don't carry these.
		if role == acpAssistantRole {
			cleaned := a.routeMonitorEvents(sessionID, text)
			monitorTextRemoved := cleaned != text
			text = cleaned
			if monitorTextRemoved && strings.TrimSpace(text) == "" {
				return nil
			}
			if isMonitorHumanEcho(text) {
				return nil
			}
		}
		event.Text = text
		// Relative notices require the full turn's output. Legacy diagnostic
		// candidates still correlate with a separate terminal provider error.
		event.ProviderDiagnosticCandidate = role == acpAssistantRole &&
			routingerr.IsStreamDiagnosticCandidate(a.agentID, text) &&
			!routingerr.ContainsRelativeQuotaNotice(text)
		return event
	}

	// Non-text content uses the shared converter
	cb := a.convertContentBlockToStreams(content)
	if cb == nil {
		return nil
	}
	event.ContentBlocks = []streams.ContentBlock{*cb}
	return event
}

// routeMonitorEvents extracts Monitor `<task-notification>` envelopes from an
// agent_message_chunk text, emits a synthetic tool_call_update for each event
// against the originating Monitor's toolCallID, and returns the cleaned text.
// Returns the original text unchanged when no envelope is present (the common
// case for non-Monitor sessions).
func (a *Adapter) routeMonitorEvents(sessionID, text string) string {
	cleaned, events := extractMonitorEvents(text)
	if len(events) == 0 {
		return text
	}
	for _, ev := range events {
		toolCallID, ok := a.lookupMonitorByTaskID(sessionID, ev.TaskID)
		if !ok {
			a.logger.Debug("monitor event for unknown task, dropping envelope and event body",
				zap.String("session_id", sessionID),
				zap.String("task_id", ev.TaskID))
			continue
		}
		a.mu.Lock()
		payload := a.activeToolCalls[toolCallID]
		appendMonitorEvent(payload, ev.TaskID, monitorCommandFromPayload(payload), ev.Body)
		a.mu.Unlock()
		update := monitorEventEvent(sessionID, toolCallID, ev.Body, payload)
		a.sendUpdate(update)
		a.maybeScheduleAsyncTurnComplete(update)
		a.logger.Debug("monitor event routed",
			zap.String("session_id", sessionID),
			zap.String("task_id", ev.TaskID),
			zap.String("tool_call_id", toolCallID),
			zap.Int("body_len", len(ev.Body)))
	}
	return cleaned
}

// convertAvailableCommands converts an ACP AvailableCommandsUpdate to an AgentEvent,
// including input hints when available.
func (a *Adapter) convertAvailableCommands(sessionID string, update *acp.SessionAvailableCommandsUpdate) *AgentEvent {
	seen := make(map[string]struct{}, len(update.AvailableCommands))
	commands := make([]streams.AvailableCommand, 0, len(update.AvailableCommands))
	for _, cmd := range update.AvailableCommands {
		if _, dup := seen[cmd.Name]; dup {
			continue
		}
		seen[cmd.Name] = struct{}{}
		ac := streams.AvailableCommand{
			Name:        cmd.Name,
			Description: acpcompat.NormalizeCommandDescription(a.agentID, cmd.Description),
		}
		ac.Kind, ac.Action = normalizeAvailableCommandMetadata(a.agentID, cmd)
		if cmd.Input != nil && cmd.Input.Unstructured != nil {
			ac.InputHint = cmd.Input.Unstructured.Hint
		}
		commands = append(commands, ac)
	}
	a.mu.Lock()
	if !a.closed {
		if a.availableCommandsBySession == nil {
			a.availableCommandsBySession = make(map[string][]streams.AvailableCommand)
		}
		a.availableCommandsBySession[sessionID] = append([]streams.AvailableCommand(nil), commands...)
	}
	a.mu.Unlock()
	return &AgentEvent{
		Type:              streams.EventTypeAvailableCommands,
		SessionID:         sessionID,
		AvailableCommands: commands,
	}
}

func normalizeAvailableCommandMetadata(agentID string, cmd acp.AvailableCommand) (string, *streams.AvailableCommandAction) {
	if agentID != codexAgentID {
		return "", nil
	}
	if strings.HasPrefix(cmd.Name, "$") && len(cmd.Name) > 1 {
		return availableCommandKindSkill, nil
	}
	if cmd.Name != codexPlanCommandName {
		return "", nil
	}
	metadata, ok := cmd.Meta["commandAction"].(map[string]any)
	if !ok {
		return "", nil
	}
	if !isCodexPlanCommandAction(metadata) {
		return "", nil
	}
	return "", &streams.AvailableCommandAction{
		Kind:       normalizedSetConfigOptionActionKind,
		ConfigID:   codexCollaborationModeConfigID,
		Value:      codexPlanModeValue,
		ResetValue: codexDefaultModeValue,
	}
}

func isCodexPlanCommandAction(metadata map[string]any) bool {
	return metadata["kind"] == codexSetConfigOptionActionKind &&
		metadata["configId"] == codexCollaborationModeConfigID &&
		metadata["value"] == codexPlanModeValue &&
		metadata["resetValue"] == codexDefaultModeValue &&
		metadata["presentation"] == codexPlanModePresentation
}
