package acp

import (
	"context"
	"fmt"
	"github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

func (a *Adapter) handleFailedSessionCreation(ctx context.Context, decisions []mcpServerFilterDecision, filteredServers []types.McpServer, err error) bool {
	authenticationFailure := ProjectSessionOperationFailure(err, nil) != nil
	if !authenticationFailure {
		a.emitMCPAttachmentStart(ctx)
		a.emitMCPDecisionEvidence(ctx, decisions)
		for _, server := range filteredServers {
			a.emitMCPAttachmentEvidence(ctx, server, streams.MCPAttachmentEvidenceExplicitError, "session_new_failed", err.Error())
		}
	}
	// An agent may have emitted provisional usage before returning an RPC
	// error. Clear at the FIFO boundary so an already queued notification
	// cannot repopulate the tracker after this failure cleanup.
	clearFailedCreation := func() {
		a.mu.Lock()
		a.bindingCopilotNative = false
		a.bindingStartupNoticeOrigin = ""
		a.pendingCopilotNative = nil
		a.pendingCopilotNativeDropped = false
		a.sessionCreationPending = false
		a.pendingSessionStartupWarnings = nil
		a.clearCopilotSkillBudgetWarningEchoLocked()
		a.mu.Unlock()
		a.clearUsageTrackers()
	}
	if !a.syncNotifQueueThen(clearFailedCreation) {
		clearFailedCreation()
	}
	return authenticationFailure
}

func (a *Adapter) checkSessionLoadCapabilities(capabilities acp.AgentCapabilities, sessionID string, directories []string) error {
	if !capabilities.LoadSession && capabilities.SessionCapabilities.Resume == nil {
		a.logger.Debug("session/load rejected: agent does not advertise LoadSession capability",
			zap.String("session_id", sessionID))
		return &SessionRestoreError{
			Reason: SessionRestoreReasonNativeResumeUnsupported,
			Cause:  fmt.Errorf("agent does not support session loading (LoadSession capability is false)"),
		}
	}
	return validateAdditionalDirectories(capabilities, directories)
}

func (a *Adapter) resetPendingSessionWork(priorSessionID, sessionID string) {
	// Loading a different session invalidates any pending wakeup or async turn
	// finalizer keyed to the prior session — same reset block as NewSession to
	// avoid leaving an armed timer for a session id that's about to change and
	// accumulating stale pendingWakeups entries across reloads.
	a.mu.Lock()
	a.clearPendingSessionWorkLocked()
	a.bindingStartupNoticeOrigin = ""
	if priorSessionID != sessionID {
		clear(a.contextCompactions)
	}
	a.wakeup.cancel()
	a.mu.Unlock()
	a.cancelAllAsyncTurnCompletes()
}

func (a *Adapter) handleFailedSessionLoad(ctx context.Context, decisions []mcpServerFilterDecision, filteredServers []types.McpServer, err error) {
	if ProjectSessionOperationFailure(err, nil) == nil {
		a.emitMCPAttachmentStart(ctx)
		a.emitMCPDecisionEvidence(ctx, decisions)
		for _, server := range filteredServers {
			a.emitMCPAttachmentEvidence(ctx, server, streams.MCPAttachmentEvidenceExplicitError, "session_load_failed", err.Error())
		}
	}
	// Notifications sent before the failed RPC response may still be queued
	// on the adapter worker. Clear replay suppression only at a FIFO barrier,
	// otherwise those frames can escape as live messages, tools, or plans
	// after LoadSession returns its error.
	clearFailedLoad := func() {
		a.mu.Lock()
		a.isLoadingSession = false
		a.loadingSessionID = ""
		a.loadReplayPlan = nil
		a.bindingCopilotNative = false
		a.bindingStartupNoticeOrigin = ""
		a.pendingCopilotNative = nil
		a.pendingCopilotNativeDropped = false
		a.clearCopilotSkillBudgetWarningEchoLocked()
		a.clearCopilotInterruptionLocked()
		a.mu.Unlock()
	}
	waitCtx := ctx
	if ctx.Err() != nil {
		var cancel context.CancelFunc
		waitCtx, cancel = context.WithTimeout(context.WithoutCancel(ctx), cancelQueueDrainTimeout)
		defer cancel()
	}
	if a.syncNotifQueueThenContext(waitCtx, clearFailedLoad) != nil && a.lifetimeCtx.Err() != nil {
		// Close cancels lifetimeCtx and drops the remaining queue. The
		// barrier callback will not run in that case, so clean up directly.
		clearFailedLoad()
	}
}

func (a *Adapter) finishNewSession(span trace.Span, resp acp.NewSessionResponse, priorSessionID string, priorPromptTurn *promptTurnState) (string, error) {
	sessionID := string(resp.SessionId)
	if !a.syncNotifQueueThen(func() {
		a.mu.Lock()
		a.retainConsumedUsageBaselineLocked(sessionID)
		a.mu.Unlock()
	}) {
		a.clearUsageTrackers()
		a.discardPendingSessionStartupWarnings()
		barrierErr := context.Cause(a.lifetimeCtx)
		if barrierErr == nil {
			barrierErr = context.Canceled
		}
		return "", fmt.Errorf("failed to synchronize new session notifications: %w", barrierErr)
	}

	initialModels, initialConfigOptions := a.initialSessionConfigState(resp.Meta, resp.ConfigOptions, resp.LegacyModels)
	retiredWatches := a.withNativeGenerationTransition(sessionID, func() {
		a.sessionSettingsPolicy = ""
		a.configGeneration++
		clear(a.contextSamples)
		clear(a.nativeGaugeMaxSize)
		// Reset session-scoped model caches before computing the new session's
		// state so a session without a model surface can't reuse the previous
		// session's models / configOptions for validation in SetModel.
		a.availableModels = nil
		a.retainAvailableCommandsForSessionLocked(sessionID)
		a.availableConfigOptions = cloneConfigOptions(initialConfigOptions)
		a.modelCatalog = modelCatalogEvidence{}
		a.resetSessionModeLocked()
		if initialModels != nil {
			a.availableModels = initialModels.AvailableModels
		}
		if resp.Modes == nil {
			a.availableModes, _ = a.sessionModesFromConfig(initialConfigOptions)
		}
		a.recordCatalogHandshakeLocked(a.catalogSurfacePresence(resp.Meta, resp.ConfigOptions, resp.LegacyModels != nil, resp.Modes != nil))
	})
	if sessionID != priorSessionID {
		// Only a proven conversation replacement discards the prior suggestion
		// window. A failed transition or a same-ID restore keeps the old
		// conversation, so its pending suggestion must stay ambiguous.
		a.resetPromptSuggestionOrigin(priorPromptTurn)
	}
	a.invalidatePromptTurnOwnership(priorPromptTurn)
	a.invalidateScheduledTurnOwnership()
	if !a.installNativeBindingBarrier(sessionID, false, a.copilotNativeSessionEvents) {
		a.discardPendingSessionStartupWarnings()
		barrierErr := context.Cause(a.lifetimeCtx)
		if barrierErr == nil {
			barrierErr = context.Canceled
		}
		return "", fmt.Errorf("failed to bind new session notifications: %w", barrierErr)
	}
	a.recordProviderSettlementStart(sessionID)
	for _, event := range retiredWatches {
		a.sendUpdate(event)
	}
	a.resetClaudeMonitorReadersForSessionTransition(priorSessionID, sessionID)
	a.attachMgr.SetSessionID(sessionID)

	span.SetAttributes(attribute.String("session_id", sessionID))
	a.logger.Info("created new session", zap.String("session_id", sessionID))

	// Emit initial session mode if the agent returned mode state
	if resp.Modes != nil {
		a.emitInitialModeState(sessionID, resp.Modes, "")
	} else {
		a.emitInitialModeConfigState(sessionID, initialConfigOptions, "")
	}

	// Emit session models when the session exposes a model-shaped config option.
	if initialModels != nil {
		a.emitSessionModels(sessionID, initialModels, resp.Meta, resp.ConfigOptions, "")
	} else if len(initialConfigOptions) > 0 {
		a.emitSessionConfigOptionsState(sessionID, initialConfigOptions, "")
	}

	a.emitTransitionStatus(sessionID, streams.SessionStatusNew)

	return sessionID, nil
}

func (a *Adapter) finishSessionLoad(span trace.Span, resp acp.LoadSessionResponse, priorSessionID, sessionID string, priorPromptTurn *promptTurnState, settingsPolicy streams.SessionSettingsPolicy, replayed bool) error {
	initialModels, initialConfigOptions := a.initialSessionConfigState(resp.Meta, resp.ConfigOptions, resp.LegacyModels)

	// The SDK may finish the load RPC while replay notifications are still
	// queued in the adapter worker. Keep suppression active until a FIFO barrier
	// proves every replay frame has been processed, then mark replayed cumulative
	// usage/cost as the baseline for the first new prompt.
	a.syncNotifQueue()
	if replayed {
		a.logger.Debug("session restore replayed provider history",
			zap.String("session_id", sessionID))
	}

	var replayPlan *acp.SessionUpdatePlan
	retiredWatches := a.withNativeGenerationTransition(sessionID, func() {
		a.sessionSettingsPolicy = providerRestoredPolicy(settingsPolicy)
		a.configGeneration++
		clear(a.contextSamples)
		clear(a.nativeGaugeMaxSize)
		a.consumeUsageBaselineLocked(sessionID)
		replayPlan = a.loadReplayPlan
		a.loadReplayPlan = nil
		// Reset session-scoped model caches so a load that lands on a session
		// without a model surface can't reuse the previous session's data.
		a.availableModels = nil
		a.retainAvailableCommandsForSessionLocked(sessionID)
		a.availableConfigOptions = cloneConfigOptions(initialConfigOptions)
		a.modelCatalog = modelCatalogEvidence{}
		a.resetSessionModeLocked()
		if initialModels != nil {
			a.availableModels = initialModels.AvailableModels
		}
		if resp.Modes == nil {
			a.availableModes, _ = a.sessionModesFromConfig(initialConfigOptions)
		}
		a.recordCatalogHandshakeLocked(a.catalogSurfacePresence(resp.Meta, resp.ConfigOptions, resp.LegacyModels != nil, resp.Modes != nil))
	})
	if sessionID != priorSessionID {
		// A same-ID restore keeps the same provider conversation, so its prior
		// suggestion window must stay ambiguous instead of being discarded.
		a.resetPromptSuggestionOrigin(priorPromptTurn)
	}
	a.invalidatePromptTurnOwnership(priorPromptTurn)
	a.invalidateScheduledTurnOwnership()
	a.installNativeBindingBarrier(sessionID, true, a.copilotNativeSessionEvents)
	a.recordProviderSettlementStart(sessionID)
	for _, event := range retiredWatches {
		a.sendUpdate(event)
	}
	a.resetClaudeMonitorReadersForSessionTransition(priorSessionID, sessionID)
	a.attachMgr.SetSessionID(sessionID)

	span.SetAttributes(attribute.String("session_id", sessionID))
	a.logger.Info("loaded session", zap.String("session_id", sessionID))

	// Emit initial session mode if the agent returned mode state
	if resp.Modes != nil {
		a.emitInitialModeState(sessionID, resp.Modes, settingsPolicy)
	} else if _, hasModeOption := a.modeConfigOption(initialConfigOptions); hasModeOption {
		a.emitInitialModeConfigState(sessionID, initialConfigOptions, settingsPolicy)
	} else if providerRestoredPolicy(settingsPolicy) == streams.SessionSettingsPolicyProviderRestored {
		a.emitEmptyInitialModeState(sessionID, settingsPolicy)
	}

	// Emit session models if the agent returned model state, or if it exposes
	// model selection only through configOptions.
	switch {
	case initialModels != nil:
		a.emitSessionModels(sessionID, initialModels, resp.Meta, resp.ConfigOptions, settingsPolicy)
	case len(initialConfigOptions) > 0:
		a.emitSessionConfigOptionsState(sessionID, initialConfigOptions, settingsPolicy)
	case providerRestoredPolicy(settingsPolicy) == streams.SessionSettingsPolicyProviderRestored:
		a.emitEmptyInitialModelsState(sessionID, settingsPolicy)
	}

	// Any Monitor still tracked at this point was running in pre-restart history
	// but has no live process to back it now — emit synthetic cancellations so
	// the frontend doesn't render a stuck "watching" card.
	a.sweepMonitorsOnReplayEnd(sessionID)

	a.emitReplayPlan(sessionID, replayPlan)

	a.emitTransitionStatus(sessionID, streams.SessionStatusResumed)

	return nil
}

func (a *Adapter) emitTransitionStatus(sessionID string, status string) {
	a.sendUpdate(AgentEvent{Type: streams.EventTypeSessionStatus, SessionID: sessionID, SessionStatus: status, Data: map[string]any{"session_status": status, "init": true}})
}

func (a *Adapter) emitAcceptedSessionServers(ctx context.Context, decisions []mcpServerFilterDecision, filteredServers []types.McpServer) {
	a.emitMCPAttachmentStart(ctx)
	projectAccepted := a.emitMCPDecisionEvidence(ctx, decisions)
	for _, server := range filteredServers {
		a.emitMCPAttachmentEvidence(ctx, server, streams.MCPAttachmentEvidenceSessionAccepted, "", "")
	}
	a.emitProjectMCPSessionAccepted(ctx, projectAccepted)
}

func (a *Adapter) resetNewSessionWork() {
	// A fresh session invalidates any pending wakeup keyed to the prior
	// session. Reset pendingWakeups and cancel the scheduler under one
	// a.mu critical section so a concurrent handleWakeupEvent can't slip
	// a stale entry between the two operations.
	a.mu.Lock()
	a.clearPendingSessionWorkLocked()
	clear(a.usageBySession)
	clear(a.contextCompactions)
	a.wakeup.cancel()
	a.mu.Unlock()
	a.cancelAllAsyncTurnCompletes()
}

func (a *Adapter) clearPendingSessionWorkLocked() {
	a.pendingWakeups = make(map[string]*pendingWakeup)
	clear(a.retiredToolCalls)
	clear(a.retiredToolGenerations)
	a.clearCodexSubagentCorrelationsLocked("")
	a.clearClaudeSubagentsLocked("")
	a.clearCursorTaskMetaLocked("")
	clear(a.cursorTodosBySession)
	a.clearPromptHandoffToolTrackingLocked()
}
