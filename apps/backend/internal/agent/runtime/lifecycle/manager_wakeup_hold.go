package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	lifecyclemetrics "github.com/kandev/kandev/internal/agent/runtime/lifecycle/metrics"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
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

type wakeupHoldProjectionUpdate struct {
	previous        *models.WakeupHold
	retryRetirement *models.WakeupHold
	reportBlocked   bool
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
	update := updateWakeupHoldProjection(execution, hold)
	if update.retryRetirement != nil {
		go func() {
			ctx, cancel := context.WithTimeout(m.lifecycleContext(), 5*time.Second)
			defer cancel()
			m.completeWakeupHoldRetirement(ctx, execution, update.retryRetirement)
		}()
	}
	recordWakeupHoldTransitionMetrics(update.previous, hold)
	m.applyWakeupHoldNativeControl(execution, hold != nil)
	if update.reportBlocked {
		m.handleNativeWakeupHoldBlocked(execution)
	}
}

func updateWakeupHoldProjection(
	execution *AgentExecution,
	hold *models.WakeupHold,
) wakeupHoldProjectionUpdate {
	execution.wakeupHoldMu.Lock()
	defer execution.wakeupHoldMu.Unlock()
	previous := cloneWakeupHold(execution.wakeupHold)
	execution.wakeupHold = cloneWakeupHold(hold)
	execution.wakeupHoldLoaded = true
	retryRetirement := wakeupHoldRetirementRetryLocked(execution, previous, hold)
	if hold == nil {
		execution.wakeupHoldLatestWork = nil
		execution.wakeupHoldNativeBlockedPending = false
	}
	reportBlocked := shouldReportNativeWakeupHoldBlocked(execution, hold)
	if reportBlocked {
		execution.wakeupHoldNativeBlockedPending = false
	}
	return wakeupHoldProjectionUpdate{
		previous: previous, retryRetirement: retryRetirement, reportBlocked: reportBlocked,
	}
}

func wakeupHoldRetirementRetryLocked(
	execution *AgentExecution,
	previous, hold *models.WakeupHold,
) *models.WakeupHold {
	if !execution.wakeupHoldRetirementPersistencePending ||
		!execution.wakeupHoldRetirementExitConfirmed ||
		execution.wakeupHoldRetirementWriteInFlight {
		return nil
	}
	if hold != nil && previous != nil && hold.Revision == previous.Revision &&
		(hold.State == models.WakeupHoldStateArming || hold.State == models.WakeupHoldStateHeld) {
		return cloneWakeupHold(hold)
	}
	clearWakeupHoldRetirementLocked(execution)
	return nil
}

func shouldReportNativeWakeupHoldBlocked(
	execution *AgentExecution,
	hold *models.WakeupHold,
) bool {
	return hold != nil && hold.State == models.WakeupHoldStateHeld &&
		execution.wakeupHoldNativeBlockedPending
}

func recordWakeupHoldTransitionMetrics(previous, hold *models.WakeupHold) {
	if hold != nil && hold.State == models.WakeupHoldStateHeld &&
		(previous == nil || previous.State != models.WakeupHoldStateHeld) {
		lifecyclemetrics.RecordWakeupHold("held")
	}
	if hold == nil && previous != nil &&
		(previous.State == models.WakeupHoldStateHeld || previous.State == models.WakeupHoldStateBlocked) {
		lifecyclemetrics.RecordWakeupHold("released")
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
		Revision:      models.WakeupHoldLegacyRevisionPrefix + stop,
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
	hold := currentWakeupHold(execution)
	if hold == nil {
		return false, false
	}
	if activeWakeupHoldPromptTurn(execution, hold, event) != "" {
		return false, false
	}
	if wakeupHoldHistoryOnly(hold, event) {
		return true, true
	}
	if blocked, historyOnly, finished := m.guardCurrentWakeupHold(
		execution, hold, event, enforceResetBoundary, attemptID,
	); finished {
		return blocked, historyOnly
	}
	if m.claimWakeupHoldRetirement(execution, hold, event, enforceResetBoundary, attemptID) {
		go m.runWakeupHoldRetirement(execution, hold)
		return true, false
	}
	return m.guardWakeupHoldRetirementRace(execution, hold, event, enforceResetBoundary, attemptID)
}

func currentWakeupHold(execution *AgentExecution) *models.WakeupHold {
	execution.wakeupHoldMu.Lock()
	defer execution.wakeupHoldMu.Unlock()
	return cloneWakeupHold(execution.wakeupHold)
}

func (m *Manager) guardCurrentWakeupHold(
	execution *AgentExecution,
	hold *models.WakeupHold,
	event agentctl.AgentEvent,
	enforceResetBoundary bool,
	attemptID string,
) (blocked, historyOnly, finished bool) {
	execution.wakeupHoldMu.Lock()
	defer execution.wakeupHoldMu.Unlock()
	if execution.wakeupHold == nil || execution.wakeupHold.Revision != hold.Revision {
		return false, false, true
	}
	if event.ParentToolCallID != "" {
		return false, true, true
	}
	if execution.wakeupHoldRetiring {
		m.appendWakeupHoldEventLocked(execution, hold, event, enforceResetBoundary, attemptID)
		return true, false, true
	}
	if execution.agentStartedTurnRetired.Load() || hold.State == models.WakeupHoldStateBlocked {
		return true, false, true
	}
	return false, false, false
}

func (m *Manager) guardWakeupHoldRetirementRace(
	execution *AgentExecution,
	hold *models.WakeupHold,
	event agentctl.AgentEvent,
	enforceResetBoundary bool,
	attemptID string,
) (blocked, historyOnly bool) {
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
	if event.Type == streams.EventTypeTurnStarted && streams.IsOpencodeScheduledTurnData(event.Data) {
		return true
	}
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
