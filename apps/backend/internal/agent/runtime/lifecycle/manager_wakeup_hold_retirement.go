package lifecycle

import (
	"context"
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
	pendingEvents := append([]idleSuspensionEvent(nil), execution.wakeupHoldEvents...)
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
	for _, pending := range pendingEvents {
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
