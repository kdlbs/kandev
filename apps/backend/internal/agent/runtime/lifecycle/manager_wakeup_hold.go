package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	lifecyclemetrics "github.com/kandev/kandev/internal/agent/runtime/lifecycle/metrics"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

const wakeupHoldEventLimit = 256

type WakeupHoldStore interface {
	GetTaskSession(context.Context, string) (*models.TaskSession, error)
	SetSessionMetadataKeyIfAbsent(context.Context, string, string, any) (bool, error)
	SetSessionMetadataKeyIfJSONValue(context.Context, string, string, any, any) (bool, error)
}

type latestManualStopReader interface {
	LatestManualStop(context.Context, string) (string, error)
}

func (m *Manager) SetWakeupHoldStore(store WakeupHoldStore) {
	m.wakeupHoldStore = store
}

// SetWakeupHold projects the orchestrator's durable hold into the live
// execution before another stream event can be processed.
func (m *Manager) SetWakeupHold(sessionID string, hold *models.WakeupHold) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists || execution == nil {
		return
	}
	execution.wakeupHoldMu.Lock()
	previous := cloneWakeupHold(execution.wakeupHold)
	execution.wakeupHold = cloneWakeupHold(hold)
	execution.wakeupHoldLoaded = true
	var retryRetirement *models.WakeupHold
	if execution.wakeupHoldRetirementPersistencePending &&
		execution.wakeupHoldRetirementExitConfirmed &&
		!execution.wakeupHoldRetirementWriteInFlight {
		if hold != nil && previous != nil && hold.Revision == previous.Revision &&
			(hold.State == models.WakeupHoldStateArming || hold.State == models.WakeupHoldStateHeld) {
			retryRetirement = cloneWakeupHold(hold)
		} else {
			clearWakeupHoldRetirementLocked(execution)
		}
	}
	if hold == nil {
		execution.wakeupHoldLatestWork = nil
		execution.wakeupHoldNativeBlockedPending = false
	}
	reportBlocked := hold != nil && hold.State == models.WakeupHoldStateHeld &&
		execution.wakeupHoldNativeBlockedPending
	if reportBlocked {
		execution.wakeupHoldNativeBlockedPending = false
	}
	execution.wakeupHoldMu.Unlock()
	if retryRetirement != nil {
		go func() {
			ctx, cancel := context.WithTimeout(m.lifecycleContext(), 5*time.Second)
			defer cancel()
			m.completeWakeupHoldRetirement(ctx, execution, retryRetirement)
		}()
	}
	if hold != nil && hold.State == models.WakeupHoldStateHeld &&
		(previous == nil || previous.State != models.WakeupHoldStateHeld) {
		lifecyclemetrics.RecordWakeupHold("held")
	}
	if hold == nil && previous != nil &&
		(previous.State == models.WakeupHoldStateHeld || previous.State == models.WakeupHoldStateBlocked) {
		lifecyclemetrics.RecordWakeupHold("released")
	}
	m.applyWakeupHoldNativeControl(execution, hold != nil)
	if reportBlocked {
		m.handleNativeWakeupHoldBlocked(execution)
	}
}

func (m *Manager) applyWakeupHoldNativeControl(execution *AgentExecution, paused bool) {
	if execution == nil {
		return
	}
	mode := streams.WakeupEnabled
	if paused {
		mode = streams.WakeupPaused
	}
	go func() {
		ctx, cancel := context.WithTimeout(m.lifecycleContext(), 5*time.Second)
		defer cancel()
		resp, err := m.ExecuteBackgroundWorkAction(ctx, execution.ID, streams.BackgroundWorkActionRequest{
			Action: streams.SessionActionWakeups,
			Data:   mode,
		})
		if err != nil || !resp.Success {
			m.logger.Debug("native wakeup hold control was not applied",
				zap.String("session_id", execution.SessionID),
				zap.String("mode", mode),
				zap.Error(err))
		}
	}()
}

func cloneWakeupHold(hold *models.WakeupHold) *models.WakeupHold {
	if hold == nil {
		return nil
	}
	cloned := *hold
	if hold.Blocked != nil {
		blocked := *hold.Blocked
		if hold.Blocked.ExitCode != nil {
			exitCode := *hold.Blocked.ExitCode
			blocked.ExitCode = &exitCode
		}
		cloned.Blocked = &blocked
	}
	return &cloned
}

func (m *Manager) shouldSuppressWakeupHoldBootMessage(execution *AgentExecution) bool {
	if m == nil || execution == nil {
		return false
	}
	m.ensureWakeupHoldLoaded(execution)
	execution.wakeupHoldMu.Lock()
	hold := cloneWakeupHold(execution.wakeupHold)
	execution.wakeupHoldMu.Unlock()
	if hold == nil {
		return false
	}

	execution.promptLifecycleMu.Lock()
	promptTurnID := execution.promptTurnID
	if currentTurnID := execution.promptTurnIDs[execution.promptGeneration]; currentTurnID != "" {
		promptTurnID = currentTurnID
	}
	execution.promptLifecycleMu.Unlock()
	return promptTurnID == "" || promptTurnID == hold.TurnID
}

func (m *Manager) ensureWakeupHoldLoaded(execution *AgentExecution) {
	if execution == nil {
		return
	}
	execution.wakeupHoldMu.Lock()
	defer execution.wakeupHoldMu.Unlock()
	if execution.wakeupHoldLoaded {
		return
	}
	execution.wakeupHoldLoaded = true
	if m.wakeupHoldStore == nil {
		return
	}
	ctx, cancel := context.WithTimeout(m.lifecycleContext(), 5*time.Second)
	defer cancel()
	session, err := m.wakeupHoldStore.GetTaskSession(ctx, execution.SessionID)
	if err != nil || session == nil {
		execution.wakeupHoldLoaded = false
		m.logger.Warn("failed to restore wakeup hold before processing agent events",
			zap.String("session_id", execution.SessionID), zap.Error(err))
		return
	}
	raw, exists := session.Metadata[models.SessionMetaKeyWakeupHold]
	if exists && raw != nil {
		hold, decodeErr := decodeWakeupHold(raw)
		if decodeErr != nil {
			execution.wakeupHoldLoaded = false
			m.logger.Warn("failed to decode persisted wakeup hold",
				zap.String("session_id", execution.SessionID), zap.Error(decodeErr))
			return
		}
		execution.wakeupHold = m.reconcileArmingWakeupHold(ctx, session, raw, hold)
		if execution.wakeupHold != nil {
			m.applyWakeupHoldNativeControl(execution, true)
		}
		return
	}
	execution.wakeupHold = m.restoreLegacyOpenCodeWakeupHold(ctx, session)
	if execution.wakeupHold != nil {
		m.applyWakeupHoldNativeControl(execution, true)
	}
}

func (m *Manager) lifecycleContext() context.Context {
	if m.stopContext != nil {
		return m.stopContext
	}
	return context.Background()
}

func decodeWakeupHold(raw any) (*models.WakeupHold, error) {
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var hold models.WakeupHold
	if err := json.Unmarshal(encoded, &hold); err != nil {
		return nil, err
	}
	if hold.Revision == "" || hold.State == "" {
		return nil, errors.New("persisted wakeup hold has no revision or state")
	}
	return &hold, nil
}

func (m *Manager) reconcileArmingWakeupHold(
	ctx context.Context,
	session *models.TaskSession,
	raw any,
	hold *models.WakeupHold,
) *models.WakeupHold {
	if hold.State != models.WakeupHoldStateArming {
		return hold
	}
	switch session.State {
	case models.TaskSessionStateWaitingForInput, models.TaskSessionStateIdle:
		held := *hold
		held.State = models.WakeupHoldStateHeld
		updated, err := m.wakeupHoldStore.SetSessionMetadataKeyIfJSONValue(
			ctx, session.ID, models.SessionMetaKeyWakeupHold, raw, &held,
		)
		if err == nil && updated {
			return &held
		}
		m.logger.Warn("failed to finalize wakeup hold during recovery",
			zap.String("session_id", session.ID), zap.String("revision", hold.Revision), zap.Error(err))
		return hold
	default:
		removed, err := m.wakeupHoldStore.SetSessionMetadataKeyIfJSONValue(
			ctx, session.ID, models.SessionMetaKeyWakeupHold, raw, nil,
		)
		if err != nil || !removed {
			m.logger.Warn("failed to clear an unfinished wakeup hold during recovery",
				zap.String("session_id", session.ID), zap.String("revision", hold.Revision), zap.Error(err))
			return hold
		}
		return nil
	}
}

func (m *Manager) restoreLegacyOpenCodeWakeupHold(
	ctx context.Context,
	session *models.TaskSession,
) *models.WakeupHold {
	legacy, _ := session.Metadata[models.OpenCodeWakeupMetadataKey].(map[string]any)
	stop, _ := legacy["stop"].(string)
	if stop == "" || (legacy["mode"] != "paused" && legacy["pending"] == nil) {
		return nil
	}
	reader, ok := m.wakeupHoldStore.(latestManualStopReader)
	if !ok {
		return nil
	}
	latest, err := reader.LatestManualStop(ctx, session.ID)
	if err != nil || latest != stop {
		return nil
	}
	hold := &models.WakeupHold{
		Revision:      "legacy-" + stop,
		TurnStartedAt: session.UpdatedAt,
		State:         models.WakeupHoldStateHeld,
	}
	current, hasKey := session.Metadata[models.SessionMetaKeyWakeupHold]
	var stored bool
	if hasKey {
		stored, err = m.wakeupHoldStore.SetSessionMetadataKeyIfJSONValue(
			ctx, session.ID, models.SessionMetaKeyWakeupHold, current, hold,
		)
	} else {
		stored, err = m.wakeupHoldStore.SetSessionMetadataKeyIfAbsent(
			ctx, session.ID, models.SessionMetaKeyWakeupHold, hold,
		)
	}
	if err != nil || !stored {
		m.logger.Warn("failed to migrate legacy OpenCode wakeup hold",
			zap.String("session_id", session.ID), zap.Error(err))
		return nil
	}
	return hold
}

func (m *Manager) observeWakeupHoldWork(execution *AgentExecution, event agentctl.AgentEvent) {
	if event.Type != streams.EventTypeBackgroundWorkUpdated || event.BackgroundWork == nil ||
		event.BackgroundWork.FinishedAt == nil {
		return
	}
	execution.wakeupHoldMu.Lock()
	defer execution.wakeupHoldMu.Unlock()
	hold := execution.wakeupHold
	if hold == nil || !event.BackgroundWork.FinishedAt.After(hold.TurnStartedAt) {
		return
	}
	if execution.wakeupHoldLatestWork == nil ||
		execution.wakeupHoldLatestWork.FinishedAt == nil ||
		event.BackgroundWork.FinishedAt.After(*execution.wakeupHoldLatestWork.FinishedAt) {
		work := *event.BackgroundWork
		execution.wakeupHoldLatestWork = &work
	}
}

func (m *Manager) handleNativeWakeupHoldBlocked(execution *AgentExecution) {
	if execution == nil {
		return
	}
	execution.wakeupHoldMu.Lock()
	hold := cloneWakeupHold(execution.wakeupHold)
	if hold == nil || hold.State == models.WakeupHoldStateBlocked {
		execution.wakeupHoldMu.Unlock()
		return
	}
	if hold.State == models.WakeupHoldStateArming {
		execution.wakeupHoldNativeBlockedPending = true
		execution.wakeupHoldMu.Unlock()
		return
	}
	expected := cloneWakeupHold(execution.wakeupHold)
	execution.wakeupHoldMu.Unlock()
	if m.wakeupHoldStore == nil {
		m.logger.Warn("native scheduled wakeup was withheld but the hold store is unavailable",
			zap.String("session_id", execution.SessionID), zap.String("revision", hold.Revision))
		return
	}
	blocked := *hold
	blocked.State = models.WakeupHoldStateBlocked
	blocked.Blocked = m.blockedWakeupInfo(execution, &blocked)
	blocked.Blocked.Cause = "scheduled_prompt"
	blocked.Blocked.WorkID = ""
	blocked.Blocked.Title = ""
	blocked.Blocked.ExitCode = nil
	blocked.Blocked.FirstToolTitle = ""
	ctx, cancel := context.WithTimeout(m.lifecycleContext(), 5*time.Second)
	updated, err := m.wakeupHoldStore.SetSessionMetadataKeyIfJSONValue(
		ctx, execution.SessionID, models.SessionMetaKeyWakeupHold, expected, &blocked,
	)
	if err != nil || !updated {
		lifecyclemetrics.RecordWakeupHold("block_failed")
		cancel()
		m.logger.Warn("native scheduled wakeup was withheld but its blocked state could not be persisted",
			zap.String("session_id", execution.SessionID),
			zap.String("revision", hold.Revision), zap.Error(err))
		return
	}
	execution.wakeupHoldMu.Lock()
	if execution.wakeupHold != nil && execution.wakeupHold.Revision == hold.Revision {
		execution.wakeupHold = &blocked
	}
	execution.wakeupHoldMu.Unlock()
	lifecyclemetrics.RecordWakeupHold("blocked")
	m.publishWakeupHoldSessionState(ctx, execution.SessionID)
	cancel()
	m.logger.Info("withheld a native scheduled wakeup while the session was held",
		zap.String("session_id", execution.SessionID), zap.String("revision", hold.Revision))
}

func (m *Manager) guardCanonicalAgentEventBeforeProjection(
	execution *AgentExecution,
	event *agentctl.AgentEvent,
	startupGeneration uint64,
) bool {
	if m == nil || execution == nil || event == nil {
		return false
	}
	if !isHeldWakeupTurnContent(*event) {
		return false
	}
	m.ensureWakeupHoldLoaded(execution)
	execution.wakeupHoldMu.Lock()
	hold := cloneWakeupHold(execution.wakeupHold)
	execution.wakeupHoldMu.Unlock()
	if hold == nil {
		return false
	}
	if wakeupHoldHistoryOnly(hold, *event) {
		event.WakeupHoldGuarded = true
		event.WakeupHoldHistoryOnly = true
		return false
	}
	if !m.runtimeExecutionCurrent(execution) || agentEventBelongsToRetiredProcess(execution, *event) {
		return true
	}
	if activeWakeupHoldPromptTurn(execution, hold, *event) != "" {
		accepted := execution.withStartupAttempt(startupGeneration, func(attemptID string) {
			event.AttemptID = attemptID
			event.SessionSettingsSourceGeneration = startupGeneration
			event.WakeupHoldGuarded = true
		})
		return !accepted
	}
	var suppressProjection bool
	accepted := execution.withStartupAttempt(startupGeneration, func(attemptID string) {
		if !m.runtimeExecutionCurrent(execution) || agentEventBelongsToRetiredProcess(execution, *event) {
			suppressProjection = true
			return
		}
		event.AttemptID = attemptID
		event.SessionSettingsSourceGeneration = startupGeneration
		event.WakeupHoldGuarded = true
		event.WakeupHoldBlocked, event.WakeupHoldHistoryOnly =
			m.guardHeldWakeup(execution, *event, true, attemptID)
		suppressProjection = event.WakeupHoldBlocked
	})
	return !accepted || suppressProjection
}

func (m *Manager) guardHeldWakeup(
	execution *AgentExecution,
	event agentctl.AgentEvent,
	enforceResetBoundary bool,
	attemptID string,
) (blocked, historyOnly bool) {
	if event.WakeupHoldReplay || event.SettledToolUpdate || !isHeldWakeupTurnContent(event) {
		return false, false
	}
	execution.wakeupHoldMu.Lock()
	hold := cloneWakeupHold(execution.wakeupHold)
	execution.wakeupHoldMu.Unlock()
	if hold == nil {
		return false, false
	}
	if activeWakeupHoldPromptTurn(execution, hold, event) != "" {
		return false, false
	}
	if wakeupHoldHistoryOnly(hold, event) {
		return true, true
	}
	execution.wakeupHoldMu.Lock()
	if execution.wakeupHold == nil || execution.wakeupHold.Revision != hold.Revision {
		execution.wakeupHoldMu.Unlock()
		return false, false
	}
	if event.ParentToolCallID != "" {
		execution.wakeupHoldMu.Unlock()
		return false, true
	}
	if execution.wakeupHoldRetiring {
		m.appendWakeupHoldEventLocked(execution, hold, event, enforceResetBoundary, attemptID)
		execution.wakeupHoldMu.Unlock()
		return true, false
	}
	if execution.agentStartedTurnRetired.Load() || hold.State == models.WakeupHoldStateBlocked {
		execution.wakeupHoldMu.Unlock()
		return true, false
	}
	execution.wakeupHoldMu.Unlock()

	if m.claimWakeupHoldRetirement(execution, hold, event, enforceResetBoundary, attemptID) {
		go m.runWakeupHoldRetirement(execution, hold)
		return true, false
	}
	execution.wakeupHoldMu.Lock()
	defer execution.wakeupHoldMu.Unlock()
	if execution.wakeupHoldRetiring || execution.agentStartedTurnRetired.Load() {
		m.appendWakeupHoldEventLocked(execution, hold, event, enforceResetBoundary, attemptID)
		return true, false
	}
	if execution.wakeupHold == nil || execution.wakeupHold.Revision != hold.Revision {
		return false, false
	}
	return true, false
}

func isHeldWakeupTurnContent(event agentctl.AgentEvent) bool {
	if _, ok := turnContentEventTypes[event.Type]; !ok ||
		event.ProviderDiagnosticCandidate || isTerminalToolUpdate(event) || isStatuslessToolUpdate(event) {
		return false
	}
	return true
}

func (m *Manager) bindWakeupHoldHistoryTurn(execution *AgentExecution, event *agentctl.AgentEvent) {
	if m == nil || execution == nil || event == nil || !isHeldWakeupTurnContent(*event) {
		return
	}
	m.ensureWakeupHoldLoaded(execution)
	execution.wakeupHoldMu.Lock()
	hold := cloneWakeupHold(execution.wakeupHold)
	execution.wakeupHoldMu.Unlock()
	if hold == nil {
		return
	}
	if turnID := activeWakeupHoldPromptTurn(execution, hold, *event); turnID != "" {
		if event.TurnID == "" {
			event.TurnID = turnID
		}
		return
	}
	if wakeupHoldHistoryOnly(hold, *event) && event.TurnID == "" {
		event.TurnID = hold.TurnID
	}
}

func activeWakeupHoldPromptTurn(
	execution *AgentExecution,
	hold *models.WakeupHold,
	event agentctl.AgentEvent,
) string {
	if execution == nil || hold == nil || event.PromptGeneration == 0 {
		return ""
	}
	execution.promptLifecycleMu.Lock()
	defer execution.promptLifecycleMu.Unlock()
	if execution.promptGeneration != event.PromptGeneration ||
		(execution.dispatchedPromptGeneration != event.PromptGeneration &&
			!execution.dispatchedPromptPending.Load()) {
		return ""
	}
	turnID := execution.promptTurnIDs[event.PromptGeneration]
	if turnID == "" && execution.promptGeneration == event.PromptGeneration {
		turnID = execution.promptTurnID
	}
	if turnID == "" || turnID == hold.TurnID ||
		(event.TurnID != "" && event.TurnID != turnID) {
		return ""
	}
	return turnID
}

func wakeupHoldHistoryOnly(hold *models.WakeupHold, event agentctl.AgentEvent) bool {
	if hold == nil || !isHeldWakeupTurnContent(event) {
		return false
	}
	if hold.TurnID != "" && event.TurnID == hold.TurnID {
		return true
	}
	if hold.StoppedPromptGeneration != 0 &&
		event.PromptGeneration == hold.StoppedPromptGeneration &&
		(event.TurnID == "" || event.TurnID == hold.TurnID) {
		return true
	}
	return hold.State == models.WakeupHoldStateArming &&
		event.PromptGeneration == 0 && event.TurnID == ""
}

func (m *Manager) claimWakeupHoldRetirement(
	execution *AgentExecution,
	hold *models.WakeupHold,
	event agentctl.AgentEvent,
	enforceResetBoundary bool,
	attemptID string,
) bool {
	var claimed bool
	_ = m.executionStore.WithPromptLifecycleLock(execution.ID, func(current *AgentExecution) {
		if current != execution || current.Status != v1.AgentStatusReady ||
			current.dispatchedPromptPending.Load() {
			return
		}
		current.wakeupHoldMu.Lock()
		defer current.wakeupHoldMu.Unlock()
		if current.wakeupHold == nil || current.wakeupHold.Revision != hold.Revision ||
			current.wakeupHoldRetiring || current.agentStartedTurnRetired.Load() {
			return
		}
		current.wakeupHoldRetiring = true
		m.appendWakeupHoldEventLocked(current, hold, event, enforceResetBoundary, attemptID)
		current.agentStartedTurnRetired.Store(true)
		prompt := promptLifecycleSnapshot{
			execution:            current,
			status:               current.Status,
			generation:           current.promptGeneration,
			dispatchedGeneration: current.dispatchedPromptGeneration,
			completedGeneration:  current.promptCompletionGeneration,
		}
		current.wakeupHoldRetireSnapshot = &cancelPromptSnapshot{
			prompt:                  prompt,
			agentStarted:            true,
			startupGeneration:       current.startupAttemptSnapshot(),
			startupAttemptID:        current.currentStartupAttemptID(),
			providerTurnEndSequence: current.providerTurnEndSequence.Load(),
		}
		claimed = true
	})
	return claimed
}

func (m *Manager) appendWakeupHoldEventLocked(
	execution *AgentExecution,
	hold *models.WakeupHold,
	event agentctl.AgentEvent,
	enforceResetBoundary bool,
	attemptID string,
) {
	if execution.wakeupHold == nil || execution.wakeupHold.Revision != hold.Revision {
		return
	}
	if len(execution.wakeupHoldEvents) == wakeupHoldEventLimit {
		execution.wakeupHoldGap = true
		return
	}
	execution.wakeupHoldEvents = append(execution.wakeupHoldEvents, idleSuspensionEvent{
		event:                event,
		enforceResetBoundary: enforceResetBoundary,
		attemptID:            attemptID,
	})
}

func (m *Manager) runWakeupHoldRetirement(execution *AgentExecution, hold *models.WakeupHold) {
	ctx, cancel := context.WithTimeout(m.lifecycleContext(), agentStartedInterruptStopTimeout+agentStartedInterruptExitTimeout+5*time.Second)
	defer cancel()
	if err := execution.remoteInstanceLifecycleMu.LockContext(ctx); err != nil {
		m.failWakeupHoldRetirement(execution, hold, err)
		return
	}
	defer execution.remoteInstanceLifecycleMu.Unlock()
	current, exists := m.executionStore.Get(execution.ID)
	if !exists || current != execution || !m.executionHasWakeupHold(execution, hold) {
		m.replayWakeupHoldRetirement(execution)
		return
	}
	snapshot := m.wakeupHoldRetirementSnapshot(execution, hold)
	if snapshot == nil {
		m.failWakeupHoldRetirement(execution, hold, ErrPromptActivityNotOwned)
		return
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	if client == nil {
		releaseClient()
		m.failWakeupHoldRetirement(execution, hold, errors.New("agentctl client is unavailable"))
		return
	}
	err := m.retireAgentStartedWork(ctx, execution, *snapshot, client, nil)
	releaseClient()
	if err != nil {
		m.failWakeupHoldRetirement(execution, hold, err)
		return
	}
	execution.wakeupHoldMu.Lock()
	execution.wakeupHoldRetirementExitConfirmed = true
	execution.wakeupHoldMu.Unlock()
	m.completeWakeupHoldRetirement(ctx, execution, hold)
}

func (m *Manager) executionHasWakeupHold(execution *AgentExecution, hold *models.WakeupHold) bool {
	if execution == nil || hold == nil {
		return false
	}
	execution.wakeupHoldMu.Lock()
	defer execution.wakeupHoldMu.Unlock()
	return execution.wakeupHold != nil && execution.wakeupHold.Revision == hold.Revision
}

func (m *Manager) wakeupHoldRetirementSnapshot(
	execution *AgentExecution,
	hold *models.WakeupHold,
) *cancelPromptSnapshot {
	execution.wakeupHoldMu.Lock()
	defer execution.wakeupHoldMu.Unlock()
	if execution.wakeupHold == nil || execution.wakeupHold.Revision != hold.Revision {
		return nil
	}
	if execution.wakeupHoldRetireSnapshot == nil {
		return nil
	}
	snapshot := *execution.wakeupHoldRetireSnapshot
	return &snapshot
}

func (m *Manager) releaseWakeupHoldRetirement(execution *AgentExecution, hold *models.WakeupHold) {
	execution.wakeupHoldMu.Lock()
	clearWakeupHoldRetirementLocked(execution)
	execution.wakeupHoldMu.Unlock()
}

func (m *Manager) replayWakeupHoldRetirement(execution *AgentExecution) {
	execution.wakeupHoldMu.Lock()
	pending := append([]idleSuspensionEvent(nil), execution.wakeupHoldEvents...)
	clearWakeupHoldRetirementLocked(execution)
	execution.agentStartedTurnRetired.Store(false)
	execution.wakeupHoldMu.Unlock()
	m.replayWakeupHoldEvents(execution, pending)
}

func clearWakeupHoldRetirementLocked(execution *AgentExecution) {
	execution.wakeupHoldRetiring = false
	execution.wakeupHoldRetirementExitConfirmed = false
	execution.wakeupHoldRetirementWriteInFlight = false
	execution.wakeupHoldRetirementPersistencePending = false
	execution.wakeupHoldEvents = nil
	execution.wakeupHoldGap = false
	execution.wakeupHoldRetireSnapshot = nil
}

func (m *Manager) replayWakeupHoldEvents(execution *AgentExecution, pending []idleSuspensionEvent) {
	for _, buffered := range pending {
		buffered.event.WakeupHoldReplay = true
		m.handleAgentEventAtContextResetBoundary(
			execution, buffered.event, buffered.enforceResetBoundary, buffered.attemptID,
		)
	}
}

func (m *Manager) completeWakeupHoldRetirement(
	ctx context.Context,
	execution *AgentExecution,
	hold *models.WakeupHold,
) {
	execution.wakeupHoldMu.Lock()
	if execution.wakeupHold == nil || execution.wakeupHold.Revision != hold.Revision {
		clearWakeupHoldRetirementLocked(execution)
		execution.wakeupHoldMu.Unlock()
		return
	}
	if !execution.wakeupHoldRetirementExitConfirmed || execution.wakeupHoldRetirementWriteInFlight {
		execution.wakeupHoldMu.Unlock()
		return
	}
	execution.wakeupHoldRetirementWriteInFlight = true
	blocked := *hold
	blocked.State = models.WakeupHoldStateBlocked
	expected := cloneWakeupHold(execution.wakeupHold)
	execution.wakeupHoldMu.Unlock()

	blocked.Blocked = m.blockedWakeupInfo(execution, &blocked)
	execution.wakeupHoldMu.Lock()
	if execution.wakeupHold == nil || execution.wakeupHold.Revision != hold.Revision {
		clearWakeupHoldRetirementLocked(execution)
		execution.wakeupHoldMu.Unlock()
		return
	}
	eventCount := len(execution.wakeupHoldEvents)
	gap := execution.wakeupHoldGap
	if blocked.Blocked != nil {
		blocked.Blocked.Gap = gap
	}
	execution.wakeupHoldMu.Unlock()

	if m.wakeupHoldStore == nil {
		lifecyclemetrics.RecordWakeupHold("block_failed")
		m.logger.Error("agent wakeup was stopped but its blocked hold could not be persisted",
			zap.String("session_id", execution.SessionID), zap.String("revision", hold.Revision),
			zap.Int("discarded_event_count", eventCount), zap.Bool("event_gap", gap))
		m.deferWakeupHoldRetirementPersistence(execution, hold)
		return
	}
	persisted, released, err := m.persistBlockedWakeupHold(ctx, execution, expected, blocked)
	if released {
		m.releaseWakeupHoldRetirement(execution, hold)
		return
	}
	if err != nil || persisted == nil {
		lifecyclemetrics.RecordWakeupHold("block_failed")
		m.logger.Error("agent wakeup was stopped but its blocked hold could not be persisted",
			zap.String("session_id", execution.SessionID), zap.String("revision", hold.Revision),
			zap.Int("discarded_event_count", eventCount), zap.Error(err))
		m.deferWakeupHoldRetirementPersistence(execution, hold)
		return
	}
	execution.wakeupHoldMu.Lock()
	if execution.wakeupHold != nil && execution.wakeupHold.Revision == hold.Revision {
		execution.wakeupHold = persisted
		clearWakeupHoldRetirementLocked(execution)
	}
	execution.wakeupHoldMu.Unlock()
	lifecyclemetrics.RecordWakeupHold("blocked")
	m.publishWakeupHoldSessionState(ctx, execution.SessionID)
	m.logger.Info("blocked an agent wakeup while the session was held",
		zap.String("session_id", execution.SessionID), zap.String("revision", hold.Revision),
		zap.Int("discarded_event_count", eventCount), zap.Bool("event_gap", gap))
}

func (m *Manager) persistBlockedWakeupHold(
	ctx context.Context,
	execution *AgentExecution,
	expected any,
	blocked models.WakeupHold,
) (*models.WakeupHold, bool, error) {
	updated, err := m.wakeupHoldStore.SetSessionMetadataKeyIfJSONValue(
		ctx, execution.SessionID, models.SessionMetaKeyWakeupHold, expected, &blocked,
	)
	if err != nil {
		return nil, false, err
	}
	if updated {
		return &blocked, false, nil
	}

	session, err := m.wakeupHoldStore.GetTaskSession(ctx, execution.SessionID)
	if err != nil {
		return nil, false, err
	}
	if session == nil {
		return nil, true, nil
	}
	raw, exists := session.Metadata[models.SessionMetaKeyWakeupHold]
	if !exists || raw == nil {
		return nil, true, nil
	}
	current, err := decodeWakeupHold(raw)
	if err != nil {
		return nil, false, err
	}
	if current.Revision != blocked.Revision {
		return nil, true, nil
	}
	if current.State == models.WakeupHoldStateBlocked {
		return current, false, nil
	}
	blocked.ResumeRequested = current.ResumeRequested
	updated, err = m.wakeupHoldStore.SetSessionMetadataKeyIfJSONValue(
		ctx, execution.SessionID, models.SessionMetaKeyWakeupHold, raw, &blocked,
	)
	if err != nil || !updated {
		return nil, false, err
	}
	return &blocked, false, nil
}

func (m *Manager) deferWakeupHoldRetirementPersistence(
	execution *AgentExecution,
	hold *models.WakeupHold,
) {
	execution.wakeupHoldMu.Lock()
	if execution.wakeupHold != nil && execution.wakeupHold.Revision == hold.Revision {
		execution.wakeupHoldRetiring = false
		execution.wakeupHoldRetirementWriteInFlight = false
		execution.wakeupHoldRetirementPersistencePending = true
	}
	execution.wakeupHoldMu.Unlock()
}

func (m *Manager) blockedWakeupInfo(
	execution *AgentExecution,
	hold *models.WakeupHold,
) *models.BlockedWakeupInfo {
	blocked := &models.BlockedWakeupInfo{At: time.Now().UTC(), Cause: "unknown"}
	execution.wakeupHoldMu.Lock()
	work := execution.wakeupHoldLatestWork
	if work != nil {
		copyWork := *work
		work = &copyWork
	}
	events := append([]idleSuspensionEvent(nil), execution.wakeupHoldEvents...)
	execution.wakeupHoldMu.Unlock()
	if work != nil {
		blocked.Cause = "background_work"
		blocked.WorkID = work.WorkID
		blocked.Title = work.Title
		if work.ExitCode != nil {
			exitCode := *work.ExitCode
			blocked.ExitCode = &exitCode
		}
	}
	for _, pending := range events {
		if pending.event.Type == streams.EventTypeToolCall &&
			pending.event.ParentToolCallID == "" && pending.event.ToolTitle != "" {
			blocked.FirstToolTitle = pending.event.ToolTitle
			break
		}
	}
	if m.profileResolver != nil && execution.AgentProfileID != "" {
		ctx, cancel := context.WithTimeout(m.lifecycleContext(), 5*time.Second)
		profile, err := m.profileResolver.ResolveProfile(ctx, execution.AgentProfileID)
		cancel()
		if err == nil && profile != nil {
			blocked.Resumable = profile.NativeSessionResume
		}
	}
	return blocked
}

func (m *Manager) failWakeupHoldRetirement(
	execution *AgentExecution,
	hold *models.WakeupHold,
	cause error,
) {
	execution.wakeupHoldMu.Lock()
	if execution.wakeupHold == nil || execution.wakeupHold.Revision != hold.Revision {
		execution.wakeupHoldMu.Unlock()
		m.finishUnconfirmedWakeupHoldRetirement(execution)
		return
	}
	expected := cloneWakeupHold(execution.wakeupHold)
	execution.wakeupHoldMu.Unlock()

	ctx, cancel := context.WithTimeout(context.WithoutCancel(m.lifecycleContext()), 5*time.Second)
	var removed bool
	var err error
	if m.wakeupHoldStore == nil {
		err = errors.New("wakeup hold store is unavailable")
	} else {
		removed, err = m.wakeupHoldStore.SetSessionMetadataKeyIfJSONValue(
			ctx, execution.SessionID, models.SessionMetaKeyWakeupHold, expected, nil,
		)
	}
	cancel()
	if err == nil && removed {
		execution.wakeupHoldMu.Lock()
		if execution.wakeupHold != nil && execution.wakeupHold.Revision == hold.Revision {
			execution.wakeupHold = nil
			execution.wakeupHoldLoaded = true
			execution.wakeupHoldLatestWork = nil
		}
		execution.wakeupHoldMu.Unlock()
		publishCtx, cancelPublish := context.WithTimeout(context.WithoutCancel(m.lifecycleContext()), 5*time.Second)
		m.publishWakeupHoldSessionState(publishCtx, execution.SessionID)
		cancelPublish()
	}
	m.finishUnconfirmedWakeupHoldRetirement(execution)
	lifecyclemetrics.RecordWakeupHold("block_failed")
	if m.eventPublisher != nil {
		if err := m.eventPublisher.PublishAgentStreamEvent(execution, agentctl.AgentEvent{
			Type: streams.EventTypeWakeupHoldBlockFailed,
			Data: map[string]any{"revision": hold.Revision},
		}); err != nil {
			m.logger.Warn("failed to publish unconfirmed wakeup notice",
				zap.String("session_id", execution.SessionID),
				zap.String("revision", hold.Revision), zap.Error(err))
		}
	}
	m.logger.Warn("agent wakeup could not be confirmed stopped; the hold was removed",
		zap.String("session_id", execution.SessionID), zap.String("revision", hold.Revision),
		zap.Error(errors.Join(cause, err)))
}

func (m *Manager) finishUnconfirmedWakeupHoldRetirement(execution *AgentExecution) {
	execution.wakeupHoldMu.Lock()
	pending := append([]idleSuspensionEvent(nil), execution.wakeupHoldEvents...)
	clearWakeupHoldRetirementLocked(execution)
	execution.agentStartedTurnRetired.Store(false)
	execution.wakeupHoldMu.Unlock()
	_ = m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
		if current == execution {
			current.Status = v1.AgentStatusRunning
		}
	})
	if m.eventPublisher != nil {
		m.eventPublisher.PublishAgentEvent(context.WithoutCancel(m.lifecycleContext()), events.AgentRunning, execution)
	}
	m.replayWakeupHoldEvents(execution, pending)
}

func (m *Manager) publishWakeupHoldSessionState(ctx context.Context, sessionID string) {
	if m.eventBus == nil || m.wakeupHoldStore == nil {
		return
	}
	session, err := m.wakeupHoldStore.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		m.logger.Warn("failed to publish wakeup hold session state",
			zap.String("session_id", sessionID), zap.Error(err))
		return
	}
	data := map[string]any{
		"task_id":          session.TaskID,
		"session_id":       session.ID,
		"old_state":        string(session.State),
		"new_state":        string(session.State),
		"error_message":    session.ErrorMessage,
		"session_metadata": session.Metadata,
		"is_passthrough":   session.IsPassthrough,
		"is_primary":       session.IsPrimary,
		"name":             session.Name,
		"updated_at":       session.UpdatedAt.Format(time.RFC3339Nano),
	}
	if err := m.eventBus.Publish(ctx, events.TaskSessionStateChanged,
		bus.NewEvent(events.TaskSessionStateChanged, "lifecycle-wakeup-hold", data)); err != nil {
		m.logger.Warn("failed to publish wakeup hold session state",
			zap.String("session_id", sessionID), zap.Error(err))
	}
}
